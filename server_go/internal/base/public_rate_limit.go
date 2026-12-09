package base

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"terax_server/config"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
)

// LuaIPRateLimit 原子固定窗口 IP 限流脚本：单次往返返回 {allowed(0/1), currentCount, ttlSeconds}。
var luaPublicIPRateLimit = redis.NewScript(`
local cur = redis.call('INCR', KEYS[1])
if cur == 1 then
	redis.call('EXPIRE', KEYS[1], ARGV[2])
end
local ttl = redis.call('TTL', KEYS[1])
if ttl < 0 then
	redis.call('EXPIRE', KEYS[1], ARGV[2])
	ttl = tonumber(ARGV[2])
end
if cur > tonumber(ARGV[1]) then
	return {0, cur, ttl}
end
return {1, cur, ttl}
`)

type ipRateWindow struct {
	count   int
	resetAt time.Time
}

type ipRateLimiter struct {
	scope         string
	limit         int
	window        time.Duration
	skipInDev     bool
	maxMemEntries int

	mu      sync.Mutex
	windows map[string]*ipRateWindow
}

// PublicRateLimit 面向公网读/计算接口的按 IP 分级限流中间件（生产与单测强制生效，development 跳过以避免热重载误触发）。
func PublicRateLimit(scope string, limit int, windowSec int) gin.HandlerFunc {
	return newIPRateLimiter(scope, limit, windowSec, true).middleware()
}

// PublicRateLimitStrict 面向公网写库/整库快照下载等高敏入口的强限流中间件（全环境生效）。
func PublicRateLimitStrict(scope string, limit int, windowSec int) gin.HandlerFunc {
	return newIPRateLimiter(scope, limit, windowSec, false).middleware()
}

func newIPRateLimiter(scope string, limit int, windowSec int, skipInDev bool) *ipRateLimiter {
	if limit <= 0 {
		limit = 60
	}
	if windowSec <= 0 {
		windowSec = 60
	}
	return &ipRateLimiter{
		scope:         scope,
		limit:         limit,
		window:        time.Duration(windowSec) * time.Second,
		skipInDev:     skipInDev,
		maxMemEntries: 20000,
		windows:       make(map[string]*ipRateWindow),
	}
}

func (l *ipRateLimiter) middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if l.skipInDev && config.C.App.Env == "development" {
			c.Next()
			return
		}
		ip := c.ClientIP()
		if ip == "" {
			ip = "unknown"
		}
		allowed, count, retryAfterSec := l.allow(c.Request.Context(), ip, time.Now())
		rem := l.limit - count
		if rem < 0 {
			rem = 0
		}
		c.Header("X-RateLimit-Limit", strconv.Itoa(l.limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(rem))
		if !allowed {
			if retryAfterSec <= 0 {
				retryAfterSec = 1
			}
			c.Header("Retry-After", strconv.Itoa(retryAfterSec))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, response.Result{
				Code: http.StatusTooManyRequests,
				Msg:  "请求过于频繁，请稍后重试",
			})
			return
		}
		c.Next()
	}
}

func (l *ipRateLimiter) allow(ctx context.Context, ip string, now time.Time) (allowed bool, count int, retryAfterSec int) {
	if rds.Client != nil {
		bucket := now.Unix() / int64(l.window.Seconds())
		key := fmt.Sprintf("terax:pubrl:%s:%s:%d", l.scope, ip, bucket)
		res, err := luaPublicIPRateLimit.Run(ctx, rds.Client, []string{key}, l.limit, int(l.window.Seconds())).Int64Slice()
		if err == nil && len(res) == 3 {
			return res[0] == 1, int(res[1]), int(res[2])
		}
	}
	return l.allowMemory(ip, now)
}

func (l *ipRateLimiter) allowMemory(ip string, now time.Time) (allowed bool, count int, retryAfterSec int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// 未过期计数不可淘汰；耗尽额度后饱和计数，避免持续请求导致整数溢出。
	if ent, ok := l.windows[ip]; ok && now.Before(ent.resetAt) {
		remSec := int(ent.resetAt.Sub(now).Seconds()) + 1
		if remSec < 1 {
			remSec = 1
		}
		if ent.count >= l.limit {
			return false, ent.count, remSec
		}
		ent.count++
		return true, ent.count, remSec
	}

	// 仅回收已过期窗口；满容时拒绝新 IP，避免轮换 IP 重置尚未耗尽的额度。
	if len(l.windows) >= l.maxMemEntries {
		for k, w := range l.windows {
			if !now.Before(w.resetAt) {
				delete(l.windows, k)
			}
		}
		if len(l.windows) >= l.maxMemEntries {
			remSec := int(l.window.Seconds())
			if remSec < 1 {
				remSec = 1
			}
			return false, l.limit, remSec
		}
	}

	l.windows[ip] = &ipRateWindow{count: 1, resetAt: now.Add(l.window)}
	return true, 1, int(l.window.Seconds())
}
