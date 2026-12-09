package response

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"terax_server/pkg/apperr"
	"terax_server/pkg/logger"
)

var httpLog = logger.Named("HTTP")

// APIAccessBusinessCodeKey 供访问日志读取已写出的业务码,不解析或缓存响应正文.
const APIAccessBusinessCodeKey = "api_access_business_code"

// 与 NestJS AjaxResult 兼容的响应格式
type Result struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data,omitempty"`
}

// resultWithData 强制包含 data 字段(即使值为 nil)
type resultWithData struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data"`
}

type PageResult struct {
	Rows  interface{} `json:"rows"`
	Total int64       `json:"total"`
}

func Ok(c *gin.Context, data ...interface{}) {
	c.Set(APIAccessBusinessCodeKey, 200)
	if len(data) > 0 {
		c.JSON(http.StatusOK, resultWithData{Code: 200, Msg: "Ok", Data: data[0]})
	} else {
		c.JSON(http.StatusOK, Result{Code: 200, Msg: "Ok"})
	}
}

func Created(c *gin.Context, data ...interface{}) {
	c.Set(APIAccessBusinessCodeKey, 200)
	if len(data) > 0 {
		c.JSON(http.StatusCreated, resultWithData{Code: 200, Msg: "Ok", Data: data[0]})
	} else {
		c.JSON(http.StatusCreated, Result{Code: 200, Msg: "Ok"})
	}
}

func OkMsg(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, 200)
	c.JSON(http.StatusOK, Result{Code: 200, Msg: msg})
}

func OkPage(c *gin.Context, rows interface{}, total int64) {
	c.Set(APIAccessBusinessCodeKey, 200)
	c.JSON(http.StatusOK, resultWithData{
		Code: 200,
		Msg:  "Ok",
		Data: PageResult{Rows: rows, Total: total},
	})
}

type ListResult struct {
	List  interface{} `json:"list"`
	Total int64       `json:"total"`
}

func OkList(c *gin.Context, list interface{}, total int64) {
	c.Set(APIAccessBusinessCodeKey, 200)
	c.JSON(http.StatusOK, Result{
		Code: 200,
		Msg:  "Ok",
		Data: ListResult{List: list, Total: total},
	})
}

func Fail(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, 500)
	c.Set(apperr.ObservabilityFailureKey, apperr.FailureDiagnostic{Message: msg, BusinessCode: 500})
	c.JSON(http.StatusOK, Result{Code: 500, Msg: msg})
}

func FailCode(c *gin.Context, code int, msg string) {
	c.Set(APIAccessBusinessCodeKey, code)
	c.Set(apperr.ObservabilityFailureKey, apperr.FailureDiagnostic{Message: msg, BusinessCode: code})
	c.JSON(http.StatusOK, Result{Code: code, Msg: msg})
}

func FailStatus(c *gin.Context, status int, code int, msg string) {
	c.Set(APIAccessBusinessCodeKey, code)
	c.JSON(status, Result{Code: code, Msg: msg})
}

// BadRequest 参数校验失败: HTTP 400 + 业务码 400, 对齐 NestJS DTO 校验失败合同(Fail 是 HTTP 200 + 业务码 500, 跨端响应不一致)
func BadRequest(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, 400)
	c.JSON(http.StatusBadRequest, Result{Code: 400, Msg: msg})
}

// ParsePositiveParamID 解析正整数路径参数; 非法或 <=0 时写 400 BadRequest 并返回 (0, false)
func ParsePositiveParamID(c *gin.Context, param, errMsg string) (int, bool) {
	id, err := strconv.Atoi(strings.TrimSpace(c.Param(param)))
	if err != nil || id <= 0 {
		BadRequest(c, errMsg)
		return 0, false
	}
	return id, true
}

func Unauthorized(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, 401)
	c.JSON(http.StatusUnauthorized, Result{Code: 401, Msg: msg})
	c.Abort()
}

func Forbidden(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, 403)
	c.JSON(http.StatusForbidden, Result{Code: 403, Msg: msg})
	c.Abort()
}

func NotFound(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, http.StatusNotFound)
	c.JSON(http.StatusNotFound, Result{Code: http.StatusNotFound, Msg: msg})
}

// DEC_20260727_131337 NotImplemented 功能未启用/未配置. 真 HTTP 501,不伪装 200 或 500
func NotImplemented(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, http.StatusNotImplemented)
	c.JSON(http.StatusNotImplemented, Result{Code: http.StatusNotImplemented, Msg: msg})
}

// DEC_20260727_131337 ServiceUnavailable 依赖不可用返回可重试码. 用 apperr.ClientRetryableStatus 非 503
func ServiceUnavailable(c *gin.Context, msg string) {
	c.Set(APIAccessBusinessCodeKey, apperr.ClientRetryableStatus)
	c.JSON(apperr.ClientRetryableStatus, Result{Code: apperr.ClientRetryableStatus, Msg: msg})
}

// ItemErrorText 批量接口逐项失败原因(用户端): 已标注错误取标注文案, 未标注记 error 日志后给 fallback, 禁止把 err 原文放进响应
func ItemErrorText(c *gin.Context, fallback string, err error) string {
	if msg, ok := apperr.UserMessage(err); ok {
		return msg
	}
	httpLog.Errorf("[%s %s] %s(批量逐项): %+v", c.Request.Method, c.FullPath(), fallback, err)
	return fallback
}

// StatusClientClosedRequest 客户端在响应前断开, 与 NestJS common/filter.ts 的 499 同值
const StatusClientClosedRequest = 499

// ClientClosed 请求上下文已取消且错误源自该取消时写 499 并返回 true: 客户端断开不是内部故障, 不进 500 错误观测
func ClientClosed(c *gin.Context, msg string, err error) bool {
	if !errors.Is(err, context.Canceled) || c.Request.Context().Err() == nil {
		return false
	}
	c.Set(APIAccessBusinessCodeKey, StatusClientClosedRequest)
	httpLog.Warnf("[%s %s] %s: 客户端已断开 cause=%+v", c.Request.Method, c.FullPath(), msg, err)
	c.JSON(StatusClientClosedRequest, Result{Code: StatusClientClosedRequest, Msg: "客户端已断开连接"})
	return true
}

// Internal 真内部错误: 完整错误进日志, 对外 HTTP 500 + 通用文案(对齐 NestJS 非 dev 下 5xx 脱敏)
func Internal(c *gin.Context, msg string, err error) {
	if ClientClosed(c, msg, err) {
		return
	}
	c.Set(APIAccessBusinessCodeKey, 500)
	c.Set(apperr.ObservabilityFailureKey, apperr.FailureDiagnostic{Message: fmt.Sprintf("%s: %+v", msg, err), Stack: string(debug.Stack()), BusinessCode: 500})
	httpLog.Errorf("[%s %s] %s: %+v", c.Request.Method, c.FullPath(), msg, err)
	c.JSON(http.StatusInternalServerError, Result{Code: http.StatusInternalServerError, Msg: msg})
}

// UserError 用户端/公开接口的 service 错误出口: 已标注(400/403/业务)透出标注文案, 未标注按内部错误脱敏
// fallback 是未标注错误的对外文案(如"查询失败"), 禁止拼入 err 文本
func UserError(c *gin.Context, fallback string, err error) {
	if !writeTagged(c, err) {
		Internal(c, fallback, err)
	}
}

// BadRequestErr 纯输入解析/校验函数(strconv/json/本地校验, 无 DB/Redis/网络 I/O)的失败出口:
// 403/404 标注按标注映射, 其余已标注(Biz/BadRequest)一律 HTTP 400 + 标注文案; 未标注记 warn 后 HTTP 400 + 通用文案.
// 调用 service/存储/外部 I/O 的错误禁止用本函数, 必须用 UserError(内部故障要走 500 + error 日志)
func BadRequestErr(c *gin.Context, msg string, err error) {
	if tagged, ok := apperr.UserMessage(err); ok {
		switch {
		case apperr.IsForbidden(err):
			Forbidden(c, tagged)
		case apperr.IsNotFound(err):
			NotFound(c, tagged)
		default:
			BadRequest(c, tagged)
		}
		return
	}
	logger.AggWarnf("bad_request:"+c.FullPath(), "[BadRequest] %s %s %s: %v", c.Request.Method, c.FullPath(), msg, err)
	BadRequest(c, msg)
}

// writeTagged 按错误链中最内层标注类型写响应; 只取标注自身文案, 外层 %w 包装的上下文不外泄
func writeTagged(c *gin.Context, err error) bool {
	msg, ok := apperr.UserMessage(err)
	if !ok {
		return false
	}
	switch {
	case apperr.IsRetryable(err):
		ServiceUnavailable(c, msg)
	case apperr.IsForbidden(err):
		Forbidden(c, msg)
	case apperr.IsNotFound(err):
		NotFound(c, msg)
	case apperr.IsBadRequest(err):
		BadRequest(c, msg)
	case apperr.IsConflict(err):
		FailStatus(c, http.StatusConflict, http.StatusConflict, msg)
	default:
		Fail(c, msg)
	}
	return true
}

// adminCtxKey 与 base.CtxUserID 同值: 管理端 JWTAuth 通过后才写入, 据此区分管理员请求(pkg 不能反向依赖 internal/base)
const adminCtxKey = "userId"

// AutoError 被管理端与用户端共用的错误出口: 管理员请求走 FromError(原文排障), 其余走 UserError(脱敏)
func AutoError(c *gin.Context, fallback string, err error) {
	if _, isAdmin := c.Get(adminCtxKey); isAdmin {
		FromError(c, err)
		return
	}
	UserError(c, fallback, err)
}

// DEC_20260730_013839 FromError service 错误 -> HTTP 码:403/400/500. 未标注类型兜底 500
// 管理端出口: 未标注错误原文透出给运维排障; 用户端/公开接口必须用 UserError, 共用 helper 用 AutoError
func FromError(c *gin.Context, err error) {
	switch {
	case apperr.IsRetryable(err):
		ServiceUnavailable(c, err.Error())
	case apperr.IsForbidden(err):
		Forbidden(c, err.Error())
	case apperr.IsNotFound(err):
		NotFound(c, err.Error())
	case apperr.IsBadRequest(err):
		BadRequest(c, err.Error())
	case apperr.IsConflict(err):
		FailStatus(c, http.StatusConflict, http.StatusConflict, err.Error())
	default:
		Fail(c, err.Error())
		c.Set(apperr.ObservabilityFailureKey, apperr.FailureDiagnostic{Message: fmt.Sprintf("%+v", err), Stack: string(debug.Stack()), BusinessCode: 500})
	}
}
