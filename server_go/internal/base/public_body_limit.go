package base

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"terax_server/pkg/response"
)

const (
	DefaultPublicMaxBodyBytes    int64 = 64 << 10
	DefaultPublicBodyReadTimeout       = 8 * time.Second
	publicBodyContextKey               = "terax.public_json_body"
)

var errPublicBodyReadControl = errors.New("请求体读取期限不可用")

// PublicBodyLimit 只约束挂载它的公网 JSON 路由，在业务处理前限时读完全部正文。
func PublicBodyLimit(maxBytes int64) gin.HandlerFunc {
	return publicBodyLimit(maxBytes, DefaultPublicBodyReadTimeout)
}

func publicBodyLimit(maxBytes int64, readTimeout time.Duration) gin.HandlerFunc {
	if maxBytes <= 0 {
		maxBytes = DefaultPublicMaxBodyBytes
	}
	if readTimeout <= 0 {
		readTimeout = DefaultPublicBodyReadTimeout
	}
	return func(c *gin.Context) {
		if !loadPublicBody(c, maxBytes, readTimeout) {
			return
		}
		c.Next()
	}
}

func loadPublicBody(c *gin.Context, maxBytes int64, readTimeout time.Duration) bool {
	if c.Request.ContentLength > maxBytes {
		closePublicBodyConnection(c)
		abortPublicBody(c, http.StatusRequestEntityTooLarge, "请求体过大，已拒绝处理")
		return false
	}
	body, err := readPublicBody(c, maxBytes, readTimeout)
	if err != nil {
		var maxErr *http.MaxBytesError
		var netErr net.Error
		switch {
		case errors.Is(err, errPublicBodyReadControl):
			abortPublicBody(c, http.StatusServiceUnavailable, "请求体读取保护暂不可用")
		case errors.As(err, &maxErr):
			abortPublicBody(c, http.StatusRequestEntityTooLarge, "请求体过大，已拒绝处理")
		case errors.As(err, &netErr) && netErr.Timeout():
			abortPublicBody(c, http.StatusRequestTimeout, "请求体读取超时")
		default:
			abortPublicBody(c, http.StatusBadRequest, "请求体读取失败")
		}
		return false
	}
	c.Set(publicBodyContextKey, body)
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	return true
}

func readPublicBody(c *gin.Context, maxBytes int64, readTimeout time.Duration) ([]byte, error) {
	body := c.Request.Body
	if body == nil {
		body = http.NoBody
	}
	rc := http.NewResponseController(c.Writer)
	if err := rc.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		closePublicBodyConnection(c)
		return nil, fmt.Errorf("%w: %v", errPublicBodyReadControl, err)
	}

	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, body, maxBytes))
	if err != nil {
		closePublicBodyConnection(c)
	}
	_ = body.Close()
	if err == nil {
		// 正文已完整读完，业务计算和同连接的后续请求不受本次正文期限影响。
		if clearErr := rc.SetReadDeadline(time.Time{}); clearErr != nil {
			closePublicBodyConnection(c)
			return nil, fmt.Errorf("%w: %v", errPublicBodyReadControl, clearErr)
		}
	}
	return raw, err
}

func closePublicBodyConnection(c *gin.Context) {
	// 提前拒绝时也阻止 net/http 在响应/收尾阶段继续等待未发送的正文。
	deadline := time.Now()
	if err := http.NewResponseController(c.Writer).SetReadDeadline(deadline); err != nil && c.Request.ProtoMajor == 1 {
		// 不透明 writer 只能拒绝，不能安全读取正文；可信连接用于终止 HTTP/1 的收尾 drain。
		if conn := requestConnection(c.Request.Context()); conn != nil {
			_ = conn.SetReadDeadline(deadline)
		}
	}
	c.Request.Close = true
	if c.Request.ProtoMajor == 1 {
		c.Header("Connection", "close")
	}
}

func abortPublicBody(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, response.Result{Code: status, Msg: message})
}

// BindPublicJSON 在验证完整单一 JSON 文档后仍使用 Gin 的绑定器，保留字段校验规则。
func BindPublicJSON(c *gin.Context, dst any) bool {
	value, exists := c.Get(publicBodyContextKey)
	if !exists {
		if !loadPublicBody(c, DefaultPublicMaxBodyBytes, DefaultPublicBodyReadTimeout) {
			return false
		}
		value, _ = c.Get(publicBodyContextKey)
	}
	body, ok := value.([]byte)
	if !ok || !json.Valid(body) {
		abortPublicBody(c, http.StatusBadRequest, "请求体必须包含一个完整 JSON 文档")
		return false
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	if err := c.ShouldBindJSON(dst); err != nil {
		abortPublicBody(c, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}
