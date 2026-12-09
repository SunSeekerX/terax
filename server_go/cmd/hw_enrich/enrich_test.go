package main

import (
	"os"
	"path/filepath"
	"testing"

	"terax_server/internal/core/canonical"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func TestStrictPatchFailsOnMissingTargets(t *testing.T) {
	dir := t.TempDir()
	patchJSON := `{
		"source": "test_missing",
		"chipPatches": [{"code": "NO_SUCH_CHIP", "processNm": "3nm"}],
		"productPatches": [{"slug": "no_such_product", "specs": {"cores": 8}}],
		"benchmarks": [{"productSlug": "no_such_bm_prod", "suite": "cb24", "score": 100}]
	}`
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(patchJSON), 0o666); err != nil {
		t.Fatal(err)
	}
	seeds := []*loadedSeed{{name: "001_test.json.zst"}}
	st, err := applyPatchDirectory(seeds, dir, true)
	if err == nil {
		t.Fatalf("expected strict patch mode to fail on missing targets, got nil error (stats=%+v)", st)
	}
	if st.unmatchedChips != 1 || st.unmatchedProducts != 1 || st.unmatchedBenchmarks != 1 {
		t.Fatalf("expected 1 unmatched each, got %+v", st)
	}
}

func TestPatchExplicitZeroSurvivesBaselineAndDerivedHygiene(t *testing.T) {
	dir := t.TempDir()
	patchJSON := `{
		"source": "test_zero",
		"productPatches": [
			{"slug": "old_mobo", "msrpCny": 0, "refStreetCny": 0, "tierScore": 0, "tdpWatts": 0},
			{"slug": "r7_9800x3d", "msrpCny": 0, "refStreetCny": 0, "tierScore": 0},
			{"slug": "non_base_cpu", "tierScore": 0}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "zero.json"), []byte(patchJSON), 0o666); err != nil {
		t.Fatal(err)
	}
	baseline := map[string]sqlBaselineScalar{
		"r7_9800x3d": {Category: "desktop_cpu", MsrpCNY: 3799, RefStreetCNY: 3550, TierScore: 260, TDPWatts: 120},
	}
	seeds := []*loadedSeed{{
		name: "004_mix.json.zst",
		bundle: ingcontract.CanonicalSeedBundle{
			Products: []ingcontract.SeedProduct{
				{
					Slug:         "old_mobo",
					Category:     "motherboard",
					ReleaseYear:  2019,
					MsrpCNY:      7240,
					RefStreetCNY: 9999,
					TierScore:    120,
					TDPWatts:     50,
					Specs:        map[string]any{"socket": "AM4", "memory_type": "DDR4"},
					RawExtras:    map[string]any{"msrp_usd": 999.0},
				},
				{
					Slug:         "r7_9800x3d",
					Category:     "desktop_cpu",
					MsrpCNY:      3799,
					RefStreetCNY: 3550,
					TierScore:    260,
					TDPWatts:     120,
					Specs:        map[string]any{"socket": "AM5", "cores": 8},
					RawExtras:    map[string]any{"msrp_usd": 479.0},
				},
				{
					Slug:      "non_base_cpu",
					Category:  "desktop_cpu",
					TierScore: 150,
					Specs:     map[string]any{"socket": "AM5", "cores": 6},
				},
			},
			Benchmarks: []ingcontract.SeedBenchmark{
				{ProductSlug: "non_base_cpu", Suite: "passmark_cpu_mark", Scenario: "default", Score: 32000, Unit: "pts"},
			},
		},
	}}
	if _, err := applyPatchDirectory(seeds, dir, true); err != nil {
		t.Fatalf("applyPatchDirectory failed: %v", err)
	}
	// 后置清洗（含 SQL 基线守卫 + 美元汇率回填 + 跑分派生天梯分）必须全程尊重 explicit_zero_fields
	runHygieneAndBackfill(seeds, baseline)

	mobo := seeds[0].bundle.Products[0]
	if mobo.MsrpCNY != 0 || mobo.RefStreetCNY != 0 || mobo.TierScore != 0 || mobo.TDPWatts != 0 {
		t.Fatalf("explicit 0 mobo was refilled by hygiene: %+v", mobo)
	}
	cpuBase := seeds[0].bundle.Products[1]
	if cpuBase.MsrpCNY != 0 || cpuBase.RefStreetCNY != 0 || cpuBase.TierScore != 0 {
		t.Fatalf("explicit 0 baseline 9800X3D was resurrected by baseline guard: msrp=%v street=%v tier=%v",
			cpuBase.MsrpCNY, cpuBase.RefStreetCNY, cpuBase.TierScore)
	}
	cpuNonBase := seeds[0].bundle.Products[2]
	if cpuNonBase.TierScore != 0 {
		t.Fatalf("explicit 0 non-baseline CPU tierScore was resurrected by PassMark formula: got %v", cpuNonBase.TierScore)
	}
}

func TestBenchmarkMergeKeepsIndependentSourcesWithoutCrossSourceMixing(t *testing.T) {
	dir := t.TempDir()
	patchJSON := `{
		"source": "test_bm",
		"benchmarks": [
			{"productSlug": "sd_8_elite", "suite": "geekbench6_multi", "scenario": "peak", "score": 9999, "unit": "pts", "source": "SourceB_NoTelemetry"},
			{"productSlug": "sd_8_elite", "suite": "geekbench6_single", "scenario": "peak", "score": 3250, "unit": "pts", "powerWatts": 7.2, "source": "SourceB_PartialTelemetry"}
		],
		"deleteBenchmarks": [
			{"productSlug": "wrong_psu", "suite": "psu_12v_load_reg_pct", "source": "cultists_chroma:TPU / crmaris"}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "bm.json"), []byte(patchJSON), 0o666); err != nil {
		t.Fatal(err)
	}
	seeds := []*loadedSeed{{
		name: "003_soc.json.zst",
		bundle: ingcontract.CanonicalSeedBundle{
			Products: []ingcontract.SeedProduct{
				{Slug: "sd_8_elite", Category: "phone_soc", Specs: map[string]any{"cpu_cluster": "2x4.32 + 6x3.53"}},
				{Slug: "bad_psu", Category: "psu", Specs: map[string]any{"rated_watts": 600}},
				{Slug: "wrong_psu", Category: "psu", Specs: map[string]any{"rated_watts": 650}},
			},
			Benchmarks: []ingcontract.SeedBenchmark{
				{ProductSlug: "sd_8_elite", Suite: "geekbench6_multi", Scenario: "peak", Score: 10200, Unit: "pts", PowerWatts: 13.5, TempC: 44, Source: "SourceA"},
				{ProductSlug: "sd_8_elite", Suite: "geekbench6_single", Scenario: "peak", Score: 3100, Unit: "pts", PowerWatts: 6.5, TempC: 80, Source: "SourceA"},
				{ProductSlug: "bad_psu", Suite: "psu_12v_load_reg_pct", Scenario: "peak_to_peak_12v", Score: 7.79, Unit: "%", PowerWatts: 650, Source: "cultists_chroma:THW"},
				{ProductSlug: "wrong_psu", Suite: "psu_12v_load_reg_pct", Scenario: "peak_to_peak_12v", Score: 6.38, Unit: "%", PowerWatts: 650, Source: "cultists_chroma:TPU / crmaris"},
			},
		},
	}}
	// 应用两次验证幂等性
	for i := 0; i < 2; i++ {
		if _, err := applyPatchDirectory(seeds, dir, true); err != nil {
			t.Fatal(err)
		}
	}
	runHygieneAndBackfill(seeds, nil)

	// 应有 5 条：SourceA multi + SourceA single + bad_psu (>5% 实测保留) + SourceB multi (不丢弃) + SourceB single (不混入 SourceA 80℃)；wrong_psu 已精准撤销
	if len(seeds[0].bundle.Benchmarks) != 5 {
		t.Fatalf("expected 5 benchmarks after idempotent cross-source merge + targeted delete, got %d: %+v",
			len(seeds[0].bundle.Benchmarks), seeds[0].bundle.Benchmarks)
	}
	var foundBNoTel, foundBPartTel, foundBadPSU bool
	for _, bm := range seeds[0].bundle.Benchmarks {
		if bm.ProductSlug == "wrong_psu" {
			t.Fatalf("explicitly deleted misattributed PSU benchmark must be removed: %+v", bm)
		}
		if bm.ProductSlug == "bad_psu" && bm.Score == 7.79 {
			foundBadPSU = true
		}
		if bm.Source == "SourceA" && bm.Suite == "geekbench6_multi" {
			if bm.PowerWatts != 13.5 || bm.TempC != 44 || bm.Score != 10200 {
				t.Fatalf("SourceA multi telemetry clobbered: %+v", bm)
			}
		}
		if bm.Source == "SourceB_NoTelemetry" {
			foundBNoTel = true
			if bm.Score != 9999 || bm.PowerWatts != 0 || bm.TempC != 0 {
				t.Fatalf("SourceB_NoTelemetry must keep its own score without inheriting SourceA telemetry: %+v", bm)
			}
		}
		if bm.Source == "SourceB_PartialTelemetry" {
			foundBPartTel = true
			if bm.Score != 3250 || bm.PowerWatts != 7.2 || bm.TempC != 0 {
				t.Fatalf("SourceB_PartialTelemetry must NOT inherit SourceA 80C temp: %+v", bm)
			}
		}
	}
	if !foundBNoTel || !foundBPartTel || !foundBadPSU {
		t.Fatalf("missing expected independent benchmark rows: BNoTel=%v BPartTel=%v badPSU=%v", foundBNoTel, foundBPartTel, foundBadPSU)
	}
}

func TestHygieneGuardsBaseline25GLanMonitorRecalcAndZ2Extreme(t *testing.T) {
	baseline := map[string]sqlBaselineScalar{
		"r7_9800x3d": {Category: "desktop_cpu", MsrpCNY: 3799, RefStreetCNY: 3550, TierScore: 260, TDPWatts: 120},
	}
	seeds := []*loadedSeed{{
		name: "001_mix.json.zst",
		bundle: ingcontract.CanonicalSeedBundle{
			Products: []ingcontract.SeedProduct{
				{
					Slug: "amd_ryzen_z2_extreme", Category: "edge_soc", Status: "archived",
					Specs:     map[string]any{"cpu_cluster": "3×Zen 5 + 5×Zen 5c (8C/16T)"},
					RawExtras: map[string]any{"archive_reason": "old_mistake"},
				},
				{
					Slug: "r7_9800x3d", Category: "desktop_cpu", MsrpCNY: 3470, TierScore: 194.7,
					Specs:     map[string]any{"socket": "AM5", "cores": 8},
					RawExtras: map[string]any{"msrp_usd": 479.0, "msrp_cny_source": "msrp_usd_fx_7.25", "tier_score_source": "benchmark_calibrated"},
				},
				{
					Slug: "mobo_25g", Category: "motherboard", TierScore: 95.0,
					Specs: map[string]any{"socket": "AM5", "chipset": "B650", "memory_type": "DDR5", "m2_slots": 2, "lan_wifi": "2.5G LAN + Wi-Fi 6E"},
				},
				{
					Slug: "mon_recalc", Category: "monitor", TierScore: 205.1,
					Specs:     map[string]any{"resolution": "3840x2160", "refresh_hz": 240, "panel_type": "QD-OLED", "hdr_peak_nits": 1000, "response_time_ms": 0.03},
					RawExtras: map[string]any{"tier_score_source": "spec_calibrated"},
				},
			},
			Variants: []ingcontract.SeedVariant{
				{Slug: "sd8_7core", ProductSlug: "amd_ryzen_z2_extreme", DeltaSpecs: map[string]any{"cpu_cluster": "2×Oryon Prime 4.32GHz + 5×Oryon Perf 3.53GHz (7-Core Binned)"}},
			},
		},
	}}
	runHygieneAndBackfill(seeds, baseline)

	z2 := seeds[0].bundle.Products[0]
	if z2.Status != "active" {
		t.Fatalf("amd_ryzen_z2_extreme must remain active (distinct from Ryzen AI Z2 Extreme), got %q", z2.Status)
	}
	cpu := seeds[0].bundle.Products[1]
	if cpu.MsrpCNY != 3799 || cpu.TierScore != 260 {
		t.Fatalf("curated baseline 9800X3D must be protected (3799 / 260), got %v / %v", cpu.MsrpCNY, cpu.TierScore)
	}
	mobo := seeds[0].bundle.Products[2]
	// 72 + 38 (DDR5) + 11 (2*5.5 M2) + 8 (2.5G, NOT 12 for 5G!) + 6 (Wi-Fi 6) + 6 (B-chipset) = 141.0
	if mobo.TierScore != 141.0 {
		t.Fatalf("2.5G LAN board should score 141.0 (not 145.0 from 5G false hit), got %v", mobo.TierScore)
	}
	mon := seeds[0].bundle.Products[3]
	if mon.TierScore <= 220 {
		t.Fatalf("enriched spec_calibrated OLED monitor should recalculate upward (>220), got %v", mon.TierScore)
	}
	if got := canonical.Int(seeds[0].bundle.Variants[0].DeltaSpecs, "cores"); got != 7 {
		t.Fatalf("7-core variant delta cores should derive 7, got %d", got)
	}
	if got := canonical.DeriveSocCoreCount("Kryo + (1×3.19 GHz Cortex-X3 + 4×2.8 GHz {2×Cortex-A715, 2×Cortex-A710} + 3×2.0 GHz Cortex-A510)"); got != 8 {
		t.Fatalf("Snapdragon 8 Gen 2 brace sub-clusters must derive 8 cores, got %d", got)
	}
}

func TestWriteAllSeedsAtomicValidatesAndCommits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "001_test.json.zst")
	writeSeedFixture(t, path, "old")
	seeds := []*loadedSeed{{
		path: path,
		name: "001_test.json.zst",
		bundle: ingcontract.CanonicalSeedBundle{
			Products: []ingcontract.SeedProduct{{Slug: "p1", Category: "cooler", ModelName: "Test"}},
		},
	}}
	sums := map[string]string{}
	if err := writeAllSeedsAtomic(seeds, sums); err != nil {
		t.Fatalf("writeAllSeedsAtomic failed: %v", err)
	}
	if sums["001_test.json.zst"] == "" {
		t.Fatalf("expected checksum recorded")
	}
	if _, err := os.Stat(path + ".enrich_tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file should be cleaned up")
	}
	if _, err := os.Stat(path + ".enrich_bak"); !os.IsNotExist(err) {
		t.Fatalf("backup file should be cleaned up")
	}
	reloaded, err := loadAllSeeds(dir)
	if err != nil || len(reloaded) != 1 || len(reloaded[0].bundle.Products) != 1 {
		t.Fatalf("reloaded atomic seed invalid: err=%v reloaded=%+v", err, reloaded)
	}
}

func TestAtomicSeedCrashRecoveryRestoresMissingBundleAndRejectsUnrecoverableLoss(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "001_cpu.json.zst")
	p2 := filepath.Join(dir, "002_gpu.json.zst")
	initial := []*loadedSeed{
		{path: p1, name: "001_cpu.json.zst", bundle: ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{{Slug: "cpu_a", Category: "desktop_cpu", ModelName: "CPU A"}}}},
		{path: p2, name: "002_gpu.json.zst", bundle: ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{{Slug: "gpu_a", Category: "desktop_gpu", ModelName: "GPU A"}}}},
	}
	if err := writeAllSeedsAtomic(initial, map[string]string{}); err != nil {
		t.Fatalf("initial write failed: %v", err)
	}

	// 精确模拟在 Phase 2 改名为 .enrich_bak 之后、.enrich_tmp 提交之前进程强杀中断
	if err := os.Rename(p2, p2+".enrich_bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2+".enrich_tmp", []byte("partial-tmp"), 0o666); err != nil {
		t.Fatal(err)
	}
	// 此时正式 002_gpu.json.zst 在磁盘缺失；loadAllSeeds 必须自动恢复并加载全部 2 个包，绝不静默丢品类
	recovered, err := loadAllSeeds(dir)
	if err != nil {
		t.Fatalf("loadAllSeeds crash recovery failed: %v", err)
	}
	if len(recovered) != 2 {
		t.Fatalf("expected both seed bundles recovered after mid-swap crash, got %d", len(recovered))
	}
	if _, err := os.Stat(p2); err != nil {
		t.Fatalf("expected 002_gpu.json.zst restored on disk: %v", err)
	}
	if _, err := os.Stat(p2 + ".enrich_bak"); !os.IsNotExist(err) {
		t.Fatalf("expected .enrich_bak cleaned after recovery")
	}

	// 场景 B：事务清单 .enrich_tx.json 记录了 2 个包，但 002_gpu.json.zst 彻底丢失且无备份 -> 必须报错拒绝静默少包
	if err := os.Remove(p2); err != nil {
		t.Fatal(err)
	}
	journal := `{"expectedFiles":["001_cpu.json.zst","002_gpu.json.zst"]}`
	if err := os.WriteFile(filepath.Join(dir, seedTxJournalName), []byte(journal), 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAllSeeds(dir); err == nil {
		t.Fatalf("expected loadAllSeeds to fail loudly when expected bundle in tx journal is missing with no backup")
	}
}

func TestSocCoreParserIgnoresBoostClausesAndHygieneRepairsStalePositiveCores(t *testing.T) {
	cases := []struct {
		cluster string
		want    int
	}{
		{"Oryon 8 core (3.2 GHz, single-core boost up to 3.4 GHz)", 8},
		{"Oryon 10 core (3.4 GHz, single-core boost up to 4.0 GHz)", 10},
		{"Oryon 12 core (3.8 GHz, single and dual-core boost up to 4.2 GHz)", 12},
		{"Oryon 12 core (4.0 GHz, single-core boost up to 4.7 GHz, dual-core boost up to 4.4 GHz)", 12},
		{"Oryon 18 core (4.4 GHz, single-core and dual-core boost up to 4.7 GHz)", 18},
		{"4 + 4 cores (2.3 GHz, up to 2.6 GHz in dual-core load, Exynos M1 + 1.6 GHz Cortex-A53)", 8},
		{"Cortex-A15 (dual-core) and + Cortex-M4 (dual-core) @ 1.5, 1.7 GHz", 4},
	}
	for _, tc := range cases {
		if got := canonical.DeriveSocCoreCount(tc.cluster); got != tc.want {
			t.Fatalf("DeriveSocCoreCount(%q) = %d, want %d", tc.cluster, got, tc.want)
		}
	}

	seeds := []*loadedSeed{{
		name: "003_soc.json.zst",
		bundle: ingcontract.CanonicalSeedBundle{
			Products: []ingcontract.SeedProduct{
				{Slug: "snapdragon_x_plus_x1p_42_100", Category: "edge_soc", Specs: map[string]any{"cores": 1, "cpu_cluster": "Oryon 8 core (3.2 GHz, single-core boost up to 3.4 GHz)"}},
				{Slug: "snapdragon_x_elite", Category: "edge_soc", Specs: map[string]any{"cores": 2, "cpu_cluster": "Oryon 12 core (3.8 GHz, single and dual-core boost up to 4.2 GHz)"}},
				{Slug: "snapdragon_x2_elite_extreme_x2e_94_100", Category: "edge_soc", Specs: map[string]any{"cores": 3, "cpu_cluster": "Oryon 18 core (4.4 GHz, single-core and dual-core boost up to 4.7 GHz)"}},
			},
		},
	}}
	runHygieneAndBackfill(seeds, nil)
	want := []int{8, 12, 18}
	for i, w := range want {
		if got := canonical.Int(seeds[0].bundle.Products[i].Specs, "cores"); got != w {
			t.Fatalf("product %s cores = %d, want %d after hygiene repair", seeds[0].bundle.Products[i].Slug, got, w)
		}
	}
}
