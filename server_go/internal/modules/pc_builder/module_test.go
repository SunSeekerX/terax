package pc_builder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	"terax_server/pkg/httpfixture"
)

type stubBuilderCatalog struct {
	items      map[string]contract.EffectiveHardwareItem
	batchCalls int
	singleCall int
	batchErr   error
}

func (s *stubBuilderCatalog) GetEffectiveBySlug(_ context.Context, slug string) (*contract.EffectiveHardwareItem, error) {
	s.singleCall++
	it, ok := s.items[slug]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return &it, nil
}
func (s *stubBuilderCatalog) GetEffectiveBySlugs(_ context.Context, slugs []string) ([]contract.EffectiveHardwareItem, error) {
	s.batchCalls++
	if s.batchErr != nil {
		return nil, s.batchErr
	}
	out := make([]contract.EffectiveHardwareItem, 0, len(slugs))
	for _, sl := range slugs {
		if it, ok := s.items[sl]; ok {
			out = append(out, it)
		}
	}
	return out, nil
}
func (s *stubBuilderCatalog) ListEffective(_ context.Context, _ contract.CatalogFilter) ([]contract.EffectiveHardwareItem, int64, error) {
	return nil, 0, nil
}
func (s *stubBuilderCatalog) ListAIModels(_ context.Context, _ string) ([]contract.AIModelProfile, error) {
	return nil, nil
}
func (s *stubBuilderCatalog) GetAIModelBySlug(_ context.Context, _ string) (*contract.AIModelProfile, error) {
	return nil, nil
}
func (s *stubBuilderCatalog) ListGames(_ context.Context, _ string) ([]contract.GameProfile, error) {
	return nil, nil
}
func (s *stubBuilderCatalog) GetGameBySlug(_ context.Context, _ string) (*contract.GameProfile, error) {
	return nil, nil
}
func (s *stubBuilderCatalog) ListSNRules(_ context.Context, _ string) ([]contract.SNRule, error) {
	return nil, nil
}

func TestPCBuilderValidationBatchLookupAndSaveRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}

	stub := &stubBuilderCatalog{
		items: map[string]contract.EffectiveHardwareItem{
			"r7_9800x3d": {Slug: "r7_9800x3d", Category: "desktop_cpu", DisplayName: "9800X3D", TDPWatts: 120, Specs: map[string]any{"socket": "AM5"}},
			"x870e_hero": {Slug: "x870e_hero", Category: "motherboard", DisplayName: "X870E Hero", Specs: map[string]any{"socket": "AM5", "memory_type": "DDR5"}},
		},
	}

	r := gin.New()
	pub := r.Group("/api")
	h := host.New(gormDB, nil, "", pub, nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, stub); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterModules(New()); err != nil {
		t.Fatal(err)
	}

	postJSON := func(path string, payload any, ip string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = ip + ":4321"
		w := httptest.NewRecorder()
		r.ServeHTTP(httpfixture.WithReadDeadline(w), req)
		return w
	}

	respCode := func(w *httptest.ResponseRecorder) int {
		var env struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		return env.Code
	}

	// 1. /check 必须单次批量查库（杜绝 N+1 DoS）
	w := postJSON("/api/terax/pc-builder/check", map[string]any{
		"parts": []map[string]any{
			{"slug": "r7_9800x3d", "count": 1},
			{"slug": "x870e_hero", "count": 1},
		},
	}, "10.10.0.1")
	if w.Code != http.StatusOK || respCode(w) != http.StatusOK {
		t.Fatalf("/check expected 200, got http=%d body=%s", w.Code, w.Body.String())
	}
	if stub.batchCalls != 1 || stub.singleCall != 0 {
		t.Fatalf("expected 1 batch GetEffectiveBySlugs call and 0 single calls, got batch=%d single=%d", stub.batchCalls, stub.singleCall)
	}

	// 2. 超过 32 项配件直接拒绝 business code 400
	tooMany := make([]map[string]any, 33)
	for i := range tooMany {
		tooMany[i] = map[string]any{"slug": "r7_9800x3d", "count": 1}
	}
	if w := postJSON("/api/terax/pc-builder/check", map[string]any{"parts": tooMany}, "10.10.0.1"); respCode(w) != http.StatusBadRequest {
		t.Fatalf("33 parts expected business code 400, got http=%d body=%s", w.Code, w.Body.String())
	}

	// 3. 保存装机单：超长标题或纯空白标题返回 business code 400
	if w := postJSON("/api/terax/pc-builder/builds", map[string]any{
		"title": "   ",
		"parts": []map[string]any{{"slug": "r7_9800x3d", "count": 1}},
	}, "10.10.0.2"); respCode(w) != http.StatusBadRequest {
		t.Fatalf("blank title expected business code 400, got http=%d body=%s", w.Code, w.Body.String())
	}
	if w := postJSON("/api/terax/pc-builder/builds", map[string]any{
		"title": strings.Repeat("配", 81),
		"parts": []map[string]any{{"slug": "r7_9800x3d", "count": 1}},
	}, "10.10.0.3"); respCode(w) != http.StatusBadRequest {
		t.Fatalf("81-rune title expected business code 400, got http=%d body=%s", w.Code, w.Body.String())
	}

	// 4. 保存装机单独立 IP 强限流：前 10 次允许，第 11 次返回 HTTP 429 + Retry-After
	for i := 0; i < 10; i++ {
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO `terax_pc_build`").WillReturnResult(sqlmock.NewResult(int64(i+1), 1))
		mock.ExpectCommit()
		w := postJSON("/api/terax/pc-builder/builds", map[string]any{
			"title": fmt.Sprintf("我的装机单 %d", i+1),
			"parts": []map[string]any{{"slug": "r7_9800x3d", "count": 1}},
		}, "10.10.0.9")
		if w.Code != http.StatusOK || respCode(w) != http.StatusOK {
			t.Fatalf("save %d expected 200, got http=%d body=%s", i+1, w.Code, w.Body.String())
		}
	}
	w11 := postJSON("/api/terax/pc-builder/builds", map[string]any{
		"title": "第 11 次触发限流",
		"parts": []map[string]any{{"slug": "r7_9800x3d", "count": 1}},
	}, "10.10.0.9")
	if w11.Code != http.StatusTooManyRequests || w11.Header().Get("Retry-After") == "" {
		t.Fatalf("11th save expected 429 with Retry-After, got code=%d retry=%q", w11.Code, w11.Header().Get("Retry-After"))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}

func TestPCBuilderBodyLimitRuneSlugAndMissingPartError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}

	// 43 个汉字 = 129 字节（UTF-8）但仅 43 个字符，在 MySQL VARCHAR(128) 与目录契约中合法
	zhSlug := strings.Repeat("显", 43)
	stub := &stubBuilderCatalog{
		items: map[string]contract.EffectiveHardwareItem{
			zhSlug:       {Slug: zhSlug, Category: "desktop_gpu", DisplayName: "中文显卡", TDPWatts: 250, Specs: map[string]any{"vram_gb": 16.0}},
			"r7_9800x3d": {Slug: "r7_9800x3d", Category: "desktop_cpu", DisplayName: "9800X3D", TDPWatts: 120, Specs: map[string]any{"socket": "AM5"}},
		},
	}

	r := gin.New()
	pub := r.Group("/api")
	h := host.New(gormDB, nil, "", pub, nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, stub); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterModules(New()); err != nil {
		t.Fatal(err)
	}

	// 1. 合法 43 字中文 slug（129 UTF-8 bytes）不得被字节长度校验误拒
	{
		raw, _ := json.Marshal(map[string]any{"parts": []map[string]any{{"slug": zhSlug, "count": 1}}})
		req := httptest.NewRequest(http.MethodPost, "/api/terax/pc-builder/check", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(httpfixture.WithReadDeadline(w), req)
		var env struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		if w.Code != http.StatusOK || env.Code != http.StatusOK {
			t.Fatalf("43-rune Chinese slug must be accepted, got http=%d body=%s", w.Code, w.Body.String())
		}
	}

	// 2. 携带 8 MiB 无用字段的装机单 POST 必须直接返回 HTTP 413
	{
		bigPayload := []byte(`{"title":"ok","parts":[{"slug":"r7_9800x3d","count":1}],"junk":"` + strings.Repeat("X", 8<<20) + `"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/terax/pc-builder/builds", bytes.NewReader(bigPayload))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("8 MiB pc-builder payload expected 413, got %d", w.Code)
		}
	}

	// 3. 已保存装机单若配件归档/缺失，绝不可返回 all_clear，必须标记 status="error" 与 missing_part
	mock.ExpectQuery("SELECT \\* FROM `terax_pc_build` WHERE `share_code` = \\?").
		WithArgs("TXarchived1", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "share_code", "title", "purpose", "parts_json", "total_price_cny", "estimated_watts", "compat_status"}).
			AddRow(uint64(1), "TXarchived1", "测试装机单", "gaming", `[{"slug":"r7_9800x3d","count":1},{"slug":"archived_gpu_slug","count":1}]`, 3999.0, 400, "ok"))
	{
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/terax/pc-builder/builds/TXarchived1", nil))
		var env struct {
			Code int `json:"code"`
			Data struct {
				MissingParts []string `json:"missingParts"`
				Check        struct {
					Status string `json:"status"`
					Issues []struct {
						Severity string `json:"severity"`
						Rule     string `json:"rule"`
					} `json:"issues"`
				} `json:"check"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if env.Code != http.StatusOK || env.Data.Check.Status != "error" {
			t.Fatalf("missing part build must return status=error, got %+v", env)
		}
		if len(env.Data.MissingParts) != 1 || env.Data.MissingParts[0] != "archived_gpu_slug" {
			t.Fatalf("expected missingParts=[archived_gpu_slug], got %+v", env.Data.MissingParts)
		}
		hasMissingIssue := false
		for _, iss := range env.Data.Check.Issues {
			if iss.Rule == "all_clear" {
				t.Fatalf("missing part build must NOT emit all_clear: %+v", env.Data.Check.Issues)
			}
			if iss.Rule == "missing_part" && iss.Severity == "error" {
				hasMissingIssue = true
			}
		}
		if !hasMissingIssue {
			t.Fatalf("expected missing_part error issue, got %+v", env.Data.Check.Issues)
		}
	}

	// 4. 配件查询数据库报错时不得吞错返回 all_clear，必须返回 500
	stub.batchErr = fmt.Errorf("db timeout")
	mock.ExpectQuery("SELECT \\* FROM `terax_pc_build` WHERE `share_code` = \\?").
		WithArgs("TXdberr1", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "share_code", "title", "purpose", "parts_json", "total_price_cny", "estimated_watts", "compat_status"}).
			AddRow(uint64(2), "TXdberr1", "DB错误单", "gaming", `[{"slug":"r7_9800x3d","count":1}]`, 3999.0, 120, "ok"))
	{
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/terax/pc-builder/builds/TXdberr1", nil))
		var env struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		if env.Code != http.StatusInternalServerError {
			t.Fatalf("catalog DB failure during handleGetBuild expected code 500, got %d (%s)", env.Code, w.Body.String())
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}
