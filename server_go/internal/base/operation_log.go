package base

// OperationLogInterceptor 操作审计日志
// 对标 NestJS OperationLogInterceptor (interceptors.ts:109-190)
// 记录增删改操作到 mon_oper_log 表

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"io"
	"terax_server/config"
	"terax_server/pkg/logger"
	"terax_server/pkg/response"
	"terax_server/pkg/utils"
	"strings"
	"time"
)

const (
	maxAuditCaptureBodyBytes   = 64 << 10 // 64 KiB 响应捕获上限
	maxAuditRequestBodyBytes   = 2 << 20  // 2 MiB 审计请求体上限
	operLogSuppressRespBodyKey = "__terax_operlog_suppress_resp_body"
)

// SuppressOperLogResponseBody 标记当前请求的响应体包含一次性高敏密钥（如诊断密钥轮换），
// 操作日志仅保留状态摘要，严禁将明文密钥写入 mon_oper_log.json_result。
func SuppressOperLogResponseBody(c *gin.Context) {
	if c != nil {
		c.Set(operLogSuppressRespBodyKey, true)
	}
}

func isSensitiveOperLogResponsePath(path string) bool {
	return strings.Contains(path, "/monitor/diagnostics/diag-key")
}

// responseCapture 捕获响应体的 ResponseWriter 包装（有界缓存防大响应体内存放大）
type responseCapture struct {
	gin.ResponseWriter
	body *bytes.Buffer
	hold bool
}

func (w *responseCapture) captureBytes(b []byte) {
	if w.hold {
		w.body.Write(b)
		return
	}
	if w.body.Len() < maxAuditCaptureBodyBytes {
		rem := maxAuditCaptureBodyBytes - w.body.Len()
		if len(b) > rem {
			w.body.Write(b[:rem])
		} else {
			w.body.Write(b)
		}
	}
}

func (w *responseCapture) Write(b []byte) (int, error) {
	w.captureBytes(b)
	if w.hold {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

func (w *responseCapture) WriteString(s string) (int, error) {
	w.captureBytes([]byte(s))
	if w.hold {
		return len(s), nil
	}
	return w.ResponseWriter.WriteString(s)
}

func (w *responseCapture) WriteHeaderNow() {
	if !w.hold {
		w.ResponseWriter.WriteHeaderNow()
	}
}

// OperationLog 操作日志中间件
// businessType 对齐 NestJS decorators.ts:53: "2"=新增 "3"=修改 "4"=删除 "5"=授权 "6"=导出 "7"=导入 "8"=强退 "9"=清空
func OperationLog(db *gorm.DB, title string, businessType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var security *SecurityAuditOperation
		outerManaged := c.GetBool("security_audit_middleware_active")
		if outerManaged {
			c.Set("security_audit_operlog_title", title)
			c.Set("security_audit_operlog_business_type", businessType)
		}
		bestEffort := strings.HasPrefix(apiAccessPath(c.Request.URL.Path, config.C.App.APIPrefix), "/monitor/online/") && c.Request.Method == "DELETE"
		if !outerManaged && securityOperation(c.Request.Method, apiAccessPath(c.Request.URL.Path, config.C.App.APIPrefix)) {
			var err error
			security, err = BeginRequestSecurityAudit(c, db, "operation_"+businessType, title, map[string]interface{}{"title": title, "businessType": businessType})
			if err != nil {
				if bestEffort {
					logger.L.Errorf("[SecurityAudit] 强退审计不可用,继续撤销访问: %+v", err)
				} else {
					logger.L.Errorf("[SecurityAudit] 关键操作被拒绝: %+v", err)
					response.ServiceUnavailable(c, "安全审计暂不可用,操作未执行")
					c.Abort()
					return
				}
			}
			c.Set("security_audit_operation", security)
		}
		// 读取请求体并恢复
		multipart := strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data")
		var bodyBytes []byte
		if !multipart && c.Request.Body != nil {
			var err error
			bodyBytes, err = io.ReadAll(io.LimitReader(c.Request.Body, maxAuditRequestBodyBytes+1))
			if err != nil {
				logger.L.Errorf("[OperationLog] read request body failed url=%s method=%s err=%v", c.Request.URL.Path, c.Request.Method, err)
				bodyBytes = nil
			} else if int64(len(bodyBytes)) > maxAuditRequestBodyBytes {
				response.FailStatus(c, 413, 413, "请求体超出大小限制")
				c.Abort()
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		}

		resource, permissionIDs := permissionAuditTargets(c, bodyBytes, nil)
		requestedChanges := securityAuditRequestedChanges(bodyBytes)
		c.Set("security_audit_requested_changes", requestedChanges)
		var permissionBefore *permissionAuditSnapshot
		if security != nil && !bestEffort {
			var err error
			if resource != "" {
				permissionBefore, err = permissionSnapshot(c.Request.Context(), db, resource, permissionIDs)
			}
			if err == nil {
				err = security.Finish(c.Request.Context(), "started", map[string]interface{}{"before": permissionBefore, "requestedChanges": requestedChanges})
			}
			if err != nil {
				logger.L.Errorf("[SecurityAudit] 权限变更前快照无法保存: %+v", err)
				response.ServiceUnavailable(c, "安全审计暂不可用,操作未执行")
				c.Abort()
				return
			}
		}

		// 包装 ResponseWriter 捕获响应体
		capture := &responseCapture{body: &bytes.Buffer{}, ResponseWriter: c.Writer, hold: security != nil && !bestEffort}
		c.Writer = capture

		c.Next()
		if security != nil {
			phase := "completed"
			if code, exists := c.Get(response.APIAccessBusinessCodeKey); c.Writer.Status() >= 400 || exists && code.(int) != 200 {
				phase = "failed"
			}
			detail := map[string]interface{}{"title": title, "businessType": businessType, "httpStatus": c.Writer.Status(), "requestedChanges": requestedChanges}
			if permissionBefore != nil {
				_, targetIDs := permissionAuditTargets(c, bodyBytes, capture.body.Bytes())
				after, err := permissionSnapshot(c.Request.Context(), db, resource, targetIDs)
				if err != nil {
					phase = "unknown"
					logger.L.Errorf("[SecurityAudit] 权限变更后快照读取失败: %+v", err)
				}
				detail["before"], detail["after"] = permissionBefore, after
				SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "permission_changed", "resource": resource, "targetIds": targetIDs, "before": permissionBefore, "after": after})
			}
			raw := c.GetString("security_audit_detail_full")
			if raw == "" {
				raw = c.GetString(apiAccessAuditDetailKey)
			}
			if raw != "" {
				detail["operation"] = json.RawMessage(raw)
				var snapshot struct {
					After struct {
						State string `json:"state"`
					} `json:"after"`
				}
				if json.Unmarshal([]byte(raw), &snapshot) == nil && snapshot.After.State == "unknown" && phase == "completed" {
					phase = "unknown"
				}
			}
			if err := security.Finish(c.Request.Context(), phase, detail); err != nil {
				logger.L.Errorf("[SecurityAudit] 关键操作结果未确认 id=%s: %+v", security.Record.ID, err)
				if !bestEffort {
					c.Writer = capture.ResponseWriter
					c.Header("Content-Type", "")
					c.Header("Content-Length", "")
					c.Header("Content-Disposition", "")
					response.ServiceUnavailable(c, "操作结果未能完成审计,请刷新核对后再操作")
					c.Abort()
					return
				}
			}
			if phase == "unknown" {
				c.Writer = capture.ResponseWriter
				c.Header("Content-Type", "")
				c.Header("Content-Length", "")
				c.Header("Content-Disposition", "")
				response.ServiceUnavailable(c, "操作结果尚未确认,请刷新核对后再操作")
				c.Abort()
				return
			}
			if capture.hold {
				capture.hold = false
				if _, err := capture.ResponseWriter.Write(capture.body.Bytes()); err != nil {
					logger.L.Errorf("[SecurityAudit] 响应交付失败 id=%s: %+v", security.Record.ID, err)
				}
			}
		}

		// 异步写入日志:goroutine 启动前把后续用到的所有 Context/Request 数据取成值快照.
		// Gin 请求结束后回收并复用 Context,goroutine 内绝不能再调 c.Get / 读 c.Request(AUDIT-043 串扰).
		respBody := capture.body.String()
		suppressResp := c.GetBool(operLogSuppressRespBodyKey) || isSensitiveOperLogResponsePath(c.Request.URL.Path)
		statusCode := c.Writer.Status()
		clientIP := c.ClientIP()
		urlPath := c.Request.URL.Path
		method := c.Request.Method
		handlerName := c.HandlerName()
		errs := c.Errors.String()
		rawQuery := c.Request.URL.RawQuery
		operName := c.GetString(CtxUserName)
		deptName := c.GetString(CtxDeptName)
		auditDetail := c.GetString(apiAccessAuditDetailKey)
		var uploadSummary interface{}
		if multipart {
			files := make([]map[string]interface{}, 0)
			if c.Request.MultipartForm != nil {
				for field, entries := range c.Request.MultipartForm.File {
					for _, file := range entries {
						files = append(files, map[string]interface{}{"field": field, "name": file.Filename, "size": file.Size})
					}
				}
			}
			uploadSummary = map[string]interface{}{"kind": "multipart", "files": files}
		}

		go func() {
			// 按统一 Result schema 的业务 code 判定成败:response.Fail/FailCode 恒返回 HTTP 200,
			// 只看 HTTP status 会把业务失败全记成成功(AUDIT-044,对齐 NestJS interceptors.ts:193-200).
			// HTTP status 仅作补充:文件流/非 JSON 响应解析不出 code 时才回退到 status.
			status := 0
			errorMsg := ""
			var parsed struct {
				Code int    `json:"code"`
				Msg  string `json:"msg"`
			}
			if jsonErr := json.Unmarshal([]byte(respBody), &parsed); jsonErr == nil && parsed.Code != 0 {
				if parsed.Code != 200 {
					status = 1
					errorMsg = parsed.Msg
				}
			} else if statusCode >= 400 {
				status = 1
				errorMsg = errs
			}

			var requestBody interface{}
			if multipart {
				requestBody = uploadSummary
			} else if len(bodyBytes) > 0 {
				scrubbed := utils.ScrubSensitiveJSON(bodyBytes)
				if json.Valid(scrubbed) {
					requestBody = json.RawMessage(scrubbed)
				} else {
					requestBody = string(scrubbed)
				}
			}
			param := map[string]interface{}{
				"body":  requestBody,
				"query": utils.ScrubQueryString(rawQuery),
			}
			if auditDetail != "" {
				param["audit"] = json.RawMessage(auditDetail)
			}
			paramJSON, err := json.Marshal(param)
			if err != nil {
				logger.L.Errorf("[OperationLog] marshal request snapshot failed url=%s method=%s err=%v", urlPath, method, err)
				paramJSON = []byte("{}")
			}
			paramJSON = boundedOperationParam(paramJSON)

			// 响应体脱敏后再截断到 2000 字符（按 rune 截断防止截碎 UTF-8），高敏接口彻底屏蔽明文密钥落盘。
			var jsonResult string
			if suppressResp {
				redacted, _ := json.Marshal(map[string]interface{}{
					"code":     parsed.Code,
					"msg":      parsed.Msg,
					"redacted": true,
				})
				jsonResult = string(redacted)
			} else {
				jsonResult = string(utils.ScrubSensitiveJSON([]byte(respBody)))
			}
			if runes := []rune(jsonResult); len(runes) > 2000 {
				jsonResult = string(runes[:2000])
			}
			if runes := []rune(errorMsg); len(runes) > 2000 {
				errorMsg = string(runes[:2000])
			}

			log := SysOperLog{
				Title:         title,
				BusinessType:  businessType,
				Method:        handlerName,
				RequestMethod: method,
				OperatorType:  "1",
				OperName:      operName,
				DeptName:      deptName,
				OperURL:       urlPath,
				OperIP:        clientIP,
				OperParam:     string(paramJSON),
				JSONResult:    jsonResult,
				Status:        status,
				ErrorMsg:      errorMsg,
				OperTime:      time.Now().UTC().Format(utils.TimeFormatDateTime),
			}
			if err := db.Create(&log).Error; err != nil {
				logger.L.Errorf("[OperationLog] create log failed url=%s method=%s err=%v", urlPath, method, err)
			}
		}()
	}
}

// mon_oper_log.oper_param is varchar(2000); retain valid JSON rather than a clipped JSON string.
func boundedOperationParam(raw []byte) []byte {
	runes := []rune(string(raw))
	if len(runes) <= 2000 {
		return raw
	}
	value, _ := json.Marshal(map[string]interface{}{"truncated": true, "characters": len(runes), "preview": string(runes[:256])})
	return value
}
