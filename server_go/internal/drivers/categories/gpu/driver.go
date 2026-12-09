package gpu

import (
	"fmt"
	"math"

	"terax_server/internal/core/canonical"
	corecontract "terax_server/internal/core/contract"
	"terax_server/internal/drivers/categories/contract"
)

type Driver struct {
	meta contract.CategoryMeta
}

func gpuFields() []contract.FieldMeta {
	return []contract.FieldMeta{
		{Key: "vram_gb", Label: "显存容量", Unit: "GB", ValueType: "number", Highlight: true},
		{Key: "vram_type", Label: "显存类型", ValueType: "string", Highlight: true},
		{Key: "memory_bandwidth_gbs", Label: "显存带宽", Unit: "GB/s", ValueType: "number", Highlight: true},
		{Key: "fp16_tflops", Label: "FP16 算力", Unit: "TFLOPS", ValueType: "number", Highlight: true},
		{Key: "fp8_tops", Label: "FP8 算力", Unit: "TOPS", ValueType: "number", Highlight: true},
		{Key: "fp4_tops", Label: "FP4 算力", Unit: "TOPS", ValueType: "number"},
		{Key: "int8_tops", Label: "INT8 推理算力", Unit: "TOPS", ValueType: "number"},
		{Key: "cuda_cores", Label: "核心 / 流处理器", ValueType: "number"},
		{Key: "sm_cu_count", Label: "SM / CU 计算单元", ValueType: "number"},
		{Key: "tensor_core_count", Label: "Tensor / 矩阵核数", ValueType: "number"},
		{Key: "rt_core_count", Label: "光追核心数", ValueType: "number"},
		{Key: "rop_count", Label: "光栅单元 (ROPs)", ValueType: "number"},
		{Key: "tmu_count", Label: "纹理单元 (TMUs)", ValueType: "number"},
		{Key: "game_clock_mhz", Label: "游戏频率", Unit: "MHz", ValueType: "number"},
		{Key: "l2_cache_mb", Label: "L2 二级缓存", Unit: "MB", ValueType: "number"},
		{Key: "infinity_cache_mb", Label: "Infinity Cache (L3)", Unit: "MB", ValueType: "number"},
		{Key: "compute_capability", Label: "计算能力/API", ValueType: "string"},
		{Key: "pcie_gen", Label: "PCIe 规格", ValueType: "string"},
		{Key: "nvlink_bandwidth_gbs", Label: "NVLink 互联带宽", Unit: "GB/s", ValueType: "number"},
		{Key: "mig_instances", Label: "MIG 实例切分", ValueType: "number"},
		{Key: "length_mm", Label: "卡长", Unit: "mm", ValueType: "number"},
		{Key: "width_mm", Label: "卡宽", Unit: "mm", ValueType: "number"},
		{Key: "thickness_mm", Label: "卡厚", Unit: "mm", ValueType: "number"},
		{Key: "slot_width", Label: "占槽厚度", Unit: "槽", ValueType: "number"},
		{Key: "recommended_psu_w", Label: "官方推荐电源", Unit: "W", ValueType: "number"},
		{Key: "dynamic_boost_w", Label: "Dynamic Boost 动态功耗", Unit: "W", ValueType: "number"},
		{Key: "power_connector", Label: "供电接口", ValueType: "string"},
		{Key: "display_outputs", Label: "视频输出接口", ValueType: "string"},
		{Key: "dp_uhbr_tier", Label: "DP 2.1 UHBR 档位", ValueType: "string"},
		{Key: "cooling_type", Label: "散热方式", ValueType: "string"},
		{Key: "nvenc_count", Label: "硬件编码器数", ValueType: "number"},
		{Key: "nvdec_count", Label: "硬件解码器数", ValueType: "number"},
		{Key: "decode_422_10bit", Label: "4:2:2 10bit 硬解", ValueType: "bool"},
		{Key: "encode_av1", Label: "AV1 硬编", ValueType: "bool"},
		{Key: "resizable_bar", Label: "Resizable BAR", ValueType: "bool"},
		{Key: "ecc", Label: "ECC 显存", ValueType: "bool"},
		{Key: "dlss_gen", Label: "超分/帧生成", ValueType: "string"},
		{Key: "foundry", Label: "晶圆代工厂", ValueType: "string"},
	}
}

func init() {
	fields := gpuFields()
	metrics := contract.RankingMetrics(
		contract.MetricMeta{Key: "vram_gb", Label: "显存容量", Unit: "GB"},
		contract.MetricMeta{Key: "memory_bandwidth_gbs", Label: "显存带宽", Unit: "GB/s"},
		contract.MetricMeta{Key: "fp16_tflops", Label: "FP16 算力", Unit: "TFLOPS"},
		contract.MetricMeta{Key: "vram_per_1k_cny", Label: "每千元显存", Unit: "GB/千元"},
		contract.MetricMeta{Key: "bw_per_1k_cny", Label: "每千元带宽", Unit: "GB/s/千元"},
		contract.MetricMeta{Key: "fp16_per_1k_cny", Label: "每千元 FP16 算力", Unit: "TFLOPS/千元"},
		contract.MetricMeta{Key: "fp16_per_100w", Label: "每百瓦 FP16 算力", Unit: "TFLOPS/100W"},
	)
	for _, meta := range []contract.CategoryMeta{
		{Key: "desktop_gpu", Label: "桌面显卡", Group: "gpu", Icon: "gpu", Order: 10, Fields: fields, LeaderboardMetrics: metrics},
		{Key: "laptop_gpu", Label: "笔记本显卡", Group: "gpu", Icon: "laptop", Order: 12, Fields: fields, LeaderboardMetrics: metrics},
		{Key: "ai_gpu", Label: "AI 计算卡", Group: "gpu", Icon: "sparkles", Order: 14, Fields: fields, LeaderboardMetrics: metrics},
		{Key: "workstation_gpu", Label: "专业工作站卡", Group: "gpu", Icon: "briefcase", Order: 16, Fields: fields, LeaderboardMetrics: metrics},
	} {
		contract.Register(Driver{meta: meta})
	}
}

func (d Driver) Meta() contract.CategoryMeta {
	return d.meta
}

func (Driver) ValidateSpec(spec map[string]any) error {
	if canonical.Float64(spec, "vram_gb") <= 0 {
		return fmt.Errorf("gpu spec requires positive vram_gb")
	}
	if canonical.Float64(spec, "memory_bandwidth_gbs") <= 0 {
		return fmt.Errorf("gpu spec requires positive memory_bandwidth_gbs")
	}
	return nil
}

func (Driver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	vram := canonical.Float64(item.Specs, "vram_gb")
	bw := canonical.Float64(item.Specs, "memory_bandwidth_gbs")
	fp16 := canonical.Float64(item.Specs, "fp16_tflops")
	price := item.RefStreetCNY
	if price <= 0 {
		price = item.MsrpCNY
	}
	m := map[string]float64{
		"vram_gb":              vram,
		"memory_bandwidth_gbs": bw,
		"fp16_tflops":          fp16,
	}
	if price > 0 {
		kPrice := price / 1000.0
		m["vram_per_1k_cny"] = round2(vram / kPrice)
		m["bw_per_1k_cny"] = round2(bw / kPrice)
		m["fp16_per_1k_cny"] = round2(fp16 / kPrice)
	}
	if item.TDPWatts > 0 && fp16 > 0 {
		m["fp16_per_100w"] = round2(fp16 / (item.TDPWatts / 100.0))
	}
	return m
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
