package offline_sync

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"terax_server/config"
	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	rds "terax_server/pkg/redis"
)

type memRedisHook struct {
	data map[string]string
}

func (h *memRedisHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h *memRedisHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		switch c := cmd.(type) {
		case *redis.StringCmd:
			if c.Name() == "get" && len(c.Args()) >= 2 {
				key := fmt.Sprint(c.Args()[1])
				if val, ok := h.data[key]; ok {
					c.SetVal(val)
					return nil
				}
				c.SetErr(redis.Nil)
				return redis.Nil
			}
		case *redis.BoolCmd:
			if c.Name() == "set" && len(c.Args()) >= 3 {
				key := fmt.Sprint(c.Args()[1])
				if _, exists := h.data[key]; exists {
					c.SetVal(false)
					return nil
				}
				h.data[key] = fmt.Sprint(c.Args()[2])
				c.SetVal(true)
				return nil
			}
		}
		return next(ctx, cmd)
	}
}
func (h *memRedisHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

type fakeCatalogPort struct {
	items     []contract.EffectiveHardwareItem
	pageCalls []contract.CatalogFilter
}

func (f *fakeCatalogPort) GetEffectiveBySlug(_ context.Context, _ string) (*contract.EffectiveHardwareItem, error) {
	return nil, nil
}
func (f *fakeCatalogPort) GetEffectiveBySlugs(_ context.Context, _ []string) ([]contract.EffectiveHardwareItem, error) {
	return nil, nil
}
func (f *fakeCatalogPort) ListEffective(_ context.Context, filter contract.CatalogFilter) ([]contract.EffectiveHardwareItem, int64, error) {
	f.pageCalls = append(f.pageCalls, filter)
	start := (filter.Page - 1) * filter.PageSize
	total := int64(len(f.items))
	if start >= len(f.items) {
		return []contract.EffectiveHardwareItem{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(f.items) {
		end = len(f.items)
	}
	return f.items[start:end], total, nil
}
func (f *fakeCatalogPort) ListAIModels(_ context.Context, _ string) ([]contract.AIModelProfile, error) {
	return nil, nil
}
func (f *fakeCatalogPort) GetAIModelBySlug(_ context.Context, _ string) (*contract.AIModelProfile, error) {
	return nil, nil
}
func (f *fakeCatalogPort) ListGames(_ context.Context, _ string) ([]contract.GameProfile, error) {
	return nil, nil
}
func (f *fakeCatalogPort) GetGameBySlug(_ context.Context, _ string) (*contract.GameProfile, error) {
	return nil, nil
}
func (f *fakeCatalogPort) ListSNRules(_ context.Context, _ string) ([]contract.SNRule, error) {
	return nil, nil
}

func TestBuildSnapshotBatchedPagination(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer sqlDB.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}

	items := make([]contract.EffectiveHardwareItem, 4500)
	for i := range items {
		items[i] = contract.EffectiveHardwareItem{
			ProductID: uint64(i + 1),
			Slug:      fmt.Sprintf("cpu_item_%04d", i),
			Category:  "cpu",
			Kind:      contract.ItemKindBase,
			Brand:     "AMD",
			ModelName: fmt.Sprintf("Model %d", i),
		}
	}
	fakePort := &fakeCatalogPort{items: items}

	h := host.New(gormDB, nil, "", nil, nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, fakePort); err != nil {
		t.Fatalf("ProvideService: %v", err)
	}
	mod := New()
	if err := h.RegisterModules(mod); err != nil {
		t.Fatalf("RegisterModules: %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `terax_offline_snapshot`").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	outDir := t.TempDir()
	row, err := mod.BuildSnapshot(context.Background(), outDir, "scale pagination test")
	if err != nil {
		t.Fatalf("BuildSnapshot failed: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}

	if len(fakePort.pageCalls) != 3 {
		t.Fatalf("expected 3 paginated calls (2000 + 2000 + 500), got %d: %+v", len(fakePort.pageCalls), fakePort.pageCalls)
	}
	for i, c := range fakePort.pageCalls {
		if c.Page != i+1 || c.PageSize != 2000 {
			t.Fatalf("call %d expected page=%d pageSize=2000, got page=%d pageSize=%d", i, i+1, c.Page, c.PageSize)
		}
	}
	if row.ItemCount != 4500 {
		t.Fatalf("expected ItemCount=4500, got %d", row.ItemCount)
	}

	// Verify compressed zstd artifact decodes cleanly to all 4,500 items.
	rawZst, err := os.ReadFile(filepath.Join(outDir, row.FileName))
	if err != nil {
		t.Fatalf("read snapshot file: %v", err)
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		t.Fatalf("zstd.NewReader: %v", err)
	}
	defer dec.Close()
	rawJSON, err := dec.DecodeAll(rawZst, nil)
	if err != nil {
		t.Fatalf("zstd decode: %v", err)
	}
	var bundle OfflineBundle
	if err := json.Unmarshal(rawJSON, &bundle); err != nil {
		t.Fatalf("json unmarshal: %v", err)
	}
	if len(bundle.Items) != 4500 || bundle.Items[0].Slug != "cpu_item_0000" || bundle.Items[4499].Slug != "cpu_item_4499" {
		t.Fatalf("unexpected decoded bundle item count=%d", len(bundle.Items))
	}
}

func TestPublicSnapshotAccessGuardAndAdminDownload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevSnap := config.C.Snapshot
	t.Cleanup(func() { config.C.Snapshot = prevSnap })

	outDir := t.TempDir()
	snapFile := "terax_snapshot_v20261208_120000.json.zst"
	if err := os.WriteFile(filepath.Join(outDir, snapFile), []byte("zst-payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	config.C.Snapshot = config.SnapshotConfig{
		OutputDir:             outDir,
		PublicDownloadEnabled: false,
		ClientToken:           "",
		SigningSecret:         "",
	}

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

	prevRedis := rds.Client
	hook := &memRedisHook{
		data: map[string]string{
			base.AdminPermissions(1):  `["*:*:*"]`,
			base.AdminPermissions(20): `["terax:catalog:list"]`,
			base.AdminPermissions(21): `["terax:snapshot:list"]`,
		},
	}
	fakeRedis := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	fakeRedis.AddHook(hook)
	rds.Client = fakeRedis
	t.Cleanup(func() {
		rds.Client = prevRedis
		_ = fakeRedis.Close()
	})

	r := gin.New()
	pub := r.Group("/api")
	adm := r.Group("/api", func(c *gin.Context) {
		switch c.GetHeader("X-Test-UID") {
		case "1":
			c.Set(base.CtxUserID, 1)
		case "20":
			c.Set(base.CtxUserID, 20)
		case "21":
			c.Set(base.CtxUserID, 21)
		default:
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	})
	h := host.New(gormDB, nil, "", pub, adm)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, &fakeCatalogPort{}); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterModules(New()); err != nil {
		t.Fatal(err)
	}

	// 1. 默认关闭公开下载：/latest 与 /download 均必须返回 403，且绝不查库泄漏快照
	for _, p := range []string{"/api/terax/sync/latest", "/api/terax/sync/download/v20261208_120000"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, p, nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s expected 403 when public download disabled, got %d (%s)", p, w.Code, w.Body.String())
		}
	}

	// 2. 配置静态 ClientToken 后，错误 Token 仍 403，合法 Header 放行
	config.C.Snapshot.ClientToken = "app-secret-token-2026"
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/terax/sync/latest", nil)
		req.Header.Set(syncHeaderToken, "wrong-token")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("wrong token expected 403, got %d", w.Code)
		}
	}
	mock.ExpectQuery("SELECT \\* FROM `terax_offline_snapshot`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "version", "file_name", "sha256", "size_bytes", "item_count"}).
			AddRow(uint64(1), "v20261208_120000", snapFile, "abc123", int64(11), 100))
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/terax/sync/latest", nil)
		req.Header.Set(syncHeaderToken, "app-secret-token-2026")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("valid token expected 200, got %d (%s)", w.Code, w.Body.String())
		}
	}

	// 3. 配置 HMAC 签名密钥：过期时间戳 403，合法签名放行下载
	config.C.Snapshot.ClientToken = ""
	config.C.Snapshot.SigningSecret = "hmac-super-secret"
	dlPath := "/api/terax/sync/download/v20261208_120000"
	{
		oldTS := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, dlPath, nil)
		req.Header.Set(syncHeaderTimestamp, oldTS)
		req.Header.Set(syncHeaderSignature, ComputeSyncSignature("hmac-super-secret", http.MethodGet, dlPath, oldTS))
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expired HMAC timestamp expected 403, got %d", w.Code)
		}
	}
	mock.ExpectQuery("SELECT \\* FROM `terax_offline_snapshot` WHERE `version` = \\?").
		WithArgs("v20261208_120000", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "version", "file_name", "sha256", "size_bytes", "item_count"}).
			AddRow(uint64(1), "v20261208_120000", snapFile, "abc123", int64(11), 100))
	nowTS := strconv.FormatInt(time.Now().Unix(), 10)
	validSig := ComputeSyncSignature("hmac-super-secret", http.MethodGet, dlPath, nowTS)
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, dlPath, nil)
		req.Header.Set(syncHeaderTimestamp, nowTS)
		req.Header.Set(syncHeaderSignature, validSig)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.String() != "zst-payload" || w.Header().Get("X-Terax-Snapshot-SHA256") != "abc123" {
			t.Fatalf("valid HMAC download failed: code=%d body=%q sha=%q", w.Code, w.Body.String(), w.Header().Get("X-Terax-Snapshot-SHA256"))
		}
	}
	// 3b. 防重放校验：同一组有效时间戳与签名在窗口内二次重放必须直接拒绝 403
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, dlPath, nil)
		req.Header.Set(syncHeaderTimestamp, nowTS)
		req.Header.Set(syncHeaderSignature, validSig)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("replayed HMAC signature must return 403, got %d (%s)", w.Code, w.Body.String())
		}
	}
	// 3c. 使用新 Nonce 重新签名可放行一次，再次重放同样拒绝 403
	mock.ExpectQuery("SELECT \\* FROM `terax_offline_snapshot` WHERE `version` = \\?").
		WithArgs("v20261208_120000", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "version", "file_name", "sha256", "size_bytes", "item_count"}).
			AddRow(uint64(1), "v20261208_120000", snapFile, "abc123", int64(11), 100))
	nonceSig := ComputeSyncSignatureWithNonce("hmac-super-secret", http.MethodGet, dlPath, nowTS, "nonce-abc-1")
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, dlPath, nil)
		req.Header.Set(syncHeaderTimestamp, nowTS)
		req.Header.Set(syncHeaderNonce, "nonce-abc-1")
		req.Header.Set(syncHeaderSignature, nonceSig)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("fresh nonce HMAC expected 200, got %d", w.Code)
		}
	}
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, dlPath, nil)
		req.Header.Set(syncHeaderTimestamp, nowTS)
		req.Header.Set(syncHeaderNonce, "nonce-abc-1")
		req.Header.Set(syncHeaderSignature, nonceSig)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("replayed nonce HMAC must return 403, got %d", w.Code)
		}
	}

	// 4. 管理员接口 RBAC 鉴权：无 terax:snapshot:list 权限的低权限后台账号必须返回 403
	config.C.Snapshot.SigningSecret = ""
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/terax/admin/sync/list"},
		{http.MethodPost, "/api/terax/admin/sync/build"},
		{http.MethodGet, "/api/terax/admin/sync/download/v20261208_120000"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("X-Test-UID", "20")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("low-priv admin %s %s expected 403, got %d (%s)", tc.method, tc.path, w.Code, w.Body.String())
		}
	}

	// 4b. 持有 terax:snapshot:list 权限的账号可下载
	mock.ExpectQuery("SELECT \\* FROM `terax_offline_snapshot` WHERE `version` = \\?").
		WithArgs("v20261208_120000", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "version", "file_name", "sha256", "size_bytes", "item_count"}).
			AddRow(uint64(1), "v20261208_120000", snapFile, "abc123", int64(11), 100))
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/terax/admin/sync/download/v20261208_120000", nil)
		req.Header.Set("X-Test-UID", "21")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.String() != "zst-payload" {
			t.Fatalf("authorized snapshot admin download expected 200 payload, got code=%d body=%q", w.Code, w.Body.String())
		}
	}

	// 4c. 超级管理员 (*:*:*) 亦可下载
	mock.ExpectQuery("SELECT \\* FROM `terax_offline_snapshot` WHERE `version` = \\?").
		WithArgs("v20261208_120000", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "version", "file_name", "sha256", "size_bytes", "item_count"}).
			AddRow(uint64(1), "v20261208_120000", snapFile, "abc123", int64(11), 100))
	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/terax/admin/sync/download/v20261208_120000", nil)
		req.Header.Set("X-Test-UID", "1")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.String() != "zst-payload" {
			t.Fatalf("superadmin download expected 200 payload, got code=%d body=%q", w.Code, w.Body.String())
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}
