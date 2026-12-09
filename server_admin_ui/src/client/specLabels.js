// TeraX 硬件规格中文字典与 4 大维度分组（接口 / 带宽 / 硬件加速 / 核心与物理）

export const SPEC_GROUPS = [
  { key: 'interfaces', label: '接口与扩展端口', icon: 'lucide:cable', color: 'var(--tx-accent)' },
  { key: 'bandwidth', label: '总线与带宽指标', icon: 'lucide:gauge', color: 'var(--tx-cyan)' },
  { key: 'acceleration', label: 'AI · 光追 · 视频硬件加速', icon: 'lucide:sparkles', color: 'var(--tx-purple)' },
  { key: 'engineering', label: '核心架构与物理工程', icon: 'lucide:cpu', color: 'var(--tx-orange)' },
]

export const SPEC_META = {
  // === 1. 接口与扩展端口 ===
  display_outputs: { label: '显示输出接口', group: 'interfaces' },
  pcie_gen: { label: 'PCIe 主接口协议', group: 'interfaces' },
  pcie_interface: { label: 'PCIe 物理与通道', group: 'interfaces' },
  power_connector: { label: '供电接口', group: 'interfaces' },
  nvlink_support: { label: '多卡互联 (NVLink)', group: 'interfaces' },
  socket: { label: '主板/CPU 插槽', group: 'interfaces' },
  pcie_slots: { label: 'PCIe 扩展槽位', group: 'interfaces' },
  pcie_x16_slots: { label: 'PCIe x16 槽数', group: 'interfaces', unit: '条' },
  pcie_bifurcation: { label: '多卡 PCIe 通道拆分', group: 'interfaces' },
  m2_slots: { label: 'M.2 固态接口', group: 'interfaces' },
  m2_detail: { label: 'M.2 规格明细', group: 'interfaces' },
  usb_ports: { label: 'USB / 雷电 / USB4 接口', group: 'interfaces' },
  lan_wifi: { label: '有线网卡与无线规格', group: 'interfaces' },
  interface: { label: '连接接口协议', group: 'interfaces' },
  gpu_slot: { label: '显卡插槽规格', group: 'interfaces' },
  ports: { label: '机身扩展端口', group: 'interfaces' },
  front_io: { label: '前置面板接口', group: 'interfaces' },
  native_12v2x6_count: { label: '原生 12V-2x6 模组口', group: 'interfaces', unit: '个' },
  native_12vhpwr_count: { label: '原生 12VHPWR 模组口', group: 'interfaces', unit: '个' },
  connector_16pin_type: { label: '16-Pin 显卡供电口', group: 'interfaces' },
  pcie_8pin_count: { label: '传统 PCIe 8-Pin 口', group: 'interfaces', unit: '个' },
  atx_standard: { label: '电源接口规范', group: 'interfaces' },
  modular: { label: '模组线架构', group: 'interfaces' },
  supported_sockets: { label: '兼容扣具平台', group: 'interfaces' },
  supported_mobo: { label: '兼容主板版型', group: 'interfaces' },
  usb_standard: { label: 'USB / 投屏协议', group: 'interfaces' },
  modem_5g: { label: '5G 基带与下行峰值', group: 'interfaces' },
  wifi_standard: { label: 'Wi-Fi / 蓝牙标准', group: 'interfaces' },
  storage_standard: { label: '闪存协议与带宽', group: 'interfaces' },
  psu_support: { label: '电源规格支持', group: 'interfaces' },

  // === 2. 总线与带宽指标 ===
  vram_gb: { label: '显存容量', group: 'bandwidth', unit: 'GB' },
  vram_type: { label: '显存颗粒类型', group: 'bandwidth' },
  vram_bus_width_bit: { label: '显存位宽', group: 'bandwidth', unit: 'bit' },
  vram_speed_gbps: { label: '等效显存速率', group: 'bandwidth', unit: 'Gbps' },
  memory_bandwidth_gbs: { label: '显存 / 内存总带宽', group: 'bandwidth', unit: 'GB/s' },
  pcie_bandwidth_gbs: { label: 'PCIe 单向理论带宽', group: 'bandwidth', unit: 'GB/s' },
  bandwidth_gbps: { label: '总线传输带宽', group: 'bandwidth', unit: 'Gbps' },
  effective_bandwidth_gbps: { label: '实测有效带宽', group: 'bandwidth', unit: 'Gbps' },
  l2_cache_mb: { label: 'L2 二级缓存', group: 'bandwidth', unit: 'MB' },
  l3_cache_mb: { label: 'L3 三级缓存', group: 'bandwidth', unit: 'MB' },
  pcie_lanes: { label: 'CPU 直出 PCIe 通道', group: 'bandwidth', unit: '条' },
  memory_type: { label: '支持内存类型', group: 'bandwidth' },
  memory_channels: { label: '内存通道数', group: 'bandwidth', unit: '通道' },
  memory_slots: { label: '内存插槽数', group: 'bandwidth', unit: '条' },
  memory_spec: { label: '内存频率标准', group: 'bandwidth' },
  max_memory_speed: { label: '内存超频上限', group: 'bandwidth' },
  max_memory_gb: { label: '最大支持内存', group: 'bandwidth', unit: 'GB' },
  system_ram_gb: { label: '板载系统内存', group: 'bandwidth', unit: 'GB' },
  max_ram_gb: { label: '内存扩展上限', group: 'bandwidth', unit: 'GB' },
  speed_mts: { label: '标称传输速率', group: 'bandwidth', unit: 'MT/s' },
  first_word_latency_ns: { label: '首字延迟', group: 'bandwidth', unit: 'ns' },
  bandwidth_dual_gbs: { label: '双通道理论带宽', group: 'bandwidth', unit: 'GB/s' },
  unified_memory_gb: { label: '统一内存总量', group: 'bandwidth', unit: 'GB' },
  capacity_gb: { label: '总容量', group: 'bandwidth', unit: 'GB' },
  capacity_tb: { label: '总容量', group: 'bandwidth', unit: 'TB' },
  seq_read_mbs: { label: '顺序读取速度', group: 'bandwidth', unit: 'MB/s' },
  seq_write_mbs: { label: '顺序写入速度', group: 'bandwidth', unit: 'MB/s' },
  random_4k_iops: { label: '4K 随机读 IOPS', group: 'bandwidth', unit: 'K' },

  // === 3. AI · 光追 · 视频硬件加速 ===
  compute_capability: { label: '计算架构 / CUDA / ROCm', group: 'acceleration' },
  tensor_core_gen: { label: 'AI 矩阵 / Tensor 核心', group: 'acceleration' },
  rt_core_gen: { label: '硬件光追核心', group: 'acceleration' },
  fp16_tflops: { label: 'FP16 / BF16 算力', group: 'acceleration', unit: 'TFLOPS' },
  fp32_tflops: { label: 'FP32 单精度算力', group: 'acceleration', unit: 'TFLOPS' },
  fp64_tflops: { label: 'FP64 双精度算力', group: 'acceleration', unit: 'TFLOPS' },
  fp8_tops: { label: 'FP8 张量算力', group: 'acceleration', unit: 'TOPS' },
  fp4_tops: { label: 'NVFP4 张量算力', group: 'acceleration', unit: 'TOPS' },
  int8_tops: { label: 'INT8 推理算力', group: 'acceleration', unit: 'TOPS' },
  npu_tops: { label: 'NPU / 神经网络算力', group: 'acceleration', unit: 'TOPS' },
  supports_bf16: { label: '原生 BF16 加速', group: 'acceleration' },
  supports_flash_attn2: { label: 'FlashAttention-2 加速', group: 'acceleration' },
  dlss_gen: { label: '超分与帧生成技术', group: 'acceleration' },
  nvenc_count: { label: '硬件视频编码引擎数', group: 'acceleration', unit: '路' },
  nvenc_gen: { label: '视频编解码引擎代际', group: 'acceleration' },
  media_engines: { label: '专用媒体加速引擎', group: 'acceleration' },
  decode_422_10bit: { label: 'H.265 4:2:2 10-bit 硬解', group: 'acceleration' },
  quicksync_422_10bit: { label: 'QuickSync 4:2:2 硬解', group: 'acceleration' },
  encode_av1: { label: 'AV1 硬件编码', group: 'acceleration' },
  decode_av1: { label: 'AV1 硬件解码', group: 'acceleration' },
  av1_decode: { label: 'AV1 硬件解码', group: 'acceleration' },
  hardware_raytracing: { label: '移动端硬件光追', group: 'acceleration' },
  video_encode_max: { label: '最高视频录制/编码规格', group: 'acceleration' },
  avx512_support: { label: 'AVX-512 向量指令加速', group: 'acceleration' },
  has_3d_vcache: { label: '3D V-Cache 堆叠缓存', group: 'acceleration' },
  vrr_sync: { label: '可变刷新率防撕裂', group: 'acceleration' },
  hdr_standard: { label: 'HDR 认证标准', group: 'acceleration' },
  color_gamut: { label: '色域与色深覆盖', group: 'acceleration' },

  // === 4. 核心架构与物理工程 ===
  cuda_cores: { label: '流处理器 / CUDA 核心数', group: 'engineering' },
  cores: { label: '物理核心数', group: 'engineering', unit: '核' },
  threads: { label: '逻辑线程数', group: 'engineering', unit: '线程' },
  boost_clock_ghz: { label: '最高加速频率', group: 'engineering', unit: 'GHz' },
  base_clock_ghz: { label: '基础运行频率', group: 'engineering', unit: 'GHz' },
  boost_clock_mhz: { label: '最高加速频率', group: 'engineering', unit: 'MHz' },
  base_clock_mhz: { label: '基础运行频率', group: 'engineering', unit: 'MHz' },
  die_size_mm2: { label: '核心面积', group: 'engineering', unit: 'mm²' },
  transistors_b: { label: '晶体管规模', group: 'engineering', unit: '十亿' },
  igpu_model: { label: '集成核显', group: 'engineering' },
  cpu_cluster: { label: 'CPU 核心簇布局', group: 'engineering' },
  gpu_model: { label: 'GPU 图形核心', group: 'engineering' },
  process_nm: { label: '晶圆制程工艺', group: 'engineering' },
  sustained_5w_score: { label: '5W 稳态能效分', group: 'engineering' },
  peak_power_w: { label: '满载峰值功耗', group: 'engineering', unit: 'W' },
  cooling_type: { label: '散热形态', group: 'engineering' },
  slot_width: { label: '占槽厚度', group: 'engineering', unit: '槽' },
  length_mm: { label: '机身长度', group: 'engineering', unit: 'mm' },
  height_mm: { label: '散热器高度', group: 'engineering', unit: 'mm' },
  max_tdp_watts: { label: '解热功耗上限', group: 'engineering', unit: 'W' },
  max_gpu_length_mm: { label: '显卡限长', group: 'engineering', unit: 'mm' },
  max_cooler_height_mm: { label: '风冷限高', group: 'engineering', unit: 'mm' },
  max_psu_length_mm: { label: '电源限长', group: 'engineering', unit: 'mm' },
  pcie_expansion_slots: { label: '后置 PCIe 扩展槽', group: 'engineering', unit: '槽' },
  chipset: { label: '主板芯片组', group: 'engineering' },
  form_factor: { label: '板型 / 尺寸规格', group: 'engineering' },
  vrm_phases: { label: '供电相数规格', group: 'engineering' },
  cas_latency: { label: 'CL 时序延迟', group: 'engineering' },
  timings: { label: '完整时序参数', group: 'engineering' },
  die_vendor: { label: '颗粒厂商与型号', group: 'engineering' },
  expo_xmp: { label: '一键超频协议', group: 'engineering' },
  ecc: { label: 'ECC 内存纠错', group: 'engineering' },
  sticks: { label: '套条根数', group: 'engineering', unit: '根' },
  controller: { label: '主控芯片', group: 'engineering' },
  nand_type: { label: '闪存颗粒类型', group: 'engineering' },
  has_dram: { label: '独立 DRAM 缓存', group: 'engineering' },
  tbw: { label: '写入寿命耐久', group: 'engineering', unit: 'TBW' },
  power_loss_protection: { label: '企业级断电保护 (PLP)', group: 'engineering' },
  rated_watts: { label: '额定持续功率', group: 'engineering', unit: 'W' },
  pcie51_excursion: { label: '瞬时峰值抗拉载', group: 'engineering' },
  efficiency_rating: { label: '转换效率认证', group: 'engineering' },
  cooler_type: { label: '散热类型', group: 'engineering' },
  radiator_mm: { label: '冷排尺寸', group: 'engineering', unit: 'mm' },
  fan_rpm_max: { label: '最大风扇转速', group: 'engineering', unit: 'RPM' },
  noise_dba_max: { label: '最大满载噪音', group: 'engineering', unit: 'dBA' },
  voltage_v: { label: '工作电压', group: 'engineering', unit: 'V' },
  side_panel: { label: '侧板材质', group: 'engineering' },
  volume_liters: { label: '机箱容积', group: 'engineering', unit: 'L' },
  chassis_liters: { label: '机身容积', group: 'engineering', unit: 'L' },
  internal_25_bays: { label: '2.5寸盘位', group: 'engineering', unit: '个' },
  internal_35_bays: { label: '3.5寸盘位', group: 'engineering', unit: '个' },
  panel_type: { label: '屏幕面板类型', group: 'engineering' },
  panel_model: { label: '面板玻璃型号', group: 'engineering' },
  resolution: { label: '原生分辨率', group: 'engineering' },
  refresh_hz: { label: '最高刷新率', group: 'engineering', unit: 'Hz' },
  size_inch: { label: '屏幕尺寸', group: 'engineering', unit: '英寸' },
  ppi: { label: '像素密度', group: 'engineering', unit: 'PPI' },
  aspect_ratio: { label: '屏幕比例', group: 'engineering' },
  curvature: { label: '屏幕曲率', group: 'engineering' },
  response_time_ms: { label: '灰阶响应', group: 'engineering', unit: 'ms' },
  dimming_zones: { label: '背光分区数', group: 'engineering', unit: '区' },
  coating: { label: '屏幕表面涂层', group: 'engineering' },
  dual_mode: { label: '双模切换规格', group: 'engineering' },
  hdr_peak_nits: { label: 'HDR 峰值亮度', group: 'engineering', unit: 'nit' },
  soc_ref: { label: '搭载核心 SoC', group: 'engineering' },
  device_type: { label: '设备形态', group: 'engineering' },
  expansion_type: { label: '扩展形态', group: 'engineering' },
  power_sync: { label: '随主机联动开关机', group: 'engineering' },
  tdp_watts: { label: '功耗墙 / TDP', group: 'engineering', unit: 'W' },

  // === 5. 全品类全量补齐字典（5 路全库审计对账零裸英文） ===
  // RAM & 内存工程
  jedec_voltage_v: { label: 'JEDEC 标准电压', group: 'engineering', unit: 'V' },
  die_density_gb: { label: '单颗颗粒容量', group: 'bandwidth', unit: 'GB' },
  die_density_gbit: { label: '单颗颗粒密度', group: 'bandwidth', unit: 'Gbit' },
  oc_tier: { label: '超频体质梯队', group: 'acceleration' },
  rank_config: { label: 'Rank / 排面结构', group: 'bandwidth' },
  pmic_on_dimm: { label: '板载 PMIC 电源管理', group: 'engineering' },
  on_die_ecc: { label: '片内 On-Die ECC', group: 'acceleration' },
  registered_rcd: { label: '寄存缓冲 RCD', group: 'engineering' },
  sideband_ecc: { label: '边带完整 ECC', group: 'acceleration' },
  bus_width_bits: { label: '总线位宽', group: 'bandwidth', unit: 'bit' },
  multiplexed_rank: { label: '多路复用 MRDIMM', group: 'acceleration' },
  link_ecc: { label: '链路级 ECC', group: 'acceleration' },
  bdiefinder_verified: { label: '三星 B-Die 认证', group: 'acceleration' },
  part_number: { label: '原厂料号 / P/N', group: 'engineering' },

  // 主板扩展
  max_memory_channels: { label: '支持内存通道', group: 'bandwidth', unit: '通道' },
  pcie_cpu_lanes: { label: 'CPU 直出通道', group: 'bandwidth', unit: '条' },
  socket_count: { label: 'CPU 插槽路数', group: 'interfaces', unit: '路' },
  audio_codec: { label: '板载声卡芯片', group: 'interfaces' },
  sata_ports: { label: 'SATA 接口数', group: 'interfaces', unit: '个' },
  supports_back_connect_mobo: { label: '支持背插主板', group: 'interfaces' },

  // 电源工程
  topology: { label: '电源电路拓扑架构', group: 'engineering' },
  spl_tier: { label: 'SPL 权威评级', group: 'acceleration' },
  oem_odm: { label: '代工厂 / OEM', group: 'engineering' },
  input_voltage_range: { label: '输入电压范围', group: 'interfaces' },
  sata_count: { label: 'SATA 供电口', group: 'interfaces', unit: '个' },
  eps_8pin_count: { label: 'CPU 8-Pin 供电口', group: 'interfaces', unit: '个' },
  warranty_years: { label: '质保年限', group: 'engineering', unit: '年' },

  // 机箱工程
  chassis_layout: { label: '机箱内部风道布局', group: 'engineering' },
  typical_volume_range_l: { label: '典型容积区间', group: 'engineering' },
  dimensions_mm: { label: '三围尺寸', group: 'engineering' },
  weight_kg: { label: '净重', group: 'engineering', unit: 'kg' },
  radiator_support: { label: '冷排位支持', group: 'engineering' },
  gpu_riser: { label: '标配显卡延长线', group: 'interfaces' },
  gpu_bay_count: { label: '多卡槽位数', group: 'interfaces', unit: '卡' },
  gpu_pitch_mm: { label: '卡槽间距', group: 'engineering', unit: 'mm' },

  // 散热工程
  radiator_thickness_mm: { label: '冷排厚度', group: 'engineering', unit: 'mm' },
  tower_count: { label: '散热塔数', group: 'engineering', unit: '塔' },
  heatpipe_count: { label: '热管数量', group: 'engineering', unit: '根' },
  fan_size_mm: { label: '风扇尺寸', group: 'engineering', unit: 'mm' },
  fan_count: { label: '标配风扇数', group: 'engineering', unit: '把' },
  airflow_style: { label: '吹风/散热风道', group: 'engineering' },
  has_lcd: { label: '配备 LCD 屏幕', group: 'acceleration' },
  rack_u: { label: '服务器机架高度', group: 'engineering', unit: 'U' },
  fanless: { label: '纯被动无风扇', group: 'engineering' },
  nspr_score: { label: 'Noctua NSPR 散热分', group: 'acceleration' },
  pump_rpm_max: { label: '水泵最高转速', group: 'engineering', unit: 'RPM' },
  thermal_conductivity_wmk: { label: '导热系数', group: 'engineering', unit: 'W/mK' },

  // 显示器 & 存储
  sdr_brightness_nits: { label: '常规/SDR 亮度', group: 'engineering', unit: 'nit' },
  dwpd: { label: '每日全盘写入 (DWPD)', group: 'engineering' },
  cache_mb: { label: '内置缓存', group: 'bandwidth', unit: 'MB' },
  rpm: { label: '盘片转速', group: 'engineering', unit: 'RPM' },

  // 整机设备 & 扩展卡
  storage_gb: { label: '内置存储容量', group: 'bandwidth', unit: 'GB' },
  max_storage_tb: { label: '最大扩展存储', group: 'bandwidth', unit: 'TB' },
  display: { label: '屏幕规格', group: 'engineering' },
  weight_g: { label: '机身重量', group: 'engineering', unit: 'g' },
  battery_wh: { label: '电池容量', group: 'engineering', unit: 'Wh' },
  os: { label: '预装操作系统', group: 'engineering' },
  rdma_support: { label: 'RDMA 远程直访', group: 'acceleration' },
  hot_plug_support: { label: '支持热插拔', group: 'interfaces' },
  storage_protocol: { label: '存储协议', group: 'interfaces' },
  hbm3e_gb: { label: 'HBM3E 高带宽显存', group: 'bandwidth', unit: 'GB' },
  grace_lpddr5x_gb: { label: 'Grace 统一 LPDDR5X', group: 'bandwidth', unit: 'GB' },
  handheld_bandwidth_gbs: { label: '掌机模式带宽', group: 'bandwidth', unit: 'GB/s' },
  system_extra_ddr5_gb: { label: '可扩展系统 DDR5', group: 'bandwidth', unit: 'GB' },

  // CPU / GPU / SoC 提升字段
  p_cores: { label: '性能核 (P-Core)', group: 'engineering', unit: '核' },
  e_cores: { label: '能效核 (E-Core)', group: 'engineering', unit: '核' },
  lp_e_cores: { label: '超低功耗核 (LP-E)', group: 'engineering', unit: '核' },
  max_turbo_power_w: { label: '最大睿频功耗 (MTP)', group: 'engineering', unit: 'W' },
  isa: { label: '指令集架构 (ISA)', group: 'engineering' },
  codename: { label: '核心研发代号', group: 'engineering' },
  amx_support: { label: 'Intel AMX 矩阵加速', group: 'acceleration' },
  gpu_clock_mhz: { label: 'GPU 图形频率', group: 'engineering', unit: 'MHz' },
  foundry: { label: '晶圆代工厂', group: 'engineering' },
  isp_spec: { label: 'ISP 影像处理器', group: 'acceleration' },
  slc_cache_mb: { label: '系统级缓存 (SLC)', group: 'bandwidth', unit: 'MB' },
  tgp_range_w: { label: '动态功耗墙 (TGP)', group: 'engineering' },

  // 变体 / 魔改高频 Delta 键
  color: { label: '外观配色', group: 'engineering' },
  lighting: { label: '灯效规格', group: 'engineering' },
  firmware_mode: { label: '固件 / BIOS 模式', group: 'engineering' },
  heatsink_included: { label: '自带散热马甲', group: 'engineering' },
  process_nm_override: { label: '改版制程覆盖', group: 'engineering' },
  tdp_watts_override: { label: '改版功耗墙', group: 'engineering', unit: 'W' },
  tdp_watts_delta: { label: '功耗墙变动', group: 'engineering', unit: 'W' },
  firmware_risk: { label: '固件已知风险', group: 'engineering' },
  front_panel: { label: '前面板材质', group: 'engineering' },
  oem_firmware_locked: { label: 'OEM 固件锁', group: 'engineering' },
  surface_coating: { label: '表面工艺', group: 'engineering' },

  // === 6. 专业工程师压箱底工程字段（已从 raw_extras / chip 解封） ===
  rop_count: { label: '光栅单元 (ROPs)', group: 'engineering' },
  tmu_count: { label: '纹理单元 (TMUs)', group: 'engineering' },
  gpu_die: { label: 'GPU 芯片代号', group: 'engineering' },
  fp16_compute_basis: { label: 'FP16 算力口径', group: 'acceleration' },
  fp16_sparse_tflops: { label: 'FP16 稀疏算力 (2:4)', group: 'acceleration', unit: 'TFLOPS' },
  fp16_dense_fp16acc_tflops: { label: 'FP16 稠密(FP16累加)', group: 'acceleration', unit: 'TFLOPS' },
  fp8_sparse_tops: { label: 'FP8 稀疏算力 (2:4)', group: 'acceleration', unit: 'TOPS' },
  fp4_sparse_tops: { label: 'FP4 稀疏算力 (2:4)', group: 'acceleration', unit: 'TOPS' },
  l1_cache_kb: { label: 'L1 一级缓存', group: 'bandwidth', unit: 'KB' },
  gpu_cores: { label: '核显计算单元数', group: 'engineering', unit: '核' },
  tjmax_c: { label: '最高结温墙 (TjMax)', group: 'engineering', unit: '°C' },
  ctdp_range: { label: '可调功耗范围 (cTDP)', group: 'engineering' },
  unlocked: { label: '不锁倍频可超频', group: 'acceleration' },
  opn_codes: { label: '原厂 OPN 编码', group: 'engineering' },
  s_spec_codes: { label: 'Intel S-Spec 编号', group: 'engineering' },
  steppings: { label: '核心步进 (Stepping)', group: 'engineering' },
  dsp_npu_raw: { label: 'AI / DSP 单元详情', group: 'acceleration' },
  representative_devices: { label: '代表搭载机型', group: 'engineering' },
  subpixel_layout: { label: '子像素排列方式', group: 'engineering' },
  native_contrast: { label: '静态原生对比度', group: 'engineering' },
  hdr_10pct_nits: { label: 'HDR 10% 窗口亮度', group: 'engineering', unit: 'nit' },
  platform_code_raw: { label: '电源方案平台代号', group: 'engineering' },
  controller_ic: { label: '主控 PWM 芯片', group: 'engineering' },
  supervisor_ic: { label: '保护管控 IC', group: 'engineering' },
  rated_temp_c: { label: '满载额定环境温度', group: 'engineering', unit: '°C' },
  cybenetics_noise: { label: 'Cybenetics 噪音等级', group: 'acceleration' },
  pplp_rating: { label: 'PPLP 效能星级', group: 'acceleration' },
  pplp_noise: { label: 'PPLP 噪音评级', group: 'acceleration' },
  pci_id: { label: 'PCI 设备 ID', group: 'interfaces' },
  memory_bus: { label: '内存总线 / 扩展架构', group: 'bandwidth' },
  vram_allocation_note: { label: '显存与内存扩展说明', group: 'bandwidth' },
  ic_part_prefix: { label: '颗粒丝印前缀', group: 'engineering' },
  newmaxx_config: { label: '主控核心与通道数', group: 'engineering' },
  newmaxx_notes: { label: '方案 / 换料备注', group: 'engineering' },
  workload_tb_per_year: { label: '年额定工作负载', group: 'engineering', unit: 'TB/年' },
  model_code: { label: '原厂固件/盘体型号', group: 'engineering' },
  plp_notes: { label: '掉电保护明细', group: 'engineering' },
  backblaze_afr: { label: 'Backblaze 年故障率', group: 'engineering', unit: '%' },
  estimated_fields: { label: '含估算字段警示', group: 'engineering' },
  tdp_method: { label: '解热标定方式', group: 'engineering' },

  // === 7. Phase 3 全 18 品类专业工程扩展字典（与蓝图第三章完全对齐，零裸英文） ===
  // GPU 专业微架构与物理
  sm_cu_count: { label: 'SM / CU 计算单元', group: 'engineering' },
  tensor_core_count: { label: 'Tensor / 矩阵核数', group: 'acceleration' },
  rt_core_count: { label: '光追核心数', group: 'acceleration' },
  infinity_cache_mb: { label: 'Infinity Cache (L3)', group: 'bandwidth', unit: 'MB' },
  effective_bandwidth_gbs: { label: '含缓存等效带宽', group: 'bandwidth', unit: 'GB/s' },
  game_clock_mhz: { label: '游戏频率 (Game)', group: 'engineering', unit: 'MHz' },
  nvlink_bandwidth_gbs: { label: 'NVLink 互联带宽', group: 'bandwidth', unit: 'GB/s' },
  nvdec_count: { label: '硬件解码器路数', group: 'acceleration' },
  hdmi_version: { label: 'HDMI 协议版本', group: 'interfaces' },
  dp_version: { label: 'DisplayPort 版本', group: 'interfaces' },
  dp_uhbr_tier: { label: 'DP 2.1 UHBR 档位', group: 'interfaces' },
  recommended_psu_w: { label: '官方推荐电源', group: 'engineering', unit: 'W' },
  width_mm: { label: '机身宽度', group: 'engineering', unit: 'mm' },
  thickness_mm: { label: '机身厚度', group: 'engineering', unit: 'mm' },
  dynamic_boost_w: { label: 'Dynamic Boost 增幅', group: 'engineering', unit: 'W' },
  resizable_bar: { label: 'Resizable BAR', group: 'acceleration' },
  mig_instances: { label: 'MIG 硬件切分数', group: 'acceleration' },
  directx_version: { label: 'DirectX 特性级别', group: 'acceleration' },
  vulkan_version: { label: 'Vulkan 图形接口', group: 'acceleration' },
  graphics_api: { label: '图形 API 版本', group: 'acceleration' },
  price_source: { label: '参考市价来源', group: 'engineering' },
  msrp_cny_source: { label: '首发价折算来源', group: 'engineering' },
  opengl_version: { label: 'OpenGL 版本', group: 'acceleration' },
  opencl_version: { label: 'OpenCL 版本', group: 'acceleration' },
  cuda_compute_cap: { label: 'CUDA 计算能力', group: 'acceleration' },
  power_connectors: { label: '外接供电接口', group: 'interfaces' },
  // CPU & SoC 深度微架构
  all_core_boost_ghz: { label: '全核满载睿频', group: 'engineering', unit: 'GHz' },
  e_core_base_ghz: { label: '能效核基础频率', group: 'engineering', unit: 'GHz' },
  e_core_boost_ghz: { label: '能效核最高睿频', group: 'engineering', unit: 'GHz' },
  l2_cache_per_core_kb: { label: '单核 L2 缓存', group: 'bandwidth', unit: 'KB' },
  jedec_memory_mts: { label: '原生 JEDEC 内存速率', group: 'bandwidth', unit: 'MT/s' },
  ppt_limit_w: { label: '满载功耗墙 (PPT)', group: 'engineering', unit: 'W' },
  compatible_chipsets: { label: '兼容主板芯片组', group: 'interfaces' },
  igpu_cores: { label: '核显执行单元数', group: 'engineering' },
  igpu_clock_mhz: { label: '核显最高频率', group: 'engineering', unit: 'MHz' },
  isa_extensions: { label: '扩展指令集', group: 'acceleration' },
  packaging_type: { label: '封装工艺形态', group: 'engineering' },
  lithography_nm: { label: '光刻节点', group: 'engineering' },
  npu_int8_tops: { label: 'NPU INT8 算力', group: 'acceleration', unit: 'TOPS' },
  npu_fp16_tops: { label: 'NPU FP16 算力', group: 'acceleration', unit: 'TOPS' },
  npu_model: { label: 'NPU 加速器型号', group: 'acceleration' },
  video_decode_codecs: { label: '硬解视频格式', group: 'acceleration' },
  video_decode_max: { label: '最高硬件解码', group: 'acceleration' },
  display_max: { label: '最高外接/屏幕规格', group: 'interfaces' },
  memory_bus_width_bit: { label: '内存总线位宽', group: 'bandwidth', unit: 'bit' },
  memory_bus_bit: { label: '内存总线位宽', group: 'bandwidth', unit: 'bit' },
  memory_max_mts: { label: '最高支持内存速率', group: 'bandwidth', unit: 'MT/s' },
  bluetooth_version: { label: '蓝牙版本', group: 'interfaces' },
  modem: { label: '蜂窝基带', group: 'interfaces' },
  modem_peak_dl_gbps: { label: '基带峰值下行', group: 'bandwidth', unit: 'Gbps' },
  supports_mmwave: { label: '5G 毫米波支持', group: 'interfaces' },
  instruction_set: { label: '指令集架构', group: 'engineering' },
  // 内存专业与装机高度
  jedec_speed_mts: { label: 'JEDEC 默认速率', group: 'bandwidth', unit: 'MT/s' },
  timings_primary: { label: '完整四维主时序', group: 'bandwidth' },
  trfc_ns_typ: { label: '典型 tRFC 刷新延迟', group: 'bandwidth', unit: 'ns' },
  vdd_v: { label: '核心电压 (VDD)', group: 'engineering', unit: 'V' },
  vddq_v: { label: '接口电压 (VDDQ)', group: 'engineering', unit: 'V' },
  pmic_unlocked: { label: '不锁压 PMIC', group: 'acceleration' },
  temp_sensor: { label: '板载温度传感器', group: 'engineering' },
  has_rgb: { label: 'RGB 灯效', group: 'engineering' },
  die_exact_model: { label: '精确颗粒代号', group: 'engineering' },
  die_type: { label: '颗粒类型', group: 'engineering' },
  die_manufacturer: { label: '颗粒晶圆厂', group: 'engineering' },
  buffered_type: { label: '缓冲/寄存类型', group: 'engineering' },
  ram_type: { label: '内存封装形态', group: 'engineering' },
  heatspreader: { label: '配备散热马甲', group: 'engineering' },
  // 主板供电、通道拆分与板载芯片
  vrm_vcore_phases: { label: 'VRM 核心供电相数', group: 'engineering' },
  vrm_drmos_amps: { label: 'DrMOS 单相电流', group: 'engineering', unit: 'A' },
  vrm_pwm_controller: { label: 'VRM PWM 主控', group: 'engineering' },
  pcb_layers: { label: 'PCB 电路板层数', group: 'engineering', unit: '层' },
  max_memory_oc_mts: { label: '最高超频内存速率', group: 'bandwidth', unit: 'MT/s' },
  pcie_m2_sharing_notes: { label: 'PCIe/M.2 通道共享说明', group: 'interfaces' },
  m2_cpu_lanes_detail: { label: 'M.2 CPU 直连明细', group: 'interfaces' },
  m2_heatsink_count: { label: '自带 M.2 散热片数', group: 'engineering' },
  rear_usb_detail: { label: '后置 I/O USB 明细', group: 'interfaces' },
  front_usb_headers: { label: '板载前置 USB 插针', group: 'interfaces' },
  pcie_slots_detail: { label: 'PCIe 扩展槽明细', group: 'interfaces' },
  lan_chip_model: { label: '有线网卡芯片', group: 'interfaces' },
  wifi_chip_model: { label: '无线网卡模块', group: 'interfaces' },
  wifi_channel_width_mhz: { label: 'Wi-Fi 最大频宽', group: 'bandwidth', unit: 'MHz' },
  audio_codec_exact: { label: '板载声卡芯片', group: 'interfaces' },
  debug_features: { label: '超频排障辅助', group: 'engineering' },
  eatx_width_mm: { label: 'E-ATX 实测板宽', group: 'engineering', unit: 'mm' },
  raid_support: { label: '硬件 RAID 支持', group: 'interfaces' },
  ecc_support: { label: 'ECC 内存支持', group: 'engineering' },
  cpu_power_connectors: { label: 'CPU 辅助供电接口', group: 'interfaces' },
  bios_flashback: { label: '无 U 刷写 BIOS', group: 'engineering' },
  back_connect: { label: '背插主板设计', group: 'engineering' },
  // 存储单双面、缓外与可靠性
  pcb_sidedness: { label: 'PCB 单/双面颗粒', group: 'engineering' },
  dram_size_mb: { label: '独立 DRAM 缓存', group: 'bandwidth', unit: 'MB' },
  hmb_supported: { label: 'HMB 主机内存缓冲', group: 'bandwidth' },
  random_4k_q1t1_read_mbs: { label: '4K Q1T1 随机读', group: 'bandwidth', unit: 'MB/s' },
  slc_cache_gb: { label: 'SLC 动态缓存容量', group: 'bandwidth', unit: 'GB' },
  sustained_write_after_slc_mbs: { label: '缓外直写持续速度', group: 'bandwidth', unit: 'MB/s' },
  recording_tech: { label: '磁记录技术', group: 'engineering' },
  helium_filled: { label: '充氦密封盘体', group: 'engineering' },
  max_operating_temp_c: { label: '最高工作温度', group: 'engineering', unit: '°C' },
  controller_channels: { label: '主控闪存通道数', group: 'bandwidth' },
  nand_layers: { label: '3D NAND 堆叠层数', group: 'engineering', unit: '层' },
  nand_manufacturer: { label: '闪存颗粒原厂', group: 'engineering' },
  newmaxx_tier: { label: 'NewMaxx 定位分级', group: 'engineering' },
  random_4k_read_iops: { label: '4K 随机读 IOPS', group: 'bandwidth', unit: 'K IOPS' },
  random_4k_write_iops: { label: '4K 随机写 IOPS', group: 'bandwidth', unit: 'K IOPS' },
  // 扩展卡 & 整机
  sriov_vf_count: { label: 'SR-IOV 虚拟功能数', group: 'acceleration', unit: 'VF' },
  it_mode_native: { label: '原生 HBA IT 直通模式', group: 'interfaces' },
  os_driver_compat: { label: '系统免驱兼容矩阵', group: 'interfaces' },
  active_cooling_required: { label: '需主动风道散热', group: 'engineering' },
  pd_passthrough_w: { label: '反向 PD 供电功率', group: 'interfaces', unit: 'W' },
  low_profile_bracket: { label: '标配半高短挡板', group: 'engineering' },
  max_drives_supported: { label: '最大支持硬盘数', group: 'interfaces' },
  queue_depth: { label: 'HBA 硬件队列深度', group: 'bandwidth' },
  port_config: { label: '端口拓扑配置', group: 'interfaces' },
  architecture: { label: '微架构代系', group: 'engineering' },
  ram_upgradable: { label: '内存可自行升级', group: 'engineering' },
  ram_spec: { label: '内存形态规格', group: 'bandwidth' },
  ram_slots_total: { label: '内存总插槽数', group: 'bandwidth' },
  m2_slots_total: { label: 'M.2 总扩展位', group: 'interfaces' },
  storage_slots: { label: '存储扩展槽位', group: 'interfaces' },
  display_spec: { label: '屏幕详细规格', group: 'engineering' },
  display_hz: { label: '屏幕刷新率', group: 'engineering', unit: 'Hz' },
  display_gamut_p3_pct: { label: '屏幕 DCI-P3 色域', group: 'engineering', unit: '%' },
  display_brightness_nits: { label: '屏幕亮度', group: 'engineering', unit: 'nit' },
  charger_watts: { label: '原装/PD 充电功率', group: 'engineering', unit: 'W' },
  noise_full_load_dba: { label: '满载实测噪音', group: 'engineering', unit: 'dBA' },
  sustained_combined_w: { label: '双烤持续性能释放', group: 'engineering', unit: 'W' },
  cooling_system: { label: '散热架构方案', group: 'engineering' },
  // 显示器专业色域、调光与接口带宽
  bit_depth: { label: '色彩位深', group: 'engineering' },
  srgb_pct: { label: 'sRGB 色域覆盖', group: 'engineering', unit: '%' },
  dci_p3_pct: { label: 'DCI-P3 色域覆盖', group: 'engineering', unit: '%' },
  adobe_rgb_pct: { label: 'AdobeRGB 色域覆盖', group: 'engineering', unit: '%' },
  delta_e_factory: { label: '出厂校色 ΔE', group: 'engineering' },
  static_contrast: { label: '静态原生对比度', group: 'engineering' },
  hdr_100pct_nits: { label: 'HDR 全屏持续亮度', group: 'engineering', unit: 'nit' },
  input_lag_ms: { label: '原生输入延迟', group: 'acceleration', unit: 'ms' },
  dimming_type: { label: '背光调光方式', group: 'engineering' },
  pwm_hz: { label: 'PWM 调光频率', group: 'engineering', unit: 'Hz' },
  hdmi_bandwidth_gbps: { label: 'HDMI 单口实测带宽', group: 'bandwidth', unit: 'Gbps' },
  dp_bandwidth_gbps: { label: 'DP 单口实测带宽', group: 'bandwidth', unit: 'Gbps' },
  hdmi_ports: { label: 'HDMI 接口明细', group: 'interfaces' },
  dp_ports: { label: 'DisplayPort 接口明细', group: 'interfaces' },
  usbc_pd_watts: { label: 'USB-C 反向供电', group: 'interfaces', unit: 'W' },
  kvm_switch: { label: '内置 KVM 切换器', group: 'interfaces' },
  vesa_mount: { label: 'VESA 壁挂孔距', group: 'engineering' },
  stand_adjustments: { label: '支架人体工学调节', group: 'engineering' },
  burn_in_warranty_years: { label: 'OLED 烧屏质保', group: 'engineering', unit: '年' },
  curved: { label: '曲面屏设计', group: 'engineering' },
  curvature_r: { label: '曲率半径', group: 'engineering' },
  built_in_speakers: { label: '内置扬声器', group: 'interfaces' },
  adaptive_sync: { label: '可变刷新率同步', group: 'acceleration' },
  viewing_angle: { label: '可视角度', group: 'engineering' },
  power_consumption_w: { label: '典型功耗', group: 'engineering', unit: 'W' },
  // 电源电气与线材
  rail_12v_amps: { label: '+12V 单路最大电流', group: 'engineering', unit: 'A' },
  rail_12v_watts: { label: '+12V 联合输出功率', group: 'engineering', unit: 'W' },
  cybenetics_eta: { label: 'Cybenetics ETA 转换', group: 'acceleration' },
  cybenetics_lambda: { label: 'Cybenetics Lambda 噪音', group: 'acceleration' },
  primary_capacitor_tier: { label: '主电容等级', group: 'engineering' },
  cable_gauge_awg: { label: '模组线材线径', group: 'engineering' },
  fan_bearing: { label: '风扇轴承类型', group: 'engineering' },
  zero_rpm_mode: { label: '低负载风扇启停', group: 'engineering' },
  atx_version: { label: 'ATX 规范版本', group: 'interfaces' },
  oem_manufacturer: { label: '代工厂 (OEM)', group: 'engineering' },
  platform_code: { label: '方案架构代号', group: 'engineering' },
  multi_rail: { label: '多路 +12V 架构', group: 'engineering' },
  molex_count: { label: '大 4-Pin (Molex) 数', group: 'interfaces' },
  // 机箱物理限位与冷排
  eatx_max_width_mm: { label: 'E-ATX 最大支持宽度', group: 'engineering', unit: 'mm' },
  max_gpu_thickness_slots: { label: '单卡显卡限厚', group: 'engineering', unit: '槽' },
  gpu_riser_pcie_gen: { label: '标配延长线 PCIe 代', group: 'interfaces' },
  radiator_top_mm: { label: '顶部最大冷排', group: 'engineering', unit: 'mm' },
  radiator_front_mm: { label: '前置最大冷排', group: 'engineering', unit: 'mm' },
  radiator_side_mm: { label: '侧面最大冷排', group: 'engineering', unit: 'mm' },
  radiator_rear_mm: { label: '后置最大冷排', group: 'engineering', unit: 'mm' },
  radiator_bottom_mm: { label: '底部最大冷排', group: 'engineering', unit: 'mm' },
  radiator_top_clearance_mm: { label: '顶部冷排净空厚度', group: 'engineering', unit: 'mm' },
  included_fans_count: { label: '出厂标配风扇数', group: 'engineering' },
  max_fans_count: { label: '机身最大风扇位', group: 'engineering' },
  front_panel_material: { label: '前面板进风材质', group: 'engineering' },
  side_panel_material: { label: '侧板材质', group: 'engineering' },
  case_material: { label: '机身主体材质', group: 'engineering' },
  psu_shroud: { label: '独立电源仓罩', group: 'engineering' },
  dust_filters: { label: '防尘网配置', group: 'engineering' },
  front_usbc_gbps: { label: '前置 USB-C 速率', group: 'interfaces', unit: 'Gbps' },
  front_panel_io: { label: '前置面板 I/O', group: 'interfaces' },
  psu_form_factor_support: { label: '兼容电源规格', group: 'interfaces' },
  drive_bays_35: { label: '3.5 寸硬盘位', group: 'interfaces' },
  drive_bays_25: { label: '2.5 寸硬盘位', group: 'interfaces' },
  expansion_slots: { label: 'PCIe 扩展槽位', group: 'interfaces' },
  // 散热器避让、热管、水泵与风扇
  ram_clearance_mm: { label: '内存马甲避让高度', group: 'engineering', unit: 'mm' },
  pcie_offset_clear: { label: '首槽 PCIe 偏移避让', group: 'engineering' },
  heatpipe_diameter_mm: { label: '热管管径', group: 'engineering', unit: 'mm' },
  coldplate_process: { label: '底座接触工艺', group: 'engineering' },
  total_rad_stack_mm: { label: '冷排+风扇总厚度', group: 'engineering', unit: 'mm' },
  fan_thickness_mm: { label: '标配风扇厚度', group: 'engineering', unit: 'mm' },
  pump_block_height_mm: { label: '水冷头高度', group: 'engineering', unit: 'mm' },
  tube_length_mm: { label: '水冷管长度', group: 'engineering', unit: 'mm' },
  pump_model: { label: '水泵方案型号', group: 'engineering' },
  fan_cfm_max: { label: '风扇最大风量', group: 'engineering', unit: 'CFM' },
  fan_static_pressure_mmh2o: { label: '风扇最大静压', group: 'engineering', unit: 'mmH₂O' },
  fan_rpm_min: { label: '风扇最低转速', group: 'engineering', unit: 'RPM' },
  noise_min_dba: { label: '最低噪音', group: 'engineering', unit: 'dBA' },
  noise_dba_min: { label: '最低噪音', group: 'engineering', unit: 'dBA' },
  noise_max_dba: { label: '满载噪音', group: 'engineering', unit: 'dBA' },
  leak_warranty_covered: { label: '水冷漏液赔付保障', group: 'engineering' },
  sockets: { label: '兼容扣具平台', group: 'interfaces' },
  // 变体 / 魔改专项补充键（覆盖全部 23 项 variant.delta_spec_json 键，彻底清零裸英文）
  base_convexity: { label: '底座凸度版本', group: 'engineering' },
  fan_model: { label: '标配风扇型号', group: 'engineering' },
  mount_type: { label: '支架 / 壁挂形态', group: 'engineering' },
  oem_channel: { label: 'OEM 渠道来源', group: 'engineering' },
  recommended_platform: { label: '推荐匹配平台', group: 'engineering' },
  region: { label: '发售版本地区', group: 'engineering' },
  tim_upgrade: { label: '升级导热介质', group: 'engineering' },
  chassis_color: { label: '机身外观配色', group: 'engineering' },
  contact_frame: { label: '配备防弯扣具', group: 'engineering' },
  controller_risk: { label: '主控已知风险', group: 'engineering' },
  cooling_mod: { label: '风道 / 散热改装', group: 'engineering' },
  dram_mb: { label: '独立 DRAM 缓存', group: 'bandwidth', unit: 'MB' },
  integrated_display: { label: '机箱内置副屏', group: 'engineering' },
  interconnect_note: { label: '多卡互联说明', group: 'interfaces' },
  mounting_offset_mm: { label: '冷头/扣具偏移量', group: 'engineering', unit: 'mm' },
  msrp_usd_delta: { label: '改配加价 (USD)', group: 'engineering', unit: 'USD' },
  oem_part_number: { label: 'OEM 原厂料号', group: 'engineering' },
  pwdis_3v3_pin: { label: '3.3V PWDIS 停转针脚', group: 'interfaces' },
  raid_compatible: { label: 'NAS / RAID 兼容性', group: 'interfaces' },
  refurbished_risk: { label: '翻新 / 清零风险警示', group: 'engineering' },
  side_fan_bracket: { label: '侧置风扇支架', group: 'engineering' },
  stand: { label: '标配底座形态', group: 'engineering' },
  stand_type: { label: '支架安装形式', group: 'engineering' },
}

export function specLabel(key) {
  return SPEC_META[key]?.label || key
}

export const EXPLICIT_FALSE_LABELS = {
  has_dram: '无独立缓存',
  hmb_supported: '无 HMB',
  power_loss_protection: '无掉电保护',
  ecc: '非 ECC',
  unlocked: '锁倍频',
  helium_filled: '空气盘',
  zero_rpm_mode: '无停转',
  leak_warranty_covered: '不含漏液赔付',
  ram_upgradable: '板载焊死',
  it_mode_native: '非原生 IT 模式',
  active_cooling_required: '被动散热可用',
  pmic_unlocked: '锁压 PMIC',
  kvm_switch: '无 KVM',
  curved: '直面屏',
  built_in_speakers: '无扬声器',
  heatsink_included: '无自带马甲',
  raid_compatible: '不兼容 RAID (SMR 风险)',
}

export function getEstimatedFieldSet(specs) {
  const set = new Set()
  if (!specs || typeof specs !== 'object') return set
  const raw = specs.estimated_fields
  if (Array.isArray(raw)) {
    for (const item of raw) {
      const k = String(item || '').trim()
      if (k) set.add(k)
    }
  } else if (typeof raw === 'string' && raw.trim()) {
    for (const part of raw.split(/[/,、\s]+/)) {
      const k = part.trim()
      if (k) set.add(k)
    }
  }
  if (String(specs.tdp_method || '').toLowerCase() === 'structural_class_calibrated') {
    set.add('max_tdp_watts')
  }
  return set
}

export function isSpecEstimated(specs, key) {
  return getEstimatedFieldSet(specs).has(key)
}

export function isStreetPriceEstimated(item) {
  const src = String(item?.specs?.price_source || item?.rawExtras?.price_source || '').toLowerCase()
  return src.includes('estimated')
}

export function isMsrpFxConverted(item) {
  const src = String(item?.specs?.msrp_cny_source || item?.rawExtras?.msrp_cny_source || '').toLowerCase()
  return src.startsWith('msrp_usd_fx')
}

export function formatSpecValue(key, value) {
  if (value === null || value === undefined || value === '') return '-'
  if (typeof value === 'boolean') {
    if (value) return '支持'
    return EXPLICIT_FALSE_LABELS[key] || '不支持'
  }
  if (Array.isArray(value)) return value.join(' / ')
  if (typeof value === 'object') return JSON.stringify(value)
  if (key === 'pcie_gen' && typeof value === 'number' && value >= 1 && value <= 7) {
    return `PCIe ${value}.0`
  }
  if (key === 'pcb_sidedness') {
    if (String(value).toLowerCase() === 'single') return '单面颗粒 (兼容轻薄本/PS5)'
    if (String(value).toLowerCase() === 'double') return '双面颗粒 (注意主板/笔记本空间)'
  }
  if (key === 'tdp_method') {
    const m = {
      structural_class_calibrated: '结构规格估算 (≈估算)',
      official_rated: '官方标称',
      nspr_calibrated: 'Noctua NSPR 标定',
    }
    if (m[String(value).toLowerCase()]) return m[String(value).toLowerCase()]
  }
  if (key === 'fp16_compute_basis') {
    const basisMap = {
      dense_tensor_fp32_acc: '稠密 Tensor (FP32 累加)',
      dense_tensor_fp16_acc: '稠密 Tensor (FP16 累加)',
      dense_matrix_tensor: '稠密矩阵 Tensor',
      dense_fp16_2x: '2× 速率稠密 FP16',
      dense_shader_fp16_1x: '1× 着色器稠密 FP16',
      dense_shader_fp16_2x: '2× 着色器稠密 FP16',
      dense_vector_fp16: '矢量单元稠密 FP16',
      dense_xmx_matrix: 'Intel XMX 矩阵稠密',
      sparse_tensor_2_4: '2:4 稀疏 Tensor',
      estimated_from_fp32: '基于 FP32 换算',
    }
    if (basisMap[String(value).toLowerCase()]) return basisMap[String(value).toLowerCase()]
  }
  if (key === 'cooling_type') {
    const coolMap = {
      dual_fan: '双风扇风冷',
      triple_fan: '三风扇风冷',
      single_fan: '单风扇风冷',
      passive: '被动无风扇 (服务器风道)',
      blower: '涡轮离心风道',
      flow_through: '双面穿透式风冷',
      sxm_server: 'SXM 服务器模组',
      oam_server: 'OAM 服务器模组',
      sxm_liquid_or_server: 'SXM 液冷 / 服务器风道',
      aio_liquid: '一体式水冷',
    }
    if (coolMap[String(value).toLowerCase()]) return coolMap[String(value).toLowerCase()]
  }
  if (key === 'capacity_tb' && typeof value === 'number' && value > 0 && value < 1) {
    const gb = Math.round(value * 1000)
    return `${gb.toLocaleString('en-US')} GB`
  }
  const unit = SPEC_META[key]?.unit
  if (unit && typeof value === 'number') {
    return `${value.toLocaleString('en-US')} ${unit}`
  }
  return String(value)
}

// 6 维语义指标着色：显存/核心蓝、带宽/频率青、AI/光追/编解码紫、功耗/散热橙、支持绿、魔改警示黄
const POWER_KEYS = new Set([
  'tdp_watts', 'peak_power_w', 'rated_watts', 'max_tdp_watts', 'pcie51_excursion',
  'efficiency_rating', 'cooling_type', 'power_connector', 'native_12v2x6_count', 'pcie_8pin_count',
])
const CAPACITY_KEYS = new Set([
  'vram_gb', 'vram_type', 'unified_memory_gb', 'capacity_gb', 'capacity_tb',
  'l2_cache_mb', 'l3_cache_mb', 'cores', 'threads', 'cuda_cores',
])

export function specValueTone(key, rawValue) {
  if (typeof rawValue === 'boolean') {
    return rawValue
      ? { color: 'var(--tx-success)', bg: 'var(--tx-success-soft)', pill: true }
      : { color: 'var(--tx-text-muted)', bg: 'var(--tx-surface-sub)', pill: true }
  }
  if (POWER_KEYS.has(key)) return { color: 'var(--tx-orange)' }
  if (CAPACITY_KEYS.has(key)) return { color: 'var(--tx-accent)' }
  const group = SPEC_META[key]?.group || 'engineering'
  if (group === 'bandwidth') return { color: 'var(--tx-cyan)' }
  if (group === 'acceleration') return { color: 'var(--tx-purple)' }
  if (group === 'interfaces') return { color: 'var(--tx-accent)' }
  return { color: 'var(--tx-text)' }
}

// 统一空值 / 零值占位 / 无意义字符串过滤器（表格、卡片、详情抽屉单一真源）
export const ZERO_UNCOLLECTED_KEYS = new Set([
  'fp4_tops', 'fp8_tops', 'fp16_tflops', 'fp32_tflops', 'fp64_tflops', 'npu_tops',
  'radiator_mm', 'hdr_peak_nits', 'dimming_zones', 'sustained_5w_score', 'peak_power_w',
  'l3_cache_mb', 'l2_cache_mb', 'slc_cache_mb', 'pcie_lanes', 'pcie_gen', 'm2_slots',
  'nvenc_count', 'native_12vhpwr_count', 'native_12v2x6_count', 'pcie_8pin_count',
  'length_mm', 'slot_width', 'cuda_cores', 'memory_channels', 'max_memory_channels',
  'unified_memory_gb', 'system_ram_gb', 'pcie_x16_slots', 'internal_25_bays', 'internal_35_bays',
])

const PLACEHOLDER_STRINGS = new Set([
  'none', 'n/a', 'na', 'null', 'unknown', 'undisclosed', 'no gpu',
  'none (no 3d gpu)', 'none (avx2)', '不支持', '不支持 (avx2)',
  '无', '无硬件光追', '无现代硬编', '无专用矩阵单元',
  'sdr only', 'sdr only (no hdr)', '?',
])

export function isMeaningfulSpecValue(key, val) {
  if (val === null || val === undefined || val === '') return false
  if (typeof val === 'number' && val === 0 && ZERO_UNCOLLECTED_KEYS.has(key)) return false
  if (typeof val === 'string') {
    const norm = val.trim().toLowerCase()
    if (!norm || PLACEHOLDER_STRINGS.has(norm)) return false
  }
  return true
}

const WORD_CORE_MAP = {
  single: 1,
  dual: 2,
  tri: 3,
  triple: 3,
  quad: 4,
  penta: 5,
  hexa: 6,
  hepta: 7,
  octa: 8,
  nona: 9,
  deca: 10,
  dodeca: 12,
  hexadeca: 16,
}

function sumPlusExpr(expr) {
  let total = 0
  for (const part of String(expr).split('+')) {
    const n = Number.parseInt(part.replace(/[^0-9]/g, ''), 10)
    if (n > 0 && n <= 64) total += n
  }
  return total
}

function parseMulCoreSum(source) {
  let mulSum = 0
  let mulCount = 0
  for (const m of source.matchAll(/(?:^|[\s+,/:(])(\d{1,2})\s*[×xX*]\s*(?=[A-Za-z]|\d+(?:\.\d+)?\s*[GM]Hz)/g)) {
    const n = Number.parseInt(m[1], 10)
    if (n > 0 && n <= 64) {
      mulSum += n
      mulCount++
    }
  }
  if (mulSum > 0) {
    // 仅当存在明确单核微架构（如 Cortex-X4 + 4×Cortex-A720 + 3×Cortex-A520）省略 "1×" 时补 +1
    const segments = source.split('+').map((s) => s.trim()).filter(Boolean)
    if (segments.length > mulCount) {
      for (const seg of segments) {
        if (!/\d+\s*[×xX*]/.test(seg) && /\bCortex-X\d+\b/i.test(seg)) {
          mulSum += 1
        }
      }
    }
    if (mulSum <= 64) return mulSum
  }
  return 0
}

// 高精度提炼手机/边缘 SoC 的物理核心总数（覆盖全库 771 颗 SoC 的全部真实写法）
export function deriveSocCoreCount(cpuCluster) {
  if (!cpuCluster || typeof cpuCluster !== 'string') return 0
  const text = cpuCluster.replace(/\{[^}]*\}/g, ' ').trim()
  if (!text) return 0
  if (/\bDMIPS\b/i.test(text) && !/core|×|x/i.test(text)) return 0

  // 1) 显式总核数括号形式：如 "HiSilicon + Taishan 1+3+4 (8) cores: ..."
  const explicitTotal = text.match(/(?:\d+\s*\+\s*)+\d+\s*\((\d{1,2})\)\s*cores?\b/i)
  if (explicitTotal) {
    const n = Number.parseInt(explicitTotal[1], 10)
    if (n > 0 && n <= 64) return n
  }

  // 2) "NC/MT" 缩写：如 "16C/32T Zen 5", "8C/16T Zen 4"
  const ctMatch = text.match(/\b(\d{1,2})C\s*\/\s*\d{1,2}T\b/i)
  if (ctMatch) {
    const n = Number.parseInt(ctMatch[1], 10)
    if (n > 0 && n <= 64) return n
  }

  // 3) 复合加式后接 × 或 cores：如 "(2+2)+4×Cortex-A76", "4+4×Cortex-A73", "2+6×... (2×A76)+(6×A55)", "1 + 3 + 4 cores", "4 + 4 cores"
  const groupedPrefix = text.match(/\(\s*(\d{1,2}\s*\+\s*\d{1,2})\s*\)\s*\+\s*(\d{1,2})\s*[×xX*]/)
  if (groupedPrefix) {
    const n = sumPlusExpr(groupedPrefix[1]) + Number.parseInt(groupedPrefix[2], 10)
    if (n > 0 && n <= 64) return n
  }
  const plusCluster = text.match(/(?:^|[\s:(])(\d{1,2}(?:\s*\+\s*\d{1,2})+)\s*(?:cores?\b|[×xX*])/i)
  if (plusCluster) {
    const n = sumPlusExpr(plusCluster[1])
    if (n > 0 && n <= 64) return n
  }

  // 4) 先在剥离括号后的主串里统计 "N×架构" 求和（防括号详情重复计核），若主串无 "N×" 则回退至原文（支持 "Kryo + (1×X2 + 3×A710 + 4×A510)"）
  const stripped = text.replace(/\([^)]*\)/g, ' ')
  const strippedMul = parseMulCoreSum(stripped)
  if (strippedMul > 0) return strippedMul
  const fullMul = parseMulCoreSum(text)
  if (fullMul > 0) return fullMul

  // 5) 隔词多簇：如 "Kryo 4 Gold + 4 Silver cores"
  let namedClusterSum = 0
  for (const m of stripped.matchAll(/\b(\d{1,2})\s+(?:Gold|Silver|Prime|Big|Little|Performance|Efficiency|Large|Small)\b/gi)) {
    const n = Number.parseInt(m[1], 10)
    if (n > 0 && n <= 32) namedClusterSum += n
  }
  if (namedClusterSum > 0) return namedClusterSum

  // 6) 先剔除睿频说明子句（如 single-core / dual-core boost），在主干中依次查英文倍词与数字核数，再回退完整文本
  const boostCoreRe = /(?:(?:single|dual|tri|triple|quad|\d{1,2})\s*-?\s*(?:cores?\s*)?(?:and|&|\/|or)\s*)*(?:single|dual|tri|triple|quad|\d{1,2})\s*-?\s*cores?\s+(?:boost|turbo|load|peak|clock)/gi
  const noBoostStripped = stripped.replace(boostCoreRe, ' ')
  const noBoostText = text.replace(boostCoreRe, ' ')

  const matchWordSum = (src) => {
    let total = 0
    for (const m of src.matchAll(/(?:^|[\s+,(/-]|Hz)(single|dual|tri|triple|quad|penta|hexa|hepta|octa|nona|deca|dodeca|hexadeca)\s*-?\s*cores?/gi)) {
      total += WORD_CORE_MAP[m[1].toLowerCase()] || 0
    }
    return total > 0 && total <= 64 ? total : 0
  }
  const matchNumSum = (src) => {
    let total = 0
    for (const m of src.matchAll(/(?:^|[\s+,(/-]|Hz)(\d{1,2})\s*-?\s*cores?\b/gi)) {
      const n = Number.parseInt(m[1], 10)
      if (n > 0 && n <= 64) total += n
    }
    return total > 0 && total <= 64 ? total : 0
  }
  const primarySum = matchWordSum(noBoostStripped) || matchNumSum(noBoostStripped)
  if (primarySum > 0) return primarySum
  const fallbackSum = matchWordSum(noBoostText) || matchNumSum(noBoostText)
  if (fallbackSum > 0) return fallbackSum

  // 8) 单核历史架构兜底：如 "ARM926EJ-S @ 416MHz" / "ARM7EJ @ 52MHz" / "Cortex-A8 @ 600MHz"
  if (!text.includes('+') && /\b(?:ARM7|ARM9|ARM11)[A-Z0-9-]*|\b(?:Cortex-A8|Cortex-A5|XScale|Scorpion|StrongARM)\b/i.test(text)) {
    return 1
  }
  return 0
}

// 为硬件图谱卡片 & 天梯行生成多色语义规格胶囊（全 18 品类覆盖，零裸英文溢出）
export function buildBriefSpecChips(item) {
  const s = item?.specs || {}
  const cat = item?.category || ''
  const isGpu = ['gpu', 'desktop_gpu', 'laptop_gpu', 'ai_gpu', 'workstation_gpu'].includes(cat)
  const isCpu = ['cpu', 'desktop_cpu', 'laptop_cpu', 'server_cpu'].includes(cat)
  const isSoc = ['mobile_soc', 'phone_soc', 'edge_soc'].includes(cat)
  const chips = []
  if (isGpu || cat === 'device') {
    if (s.vram_gb) chips.push({ text: `${s.vram_gb}GB ${s.vram_type || ''}`.trim(), tone: 'accent' })
    else if (s.unified_memory_gb) chips.push({ text: `统一 ${s.unified_memory_gb}GB`, tone: 'accent' })
    if (s.memory_bandwidth_gbs) chips.push({ text: `${s.memory_bandwidth_gbs} GB/s`, tone: 'cyan' })
    if (s.fp4_tops) chips.push({ text: `FP4 ${s.fp4_tops}T`, tone: 'purple' })
    else if (s.fp16_tflops) chips.push({ text: `FP16 ${s.fp16_tflops}T`, tone: 'purple' })
    else if (s.fp32_tflops) chips.push({ text: `FP32 ${s.fp32_tflops}T`, tone: 'purple' })
    if (isMeaningfulSpecValue('pcie_gen', s.pcie_gen)) {
      const pcieText = formatSpecValue('pcie_gen', s.pcie_gen).split(' ').slice(0, 2).join(' ')
      chips.push({ text: pcieText, tone: 'neutral' })
    }
  } else if (isCpu) {
    if (s.cores) chips.push({ text: `${s.cores}C/${s.threads || s.cores}T`, tone: 'accent' })
    if (s.l3_cache_mb) chips.push({ text: `L3 ${s.l3_cache_mb}MB`, tone: 'cyan' })
    if (s.boost_clock_ghz) chips.push({ text: `${s.boost_clock_ghz} GHz`, tone: 'purple' })
    if (s.socket) chips.push({ text: s.socket, tone: 'orange' })
  } else if (isSoc) {
    const coreCnt = Number(s.cores) > 0 ? Number(s.cores) : deriveSocCoreCount(s.cpu_cluster)
    if (coreCnt > 0) chips.push({ text: `${coreCnt}核`, tone: 'accent' })
    if (isMeaningfulSpecValue('gpu_model', s.gpu_model)) chips.push({ text: String(s.gpu_model).slice(0, 18), tone: 'cyan' })
    if (s.npu_tops) chips.push({ text: `NPU ${s.npu_tops}T`, tone: 'purple' })
    if (s.sustained_5w_score) chips.push({ text: `5W稳态 ${s.sustained_5w_score}`, tone: 'cyan' })
    if (isMeaningfulSpecValue('process_nm', s.process_nm)) chips.push({ text: s.process_nm, tone: 'neutral' })
  } else if (cat === 'monitor') {
    if (s.size_inch) chips.push({ text: `${s.size_inch}"`, tone: 'accent' })
    if (s.resolution) chips.push({ text: String(s.resolution).split(' ')[0], tone: 'cyan' })
    if (s.refresh_hz) chips.push({ text: `${s.refresh_hz}Hz`, tone: 'purple' })
    if (s.panel_type) chips.push({ text: String(s.panel_type).slice(0, 12), tone: 'neutral' })
  } else if (cat === 'psu') {
    if (s.rated_watts) chips.push({ text: `${s.rated_watts}W`, tone: 'orange' })
    if (s.efficiency_rating) chips.push({ text: s.efficiency_rating, tone: 'accent' })
    if (s.spl_tier) chips.push({ text: `SPL ${s.spl_tier}`, tone: 'purple' })
    else if (s.atx_standard) chips.push({ text: s.atx_standard, tone: 'cyan' })
  } else if (cat === 'pc_case') {
    if (s.form_factor) chips.push({ text: s.form_factor, tone: 'accent' })
    if (s.volume_liters) chips.push({ text: `${s.volume_liters}L`, tone: 'cyan' })
    if (s.max_gpu_length_mm) chips.push({ text: `限长 ${s.max_gpu_length_mm}mm`, tone: 'purple' })
  } else if (cat === 'cooler') {
    const estTdp = isSpecEstimated(s, 'max_tdp_watts')
    if (s.cooler_type) chips.push({ text: s.cooler_type, tone: 'accent' })
    if (s.max_tdp_watts) chips.push({ text: `解热 ${estTdp ? '≈' : ''}${s.max_tdp_watts}W`, tone: 'orange' })
    if (s.radiator_mm) chips.push({ text: `${s.radiator_mm}冷排`, tone: 'cyan' })
    else if (s.height_mm) chips.push({ text: `高 ${s.height_mm}mm`, tone: 'cyan' })
  } else if (cat === 'motherboard') {
    if (s.socket) chips.push({ text: s.socket, tone: 'accent' })
    if (s.chipset) chips.push({ text: s.chipset, tone: 'cyan' })
    if (isMeaningfulSpecValue('pcie_bifurcation', s.pcie_bifurcation)) chips.push({ text: `拆分 ${s.pcie_bifurcation}`, tone: 'purple' })
    else if (s.lan_wifi) chips.push({ text: String(s.lan_wifi).split('+')[0].trim(), tone: 'purple' })
  } else if (cat === 'storage') {
    if (s.capacity_tb) chips.push({ text: formatSpecValue('capacity_tb', s.capacity_tb), tone: 'accent' })
    if (s.seq_read_mbs) chips.push({ text: `读 ${s.seq_read_mbs} MB/s`, tone: 'cyan' })
    if (s.interface) chips.push({ text: s.interface, tone: 'purple' })
  } else if (cat === 'ram') {
    if (s.capacity_gb) chips.push({ text: `${s.capacity_gb}GB`, tone: 'accent' })
    if (s.speed_mts) chips.push({ text: `${s.speed_mts} MT/s`, tone: 'cyan' })
    if (s.cas_latency) chips.push({ text: `CL${s.cas_latency}`, tone: 'purple' })
  } else if (cat === 'expansion') {
    if (s.expansion_type) chips.push({ text: s.expansion_type, tone: 'accent' })
    if (s.interface) chips.push({ text: s.interface, tone: 'cyan' })
    if (s.bandwidth_gbps) chips.push({ text: `${s.bandwidth_gbps} Gbps`, tone: 'purple' })
  } else {
    for (const [k, v] of Object.entries(s)) {
      if (k === 'estimated_fields' || k === 'tdp_method' || k === 'price_source' || k === 'msrp_cny_source') continue
      if (!isMeaningfulSpecValue(k, v) || v === false) continue
      chips.push({ text: `${specLabel(k).slice(0, 6)} ${formatSpecValue(k, v)}`, tone: 'cyan' })
      if (chips.length >= 3) break
    }
  }
  return chips.slice(0, 3)
}

export function groupItemSpecs(specs = {}) {
  const buckets = {}
  for (const g of SPEC_GROUPS) buckets[g.key] = []
  const sourceSpecs = specs || {}
  const estimatedSet = getEstimatedFieldSet(sourceSpecs)
  const hasExplicitCores = Number(sourceSpecs.cores) > 0
  if (!hasExplicitCores && sourceSpecs.cpu_cluster) {
    const derivedCores = deriveSocCoreCount(sourceSpecs.cpu_cluster)
    if (derivedCores > 0) {
      buckets.engineering.push({
        key: 'cores',
        label: specLabel('cores'),
        rawValue: derivedCores,
        value: formatSpecValue('cores', derivedCores),
        tone: specValueTone('cores', derivedCores),
        derivedFromCluster: true,
        isEstimated: false,
      })
    }
  }
  for (const [key, val] of Object.entries(sourceSpecs)) {
    if (key === 'estimated_fields' || key === 'tdp_method' || key === 'price_source' || key === 'msrp_cny_source') continue
    if (!isMeaningfulSpecValue(key, val)) continue
    if (val === false && !EXPLICIT_FALSE_LABELS[key]) continue
    const groupKey = SPEC_META[key]?.group || 'engineering'
    buckets[groupKey].push({
      key,
      label: specLabel(key),
      rawValue: val,
      value: formatSpecValue(key, val),
      tone: specValueTone(key, val),
      isEstimated: estimatedSet.has(key),
    })
  }
  return SPEC_GROUPS
    .map((g) => ({ ...g, rows: buckets[g.key] }))
    .filter((g) => g.rows.length > 0)
}
