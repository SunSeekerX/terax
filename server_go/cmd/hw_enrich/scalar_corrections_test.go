package main

import (
	"os"
	"path/filepath"
	"testing"

	"terax_server/internal/core/canonical"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func TestPriceCorrectionsPreserveIndependentFieldsAndLegacyClearing(t *testing.T) {
	cases := []struct {
		name       string
		msrp       float64
		street     float64
		raw        map[string]any
		patch      string
		wantMSRP   float64
		wantStreet float64
		zeroMSRP   bool
		zeroStreet bool
	}{
		{
			name: "clear_street_with_missing_msrp", street: 2800,
			patch: `"refStreetCny":0`, zeroStreet: true,
		},
		{
			name: "clear_msrp_with_missing_street", msrp: 6000,
			patch: `"msrpCny":0`, zeroMSRP: true,
		},
		{
			name:  "restore_legacy_street_keeps_msrp_revoked",
			raw:   map[string]any{"price_cleared": true, "msrp_usd": 999.0},
			patch: `"refStreetCny":1000`, wantStreet: 1000, zeroMSRP: true,
		},
		{
			name:  "restore_legacy_msrp_keeps_street_revoked",
			raw:   map[string]any{"price_cleared": true, "msrp_usd": 999.0},
			patch: `"msrpCny":3000`, wantMSRP: 3000, zeroStreet: true,
		},
		{
			name:  "restore_both_legacy_prices",
			raw:   map[string]any{"price_cleared": true},
			patch: `"msrpCny":3000,"refStreetCny":1000`, wantMSRP: 3000, wantStreet: 1000,
		},
		{
			name:  "explicit_price_scope_wins_over_stale_legacy_flag",
			raw:   map[string]any{"price_cleared": true, "explicit_zero_fields": []any{"ref_street_cny"}},
			patch: `"modelName":"Scoped price correction"`, zeroStreet: true,
		},
		{
			name:  "restore_explicit_prices_removes_both_marks",
			raw:   map[string]any{"explicit_zero_fields": []any{"msrp_cny", "ref_street_cny"}},
			patch: `"msrpCny":3000,"refStreetCny":1000`, wantMSRP: 3000, wantStreet: 1000,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			patch := `{"productPatches":[{"slug":"price_product",` + tc.patch + `}]}`
			if err := os.WriteFile(filepath.Join(dir, "prices.json"), []byte(patch), 0o600); err != nil {
				t.Fatal(err)
			}
			seeds := []*loadedSeed{{bundle: ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{{
				Slug: "price_product", Category: "ram", MsrpCNY: tc.msrp, RefStreetCNY: tc.street, RawExtras: tc.raw,
			}}}}}
			for pass := 0; pass < 2; pass++ {
				if _, err := applyPatchDirectory(seeds, dir, true); err != nil {
					t.Fatal(err)
				}
				runHygieneAndBackfill(seeds, nil)
				p := seeds[0].bundle.Products[0]
				if p.MsrpCNY != tc.wantMSRP || p.RefStreetCNY != tc.wantStreet {
					t.Fatalf("pass %d: prices = %v/%v, want %v/%v", pass, p.MsrpCNY, p.RefStreetCNY, tc.wantMSRP, tc.wantStreet)
				}
				if hasExplicitZeroField(p.RawExtras, "msrp_cny") != tc.zeroMSRP || hasExplicitZeroField(p.RawExtras, "ref_street_cny") != tc.zeroStreet {
					t.Fatalf("pass %d: clearing scope = %#v, want msrp=%v street=%v", pass, p.RawExtras, tc.zeroMSRP, tc.zeroStreet)
				}
				if cleared, _ := p.RawExtras["price_cleared"].(bool); cleared {
					t.Fatalf("pass %d: broad legacy flag survived: %#v", pass, p.RawExtras)
				}
			}
		})
	}
}

func TestGPUHygienePreservesRevokedScoresWhileCorrectingSpecs(t *testing.T) {
	cases := []struct {
		slug      string
		key       string
		wrong     float64
		correct   float64
		wantScore float64
	}{
		{slug: "gtx_1660_ti_6g", key: "fp16_tflops", wrong: 10000, correct: 10.874, wantScore: 68},
		{slug: "radeon_pro_v340_16g", key: "fp16_tflops", wrong: 43000, correct: 43, wantScore: 92},
		{slug: "rx_6900_xt_16g", key: "memory_bandwidth_gbs", wrong: 1664, correct: 512, wantScore: 196},
	}
	for _, tc := range cases {
		for _, revoked := range []bool{false, true} {
			name := tc.slug + "/missing_score"
			if revoked {
				name = tc.slug + "/revoked_score"
			}
			t.Run(name, func(t *testing.T) {
				p := ingcontract.SeedProduct{
					Slug: tc.slug, Category: "desktop_gpu",
					Specs: map[string]any{tc.key: tc.wrong}, RawExtras: map[string]any{},
				}
				wantScore := tc.wantScore
				if revoked {
					p.RawExtras["explicit_zero_fields"] = []any{"tier_score"}
					wantScore = 0
				}
				seeds := []*loadedSeed{{bundle: ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{p}}}}
				for pass := 0; pass < 2; pass++ {
					runHygieneAndBackfill(seeds, nil)
					got := seeds[0].bundle.Products[0]
					if got.TierScore != wantScore || canonical.Float64(got.Specs, tc.key) != tc.correct {
						t.Fatalf("pass %d: score=%v specs=%#v, want score=%v %s=%v", pass, got.TierScore, got.Specs, wantScore, tc.key, tc.correct)
					}
				}
			})
		}
	}
}

func TestCPUTierCalibrationIgnoresSourceSuffixForSocketCount(t *testing.T) {
	for _, tc := range []struct {
		name             string
		scenario         string
		source           string
		want             float64
		baseline         float64
		baselineScenario string
	}{
		{name: "legacy_single", scenario: "single__dual_lab", source: "Dual Lab", want: 200},
		{name: "legacy_single_mixed_case", scenario: "Single__dual_lab", source: "Dual Lab", want: 200},
		{name: "legacy_default", scenario: "default__quad_lab", source: "Quad Lab", want: 200},
		{name: "legacy_dual", scenario: "dual__quad_lab", source: "Quad Lab", want: 114.3},
		{name: "legacy_quad", scenario: "quad__dual_lab", source: "Dual Lab", want: 62.5},
		{
			name: "confirmed_custom_base", scenario: "peak__dual_lab", source: "Dual Lab", want: 200,
			baseline: 20500, baselineScenario: "peak",
		},
		{
			name: "historical_hash_single", scenario: disambiguateScenario("single", "Dual Lab"), source: "Dual Lab", want: 200,
			baseline: 20500, baselineScenario: "default",
		},
		{
			name: "historical_hash_default_collision", scenario: disambiguatedBenchmarkScenario("default", "Quad Lab", 2), source: "Quad Lab", want: 200,
			baseline: 20500, baselineScenario: "default",
		},
		{name: "custom_dual", scenario: "production__dual_socket", source: "Lab", want: 114.3},
		{name: "custom_quad", scenario: "production__quad_socket", source: "Lab", want: 62.5},
		{name: "custom_known_prefix", scenario: "single__dual_socket", source: "Lab", want: 114.3},
		{name: "unproven_source", scenario: "single__dual_lab", source: "Other Lab", want: 114.3},
		{
			name: "unproven_hash", scenario: disambiguateScenario("single", "Other Lab"), source: "Lab", want: 100,
			baseline: 20500, baselineScenario: "default",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			benchmarks := []ingcontract.SeedBenchmark{{
				ProductSlug: "cpu", Suite: "passmark_cpu_mark", Scenario: tc.scenario, Source: tc.source, Score: 41000,
			}}
			if tc.baseline > 0 {
				benchmarks = append(benchmarks, ingcontract.SeedBenchmark{
					ProductSlug: "cpu", Suite: "passmark_cpu_mark", Scenario: tc.baselineScenario, Source: "Baseline Lab", Score: tc.baseline,
				})
			}
			got := deriveCPUTierFromBenchmarks(benchmarks)
			if got != tc.want {
				t.Fatalf("derived score = %v, want %v", got, tc.want)
			}
		})
	}
}
