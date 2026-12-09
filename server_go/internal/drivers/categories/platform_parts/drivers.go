package platform_parts

import (
	"fmt"

	"terax_server/internal/core/canonical"
	corecontract "terax_server/internal/core/contract"
	"terax_server/internal/drivers/categories/contract"
)

// 本包内按单一文件/清晰结构注册主板、内存、存储、电源、散热、机箱、显示器、整机、扩展配件 9 大品类驱动。
// 后续任一品类膨胀时可随时拆为独立同名子包，对外 Category Key 与注册契约零变化。
func init() {
	contract.Register(MotherboardDriver{})
	contract.Register(RAMDriver{})
	contract.Register(StorageDriver{})
	contract.Register(PSUDriver{})
	contract.Register(CoolerDriver{})
	contract.Register(CaseDriver{})
	contract.Register(MonitorDriver{})
	contract.Register(DeviceDriver{})
	contract.Register(ExpansionDriver{})
}

type MotherboardDriver struct{}

func (MotherboardDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "motherboard", Label: "主板", Group: "platform", Icon: "motherboard", Order: 40,
		LeaderboardMetrics: contract.RankingMetrics(contract.MetricMeta{Key: "m2_slots", Label: "M.2 槽位", Unit: "个"}),
		Fields: []contract.FieldMeta{
			{Key: "socket", Label: "CPU 插槽", ValueType: "string", Highlight: true},
			{Key: "chipset", Label: "芯片组", ValueType: "string", Highlight: true},
			{Key: "form_factor", Label: "板型", ValueType: "string", Highlight: true},
			{Key: "memory_type", Label: "内存代数", ValueType: "string", Highlight: true},
			{Key: "memory_slots", Label: "内存槽数", ValueType: "number"},
			{Key: "max_memory_oc_mts", Label: "最高超频内存", Unit: "MT/s", ValueType: "number"},
			{Key: "vrm_vcore_phases", Label: "VRM 核心相数", ValueType: "string"},
			{Key: "vrm_drmos_amps", Label: "DrMOS 单相电流", Unit: "A", ValueType: "number"},
			{Key: "pcb_layers", Label: "PCB 层数", Unit: "层", ValueType: "number"},
			{Key: "pcie_bifurcation", Label: "多卡 PCIe 拆分", ValueType: "string", Highlight: true},
			{Key: "pcie_m2_sharing_notes", Label: "PCIe/M.2 通道共享", ValueType: "string"},
			{Key: "pcie_x16_slots", Label: "全长 PCIe 槽数", ValueType: "number"},
			{Key: "m2_slots", Label: "M.2 槽位", ValueType: "number"},
			{Key: "lan_chip_model", Label: "有线网卡芯片", ValueType: "string"},
			{Key: "wifi_channel_width_mhz", Label: "Wi-Fi 频宽", Unit: "MHz", ValueType: "number"},
			{Key: "audio_codec_exact", Label: "板载声卡芯片", ValueType: "string"},
		},
	}
}
func (MotherboardDriver) ValidateSpec(spec map[string]any) error {
	if canonical.String(spec, "socket") == "" || canonical.String(spec, "memory_type") == "" {
		return fmt.Errorf("motherboard requires socket and memory_type")
	}
	return nil
}
func (MotherboardDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"m2_slots": canonical.Float64(item.Specs, "m2_slots")}
}

type RAMDriver struct{}

func (RAMDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "ram", Label: "内存", Group: "platform", Icon: "ram", Order: 50,
		LeaderboardMetrics: contract.RankingMetrics(
			contract.MetricMeta{Key: "capacity_gb", Label: "总容量", Unit: "GB"},
			contract.MetricMeta{Key: "speed_mts", Label: "标称速率", Unit: "MT/s"},
		),
		Fields: []contract.FieldMeta{
			{Key: "memory_type", Label: "内存代数", ValueType: "string", Highlight: true},
			{Key: "capacity_gb", Label: "总容量", Unit: "GB", ValueType: "number", Highlight: true},
			{Key: "sticks", Label: "套条根数", ValueType: "number"},
			{Key: "speed_mts", Label: "标称频率", Unit: "MT/s", ValueType: "number", Highlight: true},
			{Key: "cas_latency", Label: "主时序 CL", ValueType: "number"},
			{Key: "timings_primary", Label: "完整四维主时序", ValueType: "string"},
			{Key: "height_mm", Label: "马甲高度", Unit: "mm", ValueType: "number", Highlight: true},
			{Key: "vdd_v", Label: "工作电压 VDD", Unit: "V", ValueType: "number"},
			{Key: "die_vendor", Label: "颗粒型号", ValueType: "string", Highlight: true},
			{Key: "part_number", Label: "原厂料号 P/N", ValueType: "string"},
			{Key: "ecc", Label: "支持 ECC", ValueType: "bool"},
		},
	}
}
func (RAMDriver) ValidateSpec(spec map[string]any) error {
	if canonical.Float64(spec, "capacity_gb") <= 0 || canonical.String(spec, "memory_type") == "" {
		return fmt.Errorf("ram requires capacity_gb and memory_type")
	}
	return nil
}
func (RAMDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"capacity_gb": canonical.Float64(item.Specs, "capacity_gb"), "speed_mts": canonical.Float64(item.Specs, "speed_mts")}
}

type StorageDriver struct{}

func (StorageDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "storage", Label: "硬盘 / 存储", Group: "platform", Icon: "storage", Order: 60,
		LeaderboardMetrics: contract.RankingMetrics(
			contract.MetricMeta{Key: "capacity_tb", Label: "容量", Unit: "TB"},
			contract.MetricMeta{Key: "seq_read_mbs", Label: "顺序读取", Unit: "MB/s"},
		),
		Fields: []contract.FieldMeta{
			{Key: "interface", Label: "接口协议", ValueType: "string", Highlight: true},
			{Key: "capacity_tb", Label: "容量", Unit: "TB", ValueType: "number", Highlight: true},
			{Key: "nand_type", Label: "闪存颗粒", ValueType: "string", Highlight: true},
			{Key: "recording_tech", Label: "记录方式 (CMR/SMR)", ValueType: "string"},
			{Key: "controller", Label: "主控芯片", ValueType: "string"},
			{Key: "pcb_sidedness", Label: "单双面颗粒", ValueType: "string"},
			{Key: "has_dram", Label: "独立 DRAM 缓存", ValueType: "bool"},
			{Key: "dram_size_mb", Label: "DRAM 缓存容量", Unit: "MB", ValueType: "number"},
			{Key: "hmb_supported", Label: "HMB 主机内存缓冲", ValueType: "bool"},
			{Key: "seq_read_mbs", Label: "顺序读取", Unit: "MB/s", ValueType: "number", Highlight: true},
			{Key: "random_4k_q1t1_read_mbs", Label: "4K Q1T1 随机读", Unit: "MB/s", ValueType: "number"},
			{Key: "sustained_write_after_slc_mbs", Label: "缓外直写速度", Unit: "MB/s", ValueType: "number"},
			{Key: "random_4k_iops", Label: "4K 随机读", Unit: "K IOPS", ValueType: "number"},
			{Key: "tbw", Label: "耐久度 TBW", Unit: "TBW", ValueType: "number"},
			{Key: "warranty_years", Label: "质保年限", Unit: "年", ValueType: "number"},
			{Key: "backblaze_afr", Label: "Backblaze 年故障率", Unit: "%", ValueType: "number"},
		},
	}
}
func (StorageDriver) ValidateSpec(spec map[string]any) error {
	if canonical.Float64(spec, "capacity_tb") <= 0 {
		return fmt.Errorf("storage requires positive capacity_tb")
	}
	return nil
}
func (StorageDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"capacity_tb": canonical.Float64(item.Specs, "capacity_tb"), "seq_read_mbs": canonical.Float64(item.Specs, "seq_read_mbs")}
}

type PSUDriver struct{}

func (PSUDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "psu", Label: "电源 PSU", Group: "power_thermal", Icon: "bolt", Order: 70,
		LeaderboardMetrics: contract.RankingMetrics(contract.MetricMeta{Key: "rated_watts", Label: "额定功率", Unit: "W"}),
		Fields: []contract.FieldMeta{
			{Key: "rated_watts", Label: "额定功率", Unit: "W", ValueType: "number", Highlight: true},
			{Key: "atx_standard", Label: "ATX 规范", ValueType: "string", Highlight: true},
			{Key: "efficiency_rating", Label: "转换认证", ValueType: "string", Highlight: true},
			{Key: "cybenetics_eta", Label: "Cybenetics ETA 转换", ValueType: "string"},
			{Key: "cybenetics_lambda", Label: "Cybenetics Lambda 噪音", ValueType: "string"},
			{Key: "pplp_rating", Label: "PPLP 星级", ValueType: "string"},
			{Key: "rail_12v_amps", Label: "+12V 最大电流", Unit: "A", ValueType: "number"},
			{Key: "native_12v2x6_count", Label: "原生 12V-2x6 接口", ValueType: "number", Highlight: true},
			{Key: "pcie_8pin_count", Label: "PCIe 8-Pin 接口", ValueType: "number"},
			{Key: "eps_8pin_count", Label: "CPU 8-Pin 接口", ValueType: "number"},
			{Key: "primary_capacitor_tier", Label: "主电容等级", ValueType: "string"},
			{Key: "form_factor", Label: "电源规格", ValueType: "string"},
			{Key: "length_mm", Label: "机身长度", Unit: "mm", ValueType: "number"},
			{Key: "modular", Label: "模组类型", ValueType: "string"},
			{Key: "warranty_years", Label: "质保年限", Unit: "年", ValueType: "number"},
		},
	}
}
func (PSUDriver) ValidateSpec(spec map[string]any) error {
	if canonical.Float64(spec, "rated_watts") <= 0 {
		return fmt.Errorf("psu requires positive rated_watts")
	}
	return nil
}
func (PSUDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"rated_watts": canonical.Float64(item.Specs, "rated_watts")}
}

type CoolerDriver struct{}

func (CoolerDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "cooler", Label: "散热器 / 导热", Group: "power_thermal", Icon: "fan", Order: 80,
		LeaderboardMetrics: contract.RankingMetrics(contract.MetricMeta{Key: "max_tdp_watts", Label: "解热功耗", Unit: "W"}),
		Fields: []contract.FieldMeta{
			{Key: "cooler_type", Label: "散热形式", ValueType: "string", Highlight: true},
			{Key: "max_tdp_watts", Label: "解热功耗", Unit: "W", ValueType: "number", Highlight: true},
			{Key: "height_mm", Label: "风冷高度", Unit: "mm", ValueType: "number", Highlight: true},
			{Key: "ram_clearance_mm", Label: "内存避让高度", Unit: "mm", ValueType: "number", Highlight: true},
			{Key: "radiator_mm", Label: "冷排尺寸", Unit: "mm", ValueType: "number"},
			{Key: "total_rad_stack_mm", Label: "冷排+风扇总厚", Unit: "mm", ValueType: "number"},
			{Key: "fan_cfm_max", Label: "最大风量", Unit: "CFM", ValueType: "number"},
			{Key: "fan_static_pressure_mmh2o", Label: "最大静压", Unit: "mmH₂O", ValueType: "number"},
			{Key: "fan_bearing", Label: "风扇轴承", ValueType: "string"},
			{Key: "leak_warranty_covered", Label: "漏液赔付保障", ValueType: "bool"},
			{Key: "supported_sockets", Label: "兼容插槽", ValueType: "string_array"},
		},
	}
}
func (CoolerDriver) ValidateSpec(spec map[string]any) error { return nil }
func (CoolerDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"max_tdp_watts": canonical.Float64(item.Specs, "max_tdp_watts")}
}

type CaseDriver struct{}

func (CaseDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "pc_case", Label: "机箱 / 算力架", Group: "power_thermal", Icon: "box", Order: 90,
		LeaderboardMetrics: contract.RankingMetrics(contract.MetricMeta{Key: "max_gpu_length_mm", Label: "显卡限长", Unit: "mm"}),
		Fields: []contract.FieldMeta{
			{Key: "supported_mobo", Label: "支持板型", ValueType: "string_array", Highlight: true},
			{Key: "max_gpu_length_mm", Label: "显卡限长", Unit: "mm", ValueType: "number", Highlight: true},
			{Key: "max_gpu_thickness_slots", Label: "显卡限厚", Unit: "槽", ValueType: "number"},
			{Key: "max_cooler_height_mm", Label: "风冷限高", Unit: "mm", ValueType: "number", Highlight: true},
			{Key: "max_psu_length_mm", Label: "电源限长", Unit: "mm", ValueType: "number"},
			{Key: "radiator_top_mm", Label: "顶部冷排支持", Unit: "mm", ValueType: "number"},
			{Key: "radiator_front_mm", Label: "前置冷排支持", Unit: "mm", ValueType: "number"},
			{Key: "radiator_side_mm", Label: "侧面冷排支持", Unit: "mm", ValueType: "number"},
			{Key: "included_fans_count", Label: "标配风扇数", ValueType: "number"},
			{Key: "pcie_expansion_slots", Label: "PCIe 扩展槽位", ValueType: "number"},
		},
	}
}
func (CaseDriver) ValidateSpec(spec map[string]any) error { return nil }
func (CaseDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"max_gpu_length_mm": canonical.Float64(item.Specs, "max_gpu_length_mm")}
}

type MonitorDriver struct{}

func (MonitorDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "monitor", Label: "显示器", Group: "terminal", Icon: "monitor", Order: 100,
		LeaderboardMetrics: contract.RankingMetrics(contract.MetricMeta{Key: "refresh_hz", Label: "刷新率", Unit: "Hz"}),
		Fields: []contract.FieldMeta{
			{Key: "panel_type", Label: "面板类型", ValueType: "string", Highlight: true},
			{Key: "size_inch", Label: "尺寸", Unit: "寸", ValueType: "number"},
			{Key: "resolution", Label: "分辨率", ValueType: "string", Highlight: true},
			{Key: "refresh_hz", Label: "刷新率", Unit: "Hz", ValueType: "number", Highlight: true},
			{Key: "subpixel_layout", Label: "子像素排列", ValueType: "string"},
			{Key: "bit_depth", Label: "色深规格", ValueType: "string"},
			{Key: "dci_p3_pct", Label: "DCI-P3 色域", Unit: "%", ValueType: "number"},
			{Key: "sdr_brightness_nits", Label: "SDR 亮度", Unit: "nit", ValueType: "number"},
			{Key: "hdr_peak_nits", Label: "HDR 峰值亮度", Unit: "nit", ValueType: "number"},
			{Key: "static_contrast", Label: "静态对比度", ValueType: "string"},
			{Key: "usbc_pd_watts", Label: "USB-C 反向供电", Unit: "W", ValueType: "number"},
			{Key: "vesa_mount", Label: "VESA 壁挂孔距", ValueType: "string"},
			{Key: "ports", Label: "满血接口", ValueType: "string"},
		},
	}
}
func (MonitorDriver) ValidateSpec(spec map[string]any) error { return nil }
func (MonitorDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"refresh_hz": canonical.Float64(item.Specs, "refresh_hz")}
}

type DeviceDriver struct{}

func (DeviceDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "device", Label: "整机 / 统一内存工作站 / 掌机", Group: "terminal", Icon: "laptop", Order: 110,
		LeaderboardMetrics: contract.RankingMetrics(
			contract.MetricMeta{Key: "vram_gb", Label: "AI 可用显存", Unit: "GB"},
			contract.MetricMeta{Key: "memory_bandwidth_gbs", Label: "内存带宽", Unit: "GB/s"},
		),
		Fields: []contract.FieldMeta{
			{Key: "device_type", Label: "设备形态", ValueType: "string", Highlight: true},
			{Key: "unified_memory_gb", Label: "统一内存", Unit: "GB", ValueType: "number", Highlight: true},
			{Key: "vram_gb", Label: "AI 可用显存", Unit: "GB", ValueType: "number", Highlight: true},
			{Key: "memory_bandwidth_gbs", Label: "内存带宽", Unit: "GB/s", ValueType: "number", Highlight: true},
			{Key: "fp16_tflops", Label: "GPU FP16 算力", Unit: "TFLOPS", ValueType: "number"},
			{Key: "ram_upgradable", Label: "内存可升级", ValueType: "bool"},
			{Key: "m2_slots", Label: "M.2 扩展位", ValueType: "string"},
			{Key: "display_gamut_p3_pct", Label: "屏幕 DCI-P3 色域", Unit: "%", ValueType: "number"},
			{Key: "display_brightness_nits", Label: "屏幕亮度", Unit: "nit", ValueType: "number"},
			{Key: "charger_watts", Label: "充电器功率", Unit: "W", ValueType: "number"},
			{Key: "sustained_combined_w", Label: "双烤性能释放", Unit: "W", ValueType: "number"},
			{Key: "os", Label: "操作系统生态", ValueType: "string"},
			{Key: "soc_ref", Label: "搭载芯片", ValueType: "string"},
		},
	}
}
func (DeviceDriver) ValidateSpec(spec map[string]any) error { return nil }
func (DeviceDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"vram_gb": canonical.Float64(item.Specs, "vram_gb"), "memory_bandwidth_gbs": canonical.Float64(item.Specs, "memory_bandwidth_gbs")}
}

type ExpansionDriver struct{}

func (ExpansionDriver) Meta() contract.CategoryMeta {
	return contract.CategoryMeta{
		Key: "expansion", Label: "显卡坞 / 网卡 / 拆分扩展卡", Group: "terminal", Icon: "plug", Order: 120,
		LeaderboardMetrics: contract.RankingMetrics(contract.MetricMeta{Key: "bandwidth_gbps", Label: "有效带宽", Unit: "Gbps"}),
		Fields: []contract.FieldMeta{
			{Key: "expansion_type", Label: "扩展类型", ValueType: "string", Highlight: true},
			{Key: "bandwidth_gbps", Label: "有效带宽", Unit: "Gbps", ValueType: "number", Highlight: true},
			{Key: "interface", Label: "连接接口", ValueType: "string", Highlight: true},
			{Key: "pci_id", Label: "PCI 设备 ID", ValueType: "string"},
			{Key: "sriov_vf_count", Label: "SR-IOV VF 数量", ValueType: "number"},
			{Key: "it_mode_native", Label: "原生 IT 直通模式", ValueType: "bool"},
			{Key: "os_driver_compat", Label: "系统免驱矩阵", ValueType: "string"},
			{Key: "active_cooling_required", Label: "需主动散热", ValueType: "bool"},
			{Key: "pd_passthrough_w", Label: "反向 PD 供电", Unit: "W", ValueType: "number"},
		},
	}
}
func (ExpansionDriver) ValidateSpec(spec map[string]any) error { return nil }
func (ExpansionDriver) ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64 {
	return map[string]float64{"bandwidth_gbps": canonical.Float64(item.Specs, "bandwidth_gbps")}
}
