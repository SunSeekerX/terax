package base

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"terax_server/pkg/server_timing"
	"strings"
	"sync"
	"time"
)

// 用户门户鉴权态 gin.Context key 统一取自同包 ctx_keys.go.
// ServerTiming 对 Admin/User UI 请求采集 DB/redis 耗时写 Server-Timing 头;enabled=false 零开销.
// DEC_20260715_125341 采集头触发采集,响应头仅鉴权后写入,防未鉴权泄露内部时序.
func ServerTiming(enabled bool) gin.HandlerFunc {
	if !enabled {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		if (!isAdminUIRequest(c) && !isUserUIRequest(c)) || c.Request == nil {
			c.Next()
			return
		}
		collector := server_timing.New(time.Now())
		c.Request = c.Request.WithContext(server_timing.WithCollector(c.Request.Context(), collector))
		writer := &serverTimingResponseWriter{ResponseWriter: c.Writer, context: c}
		c.Writer = writer
		c.Next()
		writer.finalize()
	}
}

type serverTimingResponseWriter struct {
	gin.ResponseWriter
	context *gin.Context
	once    sync.Once
}

func (w *serverTimingResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *serverTimingResponseWriter) WriteHeader(statusCode int) {
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *serverTimingResponseWriter) WriteHeaderNow() {
	w.finalize()
	w.ResponseWriter.WriteHeaderNow()
}

func (w *serverTimingResponseWriter) Write(data []byte) (int, error) {
	w.finalize()
	return w.ResponseWriter.Write(data)
}

func (w *serverTimingResponseWriter) WriteString(data string) (int, error) {
	w.finalize()
	return w.ResponseWriter.WriteString(data)
}

func (w *serverTimingResponseWriter) Flush() {
	w.finalize()
	w.ResponseWriter.Flush()
}

// finalize 幂等写头:Write/WriteHeaderNow/Flush 任一首次触发即写(响应体发出前必须已定头).
// 安全门禁:仅对已通过管理员鉴权的请求(JWTAuth 设 userId)写头--
// 防外部伪造采集头拿到 DB/redis 内部时序(信息泄露).公开路由(登录/注册)无鉴权态不写.
func (w *serverTimingResponseWriter) finalize() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		if !w.authed() {
			return // 未鉴权请求:不泄露时序
		}
		if value := server_timing.HeaderValue(w.context.Request.Context(), time.Now(), responseCacheStatus(w.context.Writer.Header())); value != "" {
			w.ResponseWriter.Header().Set(server_timing.HeaderName, value)
		}
	})
}

// authed 请求是否已通过管理端鉴权
func (w *serverTimingResponseWriter) authed() bool {
	_, ok := w.context.Get(CtxUserID)
	return ok
}

func isAdminUIRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	return strings.TrimSpace(c.GetHeader(server_timing.AdminUIHeader)) == "1"
}

func isUserUIRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	return strings.TrimSpace(c.GetHeader(server_timing.UserUIHeader)) == "1"
}

// responseCacheStatus 从响应头读缓存命中状态(与 NestJS/前端约定同名头),缺省 bypass
func responseCacheStatus(header http.Header) string {
	for _, name := range []string{"X-Snapshot-Cache", "X-Usage-Stats-Cache"} {
		switch strings.ToLower(strings.TrimSpace(header.Get(name))) {
		case "hit":
			return "hit"
		case "miss":
			return "miss"
		case "bypass":
			return "bypass"
		}
	}
	return "bypass"
}
