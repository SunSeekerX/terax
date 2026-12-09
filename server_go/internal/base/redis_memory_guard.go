package base

// RedisMemoryGuard 应用侧 Redis 内存护栏:多信号采样 + 模块 priority 准入.
// 不改 Redis conf;计费等 critical 始终放行;语料等可丢写入 soft/hard 降载.
// 应用级护栏:配置暂存 biz_relay_config(JSON 能力现成); API/UI 挂 monitor 全站入口.
// config_key=redis_memory_guard.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"terax_server/pkg/logger"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	redisMemoryGuardConfigKey = "redis_memory_guard"
	redisMemoryGuardRefreshCh = "terax:redis_memory_guard:refresh"

	// 写入点用的模块 id(细粒度); 侧栏按 Biz 分组,relay 下挂子模块
	ModuleBilling          = "billing"
	ModuleConcurrency      = "concurrency"
	ModuleAuthSession      = "auth_session"
	ModuleSchedulerRuntime = "scheduler_runtime"
	ModuleRpmStats         = "rpm_stats"
	ModuleLearning         = "learning"
	ModuleCorpusCapture    = "corpus_capture"
	// BizRelay 侧栏业务域名
	BizRelay = "relay"

	levelOK   = "ok"
	levelSoft = "soft"
	levelHard = "hard"
)

// RedisMemoryGuardConfig 后台热配
type RedisMemoryGuardConfig struct {
	Enabled                  bool                       `json:"enabled"`
	Mode                     string                     `json:"mode"` // observe | enforce
	LimitBytes               int64                      `json:"limitBytes"`
	SoftRatio                float64                    `json:"softRatio"`
	HardRatio                float64                    `json:"hardRatio"`
	SampleIntervalMs         int                        `json:"sampleIntervalMs"`
	SampleTimeoutMs          int                        `json:"sampleTimeoutMs"`
	StaleAfterMs             int                        `json:"staleAfterMs"`
	SysAvailSoftBytes        int64                      `json:"sysAvailSoftBytes"`
	SysAvailHardBytes        int64                      `json:"sysAvailHardBytes"`
	BgsaveLiftRatio          float64                    `json:"bgsaveLiftRatio"`
	CriticalFloor            int                        `json:"criticalFloor"`
	SoftFloor                int                        `json:"softFloor"`
	HardFloor                int                        `json:"hardFloor"`
	CorpusMaxAccumulateBytes int64                      `json:"corpusMaxAccumulateBytes"`
	CorpusMaxRecordBytes     int64                      `json:"corpusMaxRecordBytes"`
	Modules                  map[string]ModulePolicyCfg `json:"modules"`
}

// ModulePolicyCfg 各 biz 模块可配策略(相对全局 limit 的 soft/hard + 体积上限)
type ModulePolicyCfg struct {
	Priority           int     `json:"priority"`
	SoftRatio          float64 `json:"softRatio"`          // 0=继承全局; 相对 LimitBytes
	HardRatio          float64 `json:"hardRatio"`          // 0=继承全局; 须 > SoftRatio
	MaxAccumulateBytes int64   `json:"maxAccumulateBytes"` // 0=用模块默认/全局
	MaxRecordBytes     int64   `json:"maxRecordBytes"`     // 0=用模块默认/全局
}

// ModuleDef 模块注册项(代码默认 + 后台可覆盖非 critical 字段)
type ModuleDef struct {
	ID                        string  `json:"id"`
	Biz                       string  `json:"biz"` // 侧栏业务域: catalog/monitor/sec_risk/...
	DefaultPriority           int     `json:"defaultPriority"`
	Label                     string  `json:"label"`
	Critical                  bool    `json:"critical"`
	DefaultSoftRatio          float64 `json:"defaultSoftRatio"` // 0=跟全局
	DefaultHardRatio          float64 `json:"defaultHardRatio"` // 0=跟全局
	DefaultMaxAccumulateBytes int64   `json:"defaultMaxAccumulateBytes"`
	DefaultMaxRecordBytes     int64   `json:"defaultMaxRecordBytes"`
}

// GuardSnapshot 运行时快照
type GuardSnapshot struct {
	Enabled       bool                   `json:"enabled"`
	Mode          string                 `json:"mode"`
	Level         string                 `json:"level"`
	LevelSources  []string               `json:"levelSources"`
	Stale         bool                   `json:"stale"`
	SampledAt     int64                  `json:"sampledAt"`
	LastSampleErr string                 `json:"lastSampleErr,omitempty"`
	UsedMemory    int64                  `json:"usedMemory"`
	UsedMemoryRss int64                  `json:"usedMemoryRss"`
	MemAvailable  int64                  `json:"memAvailable"`
	BgsaveInProg  bool                   `json:"bgsaveInProgress"`
	FragRatio     float64                `json:"memFragmentationRatio"`
	LimitBytes    int64                  `json:"limitBytes"`
	SoftFloor     int                    `json:"softFloor"`
	HardFloor     int                    `json:"hardFloor"`
	CriticalFloor int                    `json:"criticalFloor"`
	Modules       []ModuleSnapshot       `json:"modules"`
	Config        RedisMemoryGuardConfig `json:"config"`
}

// ModuleSnapshot 单模块计数
type ModuleSnapshot struct {
	ID        string `json:"id"`
	Biz       string `json:"biz"`
	Label     string `json:"label"`
	Priority  int    `json:"priority"`
	Critical  bool   `json:"critical"`
	Allow     int64  `json:"allow"`
	Deny      int64  `json:"deny"`
	WouldDeny int64  `json:"wouldDeny"`
}

// RedisMemoryGuard 护栏服务
type RedisMemoryGuard struct {
	redis  *redis.Client
	mu     sync.RWMutex
	config RedisMemoryGuardConfig

	level         atomic.Value // string
	stale         atomic.Bool
	sampledAt     atomic.Int64
	usedMemory    atomic.Int64
	usedMemoryRss atomic.Int64
	memAvailable  atomic.Int64
	bgsaveInProg  atomic.Bool
	fragRatioBits atomic.Uint64
	lastSampleErr atomic.Value // string
	levelSources  atomic.Value // []string

	moduleAllow     sync.Map // string -> *atomic.Int64
	moduleDeny      sync.Map
	moduleWouldDeny sync.Map

	stopCh  chan struct{}
	wg      sync.WaitGroup
	started atomic.Bool
}

var globalRedisMemoryGuard atomic.Pointer[RedisMemoryGuard]

// BuiltinModules 内置注册表(单一实现点)
func BuiltinModules() []ModuleDef {
	// 侧栏按 Biz 分组; relay 下挂子模块,写入点仍用细粒度 id
	return []ModuleDef{
		{ID: ModuleBilling, Biz: BizRelay, DefaultPriority: 100, Label: "计费配额", Critical: true},
		{ID: ModuleConcurrency, Biz: BizRelay, DefaultPriority: 100, Label: "并发租约", Critical: true},
		{ID: ModuleAuthSession, Biz: BizRelay, DefaultPriority: 90, Label: "鉴权会话", Critical: true},
		// 调度/RPM/学习态也很关键:默认高优先级,紧张时尽量保留
		{ID: ModuleSchedulerRuntime, Biz: BizRelay, DefaultPriority: 85, Label: "调度运行态", Critical: false},
		{ID: ModuleRpmStats, Biz: BizRelay, DefaultPriority: 80, Label: "RPM 统计", Critical: false},
		{ID: ModuleLearning, Biz: BizRelay, DefaultPriority: 75, Label: "学习态", Critical: false},
		{ID: ModuleCorpusCapture, Biz: BizRelay, DefaultPriority: 10, Label: "对话语料采集", Critical: false},
	}
}

func isBuiltinCriticalModule(module string) bool {
	def, ok := findModuleDef(module)
	return ok && def.Critical
}

// AllModules 内置模块列表副本
func AllModules() []ModuleDef {
	return append([]ModuleDef{}, BuiltinModules()...)
}

func findModuleDef(id string) (ModuleDef, bool) {
	for _, m := range BuiltinModules() {
		if m.ID == id {
			return m, true
		}
	}
	return ModuleDef{}, false
}

func defaultRedisMemoryGuardConfig() RedisMemoryGuardConfig {
	// 默认最宽松: observe 只记账不拦截; 容量给足; 体积上限 0=不限制(先跑数据再收紧)
	return RedisMemoryGuardConfig{
		Enabled:                  true,
		Mode:                     "observe",
		LimitBytes:               2684354560, // 2.5GiB
		SoftRatio:                0.90,
		HardRatio:                0.98,
		SampleIntervalMs:         2000,
		SampleTimeoutMs:          500,
		StaleAfterMs:             10000,
		SysAvailSoftBytes:        512 << 20,
		SysAvailHardBytes:        256 << 20,
		BgsaveLiftRatio:          0.9,
		CriticalFloor:            90,
		SoftFloor:                20,
		HardFloor:                50,
		CorpusMaxAccumulateBytes: 0,
		CorpusMaxRecordBytes:     0,
		Modules:                  map[string]ModulePolicyCfg{},
	}
}

// NormalizeRedisMemoryGuardConfig 读路径 clamp;写路径先 Validate 再 Normalize
func NormalizeRedisMemoryGuardConfig(cfg RedisMemoryGuardConfig) RedisMemoryGuardConfig {
	d := defaultRedisMemoryGuardConfig()
	if cfg.Mode != "observe" && cfg.Mode != "enforce" {
		cfg.Mode = d.Mode
	}
	if cfg.LimitBytes < 64<<20 {
		cfg.LimitBytes = 64 << 20
	}
	if cfg.LimitBytes > 64<<30 {
		cfg.LimitBytes = 64 << 30
	}
	if cfg.SoftRatio < 0.50 {
		cfg.SoftRatio = 0.50
	}
	if cfg.SoftRatio > 0.95 {
		cfg.SoftRatio = 0.95
	}
	if cfg.HardRatio <= cfg.SoftRatio {
		cfg.HardRatio = cfg.SoftRatio + 0.01
	}
	if cfg.HardRatio > 1 {
		cfg.HardRatio = 1
	}
	if cfg.SampleIntervalMs < 500 {
		cfg.SampleIntervalMs = 500
	}
	if cfg.SampleIntervalMs > 10000 {
		cfg.SampleIntervalMs = 10000
	}
	if cfg.SampleTimeoutMs < 100 {
		cfg.SampleTimeoutMs = 100
	}
	if cfg.SampleTimeoutMs > 3000 {
		cfg.SampleTimeoutMs = 3000
	}
	if cfg.StaleAfterMs < cfg.SampleIntervalMs {
		cfg.StaleAfterMs = cfg.SampleIntervalMs
	}
	if cfg.StaleAfterMs > 60000 {
		cfg.StaleAfterMs = 60000
	}
	if cfg.SysAvailHardBytes < 1 {
		cfg.SysAvailHardBytes = d.SysAvailHardBytes
	}
	if cfg.SysAvailSoftBytes <= cfg.SysAvailHardBytes {
		cfg.SysAvailSoftBytes = cfg.SysAvailHardBytes + (1 << 20)
	}
	if cfg.BgsaveLiftRatio < 0.5 {
		cfg.BgsaveLiftRatio = 0.5
	}
	if cfg.BgsaveLiftRatio > 1 {
		cfg.BgsaveLiftRatio = 1
	}
	if cfg.CriticalFloor < 0 {
		cfg.CriticalFloor = 0
	}
	if cfg.CriticalFloor > 100 {
		cfg.CriticalFloor = 100
	}
	if cfg.SoftFloor < 0 {
		cfg.SoftFloor = 0
	}
	if cfg.SoftFloor > 100 {
		cfg.SoftFloor = 100
	}
	if cfg.HardFloor < 0 {
		cfg.HardFloor = 0
	}
	if cfg.HardFloor > 100 {
		cfg.HardFloor = 100
	}
	if cfg.SoftFloor > cfg.HardFloor {
		cfg.SoftFloor = cfg.HardFloor
	}
	if cfg.HardFloor > cfg.CriticalFloor {
		cfg.HardFloor = cfg.CriticalFloor
	}
	// 0=不限制; 非 0 才钳制范围
	if cfg.CorpusMaxAccumulateBytes < 0 {
		cfg.CorpusMaxAccumulateBytes = 0
	}
	if cfg.CorpusMaxAccumulateBytes > 0 {
		if cfg.CorpusMaxAccumulateBytes < 64<<10 {
			cfg.CorpusMaxAccumulateBytes = 64 << 10
		}
		if cfg.CorpusMaxAccumulateBytes > 64<<20 {
			cfg.CorpusMaxAccumulateBytes = 64 << 20
		}
	}
	if cfg.CorpusMaxRecordBytes < 0 {
		cfg.CorpusMaxRecordBytes = 0
	}
	if cfg.CorpusMaxRecordBytes > 0 {
		if cfg.CorpusMaxRecordBytes < 64<<10 {
			cfg.CorpusMaxRecordBytes = 64 << 10
		}
		if cfg.CorpusMaxRecordBytes > 64<<20 {
			cfg.CorpusMaxRecordBytes = 64 << 20
		}
	}
	whitelist := map[string]struct{}{}
	criticalIDs := map[string]struct{}{}
	for _, m := range AllModules() {
		whitelist[m.ID] = struct{}{}
		if m.Critical {
			criticalIDs[m.ID] = struct{}{}
		}
	}
	outMods := map[string]ModulePolicyCfg{}
	for id, mc := range cfg.Modules {
		if _, ok := whitelist[id]; !ok {
			continue
		}
		if _, ok := criticalIDs[id]; ok {
			continue
		}
		p := mc.Priority
		if p < 0 {
			p = 0
		}
		if p > 100 {
			p = 100
		}
		mc2 := ModulePolicyCfg{Priority: p}
		if mc.SoftRatio > 0 {
			if mc.SoftRatio < 0.50 {
				mc.SoftRatio = 0.50
			}
			if mc.SoftRatio > 0.95 {
				mc.SoftRatio = 0.95
			}
			mc2.SoftRatio = mc.SoftRatio
		}
		if mc.HardRatio > 0 {
			sr := mc2.SoftRatio
			if sr <= 0 {
				sr = cfg.SoftRatio
			}
			if mc.HardRatio <= sr {
				mc.HardRatio = sr + 0.01
			}
			if mc.HardRatio > 1 {
				mc.HardRatio = 1
			}
			mc2.HardRatio = mc.HardRatio
		}
		if mc.MaxAccumulateBytes > 0 {
			if mc.MaxAccumulateBytes < 64<<10 {
				mc.MaxAccumulateBytes = 64 << 10
			}
			if mc.MaxAccumulateBytes > 8<<20 {
				mc.MaxAccumulateBytes = 8 << 20
			}
			mc2.MaxAccumulateBytes = mc.MaxAccumulateBytes
		}
		if mc.MaxRecordBytes > 0 {
			if mc.MaxRecordBytes < 64<<10 {
				mc.MaxRecordBytes = 64 << 10
			}
			if mc.MaxRecordBytes > 8<<20 {
				mc.MaxRecordBytes = 8 << 20
			}
			mc2.MaxRecordBytes = mc.MaxRecordBytes
		}
		outMods[id] = mc2
	}
	cfg.Modules = outMods
	return cfg
}

// ValidateRedisMemoryGuardConfig 写接口严校验,非法返回 error
func ValidateRedisMemoryGuardConfig(cfg RedisMemoryGuardConfig) error {
	if cfg.Mode != "observe" && cfg.Mode != "enforce" {
		return fmt.Errorf("mode 必须是 observe 或 enforce")
	}
	if cfg.LimitBytes < 64<<20 || cfg.LimitBytes > 64<<30 {
		return fmt.Errorf("limitBytes 范围 64MiB..64GiB")
	}
	if cfg.SoftRatio < 0.50 || cfg.SoftRatio > 0.95 {
		return fmt.Errorf("softRatio 范围 0.50..0.95")
	}
	if cfg.HardRatio <= cfg.SoftRatio || cfg.HardRatio > 1 {
		return fmt.Errorf("hardRatio 必须 > softRatio 且 <= 1")
	}
	if cfg.SampleIntervalMs < 500 || cfg.SampleIntervalMs > 10000 {
		return fmt.Errorf("sampleIntervalMs 范围 500..10000")
	}
	if cfg.SampleTimeoutMs < 100 || cfg.SampleTimeoutMs > 3000 {
		return fmt.Errorf("sampleTimeoutMs 范围 100..3000")
	}
	if cfg.StaleAfterMs < cfg.SampleIntervalMs || cfg.StaleAfterMs > 60000 {
		return fmt.Errorf("staleAfterMs 范围 [sampleIntervalMs, 60000]")
	}
	if cfg.SysAvailHardBytes < 1 {
		return fmt.Errorf("sysAvailHardBytes 必须 > 0")
	}
	if cfg.SysAvailSoftBytes <= cfg.SysAvailHardBytes {
		return fmt.Errorf("sysAvailSoftBytes 必须 > sysAvailHardBytes")
	}
	if cfg.BgsaveLiftRatio < 0.5 || cfg.BgsaveLiftRatio > 1 {
		return fmt.Errorf("bgsaveLiftRatio 范围 0.5..1")
	}
	if cfg.CriticalFloor < 0 || cfg.CriticalFloor > 100 {
		return fmt.Errorf("criticalFloor 范围 0..100")
	}
	if cfg.SoftFloor < 0 || cfg.SoftFloor > 100 || cfg.HardFloor < 0 || cfg.HardFloor > 100 {
		return fmt.Errorf("floor 范围 0..100")
	}
	if !(cfg.SoftFloor <= cfg.HardFloor && cfg.HardFloor <= cfg.CriticalFloor) {
		return fmt.Errorf("需要 softFloor <= hardFloor <= criticalFloor")
	}
	if cfg.CorpusMaxAccumulateBytes != 0 && (cfg.CorpusMaxAccumulateBytes < 64<<10 || cfg.CorpusMaxAccumulateBytes > 64<<20) {
		return fmt.Errorf("corpusMaxAccumulateBytes 为 0 不限制,或 64KiB..64MiB")
	}
	if cfg.CorpusMaxRecordBytes != 0 && (cfg.CorpusMaxRecordBytes < 64<<10 || cfg.CorpusMaxRecordBytes > 64<<20) {
		return fmt.Errorf("corpusMaxRecordBytes 为 0 不限制,或 64KiB..64MiB")
	}
	whitelist := map[string]struct{}{}
	for _, m := range AllModules() {
		whitelist[m.ID] = struct{}{}
	}
	for id, mc := range cfg.Modules {
		if _, ok := whitelist[id]; !ok {
			return fmt.Errorf("未知 module id: %s", id)
		}
		if mc.Priority < 0 || mc.Priority > 100 {
			return fmt.Errorf("module %s priority 范围 0..100", id)
		}
	}
	return nil
}

// NewRedisMemoryGuard 构造未启动实例
func NewRedisMemoryGuard(rdb *redis.Client) *RedisMemoryGuard {
	g := &RedisMemoryGuard{
		redis:  rdb,
		config: defaultRedisMemoryGuardConfig(),
		stopCh: make(chan struct{}),
	}
	g.level.Store(levelHard) // 启动未采样前 bulk fail-closed
	g.stale.Store(true)
	g.lastSampleErr.Store("")
	g.levelSources.Store([]string{"startup"})
	return g
}

// Start 加载配置,注册全局,启动采样与订阅
func (g *RedisMemoryGuard) Start() {
	if g == nil || !g.started.CompareAndSwap(false, true) {
		return
	}
	g.loadConfig()
	globalRedisMemoryGuard.Store(g)
	g.wg.Add(2)
	go g.sampleLoop()
	go g.subscribeConfigRefresh()
	logger.L.Info("[RedisMemoryGuard] 已启动")
}

// Shutdown 停止
func (g *RedisMemoryGuard) Shutdown() {
	if g == nil || !g.started.Load() {
		return
	}
	close(g.stopCh)
	g.wg.Wait()
	globalRedisMemoryGuard.Store(nil)
}

// GetGlobalRedisMemoryGuard 全局实例
func GetGlobalRedisMemoryGuard() *RedisMemoryGuard {
	return globalRedisMemoryGuard.Load()
}

// AllowRedisWrite 包级入口(热路径)
func AllowRedisWrite(module string) bool {
	g := globalRedisMemoryGuard.Load()
	if g == nil {
		// 未装配:不拦(启动窗口);装配后未采样走 stale hard
		return true
	}
	return g.Allow(module)
}

// CorpusMaxAccumulateBytes 语料累积上限(读 corpus_capture 模块策略)
func CorpusMaxAccumulateBytes() int64 {
	g := globalRedisMemoryGuard.Load()
	if g == nil {
		return 0 // 0=不限制
	}
	g.mu.RLock()
	cfg := g.config
	g.mu.RUnlock()
	acc, _ := g.moduleSizeLimits(ModuleCorpusCapture, cfg)
	return acc
}

// CorpusMaxRecordBytes 语料单条上限;0=不限制
func CorpusMaxRecordBytes() int64 {
	g := globalRedisMemoryGuard.Load()
	if g == nil {
		return 0
	}
	g.mu.RLock()
	cfg := g.config
	g.mu.RUnlock()
	_, rec := g.moduleSizeLimits(ModuleCorpusCapture, cfg)
	return rec
}

// Allow 模块写入是否放行(应用级; 按模块 soft/hard 触发点 + priority)
func (g *RedisMemoryGuard) Allow(module string) bool {
	if g == nil {
		return true
	}
	g.mu.RLock()
	cfg := g.config
	g.mu.RUnlock()

	if !cfg.Enabled {
		g.incCounter(&g.moduleAllow, module)
		return true
	}

	if isBuiltinCriticalModule(module) {
		g.incCounter(&g.moduleAllow, module)
		return true
	}
	priority := g.priorityOf(module, cfg)
	if priority >= cfg.CriticalFloor {
		g.incCounter(&g.moduleAllow, module)
		return true
	}

	stale := g.isStale(cfg)
	moduleLevel := g.modulePressureLevel(module, cfg, stale)

	allowed := true
	switch {
	case stale || moduleLevel == levelHard:
		allowed = priority >= cfg.HardFloor
	case moduleLevel == levelSoft:
		allowed = priority >= cfg.SoftFloor
	default:
		allowed = true
	}

	if cfg.Mode == "observe" {
		if allowed {
			g.incCounter(&g.moduleAllow, module)
		} else {
			g.incCounter(&g.moduleWouldDeny, module)
		}
		return true
	}
	if allowed {
		g.incCounter(&g.moduleAllow, module)
		return true
	}
	g.incCounter(&g.moduleDeny, module)
	return false
}

func (g *RedisMemoryGuard) isStale(cfg RedisMemoryGuardConfig) bool {
	sampledAt := g.sampledAt.Load()
	now := time.Now().UnixMilli()
	stale := sampledAt == 0 || now-sampledAt > int64(cfg.StaleAfterMs)
	g.stale.Store(stale)
	return stale
}

// modulePressureLevel 结合全局系统信号 + 模块自身 soft/hard 阈值
func (g *RedisMemoryGuard) modulePressureLevel(module string, cfg RedisMemoryGuardConfig, stale bool) string {
	if stale {
		return levelHard
	}
	// 系统可用/全局 bgsave 仍作整机信号
	globalLevel, _ := g.level.Load().(string)
	if globalLevel == "" {
		globalLevel = levelOK
	}
	sources, _ := g.levelSources.Load().([]string)
	sysHard := false
	sysSoft := false
	for _, s := range sources {
		if s == "mem_available" || s == "bgsave" {
			if globalLevel == levelHard {
				sysHard = true
			} else if globalLevel == levelSoft {
				sysSoft = true
			}
		}
	}

	softRatio, hardRatio := g.moduleRatios(module, cfg)
	softTh := int64(float64(cfg.LimitBytes) * softRatio)
	hardTh := int64(float64(cfg.LimitBytes) * hardRatio)
	used := g.usedMemory.Load()
	rss := g.usedMemoryRss.Load()

	mod := levelOK
	if used >= hardTh || rss >= hardTh {
		mod = levelHard
	} else if used >= softTh || rss >= softTh {
		mod = levelSoft
	}
	if sysHard {
		return levelHard
	}
	if sysSoft && mod == levelOK {
		mod = levelSoft
	}
	// 全局 used 已 hard 时,模块 soft 阈值再松也不能当 ok
	if globalLevel == levelHard && mod == levelOK {
		mod = levelSoft
	}
	return mod
}

func (g *RedisMemoryGuard) moduleRatios(module string, cfg RedisMemoryGuardConfig) (soft, hard float64) {
	soft, hard = cfg.SoftRatio, cfg.HardRatio
	if def, ok := findModuleDef(module); ok {
		if def.DefaultSoftRatio > 0 {
			soft = def.DefaultSoftRatio
		}
		if def.DefaultHardRatio > 0 {
			hard = def.DefaultHardRatio
		}
	}
	if mc, ok := cfg.Modules[module]; ok {
		if mc.SoftRatio > 0 {
			soft = mc.SoftRatio
		}
		if mc.HardRatio > 0 {
			hard = mc.HardRatio
		}
	}
	if hard <= soft {
		hard = soft + 0.01
		if hard > 1 {
			hard = 1
		}
	}
	return soft, hard
}

func (g *RedisMemoryGuard) moduleSizeLimits(module string, cfg RedisMemoryGuardConfig) (acc, rec int64) {
	// 0 = 不限制
	acc, rec = cfg.CorpusMaxAccumulateBytes, cfg.CorpusMaxRecordBytes
	if def, ok := findModuleDef(module); ok {
		if def.DefaultMaxAccumulateBytes > 0 && acc == 0 {
			acc = def.DefaultMaxAccumulateBytes
		}
		if def.DefaultMaxRecordBytes > 0 && rec == 0 {
			rec = def.DefaultMaxRecordBytes
		}
	}
	if mc, ok := cfg.Modules[module]; ok {
		if mc.MaxAccumulateBytes > 0 {
			acc = mc.MaxAccumulateBytes
		}
		if mc.MaxRecordBytes > 0 {
			rec = mc.MaxRecordBytes
		}
	}
	return acc, rec
}

func (g *RedisMemoryGuard) priorityOf(module string, cfg RedisMemoryGuardConfig) int {
	// critical 内置模块忽略后台 priority 覆盖
	for _, m := range BuiltinModules() {
		if m.ID == module {
			if m.Critical {
				return m.DefaultPriority
			}
			if mc, ok := cfg.Modules[module]; ok {
				return mc.Priority
			}
			return m.DefaultPriority
		}
	}
	if mc, ok := cfg.Modules[module]; ok {
		return mc.Priority
	}
	return 0
}

func (g *RedisMemoryGuard) currentLevel(cfg RedisMemoryGuardConfig) (string, bool) {
	sampledAt := g.sampledAt.Load()
	now := time.Now().UnixMilli()
	stale := sampledAt == 0 || now-sampledAt > int64(cfg.StaleAfterMs)
	g.stale.Store(stale)
	if stale {
		return levelHard, true
	}
	v, _ := g.level.Load().(string)
	if v == "" {
		return levelHard, true
	}
	return v, false
}

func (g *RedisMemoryGuard) incCounter(m *sync.Map, module string) {
	v, _ := m.LoadOrStore(module, &atomic.Int64{})
	v.(*atomic.Int64).Add(1)
}

// GetConfig 当前配置
func (g *RedisMemoryGuard) GetConfig() RedisMemoryGuardConfig {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.config
}

// SaveConfig 校验写入 DB + 广播
func (g *RedisMemoryGuard) SaveConfig(cfg RedisMemoryGuardConfig) error {
	if err := ValidateRedisMemoryGuardConfig(cfg); err != nil {
		return err
	}
	cfg = NormalizeRedisMemoryGuardConfig(cfg)
	if err := g.saveConfigToDB(cfg); err != nil {
		return err
	}
	g.mu.Lock()
	g.config = cfg
	g.mu.Unlock()
	if g.redis != nil {
		_ = g.redis.Publish(context.Background(), redisMemoryGuardRefreshCh, "updated").Err()
	}
	return nil
}

// GetSnapshot 运行时快照
func (g *RedisMemoryGuard) GetSnapshot() GuardSnapshot {
	g.mu.RLock()
	cfg := g.config
	g.mu.RUnlock()
	level, stale := g.currentLevel(cfg)
	sources, _ := g.levelSources.Load().([]string)
	if sources == nil {
		sources = []string{}
	}
	errStr, _ := g.lastSampleErr.Load().(string)
	snap := GuardSnapshot{
		Enabled:       cfg.Enabled,
		Mode:          cfg.Mode,
		Level:         level,
		LevelSources:  append([]string{}, sources...),
		Stale:         stale,
		SampledAt:     g.sampledAt.Load(),
		LastSampleErr: errStr,
		UsedMemory:    g.usedMemory.Load(),
		UsedMemoryRss: g.usedMemoryRss.Load(),
		MemAvailable:  g.memAvailable.Load(),
		BgsaveInProg:  g.bgsaveInProg.Load(),
		FragRatio:     float64FromBits(g.fragRatioBits.Load()),
		LimitBytes:    cfg.LimitBytes,
		SoftFloor:     cfg.SoftFloor,
		HardFloor:     cfg.HardFloor,
		CriticalFloor: cfg.CriticalFloor,
		Config:        cfg,
		Modules:       make([]ModuleSnapshot, 0, len(BuiltinModules())),
	}
	for _, m := range AllModules() {
		p := g.priorityOf(m.ID, cfg)
		ms := ModuleSnapshot{
			ID: m.ID, Biz: m.Biz, Label: m.Label, Priority: p, Critical: m.Critical,
			Allow:     loadCounter(&g.moduleAllow, m.ID),
			Deny:      loadCounter(&g.moduleDeny, m.ID),
			WouldDeny: loadCounter(&g.moduleWouldDeny, m.ID),
		}
		snap.Modules = append(snap.Modules, ms)
	}
	return snap
}

func loadCounter(m *sync.Map, module string) int64 {
	v, ok := m.Load(module)
	if !ok {
		return 0
	}
	return v.(*atomic.Int64).Load()
}

func float64FromBits(b uint64) float64 {
	return float64(b) / 1000.0
}

func float64ToBits(f float64) uint64 {
	if f < 0 {
		return 0
	}
	return uint64(f * 1000)
}

func (g *RedisMemoryGuard) sampleLoop() {
	defer g.wg.Done()
	g.sampleOnce()
	for {
		g.mu.RLock()
		interval := time.Duration(g.config.SampleIntervalMs) * time.Millisecond
		g.mu.RUnlock()
		if interval < 500*time.Millisecond {
			interval = 500 * time.Millisecond
		}
		t := time.NewTimer(interval)
		select {
		case <-g.stopCh:
			t.Stop()
			return
		case <-t.C:
			g.sampleOnce()
		}
	}
}

func (g *RedisMemoryGuard) sampleOnce() {
	if g.redis == nil {
		g.lastSampleErr.Store("redis nil")
		return
	}
	g.mu.RLock()
	cfg := g.config
	g.mu.RUnlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.SampleTimeoutMs)*time.Millisecond)
	defer cancel()

	memInfo, err1 := g.redis.Info(ctx, "memory").Result()
	persInfo, err2 := g.redis.Info(ctx, "persistence").Result()
	if err1 != nil {
		g.lastSampleErr.Store(err1.Error())
		return
	}
	if err2 != nil {
		// persistence 失败不阻断,当 bgsave=false
		persInfo = ""
	}

	infoMap := parseRedisInfo(memInfo)
	for k, v := range parseRedisInfo(persInfo) {
		infoMap[k] = v
	}

	used, _ := strconv.ParseInt(infoMap["used_memory"], 10, 64)
	rss, _ := strconv.ParseInt(infoMap["used_memory_rss"], 10, 64)
	frag, _ := strconv.ParseFloat(infoMap["mem_fragmentation_ratio"], 64)
	bgsave := infoMap["rdb_bgsave_in_progress"] == "1"
	avail := readMemAvailableBytes()

	g.usedMemory.Store(used)
	g.usedMemoryRss.Store(rss)
	g.memAvailable.Store(int64(avail))
	g.bgsaveInProg.Store(bgsave)
	g.fragRatioBits.Store(float64ToBits(frag))
	g.sampledAt.Store(time.Now().UnixMilli())
	g.lastSampleErr.Store("")
	g.stale.Store(false)

	level, sources := synthesizeLevel(cfg, used, rss, int64(avail), bgsave)
	g.level.Store(level)
	g.levelSources.Store(sources)
}

func synthesizeLevel(cfg RedisMemoryGuardConfig, used, rss, memAvail int64, bgsave bool) (string, []string) {
	rank := func(l string) int {
		switch l {
		case levelHard:
			return 2
		case levelSoft:
			return 1
		default:
			return 0
		}
	}
	best := levelOK
	var sources []string
	lift := func(l, src string) {
		if rank(l) > rank(best) {
			best = l
		}
		if rank(l) > 0 {
			sources = append(sources, src)
		}
	}

	softTh := int64(float64(cfg.LimitBytes) * cfg.SoftRatio)
	hardTh := int64(float64(cfg.LimitBytes) * cfg.HardRatio)

	usedLevel := levelOK
	if used >= hardTh {
		usedLevel = levelHard
	} else if used >= softTh {
		usedLevel = levelSoft
	}
	lift(usedLevel, "used_memory")

	rssLevel := levelOK
	if rss >= hardTh {
		rssLevel = levelHard
	} else if rss >= softTh {
		rssLevel = levelSoft
	}
	lift(rssLevel, "used_memory_rss")

	if memAvail > 0 {
		if memAvail < cfg.SysAvailHardBytes {
			lift(levelHard, "mem_available")
		} else if memAvail < cfg.SysAvailSoftBytes {
			lift(levelSoft, "mem_available")
		}
	}

	if bgsave {
		liftSoftTh := int64(float64(cfg.LimitBytes) * cfg.SoftRatio * cfg.BgsaveLiftRatio)
		if used >= softTh || rss >= softTh {
			lift(levelHard, "bgsave")
		} else if used >= liftSoftTh || rss >= liftSoftTh {
			lift(levelSoft, "bgsave")
		}
	}

	if len(sources) == 0 {
		sources = []string{"ok"}
	}
	return best, sources
}

// IsHardEnforce consumer 判断 hard+enforce
func (g *RedisMemoryGuard) IsHardEnforce() bool {
	if g == nil {
		return false
	}
	g.mu.RLock()
	cfg := g.config
	g.mu.RUnlock()
	if !cfg.Enabled || cfg.Mode != "enforce" {
		return false
	}
	level, stale := g.currentLevel(cfg)
	return stale || level == levelHard
}

// IsHardEnforceGlobal 包级
func IsHardEnforceGlobal() bool {
	g := globalRedisMemoryGuard.Load()
	if g == nil {
		return false
	}
	return g.IsHardEnforce()
}

func readMemAvailableBytes() uint64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		if fields[0] == "MemAvailable:" {
			v, _ := strconv.ParseUint(fields[1], 10, 64)
			return v * 1024
		}
	}
	return 0
}

// 配置持久化读写由 app 接线注入(配置行暂存 biz_relay_config):base 不 import biz,避免依赖方向反转
var (
	redisMemoryGuardStoreMu    sync.RWMutex
	redisMemoryGuardLoadConfig func(configKey string) (map[string]interface{}, error)
	redisMemoryGuardSaveConfig func(configKey, description string, configJSON map[string]interface{}) error
)

// SetRedisMemoryGuardConfigStore app 启动时(base.RegisterRoutes 之前)注入配置读取/写入回调.
// load 返回 nil map 表示无配置行或 config_json 为空;未注入时读按"读不到配置"沿用默认值,写返回错误
func SetRedisMemoryGuardConfigStore(
	load func(configKey string) (map[string]interface{}, error),
	save func(configKey, description string, configJSON map[string]interface{}) error,
) {
	redisMemoryGuardStoreMu.Lock()
	redisMemoryGuardLoadConfig = load
	redisMemoryGuardSaveConfig = save
	redisMemoryGuardStoreMu.Unlock()
}

func (g *RedisMemoryGuard) loadConfig() {
	redisMemoryGuardStoreMu.RLock()
	load := redisMemoryGuardLoadConfig
	redisMemoryGuardStoreMu.RUnlock()
	if load == nil {
		return
	}
	configJSON, err := load(redisMemoryGuardConfigKey)
	if err != nil {
		logger.L.Warnf("[RedisMemoryGuard] 读取配置失败,沿用当前配置 configKey=%s err=%v", redisMemoryGuardConfigKey, err)
		return
	}
	if configJSON == nil {
		return
	}
	data, err := json.Marshal(configJSON)
	if err != nil {
		return
	}
	cfg := defaultRedisMemoryGuardConfig()
	if json.Unmarshal(data, &cfg) != nil {
		return
	}
	cfg = NormalizeRedisMemoryGuardConfig(cfg)
	g.mu.Lock()
	g.config = cfg
	g.mu.Unlock()
}

func (g *RedisMemoryGuard) saveConfigToDB(cfg RedisMemoryGuardConfig) error {
	redisMemoryGuardStoreMu.RLock()
	save := redisMemoryGuardSaveConfig
	redisMemoryGuardStoreMu.RUnlock()
	if save == nil {
		return fmt.Errorf("redis memory guard config store not registered")
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var jsonMap map[string]interface{}
	if err := json.Unmarshal(data, &jsonMap); err != nil {
		return err
	}
	return save(redisMemoryGuardConfigKey, "应用级 Redis 内存护栏", jsonMap)
}

func (g *RedisMemoryGuard) subscribeConfigRefresh() {
	defer g.wg.Done()
	if g.redis == nil {
		return
	}
	ctx := context.Background()
	sub := g.redis.Subscribe(ctx, redisMemoryGuardRefreshCh)
	defer sub.Close()
	ch := sub.Channel()
	for {
		select {
		case <-g.stopCh:
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			g.loadConfig()
			logger.L.Info("[RedisMemoryGuard] config reloaded via pub/sub")
		}
	}
}
