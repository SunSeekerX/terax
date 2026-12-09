package main

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"terax_server/internal/core/canonical"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

type hygieneStats struct {
	archivedCount        int
	recategorizedCount   int
	gpuFixedCount        int
	cpuBackfilledTier    int
	cpuL2Fixed           int
	socCoresBackfilled   int
	socParsedExtras      int
	moboFixedCount       int
	ramPartExtracted     int
	storageFixedCount    int
	monitorBackfilled    int
	msrpUsdBackfilled    int
	psuFixedCount        int
	caseFixedCount       int
	coolerFixedCount     int
	deviceBackfilled     int
	cleanedTextCount     int
	variantsFixedCount   int
	benchmarksCleanedCnt int
}

func (s *hygieneStats) Print() {
	fmt.Printf("[hw_enrich:hygiene] archived=%d recat=%d gpu=%d cpuTier=%d cpuL2=%d socCores=%d socExtras=%d mobo=%d ramPN=%d storage=%d monTier=%d usd2cny=%d psu=%d case=%d cooler=%d device=%d textClean=%d varFix=%d bmClean=%d\n",
		s.archivedCount, s.recategorizedCount, s.gpuFixedCount, s.cpuBackfilledTier, s.cpuL2Fixed,
		s.socCoresBackfilled, s.socParsedExtras, s.moboFixedCount, s.ramPartExtracted, s.storageFixedCount,
		s.monitorBackfilled, s.msrpUsdBackfilled, s.psuFixedCount, s.caseFixedCount, s.coolerFixedCount,
		s.deviceBackfilled, s.cleanedTextCount, s.variantsFixedCount, s.benchmarksCleanedCnt)
}

var (
	reZeroWidth     = regexp.MustCompile("[\u200b\u200e\u200f\ufeff]")
	reExynosTail    = regexp.MustCompile(`^(.*\))\s+([1-9])\s*$`)
	reVideoMax      = regexp.MustCompile(`(?i)\b(8K\s*@?\s*\d{2,3}\s*fps|4K\s*@?\s*\d{2,3}\s*fps|1080p\s*@?\s*\d{2,3}\s*fps)`)
	reBluetoothVer  = regexp.MustCompile(`(?i)\bBluetooth\s*(\d+(?:\.\d+)?)`)
	reUSBVer        = regexp.MustCompile(`(?i)\bUSB(?:-C)?\s*(?:4(?:\.\d)?|3\.\d(?:\s*Gen\s*\d(?:x\d)?)?|2\.0)`)
	reRamPartNo     = regexp.MustCompile(`(?i)\b((?:CT|KVR|KF|F[345]-|CM[A-Z]|HX[345]|BL|M378|M393|M471|HMA|HMC|MTA|MTC|PV|AX[345]|TL[A-Z]|TF[0-9A-Z]|NM[A-Z]|AD[345]|SP0|JM|NT|KSM|KCP|KTD|KTH|KTL|KHX|PSD|PVS|PVE|PVV|GEX|GAP|GAS|MD[0-9]|99[0-9]{4})[0-9A-Z/_-]{4,})\b`)
	reRamStripSpeed = regexp.MustCompile(`(?i)\b(?:LP)?DDR[2345]X?-\d+\b`)
	reMoboCapOnly   = regexp.MustCompile(`(?i)^DDR\d(?:\s*ECC)?\s*\(最大\s*\d+\s*[GT]B\)$|^DDR\d(?:\s*ECC)?$`)
	reMoboCapSuffix = regexp.MustCompile(`\s*\(最大\s*[^)]+\)\s*$`)
	reMoboSpeedNum  = regexp.MustCompile(`(?i)DDR[45]-(\d{4,5})`)
	reOldChipset    = regexp.MustCompile(`(?i)\b(Z170|H170|B150|H110|Z270|H270|B250|Z370|Z390|H370|B360|B365|H310|X370|B350|A320|X470|B450|X99|X299|Z97|Z87|H81|B85)\b`)
	reLan10G        = regexp.MustCompile(`(?i)(?:^|[^0-9.])10G`)
	reLan5G         = regexp.MustCompile(`(?i)(?:^|[^0-9.])5G`)
	reLan25G        = regexp.MustCompile(`(?i)2\.5G`)
	reResWH         = regexp.MustCompile(`(\d{3,4})\s*[x×X]\s*(\d{3,4})`)
	reSize240_360   = regexp.MustCompile(`\b(120|140|240|280|360|420)\b`)
)

// 明确确认的重复/物理不可能条目软下线名单（status="archived"）
var archiveProductSlugs = map[string]string{
	// GPU 重复
	"rtx_5090_d_v2_24g": "duplicate_of_rtx_5090d_v2_24g",
	// RAM 物理不存在 2GB DDR5
	"teamgroup_t_force_delta_rgb_ddr5_5600_c36_2g_1x2_udimm": "physically_impossible_2gb_ddr5",
	// Motherboard 不存在 DDR4 版
	"evga_z690_classified_ddr4": "nonexistent_ddr4_variant",
	// PC Case 重复
	"be_quiet_be_quiet_dark_base_700": "duplicate_of_be_quiet_dark_base_700",
	// Cooler 重复 & 非散热器导热片
	"noctua_nh_c14s_2":      "duplicate_of_noctua_nh_c14s",
	"honeywell_ptm7950_pad": "thermal_interface_material_not_cooler",
	// Edge SoC 双 Schema 重复（保留 specs/benchmarks 更完整的标准行；注意 Ryzen Z2 Extreme 与 Ryzen AI Z2 Extreme 为 AMD 官方独立型号，绝不归档！）
	"ryzen_z1_extreme":   "duplicate_of_amd_ryzen_z1_extreme",
	"nvidia_tegra_t239":  "duplicate_of_nintendo_switch_2_tegra_t239",
	"snapdragon_sa8295p": "duplicate_of_sa8295p",
	// Phone SoC 明显抓取重复垃圾行 + 1-to-1 单料号重复别名
	"mt2715_mt2715":                                    "duplicate_of_mt2715",
	"mt8163_mt8163":                                    "duplicate_of_mt8163",
	"snapdragon_810_2":                                 "duplicate_of_snapdragon_810",
	"snapdragon_810_msm8994":                           "duplicate_of_snapdragon_810",
	"snapdragon_820_msm8996":                           "duplicate_of_snapdragon_820",
	"snapdragon_821_msm8996":                           "duplicate_of_snapdragon_821",
	"snapdragon_835_msm8998":                           "duplicate_of_snapdragon_835",
	"snapdragon_855_plus_sm8150p":                      "duplicate_of_snapdragon_855_plus",
	"snapdragon_8_plus_gen_1_sm8475":                   "duplicate_of_snapdragon_8_plus_gen_1",
	"snapdragon_6_gen_3_sm6475q":                       "duplicate_of_snapdragon_6_gen_3",
	"snapdragon_660_sda660":                            "duplicate_of_snapdragon_660",
	"snapdragon_410_msm8916":                           "duplicate_of_snapdragon_410",
	"snapdragon_s4_pro_and_s4_prime_msm8960t_msm8960t": "duplicate_of_snapdragon_s4_pro_and_s4_prime_msm8960t",
	// PSU 21 组后缀完全重复
	"aerocool_united_power_500w_w":                     "duplicate_psu_suffix",
	"aerocool_vx_plus_500w_n":                          "duplicate_psu_suffix",
	"aerocool_united_power_600w_w":                     "duplicate_psu_suffix",
	"gamdias_helios_m1_b_450w_b":                       "duplicate_psu_suffix",
	"montech_ap_450w_w":                                "duplicate_psu_suffix",
	"gamdias_helios_m1_b_550w_b":                       "duplicate_psu_suffix",
	"montech_ap_550w_w":                                "duplicate_psu_suffix",
	"montech_ap_650w_w":                                "duplicate_psu_suffix",
	"montech_ap_750w_w":                                "duplicate_psu_suffix",
	"thermaltake_smart_bx1_750w_b":                     "duplicate_psu_suffix",
	"msi_mag_a_bn_550w_b":                              "duplicate_psu_suffix",
	"apevia_prestige_standard_600w_g":                  "duplicate_psu_suffix",
	"apevia_galaxy_standard_650w_g":                    "duplicate_psu_suffix",
	"msi_mag_a_bn_650w_b":                              "duplicate_psu_suffix",
	"xilence_gaming_gold_xp_r12_750w_g":                "duplicate_psu_suffix",
	"apevia_prestige_standard_800w_g":                  "duplicate_psu_suffix",
	"gamdias_helios_p1_g_oem_si_600w_g":                "duplicate_psu_suffix",
	"apevia_galaxy_standard_850w_g":                    "duplicate_psu_suffix",
	"gamdias_helios_p1_g_oem_si_650w_g":                "duplicate_psu_suffix",
	"apevia_galaxy_standard_1000w_g":                   "duplicate_psu_suffix",
	"phanteks_amp_gh_platinum_v2_p_gh02_1200w_atx31_p": "duplicate_psu_suffix",
}

// AMD RDNA2/3 16 张物理显存带宽被 Infinity Cache 有效带宽污染的精确官方物理规格
type amdPhysicalVRAM struct {
	speedGbps float64
	bwGBs     float64
	tierScore float64
	realL2MB  float64
}

var amdRDNAFixes = map[string]amdPhysicalVRAM{
	"rx_6300_2g":      {16.0, 64.0, 22.0, 1.0},
	"rx_6400_4g":      {16.0, 128.0, 38.0, 1.0},
	"rx_6500_xt_4g":   {18.0, 144.0, 48.0, 1.0},
	"rx_6500_xt_8g":   {18.0, 144.0, 50.0, 1.0},
	"rx_6600_8g":      {14.0, 224.0, 82.0, 2.0},
	"rx_6600_xt_8g":   {16.0, 256.0, 96.0, 2.0},
	"rx_6700_10g":     {16.0, 320.0, 114.0, 3.0},
	"rx_6750_gre_10g": {16.0, 320.0, 118.0, 3.0},
	"rx_6700_xt_12g":  {16.0, 384.0, 132.0, 3.0},
	"rx_6750_xt_12g":  {18.0, 432.0, 142.0, 3.0},
	"rx_6800_16g":     {16.0, 512.0, 158.0, 4.0},
	"rx_6900_xt_16g":  {16.0, 512.0, 196.0, 4.0},
	"rx_7400_8g":      {16.0, 256.0, 74.0, 2.0},
	"rx_7600_8g":      {18.0, 288.0, 112.0, 2.0},
	"rx_7650_gre_8g":  {18.0, 288.0, 116.0, 2.0},
	"rx_7700_16g":     {18.0, 576.0, 168.0, 4.0},
}

// AMD RDNA2/3/4 其余将 L3 Infinity Cache 误写进 l2_cache_mb 的真实 L2 缓存 (MB)（含红队终审检出的 26 张桌面/移动/工作站 RDNA 卡）
var amdRealL2Map = map[string]float64{
	"rx_9070_xt_16g":       8.0,
	"rx_9070_16g":          8.0,
	"rx_9070_gre_12g":      6.0,
	"rx_9060_xt_16g":       4.0,
	"rx_9060_xt_8g":        4.0,
	"rx_9060_8g":           4.0,
	"rx_9050_4g":           2.0,
	"rx_9050_8g":           2.0,
	"rx_7900_xtx_24g":      6.0,
	"rx_7900_xt_20g":       5.0,
	"rx_7900_gre_16g":      4.0,
	"rx_7800_xt_16g":       4.0,
	"rx_7700_xt_12g":       3.0,
	"rx_7600_xt_16g":       2.0,
	"rx_6950_xt_16g":       4.0,
	"rx_6800_xt_16g":       4.0,
	"rx_6750_gre_12g":      3.0,
	"rx_6650_xt_8g":        2.0,
	"rx_6300m_2g":          1.0,
	"rx_6450m_4g":          1.0,
	"rx_6500m_4g":          1.0,
	"rx_6550m_4g":          1.0,
	"rx_6550s_4g":          1.0,
	"rx_6600s_4g":          2.0,
	"rx_6600m_8g":          2.0,
	"rx_6650m_8g":          2.0,
	"rx_6650m_xt_8g":       2.0,
	"rx_6700s_8g":          2.0,
	"rx_6800s_8g":          2.0,
	"rx_6700m_10g":         3.0,
	"rx_6800m_12g":         4.0,
	"rx_6850m_xt_12g":      4.0,
	"rx_7600s_8g":          2.0,
	"rx_7600m_8g":          2.0,
	"rx_7600m_xt_8g":       2.0,
	"rx_7700s_8g":          2.0,
	"rx_7800m_12g":         3.0,
	"rx_7900m_16g":         4.0,
	"radeon_pro_w7900_48g": 6.0,
}

// 7 张 2016-2019 老款 AMD GCN 移动显卡错链 NAVI31 芯片修复清单
var amdWrongNavi31Slugs = map[string]struct{}{
	"r7_m465_laptop_4g":    {},
	"r7_m465x_laptop_4g":   {},
	"r9_m470_laptop_4g":    {},
	"r9_m470x_laptop_4g":   {},
	"r9_m485x_laptop_8g":   {},
	"radeon_610_laptop_2g": {},
	"radeon_610_laptop_4g": {},
}

// 6 款现代工作站卡 + 22 款老款工作站卡精确视频输出接口修正（杜绝 Polaris/Vega/RDNA1-2/Alchemist 误标 DP 2.1）
var workstationDisplayFix = map[string]string{
	"rtx_6000_ada_48g":           "4× DisplayPort 1.4a",
	"rtx_pro_6000_blackwell_96g": "4× DisplayPort 2.1b (UHBR20)",
	"rtx_a6000_48g":              "4× DisplayPort 1.4a",
	"rtx_a5000_24g":              "4× DisplayPort 1.4a",
	"rtx_a4000_16g":              "4× DisplayPort 1.4a",
	"radeon_pro_w7900_48g":       "3× DisplayPort 2.1 + 1× Enhanced Mini-DP 2.1",
	"radeon_pro_wx_2100_2g":      "1× DisplayPort 1.4 + 2× Mini-DisplayPort 1.4",
	"radeon_pro_wx_3100_4g":      "1× DisplayPort 1.4 + 2× Mini-DisplayPort 1.4",
	"radeon_pro_wx_3200_4g":      "4× Mini-DisplayPort 1.4",
	"radeon_pro_wx_4100_4g":      "4× Mini-DisplayPort 1.4",
	"radeon_pro_wx_5100_8g":      "4× DisplayPort 1.4",
	"radeon_pro_wx_7100_8g":      "4× DisplayPort 1.4",
	"radeon_pro_wx_8200_8g":      "4× Mini-DisplayPort 1.4",
	"radeon_pro_wx_9100_16g":     "6× Mini-DisplayPort 1.4",
	"radeon_pro_vega_ii_32g":     "4× Thunderbolt 3 + 1× HDMI 2.0",
	"radeon_pro_5300_4g":         "DisplayPort 1.4 (Apple Mac Pro MPX)",
	"radeon_pro_5500_xt_8g":      "DisplayPort 1.4 (Apple iMac)",
	"radeon_pro_5700_8g":         "DisplayPort 1.4 (Apple iMac)",
	"radeon_pro_5700_xt_16g":     "DisplayPort 1.4 (Apple iMac)",
	"radeon_pro_w5500_8g":        "4× DisplayPort 1.4",
	"radeon_pro_w5700_8g":        "5× Mini-DisplayPort 1.4 + 1× USB-C",
	"radeon_pro_w6300_2g":        "2× Mini-DisplayPort 1.4",
	"radeon_pro_w6400_4g":        "2× DisplayPort 1.4",
	"radeon_pro_w6600_8g":        "4× DisplayPort 1.4",
	"radeon_pro_w6800_32g":       "6× Mini-DisplayPort 1.4",
	"arc_pro_a40_6g":             "4× Mini-DisplayPort 2.0 (UHBR10)",
	"arc_pro_a50_6g":             "4× Mini-DisplayPort 2.0 (UHBR10)",
	"arc_pro_a60_12g":            "4× DisplayPort 2.0 (UHBR10)",
}

// 工作站卡评分双刻度倒挂校准（对齐 600W RTX PRO 6000=465 / RTX 6000 Ada=360 / W7900=280 / A6000=215）
var workstationTierFix = map[string]float64{
	"rtx_pro_6000_blackwell_max_q_workstation_edition_96g": 415.0,
	"rtx_pro_5000_blackwell_72g":                           385.0,
	"rtx_5880_ada_generation_48g":                          335.0,
	"radeon_pro_w7900_dual_slot_48g":                       278.0,
	"rtx_a5500_24g":                                        202.0,
}

func runHygieneAndBackfill(seeds []*loadedSeed, baseline map[string]sqlBaselineScalar) *hygieneStats {
	st := &hygieneStats{}

	// 预先索引全部 benchmark（按 productSlug，优先 default/single 场景）与全部 chip
	bmByProd := make(map[string][]ingcontract.SeedBenchmark)
	chipByCode := make(map[string]*ingcontract.SeedChip)
	for _, s := range seeds {
		for i := range s.bundle.Chips {
			c := &s.bundle.Chips[i]
			chipByCode[c.Code] = c
			cleanChip(c, st)
		}
		// 仅清理归档重复父产品上的冗余跑分，绝不按数值阈值删除活跃产品的真实不良实测（含 PSU peak_to_peak_12v >5% 实测）
		cleanBenchmarks := s.bundle.Benchmarks[:0]
		for _, bm := range s.bundle.Benchmarks {
			if _, isArch := archiveProductSlugs[bm.ProductSlug]; isArch {
				st.benchmarksCleanedCnt++
				continue
			}
			cleanBenchmarks = append(cleanBenchmarks, bm)
			if bm.VariantSlug == "" && bm.ProductSlug != "" {
				bmByProd[bm.ProductSlug] = append(bmByProd[bm.ProductSlug], bm)
			}
		}
		s.bundle.Benchmarks = cleanBenchmarks
	}

	// 清洗变体元数据 + 迁移滞留在 archived 重复父产品上的 2 个孤儿变体（支持跨包迁移至新父产品所属 seed）
	prodSeedOwner := make(map[string]*loadedSeed)
	for _, s := range seeds {
		for i := range s.bundle.Products {
			prodSeedOwner[s.bundle.Products[i].Slug] = s
		}
	}
	for _, s := range seeds {
		keptVars := make([]ingcontract.SeedVariant, 0, len(s.bundle.Variants))
		for i := range s.bundle.Variants {
			v := s.bundle.Variants[i]
			moved := false
			if v.Slug == "nvidia_tegra_t239_switch2_handheld" && v.ProductSlug == "nvidia_tegra_t239" {
				v.ProductSlug = "nintendo_switch_2_tegra_t239"
				st.variantsFixedCount++
				if targetSeed := prodSeedOwner[v.ProductSlug]; targetSeed != nil && targetSeed != s {
					targetSeed.bundle.Variants = append(targetSeed.bundle.Variants, v)
					moved = true
				}
			}
			if v.Slug == "be_quiet_be_quiet_dark_base_700_black" && v.ProductSlug == "be_quiet_be_quiet_dark_base_700" {
				v.ProductSlug = "be_quiet_dark_base_700"
				st.variantsFixedCount++
				if targetSeed := prodSeedOwner[v.ProductSlug]; targetSeed != nil && targetSeed != s {
					targetSeed.bundle.Variants = append(targetSeed.bundle.Variants, v)
					moved = true
				}
			}
			if v.Slug == "seagate_exos_x20_18tb_oem_clear_smart" && v.Kind != "mod" {
				v.Kind = "mod"
				st.variantsFixedCount++
			}
			if v.IsModded && (v.ModRiskLevel == "" || v.ModRiskLevel == "none") {
				v.ModRiskLevel = "low"
				st.variantsFixedCount++
			}
			if v.DeltaSpecs != nil {
				if nm, ok := v.DeltaSpecs["process_nm_override"]; ok {
					v.DeltaSpecs["process_nm"] = nm
					delete(v.DeltaSpecs, "process_nm_override")
					st.variantsFixedCount++
				}
				if tdp, ok := v.DeltaSpecs["tdp_watts_override"]; ok {
					v.DeltaSpecs["tdp_watts"] = tdp
					delete(v.DeltaSpecs, "tdp_watts_override")
					st.variantsFixedCount++
				}
				// 变体改写了 cpu_cluster 但未显式覆写 cores 时，精确推导并写入变体自身 cores（防止 7 核/5 核/6 核/4 核阉割版继承父 8 核）
				if cluster := canonical.String(v.DeltaSpecs, "cpu_cluster"); cluster != "" {
					if derived := canonical.DeriveSocCoreCount(cluster); derived > 0 {
						if cur := canonical.Int(v.DeltaSpecs, "cores"); cur != derived {
							v.DeltaSpecs["cores"] = derived
							st.variantsFixedCount++
						}
					}
				}
			}
			if !moved {
				keptVars = append(keptVars, v)
			}
		}
		s.bundle.Variants = keptVars
	}

	// 逐产品执行全 18 品类确定性清洗与零外网回填
	for _, s := range seeds {
		for i := range s.bundle.Products {
			p := &s.bundle.Products[i]
			if p.Specs == nil {
				p.Specs = map[string]any{}
			}
			if p.RawExtras == nil {
				p.RawExtras = map[string]any{}
			}
			normalizeLegacyPriceClearing(p)
			var chip *ingcontract.SeedChip
			if p.ChipCode != "" {
				chip = chipByCode[p.ChipCode]
			}

			// 0. 通用零宽字符与空白清洗
			cleanProductStrings(p, st)

			// 1. 软下线确认的重复 & 物理不可能条目（同时恢复曾被误归档的独立型号 amd_ryzen_z2_extreme）
			if p.Slug == "amd_ryzen_z2_extreme" && p.Status == "archived" {
				p.Status = "active"
				delete(p.RawExtras, "archive_reason")
			}
			if reason, drop := archiveProductSlugs[p.Slug]; drop {
				if p.Status != "archived" {
					p.Status = "archived"
					p.RawExtras["archive_reason"] = reason
					st.archivedCount++
				}
			}

			// 2. 明确错分类迁移（同步校验目标品类必填约束）
			applyCategoryMigrations(p, st)

			// 2.5 保护 SQL 策划基线（003_terax_seed_init.sql）已有的国行首发价与精选评分，防止自动美元汇率或公式分覆写
			var baseRow sqlBaselineScalar
			hasBase := false
			if baseline != nil {
				baseRow, hasBase = baseline[p.Slug]
			}
			isKnownOutlierGPU := p.Slug == "gtx_1660_ti_6g" || p.Slug == "radeon_pro_v340_16g"
			if _, ok := amdRDNAFixes[p.Slug]; ok {
				isKnownOutlierGPU = true
			}
			if _, ok := workstationTierFix[p.Slug]; ok {
				isKnownOutlierGPU = true
			}
			if hasBase && !isKnownOutlierGPU {
				if baseRow.MsrpCNY > 0 && !hasExplicitZeroField(p.RawExtras, "msrp_cny") &&
					(p.MsrpCNY <= 0 || canonical.String(p.RawExtras, "msrp_cny_source") == "msrp_usd_fx_7.25") {
					p.MsrpCNY = baseRow.MsrpCNY
					p.RawExtras["msrp_cny_source"] = "official_cny_baseline"
				}
				if baseRow.RefStreetCNY > 0 && !hasExplicitZeroField(p.RawExtras, "ref_street_cny") && p.RefStreetCNY <= 0 {
					p.RefStreetCNY = baseRow.RefStreetCNY
				}
				if baseRow.TierScore > 0 && !hasExplicitZeroField(p.RawExtras, "tier_score") && (p.TierScore <= 0 ||
					canonical.String(p.RawExtras, "tier_score_source") == "benchmark_calibrated" ||
					canonical.String(p.RawExtras, "tier_score_source") == "spec_calibrated") {
					p.TierScore = baseRow.TierScore
					p.RawExtras["tier_score_source"] = "curated_baseline"
				}
				if p.Slug == "asus_pg32ucdm_oled" && baseRow.TDPWatts > 0 && !hasExplicitZeroField(p.RawExtras, "tdp_watts") {
					p.TDPWatts = baseRow.TDPWatts
				}
			}

			// 3. 美元首发价 -> CNY 回填（已被明确清零毒价或显式清零 msrp_cny 的条目绝不回填；已有国行基线的不覆盖）
			if p.MsrpCNY <= 0 && !hasExplicitZeroField(p.RawExtras, "msrp_cny") {
				if usd := canonical.Float64(p.RawExtras, "msrp_usd"); usd > 0 && usd < 200000 {
					cny := math.Round((usd*7.25)/10.0) * 10.0
					if cny < 10 {
						cny = math.Round(usd * 7.25)
					}
					p.MsrpCNY = cny
					p.RawExtras["msrp_cny_source"] = "msrp_usd_fx_7.25"
					st.msrpUsdBackfilled++
				}
			}

			// 4. 分品类确定性清洗与内部回填
			switch p.Category {
			case "desktop_gpu", "laptop_gpu", "ai_gpu", "workstation_gpu":
				hygieneGPU(p, st)
			case "desktop_cpu", "laptop_cpu", "server_cpu":
				hygieneCPU(p, chip, bmByProd[p.Slug], st)
			case "phone_soc", "edge_soc":
				hygieneSoC(p, bmByProd[p.Slug], st)
			case "motherboard":
				hygieneMotherboard(p, st)
			case "ram":
				hygieneRAM(p, st)
			case "storage":
				hygieneStorage(p, st)
			case "monitor":
				hygieneMonitor(p, chip, st)
			case "psu":
				hygienePSU(p, st)
			case "pc_case":
				hygieneCase(p, st)
			case "cooler":
				hygieneCooler(p, st)
			case "device":
				hygieneDevice(p, st)
			}
		}
	}

	return st
}

func cleanChip(c *ingcontract.SeedChip, st *hygieneStats) {
	if c.BaseSpecs == nil {
		return
	}
	// 规范化 chip.base_spec_json 中的整数 pcie_gen (1..6 -> "PCIe X.0", 0 -> 删除)
	if rawGen, ok := c.BaseSpecs["pcie_gen"]; ok {
		if f, isNum := toFloat(rawGen); isNum {
			if f <= 0 {
				delete(c.BaseSpecs, "pcie_gen")
				st.cleanedTextCount++
			} else if f >= 1 && f <= 7 {
				c.BaseSpecs["pcie_gen"] = fmt.Sprintf("PCIe %d.0", int(math.Round(f)))
				st.cleanedTextCount++
			}
		}
	}
	for _, k := range []string{"pcie_lanes", "memory_channels", "l3_cache_mb"} {
		if v, ok := c.BaseSpecs[k]; ok {
			if f, isNum := toFloat(v); isNum && f == 0 {
				delete(c.BaseSpecs, k)
			}
		}
	}
	// 清理芯片层别名重复
	if v, ok := c.BaseSpecs["max_memory_channels"]; ok {
		if _, has := c.BaseSpecs["memory_channels"]; !has {
			c.BaseSpecs["memory_channels"] = v
		}
		delete(c.BaseSpecs, "max_memory_channels")
	}
	if v, ok := c.BaseSpecs["pcie_cpu_lanes"]; ok {
		if _, has := c.BaseSpecs["pcie_lanes"]; !has {
			c.BaseSpecs["pcie_lanes"] = v
		}
		delete(c.BaseSpecs, "pcie_cpu_lanes")
	}
	// 清理芯片原型中的空字符串与无意义占位符 ("", "None", "N/A")
	for k, v := range c.BaseSpecs {
		if s, ok := v.(string); ok {
			t := strings.TrimSpace(s)
			low := strings.ToLower(t)
			if t == "" || low == "n/a" || (low == "none" && k == "avx512_support") {
				delete(c.BaseSpecs, k)
				st.cleanedTextCount++
			}
		}
	}
	// 同步已重分类芯片的品类标签
	if strings.HasPrefix(strings.ToLower(c.Code), "rise_mp6") && c.Category == "phone_soc" {
		c.Category = "desktop_cpu"
	}
	if strings.HasPrefix(strings.ToLower(c.Code), "intel_atom_z") && c.Category == "edge_soc" {
		c.Category = "phone_soc"
	}
}

func cleanProductStrings(p *ingcontract.SeedProduct, st *hygieneStats) {
	cleanStr := func(s string) string {
		if !reZeroWidth.MatchString(s) {
			return s
		}
		st.cleanedTextCount++
		return strings.TrimSpace(reZeroWidth.ReplaceAllString(s, ""))
	}
	p.ModelName = cleanStr(p.ModelName)
	p.Brand = cleanStr(p.Brand)
	p.Series = cleanStr(p.Series)
	for k, v := range p.Specs {
		if s, ok := v.(string); ok {
			if reZeroWidth.MatchString(s) {
				s = cleanStr(s)
				p.Specs[k] = s
			}
			t := strings.TrimSpace(s)
			low := strings.ToLower(t)
			if t == "" || low == "unknown" || low == "n/a" {
				delete(p.Specs, k)
				st.cleanedTextCount++
			}
		}
	}
	// 品牌大小写与拼写统一
	switch p.Brand {
	case "anidees":
		p.Brand = "Anidees"
	case "RIOTORO":
		p.Brand = "Riotoro"
	case "Hynix":
		p.Brand = "SK Hynix"
	case "Toshiba/Kioxia":
		p.Brand = "Kioxia"
	}
}

func applyCategoryMigrations(p *ingcontract.SeedProduct, st *hygieneStats) {
	// 4 颗 1999 年 x86 Socket 7 桌面 CPU 从 phone_soc 迁回 desktop_cpu
	if p.Category == "phone_soc" && strings.HasPrefix(p.Slug, "rise_technology_mp6_") {
		p.Category = "desktop_cpu"
		if canonical.String(p.Specs, "socket") == "" {
			p.Specs["socket"] = "Socket 7"
		}
		if canonical.Int(p.Specs, "cores") <= 0 {
			p.Specs["cores"] = 1
		}
		st.recategorizedCount++
		return
	}
	// 33 颗 Intel Atom 手机 SoC 从 edge_soc 迁至 phone_soc
	if p.Category == "edge_soc" && p.Brand == "Intel" &&
		(strings.EqualFold(canonical.String(p.RawExtras, "target_device"), "smartphone") || strings.HasPrefix(p.Slug, "intel_atom_z")) {
		p.Category = "phone_soc"
		st.recategorizedCount++
		return
	}
	// Arc Pro A40 6GB 单槽工作站卡从 ai_gpu 迁回 workstation_gpu
	if p.Slug == "arc_pro_a40_6g" && p.Category == "ai_gpu" {
		p.Category = "workstation_gpu"
		st.recategorizedCount++
		return
	}
	// PowerVR PCX2 1997 游戏加速卡从 workstation_gpu 迁回 desktop_gpu
	if p.Slug == "powervr_pcx2_4m" && p.Category == "workstation_gpu" {
		p.Category = "desktop_gpu"
		st.recategorizedCount++
		return
	}
	// NEC SX-ACE 超算芯片从 laptop_cpu 迁至 server_cpu
	if p.Slug == "nec_sx_ace" && p.Category == "laptop_cpu" {
		p.Category = "server_cpu"
		st.recategorizedCount++
	}
}

func hygieneGPU(p *ingcontract.SeedProduct, st *hygieneStats) {
	preserveZeroTier := hasExplicitZeroField(p.RawExtras, "tier_score")
	// 1. 算力单位千倍/万倍爆炸修复
	if p.Slug == "gtx_1660_ti_6g" && canonical.Float64(p.Specs, "fp16_tflops") > 1000 {
		p.Specs["fp16_tflops"] = 10.874
		p.Specs["fp32_tflops"] = 5.437
		p.RawExtras["fp32_tflops"] = 5.437
		if !preserveZeroTier {
			p.TierScore = 68.0
		}
		st.gpuFixedCount++
	}
	if p.Slug == "radeon_pro_v340_16g" && canonical.Float64(p.Specs, "fp16_tflops") > 1000 {
		p.Specs["fp16_tflops"] = 43.0
		p.Specs["fp32_tflops"] = 21.5
		p.RawExtras["fp32_tflops"] = 21.5
		if !preserveZeroTier {
			p.TierScore = 92.0
		}
		st.gpuFixedCount++
	}
	// 2. 16 张 AMD RDNA2/3 Infinity Cache 带宽污染修正
	if fix, ok := amdRDNAFixes[p.Slug]; ok {
		if oldBW := canonical.Float64(p.Specs, "memory_bandwidth_gbs"); oldBW > fix.bwGBs+20 {
			p.Specs["effective_bandwidth_gbs"] = oldBW
			p.Specs["memory_bandwidth_gbs"] = fix.bwGBs
			p.Specs["vram_speed_gbps"] = fix.speedGbps
			if !preserveZeroTier {
				p.TierScore = fix.tierScore
			}
			if oldL2 := canonical.Float64(p.Specs, "l2_cache_mb"); oldL2 >= 8 {
				p.Specs["infinity_cache_mb"] = oldL2
				p.Specs["l2_cache_mb"] = fix.realL2MB
			}
			st.gpuFixedCount++
		}
	}
	// 3. 其余 AMD RDNA2/3/4 将 L3 Infinity Cache 写入 l2_cache_mb 拆分 + RDNA 1 删除误填 infinity_cache_mb
	if realL2, ok := amdRealL2Map[p.Slug]; ok {
		if oldL2 := canonical.Float64(p.Specs, "l2_cache_mb"); oldL2 >= 8 && math.Abs(oldL2-realL2) > 0.1 {
			if canonical.Float64(p.Specs, "infinity_cache_mb") <= 0 {
				p.Specs["infinity_cache_mb"] = oldL2
			}
			p.Specs["l2_cache_mb"] = realL2
			st.gpuFixedCount++
		}
	}
	if p.Slug == "rx_5600m_6g" || p.Slug == "rx_5700m_8g" {
		if _, has := p.Specs["infinity_cache_mb"]; has {
			delete(p.Specs, "infinity_cache_mb")
			st.gpuFixedCount++
		}
	}
	// 3.5 修复 7 张 2016-2019 老款 AMD GCN 移动显卡错链 NAVI31 (RDNA 3 / 5nm) 芯片外键
	if _, wrong := amdWrongNavi31Slugs[p.Slug]; wrong && p.ChipCode == "NAVI31" {
		p.ChipCode = ""
		if strings.HasPrefix(p.Slug, "radeon_610") {
			p.Specs["process_nm"] = "28nm"
			p.Specs["architecture"] = "GCN 1.0 (Banks)"
		} else {
			p.Specs["process_nm"] = "14nm"
			p.Specs["architecture"] = "GCN 4.0 (Polaris)"
		}
		st.gpuFixedCount++
	}
	// 4. 6 款工作站卡错继承消费级 HDMI 接口修正
	if disp, ok := workstationDisplayFix[p.Slug]; ok {
		if canonical.String(p.Specs, "display_outputs") != disp {
			p.Specs["display_outputs"] = disp
			st.gpuFixedCount++
		}
	}
	// 5. 工作站卡双刻度倒挂校准
	if tier, ok := workstationTierFix[p.Slug]; ok && p.TierScore != tier && !preserveZeroTier {
		p.TierScore = tier
		st.gpuFixedCount++
	}
	// 6. AI 数据中心 HBM/计算卡显式标注 ECC 显存
	if p.Category == "ai_gpu" {
		vt := strings.ToUpper(canonical.String(p.Specs, "vram_type"))
		if strings.Contains(vt, "HBM") || strings.Contains(strings.ToUpper(p.ModelName), "L40") || strings.Contains(strings.ToUpper(p.ModelName), "A100") || strings.Contains(strings.ToUpper(p.ModelName), "H100") || strings.Contains(strings.ToUpper(p.ModelName), "B200") {
			if _, has := p.Specs["ecc"]; !has {
				p.Specs["ecc"] = true
				st.gpuFixedCount++
			}
		}
	}
	// 7. 替换错挂图片：56 张非 Google AI 卡误挂 gpu_google_tpu.webp；19 张非 Intel 国产卡误挂 gpu_intel_arc_a380.webp
	if p.Category == "ai_gpu" && p.ImageKey == "products/gpu_google_tpu.webp" && !strings.EqualFold(p.Brand, "Google") {
		p.ImageKey = "products/gpu_datacenter_generic.webp"
		st.gpuFixedCount++
	}
	if p.Category == "desktop_gpu" && p.ImageKey == "products/gpu_intel_arc_a380.webp" && !strings.EqualFold(p.Brand, "Intel") {
		p.ImageKey = "products/gpu_reference_generic.webp"
		st.gpuFixedCount++
	}
}

func hygieneCPU(p *ingcontract.SeedProduct, chip *ingcontract.SeedChip, bms []ingcontract.SeedBenchmark, st *hygieneStats) {
	// 1. 修复 3 颗 AMD Opteron 基础频率 > 加速频率倒挂
	switch p.Slug {
	case "amd_opteron_4280":
		p.Specs["boost_clock_ghz"] = 3.5
		p.Specs["base_clock_ghz"] = 2.8
	case "amd_opteron_6344":
		p.Specs["boost_clock_ghz"] = 3.2
		p.Specs["base_clock_ghz"] = 2.6
	case "amd_opteron_6376":
		p.Specs["boost_clock_ghz"] = 3.2
		p.Specs["base_clock_ghz"] = 2.3
	}
	// 2. 修复 97 颗 2020+ 服务器 CPU 单核 L2 填成总 L2（核数 >= 16 且 l2_cache_mb <= 2 时乘以核数）
	if p.Category == "server_cpu" && p.ReleaseYear >= 2020 {
		cores := canonical.Int(p.Specs, "cores")
		l2 := canonical.Float64(p.RawExtras, "l2_cache_mb")
		if l2 <= 0 {
			l2 = canonical.Float64(p.Specs, "l2_cache_mb")
		}
		if cores >= 16 && l2 > 0 && l2 <= 2.0 {
			totalL2 := math.Round(l2*float64(cores)*10) / 10
			p.Specs["l2_cache_per_core_kb"] = math.Round(l2 * 1024)
			p.Specs["l2_cache_mb"] = totalL2
			p.RawExtras["l2_cache_mb"] = totalL2
			st.cpuL2Fixed++
		}
	}
	// 3. 规范化产品级整数 pcie_gen & 清除 0 值噪音
	if rawGen, ok := p.Specs["pcie_gen"]; ok {
		if f, isNum := toFloat(rawGen); isNum {
			if f <= 0 {
				delete(p.Specs, "pcie_gen")
			} else if f >= 1 && f <= 7 {
				p.Specs["pcie_gen"] = fmt.Sprintf("PCIe %d.0", int(math.Round(f)))
			}
		}
	}
	// 4. 基于单路 PassMark / CB24 / GB6 跑分回填 tier_score（尊重补丁显式清零）
	if p.TierScore <= 0 && len(bms) > 0 && !hasExplicitZeroField(p.RawExtras, "tier_score") {
		score := deriveCPUTierFromBenchmarks(bms)
		if score > 0 {
			p.TierScore = score
			p.RawExtras["tier_score_source"] = "benchmark_calibrated"
			st.cpuBackfilledTier++
		}
	}
	// 5. Intel 现代 K/KF/KS 自动标注 unlocked: true
	if p.Brand == "Intel" && p.ReleaseYear >= 2011 {
		upper := strings.ToUpper(p.ModelName)
		if strings.HasSuffix(upper, "K") || strings.HasSuffix(upper, "KF") || strings.HasSuffix(upper, "KS") || strings.HasSuffix(upper, "X") || strings.HasSuffix(upper, "XE") {
			if _, has := p.Specs["unlocked"]; !has {
				p.Specs["unlocked"] = true
			}
		}
	}
	_ = chip
}

func deriveCPUTierFromBenchmarks(bms []ingcontract.SeedBenchmark) float64 {
	var pmDefault, pmAny, pmDual, pmQuad, cb24Multi, cb23Multi, gb6Multi, blenderCPU float64
	for _, b := range bms {
		if b.Score <= 0 {
			continue
		}
		sc := strings.TrimSpace(b.Scenario)
		if strings.Contains(sc, "__") {
			// 仅还原完整场景与来源能够重现的历史工具键，保留业务场景中的 __。
			sc = normalizeBenchmarkScenario(b, bms).Scenario
			if suffix := strings.Index(sc, "__"); suffix >= 0 {
				base := sc[:suffix]
				switch strings.ToLower(base) {
				case "default", "single", "dual", "quad":
					if historicalBenchmarkScenario(sc, base, b.Source) {
						sc = base
					}
				}
			}
		}
		sc = strings.ToLower(sc)
		isSingleSocket := sc == "" || sc == "default" || sc == "single"
		switch b.Suite {
		case "passmark_cpu_mark":
			if isSingleSocket && b.Score > pmDefault {
				pmDefault = b.Score
			} else if strings.Contains(sc, "dual") && b.Score > pmDual {
				pmDual = b.Score
			} else if strings.Contains(sc, "quad") && b.Score > pmQuad {
				pmQuad = b.Score
			} else if b.Score > pmAny {
				pmAny = b.Score
			}
		case "cinebench_r24_multi", "cb24_multi":
			if b.Score > cb24Multi {
				cb24Multi = b.Score
			}
		case "cinebench_r23_multi", "cb23_multi":
			if b.Score > cb23Multi {
				cb23Multi = b.Score
			}
		case "geekbench6_multi", "geekbench_6_multi":
			if b.Score > gb6Multi {
				gb6Multi = b.Score
			}
		case "blender_opendata_cpu":
			if b.Score > blenderCPU {
				blenderCPU = b.Score
			}
		}
	}
	pm := pmDefault
	if pm <= 0 {
		pm = pmAny
	}
	if pm <= 0 && pmDual > 0 {
		pm = pmDual / 1.75
	}
	if pm <= 0 && pmQuad > 0 {
		pm = pmQuad / 3.2
	}
	if pm > 0 {
		return math.Round((pm/205.0)*10) / 10
	}
	if cb24Multi > 0 {
		return math.Round((cb24Multi*0.145)*10) / 10
	}
	if cb23Multi > 0 {
		return math.Round((cb23Multi*0.0085)*10) / 10
	}
	if gb6Multi > 0 {
		return math.Round((gb6Multi*0.0155)*10) / 10
	}
	if blenderCPU > 0 {
		return math.Round((blenderCPU*0.42)*10) / 10
	}
	return 0
}

func deriveSoCTierFromBenchmarks(bms []ingcontract.SeedBenchmark) float64 {
	var gb6Multi, gb6Single, wle, antutu, cb24Multi, pm float64
	for _, b := range bms {
		if b.Score <= 0 {
			continue
		}
		switch b.Suite {
		case "geekbench6_multi", "geekbench_6_multi":
			if b.Score > gb6Multi {
				gb6Multi = b.Score
			}
		case "geekbench6_single", "geekbench_6_single":
			if b.Score > gb6Single {
				gb6Single = b.Score
			}
		case "3dmark_wle":
			if b.Score > wle {
				wle = b.Score
			}
		case "antutu_v10":
			if b.Score > antutu {
				antutu = b.Score
			}
		case "cinebench_r24_multi", "cb24_multi":
			if b.Score > cb24Multi {
				cb24Multi = b.Score
			}
		case "passmark_cpu_mark":
			if b.Score > pm {
				pm = b.Score
			}
		}
	}
	if gb6Multi > 0 {
		return math.Round((gb6Multi*0.025)*10) / 10
	}
	if pm > 0 {
		return math.Round((pm/205.0)*10) / 10
	}
	if antutu > 0 {
		return math.Round((antutu/11500.0)*10) / 10
	}
	if wle > 0 {
		return math.Round((wle*0.036)*10) / 10
	}
	if cb24Multi > 0 {
		return math.Round((cb24Multi*0.20)*10) / 10
	}
	if gb6Single > 0 {
		return math.Round((gb6Single*0.06)*10) / 10
	}
	return 0
}

func hygieneSoC(p *ingcontract.SeedProduct, bms []ingcontract.SeedBenchmark, st *hygieneStats) {
	// 1. 清理 2 条维基 ? 占位符
	if p.Slug == "kompanioultra910" {
		if cl := canonical.String(p.Specs, "cpu_cluster"); strings.Contains(cl, "?GHz") {
			p.Specs["cpu_cluster"] = strings.ReplaceAll(cl, " @ ?GHz", "")
			st.cleanedTextCount++
		}
	}
	if p.Slug == "exynos_5_octa_5800" {
		if gm := canonical.String(p.Specs, "gpu_model"); strings.Contains(gm, "?") {
			p.Specs["gpu_model"] = "Mali-T628 MP6"
			st.cleanedTextCount++
		}
	}
	// 2. 修复 Exynos GPU FP32 小数位切列错位（如 "... 8 WGP) 7" + 0.025 -> 7.025 TFLOPS）
	if gm := canonical.String(p.Specs, "gpu_model"); gm != "" {
		if m := reExynosTail.FindStringSubmatch(gm); len(m) == 3 {
			fp32 := canonical.Float64(p.RawExtras, "gpu_fp32_tflops")
			if fp32 > 0 && fp32 < 1.0 {
				lead, _ := strconv.Atoi(m[2])
				fixed := math.Round((float64(lead)+fp32)*1000) / 1000
				p.Specs["gpu_model"] = strings.TrimSpace(m[1])
				p.Specs["fp32_tflops"] = fixed
				p.RawExtras["gpu_fp32_tflops"] = fixed
				st.socParsedExtras++
			}
		}
	}
	// 3. 持久化精确核数至 spec_json.cores（使用 L1 统一解析器，全量纠偏花括号双计与睿频子句误判）
	if cluster := canonical.String(p.Specs, "cpu_cluster"); cluster != "" {
		if n := canonical.DeriveSocCoreCount(cluster); n > 0 {
			cur := canonical.Int(p.Specs, "cores")
			if cur != n {
				p.Specs["cores"] = n
				st.socCoresBackfilled++
			}
		}
	}
	// 4. 从 isp_spec 提取最高录像规格回填 video_encode_max
	if canonical.String(p.Specs, "video_encode_max") == "" {
		if isp := canonical.String(p.RawExtras, "isp_spec"); isp != "" {
			if m := reVideoMax.FindString(isp); m != "" {
				p.Specs["video_encode_max"] = strings.TrimSpace(m)
				st.socParsedExtras++
			}
		}
	}
	// 5. 从 wifi_standard 拆分蓝牙版本与 USB 标准
	if wifi := canonical.String(p.Specs, "wifi_standard"); wifi != "" {
		if canonical.String(p.Specs, "bluetooth_version") == "" {
			if m := reBluetoothVer.FindStringSubmatch(wifi); len(m) == 2 {
				p.Specs["bluetooth_version"] = "Bluetooth " + m[1]
				st.socParsedExtras++
			}
		}
		if canonical.String(p.Specs, "usb_standard") == "" {
			if m := reUSBVer.FindString(wifi); m != "" {
				p.Specs["usb_standard"] = strings.TrimSpace(m)
				st.socParsedExtras++
			}
		}
	}
	// 6. 清除无意义 0 值占位 + 基于跑分补算缺失 tier_score + 多子型号高通 SKU 名称消歧
	for _, k := range []string{"npu_tops", "peak_power_w", "sustained_5w_score"} {
		if v, ok := p.Specs[k]; ok {
			if f, isNum := toFloat(v); isNum && f == 0 {
				delete(p.Specs, k)
			}
		}
	}
	if p.TierScore <= 0 && len(bms) > 0 && !hasExplicitZeroField(p.RawExtras, "tier_score") {
		if sc := deriveSoCTierFromBenchmarks(bms); sc > 0 {
			p.TierScore = sc
			p.RawExtras["tier_score_source"] = "benchmark_calibrated"
			st.socParsedExtras++
		}
	}
	if p.Brand == "Qualcomm" && (strings.HasPrefix(p.Slug, "snapdragon_x_") ||
		strings.HasPrefix(p.Slug, "snapdragon_x2_") ||
		strings.HasPrefix(p.Slug, "snapdragon_200_") ||
		strings.HasPrefix(p.Slug, "snapdragon_400_") ||
		strings.HasPrefix(p.Slug, "snapdragon_600_") ||
		strings.HasPrefix(p.Slug, "snapdragon_800_") ||
		strings.HasPrefix(p.Slug, "snapdragon_801_")) {
		if pn := strings.TrimSpace(canonical.String(p.Specs, "part_number")); pn != "" && !strings.Contains(strings.ToUpper(p.ModelName), strings.ToUpper(pn)) {
			p.ModelName = fmt.Sprintf("%s (%s)", p.ModelName, pn)
			st.cleanedTextCount++
		}
	}
}

func hygieneMotherboard(p *ingcontract.SeedProduct, st *hygieneStats) {
	// 1. 清理所有 max_memory_speed 错填容量串或容量后缀（如 "DDR4 (最大 64GB)" 或 "DDR5-8600+ OC (最大 256GB)"）
	if ms := strings.TrimSpace(canonical.String(p.Specs, "max_memory_speed")); ms != "" {
		if reMoboCapOnly.MatchString(ms) {
			delete(p.Specs, "max_memory_speed")
			st.moboFixedCount++
		} else if reMoboCapSuffix.MatchString(ms) {
			cleaned := strings.TrimSpace(reMoboCapSuffix.ReplaceAllString(ms, ""))
			if cleaned == "" || reMoboCapOnly.MatchString(cleaned) {
				delete(p.Specs, "max_memory_speed")
			} else {
				p.Specs["max_memory_speed"] = cleaned
				if canonical.Int(p.Specs, "max_memory_oc_mts") <= 0 {
					if m := reMoboSpeedNum.FindStringSubmatch(cleaned); len(m) == 2 {
						if mts, err := strconv.Atoi(m[1]); err == nil && mts >= 2133 && mts <= 14000 {
							p.Specs["max_memory_oc_mts"] = mts
						}
					}
				}
			}
			st.moboFixedCount++
		}
	}
	// 2. 修复 893 块老芯片组错标 PCIe 4.0 x4 -> PCIe 3.0 x4
	chipset := canonical.String(p.Specs, "chipset")
	if reOldChipset.MatchString(chipset) {
		if md := canonical.String(p.Specs, "m2_detail"); strings.Contains(md, "PCIe 4.0") {
			p.Specs["m2_detail"] = strings.ReplaceAll(md, "PCIe 4.0", "PCIe 3.0")
			st.moboFixedCount++
		}
	}
	// 3. 修正 7 张 2022+ 现代主板 0 槽/缺 max_memory_gb 采集错误
	switch p.Slug {
	case "asrock_b860_challenger_wifi", "asrock_b860_challenger_wifi_white":
		p.Specs["m2_slots"] = 3
		p.Specs["pcie_x16_slots"] = 2
		if canonical.Int(p.Specs, "max_memory_gb") <= 0 {
			p.Specs["max_memory_gb"] = 256
		}
		st.moboFixedCount++
	case "asus_z790_rog_maximus_hero_btf_ddr5":
		p.Specs["pcie_x16_slots"] = 2
		p.Specs["m2_slots"] = 5
		st.moboFixedCount++
	case "asus_z890_rog_maximus_hero_btf":
		p.Specs["pcie_x16_slots"] = 2
		p.Specs["m2_slots"] = 6
		st.moboFixedCount++
	case "colorful_cvn_b760m_frozen_wifi":
		if canonical.Int(p.Specs, "max_memory_gb") <= 0 {
			p.Specs["max_memory_gb"] = 192
		}
		st.moboFixedCount++
	}
	// 4. 清理停产老主板第三方天价毒价（2021年前消费板 > 5000 CNY）
	if p.ReleaseYear > 0 && p.ReleaseYear < 2021 && p.RefStreetCNY > 5000 && !strings.Contains(strings.ToUpper(p.Brand), "SUPERMICRO") {
		p.RefStreetCNY = 0
		p.MsrpCNY = 0
		markExplicitZero(p.RawExtras, "ref_street_cny")
		markExplicitZero(p.RawExtras, "msrp_cny")
		p.RawExtras["price_clear_reason"] = "discontinued_scalper_outlier"
		st.moboFixedCount++
	}
	// 5. 同名 DDR4/DDR5 主板模型名消歧
	for suffix, tag := range map[string]string{"_ddr4": " (DDR4)", "_ddr5": " (DDR5)"} {
		if strings.HasSuffix(p.Slug, suffix) &&
			(strings.HasPrefix(p.Slug, "asus_ex_b760m_v7_ii") ||
				strings.HasPrefix(p.Slug, "asus_pro_b760m_c_csm") ||
				strings.HasPrefix(p.Slug, "ecs_h110m_c3d") ||
				strings.HasPrefix(p.Slug, "gigabyte_ga_z170_hd3")) &&
			!strings.Contains(strings.ToUpper(p.ModelName), "DDR") {
			p.ModelName += tag
			st.moboFixedCount++
		}
	}
	// 6. 重算死锁在 95.00 的主板天梯分（先判 10G、再判独立 5G、再判 2.5G，修复 2.5G 误命中 5G 多加 4 分问题）
	calcMoboScore := func(buggy5G bool) float64 {
		score := 72.0
		mt := strings.ToUpper(canonical.String(p.Specs, "memory_type"))
		if strings.Contains(mt, "DDR5") {
			score += 38.0
		} else if strings.Contains(mt, "DDR4") {
			score += 20.0
		} else if strings.Contains(mt, "DDR3") {
			score += 6.0
		}
		m2 := canonical.Int(p.Specs, "m2_slots")
		if m2 > 6 {
			m2 = 6
		}
		score += float64(m2) * 5.5
		if x16 := canonical.Int(p.Specs, "pcie_x16_slots"); x16 >= 2 {
			score += 6.0
		}
		lan := strings.ToUpper(canonical.String(p.Specs, "lan_wifi"))
		if reLan10G.MatchString(lan) {
			score += 18.0
		} else if (!buggy5G && reLan5G.MatchString(lan)) || (buggy5G && strings.Contains(lan, "5G")) {
			score += 12.0
		} else if reLan25G.MatchString(lan) {
			score += 8.0
		}
		if strings.Contains(lan, "WI-FI 7") {
			score += 10.0
		} else if strings.Contains(lan, "WI-FI 6") {
			score += 6.0
		}
		if strings.HasPrefix(strings.ToUpper(chipset), "Z") || strings.HasPrefix(strings.ToUpper(chipset), "X") {
			score += 14.0
		} else if strings.HasPrefix(strings.ToUpper(chipset), "B") {
			score += 6.0
		}
		return math.Round(score*10) / 10
	}
	lanStr := strings.ToUpper(canonical.String(p.Specs, "lan_wifi"))
	isCalibratedMobo := canonical.String(p.RawExtras, "tier_score_source") == "mobo_spec_calibrated"
	hitOld25GBug := !reLan10G.MatchString(lanStr) && !reLan5G.MatchString(lanStr) && reLan25G.MatchString(lanStr) &&
		math.Abs(p.TierScore-calcMoboScore(true)) < 0.01
	if !hasExplicitZeroField(p.RawExtras, "tier_score") && (math.Abs(p.TierScore-95.0) < 0.01 || isCalibratedMobo || hitOld25GBug) {
		fixed := calcMoboScore(false)
		if math.Abs(p.TierScore-fixed) > 0.01 {
			p.TierScore = fixed
			p.RawExtras["tier_score_source"] = "mobo_spec_calibrated"
			st.moboFixedCount++
		}
	}
}

func hygieneRAM(p *ingcontract.SeedProduct, st *hygieneStats) {
	// 1. 从 model_name 精准提取原厂料号 P/N（先剔除 DDRx-xxxx，严格匹配真实厂商料号前缀，零误报）
	if canonical.String(p.Specs, "part_number") == "" {
		cleaned := reRamStripSpeed.ReplaceAllString(p.ModelName, " ")
		if m := reRamPartNo.FindStringSubmatch(cleaned); len(m) == 2 {
			pn := strings.Trim(m[1], "-_/")
			digits := 0
			for _, r := range pn {
				if r >= '0' && r <= '9' {
					digits++
				}
			}
			if len(pn) >= 7 && digits >= 3 {
				p.Specs["part_number"] = strings.ToUpper(pn)
				st.ramPartExtracted++
			}
		}
	}
	// 2. 提取 RGB 标志
	if _, has := p.Specs["has_rgb"]; !has {
		upper := strings.ToUpper(p.ModelName)
		if strings.Contains(upper, "RGB") || strings.Contains(upper, "ARGB") {
			p.Specs["has_rgb"] = true
		}
	}
	// 3. 标记估算价来源透明度
	if p.RawExtras != nil {
		if avgUSD := canonical.Float64(p.RawExtras, "dataset_avg_usd"); avgUSD <= 0 && p.RefStreetCNY > 0 {
			if canonical.String(p.RawExtras, "price_source") == "" {
				p.RawExtras["price_source"] = "capacity_tier_estimated"
			}
		}
	}
}

func hygieneStorage(p *ingcontract.SeedProduct, st *hygieneStats) {
	ff := strings.ToLower(canonical.String(p.Specs, "form_factor"))
	iface := strings.ToUpper(canonical.String(p.Specs, "interface"))
	isHDD := strings.Contains(ff, "3.5") || canonical.Int(p.Specs, "rpm") > 0

	// 1. 修复 patriot_p300_2tb 错挂希捷机械硬盘图 & sabrent_rocket_2tb (Phison E12S) 颗粒/HMB 回归纠偏
	if p.Slug == "patriot_p300_2tb" && strings.Contains(p.ImageKey, "seagate_barracuda_hdd") {
		p.ImageKey = "products/crucial_p3_plus_m2.webp"
		st.storageFixedCount++
	}
	if p.Slug == "sabrent_rocket_2tb" {
		p.Specs["has_dram"] = true
		p.Specs["hmb_supported"] = false
		p.Specs["nand_manufacturer"] = "Kioxia"
		p.Specs["nand_layers"] = 64
		p.Specs["controller_channels"] = "8-Ch"
		st.storageFixedCount++
	}
	// 2. 清理 nand_type 中的 "N/A" 脏字
	if nt := canonical.String(p.Specs, "nand_type"); strings.Contains(nt, "N/A") {
		cleaned := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(nt, "N/A ", ""), " N/A", ""))
		if cleaned != "" && cleaned != "N/A" {
			p.Specs["nand_type"] = cleaned
			st.storageFixedCount++
		}
	}
	// 3. 机械盘解耦：将 CMR/SMR/HAMR 从 nand_type 迁至 recording_tech，清除误填 pcie_bandwidth_gbs，并合理重算天梯分避免压过 NVMe
	if isHDD {
		if nt := canonical.String(p.Specs, "nand_type"); nt != "" && canonical.String(p.Specs, "recording_tech") == "" {
			p.Specs["recording_tech"] = nt
			delete(p.Specs, "nand_type")
		}
		delete(p.Specs, "pcie_bandwidth_gbs")
		if p.TierScore > 110 {
			rpm := canonical.Float64(p.Specs, "rpm")
			capTB := canonical.Float64(p.Specs, "capacity_tb")
			seqR := canonical.Float64(p.Specs, "seq_read_mbs")
			score := 58.0
			if rpm >= 7200 {
				score += 12.0
			} else if rpm >= 5400 {
				score += 6.0
			}
			score += math.Min(18.0, capTB*0.6)
			score += math.Min(14.0, seqR/22.0)
			if strings.Contains(strings.ToUpper(canonical.String(p.Specs, "recording_tech")), "SMR") {
				score -= 10.0
			}
			p.TierScore = math.Round(score*10) / 10
			st.storageFixedCount++
		}
		return
	}
	// 4. SATA SSD 移除语义错误的 pcie_bandwidth_gbs
	if strings.Contains(iface, "SATA") {
		delete(p.Specs, "pcie_bandwidth_gbs")
	}
	// 5. 放开 PCIe 5.0 顶级盘 275.00 封顶截断（按顺读 + 4K IOPS 细分梯度）
	if p.TierScore >= 274.9 && p.TierScore <= 275.1 {
		seqR := canonical.Float64(p.Specs, "seq_read_mbs")
		iops := canonical.Float64(p.Specs, "random_4k_iops")
		if seqR > 10000 {
			p.TierScore = math.Round((260.0+(seqR-10000)/180.0+iops/150.0)*10) / 10
			st.storageFixedCount++
		}
	}
}

var curatedMonitorTierAnchors = map[string]float64{
	"hkc_g27h2_2k180":               138.0,
	"dell_ultrasharp_u2723qe":       172.0,
	"redmi_g_pro_27_miniled":        175.0,
	"benq_pd2725u_4k":               178.0,
	"titan_army_p275mv_miniled":     185.0,
	"ktc_m27p20_pro_miniled":        188.0,
	"apple_studio_display_5k":       205.0,
	"msi_mpg_271qrx_qdoled":         220.0,
	"samsung_odyssey_oled_g9_g95sc": 235.0,
	"asus_pg32ucdm_oled":            240.0,
	"lg_32gs95ue_woled":             242.0,
}

func hygieneMonitor(p *ingcontract.SeedProduct, chip *ingcontract.SeedChip, st *hygieneStats) {
	// 1. 清理 67 条 hdr_standard 里的 "SDR ..." 脏字符串
	if hs := canonical.String(p.Specs, "hdr_standard"); hs != "" {
		low := strings.ToLower(strings.TrimSpace(hs))
		if strings.HasPrefix(low, "sdr") || low == "none" || low == "no hdr" {
			delete(p.Specs, "hdr_standard")
			st.cleanedTextCount++
		}
	}
	// 2. 修复 7 台 spec.hdr_peak_nits=0 覆写 chip.base_spec.hdr_peak_nits 的问题
	if rawHDR, ok := p.Specs["hdr_peak_nits"]; ok {
		if f, isNum := toFloat(rawHDR); isNum && f == 0 {
			delete(p.Specs, "hdr_peak_nits")
		}
	}
	// 2.5 解除 PG32UCDM (2024 Gen3 DP1.4) 与新款 PG32UCDM3 (Tandem DP2.1a) 的错误别名与来源混绑
	if p.Slug == "asus_pg32ucdm_oled" {
		if len(p.Aliases) > 0 {
			kept := make([]string, 0, len(p.Aliases))
			for _, a := range p.Aliases {
				if strings.Contains(strings.ToUpper(a), "PG32UCDM3") {
					continue
				}
				kept = append(kept, a)
			}
			p.Aliases = kept
		}
		if urls, ok := p.RawExtras["source_urls"].([]any); ok {
			kept := make([]any, 0, len(urls))
			for _, u := range urls {
				if s, ok := u.(string); ok && strings.Contains(s, "5a2ab942-e4d2-45d6-b4b1-6db4af42321f") {
					continue
				}
				kept = append(kept, u)
			}
			p.RawExtras["source_urls"] = kept
		}
	}
	// 3. 保留 11 款精选锚点分，其余派生分在补采后允许重算刷新（尊重补丁显式清零）
	if hasExplicitZeroField(p.RawExtras, "tier_score") {
		return
	}
	if anchor, ok := curatedMonitorTierAnchors[p.Slug]; ok {
		p.TierScore = anchor
		return
	}
	if p.TierScore <= 0 || canonical.String(p.RawExtras, "tier_score_source") == "spec_calibrated" {
		score := computeMonitorTierScore(p, chip)
		if score > 0 && math.Abs(p.TierScore-score) > 0.01 {
			p.TierScore = score
			p.RawExtras["tier_score_source"] = "spec_calibrated"
			st.monitorBackfilled++
		}
	}
}

func computeMonitorTierScore(p *ingcontract.SeedProduct, chip *ingcontract.SeedChip) float64 {
	res := canonical.String(p.Specs, "resolution")
	if res == "" && chip != nil {
		res = canonical.String(chip.BaseSpecs, "resolution")
	}
	hz := canonical.Float64(p.Specs, "refresh_hz")
	if hz <= 0 && chip != nil {
		hz = canonical.Float64(chip.BaseSpecs, "refresh_hz")
	}
	panel := strings.ToUpper(canonical.String(p.Specs, "panel_type"))
	if panel == "" && chip != nil {
		panel = strings.ToUpper(canonical.String(chip.BaseSpecs, "panel_type"))
	}
	gtg := canonical.Float64(p.Specs, "response_time_ms")
	hdr := canonical.Float64(p.Specs, "hdr_peak_nits")
	zones := canonical.Float64(p.Specs, "dimming_zones")

	// 分辨率基础分
	resScore := 55.0
	if m := reResWH.FindStringSubmatch(res); len(m) == 3 {
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		px := w * h
		switch {
		case px >= 14_000_000: // 5K / 6K / Dual-4K
			resScore = 108.0
		case px >= 8_000_000: // 4K UHD
			resScore = 96.0
		case px >= 4_900_000: // 3440x1440 / 3840x1600
			resScore = 88.0
		case px >= 3_600_000: // 2K QHD
			resScore = 78.0
		case px >= 2_000_000: // 1080p FHD
			resScore = 62.0
		default:
			resScore = 44.0
		}
	}

	// 刷新率加分（对数平滑，60Hz -> +8, 144Hz -> +28, 240Hz -> +44, 360Hz -> +56, 480Hz -> +64）
	hzScore := 0.0
	if hz > 0 {
		hzScore = math.Min(68.0, math.Max(0, math.Log2(hz/45.0)*19.5))
	}

	// 面板与背光梯队加分
	panelScore := 12.0
	switch {
	case strings.Contains(panel, "OLED"):
		panelScore = 62.0
	case strings.Contains(panel, "MINI") || zones >= 384:
		panelScore = 46.0
	case strings.Contains(panel, "FAST IPS") || strings.Contains(panel, "NANO IPS") || strings.Contains(panel, "IPS"):
		panelScore = 24.0
	case strings.Contains(panel, "VA"):
		panelScore = 18.0
	case strings.Contains(panel, "TN"):
		panelScore = 12.0
	case strings.Contains(panel, "CRT"):
		panelScore = 14.0
	}

	// 亮度 / HDR / 响应时间细调
	bonus := 0.0
	if hdr >= 1000 {
		bonus += 14.0
	} else if hdr >= 600 {
		bonus += 9.0
	} else if hdr >= 400 {
		bonus += 4.0
	}
	if zones >= 1000 {
		bonus += 10.0
	} else if zones >= 384 {
		bonus += 6.0
	}
	if gtg > 0 && gtg <= 0.1 {
		bonus += 10.0
	} else if gtg > 0 && gtg <= 1.0 {
		bonus += 6.0
	} else if gtg > 0 && gtg <= 4.0 {
		bonus += 2.0
	}

	total := resScore + hzScore + panelScore + bonus
	if total > 248 {
		total = 248
	}
	return math.Round(total*10) / 10
}

func hygienePSU(p *ingcontract.SeedProduct, st *hygieneStats) {
	// 清理 373 款 >=650W 主流电源误填 pcie_8pin_count=0 的采集失败脏值
	watts := canonical.Float64(p.Specs, "rated_watts")
	if watts >= 650 {
		if raw, ok := p.Specs["pcie_8pin_count"]; ok {
			if f, isNum := toFloat(raw); isNum && f == 0 {
				delete(p.Specs, "pcie_8pin_count")
				st.psuFixedCount++
			}
		}
	}
}

func hygieneCase(p *ingcontract.SeedProduct, st *hygieneStats) {
	// 1. 修正所有 volume_liters > 20.5L 错标为 SFF (<20L) 的机箱（同步清理 form_factor 与 tags 残留）
	vol := canonical.Float64(p.Specs, "volume_liters")
	ff := canonical.String(p.Specs, "form_factor")
	if vol > 20.5 {
		if strings.Contains(strings.ToUpper(ff), "SFF") {
			if vol >= 40 {
				p.Specs["form_factor"] = "Mid Tower"
			} else {
				p.Specs["form_factor"] = "Compact Tower (M-ATX/ITX)"
			}
			st.caseFixedCount++
		}
		if len(p.Tags) > 0 {
			kept := p.Tags[:0]
			changed := false
			for _, t := range p.Tags {
				if strings.Contains(strings.ToUpper(t), "SFF") && strings.Contains(t, "<20L") {
					changed = true
					continue
				}
				kept = append(kept, t)
			}
			if changed {
				p.Tags = kept
				st.caseFixedCount++
			}
		}
	}
	// 1.5 修复 fractal_design_node_202_htpc 真实官方 SFX/限高规格并清除错误估算标记
	if p.Slug == "fractal_design_node_202_htpc" {
		p.Specs["psu_support"] = "SFX / SFX-L"
		p.Specs["max_psu_length_mm"] = 130
		p.Specs["max_cooler_height_mm"] = 56
		clearEstimatedList(p.RawExtras, []string{"psu_support", "max_psu_length_mm", "max_cooler_height_mm"})
		clearEstimatedList(p.Specs, []string{"psu_support", "max_psu_length_mm", "max_cooler_height_mm"})
		st.caseFixedCount++
	}
	// 2. 修正超薄 Slim/HTPC 机箱被算法误估 155mm 塔式风冷限高
	upper := strings.ToUpper(p.ModelName)
	if (strings.Contains(upper, "SLIM") || strings.Contains(upper, "HTPC") || (vol > 0 && vol <= 12)) && canonical.Float64(p.Specs, "max_cooler_height_mm") >= 150 {
		if strings.Contains(strings.ToLower(fmt.Sprint(p.RawExtras["estimated_fields"])), "max_cooler_height_mm") {
			p.Specs["max_cooler_height_mm"] = 75
			st.caseFixedCount++
		}
	}
}

func hygieneCooler(p *ingcontract.SeedProduct, st *hygieneStats) {
	// 1. 修正 8 款水冷误将冷头/机架尺寸写入 radiator_thickness_mm (>= 50mm)
	if rt := canonical.Float64(p.Specs, "radiator_thickness_mm"); rt >= 50 {
		if strings.HasPrefix(p.Slug, "asus_rog_ryujin_iii_") {
			p.Specs["radiator_thickness_mm"] = 30
		} else {
			p.Specs["radiator_thickness_mm"] = 27
		}
		st.coolerFixedCount++
	}
	// 2. 修正 be_quiet_pure_loop_2 误把水泵 5500 RPM 填入风扇转速
	if p.Slug == "be_quiet_pure_loop_2" && canonical.Float64(p.Specs, "fan_rpm_max") >= 5000 {
		p.Specs["pump_rpm_max"] = 5500
		p.Specs["fan_rpm_max"] = 1600
		st.coolerFixedCount++
	}
	// 3. 消歧同型号不同冷排尺寸的 AIO 重名（含 nzxt_kraken_plus_rgb_white_2025*）
	if strings.HasPrefix(p.Slug, "arctic_liquid_freezer_iii_pro_black") ||
		strings.HasPrefix(p.Slug, "nzxt_kraken_plus_rgb_black_2025") ||
		strings.HasPrefix(p.Slug, "nzxt_kraken_plus_rgb_white_2025") ||
		strings.HasPrefix(p.Slug, "montech_hyperflow_silent_aio_white") {
		if rad := canonical.Int(p.Specs, "radiator_mm"); rad > 0 && !reSize240_360.MatchString(p.ModelName) {
			p.ModelName = fmt.Sprintf("%s %d", p.ModelName, rad)
			st.coolerFixedCount++
		}
	}
}

func hygieneDevice(p *ingcontract.SeedProduct, st *hygieneStats) {
	// 1. 为 29 款 PC 掌机从 ports 文本提取 M.2 槽位结构化字段
	if canonical.String(p.Specs, "m2_slots") == "" {
		ports := canonical.String(p.Specs, "ports")
		if strings.Contains(strings.ToUpper(ports), "M.2 2280") {
			p.Specs["m2_slots"] = "1× M.2 2280 NVMe"
			st.deviceBackfilled++
		} else if strings.Contains(strings.ToUpper(ports), "M.2 2230") {
			p.Specs["m2_slots"] = "1× M.2 2230 NVMe"
			st.deviceBackfilled++
		}
	}
	// 2. 回填缺失的整机操作系统生态 os
	if canonical.String(p.Specs, "os") == "" {
		brand := strings.ToLower(p.Brand)
		name := strings.ToLower(p.ModelName)
		dt := strings.ToLower(canonical.String(p.Specs, "device_type"))
		switch {
		case brand == "apple":
			p.Specs["os"] = "macOS"
			st.deviceBackfilled++
		case strings.Contains(name, "steam deck"):
			p.Specs["os"] = "SteamOS (Linux)"
			st.deviceBackfilled++
		case strings.Contains(name, "playstation") || strings.Contains(name, "ps5") || strings.Contains(name, "ps4"):
			p.Specs["os"] = "PlayStation OS"
			st.deviceBackfilled++
		case strings.Contains(name, "xbox"):
			p.Specs["os"] = "Xbox OS"
			st.deviceBackfilled++
		case strings.Contains(name, "switch"):
			p.Specs["os"] = "Nintendo Horizon OS"
			st.deviceBackfilled++
		case strings.Contains(name, "dgx") || strings.Contains(name, "jetson"):
			p.Specs["os"] = "Ubuntu / NVIDIA DGX OS"
			st.deviceBackfilled++
		case strings.Contains(dt, "笔记本") || strings.Contains(dt, "mini pc") || strings.Contains(dt, "掌机") || strings.Contains(dt, "工作站"):
			p.Specs["os"] = "Windows 11 / Linux"
			st.deviceBackfilled++
		}
	}
}

// normalizeLegacyPriceClearing 将旧版双价格清理标记转成逐字段标记。
// 已有价格字段声明时以声明为准，避免旧补丁遗留的宽泛标记扩大清理范围。
func normalizeLegacyPriceClearing(p *ingcontract.SeedProduct) {
	cleared, _ := p.RawExtras["price_cleared"].(bool)
	if !cleared {
		return
	}
	if !hasExplicitZeroField(p.RawExtras, "msrp_cny") && !hasExplicitZeroField(p.RawExtras, "ref_street_cny") {
		if p.MsrpCNY == 0 {
			markExplicitZero(p.RawExtras, "msrp_cny")
		}
		if p.RefStreetCNY == 0 {
			markExplicitZero(p.RawExtras, "ref_street_cny")
		}
	}
	delete(p.RawExtras, "price_cleared")
}

func hasExplicitZeroField(raw map[string]any, col string) bool {
	if raw == nil || col == "" {
		return false
	}
	switch cur := raw["explicit_zero_fields"].(type) {
	case []string:
		for _, item := range cur {
			if item == col {
				return true
			}
		}
	case []any:
		for _, item := range cur {
			if s, ok := item.(string); ok && s == col {
				return true
			}
		}
	}
	return false
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}
