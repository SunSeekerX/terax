package terax_server

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"terax_server/internal/base"
	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	"terax_server/internal/drivers/calculators/ai_llm"
	"terax_server/internal/drivers/calculators/compat_power"
	"terax_server/internal/drivers/calculators/gaming"
	"terax_server/internal/drivers/calculators/sn_decode"
	"terax_server/internal/drivers/calculators/video_codec"
	_ "terax_server/internal/drivers/categories/all"
	catreg "terax_server/internal/drivers/categories/contract"
	_ "terax_server/internal/drivers/ingestors/all"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
	"terax_server/internal/modules/catalog"
	"terax_server/internal/modules/compare"
	"terax_server/internal/modules/offline_sync"
	"terax_server/internal/shell"
	"terax_server/migrations"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/redisfixture"
)

type testPermRedisFixture struct {
	kv map[string]string
}

func (f *testPermRedisFixture) ProcessCommand(_ context.Context, cmd redis.Cmder) error {
	args := cmd.Args()
	cmd.SetErr(nil)
	if len(args) >= 2 && strings.EqualFold(args[0].(string), "get") {
		if val, ok := f.kv[args[1].(string)]; ok {
			cmd.(*redis.StringCmd).SetVal(val)
		} else {
			cmd.SetErr(redis.Nil)
		}
		return nil
	}
	return nil
}

func (f *testPermRedisFixture) ProcessCommands(ctx context.Context, cmds []redis.Cmder) error {
	for _, c := range cmds {
		if err := f.ProcessCommand(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

func TestAll12CategoriesRegistered(t *testing.T) {
	all := catreg.AllMeta()
	if len(all) < 18 {
		t.Fatalf("expected >= 18 independent hardware categories, got %d", len(all))
	}
	for _, key := range []string{
		"desktop_gpu", "laptop_gpu", "ai_gpu", "workstation_gpu",
		"desktop_cpu", "laptop_cpu", "server_cpu",
		"phone_soc", "edge_soc",
		"motherboard", "ram", "storage", "psu", "cooler", "pc_case", "monitor", "device", "expansion",
	} {
		if _, ok := catreg.Get(key); !ok {
			t.Errorf("missing category driver %q", key)
		}
	}
	for _, alias := range []string{"gpu", "cpu", "mobile_soc"} {
		if _, ok := catreg.Get(alias); !ok {
			t.Errorf("missing legacy alias resolution for %q", alias)
		}
	}
}

func TestSingleOwnerServiceStorePreventsDuplicateRegistration(t *testing.T) {
	store := host.NewServiceStore()
	if err := host.ProvideService[string](store, "first"); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if err := host.ProvideService[string](store, "second"); err == nil {
		t.Fatalf("expected duplicate single-owner registration error")
	}
}

func TestPrototypeDeltaModInheritanceAndCalculators(t *testing.T) {
	// 1. 验证 Prototype + Delta 魔改继承：RTX 2080Ti 22G 魔改卡仅覆写显存与散热
	baseSpec := map[string]any{
		"vram_gb": 11.0, "memory_bandwidth_gbs": 616.0, "fp16_tflops": 107.6,
		"length_mm": 267.0, "slot_width": 2.0, "cooling_type": "dual_fan",
	}
	modDelta := map[string]any{
		"vram_gb": 22.0, "cooling_type": "blower",
	}
	eff := canonical.ResolveSpecs(baseSpec, modDelta)
	if canonical.Float64(eff, "vram_gb") != 22.0 || canonical.Float64(eff, "memory_bandwidth_gbs") != 616.0 {
		t.Fatalf("delta merge failed: %+v", eff)
	}

	// 2. 验证 AI LLM 双卡魔改 2080Ti 22G 跑 Qwen3-32B Q4_K_M 算力模拟
	mod2080 := contract.EffectiveHardwareItem{
		Slug: "rtx_2080ti_22g_mod", Category: "gpu", DisplayName: "RTX 2080 Ti 22G 涡轮魔改",
		TDPWatts: 250, IsModded: true, ModRiskLevel: "medium", Specs: eff,
	}
	qwen32 := contract.AIModelProfile{
		Slug: "qwen3_32b", Name: "Qwen3-32B", TaskType: "llm",
		ParamsBillions: 32.8, ActiveBillions: 32.8, NumLayers: 64, NumKVHeads: 8, HeadDim: 128, DefaultContext: 16384,
	}
	llmRes, err := ai_llm.Evaluate(ai_llm.Input{
		Devices: []ai_llm.DeviceSlot{{Item: mod2080, Count: 2}}, Model: qwen32, Quant: "q4_k_m", ContextLen: 16384,
	})
	if err != nil {
		t.Fatalf("ai_llm eval failed: %v", err)
	}
	if llmRes.TotalVRAMGB != 44.0 || llmRes.FitStatus != "ok" || llmRes.EstTokPerSecHigh <= 20 {
		t.Fatalf("unexpected llm result: %+v", llmRes)
	}

	// 3. 验证装机兼容 & 电源防烧校验（故意配小电源 + 错插槽主板触发 error）
	compatRes := compat_power.Evaluate([]compat_power.PartEntry{
		{Item: contract.EffectiveHardwareItem{Category: "cpu", DisplayName: "9800X3D", TDPWatts: 120, Specs: map[string]any{"socket": "AM5"}}, Count: 1},
		{Item: contract.EffectiveHardwareItem{Category: "motherboard", DisplayName: "Z790", Specs: map[string]any{"socket": "LGA1700", "memory_type": "DDR5"}}, Count: 1},
		{Item: mod2080, Count: 2},
		{Item: contract.EffectiveHardwareItem{Category: "psu", DisplayName: "550W", Specs: map[string]any{"rated_watts": 550.0}}, Count: 1},
	})
	if compatRes.Status != "error" || len(compatRes.Issues) < 2 {
		t.Fatalf("expected socket+psu errors, got %+v", compatRes)
	}

	// 4. 验证游戏显存溢出预警
	gameRes, err := gaming.Evaluate(gaming.Input{
		GPU: &contract.EffectiveHardwareItem{
			Category: "gpu", TierScore: 160, Specs: map[string]any{"vram_gb": 8.0},
		},
		Game: contract.GameProfile{
			Slug: "wukong", Name: "黑神话：悟空", Platform: "pc", BaselineGPUScore: 150, VRAM2160PGB: 14.0,
		},
		Resolution: "2160p",
	})
	if err != nil || !gameRes.VRAMOverflow || gameRes.Bottleneck != "vram_starved" {
		t.Fatalf("expected vram overflow warning, got %+v err=%v", gameRes, err)
	}

	// 5. 验证视频编解码矩阵（Intel QuickSync 4:2:2 硬解补位）
	vcRes := video_codec.Evaluate(
		&mod2080,
		&contract.EffectiveHardwareItem{DisplayName: "i5-13600K", Specs: map[string]any{"quicksync_422_10bit": true}},
	)
	if !vcRes.Matrix[2].DecodeHW {
		t.Fatalf("expected 4:2:2 10bit HW decode via QuickSync")
	}

	// 6. 验证华硕 SN 矿潮期解码（M = 2021）
	snRes := sn_decode.Decode("ASUS", "M5YVCM012345", []contract.SNRule{
		{Brand: "ASUS", RuleName: "华硕显卡SN", Pattern: `^([A-Z])([1-9A-C])`, YearGroup: 1, MonthGroup: 2, YearFormat: "alpha_asus", MonthFormat: "hex_1_c", WarrantyYears: 3, PersonalRMA: true},
	}, time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC))
	if !snRes.Matched || snRes.ManufactureYear != 2021 || snRes.ManufactureMonth != 5 || snRes.MiningEraRisk != "high" {
		t.Fatalf("unexpected sn decode result: %+v", snRes)
	}
}

func TestFullModuleBootstrapAndEventWiring(t *testing.T) {
	// 验证全部 8 个垂直积木可无循环、无重复注册地装配进 Host，且跨模块强类型事件正常触达 offline_sync
	h := host.New(nil, nil, "", nil, nil)
	if err := h.RegisterModules(shell.DefaultModules()...); err != nil {
		t.Fatalf("bootstrap default modules failed: %v", err)
	}
	if len(h.Modules()) != 8 {
		t.Fatalf("expected 8 modules, got %d", len(h.Modules()))
	}
	var syncMod *offline_sync.Module
	for _, m := range h.Modules() {
		if sm, ok := m.(*offline_sync.Module); ok {
			syncMod = sm
		}
	}
	if syncMod == nil {
		t.Fatalf("offline_sync module missing")
	}
	if syncMod.IsDirty() {
		t.Fatalf("expected clean state initially")
	}
	host.Publish(context.Background(), h.Events, contract.HardwareCatalogUpdatedEvent{Reason: "test"})
	if !syncMod.IsDirty() {
		t.Fatalf("cross-module HardwareCatalogUpdatedEvent did not reach offline_sync")
	}
}

func TestCatalogDeletionInvalidatesLeaderboardAndMarksSnapshotDirty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	prevRedis := rds.Client
	fakeRedis := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	fakeRedis.AddHook(redisfixture.NewHook(&testPermRedisFixture{
		kv: map[string]string{
			base.AdminPermissions(1): `["terax:catalog:remove"]`,
			base.AdminPermissions(2): `["terax:catalog:list"]`,
		},
	}))
	rds.Client = fakeRedis
	t.Cleanup(func() { rds.Client = prevRedis; _ = fakeRedis.Close() })

	r := gin.New()
	adm := r.Group("/api", func(c *gin.Context) {
		switch c.GetHeader("X-Test-UID") {
		case "1":
			c.Set(base.CtxUserID, 1)
			c.Set(base.CtxUserName, "admin")
		case "2":
			c.Set(base.CtxUserID, 2)
			c.Set(base.CtxUserName, "viewer")
		}
		c.Next()
	})
	h := host.New(db, fakeRedis, "", r.Group("/api"), adm)
	syncMod := offline_sync.New()
	if err := h.RegisterModules(catalog.New(), compare.New(), syncMod); err != nil {
		t.Fatal(err)
	}
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		t.Fatal("catalog query port missing")
	}
	if _, ok := port.(contract.CatalogSnapshotQueryPort); !ok {
		t.Fatal("snapshot scan capability not wired")
	}
	expectScan := func() {
		mock.ExpectBegin()
		mock.ExpectQuery("SELECT .* FROM `terax_product`.*ORDER BY.*LIMIT").WillReturnRows(sqlmock.NewRows([]string{"product_id"}))
		mock.ExpectQuery("SELECT .* FROM terax_variant v.*ORDER BY.*LIMIT").WillReturnRows(sqlmock.NewRows([]string{"product_id", "variant_id"}))
		mock.ExpectCommit()
	}
	getRank := func(stage string) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/terax/leaderboard?category=server_cpu&metric=tier_score&limit=1", nil))
		if w.Code != 200 {
			t.Fatalf("ranking(%s): %d %s", stage, w.Code, w.Body.String())
		}
	}
	expectScan()
	getRank("initial")
	getRank("cached") // second request must hit the cache.

	// 无删除权限账号必须被 RBAC 拒绝（403）
	reqDenied := httptest.NewRequest("DELETE", "/api/terax/admin/products/1", nil)
	reqDenied.Header.Set("X-Test-UID", "2")
	wDenied := httptest.NewRecorder()
	r.ServeHTTP(wDenied, reqDenied)
	if wDenied.Code != 403 {
		t.Fatalf("expected 403 for viewer deleting product, got %d %s", wDenied.Code, wDenied.Body.String())
	}

	// 有删除权限账号应执行 Fail-Closed 安全审计 -> 删除产品 -> 刷新缓存与快照脏标记 -> 异步操作日志
	mock.MatchExpectationsInOrder(false)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `mon_security_audit`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `mon_security_audit`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `terax_product`.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "category"}).AddRow(1, "deleted_cpu", "server_cpu"))
	mock.ExpectQuery("SELECT `slug` FROM `terax_variant`").WillReturnRows(sqlmock.NewRows([]string{"slug"}).AddRow("deleted_cpu_variant"))
	mock.ExpectExec("DELETE FROM `terax_product`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `mon_security_audit`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `mon_oper_log`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	reqOK := httptest.NewRequest("DELETE", "/api/terax/admin/products/1", nil)
	reqOK.Header.Set("X-Test-UID", "1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, reqOK)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"code":200`) {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	if !syncMod.IsDirty() {
		t.Fatal("committed deletion did not dirty offline snapshot")
	}
	expectScan()
	getRank("post-delete")
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := mock.ExpectationsWereMet()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSeedJSONRevocationAndIndependentSourcesReachCatalogAndSnapshot(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	h := host.New(db, nil, "", nil, nil)
	if err := h.RegisterModules(shell.DefaultModules()...); err != nil {
		t.Fatal(err)
	}
	svc, ok := host.UseService[*catalog.Service](h.Services)
	if !ok {
		t.Fatal("catalog service missing")
	}
	var snapshot *offline_sync.Module
	for _, module := range h.Modules() {
		if m, ok := module.(*offline_sync.Module); ok {
			snapshot = m
		}
	}
	if snapshot == nil || snapshot.IsDirty() {
		t.Fatal("snapshot module not initialized cleanly")
	}
	dir := t.TempDir()
	write := func(name string, value any) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("benchmark_deletes.json", []ingcontract.SeedBenchmarkDelete{{ProductSlug: "product", VariantSlug: "variant", Suite: "suite", Scenario: "default", Source: "old_lab"}})
	write("benchmarks.json", []ingcontract.SeedBenchmark{
		{ProductSlug: "product", VariantSlug: "variant", Suite: "suite", Scenario: "default", Source: "评测甲", Score: 100, PowerWatts: 10, Unit: "pts"},
		{ProductSlug: "product", VariantSlug: "variant", Suite: "suite", Scenario: "default", Source: "评测乙", Score: 200, TempC: 30, Unit: "pts"},
	})
	driver, ok := ingcontract.Get("seed_json")
	if !ok {
		t.Fatal("seed JSON driver missing")
	}
	bundle, err := driver.Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Benchmarks) != 2 || len(bundle.DeleteBenchmarks) != 1 {
		t.Fatalf("seed contract lost observations or revocation: %+v", bundle)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `slug` FROM `terax_product` WHERE `slug` IN (?)")).WithArgs("product").WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(11, "product"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `product_id`, `slug` FROM `terax_variant` WHERE `slug` IN (?)")).WithArgs("variant").WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug"}).AddRow(22, 11, "variant"))
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `terax_benchmark` WHERE (`product_id` = ? AND `suite` = ?) AND `variant_id` = ? AND LOWER(TRIM(`scenario`)) = ? AND BINARY TRIM(`source`) = ?")).WithArgs(11, "suite", 22, "default", "old_lab").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `slug` FROM `terax_variant` WHERE `slug` IN (?)")).WithArgs("variant").WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(22, "variant"))
	mock.ExpectExec("INSERT INTO `terax_benchmark` .* ON DUPLICATE KEY UPDATE").WillReturnResult(sqlmock.NewResult(1, 2))
	mock.ExpectCommit()
	counts, err := svc.ImportSeedBundle(context.Background(), bundle)
	if err != nil {
		t.Fatal(err)
	}
	if counts["benchmarks"] != 2 || counts["benchmarks_deleted"] != 1 || !snapshot.IsDirty() {
		t.Fatalf("source isolation/revocation/snapshot wiring failed: %+v dirty=%v", counts, snapshot.IsDirty())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEmbeddedMigrationsAndSeedInitSQL(t *testing.T) {
	expectedMySQL := []string{
		"mysql/001_sys_baseline.sql",
		"mysql/002_terax_hardware.sql",
		"mysql/003_terax_seed_init.sql",
	}
	for _, name := range expectedMySQL {
		raw, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatalf("missing embedded migration %s: %v", name, err)
		}
		if len(raw) < 1024 {
			t.Fatalf("embedded migration %s unexpectedly small: %d bytes", name, len(raw))
		}
	}
	if raw, err := fs.ReadFile(migrations.FS, "clickhouse/001_terax_ch_baseline.sql"); err != nil || len(raw) < 512 {
		t.Fatalf("missing or invalid embedded clickhouse baseline: err=%v len=%d", err, len(raw))
	}

	// 核对 002 基线已含 image_key 列与全部 7 个规模化复合索引，无需历史补丁文件
	hwDDL, _ := fs.ReadFile(migrations.FS, "mysql/002_terax_hardware.sql")
	hwStr := string(hwDDL)
	if strings.Count(hwStr, "`image_key`") < 2 {
		t.Fatalf("expected 002_terax_hardware.sql to declare image_key on both product and variant tables")
	}
	for _, idx := range []string{
		"idx_terax_product_status_cat_tier",
		"idx_terax_product_status_cat_year",
		"idx_terax_product_status_cat_price",
		"idx_terax_product_status_brand_cat",
		"idx_terax_variant_prod_mod",
		"idx_terax_variant_mod_tier",
		"idx_terax_bench_prod_var",
	} {
		if !strings.Contains(hwStr, idx) {
			t.Errorf("002_terax_hardware.sql missing scale index %s", idx)
		}
	}

	// 核对全部内嵌全品类硬件 zstd 种子包可完整解压、通过全品类驱动离线校验，且跨包零 chip/product/variant 唯一键冲突
	seedEntries, err := fs.ReadDir(migrations.FS, "seeds")
	if err != nil {
		t.Fatalf("read embedded seeds dir failed: %v", err)
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		t.Fatalf("zstd reader: %v", err)
	}
	defer dec.Close()

	chipOwner := make(map[string]string)
	prodOwner := make(map[string]string)
	varOwner := make(map[string]string)
	seedFiles := 0
	totalSeedProducts := 0
	for _, entry := range seedEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json.zst") {
			continue
		}
		seedFiles++
		zstBytes, rerr := fs.ReadFile(migrations.FS, "seeds/"+entry.Name())
		if rerr != nil {
			t.Fatalf("read embedded seed %s failed: %v", entry.Name(), rerr)
		}
		rawSeed, derr := dec.DecodeAll(zstBytes, nil)
		if derr != nil {
			t.Fatalf("decompress %s failed: %v", entry.Name(), derr)
		}
		var bundle ingcontract.CanonicalSeedBundle
		if uerr := json.Unmarshal(rawSeed, &bundle); uerr != nil {
			t.Fatalf("unmarshal %s failed: %v", entry.Name(), uerr)
		}
		if verr := catalog.ValidateSeedBundle(&bundle); verr != nil {
			t.Fatalf("embedded %s failed ValidateSeedBundle: %v", entry.Name(), verr)
		}
		totalSeedProducts += len(bundle.Products)
		for _, c := range bundle.Chips {
			if prev, dup := chipOwner[c.Code]; dup {
				t.Errorf("cross-seed chip.code collision %q between %s and %s", c.Code, prev, entry.Name())
			}
			chipOwner[c.Code] = entry.Name()
		}
		for _, p := range bundle.Products {
			if prev, dup := prodOwner[p.Slug]; dup {
				t.Errorf("cross-seed product.slug collision %q between %s and %s", p.Slug, prev, entry.Name())
			}
			prodOwner[p.Slug] = entry.Name()
		}
		for _, v := range bundle.Variants {
			if prev, dup := varOwner[v.Slug]; dup {
				t.Errorf("cross-seed variant.slug collision %q between %s and %s", v.Slug, prev, entry.Name())
			}
			varOwner[v.Slug] = entry.Name()
		}
	}
	for vSlug, vFile := range varOwner {
		if pFile, dup := prodOwner[vSlug]; dup {
			t.Errorf("cross-seed variant/product slug collision %q between %s and %s", vSlug, vFile, pFile)
		}
	}
	if seedFiles < 12 || totalSeedProducts < 37000 {
		t.Fatalf("expected >= 12 embedded seed files and >= 37000 products, got files=%d products=%d", seedFiles, totalSeedProducts)
	}

	// 核对 003 初始化 SQL 覆盖全部 7 张硬件生态主表
	seedSQL, _ := fs.ReadFile(migrations.FS, "mysql/003_terax_seed_init.sql")
	s := string(seedSQL)
	for _, tbl := range []string{
		"INSERT INTO `terax_chip`",
		"INSERT INTO `terax_product`",
		"INSERT INTO `terax_variant`",
		"INSERT INTO `terax_benchmark`",
		"INSERT INTO `terax_ai_model`",
		"INSERT INTO `terax_game_profile`",
		"INSERT INTO `terax_sn_rule`",
	} {
		if !strings.Contains(s, tbl) {
			t.Errorf("003_terax_seed_init.sql missing statements for %s", tbl)
		}
	}
	if c := strings.Count(s, "INSERT INTO `terax_product`"); c < 200 {
		t.Fatalf("expected >= 200 product inserts in 003_terax_seed_init.sql, got %d", c)
	}
	if c := strings.Count(s, "INSERT INTO `terax_variant`"); c < 30 {
		t.Fatalf("expected >= 30 variant inserts in 003_terax_seed_init.sql, got %d", c)
	}
}
