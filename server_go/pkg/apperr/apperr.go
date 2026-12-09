package apperr

import (
	"errors"
	"fmt"
)

// ClientRetryableStatus 对客户端表达"本次失败可重试"的唯一 HTTP 状态码,全仓真值来源
// DEC_20260727_131337 一律 529,禁止 503/502/504 字面量;确定性失败给 4xx/501,真 bug 留 500,上游内部码不受影响
// [ALIGN] NestJS src/common/types.ts CLIENT_RETRYABLE_STATUS 必须同值
const ClientRetryableStatus = 529

// RetryableError 临时业务占用,调用方可稍后重试.
type RetryableError struct{ Msg string }

func (e *RetryableError) Error() string { return e.Msg }

func Retryable(msg string) error { return &RetryableError{Msg: msg} }

func IsRetryable(err error) bool {
	var e *RetryableError
	return errors.As(err, &e)
}

// BadRequestError 客户端参数/输入错误(对齐 NestJS BadRequestException); handler 应映射为 code 400, 而非默认 500 系统错误
type BadRequestError struct{ Msg string }

func (e *BadRequestError) Error() string { return e.Msg }

// BadRequest 构造一个 400 级参数错误
func BadRequest(msg string) error { return &BadRequestError{Msg: msg} }

// IsBadRequest 判断 err 链中是否含 BadRequestError
func IsBadRequest(err error) bool {
	var e *BadRequestError
	return errors.As(err, &e)
}

// ConflictError 状态已变化或操作结果待确认,对齐 NestJS ConflictException.
type ConflictError struct{ Msg string }

func (e *ConflictError) Error() string { return e.Msg }
func Conflict(msg string) error        { return &ConflictError{Msg: msg} }
func IsConflict(err error) bool        { var value *ConflictError; return errors.As(err, &value) }

// ForbiddenError 主体无权做这件事(对齐 NestJS ForbiddenException); handler 映射为 403
// DEC_20260730_013839 service 声明 400/403,handler 只机械映射;归属类断言文案不区分"不存在"与"别人的"
type ForbiddenError struct{ Msg string }

func (e *ForbiddenError) Error() string { return e.Msg }

// Forbidden 构造一个 403 级越权错误
func Forbidden(msg string) error { return &ForbiddenError{Msg: msg} }

// IsForbidden 判断 err 链中是否含 ForbiddenError
func IsForbidden(err error) bool {
	var e *ForbiddenError
	return errors.As(err, &e)
}

// NotFoundError 目标资源不存在(对齐 NestJS NotFoundException); handler 映射为 404
type NotFoundError struct{ Msg string }

func (e *NotFoundError) Error() string { return e.Msg }

// NotFound 构造一个 404 级资源不存在错误
func NotFound(msg string) error { return &NotFoundError{Msg: msg} }

// IsNotFound 判断 err 链中是否含 NotFoundError
func IsNotFound(err error) bool {
	var e *NotFoundError
	return errors.As(err, &e)
}

// BizError 业务规则拒绝(对齐 NestJS ApiException): 文案面向用户可直接展示, handler 映射为 HTTP 200 + code 500
type BizError struct{ Msg string }

func (e *BizError) Error() string { return e.Msg }

// Biz 构造一个面向用户的业务错误; 文案禁止含渠道/Key/代理/IP 等内部信息
func Biz(msg string) error { return &BizError{Msg: msg} }

// Bizf 同 Biz, 带格式化; 参数禁止传 error(内部错误文本不得进用户文案), 需包装内部错误用 fmt.Errorf %w
func Bizf(format string, args ...any) error { return &BizError{Msg: fmt.Sprintf(format, args...)} }

// IsBiz 判断 err 链中是否含 BizError
func IsBiz(err error) bool {
	var e *BizError
	return errors.As(err, &e)
}

// UserMessage 取错误链中已标注错误的文案(只取标注自身, 外层 %w 上下文不外泄); 未标注返回 false
func UserMessage(err error) (string, bool) {
	var retryable *RetryableError
	var forbidden *ForbiddenError
	var notFound *NotFoundError
	var badRequest *BadRequestError
	var conflict *ConflictError
	var biz *BizError
	switch {
	case errors.As(err, &retryable):
		return retryable.Msg, true
	case errors.As(err, &forbidden):
		return forbidden.Msg, true
	case errors.As(err, &notFound):
		return notFound.Msg, true
	case errors.As(err, &badRequest):
		return badRequest.Msg, true
	case errors.As(err, &conflict):
		return conflict.Msg, true
	case errors.As(err, &biz):
		return biz.Msg, true
	}
	return "", false
}

// IsUserFacing 错误链是否含已标注可展示给用户的错误(400/403/404/业务拒绝); 未标注视为内部错误
func IsUserFacing(err error) bool {
	return IsRetryable(err) || IsBadRequest(err) || IsConflict(err) || IsForbidden(err) || IsNotFound(err) || IsBiz(err)
}

const ObservabilityFailureKey = "observabilityFailure"

// 用户响应与管理员诊断分开,错误原因和堆栈只用于内部日志.
type FailureDiagnostic struct {
	Message      string
	Stack        string
	BusinessCode int
}
