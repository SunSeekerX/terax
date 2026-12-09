package sn_decode

import (
	"testing"
	"time"

	"terax_server/internal/core/contract"
)

func TestDecodeMonitorAndGPURules(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)

	t.Run("ASUS GPU mining era regression", func(t *testing.T) {
		res := Decode("ASUS", "M5YVCM012345", []contract.SNRule{
			{
				Brand: "ASUS", Category: "gpu", RuleName: "asus_gpu",
				Pattern: "^([KLMNPRSTU])([1-9A-C])[A-Z0-9]{10}$",
				YearGroup: 1, MonthGroup: 2, YearFormat: "alpha_asus", MonthFormat: "hex_1_c",
				WarrantyYears: 3, PersonalRMA: true,
			},
		}, now)
		if !res.Matched || res.ManufactureLabel != "2021-05" || res.MiningEraRisk != "high" {
			t.Fatalf("unexpected GPU result: %+v", res)
		}
	})

	monitorRules := []contract.SNRule{
		{
			Brand: "ASUS", Category: "monitor", RuleName: "asus_monitor_12char_alpha_year_hex_month",
			Pattern: "^([KLMNPRSTU])([1-9A-C])[A-Z0-9]{10,13}$",
			YearGroup: 1, MonthGroup: 2, YearFormat: "alpha_asus", MonthFormat: "hex_1_c",
			WarrantyYears: 3, PersonalRMA: true,
		},
		{
			Brand: "Dell", Category: "monitor", RuleName: "dell_monitor_20char_ppid",
			Pattern: "^[A-Z]{2}-0[A-Z0-9]{5}-[A-Z0-9]{5}-([0-9])([1-9A-C])[1-9A-V]-[A-Z0-9]{4}$",
			YearGroup: 1, MonthGroup: 2, YearFormat: "y_single_decade", MonthFormat: "hex_1_c",
			WarrantyYears: 3, PersonalRMA: true,
		},
		{
			Brand: "LG", Category: "monitor", RuleName: "lg_monitor_ymm_date_prefix",
			Pattern: "^([0-9])(0[1-9]|1[0-2])[A-Z]{2}[A-Z0-9]{7}$",
			YearGroup: 1, MonthGroup: 2, YearFormat: "y_single_decade", MonthFormat: "mm",
			WarrantyYears: 3, PersonalRMA: true,
		},
		{
			Brand: "Samsung", Category: "monitor", RuleName: "samsung_monitor_15char_pos8_9",
			Pattern: "^[A-Z0-9]{7}([RTWXYALPQZBCDFGHJKMN])([1-9A-C])[A-Z0-9]{6}$",
			YearGroup: 1, MonthGroup: 2, YearFormat: "alpha_samsung", MonthFormat: "hex_1_c",
			WarrantyYears: 3, PersonalRMA: true,
		},
		{
			Brand: "MSI", Category: "monitor", RuleName: "msi_monitor_b_yymm_sn",
			Pattern: "^[A-Z0-9]{6,10}B(2[0-9])(0[1-9]|1[0-2])[0-9]{4,8}$",
			YearGroup: 1, MonthGroup: 2, YearFormat: "yy", MonthFormat: "mm",
			WarrantyYears: 3, PersonalRMA: true,
		},
		{
			Brand: "Apple", Category: "monitor", RuleName: "apple_display_12char_legacy_2010_2020",
			Pattern: "^[A-Z0-9]{3}([CDFGHJKLMNPQRSTVWXYZ])([1-9CDFGHJKLMNPQRSTVWXYZ])[A-Z0-9]{7}$",
			YearGroup: 1, MonthGroup: 2, YearFormat: "apple_halfyear", MonthFormat: "apple_week",
			WarrantyYears: 1, PersonalRMA: true,
		},
		{
			Brand: "Apple", Category: "monitor", RuleName: "apple_display_10char_randomized_sn",
			Pattern: "^[A-Z0-9]{10}$",
			YearGroup: 0, MonthGroup: 0, YearFormat: "randomized", MonthFormat: "randomized",
			WarrantyYears: 1, PersonalRMA: true, Notes: "checkcoverage.apple.com",
		},
		{
			Brand: "BenQ", Category: "monitor", RuleName: "benq_monitor_13char_factory_sn",
			Pattern: "^ET[A-Z0-9]{11}$",
			YearGroup: 0, MonthGroup: 0, YearFormat: "lookup_only", MonthFormat: "lookup_only",
			WarrantyYears: 3, PersonalRMA: true, Notes: "BenQ official lookup",
		},
		{
			Brand: "EIZO", Category: "monitor", RuleName: "eizo_monitor_8digit_sn_and_osd_hours",
			Pattern: "^[0-9]{8}$",
			YearGroup: 0, MonthGroup: 0, YearFormat: "lookup_only", MonthFormat: "lookup_only",
			WarrantyYears: 5, PersonalRMA: true, Notes: "OSD Usage Time",
		},
		{
			Brand: "Sony", Category: "monitor", RuleName: "sony_bvm_pvm_chassis_sn_and_hours",
			Pattern: "^[0-9]{7}$",
			YearGroup: 0, MonthGroup: 0, YearFormat: "lookup_only", MonthFormat: "lookup_only",
			WarrantyYears: 2, PersonalRMA: false, Notes: "OPERATION TIME",
		},
	}

	cases := []struct {
		brand     string
		sn        string
		wantRule  string
		wantLabel string
		wantInWar bool
	}{
		{"ASUS", "S3LMTF012345", "asus_monitor_12char_alpha_year_hex_month", "2025-03", true},
		{"Dell", "CN-0X1234-WSL00-43F-0123", "dell_monitor_20char_ppid", "2024-03", true},
		{"LG", "405NTAB12345", "lg_monitor_ymm_date_prefix", "2024-05", true},
		{"Samsung", "0H4TH4TR901234X", "samsung_monitor_15char_pos8_9", "2021-09", false},
		{"MSI", "FA4T014400B2502001234", "msi_monitor_b_yymm_sn", "2025-02", true},
		{"Apple", "C02Z9123MD6R", "apple_display_12char_legacy_2010_2020", "2019-08", false},
		{"Apple", "H4K9X2M7Q1", "apple_display_10char_randomized_sn", "", false},
		{"BenQ", "ETP4N01234019", "benq_monitor_13char_factory_sn", "", false},
		{"EIZO", "54829104", "eizo_monitor_8digit_sn_and_osd_hours", "", false},
		{"Sony", "2004815", "sony_bvm_pvm_chassis_sn_and_hours", "", false},
	}

	for _, tc := range cases {
		res := Decode(tc.brand, tc.sn, monitorRules, now)
		if !res.Matched {
			t.Fatalf("%s/%s: expected Matched=true, got %+v", tc.brand, tc.sn, res)
		}
		if res.RuleName != tc.wantRule {
			t.Fatalf("%s/%s: rule=%q want %q", tc.brand, tc.sn, res.RuleName, tc.wantRule)
		}
		if res.ManufactureLabel != tc.wantLabel {
			t.Fatalf("%s/%s: label=%q want %q", tc.brand, tc.sn, res.ManufactureLabel, tc.wantLabel)
		}
		if res.InWarranty != tc.wantInWar {
			t.Fatalf("%s/%s: inWarranty=%v want %v (until=%s)", tc.brand, tc.sn, res.InWarranty, tc.wantInWar, res.EstWarrantyUntil)
		}
	}
}
