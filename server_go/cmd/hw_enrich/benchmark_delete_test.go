package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func TestBenchmarkDeletePersistsVariantScopeAndReplacementAcrossReplay(t *testing.T) {
	dir := t.TempDir()
	patch := `{
		"deleteBenchmarks":[{"productSlug":"product","variantSlug":"selected","suite":"suite","scenario":"default","source":"lab"}],
		"benchmarks":[{"productSlug":"product","variantSlug":"selected","suite":"suite","scenario":"default","source":"lab","score":123,"unit":"pts"}]
	}`
	if err := os.WriteFile(filepath.Join(dir, "benchmark.json"), []byte(patch), 0o666); err != nil {
		t.Fatal(err)
	}
	seeds := []*loadedSeed{{name: "seed.json.zst", bundle: ingcontract.CanonicalSeedBundle{
		Products: []ingcontract.SeedProduct{{Slug: "product"}},
		Variants: []ingcontract.SeedVariant{{Slug: "selected", ProductSlug: "product"}, {Slug: "other", ProductSlug: "product"}},
		Benchmarks: []ingcontract.SeedBenchmark{
			{ProductSlug: "product", Suite: "suite", Scenario: "default", Source: "lab", Score: 1},
			{ProductSlug: "product", VariantSlug: "selected", Suite: "suite", Scenario: "default", Source: "lab", Score: 2},
			{ProductSlug: "product", VariantSlug: "other", Suite: "suite", Scenario: "default", Source: "lab", Score: 3},
		},
	}}}
	for i := 0; i < 2; i++ {
		if _, err := applyPatchDirectory(seeds, dir, true); err != nil {
			t.Fatal(err)
		}
		bundle := &seeds[0].bundle
		if len(bundle.DeleteBenchmarks) != 1 || bundle.DeleteBenchmarks[0].VariantSlug != "selected" {
			t.Fatalf("declaration missing or duplicated on replay: %+v", bundle.DeleteBenchmarks)
		}
		if len(bundle.Benchmarks) != 3 {
			t.Fatalf("deleted unrelated benchmarks: %+v", bundle.Benchmarks)
		}
		for _, bm := range bundle.Benchmarks {
			want := map[string]float64{"": 1, "selected": 123, "other": 3}[bm.VariantSlug]
			if bm.Score != want {
				t.Fatalf("unexpected benchmark after replacement: %+v", bm)
			}
		}
		encoded, err := json.Marshal(bundle)
		if err != nil {
			t.Fatal(err)
		}
		var replay ingcontract.CanonicalSeedBundle
		if err := json.Unmarshal(encoded, &replay); err != nil {
			t.Fatal(err)
		}
		seeds[0].bundle = replay
	}
}

func TestBenchmarkDeleteKeepsSourceIdentityAndDefaultScenario(t *testing.T) {
	bm := ingcontract.SeedBenchmark{ProductSlug: "product", Suite: "suite", Score: 1, Source: "Lab"}
	del := BenchmarkDeletePatch{ProductSlug: "product", Suite: "suite", Scenario: "default", Source: " Lab "}
	if !matchesBenchmarkDelete(bm, del) {
		t.Fatal("implicit default scenario or trimmed source did not match")
	}
	del.Source = "lab"
	if matchesBenchmarkDelete(bm, del) {
		t.Fatal("source matching folded distinct identities")
	}
	bm.Source = ""
	del.Source = "terax_seed"
	if matchesBenchmarkDelete(bm, del) {
		t.Fatal("unknown source was treated as an attributed source")
	}
	del.Source = ""
	if !matchesBenchmarkDelete(bm, del) {
		t.Fatal("empty source must retain its explicit wildcard meaning")
	}
}
