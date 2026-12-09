package base

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http"
	"terax_server/pkg/apperr"
	"terax_server/pkg/tracehdr"
	"sync/atomic"
	"time"
)

// ApiStatsRecorder API 请求统计采集口。
type ApiStatsRecorder interface {
	RecordApiRequest(method, path string, duration time.Duration, statusCode int)
	RecordSlowRequest(method, path string, duration time.Duration, statusCode int, ip string)
	RecordApiError(method, path string, statusCode int, duration time.Duration, ip string)
}

// apiStatsRecorder 注入的采集器;未注入时中间件是纯 pass-through
var apiStatsRecorder atomic.Value

type ApiFailureRecord struct {
	Timestamp       time.Time
	Method          string
	Path            string
	Route           string
	StatusCode      int
	BusinessCode    int
	Duration        time.Duration
	IP              string
	UserAgent       string
	TraceID         string
	ClientRequestID string
	Message         string
	Stack           string
}

type ApiFailureRecorder interface{ RecordApiFailure(ApiFailureRecord) }
type apiFailureRecorderValue struct{ recorder ApiFailureRecorder }

var apiFailureRecorder atomic.Value

func SetApiFailureRecorder(recorder ApiFailureRecorder) {
	apiFailureRecorder.Store(apiFailureRecorderValue{recorder: recorder})
}

type apiFailureWriter struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *apiFailureWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *apiFailureWriter) Write(data []byte) (int, error) {
	if w.Status() >= 400 && w.body.Len() < 4096 {
		preview := data
		left := 4096 - w.body.Len()
		if len(preview) > left {
			preview = preview[:left]
		}
		w.body.Write(preview)
	}
	return w.ResponseWriter.Write(data)
}

func (w *apiFailureWriter) WriteString(data string) (int, error) {
	if w.Status() >= 400 && w.body.Len() < 4096 {
		preview := data
		if len(preview) > 4096-w.body.Len() {
			preview = preview[:4096-w.body.Len()]
		}
		w.body.WriteString(preview)
	}
	return w.ResponseWriter.WriteString(data)
}

// SetApiStatsRecorder 注入 API 请求统计采集器
func SetApiStatsRecorder(recorder ApiStatsRecorder) { apiStatsRecorder.Store(recorder) }

// ApiStats 全局 API 请求与错误统计中间件。
func ApiStats() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		writer := &apiFailureWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		c.Next()

		failureValue, _ := apiFailureRecorder.Load().(apiFailureRecorderValue)
		failureSink := failureValue.recorder
		details, _ := c.Get(apperr.ObservabilityFailureKey)
		status := c.Writer.Status()
		shouldObserveFailure := status >= 400 || details != nil
		if failureSink != nil && shouldObserveFailure {
			record := ApiFailureRecord{
				Timestamp: time.Now().UTC(), Method: c.Request.Method, Path: c.Request.URL.Path,
				Route: c.FullPath(), StatusCode: c.Writer.Status(), Duration: time.Since(start),
				IP: c.ClientIP(), UserAgent: c.Request.UserAgent(),
				TraceID: c.Writer.Header().Get(tracehdr.Header), ClientRequestID: c.GetHeader("X-Client-Request-Id"),
			}
			var payload struct {
				Code    int    `json:"code"`
				Msg     string `json:"msg"`
				Message string `json:"message"`
				Error   struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(writer.body.Bytes(), &payload) == nil {
				record.BusinessCode = payload.Code
				record.Message = payload.Msg
				if record.Message == "" {
					record.Message = payload.Message
				}
				if record.Message == "" {
					record.Message = payload.Error.Message
				}
			}
			if diagnostic, ok := details.(apperr.FailureDiagnostic); ok {
				record.Message, record.Stack, record.BusinessCode = diagnostic.Message, diagnostic.Stack, diagnostic.BusinessCode
			}
			failureSink.RecordApiFailure(record)
		}

		recorder, _ := apiStatsRecorder.Load().(ApiStatsRecorder)
		if recorder == nil {
			return
		}
		duration := time.Since(start)
		method := c.Request.Method
		path := c.Request.URL.Path
		ip := c.ClientIP()
		recorder.RecordApiRequest(method, path, duration, status)
		// 慢请求由全局阈值和豁免规则判定,错误请求按 >=400 记录.
		recorder.RecordSlowRequest(method, path, duration, status, ip)
		if status >= 400 {
			recorder.RecordApiError(method, path, status, duration, ip)
		}
	}
}
