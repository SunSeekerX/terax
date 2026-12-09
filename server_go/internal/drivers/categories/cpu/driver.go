package cpu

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

func cpuFields() []contract.FieldMeta {
	return []contract.FieldMeta{
		{Key: "socket", Label: "插槽接口", ValueType: "string", Highlight: true},
		{Key: "cores", Label: "物理核心", ValueType: "number", Highlight: true},
		{Key: "threads", Label: "逻辑线程", ValueType: "number", Highlight: true},
		{Key: "l3_cache_mb", Label: "L3 三级缓存", Unit: "MB", ValueType: "number", Highlight: true},
		{Key: "l2_cache_mb", Label: "L2 二级缓存", Unit: "MB", ValueType: "number"},
		{Key: "l1_cache_kb", Label: "L1 一级缓存", Unit: "KB", ValueType: "number"},
		{Key: "has_3d_vcache", Label: "3D V-Cache", ValueType: "bool"},
		{Key: "base_clock_ghz", Label: "基础频率", Unit: "GHz", ValueType: "number"},
		{Key: "boost_clock_ghz", Label: "最高睿频", Unit: "GHz", ValueType: "number"},
		{Key: "all_core_boost_ghz", Label: "全核睿频", Unit: "GHz", ValueType: "number"},
		{Key: "e_core_base_ghz", Label: "能效核基频", Unit: "GHz", ValueType: "number"},
		{Key: "e_core_boost_ghz", Label: "能效核睿频", Unit: "GHz", ValueType: "number"},
		{Key: "ppt_limit_w", Label: "满载功耗墙 (PPT)", Unit: "W", ValueType: "number"},
		{Key: "tjmax_c", Label: "最高结温墙 (TjMax)", Unit: "°C", ValueType: "number"},
		{Key: "memory_type", Label: "支持内存", ValueType: "string"},
		{Key: "jedec_memory_mts", Label: "原生 JEDEC 内存速率", Unit: "MT/s", ValueType: "number"},
		{Key: "memory_channels", Label: "内存通道数", ValueType: "number"},
		{Key: "compatible_chipsets", Label: "兼容主板芯片组", ValueType: "string"},
		{Key: "pcie_gen", Label: "PCIe 版本", ValueType: "string"},
		{Key: "pcie_lanes", Label: "直连 PCIe 通道", ValueType: "number"},
		{Key: "igpu_model", Label: "核显型号", ValueType: "string"},
		{Key: "igpu_cores", Label: "核显单元数", ValueType: "number"},
		{Key: "igpu_clock_mhz", Label: "核显频率", Unit: "MHz", ValueType: "number"},
		{Key: "quicksync_422_10bit", Label: "核显 4:2:2 硬解", ValueType: "bool"},
		{Key: "isa_extensions", Label: "扩展指令集", ValueType: "string"},
		{Key: "unlocked", Label: "不锁倍频", ValueType: "bool"},
		{Key: "npu_tops", Label: "NPU 算力", Unit: "TOPS", ValueType: "number"},
		{Key: "foundry", Label: "晶圆代工厂", ValueType: "string"},
	}
}

func init() {
	fields := cpuFields()
	metrics := contract.RankingMetrics(
		contract.MetricMeta{Key: "cores", Label: "物理核心", Unit: "核"},
		contract.MetricMeta{Key: "l3_cache_mb", Label: "L3 三级缓存", Unit: "MB"},
		contract.MetricMeta{Key: "score_per_watt", Label: "每瓦评分", Unit: "分/W"},
	)
	for _, meta := range []contract.CategoryMeta{
		{Key: "desktop_cpu", Label: "桌面 CPU", Group: "compute", Icon: "cpu", Order: 20, Fields: fields, LeaderboardMetrics: metrics},
		{Key: "laptop_cpu", Label: "笔记本 CPU", Group: "compute", Icon: "laptop", Order: 22, Fields: fields, LeaderboardMetrics: metrics},
		{Key: "server_cpu", Label: "服务器 CPU", Group: "compute", Icon: "server", Order: 24, Fields: fields, LeaderboardMetrics: metrics},
	} {
		contract.Register(Driver{meta: meta})
	}
}

func (d Driver) Meta() contract.CategoryMeta {
	return d.meta
}

func (Driver) ValidateSpec(spec map[string]any) error {
	if canonical.Int(spec, "cores") <= 0 {
		return fmt.Errorf("cpu spec requires positive cores")
	}
	if canonical.String(spec, "socket") == "" {
		return fmt.Errorf("cpu spec requires socket")
	}
	return nil
}

func (Driver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	cores := canonical.Float64(item.Specs, "cores")
	l3 := canonical.Float64(item.Specs, "l3_cache_mb")
	m := map[string]float64{"cores": cores, "l3_cache_mb": l3}
	if item.TDPWatts > 0 && item.TierScore > 0 {
		m["score_per_watt"] = math.Round((item.TierScore/item.TDPWatts)*100) / 100
	}
	return m
}
