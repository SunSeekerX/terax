package response

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"terax_server/pkg/apperr"
)

type bindProbe struct {
	UserName string `json:"userName" binding:"required"`
	Age      int    `json:"age" binding:"min=1,max=150"`
	Status   string `json:"status" binding:"omitempty,oneof=on off"`
}

func init() {
	gin.SetMode(gin.TestMode)
	InitBindFieldNames()
}

func run(t *testing.T, body string, handle func(c *gin.Context)) (int, Result) {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/probe", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	handle(c)
	var result Result
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v body=%s", err, recorder.Body.String())
	}
	return recorder.Code, result
}

func bindAndRespond(c *gin.Context) {
	var req bindProbe
	if err := c.ShouldBindJSON(&req); err != nil {
		BindError(c, err)
	}
}

func TestBindErrorValidationUsesJSONFieldNames(t *testing.T) {
	status, result := run(t, `{"age":0,"status":"x"}`, bindAndRespond)
	if status != http.StatusBadRequest || result.Code != http.StatusBadRequest {
		t.Fatalf("status=%d code=%d", status, result.Code)
	}
	for _, want := range []string{"userName 不能为空", "age 不能小于 1", "status 只能是 on off"} {
		if !strings.Contains(result.Msg, want) {
			t.Errorf("msg %q missing %q", result.Msg, want)
		}
	}
	if strings.Contains(result.Msg, "bindProbe") || strings.Contains(result.Msg, "UserName") {
		t.Errorf("msg leaks Go struct/field names: %q", result.Msg)
	}
}

func TestBindErrorTypeMismatch(t *testing.T) {
	_, result := run(t, `{"userName":"a","age":"x"}`, bindAndRespond)
	if result.Msg != "参数校验失败: age 类型应为 int" {
		t.Fatalf("msg=%q", result.Msg)
	}
}

func TestBindErrorMalformedJSON(t *testing.T) {
	status, result := run(t, `{`, bindAndRespond)
	if status != http.StatusBadRequest || result.Msg != "参数格式错误" {
		t.Fatalf("status=%d msg=%q", status, result.Msg)
	}
}

func TestUserErrorMapsTaggedErrors(t *testing.T) {
	cases := []struct {
		err        error
		wantStatus int
		wantCode   int
		wantMsg    string
	}{
		{apperr.Biz("余额不足"), http.StatusOK, 500, "余额不足"},
		{fmt.Errorf("wrap ctx db=main: %w", apperr.Biz("余额不足")), http.StatusOK, 500, "余额不足"},
		{apperr.BadRequest("参数非法"), http.StatusBadRequest, 400, "参数非法"},
		{apperr.Forbidden("无权限"), http.StatusForbidden, 403, "无权限"},
		{apperr.NotFound("任务不存在"), http.StatusNotFound, 404, "任务不存在"},
		{errors.New("Error 1045: Access denied for user 'root'@'10.0.0.1'"), http.StatusInternalServerError, 500, "查询失败"},
	}
	for _, tc := range cases {
		status, result := run(t, ``, func(c *gin.Context) { UserError(c, "查询失败", tc.err) })
		if status != tc.wantStatus || result.Code != tc.wantCode || result.Msg != tc.wantMsg {
			t.Errorf("err=%v -> status=%d code=%d msg=%q, want %d %d %q", tc.err, status, result.Code, result.Msg, tc.wantStatus, tc.wantCode, tc.wantMsg)
		}
	}
}

// BadRequestErr 只给纯输入校验: Biz 标注也必须是 400(不能退化成 200/code 500), 403/404 标注保持
func TestBadRequestErrStatusMapping(t *testing.T) {
	cases := []struct {
		err        error
		wantStatus int
		wantMsg    string
	}{
		{apperr.Biz("时间范围非法"), http.StatusBadRequest, "时间范围非法"},
		{apperr.BadRequest("缺少 id"), http.StatusBadRequest, "缺少 id"},
		{apperr.Forbidden("无权限"), http.StatusForbidden, "无权限"},
		{apperr.NotFound("任务不存在"), http.StatusNotFound, "任务不存在"},
	}
	for _, tc := range cases {
		status, result := run(t, ``, func(c *gin.Context) { BadRequestErr(c, "参数错误", tc.err) })
		if status != tc.wantStatus || result.Msg != tc.wantMsg {
			t.Errorf("err=%v -> status=%d msg=%q, want %d %q", tc.err, status, result.Msg, tc.wantStatus, tc.wantMsg)
		}
	}
}

func TestItemErrorText(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/bulk", nil)
	if got := ItemErrorText(c, "操作失败", apperr.Biz("影子账号不可独立绑定分组")); got != "影子账号不可独立绑定分组" {
		t.Errorf("tagged: %q", got)
	}
	if got := ItemErrorText(c, "操作失败", errors.New("Error 1213: Deadlock found")); got != "操作失败" {
		t.Errorf("untagged leaked: %q", got)
	}
}

// AutoError: 管理端(JWTAuth 写了 userId)保留原文, 其余脱敏
func TestAutoErrorAudience(t *testing.T) {
	internal := errors.New("dial tcp 10.0.0.5:3306: connection refused")
	status, result := run(t, ``, func(c *gin.Context) {
		c.Set(adminCtxKey, 1)
		AutoError(c, "操作失败", internal)
	})
	if status != http.StatusOK || result.Msg != internal.Error() {
		t.Errorf("admin: status=%d msg=%q", status, result.Msg)
	}
	status, result = run(t, ``, func(c *gin.Context) { AutoError(c, "操作失败", internal) })
	if status != http.StatusInternalServerError || result.Msg != "操作失败" {
		t.Errorf("user: status=%d msg=%q", status, result.Msg)
	}
}

func TestBadRequestErrHidesParserText(t *testing.T) {
	status, result := run(t, ``, func(c *gin.Context) {
		BadRequestErr(c, "参数错误", errors.New(`strconv.Atoi: parsing "abc": invalid syntax`))
	})
	if status != http.StatusBadRequest || result.Msg != "参数错误" {
		t.Fatalf("status=%d msg=%q", status, result.Msg)
	}
}
