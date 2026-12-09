package base

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"terax_server/pkg/logger"
	"terax_server/pkg/tracehdr"
	"terax_server/pkg/utils"
)

var logInterceptorLog = logger.Named("LogInterceptor")

const respBodyCap = 4096
const reqBodyLogLimit = 10240

type requestBodyCapture struct {
	io.ReadCloser
	prefix []byte
}

func (r *requestBodyCapture) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if remaining := reqBodyLogLimit + 1 - len(r.prefix); remaining > 0 && n > 0 {
		r.prefix = append(r.prefix, p[:min(n, remaining)]...)
	}
	return n, err
}

func (r *requestBodyCapture) logText() string {
	if len(r.prefix) > reqBodyLogLimit {
		return string(logger.TrimIncompleteUTF8Tail(r.prefix[:reqBodyLogLimit]))
	}
	return string(r.prefix)
}

type responseBodyWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer // 仅 debug 时分配(承载响应体日志),非 debug 为 nil
	// localReject: 本地门禁拒绝(sendReject/sendErrorWithCode)经此 writer 置位.
	// 这类拒绝可能被 clientErrorCode cloak 成 5xx(如 auth_failed/no_candidate -> 503),
	// 是确定性关卡拒绝而非真上游故障,defer 据此把它从 error 降为 warn,避免淹没真正的 5xx.
	localReject bool
}

// MarkLocalReject 由本地拒绝出口经鸭子类型接口断言调用(service 层无需 import 本包),标记本次响应为本地门禁拒绝.
func (w *responseBodyWriter) MarkLocalReject() { w.localReject = true }

func (w *responseBodyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *responseBodyWriter) Write(b []byte) (int, error) {
	if w.body != nil && w.body.Len() < respBodyCap {
		remain := respBodyCap - w.body.Len()
		if len(b) <= remain {
			w.body.Write(b)
		} else {
			w.body.Write(b[:remain])
		}
	}
	return w.ResponseWriter.Write(b)
}

func (w *responseBodyWriter) WriteString(s string) (int, error) {
	if w.body != nil && w.body.Len() < respBodyCap {
		remain := respBodyCap - w.body.Len()
		if len(s) <= remain {
			w.body.WriteString(s)
		} else {
			w.body.WriteString(s[:remain])
		}
	}
	return w.ResponseWriter.WriteString(s)
}

func isTextualContentType(ct string) bool {
	if ct == "" {
		return true
	}
	ct = strings.ToLower(ct)
	if strings.Contains(ct, "octet-stream") || strings.Contains(ct, "event-stream") ||
		strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "audio/") ||
		strings.HasPrefix(ct, "video/") || strings.Contains(ct, "zip") ||
		strings.Contains(ct, "protobuf") || strings.Contains(ct, "grpc") {
		return false
	}
	return true
}

func isJSONLikeRequest(ct string) bool {
	return ct == "" || strings.Contains(ct, "json") || strings.Contains(ct, "text/plain") || strings.Contains(ct, "form-urlencoded")
}

func isSensitiveQueryParam(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, kw := range []string{"token", "key", "secret", "password", "passwd", "code", "state", "signature", "sig", "ticket", "auth", "credential"} {
		if lower == kw || strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func sanitizeAccessURI(u *url.URL) string {
	if u == nil {
		return ""
	}
	if u.RawQuery == "" {
		return u.Path
	}
	q := u.Query()
	for k := range q {
		if isSensitiveQueryParam(k) {
			q.Set(k, "[redacted]")
		}
	}
	return u.Path + "?" + q.Encode()
}

// LogInterceptor 请求日志中间件(对标 NestJS LogInterceptor)
func LogInterceptor() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		isDebug := logger.IsDebugEnabled()

		// 随下游实际读取捕获正文，不能在路由的体积/读取期限守卫之前抢读。
		var reqCapture *requestBodyCapture
		if isDebug && c.Request.Body != nil {
			ct := c.Request.Header.Get("Content-Type")
			if isJSONLikeRequest(ct) {
				reqCapture = &requestBodyCapture{ReadCloser: c.Request.Body}
				c.Request.Body = reqCapture
			}
		}

		// 始终包裹 writer 以承载 localReject 标记(body buffer 仅 debug 分配,非 debug 零额外开销)
		var respBody *bytes.Buffer
		if isDebug {
			respBody = bytes.NewBuffer(make([]byte, 0, 512))
		}
		respWriter := &responseBodyWriter{body: respBody, ResponseWriter: c.Writer}
		c.Writer = respWriter

		defer func() {
			var reqBody string
			if reqCapture != nil {
				reqBody = reqCapture.logText()
			}
			duration := time.Since(start).Milliseconds()
			status := c.Writer.Status()
			method := c.Request.Method
			path := sanitizeAccessURI(c.Request.URL)
			ip := c.ClientIP()
			accessLines := 0

			skipHighFreqAccessLog := status == 200 && logger.IsHighFrequencyPollPath(c.Request.URL.Path)

			if !skipHighFreqAccessLog {
				extra := fmt.Sprintf(" | %dms | %s", duration, ip)
				if traceID := c.Writer.Header().Get(tracehdr.Header); traceID != "" {
					extra += " | trace=" + traceID
				}
				var msg string
				if logger.IsCompactMode() {
					msg = logger.FormatBriefAccessMessage(status, method, path, extra, logger.BriefInterceptorAccessCols())
					accessLines = strings.Count(msg, "\n") + 1
				} else {
					msg = fmt.Sprintf("%d | %s %s%s", status, method, path, extra)
				}
				switch logger.ResolveAccessLogLevel(status, respWriter.localReject) {
				case logger.AccessLevelError:
					logInterceptorLog.ErrorNoStack(msg)
				case logger.AccessLevelWarn:
					logInterceptorLog.Warn(msg)
				default:
					logInterceptorLog.Info(msg)
				}
			}

			if isDebug {
				scrubbedReq := string(utils.ScrubSensitiveJSON([]byte(reqBody)))
				if logger.IsCompactMode() {
					if !skipHighFreqAccessLog {
						reqLine := logger.FormatBriefSingleLine(buildCompactParamsStr(c, scrubbedReq), logger.BriefInterceptorBodyCols(), true)
						resLine := ""
						if respWriter != nil && respWriter.body != nil && respWriter.body.Len() > 0 && isTextualContentType(c.Writer.Header().Get("Content-Type")) {
							resLine = logger.FormatBriefSingleLine(string(utils.ScrubSensitiveJSON(respWriter.body.Bytes())), logger.BriefInterceptorBodyCols(), false)
						}
						for _, line := range logger.FormatBriefBodyMessages(reqLine, resLine, 3-accessLines, logger.BriefInterceptorAccessCols()) {
							logInterceptorLog.Debug(line)
						}
					}
				} else {
					paramsStr := buildParamsStr(c, scrubbedReq)
					logInterceptorLog.Debugf("=> %s", utils.TruncateRunesEllipsis(paramsStr, 2000))

					if respWriter.body != nil && respWriter.body.Len() > 0 {
						respCT := c.Writer.Header().Get("Content-Type")
						if isTextualContentType(respCT) {
							respText := string(utils.ScrubSensitiveJSON(logger.TrimIncompleteUTF8Tail(respWriter.body.Bytes())))
							logInterceptorLog.Debugf("<= %s", utils.TruncateRunesEllipsis(respText, 2000))
						}
					}
				}
			}
		}()

		c.Next()
	}
}

func buildParamsStr(c *gin.Context, body string) string {
	params := make(map[string]string)
	for _, p := range c.Params {
		params[p.Key] = p.Value
	}
	query := make(map[string]interface{})
	for k, v := range c.Request.URL.Query() {
		if len(v) == 1 {
			query[k] = v[0]
		} else {
			query[k] = v
		}
	}

	result := map[string]interface{}{
		"params": params,
		"query":  query,
	}
	if body != "" {
		var bodyObj interface{}
		if json.Unmarshal([]byte(body), &bodyObj) == nil {
			result["body"] = bodyObj
		} else {
			result["body"] = body
		}
	}
	b, _ := json.Marshal(result)
	return string(b)
}

// buildCompactParamsStr 简约模式仅序列化非空的 params/query/body; 全空时返回空串以省略无意义的 => 行.
func buildCompactParamsStr(c *gin.Context, body string) string {
	result := make(map[string]interface{}, 3)
	if len(c.Params) > 0 {
		params := make(map[string]string, len(c.Params))
		for _, p := range c.Params {
			params[p.Key] = p.Value
		}
		result["params"] = params
	}
	if rawQuery := c.Request.URL.Query(); len(rawQuery) > 0 {
		query := make(map[string]interface{}, len(rawQuery))
		for k, v := range rawQuery {
			if isSensitiveQueryParam(k) {
				query[k] = "[redacted]"
				continue
			}
			if len(v) == 1 {
				query[k] = v[0]
			} else {
				query[k] = v
			}
		}
		result["query"] = query
	}
	if body != "" {
		var bodyObj interface{}
		if json.Unmarshal([]byte(body), &bodyObj) == nil {
			if m, ok := bodyObj.(map[string]interface{}); !ok || len(m) > 0 {
				result["body"] = bodyObj
			}
		} else {
			result["body"] = body
		}
	}
	if len(result) == 0 {
		return ""
	}
	b, _ := json.Marshal(result)
	return string(b)
}
