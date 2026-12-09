package base

import (
	"context"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"strconv"
	"sync"
	"time"
)

// 面板限流 Redis key / TTL / Lua -- Go 侧唯一定义处.
// DEC_20260728_000000 放 base/middleware:跨业务域共用,避免域间导入;relay rediskey 仅 re-export.

// PanelRateLimitTTL 固定窗口 TTL(秒);仅窗口首请求设,窗口内不刷
const PanelRateLimitTTL = 60

// PanelRateLimitKey 面板限流固定窗口计数;subject 是用户身份非 IP
func PanelRateLimitKey(scope, subject, minuteKey string) string {
	return fmt.Sprintf("terax:panel:rl:%s:%s:%s", scope, subject, minuteKey)
}

// LuaPanelRateLimit 两档固定窗口一次原子检查+递增;先判后增,超限两档都不计数
const LuaPanelRateLimit = `
local globalLimit = tonumber(ARGV[1])
local heavyLimit = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
local gCur = 0
local hCur = 0
if globalLimit > 0 then
  gCur = tonumber(redis.call('GET', KEYS[1]) or '0')
  if gCur + 1 > globalLimit then
    return {0, 'global', gCur, globalLimit}
  end
end
if heavyLimit > 0 then
  hCur = tonumber(redis.call('GET', KEYS[2]) or '0')
  if hCur + 1 > heavyLimit then
    return {0, 'heavy', hCur, heavyLimit}
  end
end
if globalLimit > 0 then
  gCur = redis.call('INCR', KEYS[1])
  if redis.call('TTL', KEYS[1]) == -1 then
    redis.call('EXPIRE', KEYS[1], ttl)
  end
end
if heavyLimit > 0 then
  hCur = redis.call('INCR', KEYS[2])
  if redis.call('TTL', KEYS[2]) == -1 then
    redis.call('EXPIRE', KEYS[2], ttl)
  end
end
return {1, '', gCur, globalLimit}
`

// 面板接口限流(按用户维度,对齐 NestJS PanelRateLimitGuard).
// DEC_20260728_000000 Redis+Lua 原子;Redis 异常 fail-closed 返 500.
// DEC_20260728_000000 panelRateLimitGlobalCountedKey:组级+路由级各进一次,保证 global 每请求只扣一次
const panelRateLimitGlobalCountedKey = "_panel_rl_global_counted"

// PanelRateLimitConfig 面板限流阈值快照
type PanelRateLimitConfig struct {
	Enabled     bool
	UserRPM     int
	HeavyRPM    int
	ExemptAdmin bool
}

// 配置读取器由 app 接线注入(读 biz_config + 按声明 type 解析):middleware 包不直连 DB,避免依赖方向反转
var (
	panelRateLimitCfgMu     sync.RWMutex
	panelRateLimitCfg       PanelRateLimitConfig
	panelRateLimitCfgAt     time.Time
	panelRateLimitCfgLoader func() PanelRateLimitConfig
)

// SetPanelRateLimitConfigLoader app 启动时注入配置读取器
func SetPanelRateLimitConfigLoader(loader func() PanelRateLimitConfig) {
	panelRateLimitCfgMu.Lock()
	panelRateLimitCfgLoader = loader
	panelRateLimitCfgAt = time.Time{} // 强制下次重载
	panelRateLimitCfgMu.Unlock()
}

// InvalidatePanelRateLimitConfig 配置保存后失效(对齐 NestJS invalidatePanelRateLimitCache)
func InvalidatePanelRateLimitConfig() {
	panelRateLimitCfgMu.Lock()
	panelRateLimitCfgAt = time.Time{}
	panelRateLimitCfgMu.Unlock()
}

func loadPanelRateLimitConfig() PanelRateLimitConfig {
	panelRateLimitCfgMu.RLock()
	cfg, at, loader := panelRateLimitCfg, panelRateLimitCfgAt, panelRateLimitCfgLoader
	panelRateLimitCfgMu.RUnlock()
	if loader == nil {
		return PanelRateLimitConfig{} // 未接线即不限流(Enabled=false)
	}
	if !at.IsZero() && time.Since(at) < 60*time.Second {
		return cfg
	}
	fresh := loader()
	panelRateLimitCfgMu.Lock()
	panelRateLimitCfg, panelRateLimitCfgAt = fresh, time.Now()
	panelRateLimitCfgMu.Unlock()
	return fresh
}

// PanelRateLimit 面板限流中间件.heavy=true 表示该路由是重聚合端点(额外吃 heavy 档,与 global 叠加)
func PanelRateLimit(heavy bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := loadPanelRateLimitConfig()
		if !cfg.Enabled {
			c.Next()
			return
		}
		subject, isAdmin := panelRateLimitSubject(c)
		if subject == "" {
			// 无认证主体:认证中间件缺位的形态,不由限流层替它兜底(真未认证请求会被认证层拒)
			c.Next()
			return
		}
		if cfg.ExemptAdmin && isAdmin {
			c.Next()
			return
		}

		// DEC_20260728_000000 每请求只许扣一次 global:本中间件同时挂在[认证组]与[重聚合路由]上.
		// 解法:用 ctx 标记记住本请求已扣过 global,第二次进来只结算 heavy.
		globalCounted := false
		if v, ok := c.Get(panelRateLimitGlobalCountedKey); ok {
			globalCounted, _ = v.(bool)
		}
		globalLimit := cfg.UserRPM
		if globalCounted {
			globalLimit = 0 // 本请求已扣过 global,本次只结算 heavy
		}
		heavyLimit := 0
		if heavy {
			heavyLimit = cfg.HeavyRPM
		}
		if globalLimit <= 0 && heavyLimit <= 0 {
			c.Next()
			return
		}

		minuteKey := strconv.FormatInt(time.Now().Unix()/60, 10)
		globalKey := PanelRateLimitKey("global", subject, minuteKey)
		heavyKey := PanelRateLimitKey("heavy", subject, minuteKey)

		res, err := rds.Client.Eval(context.Background(), LuaPanelRateLimit,
			[]string{globalKey, heavyKey},
			globalLimit, heavyLimit, PanelRateLimitTTL).Slice()
		if err != nil {
			// 不 fail-open:Redis 异常按 500 拒绝(保护 DB 的防线不能在最需要时撤掉)
			logger.L.Errorf("[PanelRateLimit] Redis 计数失败,拒绝本次请求: subject=%s err=%v", subject, err)
			response.FailStatus(c, http.StatusInternalServerError, 500, "限流服务暂时不可用,请稍后重试")
			c.Abort()
			return
		}
		if len(res) > 0 {
			if allowed, _ := res[0].(int64); allowed == 1 {
				// 本次真扣了 global 才置标记(globalLimit>0 即本次结算了 global),供路由级第二次调用识别
				if globalLimit > 0 {
					c.Set(panelRateLimitGlobalCountedKey, true)
				}
				c.Next()
				return
			}
		}
		scopeLabel := "面板"
		if len(res) > 1 {
			if s, _ := res[1].(string); s == "heavy" {
				scopeLabel = "重查询"
			}
		}
		// 429 而非 529:确定性的"你太快了",客户端应退避重试.
		// 带 Retry-After(固定窗口,最坏等到窗口末尾)
		retryAfter := PanelRateLimitTTL - int(time.Now().Unix()%60)
		if retryAfter < 1 {
			retryAfter = 1
		}
		c.Header("Retry-After", strconv.Itoa(retryAfter))
		response.FailStatus(c, http.StatusTooManyRequests, http.StatusTooManyRequests,
			fmt.Sprintf("%s接口请求过于频繁,请 %d 秒后重试", scopeLabel, retryAfter))
		c.Abort()
	}
}

// panelRateLimitSubject 解析限流主体（管理端系统用户）
func panelRateLimitSubject(c *gin.Context) (string, bool) {
	if v, ok := c.Get(CtxUserID); ok {
		switch id := v.(type) {
		case int:
			if id > 0 {
				return "sys:" + strconv.Itoa(id), true
			}
		case int64:
			if id > 0 {
				return "sys:" + strconv.FormatInt(id, 10), true
			}
		}
	}
	return "", false
}
