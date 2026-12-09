package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func TestBenchmarkSourceIdentityPreservesIndependentMeasurements(t *testing.T) {
	sources := []string{
		"", "terax_seed", "测评甲", "测评乙", "Lab/A", "Lab:A", "Lab", "lab",
		strings.Repeat("a", 48) + "_first", strings.Repeat("a", 48) + "_second",
	}
	base := strings.Repeat("场景", 32)
	var list []ingcontract.SeedBenchmark
	for round := 0; round < 3; round++ {
		idx := indexBenchmarkScenarios(&list)
		for i, source := range sources {
			bm := ingcontract.SeedBenchmark{ProductSlug: "p1", Suite: "suite", Scenario: base, Score: float64(i + 100), Unit: "pts", Source: source}
			if i%2 == 0 {
				bm.PowerWatts = float64(i + 10)
				bm.TempC = float64(i + 40)
			}
			mergeOrAppendBenchmark(&list, idx, bm)
		}
		if len(list) != len(sources) {
			t.Fatalf("round %d: source identities collapsed or duplicated: %+v", round, list)
		}
	}
	for i, bm := range list {
		if bm.Source != sources[i] || bm.Scenario != base || utf8.RuneCountInString(bm.Scenario) != 64 {
			t.Fatalf("source/scenario was rewritten: %+v", bm)
		}
		if i%2 != 0 && (bm.PowerWatts != 0 || bm.TempC != 0) {
			t.Fatalf("independent source inherited another measurement's telemetry: %+v", bm)
		}
	}

	idx := indexBenchmarkScenarios(&list)
	mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{ProductSlug: "p1", Suite: "suite", Scenario: base, Score: 250, Source: " Lab "})
	if len(list) != len(sources) || list[6].Source != "Lab" || list[6].Score != 250 || list[6].PowerWatts != 16 || list[6].TempC != 46 {
		t.Fatalf("exact trimmed source did not reuse its own telemetry: %+v", list)
	}
}

func TestBenchmarkLongScenarioPrefixesRemainDistinct(t *testing.T) {
	first := strings.Repeat("workload_", 7) + "first"
	second := strings.Repeat("workload_", 7) + "second"
	var list []ingcontract.SeedBenchmark
	idx := indexBenchmarkScenarios(&list)
	for _, scenario := range []string{first, second} {
		for _, source := range []string{"Lab/A", "Lab:A"} {
			mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{ProductSlug: "p1", Suite: "suite", Scenario: scenario, Score: 10, Source: source})
		}
	}
	if len(list) != 4 {
		t.Fatalf("shared long prefixes collapsed: %+v", list)
	}
	for _, bm := range list {
		if bm.Scenario != first && bm.Scenario != second {
			t.Fatalf("full original scenario lost: %+v", bm)
		}
	}
}

func TestBenchmarkEncodedLookingScenariosRemainIndependentOnReplay(t *testing.T) {
	cases := []struct {
		name, base, source string
		hashed             bool
	}{
		{name: "legacy", base: "single", source: "Lab/B"},
		{name: "unicode", base: "场景", source: "测评甲"},
		{name: "hashed_full_base", base: strings.Repeat("load_", 12), source: "测评甲", hashed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			oldScenario := legacyDisambiguateScenario(tc.base, tc.source)
			if tc.hashed {
				oldScenario = disambiguatedBenchmarkScenario(tc.base, tc.source, 2)
			}
			list := []ingcontract.SeedBenchmark{{ProductSlug: "p1", Suite: "suite", Scenario: oldScenario, Score: 100, Source: tc.source, PowerWatts: 25, TempC: 55}}
			for round := 0; round < 3; round++ {
				idx := indexBenchmarkScenarios(&list)
				mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{ProductSlug: "p1", Suite: "suite", Scenario: tc.base, Score: 110, Source: tc.source})
				if len(list) != 2 {
					t.Fatalf("round %d: independent scenarios collapsed or duplicated: %+v", round, list)
				}
				if list[0].Scenario != oldScenario || list[0].Score != 100 || list[0].PowerWatts != 25 || list[0].TempC != 55 {
					t.Fatalf("encoded-looking original scenario was rewritten: %+v", list[0])
				}
				if list[1].Scenario != tc.base || list[1].Score != 110 || list[1].PowerWatts != 0 || list[1].TempC != 0 {
					t.Fatalf("another scenario inherited unrelated telemetry: %+v", list[1])
				}
			}
		})
	}
}

func TestBenchmarkHistoricalSlugCollisionDoesNotMergeAnotherSource(t *testing.T) {
	base := "single"
	source := "Lab/A"
	list := []ingcontract.SeedBenchmark{
		{ProductSlug: "p1", Suite: "suite", Scenario: base, Source: "baseline", Score: 90},
		{ProductSlug: "p1", Suite: "suite", Scenario: legacyDisambiguateScenario(base, source), Source: source, Score: 100, PowerWatts: 45, TempC: 65},
	}
	for round := 0; round < 2; round++ {
		idx := indexBenchmarkScenarios(&list)
		mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{ProductSlug: "p1", Suite: "suite", Scenario: base, Source: "Lab:A", Score: 120})
	}
	if len(list) != 3 {
		t.Fatalf("legacy colliding source slug overwrote a measurement: %+v", list)
	}
	for _, bm := range list {
		if bm.Source == "Lab:A" && (bm.Score != 120 || bm.PowerWatts != 0 || bm.TempC != 0) {
			t.Fatalf("different full source inherited old telemetry: %+v", bm)
		}
	}
}

func TestBenchmarkHistoricalNormalizationPreservesUnprovenSuffixes(t *testing.T) {
	unknown := "single__business_mode"
	wrongHash := disambiguateScenario("single", "another_source")
	list := []ingcontract.SeedBenchmark{
		{ProductSlug: "p1", Suite: "suite", Scenario: "single", Source: "baseline", Score: 90},
		{ProductSlug: "p1", Suite: "suite", Scenario: unknown, Source: "actual_source", Score: 100},
		{ProductSlug: "p1", Suite: "suite", Scenario: wrongHash, Source: "actual_source", Score: 101},
		{ProductSlug: "p2", Suite: "suite", Scenario: "single__actual_source", Source: "actual_source", Score: 102},
	}
	indexBenchmarkScenarios(&list)
	if len(list) != 4 || list[1].Scenario != unknown || list[2].Scenario != wrongHash || list[3].Scenario != "single__actual_source" {
		t.Fatalf("unproven or unrelated scenario suffix stripped: %+v", list)
	}
}

func TestBenchmarkIndexPreservesLiteralSourceSuffix(t *testing.T) {
	list := []ingcontract.SeedBenchmark{
		{ProductSlug: "p1", Suite: "suite", Scenario: "single", Source: "Lab", Score: 90, PowerWatts: 30},
		{ProductSlug: "p1", Suite: "suite", Scenario: legacyDisambiguateScenario("single", "Lab"), Source: " Lab ", Score: 100, TempC: 60},
	}
	indexBenchmarkScenarios(&list)
	if len(list) != 2 || list[0].Scenario != "single" || list[0].Score != 90 || list[0].PowerWatts != 30 || list[0].TempC != 0 {
		t.Fatalf("original scenario was merged with a suffix-looking scenario: %+v", list)
	}
	if list[1].Scenario != "single__lab" || list[1].Source != "Lab" || list[1].Score != 100 || list[1].PowerWatts != 0 || list[1].TempC != 60 {
		t.Fatalf("literal suffix scenario lost identity or inherited telemetry: %+v", list[1])
	}
}

func TestBenchmarkPatchRejectsLongOriginalScenarioWithoutTruncation(t *testing.T) {
	dir := t.TempDir()
	scenario := strings.Repeat("场", 65)
	patch := EnrichmentPatchFile{Source: "test", Benchmarks: []BenchmarkPatch{{ProductSlug: "p1", Suite: "suite", Scenario: scenario, Score: 100, Source: "Lab"}}}
	raw, err := json.Marshal(patch)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "benchmarks.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	seeds := []*loadedSeed{{name: "test.json.zst", bundle: ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{{Slug: "p1"}}}}}
	if _, err := applyPatchDirectory(seeds, dir, true); err == nil || !strings.Contains(err.Error(), "scenario exceeds 64") {
		t.Fatalf("expected existing scenario contract rejection, got %v", err)
	}
	if len(seeds[0].bundle.Benchmarks) != 0 {
		t.Fatalf("invalid original scenario was silently truncated or stored: %+v", seeds[0].bundle.Benchmarks)
	}
}

func TestBenchmarkMergeLargeSourceSetPreservesIdentityOnReplay(t *testing.T) {
	// 同一个产品/套件的两种场景包含大量来源，覆盖仅按产品分组仍退化的路径。
	// 验证完整结果与重放幂等，不依赖机器速度或脆弱的耗时阈值。
	const count = 100000
	list := make([]ingcontract.SeedBenchmark, 0, count)
	idx := indexBenchmarkScenarios(&list)
	scenarioFor := func(i int) string {
		if i%2 == 0 {
			return "single"
		}
		return "single__business_mode"
	}
	for i := 0; i < count; i++ {
		mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{
			ProductSlug: "p1", Suite: "suite", Scenario: scenarioFor(i), Source: fmt.Sprintf("lab_%d", i),
			Score: float64(i + 100), PowerWatts: float64(i%80 + 1), TempC: 50,
		})
	}
	idx = indexBenchmarkScenarios(&list)
	for i := 0; i < count; i++ {
		mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{
			ProductSlug: "p1", Suite: "suite", Scenario: scenarioFor(i), Source: fmt.Sprintf("lab_%d", i), Score: float64(i + 200),
		})
	}
	if len(list) != count {
		t.Fatalf("large replay changed measurement count: got %d want %d", len(list), count)
	}
	for i, bm := range list {
		if bm.Scenario != scenarioFor(i) || bm.Source != fmt.Sprintf("lab_%d", i) || bm.Score != float64(i+200) || bm.PowerWatts != float64(i%80+1) || bm.TempC != 50 {
			t.Fatalf("source identity or telemetry lost at %d: %+v", i, bm)
		}
	}
}

func TestBenchmarkScenarioIdentityIncludesProductVariantSuiteAndSource(t *testing.T) {
	base := "single"
	list := []ingcontract.SeedBenchmark{
		{ProductSlug: "p1", Suite: "suite", Scenario: legacyDisambiguateScenario(base, "Lab"), Source: "Lab", Score: 10},
		{ProductSlug: "p1", VariantSlug: "v1", Suite: "suite", Scenario: legacyDisambiguateScenario(base, "Lab"), Source: "Lab", Score: 20},
		{ProductSlug: "p1", Suite: "other_suite", Scenario: legacyDisambiguateScenario(base, "Lab"), Source: "Lab", Score: 30},
		{ProductSlug: "p2", Suite: "suite", Scenario: legacyDisambiguateScenario(base, "Lab"), Source: "Lab", Score: 40},
		{ProductSlug: "p1", Suite: "suite", Scenario: legacyDisambiguateScenario(base, "lab"), Source: "lab", Score: 50},
	}
	idx := indexBenchmarkScenarios(&list)
	mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{ProductSlug: "p1", Suite: "suite", Scenario: base, Source: "Lab", Score: 11})
	mergeOrAppendBenchmark(&list, idx, ingcontract.SeedBenchmark{ProductSlug: "p1", Suite: "suite", Scenario: base, Source: "Lab", Score: 12})
	if len(list) != 6 || list[5].Scenario != base || list[5].Score != 12 {
		t.Fatalf("new original scenario was not kept independently: %+v", list)
	}
	for i := 0; i < 5; i++ {
		if list[i].Scenario != legacyDisambiguateScenario(base, list[i].Source) || list[i].Score != float64((i+1)*10) {
			t.Fatalf("lookup modified another identity: %+v", list[i])
		}
	}
}

func TestBenchmarkPatchPreservesExplicitSourceLookingScenario(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`{"benchmarks":[{"productSlug":"p1","suite":"suite","scenario":"single__lab","source":"lab","score":200}]}`)
	if err := os.WriteFile(filepath.Join(dir, "benchmarks.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	seeds := []*loadedSeed{{name: "test.json.zst", bundle: ingcontract.CanonicalSeedBundle{
		Products:   []ingcontract.SeedProduct{{Slug: "p1"}},
		Benchmarks: []ingcontract.SeedBenchmark{{ProductSlug: "p1", Suite: "suite", Scenario: "single", Source: "lab", Score: 100, PowerWatts: 30, TempC: 60}},
	}}}
	for round := 0; round < 2; round++ {
		if _, err := applyPatchDirectory(seeds, dir, true); err != nil {
			t.Fatal(err)
		}
	}
	list := seeds[0].bundle.Benchmarks
	if len(list) != 2 || list[0].Scenario != "single" || list[0].Score != 100 || list[1].Scenario != "single__lab" || list[1].Score != 200 || list[1].PowerWatts != 0 || list[1].TempC != 0 {
		t.Fatalf("explicit source-looking scenario was rewritten or mixed: %+v", list)
	}
}
