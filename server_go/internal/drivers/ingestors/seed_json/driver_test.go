package seed_json

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"terax_server/internal/drivers/ingestors/contract"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLoadSingleDirFull(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "chips_and_models.json"), `{
		"chips": [{"code":"ZEN5","category":"cpu","vendor":"AMD","architecture":"Zen 5","baseSpecs":{"socket":"AM5"}}],
		"products": [{"slug":"r7_9800x3d","chipCode":"ZEN5","category":"cpu","brand":"AMD","modelName":"Ryzen 7 9800X3D","specs":{"cores":8}}]
	}`)
	writeFile(t, filepath.Join(dir, "variants_and_mods.json"), `[
		{"productSlug":"r7_9800x3d","slug":"r7_9800x3d_delid","kind":"mod","variantName":"9800X3D 开盖版","isModded":true,"deltaSpecs":{"tdp_watts":105}}
	]`)
	writeFile(t, filepath.Join(dir, "benchmarks.json"), `[
		{"productSlug":"r7_9800x3d","suite":"cinebench_r24_multi","score":1350,"unit":"pts"}
	]`)
	writeFile(t, filepath.Join(dir, "ai_models.json"), `[
		{"slug":"qwen3_32b","name":"Qwen3-32B","taskType":"llm","paramsBillions":32.8}
	]`)
	writeFile(t, filepath.Join(dir, "games.json"), `[
		{"slug":"wukong","name":"黑神话：悟空","platform":"pc"}
	]`)
	writeFile(t, filepath.Join(dir, "sn_rules.json"), `[
		{"brand":"ASUS","ruleName":"asus_gpu","pattern":"^([A-Z])([1-9A-C])"}
	]`)

	bundle, err := (Driver{}).Load(context.Background(), dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(bundle.Chips) != 1 || len(bundle.Products) != 1 || len(bundle.Variants) != 1 ||
		len(bundle.Benchmarks) != 1 || len(bundle.AIModels) != 1 || len(bundle.Games) != 1 || len(bundle.SNRules) != 1 {
		t.Fatalf("unexpected counts: %+v", bundle)
	}
}

func TestLoadSingleDirOptionalFilesMissingAndMalformedError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "chips_and_models.json"), `{
		"chips": [{"code":"ARROW_LAKE","category":"cpu","vendor":"Intel","baseSpecs":{"socket":"LGA1851"}}],
		"products": [{"slug":"core_ultra_9_285k","chipCode":"ARROW_LAKE","category":"cpu","brand":"Intel","modelName":"Core Ultra 9 285K","specs":{"cores":24}}]
	}`)

	bundle, err := (Driver{}).Load(context.Background(), dir)
	if err != nil {
		t.Fatalf("expected optional secondary files to be skipped cleanly, got: %v", err)
	}
	if len(bundle.Chips) != 1 || len(bundle.Products) != 1 {
		t.Fatalf("unexpected chips/products counts: chips=%d products=%d", len(bundle.Chips), len(bundle.Products))
	}
	if len(bundle.Variants) != 0 || len(bundle.Benchmarks) != 0 {
		t.Fatalf("expected empty optional slices")
	}

	// Malformed optional file must return a parse error rather than being silently ignored.
	writeFile(t, filepath.Join(dir, "benchmarks.json"), `{not-valid-json`)
	if _, err := (Driver{}).Load(context.Background(), dir); err == nil {
		t.Fatalf("expected parse error for malformed benchmarks.json")
	}
}

func TestLoadShardedRootMergeAndDedup(t *testing.T) {
	root := t.TempDir()
	// Non-seed helper folder should be ignored cleanly.
	writeFile(t, filepath.Join(root, "00_readme", "README.txt"), "metadata only")

	// Shard 1: defines shared chip ZEN5 + product + variant + benchmark
	writeFile(t, filepath.Join(root, "01_amd_base", "chips_and_models.json"), `{
		"chips": [
			{"code":"ZEN5","category":"cpu","vendor":"AMD","architecture":"Zen 5","processNm":"TSMC 4nm","baseSpecs":{"socket":"AM5"}}
		],
		"products": [
			{"slug":"r7_9700x","chipCode":"ZEN5","category":"cpu","brand":"AMD","modelName":"Ryzen 7 9700X","tierScore":150,"specs":{"cores":8}},
			{"slug":"r9_9950x","chipCode":"ZEN5","category":"cpu","brand":"AMD","modelName":"Ryzen 9 9950X","tierScore":240,"specs":{"cores":16}}
		]
	}`)
	writeFile(t, filepath.Join(root, "01_amd_base", "variants_and_mods.json"), `[
		{"productSlug":"r7_9700x","slug":"r7_9700x_oem","kind":"variant","variantName":"9700X 散片旧价","refStreetCny":2100,"deltaSpecs":{}}
	]`)
	writeFile(t, filepath.Join(root, "01_amd_base", "benchmarks.json"), `[
		{"productSlug":"r7_9700x","suite":"cb24_multi","scenario":"","score":1100,"unit":"pts"}
	]`)

	// Shard 2: repeats chip ZEN5 (updated arch note), overrides r7_9700x tierScore, adds intel CPU, overrides variant & benchmark (with explicit "default" scenario matching "")
	writeFile(t, filepath.Join(root, "02_patch_and_intel", "chips_and_models.json"), `{
		"chips": [
			{"code":"ZEN5","category":"cpu","vendor":"AMD","architecture":"Zen 5 Granite Ridge","processNm":"TSMC 4nm","baseSpecs":{"socket":"AM5"}},
			{"code":"RAPTOR_LAKE","category":"cpu","vendor":"Intel","architecture":"Raptor Lake","baseSpecs":{"socket":"LGA1700"}}
		],
		"products": [
			{"slug":"r7_9700x","chipCode":"ZEN5","category":"cpu","brand":"AMD","modelName":"Ryzen 7 9700X","tierScore":162,"specs":{"cores":8}},
			{"slug":"i5_14600k","chipCode":"RAPTOR_LAKE","category":"cpu","brand":"Intel","modelName":"Core i5-14600K","tierScore":155,"specs":{"cores":14}}
		]
	}`)
	writeFile(t, filepath.Join(root, "02_patch_and_intel", "variants_and_mods.json"), `[
		{"productSlug":"r7_9700x","slug":"r7_9700x_oem","kind":"variant","variantName":"9700X 散片新价","refStreetCny":1899,"deltaSpecs":{}}
	]`)
	writeFile(t, filepath.Join(root, "02_patch_and_intel", "benchmarks.json"), `[
		{"productSlug":"r7_9700x","suite":"cb24_multi","scenario":"default","score":1180,"unit":"pts"},
		{"productSlug":"i5_14600k","suite":"cb24_multi","scenario":"default","score":1320,"unit":"pts"}
	]`)

	// Shard 3: benchmarks-only shard (no chips_and_models.json)
	writeFile(t, filepath.Join(root, "03_extra_benchmarks", "benchmarks.json"), `[
		{"productSlug":"r9_9950x","suite":"cb24_multi","scenario":"default","score":2250,"unit":"pts"}
	]`)

	bundle, err := (Driver{}).Load(context.Background(), root)
	if err != nil {
		t.Fatalf("sharded Load failed: %v", err)
	}
	if len(bundle.Chips) != 2 {
		t.Fatalf("expected 2 deduplicated chips, got %d", len(bundle.Chips))
	}
	if bundle.Chips[0].Code != "ZEN5" || bundle.Chips[0].Architecture != "Zen 5 Granite Ridge" {
		t.Fatalf("expected ZEN5 chip deduplicated with last-wins update, got %+v", bundle.Chips[0])
	}
	if len(bundle.Products) != 3 {
		t.Fatalf("expected 3 deduplicated products, got %d", len(bundle.Products))
	}
	if bundle.Products[0].Slug != "r7_9700x" || bundle.Products[0].TierScore != 162 {
		t.Fatalf("expected r7_9700x updated in place, got %+v", bundle.Products[0])
	}
	if len(bundle.Variants) != 1 || bundle.Variants[0].RefStreetCNY != 1899 {
		t.Fatalf("expected 1 deduplicated variant with updated price, got %+v", bundle.Variants)
	}
	if len(bundle.Benchmarks) != 3 {
		t.Fatalf("expected 3 deduplicated benchmarks, got %d (%+v)", len(bundle.Benchmarks), bundle.Benchmarks)
	}
	if bundle.Benchmarks[0].Score != 1180 {
		t.Fatalf("expected benchmark (empty vs default scenario) deduplicated with last-wins score 1180, got %+v", bundle.Benchmarks[0])
	}
}

func TestLoadEmptyDirReturnsError(t *testing.T) {
	dir := t.TempDir()
	if _, err := (Driver{}).Load(context.Background(), dir); err == nil {
		t.Fatalf("expected error loading empty directory")
	}
}

func writeSeedJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(raw))
}

func TestLoadSingleDirRetainsBenchmarkSourceIdentityAndFullScenario(t *testing.T) {
	dir := t.TempDir()
	scenario := strings.Repeat("完整场景", 20) + "_1920x1080"
	benchmarks := []contract.SeedBenchmark{
		{ProductSlug: "product", Suite: "suite", Scenario: scenario, Source: "Lab", Score: 1},
		{ProductSlug: "product", Suite: "suite", Scenario: scenario, Source: "lab", Score: 2},
		{ProductSlug: "product", Suite: "suite", Scenario: scenario, Source: "", Score: 3},
		{ProductSlug: "product", Suite: "suite", Scenario: scenario, Source: " Lab ", Score: 4},
	}
	writeSeedJSON(t, filepath.Join(dir, fileBenchmarks), benchmarks)
	writeSeedJSON(t, filepath.Join(dir, fileBenchmarkDeletes), []contract.SeedBenchmarkDelete{
		{ProductSlug: "product", Suite: "suite", Source: "Lab", Reason: "replace measurement"},
		{ProductSlug: "product", Suite: "suite", Source: " Lab "},
	})
	bundle, err := (Driver{}).Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Benchmarks) != 3 || len(bundle.DeleteBenchmarks) != 1 {
		t.Fatalf("unexpected source/declaration dedup: %+v", bundle)
	}
	want := map[string]float64{"Lab": 4, "lab": 2, "": 3}
	for _, bm := range bundle.Benchmarks {
		if bm.Scenario != scenario || bm.Score != want[bm.Source] {
			t.Fatalf("source identity or full scenario lost: %+v", bm)
		}
	}
	// 长场景由离线校验显式拒绝，读取层不得截断后伪装成另一个有效场景。
	if len([]rune(bundle.Benchmarks[0].Scenario)) <= 64 {
		t.Fatal("long scenario was silently shortened")
	}
}

func TestLoadBenchmarkDeleteOnlyDirectoryAndMalformedFile(t *testing.T) {
	dir := t.TempDir()
	writeSeedJSON(t, filepath.Join(dir, fileBenchmarkDeletes), []contract.SeedBenchmarkDelete{
		{ProductSlug: "product", Suite: "suite", Source: "Lab"},
		{ProductSlug: "product", Suite: "suite", Source: "lab"},
		{ProductSlug: "product", Suite: "suite"},
	})
	bundle, err := (Driver{}).Load(context.Background(), dir)
	if err != nil || len(bundle.DeleteBenchmarks) != 3 {
		t.Fatalf("standalone deletion directory failed: bundle=%+v err=%v", bundle, err)
	}
	writeFile(t, filepath.Join(dir, fileBenchmarkDeletes), `{invalid-json`)
	if _, err := (Driver{}).Load(context.Background(), dir); err == nil {
		t.Fatal("malformed benchmark_deletes.json was ignored")
	}
}

func TestLoadShardsReplaysBenchmarkDeletesBeforeReplacements(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "01_base")
	patch := filepath.Join(root, "02_measurements")
	last := filepath.Join(root, "03_replacement")
	writeSeedJSON(t, filepath.Join(base, fileBenchmarks), []contract.SeedBenchmark{
		{ProductSlug: "product", VariantSlug: "selected", Suite: "suite", Source: "lab", Score: 1},
		{ProductSlug: "product", VariantSlug: "other", Suite: "suite", Source: "lab", Score: 2},
		{ProductSlug: "product", VariantSlug: "selected", Suite: "suite", Source: "Lab", Score: 3},
		{ProductSlug: "product", Suite: "suite", Source: "lab", Score: 4},
		{ProductSlug: "product", VariantSlug: "selected", Suite: "suite", Source: "", Score: 5},
	})
	declaration := contract.SeedBenchmarkDelete{
		ProductSlug: "product", VariantSlug: "selected", Suite: "suite", Scenario: "default", Source: "lab", Reason: "wrong measurement",
	}
	writeSeedJSON(t, filepath.Join(patch, fileBenchmarkDeletes), []contract.SeedBenchmarkDelete{declaration, declaration})
	writeSeedJSON(t, filepath.Join(patch, fileBenchmarks), []contract.SeedBenchmark{
		{ProductSlug: "product", VariantSlug: "selected", Suite: "suite", Source: "new lab", Score: 6},
	})
	writeSeedJSON(t, filepath.Join(last, fileBenchmarkDeletes), []contract.SeedBenchmarkDelete{declaration})
	writeSeedJSON(t, filepath.Join(last, fileBenchmarks), []contract.SeedBenchmark{
		{ProductSlug: "product", VariantSlug: "selected", Suite: "suite", Scenario: "default", Source: "lab", Score: 7},
	})
	bundle, err := (Driver{}).Load(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Benchmarks) != 6 || len(bundle.DeleteBenchmarks) != 1 {
		t.Fatalf("unexpected merged measurements/declarations: %+v", bundle)
	}
	for _, bm := range bundle.Benchmarks {
		if bm.VariantSlug == "selected" && bm.Source == "lab" && bm.Score != 7 {
			t.Fatalf("revoked measurement survived replacement: %+v", bm)
		}
		if bm.VariantSlug == "other" && bm.Score != 2 || bm.VariantSlug == "" && bm.Score != 4 || bm.Source == "Lab" && bm.Score != 3 || bm.Source == "" && bm.Score != 5 {
			t.Fatalf("deletion damaged an unrelated measurement: %+v", bm)
		}
	}
	reloaded, err := (Driver{}).Load(context.Background(), root)
	if err != nil || !reflect.DeepEqual(bundle, reloaded) {
		t.Fatalf("directory replay changed the bundle: err=%v", err)
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var decoded contract.CanonicalSeedBundle
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	merger := newBundleMerger()
	merger.Merge(&decoded)
	merger.Merge(&decoded)
	if !reflect.DeepEqual(bundle, merger.Bundle()) {
		t.Fatalf("serialized bundle replay changed measurements or declarations: %+v", merger.Bundle())
	}
}
