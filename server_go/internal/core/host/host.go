package host

import (
	"context"
	"fmt"
	"reflect"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Module 是每个垂直业务积木（L3 modules/<domain>）唯一必须实现的最小接口。
type Module interface {
	ID() string
	Register(h *Host) error
}

// ShutdownHook 可选 ISP 接口：需要在服务优雅退出时释放资源的积木实现。
type ShutdownHook interface {
	Shutdown(ctx context.Context) error
}

// SnapshotContributor 可选 ISP 接口：参与客户端离线快照构建的积木实现。
type SnapshotContributor interface {
	SnapshotTables() []string
}

// ModuleHealth 描述单个积木的运行态健康摘要。
type ModuleHealth struct {
	ModuleID string `json:"moduleId"`
	Healthy  bool   `json:"healthy"`
	Detail   string `json:"detail,omitempty"`
}

// HealthContributor 可选 ISP 接口：暴露积木自检状态。
type HealthContributor interface {
	Health(ctx context.Context) ModuleHealth
}

// ServiceStore 是 L1 单一真源依赖容器：防止同一份持久化存储或采集器在多个模块被重复实例化。
type ServiceStore struct {
	mu       sync.RWMutex
	services map[reflect.Type]any
}

func NewServiceStore() *ServiceStore {
	return &ServiceStore{services: make(map[reflect.Type]any)}
}

// ProvideService 按接口或具体类型注册单一真源实例，重复注册直接报错以防双写污染。
func ProvideService[T any](s *ServiceStore, impl T) error {
	t := reflect.TypeOf((*T)(nil)).Elem()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.services[t]; exists {
		return fmt.Errorf("host: service %s already registered (single-owner violation)", t.String())
	}
	s.services[t] = impl
	return nil
}

// UseService 读取由唯一 Owner 注册的强类型服务端口。
func UseService[T any](s *ServiceStore) (T, bool) {
	t := reflect.TypeOf((*T)(nil)).Elem()
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, ok := s.services[t]
	if !ok {
		var zero T
		return zero, false
	}
	v, ok := raw.(T)
	return v, ok
}

// EventBus 提供强类型领域事件总线，禁止通过弱类型 map[string]any 传递跨域消息。
type EventBus struct {
	mu       sync.RWMutex
	handlers map[reflect.Type][]func(context.Context, any)
}

func NewEventBus() *EventBus {
	return &EventBus{handlers: make(map[reflect.Type][]func(context.Context, any))}
}

func Subscribe[E any](b *EventBus, fn func(context.Context, E)) {
	t := reflect.TypeOf((*E)(nil)).Elem()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[t] = append(b.handlers[t], func(ctx context.Context, raw any) {
		if ev, ok := raw.(E); ok {
			fn(ctx, ev)
		}
	})
}

func Publish[E any](ctx context.Context, b *EventBus, ev E) {
	t := reflect.TypeOf((*E)(nil)).Elem()
	b.mu.RLock()
	list := append([]func(context.Context, any){}, b.handlers[t]...)
	b.mu.RUnlock()
	for _, fn := range list {
		fn(ctx, ev)
	}
}

// Host 为全部业务积木提供统一运行时宿主，收口基础设施与跨模块窄端口。
type Host struct {
	DB        *gorm.DB
	Redis     *redis.Client
	CHDSN     string
	PublicAPI *gin.RouterGroup
	AdminAPI  *gin.RouterGroup
	Services  *ServiceStore
	Events    *EventBus

	mu            sync.Mutex
	modules       []Module
	moduleByID    map[string]Module
	shutdownHooks []func(context.Context) error
}

func New(db *gorm.DB, rdb *redis.Client, chDSN string, publicAPI, adminAPI *gin.RouterGroup) *Host {
	return &Host{
		DB:         db,
		Redis:      rdb,
		CHDSN:      chDSN,
		PublicAPI:  publicAPI,
		AdminAPI:   adminAPI,
		Services:   NewServiceStore(),
		Events:     NewEventBus(),
		moduleByID: make(map[string]Module),
	}
}

func (h *Host) AddShutdownHook(fn func(context.Context) error) {
	if fn == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.shutdownHooks = append(h.shutdownHooks, fn)
}

// RegisterModules 按顺序注册并初始化所有积木模块（支持两阶段依赖：先注册基础域服务端口，再注册消费方域）。
func (h *Host) RegisterModules(mods ...Module) error {
	for _, m := range mods {
		id := m.ID()
		if id == "" {
			return fmt.Errorf("host: module with empty ID")
		}
		if _, dup := h.moduleByID[id]; dup {
			return fmt.Errorf("host: duplicate module ID %q", id)
		}
		if err := m.Register(h); err != nil {
			return fmt.Errorf("host: register module %q: %w", id, err)
		}
		h.mu.Lock()
		h.modules = append(h.modules, m)
		h.moduleByID[id] = m
		h.mu.Unlock()
		if sh, ok := m.(ShutdownHook); ok {
			h.AddShutdownHook(sh.Shutdown)
		}
	}
	return nil
}

func (h *Host) Modules() []Module {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Module{}, h.modules...)
}

func (h *Host) SnapshotTables() []string {
	h.mu.Lock()
	mods := append([]Module{}, h.modules...)
	h.mu.Unlock()
	var out []string
	for _, m := range mods {
		if sc, ok := m.(SnapshotContributor); ok {
			out = append(out, sc.SnapshotTables()...)
		}
	}
	return out
}

func (h *Host) HealthCheck(ctx context.Context) []ModuleHealth {
	h.mu.Lock()
	mods := append([]Module{}, h.modules...)
	h.mu.Unlock()
	out := make([]ModuleHealth, 0, len(mods))
	for _, m := range mods {
		if hc, ok := m.(HealthContributor); ok {
			out = append(out, hc.Health(ctx))
		} else {
			out = append(out, ModuleHealth{ModuleID: m.ID(), Healthy: true})
		}
	}
	return out
}

// Shutdown 按注册逆序依次优雅停止所有积木与外部钩子。
func (h *Host) Shutdown(ctx context.Context) error {
	h.mu.Lock()
	hooks := append([]func(context.Context) error{}, h.shutdownHooks...)
	h.mu.Unlock()
	var firstErr error
	for i := len(hooks) - 1; i >= 0; i-- {
		if err := hooks[i](ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
