package catalog

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	_ "terax_server/internal/drivers/categories/all"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func newMockCatalogService(t *testing.T) (*Service, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		_ = sqlDB.Close()
		t.Fatalf("gorm.Open: %v", err)
	}
	svc := NewService(gormDB, host.NewEventBus())
	cleanup := func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet sqlmock expectations: %v", err)
		}
		_ = sqlDB.Close()
	}
	return svc, mock, cleanup
}

func TestValidateSeedBundleOfflineAndScale(t *testing.T) {
	validBundle := &ingcontract.CanonicalSeedBundle{
		Chips: []ingcontract.SeedChip{
			{
				Code: "ZEN5_TEST", Category: "cpu", Vendor: "AMD", Architecture: "Zen 5", ProcessNM: "TSMC 4nm",
				BaseSpecs: map[string]any{"socket": "AM5", "memory_type": "DDR5"},
			},
			{
				Code: "TU102_TEST", Category: "gpu", Vendor: "NVIDIA", Architecture: "Turing", ProcessNM: "12nm",
				BaseSpecs: map[string]any{"memory_bandwidth_gbs": 616.0},
			},
		},
		Products: []ingcontract.SeedProduct{
			{
				Slug: "r7_9800x3d", ChipCode: "ZEN5_TEST", Category: "cpu", Brand: "AMD", Series: "Ryzen 9000",
				ModelName: "Ryzen 7 9800X3D", ReleaseYear: 2024, TierScore: 220, TDPWatts: 120,
				Specs: map[string]any{"cores": 8, "threads": 16},
			},
			{
				Slug: "rtx_2080ti_11g", ChipCode: "TU102_TEST", Category: "gpu", Brand: "NVIDIA", Series: "RTX 20",
				ModelName: "RTX 2080 Ti", ReleaseYear: 2018, TierScore: 145, TDPWatts: 250,
				Specs: map[string]any{"vram_gb": 11.0},
			},
		},
		Variants: []ingcontract.SeedVariant{
			{
				ProductSlug: "rtx_2080ti_11g", Slug: "rtx_2080ti_22g_mod", Kind: "mod", Brand: "魔改炼丹卡",
				VariantName: "RTX 2080 Ti 22GB 涡轮魔改", IsModded: true, ModType: "vram_doubled",
				DeltaSpecs: map[string]any{"vram_gb": 22.0, "cooling_type": "blower"},
			},
		},
		Benchmarks: []ingcontract.SeedBenchmark{
			{ProductSlug: "rtx_2080ti_11g", VariantSlug: "rtx_2080ti_22g_mod", Suite: "llama_q4", Score: 34.5, Unit: "tok_s"},
		},
		AIModels: []contract.AIModelProfile{
			{Slug: "qwen3_32b", Name: "Qwen3-32B", TaskType: "llm", ParamsBillions: 32.8},
		},
		Games: []contract.GameProfile{
			{Slug: "wukong", Name: "黑神话：悟空", Platform: "pc"},
		},
		SNRules: []contract.SNRule{
			{Brand: "ASUS", RuleName: "asus_gpu", Pattern: `^([A-Z])([1-9A-C])`},
		},
	}

	if err := ValidateSeedBundle(validBundle); err != nil {
		t.Fatalf("expected valid bundle to pass, got: %v", err)
	}

	// Unknown chipCode offline must fail (chip self-containment).
	badChipRef := &ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{
			{Slug: "orphan_cpu", ChipCode: "MISSING_DIE", Category: "cpu", Brand: "Intel", ModelName: "Orphan", Specs: map[string]any{"cores": 8, "socket": "LGA1700"}},
		},
	}
	if err := ValidateSeedBundle(badChipRef); err == nil || !strings.Contains(err.Error(), "MISSING_DIE") {
		t.Fatalf("expected unknown chipCode error, got: %v", err)
	}

	// Invalid category spec (CPU without cores).
	badSpec := &ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{
			{Slug: "zero_core_cpu", Category: "cpu", Brand: "Intel", ModelName: "Broken", Specs: map[string]any{"socket": "LGA1700"}},
		},
	}
	if err := ValidateSeedBundle(badSpec); err == nil || !strings.Contains(err.Error(), "positive cores") {
		t.Fatalf("expected cpu ValidateSpec failure, got: %v", err)
	}

	// Variant delta zeroing vram_gb must fail GPU ValidateSpec.
	badVariantDelta := &ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{
			{Slug: "gpu_a", Category: "gpu", Brand: "NVIDIA", ModelName: "GPU A", Specs: map[string]any{"vram_gb": 12.0, "memory_bandwidth_gbs": 500.0}},
		},
		Variants: []ingcontract.SeedVariant{
			{ProductSlug: "gpu_a", Slug: "gpu_a_broken", VariantName: "Broken Mod", DeltaSpecs: map[string]any{"vram_gb": 0.0}},
		},
	}
	if err := ValidateSeedBundle(badVariantDelta); err == nil || !strings.Contains(err.Error(), "vram_gb") {
		t.Fatalf("expected variant ValidateSpec failure, got: %v", err)
	}

	// Duplicate product slug and variant colliding with product slug.
	dupProd := &ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{
			{Slug: "dup_cpu", Category: "cpu", Brand: "AMD", ModelName: "CPU 1", Specs: map[string]any{"cores": 4, "socket": "AM4"}},
			{Slug: "dup_cpu", Category: "cpu", Brand: "AMD", ModelName: "CPU 2", Specs: map[string]any{"cores": 6, "socket": "AM4"}},
		},
	}
	if err := ValidateSeedBundle(dupProd); err == nil || !strings.Contains(err.Error(), "duplicate product slug") {
		t.Fatalf("expected duplicate product slug error, got: %v", err)
	}

	// MySQL VARCHAR length overflow.
	tooLongSlug := &ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{
			{Slug: strings.Repeat("a", 129), Category: "cpu", Brand: "AMD", ModelName: "Long", Specs: map[string]any{"cores": 4, "socket": "AM5"}},
		},
	}
	if err := ValidateSeedBundle(tooLongSlug); err == nil || !strings.Contains(err.Error(), "exceeds mysql limit 128") {
		t.Fatalf("expected mysql length error, got: %v", err)
	}

	// Scale check: 10,000 CPUs sharing 50 dies validates cleanly with O(1) chip lookup.
	scaleBundle := &ingcontract.CanonicalSeedBundle{
		Chips:    make([]ingcontract.SeedChip, 0, 50),
		Products: make([]ingcontract.SeedProduct, 0, 10000),
	}
	for i := 0; i < 50; i++ {
		scaleBundle.Chips = append(scaleBundle.Chips, ingcontract.SeedChip{
			Code: fmt.Sprintf("CPU_DIE_%02d", i), Category: "cpu", Vendor: "Intel", Architecture: "Core",
			BaseSpecs: map[string]any{"socket": "LGA1700"},
		})
	}
	for i := 0; i < 10000; i++ {
		scaleBundle.Products = append(scaleBundle.Products, ingcontract.SeedProduct{
			Slug: fmt.Sprintf("cpu_sku_%05d", i), ChipCode: fmt.Sprintf("CPU_DIE_%02d", i%50),
			Category: "cpu", Brand: "Intel", ModelName: fmt.Sprintf("CPU Model %d", i),
			Specs: map[string]any{"cores": 8},
		})
	}
	start := time.Now()
	if err := ValidateSeedBundle(scaleBundle); err != nil {
		t.Fatalf("10,000-CPU ValidateSeedBundle failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("10,000-CPU ValidateSeedBundle unexpectedly slow: %s", elapsed)
	}
}

func TestCatalogStatsSQL(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	mock.ExpectQuery("SELECT `category`, COUNT\\(\\*\\) AS `cnt` FROM `terax_product` WHERE `status` = \\? GROUP BY `category`").
		WithArgs("active").
		WillReturnRows(sqlmock.NewRows([]string{"category", "cnt"}).
			AddRow("cpu", int64(12500)).
			AddRow("gpu", int64(420)))

	mock.ExpectQuery("SELECT p.`category` AS `category`, COUNT\\(\\*\\) AS `cnt`, COALESCE\\(SUM\\(CASE WHEN v.`is_modded` = 1 THEN 1 ELSE 0 END\\), 0\\) AS `mod_cnt` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? GROUP BY p.`category`").
		WithArgs("active").
		WillReturnRows(sqlmock.NewRows([]string{"category", "cnt", "mod_cnt"}).
			AddRow("gpu", int64(80), int64(35)).
			AddRow("cpu", int64(10), int64(4)))

	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `terax_ai_model`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(25)))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `terax_game_profile`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(20)))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `terax_sn_rule`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(16)))

	stats, err := svc.CatalogStats(context.Background())
	if err != nil {
		t.Fatalf("CatalogStats failed: %v", err)
	}
	if stats.TotalItems != 13010 || stats.ModdedItems != 39 {
		t.Fatalf("unexpected totals: %+v", stats)
	}
	if stats.ByCategory["cpu"] != 12510 || stats.ByCategory["gpu"] != 500 {
		t.Fatalf("unexpected byCategory: %+v", stats.ByCategory)
	}
	if stats.AIModelCount != 25 || stats.GameCount != 20 || stats.SNRuleCount != 16 {
		t.Fatalf("unexpected aux counts: %+v", stats)
	}
}

func TestGetEffectiveBySlugsDirectIndexedLookup(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	now := time.Now().UTC()
	prodCols := []string{
		"id", "slug", "chip_id", "category", "brand", "series", "model_name", "release_year",
		"msrp_cny", "ref_street_cny", "tier_score", "tdp_watts", "status", "image_key",
		"tags_json", "spec_json", "raw_extras_json", "search_text", "created_at", "updated_at",
	}
	varCols := []string{
		"id", "product_id", "slug", "kind", "brand", "variant_name", "image_key",
		"ref_street_cny", "tier_score_override", "is_modded", "mod_type", "mod_risk_level",
		"driver_notes", "warranty_policy", "known_pitfalls_json", "delta_spec_json",
		"thermal_pads_json", "tags_json", "search_text", "created_at", "updated_at",
	}
	chipCols := []string{"id", "code", "category", "vendor", "architecture", "process_nm", "base_spec_json", "raw_extras_json", "created_at", "updated_at"}
	bmCols := []string{"id", "product_id", "variant_id", "suite", "scenario", "score", "unit", "power_watts", "temp_c", "source", "created_at"}

	// 1. Direct active product query by slug IN ?
	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `status` = \\? AND `slug` IN \\(\\?,\\?,\\?\\)").
		WithArgs("active", "rtx_2080ti_22g_mod", "r7_9800x3d", "missing_slug").
		WillReturnRows(sqlmock.NewRows(prodCols).
			AddRow(uint64(2), "r7_9800x3d", uint64(20), "cpu", "AMD", "Ryzen 9000", "Ryzen 7 9800X3D", 2024,
				3799.0, 3699.0, 220.0, 120.0, "active", "products/9800x3d.webp",
				`["游戏神U"]`, `{"cores":8}`, `{}`, "r7_9800x3d amd ryzen 7 9800x3d", now, now))

	// 2. Direct variant query by slug IN ?
	mock.ExpectQuery("SELECT \\* FROM `terax_variant` WHERE `slug` IN \\(\\?,\\?,\\?\\)").
		WithArgs("rtx_2080ti_22g_mod", "r7_9800x3d", "missing_slug").
		WillReturnRows(sqlmock.NewRows(varCols).
			AddRow(uint64(101), uint64(1), "rtx_2080ti_22g_mod", "mod", "魔改炼丹卡", "RTX 2080 Ti 22GB 涡轮魔改", "",
				2680.0, 152.0, true, "vram_doubled", "medium", "官方驱动", "店保3个月", `["测坏块"]`,
				`{"vram_gb":22,"tdp_watts":260,"cooling_type":"blower"}`, `[]`, `["22G显存"]`, "rtx_2080ti_22g_mod", now, now))

	// 3. Parent product lookup for matched variant (id = 1)
	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `id` IN \\(\\?\\) AND `status` = \\?").
		WithArgs(uint64(1), "active").
		WillReturnRows(sqlmock.NewRows(prodCols).
			AddRow(uint64(1), "rtx_2080ti_11g", uint64(10), "gpu", "NVIDIA", "RTX 20", "RTX 2080 Ti", 2018,
				9999.0, 1900.0, 145.0, 250.0, "active", "products/2080ti.webp",
				`["经典旗舰","22G显存"]`, `{"vram_gb":11,"cooling_type":"dual_fan"}`, `{}`, "rtx_2080ti_11g", now, now))

	// 4. Only referenced chips (id IN (10, 20) — map iteration order non-deterministic, match 2 args)
	mock.ExpectQuery("SELECT \\* FROM `terax_chip` WHERE `id` IN \\(\\?,\\?\\)").
		WillReturnRows(sqlmock.NewRows(chipCols).
			AddRow(uint64(10), "TU102", "gpu", "NVIDIA", "Turing", "12nm", `{"memory_bandwidth_gbs":616}`, `{}`, now, now).
			AddRow(uint64(20), "ZEN5", "cpu", "AMD", "Zen 5", "4nm", `{"socket":"AM5"}`, `{}`, now, now))

	// 5. Scoped benchmarks for matched product IDs and variant ID
	mock.ExpectQuery("SELECT \\* FROM `terax_benchmark` WHERE `product_id` IN \\(\\?,\\?\\) AND \\(`variant_id` = 0 OR `variant_id` IN \\(\\?\\)\\)").
		WillReturnRows(sqlmock.NewRows(bmCols).
			AddRow(uint64(1), uint64(1), uint64(0), "timespy", "default", 14200.0, "pts", 250.0, 74.0, "seed", now).
			AddRow(uint64(2), uint64(1), uint64(101), "llama_q4", "q4_k_m", 38.0, "tok_s", 260.0, 79.0, "seed", now).
			AddRow(uint64(3), uint64(2), uint64(0), "cb24_multi", "default", 1360.0, "pts", 120.0, 72.0, "seed", now))

	items, err := svc.GetEffectiveBySlugs(context.Background(), []string{"rtx_2080ti_22g_mod", "r7_9800x3d", "missing_slug", "rtx_2080ti_22g_mod"})
	if err != nil {
		t.Fatalf("GetEffectiveBySlugs failed: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items preserving input order & duplicates, got %d", len(items))
	}
	if items[0].Slug != "rtx_2080ti_22g_mod" || items[1].Slug != "r7_9800x3d" || items[2].Slug != "rtx_2080ti_22g_mod" {
		t.Fatalf("slug order mismatch: %q, %q, %q", items[0].Slug, items[1].Slug, items[2].Slug)
	}

	mod := items[0]
	if mod.Kind != contract.ItemKindMod || !mod.IsModded || mod.TierScore != 152 || mod.TDPWatts != 260 || mod.RefStreetCNY != 2680 {
		t.Fatalf("unexpected mod override fields: %+v", mod)
	}
	if canonical.Float64(mod.Specs, "vram_gb") != 22 || canonical.Float64(mod.Specs, "memory_bandwidth_gbs") != 616 {
		t.Fatalf("Prototype+Delta resolution mismatch: %+v", mod.Specs)
	}
	if mod.ImageKey != "products/2080ti.webp" || mod.ImageURL != "/upload/terax-media/products/2080ti.webp" {
		t.Fatalf("expected variant to inherit parent image, got key=%q url=%q", mod.ImageKey, mod.ImageURL)
	}
	if len(mod.Tags) != 2 {
		t.Fatalf("expected deduplicated merged tags [经典旗舰 22G显存], got %+v", mod.Tags)
	}
	if len(mod.Benchmarks) != 2 {
		t.Fatalf("expected parent + variant benchmarks merged (len=2), got %d", len(mod.Benchmarks))
	}
	if items[1].Architecture != "Zen 5" || canonical.String(items[1].Specs, "socket") != "AM5" {
		t.Fatalf("base product chip inheritance mismatch: %+v", items[1])
	}
}

func TestListEffectiveBaseOnlyDirectPaginationPushdown(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	now := time.Now().UTC()
	prodCols := []string{
		"id", "slug", "chip_id", "category", "brand", "series", "model_name", "release_year",
		"msrp_cny", "ref_street_cny", "tier_score", "tdp_watts", "status", "image_key",
		"tags_json", "spec_json", "raw_extras_json", "search_text", "created_at", "updated_at",
	}
	bmCols := []string{"id", "product_id", "variant_id", "suite", "scenario", "score", "unit", "power_watts", "temp_c", "source", "created_at"}

	// 10,000 CPUs, 0 variants -> direct OFFSET/LIMIT on base stream!
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `terax_product` WHERE `status` = \\? AND `category` = \\?").
		WithArgs("active", "desktop_cpu").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(10000)))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND p.`category` = \\?").
		WithArgs("active", "desktop_cpu").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))

	// Lightweight projection with OFFSET 2450 LIMIT 50 (page=50, pageSize=50)
	mock.ExpectQuery("SELECT `id`, `slug`, `brand`, `model_name`, `tier_score`, `ref_street_cny`, `tdp_watts`, `release_year` FROM `terax_product` WHERE `status` = \\? AND `category` = \\? ORDER BY `tier_score` DESC, `slug` ASC LIMIT \\? OFFSET \\?").
		WithArgs("active", "desktop_cpu", 50, 2450).
		WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "brand", "model_name", "tier_score", "ref_street_cny", "tdp_watts", "release_year"}).
			AddRow(uint64(5001), "cpu_5001", "Intel", "i5-13400", 120.0, 999.0, 65.0, 2023).
			AddRow(uint64(5002), "cpu_5002", "Intel", "i5-13400F", 119.5, 899.0, 65.0, 2023))

	// Hydration ONLY for page IDs (5001, 5002)
	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `id` IN \\(\\?,\\?\\)").
		WithArgs(uint64(5001), uint64(5002)).
		WillReturnRows(sqlmock.NewRows(prodCols).
			AddRow(uint64(5001), "cpu_5001", nil, "desktop_cpu", "Intel", "Core", "i5-13400", 2023, 1599.0, 999.0, 120.0, 65.0, "active", "", `[]`, `{"cores":10,"socket":"LGA1700"}`, `{}`, "cpu_5001", now, now).
			AddRow(uint64(5002), "cpu_5002", nil, "desktop_cpu", "Intel", "Core", "i5-13400F", 2023, 1399.0, 899.0, 119.5, 65.0, "active", "", `[]`, `{"cores":10,"socket":"LGA1700"}`, `{}`, "cpu_5002", now, now))

	mock.ExpectQuery("SELECT \\* FROM `terax_benchmark` WHERE `product_id` IN \\(\\?,\\?\\) AND `variant_id` = 0").
		WithArgs(uint64(5001), uint64(5002)).
		WillReturnRows(sqlmock.NewRows(bmCols))

	items, total, err := svc.ListEffective(context.Background(), contract.CatalogFilter{
		Category: "desktop_cpu",
		Page:     50,
		PageSize: 50,
	})
	if err != nil {
		t.Fatalf("ListEffective failed: %v", err)
	}
	if total != 10000 || len(items) != 2 || items[0].Slug != "cpu_5001" || items[1].Slug != "cpu_5002" {
		t.Fatalf("unexpected paginated result: total=%d items=%+v", total, items)
	}
}

func TestListEffectiveModdedOnlySkipsBaseProducts(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	now := time.Now().UTC()
	prodCols := []string{
		"id", "slug", "chip_id", "category", "brand", "series", "model_name", "release_year",
		"msrp_cny", "ref_street_cny", "tier_score", "tdp_watts", "status", "image_key",
		"tags_json", "spec_json", "raw_extras_json", "search_text", "created_at", "updated_at",
	}
	varCols := []string{
		"id", "product_id", "slug", "kind", "brand", "variant_name", "image_key",
		"ref_street_cny", "tier_score_override", "is_modded", "mod_type", "mod_risk_level",
		"driver_notes", "warranty_policy", "known_pitfalls_json", "delta_spec_json",
		"thermal_pads_json", "tags_json", "search_text", "created_at", "updated_at",
	}
	bmCols := []string{"id", "product_id", "variant_id", "suite", "scenario", "score", "unit", "power_watts", "temp_c", "source", "created_at"}

	// Notice: NO base terax_product COUNT or candidate query is expected!
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND v.`is_modded` = \\?").
		WithArgs("active", true).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))

	mock.ExpectQuery("SELECT v.`id`, v.`product_id`, v.`slug`, v.`variant_name`, v.`ref_street_cny`, v.`tier_score_override`, p.`ref_street_cny` AS `prod_ref_street_cny`, p.`tier_score` AS `prod_tier_score`, p.`tdp_watts`, p.`release_year` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND v.`is_modded` = \\? ORDER BY CASE WHEN v.`tier_score_override` > 0 THEN v.`tier_score_override` ELSE p.`tier_score` END DESC, v.`slug` ASC LIMIT \\?").
		WithArgs("active", true, 20).
		WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug", "variant_name", "ref_street_cny", "tier_score_override", "prod_ref_street_cny", "prod_tier_score", "tdp_watts", "release_year"}).
			AddRow(uint64(10), uint64(1), "rtx_4090_48g_mod", "RTX 4090 48GB 涡轮", 24800.0, 355.0, 14800.0, 350.0, 450.0, 2022))

	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(1)).
		WillReturnRows(sqlmock.NewRows(prodCols).
			AddRow(uint64(1), "rtx_4090_24g", nil, "gpu", "NVIDIA", "RTX 40", "RTX 4090", 2022, 12999.0, 14800.0, 350.0, 450.0, "active", "", `[]`, `{"vram_gb":24,"memory_bandwidth_gbs":1008}`, `{}`, "rtx_4090_24g", now, now))

	mock.ExpectQuery("SELECT \\* FROM `terax_variant` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(10)).
		WillReturnRows(sqlmock.NewRows(varCols).
			AddRow(uint64(10), uint64(1), "rtx_4090_48g_mod", "mod", "华强北AI魔改", "RTX 4090 48GB 涡轮", "", 24800.0, 355.0, true, "vram_doubled", "medium", "", "", `[]`, `{"vram_gb":48}`, `[]`, `[]`, "rtx_4090_48g_mod", now, now))

	mock.ExpectQuery("SELECT \\* FROM `terax_benchmark` WHERE `product_id` IN \\(\\?\\) AND \\(`variant_id` = 0 OR `variant_id` IN \\(\\?\\)\\)").
		WithArgs(uint64(1), uint64(10)).
		WillReturnRows(sqlmock.NewRows(bmCols))

	modOnly := true
	items, total, err := svc.ListEffective(context.Background(), contract.CatalogFilter{
		ModdedOnly: &modOnly,
		Page:       1,
		PageSize:   20,
	})
	if err != nil {
		t.Fatalf("ListEffective(moddedOnly=true) failed: %v", err)
	}
	if total != 1 || len(items) != 1 || !items[0].IsModded || canonical.Float64(items[0].Specs, "vram_gb") != 48 {
		t.Fatalf("unexpected modded result: total=%d items=%+v", total, items)
	}
}

func TestListEffectiveKeywordChipAndVRAMDescPageHydration(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	now := time.Now().UTC()
	prodCols := []string{
		"id", "slug", "chip_id", "category", "brand", "series", "model_name", "release_year",
		"msrp_cny", "ref_street_cny", "tier_score", "tdp_watts", "status", "image_key",
		"tags_json", "spec_json", "raw_extras_json", "search_text", "created_at", "updated_at",
	}
	varCols := []string{
		"id", "product_id", "slug", "kind", "brand", "variant_name", "image_key",
		"ref_street_cny", "tier_score_override", "is_modded", "mod_type", "mod_risk_level",
		"driver_notes", "warranty_policy", "known_pitfalls_json", "delta_spec_json",
		"thermal_pads_json", "tags_json", "search_text", "created_at", "updated_at",
	}
	chipCols := []string{"id", "code", "category", "vendor", "architecture", "process_nm", "base_spec_json", "raw_extras_json", "created_at", "updated_at"}
	bmCols := []string{"id", "product_id", "variant_id", "suite", "scenario", "score", "unit", "power_watts", "temp_c", "source", "created_at"}

	// 1. Chip keyword lookup (architecture/code match)
	mock.ExpectQuery("SELECT `id` FROM `terax_chip` WHERE LOWER\\(`code`\\) LIKE \\? ESCAPE '!' OR LOWER\\(`architecture`\\) LIKE \\? ESCAPE '!'").
		WithArgs("%ada%", "%ada%").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint64(10)))

	// 2. Lightweight VRAM base & variant projections
	mock.ExpectQuery("SELECT `id`, `chip_id`, `slug`, `spec_json` FROM `terax_product` WHERE").
		WillReturnRows(sqlmock.NewRows([]string{"id", "chip_id", "slug", "spec_json"}).
			AddRow(uint64(1), uint64(10), "rtx_4080_16g", `{"vram_gb":16}`))
	mock.ExpectQuery("SELECT v.`id`, v.`product_id`, v.`slug`, v.`delta_spec_json`, p.`chip_id`, p.`spec_json` AS `prod_spec_json` FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug", "delta_spec_json", "chip_id", "prod_spec_json"}).
			AddRow(uint64(99), uint64(2), "rtx_4090_48g_mod", `{"vram_gb":48}`, uint64(10), `{"vram_gb":24}`))

	// 3. Referenced chip base_spec_json for VRAM resolution
	mock.ExpectQuery("SELECT `id`, `base_spec_json` FROM `terax_chip` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(10)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "base_spec_json"}).
			AddRow(uint64(10), `{"memory_bandwidth_gbs":1008}`))

	// 4. PageSize=1 -> ONLY hydrates top VRAM item (variant 99 / parent product 2) and ONLY its benchmarks!
	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(2)).
		WillReturnRows(sqlmock.NewRows(prodCols).
			AddRow(uint64(2), "rtx_4090_24g", uint64(10), "gpu", "NVIDIA", "RTX 40", "RTX 4090", 2022, 12999.0, 14800.0, 350.0, 450.0, "active", "", `[]`, `{"vram_gb":24}`, `{}`, "rtx_4090_24g", now, now))
	mock.ExpectQuery("SELECT \\* FROM `terax_variant` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(99)).
		WillReturnRows(sqlmock.NewRows(varCols).
			AddRow(uint64(99), uint64(2), "rtx_4090_48g_mod", "mod", "华强北", "RTX 4090 48GB", "", 24800.0, 350.0, true, "vram_doubled", "medium", "", "", `[]`, `{"vram_gb":48}`, `[]`, `[]`, "rtx_4090_48g_mod", now, now))
	mock.ExpectQuery("SELECT \\* FROM `terax_chip` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(10)).
		WillReturnRows(sqlmock.NewRows(chipCols).
			AddRow(uint64(10), "AD102", "gpu", "NVIDIA", "Ada Lovelace", "4N", `{"memory_bandwidth_gbs":1008}`, `{}`, now, now))
	mock.ExpectQuery("SELECT \\* FROM `terax_benchmark` WHERE `product_id` IN \\(\\?\\) AND \\(`variant_id` = 0 OR `variant_id` IN \\(\\?\\)\\)").
		WithArgs(uint64(2), uint64(99)).
		WillReturnRows(sqlmock.NewRows(bmCols))

	items, total, err := svc.ListEffective(context.Background(), contract.CatalogFilter{
		Keyword:  "Ada",
		SortBy:   "vram_desc",
		Page:     1,
		PageSize: 1,
	})
	if err != nil {
		t.Fatalf("ListEffective(vram_desc) failed: %v", err)
	}
	if total != 2 || len(items) != 1 || items[0].Slug != "rtx_4090_48g_mod" || canonical.Float64(items[0].Specs, "vram_gb") != 48 {
		t.Fatalf("expected 48GB mod ranked #1 out of 2, got total=%d items=%+v", total, items)
	}
}

func TestImportSeedBundlePreValidationFailFastBeforeTx(t *testing.T) {
	svc, _, cleanup := newMockCatalogService(t)
	defer cleanup()

	// No sqlmock expectations (no Begin/Insert allowed!) because pre-validation fails before DB writes!
	badBundle := &ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{
			{Slug: "bad_cpu", Category: "cpu", Brand: "AMD", ModelName: "Broken CPU", Specs: map[string]any{"cores": 0, "socket": "AM5"}},
		},
	}
	if _, err := svc.ImportSeedBundle(context.Background(), badBundle); err == nil {
		t.Fatalf("expected pre-validation error before transaction starts")
	}
}

func TestImportSeedBundleIncrementalChunkedBatchUpsert(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	var eventReceived bool
	host.Subscribe(svc.events, func(_ context.Context, ev contract.HardwareCatalogUpdatedEvent) {
		if ev.Reason == "seed_import" {
			eventReceived = true
		}
	})

	// Build 505 incremental CPUs referencing an existing DB chip ZEN5_EXISTING (not present in b.Chips):
	// 500 without image_key (-> 2 batches of 250) and 5 with image_key (-> 1 batch of 5).
	bundle := &ingcontract.CanonicalSeedBundle{
		Products: make([]ingcontract.SeedProduct, 0, 505),
	}
	for i := 0; i < 505; i++ {
		img := ""
		if i >= 500 {
			img = fmt.Sprintf("products/cpu_%d.webp", i)
		}
		bundle.Products = append(bundle.Products, ingcontract.SeedProduct{
			Slug:      fmt.Sprintf("ryzen_bulk_%04d", i),
			ChipCode:  "ZEN5_EXISTING",
			Category:  "cpu",
			Brand:     "AMD",
			ModelName: fmt.Sprintf("Ryzen Bulk %d", i),
			ImageKey:  img,
			Specs:     map[string]any{"cores": 8}, // socket inherited from DB chip ZEN5_EXISTING!
		})
	}

	// 1. Pre-validation DB fallback lookup for missing chip ZEN5_EXISTING
	mock.ExpectQuery("SELECT `code`, `base_spec_json` FROM `terax_chip` WHERE `code` IN \\(\\?\\)").
		WithArgs("ZEN5_EXISTING").
		WillReturnRows(sqlmock.NewRows([]string{"code", "base_spec_json"}).
			AddRow("ZEN5_EXISTING", `{"socket":"AM5","memory_type":"DDR5"}`))

	// 2. Transaction starts ONLY after pre-validation passes
	mock.ExpectBegin()

	// Bulk chip ID lookup inside tx
	mock.ExpectQuery("SELECT `id`, `code` FROM `terax_chip` WHERE `code` IN \\(\\?\\)").
		WithArgs("ZEN5_EXISTING").
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(uint64(77), "ZEN5_EXISTING"))

	// 505 products -> 3 chunked batch INSERTs (250 + 250 + 5), preserving non-empty image_key and positive tier_score/prices on conflict
	mock.ExpectExec("INSERT INTO `terax_product` .* ON DUPLICATE KEY UPDATE .*IF\\(VALUES\\(`tier_score`\\) > 0").
		WillReturnResult(sqlmock.NewResult(1, 250))
	mock.ExpectExec("INSERT INTO `terax_product` .* ON DUPLICATE KEY UPDATE .*IF\\(VALUES\\(`image_key`\\) != ''").
		WillReturnResult(sqlmock.NewResult(251, 250))
	mock.ExpectExec("INSERT INTO `terax_product` .* ON DUPLICATE KEY UPDATE .*IF\\(VALUES\\(`msrp_cny`\\) > 0").
		WillReturnResult(sqlmock.NewResult(501, 5))

	mock.ExpectCommit()

	counts, err := svc.ImportSeedBundle(context.Background(), bundle)
	if err != nil {
		t.Fatalf("ImportSeedBundle failed: %v", err)
	}
	if counts["products"] != 505 {
		t.Fatalf("expected counts[products]=505, got %+v", counts)
	}
	if !eventReceived {
		t.Fatalf("expected HardwareCatalogUpdatedEvent to be published on commit")
	}
}

func TestListEffectiveMergedBaseAndVariantTopKPagination(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	now := time.Now().UTC()
	prodCols := []string{
		"id", "slug", "chip_id", "category", "brand", "series", "model_name", "release_year",
		"msrp_cny", "ref_street_cny", "tier_score", "tdp_watts", "status", "image_key",
		"tags_json", "spec_json", "raw_extras_json", "search_text", "created_at", "updated_at",
	}
	varCols := []string{
		"id", "product_id", "slug", "kind", "brand", "variant_name", "image_key",
		"ref_street_cny", "tier_score_override", "is_modded", "mod_type", "mod_risk_level",
		"driver_notes", "warranty_policy", "known_pitfalls_json", "delta_spec_json",
		"thermal_pads_json", "tags_json", "search_text", "created_at", "updated_at",
	}
	bmCols := []string{"id", "product_id", "variant_id", "suite", "scenario", "score", "unit", "power_watts", "temp_c", "source", "created_at"}

	// ModdedOnly=false -> base products + non-modded variants (`is_modded = false`), price_asc, page=2 pageSize=1
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `terax_product` WHERE `status` = \\? AND `category` = \\?").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(2)))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND p.`category` = \\? AND v.`is_modded` = \\?").
		WithArgs("active", "desktop_gpu", false).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))

	// Top end=2 from base (prices: 3000, 5000) and Top end=2 from non-modded variant (price: 4200) -> global sorted: [3000, 4200, 5000], page 2 = [4200 (variant 50)]
	mock.ExpectQuery("SELECT `id`, `slug`, `brand`, `model_name`, `tier_score`, `ref_street_cny`, `tdp_watts`, `release_year` FROM `terax_product` WHERE `status` = \\? AND `category` = \\? ORDER BY CASE WHEN `ref_street_cny` > 0 THEN 0 ELSE 1 END ASC, `ref_street_cny` ASC, `slug` ASC LIMIT \\?").
		WithArgs("active", "desktop_gpu", 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "brand", "model_name", "tier_score", "ref_street_cny", "tdp_watts", "release_year"}).
			AddRow(uint64(1), "gpu_cheap", "NVIDIA", "RTX Cheap", 120.0, 3000.0, 150.0, 2024).
			AddRow(uint64(2), "gpu_mid", "NVIDIA", "RTX Mid", 180.0, 5000.0, 220.0, 2024))
	mock.ExpectQuery("SELECT v.`id`, v.`product_id`, v.`slug`, v.`variant_name`, v.`ref_street_cny`, v.`tier_score_override`, p.`ref_street_cny` AS `prod_ref_street_cny`, p.`tier_score` AS `prod_tier_score`, p.`tdp_watts`, p.`release_year` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND p.`category` = \\? AND v.`is_modded` = \\? ORDER BY CASE WHEN CASE WHEN v.`ref_street_cny` > 0 THEN v.`ref_street_cny` ELSE p.`ref_street_cny` END > 0 THEN 0 ELSE 1 END ASC, CASE WHEN v.`ref_street_cny` > 0 THEN v.`ref_street_cny` ELSE p.`ref_street_cny` END ASC, v.`slug` ASC LIMIT \\?").
		WithArgs("active", "desktop_gpu", false, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug", "variant_name", "ref_street_cny", "tier_score_override", "prod_ref_street_cny", "prod_tier_score", "tdp_watts", "release_year"}).
			AddRow(uint64(50), uint64(2), "gpu_mid_aib", "ASUS RTX Mid OC", 4200.0, 0.0, 5000.0, 180.0, 220.0, 2024))

	// Hydrate ONLY page 2 item (variant 50 + parent product 2)
	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(2)).
		WillReturnRows(sqlmock.NewRows(prodCols).
			AddRow(uint64(2), "gpu_mid", nil, "desktop_gpu", "NVIDIA", "RTX", "RTX Mid", 2024, 5200.0, 5000.0, 180.0, 220.0, "active", "", `[]`, `{"vram_gb":12,"memory_bandwidth_gbs":500}`, `{}`, "gpu_mid", now, now))
	mock.ExpectQuery("SELECT \\* FROM `terax_variant` WHERE `id` IN \\(\\?\\)").
		WithArgs(uint64(50)).
		WillReturnRows(sqlmock.NewRows(varCols).
			AddRow(uint64(50), uint64(2), "gpu_mid_aib", "variant", "ASUS", "ASUS RTX Mid OC", "", 4200.0, 0.0, false, "", "none", "", "", `[]`, `{}`, `[]`, `[]`, "gpu_mid_aib", now, now))
	mock.ExpectQuery("SELECT \\* FROM `terax_benchmark` WHERE `product_id` IN \\(\\?\\) AND \\(`variant_id` = 0 OR `variant_id` IN \\(\\?\\)\\)").
		WithArgs(uint64(2), uint64(50)).
		WillReturnRows(sqlmock.NewRows(bmCols))

	nonMod := false
	items, total, err := svc.ListEffective(context.Background(), contract.CatalogFilter{
		Category:   "desktop_gpu",
		ModdedOnly: &nonMod,
		SortBy:     "price_asc",
		Page:       2,
		PageSize:   1,
	})
	if err != nil {
		t.Fatalf("ListEffective merged page 2 failed: %v", err)
	}
	if total != 3 || len(items) != 1 || items[0].Slug != "gpu_mid_aib" || items[0].RefStreetCNY != 4200 {
		t.Fatalf("expected page 2 to return gpu_mid_aib (4200), got total=%d items=%+v", total, items)
	}
}

func TestImportSeedBundleStandaloneBenchmarksResolveExistingDBParents(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	bundle := &ingcontract.CanonicalSeedBundle{
		Benchmarks: []ingcontract.SeedBenchmark{
			{ProductSlug: "rtx_4090_24g", Suite: "timespy", Scenario: "default", Score: 36500, Unit: "pts"},
			{ProductSlug: "rtx_4090_24g", VariantSlug: "rtx_4090_48g_mod", Suite: "llama_q4", Scenario: "q4_k_m", Score: 65.2, Unit: "tok_s"},
		},
	}

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT `id`, `slug` FROM `terax_product` WHERE `slug` IN \\(\\?\\)").
		WithArgs("rtx_4090_24g").
		WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(uint64(11), "rtx_4090_24g"))
	mock.ExpectQuery("SELECT `id`, `slug` FROM `terax_variant` WHERE `slug` IN \\(\\?\\)").
		WithArgs("rtx_4090_48g_mod").
		WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(uint64(22), "rtx_4090_48g_mod"))
	mock.ExpectExec("INSERT INTO `terax_benchmark` .* ON DUPLICATE KEY UPDATE").
		WillReturnResult(sqlmock.NewResult(1, 2))
	mock.ExpectCommit()

	counts, err := svc.ImportSeedBundle(context.Background(), bundle)
	if err != nil {
		t.Fatalf("standalone benchmark ImportSeedBundle failed: %v", err)
	}
	if counts["benchmarks"] != 2 {
		t.Fatalf("expected counts[benchmarks]=2, got %+v", counts)
	}
}

func TestCatalogFacetsSQL(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	mock.ExpectQuery("SELECT `category` AS `val`, COUNT\\(\\*\\) AS `cnt` FROM `terax_product` WHERE `status` = \\? GROUP BY `category`").
		WithArgs("active").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("desktop_gpu", int64(800)).
			AddRow("ai_gpu", int64(45)))
	mock.ExpectQuery("SELECT p.`category` AS `val`, v.`is_modded` AS `is_modded`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? GROUP BY p.`category`, v.`is_modded`").
		WithArgs("active").
		WillReturnRows(sqlmock.NewRows([]string{"val", "is_modded", "cnt"}).
			AddRow("desktop_gpu", false, int64(25)).
			AddRow("desktop_gpu", true, int64(12)).
			AddRow("ai_gpu", true, int64(5)))
	mock.ExpectQuery("SELECT `brand` AS `val`, COUNT\\(\\*\\) AS `cnt` FROM `terax_product` WHERE `status` = \\? AND `category` = \\? GROUP BY `brand`").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("NVIDIA", int64(500)).
			AddRow("AMD", int64(300)))
	mock.ExpectQuery("SELECT c.`architecture` AS `val`, COUNT\\(\\*\\) AS `cnt` FROM terax_product p INNER JOIN `terax_chip` c ON c.`id` = p.`chip_id` WHERE \\(p.`status` = \\? AND c.`architecture` <> ''\\) AND p.`category` = \\? GROUP BY c.`architecture`").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("Blackwell", int64(40)).
			AddRow("Ada Lovelace", int64(120)))
	mock.ExpectQuery("SELECT `release_year` AS `yr`, COUNT\\(\\*\\) AS `cnt` FROM `terax_product` WHERE `release_year` > 0 AND `status` = \\? AND `category` = \\? GROUP BY `release_year`").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"yr", "cnt"}).
			AddRow(2025, int64(55)).
			AddRow(2024, int64(90)))
	mock.ExpectQuery("SELECT v.`is_modded` AS `is_modded`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND p.`category` = \\? GROUP BY v.`is_modded`").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"is_modded", "cnt"}).
			AddRow(false, int64(25)).
			AddRow(true, int64(12)))
	mock.ExpectQuery("SELECT CASE WHEN v.`brand` <> '' THEN v.`brand` ELSE p.`brand` END AS `val`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND p.`category` = \\? GROUP BY `val`").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("NVIDIA", int64(20)).
			AddRow("华强北魔改", int64(17)))
	mock.ExpectQuery("SELECT c.`architecture` AS `val`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` INNER JOIN `terax_chip` c ON c.`id` = p.`chip_id` WHERE c.`architecture` <> '' AND p.`status` = \\? AND p.`category` = \\? GROUP BY c.`architecture`").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("Ada Lovelace", int64(15)))
	mock.ExpectQuery("SELECT p.`release_year` AS `yr`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`release_year` > 0 AND p.`status` = \\? AND p.`category` = \\? GROUP BY p.`release_year`").
		WithArgs("active", "desktop_gpu").
		WillReturnRows(sqlmock.NewRows([]string{"yr", "cnt"}).
			AddRow(2025, int64(10)))

	facets, err := svc.CatalogFacets(context.Background(), contract.CatalogFilter{Category: "desktop_gpu"})
	if err != nil {
		t.Fatalf("CatalogFacets failed: %v", err)
	}
	if facets.Total != 837 || facets.ModdedTotal != 17 || facets.Kinds.Base != 800 || facets.Kinds.Variant != 25 || facets.Kinds.Mod != 12 {
		t.Fatalf("unexpected facet totals: %+v", facets)
	}
	if len(facets.Categories) != 2 || facets.Categories[0].Value != "desktop_gpu" || facets.Categories[0].Count != 837 || facets.Categories[1].Value != "ai_gpu" || facets.Categories[1].Count != 50 {
		t.Fatalf("unexpected category facets: %+v", facets.Categories)
	}
	if len(facets.Brands) != 3 || facets.Brands[0].Value != "NVIDIA" || facets.Brands[0].Count != 520 {
		t.Fatalf("unexpected brand facets: %+v", facets.Brands)
	}
	if len(facets.Architectures) != 2 || facets.Architectures[0].Value != "Ada Lovelace" || facets.Architectures[0].Count != 135 {
		t.Fatalf("unexpected arch facets: %+v", facets.Architectures)
	}
	if len(facets.ReleaseYears) != 2 || facets.ReleaseYears[0].Value != "2025" || facets.ReleaseYears[0].Count != 65 {
		t.Fatalf("unexpected year facets: %+v", facets.ReleaseYears)
	}
}

func TestCatalogFacetsModdedOnlyKeepsAllHardwareCategoriesAndModdedTotal(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	// 关键词 4090：芯片查询返回空，随后跨品类统计不受 moddedOnly 限制（全部硬件 26，魔改 7）
	mock.ExpectQuery("SELECT `id` FROM `terax_chip`").
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery("SELECT `category` AS `val`, COUNT\\(\\*\\) AS `cnt` FROM `terax_product`").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("desktop_gpu", int64(15)).
			AddRow("laptop_gpu", int64(4)))
	mock.ExpectQuery("SELECT p.`category` AS `val`, v.`is_modded` AS `is_modded`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"val", "is_modded", "cnt"}).
			AddRow("desktop_gpu", true, int64(7)))
	// 视图局部 facets 仍仅统计魔改条目
	mock.ExpectQuery("SELECT v.`is_modded` AS `is_modded`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"is_modded", "cnt"}).
			AddRow(true, int64(7)))
	mock.ExpectQuery("SELECT CASE WHEN v.`brand` <> '' THEN v.`brand` ELSE p.`brand` END AS `val`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("魔改工坊", int64(7)))
	mock.ExpectQuery("SELECT c.`architecture` AS `val`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"val", "cnt"}).
			AddRow("Ada Lovelace", int64(7)))
	mock.ExpectQuery("SELECT p.`release_year` AS `yr`, COUNT\\(\\*\\) AS `cnt` FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"yr", "cnt"}).
			AddRow(2023, int64(7)))

	modOnly := true
	facets, err := svc.CatalogFacets(context.Background(), contract.CatalogFilter{
		Keyword:    "4090",
		ModdedOnly: &modOnly,
	})
	if err != nil {
		t.Fatalf("CatalogFacets moddedOnly failed: %v", err)
	}
	if facets.Total != 7 || facets.ModdedTotal != 7 {
		t.Fatalf("expected total=7 moddedTotal=7, got %+v", facets)
	}
	var allCatSum int64
	for _, b := range facets.Categories {
		allCatSum += b.Count
	}
	if allCatSum != 26 {
		t.Fatalf("expected all-hardware category sum=26 when switching out of /mods, got %d (%+v)", allCatSum, facets.Categories)
	}
}

func TestListEffectiveOverflowPageNoPanic(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	// 1. 普通列表路径：page=math.MaxInt & pageSize=500 必须安全返回空切片而非溢出负下标 panic
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `terax_product`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(120)))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(15)))

	items, total, err := svc.ListEffective(context.Background(), contract.CatalogFilter{
		Page:     math.MaxInt,
		PageSize: 500,
	})
	if err != nil {
		t.Fatalf("ListEffective overflow page failed: %v", err)
	}
	if total != 135 || len(items) != 0 {
		t.Fatalf("expected total=135 empty items, got total=%d len=%d", total, len(items))
	}

	// 2. VRAM 排序路径：同样不得溢出 panic
	mock.ExpectQuery("SELECT `id`, `chip_id`, `slug`, `spec_json` FROM `terax_product`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "chip_id", "slug", "spec_json"}).
			AddRow(uint64(1), nil, "gpu_a", `{"vram_gb":24}`))
	mock.ExpectQuery("SELECT v.`id`, v.`product_id`, v.`slug`, v.`delta_spec_json`, p.`chip_id`, p.`spec_json` AS `prod_spec_json` FROM terax_variant v").
		WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug", "delta_spec_json", "chip_id", "prod_spec_json"}))

	vramItems, vramTotal, err := svc.ListEffective(context.Background(), contract.CatalogFilter{
		SortBy:   "vram_desc",
		Page:     math.MaxInt,
		PageSize: 500,
	})
	if err != nil {
		t.Fatalf("listEffectiveByVRAM overflow page failed: %v", err)
	}
	if vramTotal != 1 || len(vramItems) != 0 {
		t.Fatalf("expected vramTotal=1 empty items, got total=%d len=%d", vramTotal, len(vramItems))
	}
}

func TestSortCandidatesMultiOrder(t *testing.T) {
	items := []listCandidate{
		{Slug: "unpriced", RefStreetCNY: 0, TDPWatts: 0, ReleaseYear: 0, DisplayName: "Zeta"},
		{Slug: "mid", RefStreetCNY: 4500, TDPWatts: 250, ReleaseYear: 2023, DisplayName: "Beta"},
		{Slug: "cheap", RefStreetCNY: 1800, TDPWatts: 120, ReleaseYear: 2025, DisplayName: "Alpha"},
	}
	sortCandidates(items, "price_asc")
	if items[0].Slug != "cheap" || items[1].Slug != "mid" || items[2].Slug != "unpriced" {
		t.Fatalf("price_asc must place positive prices first and 0 last, got: %+v", items)
	}
	sortCandidates(items, "tdp_desc")
	if items[0].Slug != "mid" || items[1].Slug != "cheap" || items[2].Slug != "unpriced" {
		t.Fatalf("tdp_desc unexpected order: %+v", items)
	}
	sortCandidates(items, "name_asc")
	if items[0].Slug != "cheap" || items[1].Slug != "mid" || items[2].Slug != "unpriced" {
		t.Fatalf("name_asc unexpected order: %+v", items)
	}
}

func TestVariantClusterOverridesParentCoresAndNoOPNTruncation(t *testing.T) {
	svc := &Service{}
	parent := ProductModel{
		ID:            1,
		Slug:          "snapdragon_8_elite",
		Category:      "phone_soc",
		Brand:         "Qualcomm",
		ModelName:     "Snapdragon 8 Elite",
		SpecJSON:      `{"cores":8,"cpu_cluster":"2×Oryon Prime 4.32GHz + 6×Oryon Perf 3.53GHz"}`,
		RawExtrasJSON: `{"opn_codes":["OPN1","OPN2","OPN3","OPN4","OPN5"],"price_source":"capacity_tier_estimated","msrp_cny_source":"msrp_usd_fx_7.25"}`,
	}
	v7 := VariantModel{
		ID:            10,
		ProductID:     1,
		Slug:          "snapdragon_8_elite_7core",
		Kind:          "variant",
		VariantName:   "7-Core Binned",
		DeltaSpecJSON: `{"cpu_cluster":"2×Oryon Prime 4.32GHz + 5×Oryon Perf 3.53GHz (7-Core Binned)"}`,
	}
	item := svc.buildVariantItem(v7, parent, map[uint64]ChipModel{}, map[uint64]map[string]any{}, map[uint64][]contract.BenchmarkRec{}, map[uint64][]contract.BenchmarkRec{})
	if got := canonical.Int(item.Specs, "cores"); got != 7 {
		t.Fatalf("7-core variant must override parent cores=8 to 7, got %d", got)
	}
	if opns := canonical.String(item.Specs, "opn_codes"); opns != "OPN1 / OPN2 / OPN3 / OPN4 / OPN5" {
		t.Fatalf("expected all 5 OPN codes preserved without 3-item truncation, got %q", opns)
	}
	if canonical.String(item.Specs, "price_source") != "capacity_tier_estimated" || canonical.String(item.Specs, "msrp_cny_source") != "msrp_usd_fx_7.25" {
		t.Fatalf("price provenance flags must surface in specs for UI estimate badges, got specs=%+v", item.Specs)
	}
}

func TestImportSeedBundleAppliesExplicitZeroScalarsInTransaction(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()

	bundle := &ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{
			{
				Slug:         "zeroed_cpu",
				Category:     "desktop_cpu",
				Brand:        "AMD",
				ModelName:    "Zeroed Test CPU",
				ReleaseYear:  2024,
				MsrpCNY:      0,
				RefStreetCNY: 0,
				TierScore:    0,
				TDPWatts:     120,
				Specs:        map[string]any{"cores": 8, "socket": "AM5"},
				RawExtras: map[string]any{
					"price_cleared":        true,
					"explicit_zero_fields": []any{"msrp_cny", "ref_street_cny", "tier_score"},
				},
			},
		},
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `terax_product`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE `terax_product` SET `msrp_cny`=\\? WHERE `slug` IN \\(\\?\\)").
		WithArgs(0, "zeroed_cpu").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE `terax_product` SET `ref_street_cny`=\\? WHERE `slug` IN \\(\\?\\)").
		WithArgs(0, "zeroed_cpu").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE `terax_product` SET `tier_score`=\\? WHERE `slug` IN \\(\\?\\)").
		WithArgs(0, "zeroed_cpu").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	counts, err := svc.ImportSeedBundle(context.Background(), bundle)
	if err != nil {
		t.Fatalf("ImportSeedBundle explicit zero failed: %v", err)
	}
	if counts["products"] != 1 {
		t.Fatalf("expected 1 product imported, got %+v", counts)
	}
}
