package response

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"terax_server/pkg/apperr"
	"terax_server/pkg/logger"
)

// BindError 请求绑定/校验失败的唯一出口:校验失败 400,临时资源不足 529 + Retry-After.
// 原始错误含 Go 结构体名与解码器内部信息, 只进 warn 日志不外泄
func BindError(c *gin.Context, err error) {
	logger.AggWarnf("bind_error:"+c.FullPath(), "[BindError] %s %s: %v", c.Request.Method, c.FullPath(), err)
	if apperr.IsRetryable(err) {
		message, _ := apperr.UserMessage(err)
		c.Header("Retry-After", "1")
		ServiceUnavailable(c, message)
		return
	}
	BadRequest(c, bindErrorMessage(err))
}

// InitBindFieldNames 让 validator 报错字段用 json/form tag 名(与前端字段一致), 启动时在注册路由前调用一次
func InitBindFieldNames() {
	engine, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		panic("gin binding validator engine is not go-playground/validator")
	}
	engine.RegisterTagNameFunc(func(field reflect.StructField) string {
		for _, tagKey := range []string{"json", "form", "uri"} {
			name, _, _ := strings.Cut(field.Tag.Get(tagKey), ",")
			if name == "-" {
				return field.Name
			}
			if name != "" {
				return name
			}
		}
		return field.Name
	})
}

func bindErrorMessage(err error) string {
	var validationErrors validator.ValidationErrors
	if errors.As(err, &validationErrors) {
		parts := make([]string, 0, len(validationErrors))
		for _, fieldError := range validationErrors {
			parts = append(parts, fieldErrorMessage(fieldError))
		}
		return "参数校验失败: " + strings.Join(parts, "; ")
	}
	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) && typeError.Field != "" {
		return fmt.Sprintf("参数校验失败: %s 类型应为 %s", typeError.Field, typeError.Type.String())
	}
	return "参数格式错误"
}

// fieldErrorMessage 字段名取 json/form tag 路径去掉顶层结构体名, 规则只报 tag 与参数
func fieldErrorMessage(fieldError validator.FieldError) string {
	namespace := fieldError.Namespace()
	if dot := strings.IndexByte(namespace, '.'); dot >= 0 {
		namespace = namespace[dot+1:]
	}
	switch fieldError.Tag() {
	case "required":
		return namespace + " 不能为空"
	case "oneof":
		return namespace + " 只能是 " + fieldError.Param()
	case "min", "gte":
		return namespace + " 不能小于 " + fieldError.Param()
	case "max", "lte":
		return namespace + " 不能大于 " + fieldError.Param()
	case "gt":
		return namespace + " 必须大于 " + fieldError.Param()
	case "lt":
		return namespace + " 必须小于 " + fieldError.Param()
	}
	if fieldError.Param() != "" {
		return namespace + " 不满足 " + fieldError.Tag() + "=" + fieldError.Param()
	}
	return namespace + " 不满足 " + fieldError.Tag()
}
