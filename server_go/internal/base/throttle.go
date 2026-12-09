package base

// Throttle 全局限流中间件：滑动窗口计数器，按"接口(方法+路由) + IP"限流，带容量保护与过期淘汰。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"terax_server/config"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
)

type windowEntry struct {
	count       int
	windowStart time.Time
}

const (
	maxThrottleEntries   = 20000
	maxRepeatSubmitBytes = 2 << 20 // 2 MiB
)

// Throttle: 同一"方法+路由+IP"在 windowSec 内最多 limit 次(key 含 FullPath, 跨接口独立计数)。
func Throttle(limit int, windowSec int) gin.HandlerFunc {
	windowDur := time.Duration(windowSec) * time.Second

	windows := make(map[string]*windowEntry)
	var windowsMu sync.Mutex

	go func() {
		for {
			time.Sleep(1 * time.Minute)
			windowsMu.Lock()
			now := time.Now()
			for k, entry := range windows {
				if now.Sub(entry.windowStart) > windowDur*2 {
					delete(windows, k)
				}
			}
			windowsMu.Unlock()
		}
	}()

	return func(c *gin.Context) {
		if config.C.App.Env == "development" {
			c.Next()
			return
		}

		ip := c.ClientIP()
		key := c.Request.Method + " " + c.FullPath() + "|" + ip
		now := time.Now()

		windowsMu.Lock()
		entry, exists := windows[key]
		if !exists || now.Sub(entry.windowStart) >= windowDur {
			if !exists && len(windows) >= maxThrottleEntries {
				for k, e := range windows {
					if now.Sub(e.windowStart) >= windowDur {
						delete(windows, k)
					}
				}
				if len(windows) >= maxThrottleEntries {
					windowsMu.Unlock()
					c.AbortWithStatusJSON(http.StatusTooManyRequests, response.Result{
						Code: http.StatusTooManyRequests,
						Msg:  "系统繁忙,请稍后重试",
					})
					return
				}
			}
			windows[key] = &windowEntry{count: 1, windowStart: now}
			windowsMu.Unlock()
			c.Next()
			return
		}

		entry.count++
		if entry.count > limit {
			windowsMu.Unlock()
			c.AbortWithStatusJSON(http.StatusTooManyRequests, response.Result{
				Code: http.StatusTooManyRequests,
				Msg:  "请求过于频繁,请稍后重试",
			})
			return
		}
		windowsMu.Unlock()

		c.Next()
	}
}

// RepeatSubmit 防重复提交: interval 秒内相同请求被拒绝（跳过 multipart，严格限制请求体大小防内存放大 DoS）。
func RepeatSubmit(interval int) gin.HandlerFunc {
	ttl := time.Duration(interval) * time.Second
	return func(c *gin.Context) {
		if c.GetBool("public") {
			c.Next()
			return
		}

		userID, _ := c.Get(CtxUserID)
		uid, _ := userID.(int)
		method := c.Request.Method
		path := c.Request.URL.Path

		hasher := sha256.New()
		_, _ = hasher.Write([]byte(method))
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(path))
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(c.Request.URL.RawQuery))
		_, _ = hasher.Write([]byte{0})

		isMultipart := strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data")
		if !isMultipart && c.Request.Body != nil {
			bodyBytes, err := io.ReadAll(io.LimitReader(c.Request.Body, maxRepeatSubmitBytes+1))
			if err != nil {
				response.Fail(c, "请求校验失败")
				c.Abort()
				return
			}
			if int64(len(bodyBytes)) > maxRepeatSubmitBytes {
				response.FailStatus(c, http.StatusRequestEntityTooLarge, http.StatusRequestEntityTooLarge, "请求体超出大小限制")
				c.Abort()
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			_, _ = hasher.Write(bodyBytes)
		}

		dataHash := hex.EncodeToString(hasher.Sum(nil))
		key := AdminRepeatSubmit(fmt.Sprintf("%d:%s:%s", uid, method, path))
		ctx := context.Background()

		stored, err := rds.Client.Get(ctx, key).Result()
		if err != nil && err != redis.Nil {
			response.Fail(c, "请求校验失败")
			c.Abort()
			return
		}
		if err == nil && stored == dataHash {
			response.Fail(c, "请求过于频繁,请稍后重试")
			c.Abort()
			return
		}

		if err := rds.Client.Set(ctx, key, dataHash, ttl).Err(); err != nil {
			response.Fail(c, "请求校验失败")
			c.Abort()
			return
		}
		c.Next()
	}
}
