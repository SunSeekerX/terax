package compat_power

import (
	"strings"
	"testing"

	"terax_server/internal/core/contract"
)

func TestEvaluateEstimatedCollisionDowngradesToWarn(t *testing.T) {
	res := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "Test Case",
				Specs: map[string]any{
					"max_cooler_height_mm": 155,
					"max_psu_length_mm":    160,
					"estimated_fields":     []any{"max_cooler_height_mm", "max_psu_length_mm"},
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "cooler",
				DisplayName: "Tall Air Cooler",
				Specs: map[string]any{
					"height_mm":        165,
					"ram_clearance_mm": 42,
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "ram",
				DisplayName: "Tall RGB DDR5",
				Specs: map[string]any{
					"height_mm": 57,
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "psu",
				DisplayName: "ATX 3.0 1000W",
				Specs: map[string]any{
					"rated_watts":          1000,
					"length_mm":            180,
					"native_12vhpwr_count": 1,
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "desktop_gpu",
				DisplayName: "RTX 4090",
				TDPWatts:    450,
				Specs: map[string]any{
					"power_connector": "1× 16-pin 12VHPWR",
				},
			},
		},
	})

	if res.Status != "warn" {
		t.Fatalf("expected warn (no hard error on estimated fields), got %q, issues=%+v", res.Status, res.Issues)
	}
	found := map[string]string{}
	for _, is := range res.Issues {
		found[is.Rule] = is.Severity
		if is.Rule == "psu_12v2x6_connector" {
			t.Fatalf("ATX 3.0 native_12vhpwr_count=1 should satisfy 12VHPWR GPU without warning")
		}
	}
	for _, rule := range []string{"case_cooler_height", "case_psu_length", "cooler_ram_clearance"} {
		if found[rule] != "warn" {
			t.Fatalf("expected rule %q severity=warn, got %q (issues=%+v)", rule, found[rule], res.Issues)
		}
	}
}

func TestEvaluateMeasuredAIORadiatorCollisionErrors(t *testing.T) {
	res := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "Compact Case",
				Specs: map[string]any{
					"max_cooler_height_mm": 155,
					"radiator_top_mm":      240,
					"radiator_front_mm":    280,
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "cooler",
				DisplayName: "360 AIO",
				Specs: map[string]any{
					"radiator_mm": 360,
				},
			},
		},
	})
	if res.Status != "error" {
		t.Fatalf("expected hard error when measured AIO radiator exceeds case support, got %+v", res)
	}
	var matched bool
	for _, is := range res.Issues {
		if is.Rule == "case_aio_radiator" && is.Severity == "error" && strings.Contains(is.Message, "360") {
			matched = true
		}
	}
	if !matched {
		t.Fatalf("missing case_aio_radiator error in %+v", res.Issues)
	}
}

func TestIsEstimatedFieldExactTokenAndMultiGPUSlotsDowngrade(t *testing.T) {
	specs := map[string]any{
		"estimated_fields": "max_cooler_height_mm / pcie_expansion_slots",
	}
	if isEstimatedField(specs, "height_mm") {
		t.Fatalf("substring 'height_mm' must NOT match token 'max_cooler_height_mm'")
	}
	if !isEstimatedField(specs, "pcie_expansion_slots") {
		t.Fatalf("exact token 'pcie_expansion_slots' should match")
	}
	res := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "Compact Estimated Slots Case",
				Specs: map[string]any{
					"pcie_expansion_slots": 2,
					"estimated_fields":     "pcie_expansion_slots",
				},
			},
		},
		{
			Count: 2,
			Item: contract.EffectiveHardwareItem{
				Category:    "desktop_gpu",
				DisplayName: "Dual Slot GPU",
				TDPWatts:    200,
				Specs: map[string]any{
					"slot_width": 2,
				},
			},
		},
	})
	if res.Status != "warn" {
		t.Fatalf("expected warn downgrade on estimated pcie_expansion_slots, got %+v", res)
	}
}

func TestHyteY60WithArcticLiquidFreezerIII360DetectsThicknessCollisionAndEstimatedRadDowngrade(t *testing.T) {
	// 精确复现 HYTE Y60 (顶360/顶净空55mm/侧280) + Arctic Liquid Freezer III 360 (360/总厚63mm)
	res := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "HYTE Y60",
				Specs: map[string]any{
					"radiator_top_mm":           360,
					"radiator_top_clearance_mm": 55,
					"radiator_side_mm":          280,
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "cooler",
				DisplayName: "Arctic Liquid Freezer III 360",
				Specs: map[string]any{
					"radiator_mm":        360,
					"total_rad_stack_mm": 63,
				},
			},
		},
	})
	if res.Status != "error" {
		t.Fatalf("HYTE Y60 (55mm top clearance) + LF III 360 (63mm stack) must return error, got %+v", res)
	}
	var hit bool
	for _, is := range res.Issues {
		if is.Rule == "case_aio_radiator_thickness" && is.Severity == "error" {
			hit = true
		}
	}
	if !hit {
		t.Fatalf("expected case_aio_radiator_thickness error, got %+v", res.Issues)
	}

	// 复现估算冷排位尺寸必须降级 warn 而非硬 error
	resEst := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "Estimated Rad Case",
				Specs: map[string]any{
					"radiator_top_mm":  240,
					"estimated_fields": "radiator_top_mm",
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "cooler",
				DisplayName: "360 AIO",
				Specs: map[string]any{
					"radiator_mm": 360,
				},
			},
		},
	})
	if resEst.Status != "warn" {
		t.Fatalf("estimated radiator_top_mm collision must downgrade to warn, got %+v", resEst)
	}
}

func TestGlacierOne240T30AndFallbackThicknessWarnAndRadEstDowngrade(t *testing.T) {
	// 1. 精确实测：Glacier One 240 T30 (38mm排 + 30mm T30扇 = 68mm总厚) + NR200P MAX (顶280/顶净空63mm) -> 必须硬报错 error
	resExact := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "Cooler Master NR200P MAX",
				Specs: map[string]any{
					"radiator_top_mm":           280,
					"radiator_top_clearance_mm": 63,
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "cooler",
				DisplayName: "Phanteks Glacier One 240 T30",
				Specs: map[string]any{
					"radiator_mm":           240,
					"radiator_thickness_mm": 38,
					"fan_thickness_mm":      30,
					"total_rad_stack_mm":    68,
				},
			},
		},
	})
	if resExact.Status != "error" {
		t.Fatalf("Glacier One 240 T30 (68mm) + NR200P MAX (63mm) must return error, got %+v", resExact)
	}

	// 2. 缺总厚与风扇厚时回退 38+25=63mm vs 顶部净空 63mm：余量不足 5mm（厚扇必顶壳），绝不可误报 all_clear，必须输出 warn
	resFallbackTight := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "Cooler Master NR200P MAX",
				Specs: map[string]any{
					"radiator_top_mm":           280,
					"radiator_top_clearance_mm": 63,
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "cooler",
				DisplayName: "38mm AIO Missing Total Stack",
				Specs: map[string]any{
					"radiator_mm":           240,
					"radiator_thickness_mm": 38,
				},
			},
		},
	})
	if resFallbackTight.Status != "warn" {
		t.Fatalf("38mm fallback (63mm) vs 63mm top clearance must warn (not all_clear), got %+v", resFallbackTight)
	}

	// 3. 估算冷排位（estimated_fields 含 radiator_top_mm）进入厚度冲突分支时，stackEst 必须纳入 radEst 并降级 warn
	resEstMount := Evaluate([]PartEntry{
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "pc_case",
				DisplayName: "Estimated Top Mount Case",
				Specs: map[string]any{
					"radiator_top_mm":           360,
					"radiator_top_clearance_mm": 55,
					"estimated_fields":          []any{"radiator_top_mm"},
				},
			},
		},
		{
			Item: contract.EffectiveHardwareItem{
				Category:    "cooler",
				DisplayName: "Arctic Liquid Freezer III 360",
				Specs: map[string]any{
					"radiator_mm":        360,
					"total_rad_stack_mm": 63,
				},
			},
		},
	})
	if resEstMount.Status != "warn" {
		t.Fatalf("thickness collision on estimated radiator mount must downgrade to warn, got %+v", resEstMount)
	}
}
