import 'package:flutter/material.dart';
import 'package:terax_kit/terax_kit.dart';
import 'models.dart';

enum TxTone { accent, cyan, purple, orange, success, warning, danger, neutral }

class SpecChip {
  const SpecChip(this.text, this.tone);
  final String text;
  final TxTone tone;
}

class SpecRowData {
  const SpecRowData({
    required this.key,
    required this.label,
    required this.value,
    required this.tone,
    this.isPill = false,
    this.isEstimated = false,
  });

  final String key;
  final String label;
  final String value;
  final TxTone tone;
  final bool isPill;
  final bool isEstimated;
}

class SpecGroupData {
  const SpecGroupData({
    required this.key,
    required this.label,
    required this.icon,
    required this.tone,
    required this.rows,
  });

  final String key;
  final String label;
  final IconData icon;
  final TxTone tone;
  final List<SpecRowData> rows;
}

class CategoryGroupScope {
  const CategoryGroupScope({
    required this.key,
    required this.label,
    required this.shortLabel,
    required this.members,
  });

  final String key;
  final String label;
  final String shortLabel;
  final List<String> members;
}

const Set<String> gpuCategorySet = {
  'desktop_gpu',
  'laptop_gpu',
  'ai_gpu',
  'workstation_gpu',
  'gpu',
};

const Set<String> cpuCategorySet = {
  'desktop_cpu',
  'laptop_cpu',
  'server_cpu',
  'cpu',
};

const Set<String> socCategorySet = {
  'phone_soc',
  'edge_soc',
  'mobile_soc',
};

const Set<String> pcBuilderCategorySet = {
  'desktop_gpu',
  'workstation_gpu',
  'ai_gpu',
  'gpu',
  'desktop_cpu',
  'server_cpu',
  'cpu',
  'motherboard',
  'ram',
  'psu',
  'cooler',
  'pc_case',
  'storage',
};

const List<CategoryGroupScope> categoryGroupScopes = [
  CategoryGroupScope(
    key: 'gpu',
    label: '全部显卡',
    shortLabel: '显卡',
    members: ['desktop_gpu', 'laptop_gpu', 'ai_gpu', 'workstation_gpu', 'gpu'],
  ),
  CategoryGroupScope(
    key: 'cpu',
    label: '全部处理器',
    shortLabel: '处理器',
    members: ['desktop_cpu', 'laptop_cpu', 'server_cpu', 'cpu'],
  ),
  CategoryGroupScope(
    key: 'mobile_soc',
    label: '全部手机 / 边缘 SoC',
    shortLabel: 'SoC',
    members: ['phone_soc', 'edge_soc', 'mobile_soc'],
  ),
];

bool isGpuCategory(String cat) => gpuCategorySet.contains(cat);
bool isCpuCategory(String cat) => cpuCategorySet.contains(cat);
bool isSocCategory(String cat) => socCategorySet.contains(cat);
bool isComputeCategory(String cat) => isGpuCategory(cat) || cat == 'device';
bool isPcBuilderCategory(String cat) => pcBuilderCategorySet.contains(cat);

/// 展开聚合大类键（gpu/cpu/mobile_soc）为对应的细分品类集合
Set<String> expandCategoryKeys(String category) {
  for (final g in categoryGroupScopes) {
    if (g.key == category) return g.members.toSet();
  }
  return category.isEmpty ? const {} : {category};
}

const Set<String> hiddenMetaSpecKeys = {
  'estimated_fields',
  'tdp_method',
  'price_source',
  'msrp_cny_source',
  'fp16_compute_basis',
};

class _SpecMetaDef {
  const _SpecMetaDef(this.label, this.group, [this.unit = '']);
  final String label;
  final String group;
  final String unit;
}

const Map<String, _SpecMetaDef> _specMeta = {
  // 1. 接口与扩展
  'display_outputs': _SpecMetaDef('显示输出接口', 'interfaces'),
  'dp_uhbr_tier': _SpecMetaDef('DP 2.1 UHBR 档位', 'interfaces'),
  'pcie_gen': _SpecMetaDef('PCIe 主接口协议', 'interfaces'),
  'pcie_interface': _SpecMetaDef('PCIe 物理与通道', 'interfaces'),
  'power_connector': _SpecMetaDef('供电接口', 'interfaces'),
  'nvlink_support': _SpecMetaDef('多卡互联 (NVLink)', 'interfaces'),
  'nvlink_bandwidth_gbs': _SpecMetaDef('NVLink 互联带宽', 'interfaces', 'GB/s'),
  'socket': _SpecMetaDef('主板 / CPU 插槽', 'interfaces'),
  'pcie_slots': _SpecMetaDef('PCIe 扩展槽位', 'interfaces'),
  'pcie_slots_detail': _SpecMetaDef('PCIe 槽位明细', 'interfaces'),
  'pcie_x16_slots': _SpecMetaDef('PCIe x16 槽数', 'interfaces', '条'),
  'pcie_bifurcation': _SpecMetaDef('多卡 PCIe 拆分', 'interfaces'),
  'm2_slots': _SpecMetaDef('M.2 固态接口', 'interfaces'),
  'm2_detail': _SpecMetaDef('M.2 规格明细', 'interfaces'),
  'sata_ports': _SpecMetaDef('SATA 接口数', 'interfaces', '个'),
  'usb_ports': _SpecMetaDef('USB / 雷电接口', 'interfaces'),
  'usb_rear_detail': _SpecMetaDef('后置 USB 明细', 'interfaces'),
  'lan_wifi': _SpecMetaDef('有线 / 无线网络', 'interfaces'),
  'lan_nic': _SpecMetaDef('板载有线网卡', 'interfaces'),
  'wifi_module': _SpecMetaDef('板载无线网卡', 'interfaces'),
  'audio_codec': _SpecMetaDef('板载声卡芯片', 'interfaces'),
  'interface': _SpecMetaDef('连接接口协议', 'interfaces'),
  'gpu_slot': _SpecMetaDef('显卡插槽规格', 'interfaces'),
  'ports': _SpecMetaDef('机身扩展端口', 'interfaces'),
  'front_io': _SpecMetaDef('前置面板接口', 'interfaces'),
  'native_12v2x6_count': _SpecMetaDef('原生 12V-2x6 口', 'interfaces', '个'),
  'pcie_8pin_count': _SpecMetaDef('传统 PCIe 8-Pin 口', 'interfaces', '个'),
  'eps_8pin_count': _SpecMetaDef('CPU EPS 8-Pin 口', 'interfaces', '个'),
  'atx_standard': _SpecMetaDef('电源接口规范', 'interfaces'),
  'modular': _SpecMetaDef('模组线架构', 'interfaces'),
  'supported_sockets': _SpecMetaDef('兼容扣具平台', 'interfaces'),
  'supported_mobo': _SpecMetaDef('兼容主板版型', 'interfaces'),
  'usb_standard': _SpecMetaDef('USB / 投屏协议', 'interfaces'),
  'usb_c_pd_w': _SpecMetaDef('USB-C 反向供电', 'interfaces', 'W'),
  'pd_passthrough_w': _SpecMetaDef('PD 供电透传', 'interfaces', 'W'),
  'modem_5g': _SpecMetaDef('5G 基带峰值', 'interfaces'),
  'wifi_standard': _SpecMetaDef('Wi-Fi / 蓝牙标准', 'interfaces'),
  'storage_standard': _SpecMetaDef('闪存协议与带宽', 'interfaces'),
  'psu_support': _SpecMetaDef('电源规格支持', 'interfaces'),
  'kvm_switch': _SpecMetaDef('内置 KVM 切换', 'interfaces'),
  'resizable_bar': _SpecMetaDef('Resizable BAR', 'interfaces'),
  'pci_id': _SpecMetaDef('PCI 设备 ID', 'interfaces'),
  'os_driver_compat': _SpecMetaDef('系统驱动兼容', 'interfaces'),
  'it_mode_native': _SpecMetaDef('原生 IT 直通模式', 'interfaces'),
  'rdma_support': _SpecMetaDef('RDMA 硬件卸载', 'interfaces'),
  'hot_plug_support': _SpecMetaDef('热插拔支持', 'interfaces'),
  'sriov_vf_count': _SpecMetaDef('SR-IOV 虚拟功能数', 'interfaces', '个'),

  // 2. 总线与带宽
  'vram_gb': _SpecMetaDef('显存容量', 'bandwidth', 'GB'),
  'vram_type': _SpecMetaDef('显存颗粒类型', 'bandwidth'),
  'vram_bus_width_bit': _SpecMetaDef('显存位宽', 'bandwidth', 'bit'),
  'vram_speed_gbps': _SpecMetaDef('等效显存速率', 'bandwidth', 'Gbps'),
  'memory_bandwidth_gbs': _SpecMetaDef('显存 / 内存带宽', 'bandwidth', 'GB/s'),
  'pcie_bandwidth_gbs': _SpecMetaDef('PCIe 单向带宽', 'bandwidth', 'GB/s'),
  'bandwidth_gbps': _SpecMetaDef('总线传输带宽', 'bandwidth', 'Gbps'),
  'effective_bandwidth_gbps': _SpecMetaDef('实测有效带宽', 'bandwidth', 'Gbps'),
  'l1_cache_kb': _SpecMetaDef('L1 一级缓存', 'bandwidth', 'KB'),
  'l2_cache_mb': _SpecMetaDef('L2 二级缓存', 'bandwidth', 'MB'),
  'l3_cache_mb': _SpecMetaDef('L3 三级缓存', 'bandwidth', 'MB'),
  'infinity_cache_mb': _SpecMetaDef('Infinity Cache', 'bandwidth', 'MB'),
  'pcie_lanes': _SpecMetaDef('直出 PCIe 通道', 'bandwidth', '条'),
  'memory_type': _SpecMetaDef('支持内存类型', 'bandwidth'),
  'memory_channels': _SpecMetaDef('内存通道数', 'bandwidth', '通道'),
  'memory_slots': _SpecMetaDef('内存插槽数', 'bandwidth', '条'),
  'memory_spec': _SpecMetaDef('内存频率标准', 'bandwidth'),
  'max_memory_gb': _SpecMetaDef('最大内存容量', 'bandwidth', 'GB'),
  'max_memory_speed': _SpecMetaDef('内存超频上限', 'bandwidth'),
  'speed_mts': _SpecMetaDef('标称传输速率', 'bandwidth', 'MT/s'),
  'bandwidth_dual_gbs': _SpecMetaDef('双通道理论带宽', 'bandwidth', 'GB/s'),
  'unified_memory_gb': _SpecMetaDef('统一内存总量', 'bandwidth', 'GB'),
  'ram_upgradable': _SpecMetaDef('内存可升级', 'bandwidth'),
  'capacity_gb': _SpecMetaDef('总容量', 'bandwidth', 'GB'),
  'capacity_tb': _SpecMetaDef('总容量', 'bandwidth', 'TB'),
  'seq_read_mbs': _SpecMetaDef('顺序读取速度', 'bandwidth', 'MB/s'),
  'seq_write_mbs': _SpecMetaDef('顺序写入速度', 'bandwidth', 'MB/s'),
  'random_4k_iops': _SpecMetaDef('4K 随机读 IOPS', 'bandwidth', 'K'),
  'random_4k_write_iops': _SpecMetaDef('4K 随机写 IOPS', 'bandwidth', 'K'),
  'sustained_write_mbs': _SpecMetaDef('缓外持续写入', 'bandwidth', 'MB/s'),
  'slc_cache_gb': _SpecMetaDef('动态 SLC 缓存', 'bandwidth', 'GB'),

  // 3. AI · 光追 · 视频加速
  'compute_capability': _SpecMetaDef('计算架构 / API', 'acceleration'),
  'cuda_compute': _SpecMetaDef('CUDA 计算能力', 'acceleration'),
  'tensor_core_gen': _SpecMetaDef('AI Tensor 核心', 'acceleration'),
  'tensor_core_count': _SpecMetaDef('Tensor 核心数', 'acceleration'),
  'rt_core_gen': _SpecMetaDef('硬件光追核心', 'acceleration'),
  'rt_core_count': _SpecMetaDef('光追核心数', 'acceleration'),
  'fp16_tflops': _SpecMetaDef('FP16 / BF16 算力', 'acceleration', 'TFLOPS'),
  'fp32_tflops': _SpecMetaDef('FP32 单精度算力', 'acceleration', 'TFLOPS'),
  'fp64_tflops': _SpecMetaDef('FP64 双精度算力', 'acceleration', 'TFLOPS'),
  'fp8_tops': _SpecMetaDef('FP8 张量算力', 'acceleration', 'TOPS'),
  'fp4_tops': _SpecMetaDef('NVFP4 张量算力', 'acceleration', 'TOPS'),
  'int8_tops': _SpecMetaDef('INT8 推理算力', 'acceleration', 'TOPS'),
  'npu_tops': _SpecMetaDef('NPU 神经网络算力', 'acceleration', 'TOPS'),
  'mig_instances': _SpecMetaDef('MIG 硬件切分实例', 'acceleration', '路'),
  'supports_bf16': _SpecMetaDef('原生 BF16 加速', 'acceleration'),
  'supports_flash_attn2': _SpecMetaDef('FlashAttention-2', 'acceleration'),
  'dlss_gen': _SpecMetaDef('超分与帧生成', 'acceleration'),
  'nvenc_count': _SpecMetaDef('硬编引擎数', 'acceleration', '路'),
  'nvdec_count': _SpecMetaDef('硬解引擎数', 'acceleration', '路'),
  'nvenc_gen': _SpecMetaDef('编解码引擎代际', 'acceleration'),
  'media_engines': _SpecMetaDef('专用媒体引擎', 'acceleration'),
  'decode_422_10bit': _SpecMetaDef('4:2:2 10-bit 硬解', 'acceleration'),
  'quicksync_422_10bit': _SpecMetaDef('QuickSync 4:2:2', 'acceleration'),
  'encode_av1': _SpecMetaDef('AV1 硬件编码', 'acceleration'),
  'decode_av1': _SpecMetaDef('AV1 硬件解码', 'acceleration'),
  'av1_decode': _SpecMetaDef('AV1 硬件解码', 'acceleration'),
  'hardware_raytracing': _SpecMetaDef('硬件光线追踪', 'acceleration'),
  'video_encode_max': _SpecMetaDef('最高视频编码规格', 'acceleration'),
  'avx512_support': _SpecMetaDef('AVX-512 向量加速', 'acceleration'),
  'has_3d_vcache': _SpecMetaDef('3D V-Cache 缓存', 'acceleration'),
  'vrr_sync': _SpecMetaDef('可变刷新率同步', 'acceleration'),
  'hdr_standard': _SpecMetaDef('HDR 认证标准', 'acceleration'),
  'color_gamut': _SpecMetaDef('色域与色深覆盖', 'acceleration'),
  'dci_p3_pct': _SpecMetaDef('DCI-P3 色域', 'acceleration', '%'),
  'srgb_pct': _SpecMetaDef('sRGB 色域', 'acceleration', '%'),

  // 4. 核心架构与物理工程
  'cuda_cores': _SpecMetaDef('流处理器 / CUDA 核心', 'engineering'),
  'sm_cu_count': _SpecMetaDef('SM / CU 计算单元', 'engineering'),
  'rop_count': _SpecMetaDef('光栅单元 (ROPs)', 'engineering'),
  'tmu_count': _SpecMetaDef('纹理单元 (TMUs)', 'engineering'),
  'cores': _SpecMetaDef('物理核心数', 'engineering', '核'),
  'threads': _SpecMetaDef('逻辑线程数', 'engineering', '线程'),
  'base_clock_ghz': _SpecMetaDef('基础频率', 'engineering', 'GHz'),
  'boost_clock_ghz': _SpecMetaDef('最高加速频率', 'engineering', 'GHz'),
  'base_clock_mhz': _SpecMetaDef('核心基础频率', 'engineering', 'MHz'),
  'game_clock_mhz': _SpecMetaDef('核心游戏频率', 'engineering', 'MHz'),
  'boost_clock_mhz': _SpecMetaDef('核心加速频率', 'engineering', 'MHz'),
  'gpu_die': _SpecMetaDef('核心芯片代号', 'engineering'),
  'die_size_mm2': _SpecMetaDef('芯片面积', 'engineering', 'mm²'),
  'foundry': _SpecMetaDef('晶圆代工厂', 'engineering'),
  'process_nm': _SpecMetaDef('晶圆制程工艺', 'engineering'),
  'igpu_model': _SpecMetaDef('集成核显', 'engineering'),
  'cpu_cluster': _SpecMetaDef('CPU 核心簇布局', 'engineering'),
  'gpu_model': _SpecMetaDef('GPU 图形核心', 'engineering'),
  'sustained_5w_score': _SpecMetaDef('5W 稳态能效分', 'engineering'),
  'peak_power_w': _SpecMetaDef('满载峰值功耗', 'engineering', 'W'),
  'pl2_watts': _SpecMetaDef('短时睿频功耗 (PL2)', 'engineering', 'W'),
  'dynamic_boost_w': _SpecMetaDef('Dynamic Boost 功耗', 'engineering', 'W'),
  'recommended_psu_w': _SpecMetaDef('官方推荐电源', 'engineering', 'W'),
  'cooling_type': _SpecMetaDef('散热形态', 'engineering'),
  'slot_width': _SpecMetaDef('占槽厚度', 'engineering', '槽'),
  'length_mm': _SpecMetaDef('长度', 'engineering', 'mm'),
  'width_mm': _SpecMetaDef('宽度', 'engineering', 'mm'),
  'thickness_mm': _SpecMetaDef('厚度', 'engineering', 'mm'),
  'height_mm': _SpecMetaDef('散热器高度', 'engineering', 'mm'),
  'radiator_mm': _SpecMetaDef('水冷排规格', 'engineering', 'mm'),
  'radiator_total_thickness_mm': _SpecMetaDef('冷排总厚度(含风扇)', 'engineering', 'mm'),
  'top_rad_max_thickness_mm': _SpecMetaDef('顶部冷排限厚', 'engineering', 'mm'),
  'front_rad_max_thickness_mm': _SpecMetaDef('前部冷排限厚', 'engineering', 'mm'),
  'fan_size_mm': _SpecMetaDef('风扇尺寸', 'engineering', 'mm'),
  'fan_count': _SpecMetaDef('标配风扇数', 'engineering', '把'),
  'noise_dba': _SpecMetaDef('满载噪音', 'engineering', 'dBA'),
  'max_tdp_watts': _SpecMetaDef('解热功耗上限', 'engineering', 'W'),
  'max_gpu_length_mm': _SpecMetaDef('显卡限长', 'engineering', 'mm'),
  'max_cooler_height_mm': _SpecMetaDef('风冷限高', 'engineering', 'mm'),
  'max_psu_length_mm': _SpecMetaDef('电源限长', 'engineering', 'mm'),
  'max_radiator_mm': _SpecMetaDef('最大冷排支持', 'engineering', 'mm'),
  'pcie_expansion_slots': _SpecMetaDef('后置 PCIe 扩展槽', 'engineering', '槽'),
  'chipset': _SpecMetaDef('主板芯片组', 'engineering'),
  'form_factor': _SpecMetaDef('板型 / 物理形态', 'engineering'),
  'vrm_phases': _SpecMetaDef('供电相数规格', 'engineering'),
  'vrm_mosfet_a': _SpecMetaDef('单相 DrMOS 电流', 'engineering', 'A'),
  'cas_latency': _SpecMetaDef('CL 时序延迟', 'engineering'),
  'timings': _SpecMetaDef('完整时序参数', 'engineering'),
  'voltage_v': _SpecMetaDef('工作电压', 'engineering', 'V'),
  'die_vendor': _SpecMetaDef('颗粒厂商与型号', 'engineering'),
  'expo_xmp': _SpecMetaDef('一键超频协议', 'engineering'),
  'ecc': _SpecMetaDef('ECC 纠错', 'engineering'),
  'sticks': _SpecMetaDef('套条根数', 'engineering', '根'),
  'controller': _SpecMetaDef('主控芯片', 'engineering'),
  'nand_type': _SpecMetaDef('闪存颗粒类型', 'engineering'),
  'has_dram': _SpecMetaDef('独立 DRAM 缓存', 'engineering'),
  'hmb_support': _SpecMetaDef('HMB 主机内存缓冲', 'engineering'),
  'tbw': _SpecMetaDef('写入寿命耐久', 'engineering', 'TBW'),
  'power_loss_protection': _SpecMetaDef('断电保护 (PLP)', 'engineering'),
  'rated_watts': _SpecMetaDef('额定持续功率', 'engineering', 'W'),
  'pcie51_excursion': _SpecMetaDef('瞬时峰值抗拉载', 'engineering'),
  'efficiency_rating': _SpecMetaDef('转换效率认证', 'engineering'),
  'cybenetics_efficiency': _SpecMetaDef('Cybenetics 效率', 'engineering'),
  'cybenetics_noise': _SpecMetaDef('Cybenetics 噪音', 'engineering'),
  'hold_up_time_ms': _SpecMetaDef('掉电保持时间', 'engineering', 'ms'),
  'cooler_type': _SpecMetaDef('散热类型', 'engineering'),
  'panel_type': _SpecMetaDef('屏幕面板类型', 'engineering'),
  'resolution': _SpecMetaDef('原生分辨率', 'engineering'),
  'refresh_hz': _SpecMetaDef('最高刷新率', 'engineering', 'Hz'),
  'response_time_ms': _SpecMetaDef('灰阶响应时间', 'engineering', 'ms'),
  'size_inch': _SpecMetaDef('屏幕尺寸', 'engineering', '英寸'),
  'hdr_peak_nits': _SpecMetaDef('HDR 峰值亮度', 'engineering', 'nit'),
  'sdr_nits': _SpecMetaDef('SDR 常规亮度', 'engineering', 'nit'),
  'contrast_ratio': _SpecMetaDef('原生对比度', 'engineering'),
  'backlight_zones': _SpecMetaDef('背光分区数', 'engineering', '区'),
  'soc_ref': _SpecMetaDef('搭载核心 SoC', 'engineering'),
  'device_type': _SpecMetaDef('设备形态', 'engineering'),
  'battery_wh': _SpecMetaDef('电池容量', 'engineering', 'Wh'),
  'weight_kg': _SpecMetaDef('整机重量', 'engineering', 'kg'),
  'os': _SpecMetaDef('操作系统生态', 'engineering'),
  'expansion_type': _SpecMetaDef('扩展形态', 'engineering'),
  'active_cooling_required': _SpecMetaDef('需要主动散热', 'engineering'),
  'power_sync': _SpecMetaDef('随主机联动开关', 'engineering'),
  'tdp_watts': _SpecMetaDef('功耗墙 / TDP', 'engineering', 'W'),
};

const _powerKeys = {
  'tdp_watts',
  'peak_power_w',
  'pl2_watts',
  'dynamic_boost_w',
  'rated_watts',
  'max_tdp_watts',
  'recommended_psu_w',
  'pcie51_excursion',
  'efficiency_rating',
  'cooling_type',
  'power_connector',
  'native_12v2x6_count',
  'pcie_8pin_count',
};

const _capacityKeys = {
  'vram_gb',
  'vram_type',
  'unified_memory_gb',
  'capacity_gb',
  'capacity_tb',
  'l2_cache_mb',
  'l3_cache_mb',
  'infinity_cache_mb',
  'cores',
  'threads',
  'cuda_cores',
};

const Map<String, String> _enumValueLabels = {
  'blower': '单涡轮散热',
  'dual_fan': '双风扇风冷',
  'triple_fan': '三风扇风冷',
  'aio_liquid': '一体水冷',
  'liquid': '液冷散热',
  'passive': '被动无风扇',
  'air': '风冷散热',
  'aio': '一体式水冷',
  'full_modular': '全模组',
  'semi_modular': '半模组',
  'non_modular': '非模组',
};

String specLabel(String key) => _specMeta[key]?.label ?? key;

bool isEstimatedSpec(Map<String, dynamic> specs, String field) {
  final raw = specs['estimated_fields'];
  if (raw == null) return false;
  final target = field.trim().toLowerCase();
  if (raw is List) {
    return raw.any((e) => e.toString().trim().toLowerCase() == target);
  }
  if (raw is String) {
    return raw
        .split(RegExp(r'[/,、\s;]+'))
        .any((t) => t.trim().toLowerCase() == target);
  }
  return false;
}

bool isStreetPriceEstimated(EffectiveHardwareItem item) {
  final src = (item.specs['price_source'] ?? '').toString().toLowerCase();
  if (src.contains('est') || src.contains('fx') || src.contains('derived')) {
    return true;
  }
  return isEstimatedSpec(item.specs, 'ref_street_cny');
}

bool isMsrpFxConverted(EffectiveHardwareItem item) {
  final src = (item.specs['msrp_cny_source'] ?? '').toString().toLowerCase();
  return src.contains('fx') || src.contains('usd');
}

/// 卡片/详情主价格文案（优先市价，无市价回退首发价并标明折算/估算）
({String text, String label, bool estimated}) displayPriceInfo(EffectiveHardwareItem item) {
  if (item.refStreetCny > 0) {
    final est = isStreetPriceEstimated(item);
    return (
      text: '${est ? '≈' : ''}${formatPriceCny(item.refStreetCny)}',
      label: est ? '估算市价' : '参考市价',
      estimated: est,
    );
  }
  if (item.msrpCny > 0) {
    final fx = isMsrpFxConverted(item);
    return (
      text: '${fx ? '≈' : ''}${formatPriceCny(item.msrpCny)}',
      label: fx ? '首发折算' : '首发官价',
      estimated: fx,
    );
  }
  return (text: '-', label: '参考市价', estimated: false);
}

/// 卡片/详情主功耗或额定/解热指标（适配电源/散热器等非 TDP 品类）
({String text, String label}) displayPowerInfo(EffectiveHardwareItem item) {
  if (item.category == 'psu') {
    final rated = parseNum(item.specs['rated_watts']);
    if (rated != null && rated > 0) {
      return (text: formatWatts(rated), label: '额定功率');
    }
  }
  if (item.category == 'cooler') {
    final maxTdp = parseNum(item.specs['max_tdp_watts']);
    if (maxTdp != null && maxTdp > 0) {
      final est = isEstimatedSpec(item.specs, 'max_tdp_watts');
      return (text: '${est ? '≈' : ''}${formatWatts(maxTdp)}', label: '解热能力');
    }
  }
  if (item.tdpWatts > 0) {
    return (text: formatWatts(item.tdpWatts), label: '标称功耗');
  }
  return (text: '-', label: '标称功耗');
}

String formatSpecValue(String key, dynamic val, {bool preservePrecision = false}) {
  if (val == null || val == '') return '-';
  if (val is bool) return val ? '支持' : '不支持';
  if (val is List) {
    if (val.isEmpty) return '-';
    return val.join(' / ');
  }
  final numeric = val is num ? val : (_specMeta[key]?.unit.isNotEmpty == true ? parseNum(val) : null);
  if (numeric != null) {
    if (key == 'memory_bandwidth_gbs') {
      return formatBandwidth(numeric, preservePrecision: preservePrecision);
    }
    final formatted = preservePrecision ? formatPreciseNum(numeric) : formatCompactNum(numeric);
    final unit = _specMeta[key]?.unit ?? '';
    return unit.isNotEmpty ? '$formatted $unit' : formatted;
  }
  final s = val.toString().trim();
  if (s.isEmpty) return '-';
  final mapped = _enumValueLabels[s.toLowerCase()];
  return mapped ?? s;
}

TxTone specToneFor(String key, dynamic rawVal) {
  if (rawVal is bool) return rawVal ? TxTone.success : TxTone.neutral;
  if (_powerKeys.contains(key)) return TxTone.orange;
  if (_capacityKeys.contains(key)) return TxTone.accent;
  final g = _specMeta[key]?.group ?? 'engineering';
  if (g == 'bandwidth') return TxTone.cyan;
  if (g == 'acceleration') return TxTone.purple;
  if (g == 'interfaces') return TxTone.accent;
  return TxTone.neutral;
}

String _shorten(String text, int maxChars) {
  final t = text.trim();
  if (t.length <= maxChars) return t;
  return '${t.substring(0, maxChars - 1)}…';
}

double _asNum(dynamic v) => parseDouble(v);

List<SpecChip> buildBriefSpecChips(EffectiveHardwareItem item) {
  final s = item.specs;
  final chips = <SpecChip>[];
  final cat = item.category;

  if (isGpuCategory(cat) || cat == 'device') {
    final vram = _asNum(s['vram_gb'] ?? s['unified_memory_gb']);
    if (vram > 0) {
      final vtype = (s['vram_type'] ?? '').toString().trim();
      final vStr = '${formatCompactNum(vram)}GB${vtype.isNotEmpty ? ' ${_shorten(vtype, 8)}' : ''}';
      chips.add(SpecChip(vStr, TxTone.accent));
    }
    final bw = _asNum(s['memory_bandwidth_gbs']);
    if (bw > 0) {
      chips.add(SpecChip(formatBandwidth(bw), TxTone.cyan));
    }
    final fp4 = _asNum(s['fp4_tops']);
    final fp8 = _asNum(s['fp8_tops']);
    final fp16 = _asNum(s['fp16_tflops']);
    if (fp4 > 0) {
      chips.add(SpecChip('FP4 ${formatCompactNum(fp4)}T', TxTone.purple));
    } else if (fp8 > 0) {
      chips.add(SpecChip('FP8 ${formatCompactNum(fp8)}T', TxTone.purple));
    } else if (fp16 > 0) {
      chips.add(SpecChip('FP16 ${formatCompactNum(fp16)}T', TxTone.purple));
    } else if (_asNum(s['cuda_cores']) > 0) {
      chips.add(SpecChip('${formatCompactNum(_asNum(s['cuda_cores']))} 核', TxTone.purple));
    }
  } else if (isCpuCategory(cat)) {
    final cores = _asNum(s['cores']);
    final threads = _asNum(s['threads']);
    if (cores > 0) {
      final tStr = threads > 0 ? '${cores.round()}C/${threads.round()}T' : '${cores.round()}核';
      chips.add(SpecChip(tStr, TxTone.accent));
    }
    final l3 = _asNum(s['l3_cache_mb']);
    if (l3 > 0) {
      chips.add(SpecChip('L3 ${formatCompactNum(l3)}MB', TxTone.cyan));
    }
    final boost = _asNum(s['boost_clock_ghz']);
    if (boost > 0) {
      chips.add(SpecChip('${boost.toStringAsFixed(1)} GHz', TxTone.purple));
    }
    final socket = (s['socket'] ?? '').toString().trim();
    if (socket.isNotEmpty && chips.length < 3) {
      chips.add(SpecChip(_shorten(socket, 10), TxTone.orange));
    }
  } else if (isSocCategory(cat)) {
    final cores = _asNum(s['cores']);
    if (cores > 0) chips.add(SpecChip('${cores.round()}核', TxTone.accent));
    final npu = _asNum(s['npu_tops']);
    if (npu > 0) chips.add(SpecChip('NPU ${formatCompactNum(npu)}T', TxTone.purple));
    final s5w = _asNum(s['sustained_5w_score']);
    if (s5w > 0) chips.add(SpecChip('5W稳态 ${formatCompactNum(s5w)}', TxTone.cyan));
    final proc = (s['process_nm'] ?? '').toString().trim();
    if (proc.isNotEmpty && chips.length < 3) {
      chips.add(SpecChip(_shorten(proc, 10), TxTone.orange));
    }
  } else if (cat == 'psu') {
    final rated = _asNum(s['rated_watts']);
    if (rated > 0) chips.add(SpecChip('${rated.round()}W', TxTone.orange));
    final atx = (s['atx_standard'] ?? '').toString().trim();
    if (atx.isNotEmpty) chips.add(SpecChip(_shorten(atx, 12), TxTone.accent));
    final eff = (s['efficiency_rating'] ?? '').toString().trim();
    if (eff.isNotEmpty) chips.add(SpecChip(_shorten(eff, 12), TxTone.success));
    final c12 = _asNum(s['native_12v2x6_count']);
    if (c12 > 0 && chips.length < 3) {
      chips.add(SpecChip('12V-2x6 ×${c12.round()}', TxTone.cyan));
    }
  } else if (cat == 'motherboard') {
    final socket = (s['socket'] ?? '').toString().trim();
    if (socket.isNotEmpty) chips.add(SpecChip(_shorten(socket, 10), TxTone.accent));
    final chipset = (s['chipset'] ?? '').toString().trim();
    if (chipset.isNotEmpty) chips.add(SpecChip(_shorten(chipset, 10), TxTone.cyan));
    final ff = (s['form_factor'] ?? '').toString().trim();
    if (ff.isNotEmpty) chips.add(SpecChip(_shorten(ff, 10), TxTone.purple));
    final mem = (s['memory_type'] ?? '').toString().trim();
    if (mem.isNotEmpty && chips.length < 3) chips.add(SpecChip(_shorten(mem, 8), TxTone.orange));
  } else if (cat == 'storage') {
    final tb = _asNum(s['capacity_tb']);
    final gb = _asNum(s['capacity_gb']);
    if (tb > 0) {
      chips.add(SpecChip('${formatCompactNum(tb)}TB', TxTone.accent));
    } else if (gb > 0) {
      chips.add(SpecChip('${formatCompactNum(gb)}GB', TxTone.accent));
    }
    final rd = _asNum(s['seq_read_mbs']);
    if (rd > 0) chips.add(SpecChip('读 ${formatCompactNum(rd)}MB/s', TxTone.cyan));
    final iface = (s['interface'] ?? '').toString().trim();
    if (iface.isNotEmpty) chips.add(SpecChip(_shorten(iface, 12), TxTone.purple));
  } else if (cat == 'ram') {
    final cap = _asNum(s['capacity_gb']);
    if (cap > 0) chips.add(SpecChip('${formatCompactNum(cap)}GB', TxTone.accent));
    final spd = _asNum(s['speed_mts']);
    if (spd > 0) chips.add(SpecChip('${formatCompactNum(spd)} MT/s', TxTone.cyan));
    final cl = (s['cas_latency'] ?? '').toString().trim();
    if (cl.isNotEmpty) {
      chips.add(SpecChip(cl.toUpperCase().startsWith('CL') ? cl : 'CL$cl', TxTone.purple));
    }
  } else if (cat == 'monitor') {
    final sz = _asNum(s['size_inch']);
    if (sz > 0) chips.add(SpecChip('${formatCompactNum(sz)}"', TxTone.accent));
    final hz = _asNum(s['refresh_hz']);
    if (hz > 0) chips.add(SpecChip('${hz.round()}Hz', TxTone.cyan));
    final panel = (s['panel_type'] ?? '').toString().trim();
    if (panel.isNotEmpty) chips.add(SpecChip(_shorten(panel, 12), TxTone.purple));
  } else if (cat == 'cooler') {
    final ctype = (s['cooler_type'] ?? '').toString().trim();
    if (ctype.isNotEmpty) chips.add(SpecChip(_shorten(formatSpecValue('cooler_type', ctype), 10), TxTone.accent));
    final rad = _asNum(s['radiator_mm']);
    final h = _asNum(s['height_mm']);
    if (rad > 0) {
      chips.add(SpecChip('${rad.round()}冷排', TxTone.cyan));
    } else if (h > 0) {
      chips.add(SpecChip('高 ${h.round()}mm', TxTone.cyan));
    }
    final maxTdp = _asNum(s['max_tdp_watts']);
    if (maxTdp > 0) chips.add(SpecChip('解热 ${maxTdp.round()}W', TxTone.orange));
  } else if (cat == 'pc_case') {
    final ff = (s['form_factor'] ?? s['supported_mobo'] ?? '').toString().trim();
    if (ff.isNotEmpty) chips.add(SpecChip(_shorten(ff, 12), TxTone.accent));
    final gpuLen = _asNum(s['max_gpu_length_mm']);
    if (gpuLen > 0) chips.add(SpecChip('卡限 ${gpuLen.round()}mm', TxTone.cyan));
    final clrH = _asNum(s['max_cooler_height_mm']);
    if (clrH > 0) chips.add(SpecChip('风冷 ${clrH.round()}mm', TxTone.orange));
  } else if (cat == 'expansion') {
    final etype = (s['expansion_type'] ?? '').toString().trim();
    if (etype.isNotEmpty) chips.add(SpecChip(_shorten(etype, 12), TxTone.accent));
    final bw = _asNum(s['bandwidth_gbps']);
    if (bw > 0) chips.add(SpecChip('${formatCompactNum(bw)} Gbps', TxTone.cyan));
    final iface = (s['interface'] ?? '').toString().trim();
    if (iface.isNotEmpty) chips.add(SpecChip(_shorten(iface, 12), TxTone.purple));
  }

  if (chips.isEmpty) {
    for (final e in s.entries) {
      if (hiddenMetaSpecKeys.contains(e.key)) continue;
      if (e.value == null || e.value == '' || (e.value is num && e.value == 0)) continue;
      final lbl = _shorten(specLabel(e.key), 6);
      final val = _shorten(formatSpecValue(e.key, e.value), 12);
      chips.add(SpecChip('$lbl $val', TxTone.cyan));
      if (chips.length >= 3) break;
    }
  }
  return chips.take(3).toList();
}

List<SpecGroupData> groupItemSpecs(Map<String, dynamic> specs) {
  const defs = [
    ('interfaces', '接口与扩展端口', Icons.cable_rounded, TxTone.accent),
    ('bandwidth', '总线与带宽指标', Icons.speed_rounded, TxTone.cyan),
    ('acceleration', 'AI · 光追 · 视频加速', Icons.auto_awesome_rounded, TxTone.purple),
    ('engineering', '核心架构与物理工程', Icons.memory_rounded, TxTone.orange),
  ];
  final buckets = <String, List<SpecRowData>>{
    for (final d in defs) d.$1: [],
  };
  const zeroSkip = {
    'fp4_tops',
    'fp8_tops',
    'fp16_tflops',
    'fp32_tflops',
    'fp64_tflops',
    'int8_tops',
    'npu_tops',
    'radiator_mm',
    'length_mm',
    'width_mm',
    'thickness_mm',
    'slot_width',
    'nvenc_count',
    'nvdec_count',
    'mig_instances',
  };
  specs.forEach((k, v) {
    if (hiddenMetaSpecKeys.contains(k)) return;
    if (v == null || v == '') return;
    if (v is num && v == 0 && zeroSkip.contains(k)) return;
    final gk = _specMeta[k]?.group ?? 'engineering';
    buckets[gk]?.add(SpecRowData(
      key: k,
      label: specLabel(k),
      value: formatSpecValue(k, v),
      tone: specToneFor(k, v),
      isPill: v is bool,
      isEstimated: isEstimatedSpec(specs, k),
    ));
  });
  return [
    for (final d in defs)
      if ((buckets[d.$1] ?? const []).isNotEmpty)
        SpecGroupData(key: d.$1, label: d.$2, icon: d.$3, tone: d.$4, rows: buckets[d.$1]!),
  ];
}

IconData categoryIconOf(String key) {
  switch (key) {
    case 'desktop_gpu':
    case 'gpu':
      return Icons.memory_rounded;
    case 'laptop_gpu':
      return Icons.laptop_rounded;
    case 'ai_gpu':
      return Icons.auto_awesome_rounded;
    case 'workstation_gpu':
      return Icons.work_outline_rounded;
    case 'desktop_cpu':
    case 'cpu':
      return Icons.developer_board_rounded;
    case 'laptop_cpu':
      return Icons.laptop_chromebook_rounded;
    case 'server_cpu':
      return Icons.dns_rounded;
    case 'phone_soc':
    case 'mobile_soc':
      return Icons.smartphone_rounded;
    case 'edge_soc':
      return Icons.hub_rounded;
    case 'motherboard':
      return Icons.grid_view_rounded;
    case 'ram':
      return Icons.sd_storage_rounded;
    case 'storage':
      return Icons.storage_rounded;
    case 'psu':
      return Icons.bolt_rounded;
    case 'cooler':
      return Icons.ac_unit_rounded;
    case 'pc_case':
      return Icons.inventory_2_rounded;
    case 'monitor':
      return Icons.monitor_rounded;
    case 'device':
      return Icons.laptop_mac_rounded;
    case 'expansion':
      return Icons.cable_rounded;
    default:
      return Icons.layers_rounded;
  }
}

String categoryLabelFallback(String key) {
  switch (key) {
    case 'gpu':
      return '全部显卡';
    case 'desktop_gpu':
      return '桌面显卡';
    case 'laptop_gpu':
      return '笔记本显卡';
    case 'ai_gpu':
      return 'AI 计算卡';
    case 'workstation_gpu':
      return '专业工作站卡';
    case 'cpu':
      return '全部处理器';
    case 'desktop_cpu':
      return '桌面 CPU';
    case 'laptop_cpu':
      return '移动 CPU';
    case 'server_cpu':
      return '服务器 CPU';
    case 'mobile_soc':
      return '全部手机/边缘 SoC';
    case 'phone_soc':
      return '手机 SoC';
    case 'edge_soc':
      return '边缘/掌机 SoC';
    case 'motherboard':
      return '主板';
    case 'ram':
      return '内存';
    case 'storage':
      return '固态硬盘';
    case 'psu':
      return '电源 PSU';
    case 'cooler':
      return '散热器';
    case 'pc_case':
      return '机箱';
    case 'monitor':
      return '显示器';
    case 'device':
      return '整机 / 工作站';
    case 'expansion':
      return '扩展坞 / 配件';
    default:
      return key;
  }
}

String bottleneckLabel(String key) {
  switch (key.toLowerCase()) {
    case 'balanced':
      return '配置均衡';
    case 'gpu_bound':
      return '显卡瓶颈';
    case 'cpu_bound':
      return 'CPU 瓶颈';
    case 'vram_starved':
      return '显存爆仓';
    case 'thermal_throttled':
      return '功耗墙/热限频';
    default:
      return key.isEmpty ? '已推演' : key;
  }
}

({String label, TxTone tone}) modRiskMeta(String level) {
  switch (level.toLowerCase()) {
    case 'high':
      return (label: '高风险', tone: TxTone.danger);
    case 'medium':
      return (label: '中风险', tone: TxTone.warning);
    case 'low':
      return (label: '低风险', tone: TxTone.success);
    default:
      return (label: '常规', tone: TxTone.neutral);
  }
}

String buildStatusLabel(String status) {
  switch (status.toLowerCase()) {
    case 'ok':
      return '校验通过';
    case 'warn':
      return '注意预警';
    case 'error':
      return '存在冲突';
    default:
      return status.toUpperCase();
  }
}

String buildRuleLabel(String rule) {
  switch (rule) {
    case 'socket_mismatch':
      return 'CPU / 主板插槽';
    case 'ram_type_mismatch':
      return '内存代际兼容';
    case 'gpu_length':
      return '机箱显卡限长';
    case 'cooler_height':
      return '风冷限高';
    case 'radiator_fit':
      return '冷排尺寸 / 限厚';
    case 'psu_wattage':
      return '电源余量与峰值';
    case 'power_connector':
      return '供电接口 / 防烧线';
    case 'pcie_bifurcation':
      return '多卡 PCIe 拆分';
    case 'mod_risk':
      return '魔改硬件提示';
    case 'missing_part':
      return '缺失配件';
    case 'all_clear':
      return '全项通过';
    default:
      return '';
  }
}

Color brandAccentColorOf(EffectiveHardwareItem item) {
  if (item.isModded) return const Color(0xFFEC4899);
  final b = item.brand.toUpperCase();
  if (b.contains('NVIDIA')) return const Color(0xFF10B981);
  if (b.contains('AMD')) return const Color(0xFFEF4444);
  if (b.contains('INTEL')) return const Color(0xFF3B82F6);
  if (b.contains('APPLE')) return const Color(0xFF38BDF8);
  if (b.contains('QUALCOMM')) return const Color(0xFFF43F5E);
  if (b.contains('MEDIATEK')) return const Color(0xFFF59E0B);
  if (b.contains('ASUS') || b.contains('ROG')) return const Color(0xFFEF4444);
  if (b.contains('MSI')) return const Color(0xFFF43F5E);
  if (b.contains('GIGABYTE') || b.contains('AORUS')) return const Color(0xFFF97316);
  if (b.contains('SAMSUNG') || b.contains('HYNIX') || b.contains('WD')) return const Color(0xFF06B6D4);
  if (b.contains('CORSAIR') || b.contains('SEASONIC') || b.contains('SUPERFLOWER')) return const Color(0xFFEAB308);
  if (b.contains('NOCTUA')) return const Color(0xFFD97706);
  return const Color(0xFF6366F1);
}
