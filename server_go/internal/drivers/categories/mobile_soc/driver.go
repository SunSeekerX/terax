package mobile_soc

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

func socFields() []contract.FieldMeta {
	return []contract.FieldMeta{
		{Key: "process_nm", Label: "制程工艺", ValueType: "string", Highlight: true},
		{Key: "foundry", Label: "晶圆代工厂", ValueType: "string"},
		{Key: "cores", Label: "CPU 核心数", ValueType: "number", Highlight: true},
		{Key: "cpu_cluster", Label: "CPU 丛集架构", ValueType: "string", Highlight: true},
		{Key: "gpu_model", Label: "GPU 核心", ValueType: "string", Highlight: true},
		{Key: "gpu_cores", Label: "GPU 单元数", ValueType: "number"},
		{Key: "gpu_clock_mhz", Label: "GPU 频率", Unit: "MHz", ValueType: "number"},
		{Key: "l2_cache_mb", Label: "L2 缓存", Unit: "MB", ValueType: "number"},
		{Key: "l3_cache_mb", Label: "L3 缓存", Unit: "MB", ValueType: "number"},
		{Key: "slc_cache_mb", Label: "系统级缓存 (SLC)", Unit: "MB", ValueType: "number"},
		{Key: "npu_tops", Label: "NPU 端侧 AI", Unit: "TOPS", ValueType: "number", Highlight: true},
		{Key: "memory_spec", Label: "支持内存", ValueType: "string"},
		{Key: "memory_bandwidth_gbs", Label: "内存带宽", Unit: "GB/s", ValueType: "number"},
		{Key: "peak_power_w", Label: "峰值功耗", Unit: "W", ValueType: "number"},
		{Key: "sustained_5w_score", Label: "5W 稳态能效分", ValueType: "number", Highlight: true},
		{Key: "video_encode_max", Label: "最高录像规格", ValueType: "string"},
		{Key: "wifi_standard", Label: "Wi-Fi 规格", ValueType: "string"},
		{Key: "bluetooth_version", Label: "蓝牙版本", ValueType: "string"},
		{Key: "usb_standard", Label: "USB 接口", ValueType: "string"},
		{Key: "hardware_raytracing", Label: "硬件光追", ValueType: "bool"},
		{Key: "av1_decode", Label: "AV1 硬件解码", ValueType: "bool"},
	}
}

func init() {
	fields := socFields()
	metrics := contract.RankingMetrics(
		contract.MetricMeta{Key: "npu_tops", Label: "NPU 算力", Unit: "TOPS"},
		contract.MetricMeta{Key: "sustained_5w_score", Label: "5W 稳态能效分"},
		contract.MetricMeta{Key: "efficiency_ratio", Label: "能效比", Unit: "分/W"},
	)
	for _, meta := range []contract.CategoryMeta{
		{Key: "phone_soc", Label: "手机 SoC", Group: "compute", Icon: "smartphone", Order: 30, Fields: fields, LeaderboardMetrics: metrics},
		{Key: "edge_soc", Label: "掌机 / 边缘 SoC", Group: "compute", Icon: "chip", Order: 32, Fields: fields, LeaderboardMetrics: metrics},
	} {
		contract.Register(Driver{meta: meta})
	}
}

func (d Driver) Meta() contract.CategoryMeta {
	return d.meta
}

func (Driver) ValidateSpec(spec map[string]any) error {
	if canonical.String(spec, "cpu_cluster") == "" && canonical.Int(spec, "cores") <= 0 {
		return fmt.Errorf("mobile_soc spec requires cpu_cluster or positive cores")
	}
	return nil
}

func (Driver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	npu := canonical.Float64(item.Specs, "npu_tops")
	s5w := canonical.Float64(item.Specs, "sustained_5w_score")
	peak := canonical.Float64(item.Specs, "peak_power_w")
	m := map[string]float64{"npu_tops": npu, "sustained_5w_score": s5w}
	if peak > 0 && item.TierScore > 0 {
		m["efficiency_ratio"] = math.Round((item.TierScore/peak)*100) / 100
	}
	return m
}
