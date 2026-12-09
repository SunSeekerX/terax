package contract_test

import (
	"testing"
	"unicode/utf8"

	corecontract "terax_server/internal/core/contract"
	_ "terax_server/internal/drivers/categories/all"
	"terax_server/internal/drivers/categories/contract"
)

func TestLeaderboardMetadataCoversAllExistingDerivedMetrics(t *testing.T) {
	item := corecontract.EffectiveHardwareItem{
		TierScore: 100, TDPWatts: 100, RefStreetCNY: 1000,
		Specs: map[string]any{
			"cores": 8, "l3_cache_mb": 32, "vram_gb": 16, "memory_bandwidth_gbs": 512,
			"fp16_tflops": 64, "npu_tops": 40, "sustained_5w_score": 80, "peak_power_w": 20,
			"m2_slots": 4, "capacity_gb": 64, "speed_mts": 6400, "capacity_tb": 2, "seq_read_mbs": 7000,
			"rated_watts": 1000, "max_tdp_watts": 250, "max_gpu_length_mm": 400, "refresh_hz": 240, "bandwidth_gbps": 80,
		},
	}
	for _, driver := range contract.All() {
		meta := driver.Meta()
		seen := map[string]bool{}
		for _, metric := range meta.LeaderboardMetrics {
			if metric.Key == "" || metric.Label == "" || utf8.RuneCountInString(metric.Key) > 64 || seen[metric.Key] {
				t.Fatalf("invalid metric declaration for %s: %+v", meta.Key, metric)
			}
			seen[metric.Key] = true
		}
		if !seen["tier_score"] {
			t.Fatalf("category %s lost the universal score", meta.Key)
		}
		derived := driver.ComputeDerivedMetrics(&item)
		for key := range derived {
			if !seen[key] {
				t.Fatalf("category %s no longer exposes existing metric %s", meta.Key, key)
			}
		}
		for key := range seen {
			if _, exists := derived[key]; key != "tier_score" && !exists {
				t.Fatalf("category %s advertises unsupported metric %s", meta.Key, key)
			}
		}
	}
}
