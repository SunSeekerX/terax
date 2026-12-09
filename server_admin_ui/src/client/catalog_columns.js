// TeraX 品类自适应复合合并列引擎（复合堆叠列 + 全参数直出设计）
import { EXPLICIT_FALSE_LABELS, SPEC_META, deriveSocCoreCount, formatSpecValue, getEstimatedFieldSet, isMeaningfulSpecValue, specLabel, specValueTone } from './specLabels.js'

const BENCHMARK_LABELS = {
  timespy: 'TimeSpy',
  timespy_graphics: 'TimeSpy',
  '3dmark_timespy_graphics': 'TimeSpy',
  '3dmark_time_spy_graphics': 'TimeSpy',
  '3dmark_time_spy': 'TimeSpy',
  timespy_extreme: 'TS Ext',
  '3dmark_timespy_extreme': 'TS Ext',
  steel_nomad: 'SteelNomad',
  '3dmark_steel_nomad': 'SteelNomad',
  '3dmark_port_royal': 'PortRoyal',
  '3dmark_speed_way': 'SpeedWay',
  '3dmark_fire_strike': 'FireStrike',
  '3dmark_wle': '3DM WLE',
  antutu_v10: '安兔兔v10',
  blender_opendata_gpu: 'Blender',
  blender_opendata_cpu: 'Blender',
  blender_opendata: 'Blender',
  llm_llama3_8b_q4_tps: 'L3-8B Q4',
  llm_llama3_70b_q4_tps: 'L3-70B Q4',
  gn_cooler_delta_c_200w: 'GN 200W温差',
  gn_cooler_delta_c_250w: 'GN 250W温差',
  gn_cooler_delta_c_250w_lga1700: 'GN 250W温差',
  gn_cooler_delta_c_276w_am5: 'GN 276W温差',
  gn_cooler_delta_c_157w_am5: 'GN 157W温差',
  gn_case_cpu_delta_c_27dba: 'GN机箱CPU温差',
  gn_case_gpu_delta_c_27dba: 'GN机箱GPU温差',
  psu_efficiency_avg_pct: '平均转换率',
  psu_noise_avg_dba: '平均噪音',
  cinebench_r23_multi: 'CB23多',
  cinebench_r23_single: 'CB23单',
  llamacpp_dgx_spark_official: 'llama.cpp',
  llamacpp_d16578_cuda: 'llama.cpp',
  llamacpp_d4167_metal_fa: 'Metal FA',
  llamacpp_d16578_metal: 'Metal MoE',
  llamacpp_d16578_rocm: 'ROCm MoE',
  llama_q4: 'Llama Q4',
  llama_q8: 'Llama Q8',
  llama_cpp_llama2_7b_q4_0: 'L2-7B Q4',
  llama_cpp_llama2_7b_q8_0: 'L2-7B Q8',
  llama_cpp_llama2_7b_f16: 'L2-7B F16',
  llama_cpp_qwen14b_q4: 'Qwen14B',
  llama_cpp_qwen32b_q4: 'Qwen32B',
  llama_cpp_qwen2_7b_q8_0: 'Qwen7B',
  llama_cpp_qwen3_30b_a3b_q8_0: 'Qwen30B',
  llama_cpp_gpt_oss_120b_mxfp4: 'GPT120B',
  llama_cpp_gpt_oss_20b_mxfp4: 'GPT20B',
  llama_cpp_gemma3_4b_q4_0: 'Gemma3 4B',
  llama_cpp_glm47_30b_a3b_q8_0: 'GLM4.7 30B',
  llama_cpp_qwen3_next_80b_a3b_mxfp4: 'Qwen3 80B',
  llama_cpp_qwen35_35b_a3b_q4: 'Qwen3.5 35B',
  llama_cpp_qwen35_122b_a10b_q4: 'Qwen3.5 122B',
  llama_cpp_gpt_oss_20b_q4: 'GPT20B Q4',
  llama_cpp_gpt_oss_120b_q4: 'GPT120B Q4',
  llama_cpp_nemotron_h_4b_q4: 'Nemotron 4B',
  llama_cpp_nemotron_h_120b_a12b_mxfp4: 'Nemotron 120B',
  llama_cpp_qwen25_32b_q4: 'Qwen2.5 32B',
  llama_cpp_deepseek_r1_671b_q4: 'DS-R1 671B',
  llama_cpp_deepseek_r1_671b_fp4: 'DS-R1 FP4',
  cyberpunk2077_1080p_low: '2077 1080P',
  cyberpunk2077_800p_deck: '2077 800P',
  cb24_multi: 'CB24多',
  cb24_single: 'CB24单',
  cinebench_r24_multi: 'CB24多',
  cinebench_r24_single: 'CB24单',
  cb23_multi: 'CB23多',
  cb23_single: 'CB23单',
  geekbench6_multi: 'GB6多',
  geekbench6_single: 'GB6单',
  passmark: 'PassMark',
  passmark_cpu_mark: 'PM多核',
  passmark_single_thread: 'PM单核',
  spec_cpu2006: 'SPEC06',
  historical_mips: 'MIPS',
  peak_fp64_gflops: 'FP64',
  display_peak_nits_hdr: 'HDR峰值',
  display_gtg_response_ms: 'GTG',
  display_dci_p3_pct: 'DCI-P3',
  crystal_seq_read: '顺读',
  crystal_seq_write: '顺写',
  crystaldiskmark_seq_read: '顺读',
  crystaldiskmark_seq_write: '顺写',
  crystaldiskmark_4k_q1t1_read: 'Q1T1 4K读',
  sustained_write_post_slc: '缓外直写',
  display_input_lag_ms: '输入延迟',
  backblaze_annual_afr: 'Backblaze AFR',
  random_4k_read_iops: '4K随机',
  hba_random_4k_iops: 'HBA 4K',
  aida64_memory_read: 'AIDA读',
  aida64_memory_latency: '内存延迟',
  theoretical_bandwidth_gbps: '理论带宽',
  effective_bandwidth_gbps: '实测带宽',
  pcie_aggregate_throughput: 'PCIe吞吐',
  egpu_cuda_h2d_transfer: 'CUDA传输',
  iperf3_tcp_throughput: 'iPerf3',
  psu_12v_load_reg_pct: '12V稳压',
  psu_12v_ripple_mv: '12V纹波',
  psu_noise_dba: '满载噪音',
  psu_holdup_ms: '保持时间',
  official_rated_tdp: '实测TDP',
  noctua_nspr: 'NSPR',
  stream_triad_bw: 'STREAM带宽',
  backblaze_lifetime_afr: '年故障率AFR',
  soc_gpu_sustained: 'GPU稳态',
  llama_cpp_llama3_70b_q4: 'L3-70B Q4',
  llama_cpp_llama3_8b_q4: 'L3-8B Q4',
  spec_cpu2000: 'SPEC00',
  spec95: 'SPEC95',
  historical_mflops: 'MFLOPS',
  historical_ips: 'IPS',
  historical_ops: 'OPS',
  vax_mips: 'VAX MIPS',
  peak_fp32_gflops: 'FP32',
}

const COMPACT_BADGE_LABELS = {
  encode_av1: 'AV1编',
  decode_av1: 'AV1解',
  av1_decode: 'AV1解',
  decode_422_10bit: '4:2:2',
  quicksync_422_10bit: 'QSV 4:2:2',
  supports_bf16: 'BF16',
  supports_flash_attn2: 'FA2',
  avx512_support: 'AVX-512',
  amx_support: 'AMX矩阵',
  has_3d_vcache: '3D缓存',
  hardware_raytracing: '硬光追',
  ecc: 'ECC',
  on_die_ecc: '片内ECC',
  sideband_ecc: '边带ECC',
  pmic_on_dimm: 'PMIC',
  registered_rcd: 'RCD',
  bdiefinder_verified: 'B-Die认证',
  has_dram: '独立缓存',
  nvlink_support: 'NVLink',
  power_sync: '联动供电',
  supports_back_connect_mobo: '支持背插',
  has_lcd: '带LCD屏',
  fanless: '无风扇',
  hot_plug_support: '热插拔',
  power_loss_protection: '掉电保护',
  unlocked: '不锁倍频',
  hmb_supported: 'HMB缓存',
  helium_filled: '充氦盘',
  zero_rpm_mode: '风扇启停',
  pcie_offset_clear: 'PCIe避让',
  leak_warranty_covered: '漏液赔付',
  kvm_switch: '内置KVM',
  ram_upgradable: '内存可换',
  it_mode_native: '原生IT直通',
  active_cooling_required: '需主动散热',
  pmic_unlocked: 'PMIC不锁压',
  temp_sensor: '温感',
  has_rgb: 'RGB',
  bios_flashback: '无U刷BIOS',
  resizable_bar: 'ReBAR',
  supports_mmwave: '毫米波',
  back_connect: '背插',
  ecc_support: '支持ECC',
  raid_support: '硬件RAID',
  low_profile_bracket: '配半高挡板',
  multi_rail: '多路+12V',
  contact_frame: '防弯扣具',
  pwdis_3v3_pin: '3.3V停转针',
  raid_compatible: '兼容RAID',
}

export function formatBenchmarkUnit(unit) {
  if (!unit) return ''
  const u = String(unit).trim()
  const map = {
    mb_s: 'MB/s',
    tok_s: 'tok/s',
    k_iops: 'K IOPS',
    samples_min: 'samples/min',
    pct: '%',
    nits: 'nit',
    fps: 'FPS',
    pts: 'pts',
  }
  return map[u.toLowerCase()] || u
}

const BENCHMARK_SCENARIO_LABELS = {
  default: '默认场景',
  single: '单路单卡',
  peak: '峰值性能',
  q8t1_1m: 'Q8T1 顺序 1M',
  q1t1_4k: 'Q1T1 4K 随机',
  q32t16: 'Q32T16 满队列',
  direct_nand_write: '缓外直写',
  median_all_scenes: '全场景中位数',
  hdr_peak_2pct: 'HDR 2% 窗口峰值',
  hdr_peak_10pct: 'HDR 10% 窗口峰值',
  hdr_peak_100pct: 'HDR 100% 全屏亮度',
  hdr_peak_spec: 'HDR 标称峰值',
  native_max_hz: '原生最高刷新率',
  tg128: '生成 tg128',
  tg128_metal: 'Metal 生成 tg128',
  '35dba_noise_normalized': '35 dBA 等噪温差',
  '25dba_noise_normalized': '25 dBA 静音温差',
  '27dba_noise_normalized': '27 dBA 机箱等噪',
  '100pct_fan': '满速风扇温差',
  full_load_12v: '+12V 满载实测',
  peak_to_peak_12v: '+12V 峰峰值偏差',
  avg_acoustic: '平均声学噪音',
  full_load_holdup: '满载掉电保持',
  mtu_9000_multi_stream: 'MTU 9000 多流吞吐',
}

// 新记录保留完整场景；仅兼容旧工具摘要键或已知场景的来源后缀。
function parseBenchmarkScenario(scenario, source) {
  const value = String(scenario || '').trim()
  const hashSeparator = value.lastIndexOf('__src_')
  if (hashSeparator > 0 && /^src_[a-f0-9]{32}(?:_[1-9]\d*)?$/.test(value.slice(hashSeparator + 2))) {
    return { base: value.slice(0, hashSeparator), sourceTag: value.slice(hashSeparator + 2) }
  }
  const separator = value.indexOf('__')
  if (separator > 0 && separator < value.length - 2) {
    const base = value.slice(0, separator)
    const sourceTag = value.slice(separator + 2)
    const sourceName = String(source || '').trim()
    const legacySourceTag = (sourceName.toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '') || 'alt').slice(0, 48)
    if (Object.hasOwn(BENCHMARK_SCENARIO_LABELS, base.toLowerCase()) && (!sourceName || sourceTag === legacySourceTag)) {
      return { base, sourceTag }
    }
  }
  return { base: value, sourceTag: '' }
}

export function formatBenchmarkScenario(scenario, source) {
  const { base, sourceTag } = parseBenchmarkScenario(scenario, source)
  const label = base ? BENCHMARK_SCENARIO_LABELS[base.toLowerCase()] || base : BENCHMARK_SCENARIO_LABELS.default
  return sourceTag ? `${label} (${sourceTag})` : label
}

export function resolveBenchmarkLabel(suite) {
  if (BENCHMARK_LABELS[suite]) return BENCHMARK_LABELS[suite]
  return String(suite || '')
    .replace(/^3dmark_/i, '')
    .replace(/^llama_cpp_/i, '')
    .replace(/^crystaldiskmark_/i, '')
    .replace(/^passmark_/i, 'PM ')
    .replace(/_/g, ' ')
    .slice(0, 10)
}

const COMPACT_LABELS = {
  vram_gb: '显存',
  vram_type: '颗粒',
  vram_bus_width_bit: '位宽',
  vram_speed_gbps: '速率',
  memory_bandwidth_gbs: '带宽',
  pcie_bandwidth_gbs: '接口带宽',
  bandwidth_gbps: '总带宽',
  effective_bandwidth_gbps: '实测带宽',
  cuda_cores: '流处理',
  cores: '核心',
  threads: '线程',
  boost_clock_ghz: '加速',
  base_clock_ghz: '基础',
  boost_clock_mhz: '加速',
  base_clock_mhz: '基础',
  l2_cache_mb: 'L2缓存',
  l3_cache_mb: 'L3缓存',
  compute_capability: '算力代',
  rt_core_gen: '光追核',
  tensor_core_gen: '矩阵核',
  fp16_tflops: 'FP16',
  fp32_tflops: 'FP32',
  fp64_tflops: 'FP64',
  fp8_tops: 'FP8',
  fp4_tops: 'FP4',
  int8_tops: 'INT8',
  npu_tops: 'NPU',
  supports_bf16: 'BF16',
  supports_flash_attn2: 'FA2',
  dlss_gen: '超分/帧生',
  nvenc_count: '编码器',
  nvenc_gen: '编解码',
  media_engines: '媒体核',
  decode_422_10bit: '4:2:2硬解',
  quicksync_422_10bit: 'QSV 4:2:2',
  encode_av1: 'AV1编码',
  decode_av1: 'AV1解码',
  av1_decode: 'AV1解码',
  avx512_support: 'AVX-512',
  has_3d_vcache: '3D缓存',
  pcie_gen: '总线',
  pcie_interface: '总线',
  pcie_lanes: '直出通道',
  display_outputs: '输出',
  power_connector: '供电口',
  nvlink_support: '互联',
  cooling_type: '散热',
  slot_width: '厚度',
  length_mm: '长度',
  height_mm: '高度',
  socket: '插槽',
  chipset: '芯片组',
  form_factor: '板型',
  vrm_phases: '供电',
  memory_type: '内存',
  memory_channels: '通道',
  memory_slots: '槽数',
  max_memory_gb: '上限',
  max_memory_speed: '超频',
  pcie_x16_slots: 'x16槽',
  pcie_bifurcation: '拆分',
  m2_slots: 'M.2',
  usb_ports: 'USB',
  lan_wifi: '网卡',
  igpu_model: '核显',
  cpu_cluster: 'CPU簇',
  gpu_model: 'GPU核',
  process_nm: '制程',
  sustained_5w_score: '5W稳态',
  peak_power_w: '峰值',
  memory_spec: '内存',
  modem_5g: '基带',
  wifi_standard: '无线',
  storage_standard: '闪存',
  usb_standard: 'USB',
  video_encode_max: '视频录制',
  hardware_raytracing: '硬件光追',
  capacity_gb: '容量',
  capacity_tb: '容量',
  speed_mts: '速率',
  cas_latency: '时序CL',
  timings: '时序',
  first_word_latency_ns: '首字延迟',
  die_vendor: '颗粒',
  expo_xmp: '超频',
  ecc: 'ECC',
  sticks: '套条',
  voltage_v: '电压',
  bandwidth_dual_gbs: '双通带宽',
  controller: '主控',
  nand_type: '闪存',
  has_dram: '独立缓存',
  seq_read_mbs: '顺读',
  seq_write_mbs: '顺写',
  random_4k_iops: '4K IOPS',
  tbw: '耐久',
  interface: '接口',
  power_loss_protection: '掉电保护',
  rated_watts: '额定',
  efficiency_rating: '认证',
  atx_standard: '规范',
  modular: '模组',
  native_12v2x6_count: '12V-2x6',
  native_12vhpwr_count: '12VHPWR',
  connector_16pin_type: '16Pin口',
  pcie_8pin_count: '8-Pin',
  pcie51_excursion: '瞬时峰值',
  cooler_type: '类型',
  radiator_mm: '冷排',
  max_tdp_watts: '解热',
  fan_rpm_max: '转速',
  noise_dba_max: '噪音',
  supported_sockets: '扣具',
  supported_mobo: '兼容主板',
  max_gpu_length_mm: '显卡限长',
  max_cooler_height_mm: '散热限高',
  max_psu_length_mm: '电源限长',
  pcie_expansion_slots: 'PCIe槽',
  front_io: '前置口',
  side_panel: '侧板',
  volume_liters: '容积',
  internal_25_bays: '2.5寸位',
  internal_35_bays: '3.5寸位',
  psu_support: '电源位',
  panel_type: '面板',
  panel_model: '玻璃',
  size_inch: '尺寸',
  resolution: '分辨率',
  refresh_hz: '刷新率',
  response_time_ms: '响应',
  hdr_peak_nits: '峰值亮度',
  dimming_zones: '分区',
  aspect_ratio: '比例',
  curvature: '曲率',
  ppi: 'PPI',
  coating: '涂层',
  dual_mode: '双模',
  color_gamut: '色域',
  hdr_standard: 'HDR',
  vrr_sync: '同步',
  ports: '接口',
  soc_ref: '核心SoC',
  device_type: '形态',
  unified_memory_gb: '统一内存',
  system_ram_gb: '系统内存',
  max_ram_gb: '内存上限',
  chassis_liters: '容积',
  expansion_type: '形态',
  power_sync: '联动开关',
  jedec_voltage_v: 'JEDEC压',
  die_density_gb: '单颗容量',
  die_density_gbit: '颗粒密度',
  oc_tier: '超频体质',
  rank_config: '排面Rank',
  pmic_on_dimm: 'PMIC',
  on_die_ecc: '片内ECC',
  registered_rcd: 'RCD',
  sideband_ecc: '边带ECC',
  bdiefinder_verified: 'B-Die',
  part_number: '料号',
  m2_detail: 'M.2明细',
  pcie_slots: 'PCIe槽',
  socket_count: '插槽路数',
  audio_codec: '声卡',
  sata_ports: 'SATA口',
  supports_back_connect_mobo: '背插支持',
  topology: '拓扑架构',
  spl_tier: 'SPL评级',
  oem_odm: '代工厂',
  input_voltage_range: '输入电压',
  sata_count: 'SATA口',
  eps_8pin_count: 'CPU 8Pin',
  warranty_years: '质保',
  chassis_layout: '风道布局',
  typical_volume_range_l: '典型容积',
  dimensions_mm: '尺寸',
  weight_kg: '净重',
  radiator_support: '冷排支持',
  gpu_riser: '延长线',
  radiator_thickness_mm: '冷排厚',
  tower_count: '塔数',
  heatpipe_count: '热管',
  fan_size_mm: '风扇尺寸',
  fan_count: '风扇数',
  airflow_style: '风道',
  has_lcd: '带屏LCD',
  rack_u: '机架U高',
  fanless: '无风扇',
  nspr_score: 'NSPR分',
  pump_rpm_max: '水泵转速',
  sdr_brightness_nits: 'SDR亮度',
  dwpd: 'DWPD',
  cache_mb: '缓存',
  rpm: '转速',
  storage_gb: '内置存储',
  max_storage_tb: '存储上限',
  display: '屏幕',
  weight_g: '重量',
  battery_wh: '电池',
  os: '系统',
  rdma_support: 'RDMA',
  hot_plug_support: '热插拔',
  storage_protocol: '存储协议',
  p_cores: 'P核',
  e_cores: 'E核',
  lp_e_cores: 'LP-E核',
  max_turbo_power_w: '睿频功耗',
  isa: '指令集',
  codename: '研发代号',
  amx_support: 'AMX矩阵',
  gpu_clock_mhz: 'GPU频率',
  foundry: '代工厂',
  isp_spec: 'ISP影像',
  slc_cache_mb: 'SLC缓存',
  tgp_range_w: 'TGP范围',
  color: '配色',
  lighting: '灯效',
  firmware_mode: '固件模式',
  heatsink_included: '散热马甲',
  rop_count: 'ROPs',
  tmu_count: 'TMUs',
  gpu_die: 'GPU核心',
  fp16_compute_basis: 'FP16口径',
  fp16_sparse_tflops: 'FP16稀疏',
  fp16_dense_fp16acc_tflops: 'FP16稠密',
  fp8_sparse_tops: 'FP8稀疏',
  fp4_sparse_tops: 'FP4稀疏',
  l1_cache_kb: 'L1缓存',
  gpu_cores: '核显单元',
  tjmax_c: '结温墙',
  ctdp_range: 'cTDP',
  unlocked: '倍频',
  opn_codes: 'OPN码',
  s_spec_codes: 'S-Spec',
  steppings: '步进',
  dsp_npu_raw: 'AI/DSP',
  representative_devices: '代表机型',
  subpixel_layout: '子像素',
  native_contrast: '对比度',
  hdr_10pct_nits: 'HDR10%',
  platform_code_raw: '方案平台',
  controller_ic: '主控IC',
  supervisor_ic: '保护IC',
  rated_temp_c: '额定温度',
  cybenetics_noise: 'Cyb噪音',
  pplp_rating: 'PPLP能效',
  pplp_noise: 'PPLP噪音',
  pci_id: 'PCI ID',
  memory_bus: '内存架构',
  vram_allocation_note: '扩展说明',
  ic_part_prefix: '颗粒前缀',
  newmaxx_config: '主控通道',
  newmaxx_notes: '换料备注',
  workload_tb_per_year: '年负载',
  model_code: '盘体码',
  plp_notes: 'PLP明细',
  backblaze_afr: '年故障率',
  estimated_fields: '估算警示',
  tdp_method: '标定方式',
  sm_cu_count: 'SM/CU',
  tensor_core_count: 'Tensor核',
  rt_core_count: '光追核',
  infinity_cache_mb: '无限缓存',
  effective_bandwidth_gbs: '等效带宽',
  game_clock_mhz: '游戏频',
  nvlink_bandwidth_gbs: 'NVLink',
  nvdec_count: '解码器',
  hdmi_version: 'HDMI',
  dp_version: 'DP',
  dp_uhbr_tier: 'UHBR',
  recommended_psu_w: '推荐电源',
  width_mm: '宽',
  thickness_mm: '厚',
  dynamic_boost_w: '动态加速',
  mig_instances: 'MIG切分',
  directx_version: 'DX',
  vulkan_version: 'Vulkan',
  graphics_api: '图形API',
  all_core_boost_ghz: '全核睿频',
  e_core_base_ghz: 'E核基频',
  e_core_boost_ghz: 'E核睿频',
  l2_cache_per_core_kb: '单核L2',
  jedec_memory_mts: 'JEDEC',
  ppt_limit_w: 'PPT墙',
  compatible_chipsets: '芯片组',
  igpu_cores: '核显核',
  igpu_clock_mhz: '核显频',
  isa_extensions: '指令集',
  npu_int8_tops: 'NPU INT8',
  memory_bus_width_bit: '内存位宽',
  memory_max_mts: '最高内存',
  bluetooth_version: '蓝牙',
  modem_peak_dl_gbps: '下行峰值',
  jedec_speed_mts: 'JEDEC',
  timings_primary: '主时序',
  trfc_ns_typ: 'tRFC',
  vdd_v: 'VDD',
  vddq_v: 'VDDQ',
  die_exact_model: '颗粒',
  die_type: '颗粒',
  die_manufacturer: '原厂',
  buffered_type: '缓冲',
  ram_type: '形态',
  vrm_vcore_phases: 'VRM相',
  vrm_drmos_amps: 'DrMOS',
  vrm_pwm_controller: 'PWM',
  pcb_layers: 'PCB层',
  max_memory_oc_mts: '超频内存',
  pcie_m2_sharing_notes: '抢通道',
  m2_cpu_lanes_detail: 'M.2直连',
  m2_heatsink_count: 'M.2马甲',
  rear_usb_detail: '后置USB',
  front_usb_headers: '前置USB',
  lan_chip_model: '有线IC',
  wifi_chip_model: '无线IC',
  wifi_channel_width_mhz: 'Wi-Fi频宽',
  audio_codec_exact: '声卡',
  debug_features: '排障',
  eatx_width_mm: '板宽',
  pcb_sidedness: '单双面',
  dram_size_mb: 'DRAM',
  random_4k_q1t1_read_mbs: 'Q1T1 4K',
  slc_cache_gb: 'SLC缓',
  sustained_write_after_slc_mbs: '缓外直写',
  recording_tech: '记录',
  controller_channels: '通道数',
  nand_layers: '堆叠',
  nand_manufacturer: '颗粒厂',
  newmaxx_tier: '定位',
  sriov_vf_count: 'SR-IOV',
  os_driver_compat: '免驱',
  pd_passthrough_w: '反向PD',
  port_config: '端口配置',
  architecture: '架构',
  ram_spec: '内存',
  display_spec: '屏幕',
  display_hz: '刷新',
  display_gamut_p3_pct: 'P3色域',
  display_brightness_nits: '亮度',
  charger_watts: '充电',
  noise_full_load_dba: '满载噪',
  sustained_combined_w: '性能释放',
  bit_depth: '色深',
  srgb_pct: 'sRGB',
  dci_p3_pct: 'DCI-P3',
  adobe_rgb_pct: 'AdobeRGB',
  delta_e_factory: 'ΔE',
  static_contrast: '对比度',
  hdr_100pct_nits: 'HDR全屏',
  input_lag_ms: '输入延迟',
  dimming_type: '调光',
  hdmi_bandwidth_gbps: 'HDMI带宽',
  dp_bandwidth_gbps: 'DP带宽',
  hdmi_ports: 'HDMI',
  dp_ports: 'DP',
  usbc_pd_watts: 'C口PD',
  vesa_mount: 'VESA',
  stand_adjustments: '支架',
  burn_in_warranty_years: '烧屏保',
  rail_12v_amps: '+12V',
  rail_12v_watts: '+12V功率',
  cybenetics_eta: 'Cyb转换',
  cybenetics_lambda: 'Cyb噪音',
  primary_capacitor_tier: '主电容',
  cable_gauge_awg: '线径',
  fan_bearing: '轴承',
  eatx_max_width_mm: 'E-ATX宽',
  max_gpu_thickness_slots: '卡限厚',
  gpu_riser_pcie_gen: '延长线',
  radiator_top_mm: '顶冷排',
  radiator_front_mm: '前冷排',
  radiator_side_mm: '侧冷排',
  radiator_top_clearance_mm: '顶排净空',
  included_fans_count: '标配扇',
  max_fans_count: '最多扇',
  front_panel_material: '前面板',
  case_material: '机箱材质',
  psu_shroud: '电源仓',
  dust_filters: '防尘网',
  front_usbc_gbps: '前置C口',
  ram_clearance_mm: '内存避让',
  heatpipe_diameter_mm: '热管径',
  coldplate_process: '底座',
  total_rad_stack_mm: '排+扇厚',
  pump_block_height_mm: '冷头高',
  tube_length_mm: '管长',
  pump_model: '水泵',
  fan_cfm_max: '风量',
  fan_static_pressure_mmh2o: '静压',
  noise_dba_min: '最低噪',
  // 补齐红队检出的 32 个高频短标签，彻底杜绝 .slice(0, 6) 截断残字
  raid_support: 'RAID',
  ecc_support: 'ECC支持',
  pcie_slots_detail: 'PCIe槽',
  adaptive_sync: '同步',
  molex_count: '大4Pin',
  cpu_power_connectors: 'CPU供电',
  cuda_compute_cap: 'CUDA代',
  npu_model: 'NPU型号',
  m2_slots_total: 'M.2总数',
  low_profile_bracket: '半高挡板',
  multi_rail: '多路12V',
  display_max: '最高显示',
  video_decode_max: '最高硬解',
  video_decode_codecs: '硬解格式',
  packaging_type: '封装',
  lithography_nm: '节点',
  npu_fp16_tops: 'NPU FP16',
  memory_bus_bit: '位宽',
  modem: '基带',
  instruction_set: '指令集',
  heatspreader: '马甲',
  max_operating_temp_c: '最高温',
  random_4k_read_iops: '4K读',
  random_4k_write_iops: '4K写',
  max_drives_supported: '最大盘数',
  queue_depth: '队列深',
  ram_slots_total: '内存槽数',
  storage_slots: '存储位',
  cooling_system: '散热方案',
  pwm_hz: 'PWM频',
  curved: '曲面',
  curvature_r: '曲率',
  built_in_speakers: '扬声器',
  viewing_angle: '可视角',
  power_consumption_w: '功耗',
  atx_version: 'ATX版',
  oem_manufacturer: '代工',
  platform_code: '方案',
  radiator_rear_mm: '后冷排',
  radiator_bottom_mm: '底冷排',
  side_panel_material: '侧板',
  front_panel_io: '前置IO',
  psu_form_factor_support: '兼容电源',
  drive_bays_35: '3.5盘位',
  drive_bays_25: '2.5盘位',
  expansion_slots: '扩展槽',
  fan_rpm_min: '最低速',
  noise_min_dba: '最低噪',
  noise_max_dba: '满载噪',
  sockets: '扣具',
  base_convexity: '底座凸度',
  fan_model: '风扇型号',
  mount_type: '支架形态',
  oem_channel: '渠道',
  recommended_platform: '推荐平台',
  region: '版本地区',
  tim_upgrade: '导热升级',
  chassis_color: '配色',
  controller_risk: '主控风险',
  cooling_mod: '散热改装',
  dram_mb: 'DRAM',
  integrated_display: '内置副屏',
  interconnect_note: '互联说明',
  mounting_offset_mm: '偏移量',
  msrp_usd_delta: '加价USD',
  oem_part_number: 'OEM料号',
  refurbished_risk: '翻新风险',
  side_fan_bracket: '侧扇支架',
  stand: '底座',
  stand_type: '支架型',
}

export function compactSpecLabel(key) {
  return COMPACT_LABELS[key] || specLabel(key).slice(0, 6)
}

// 每个品类对应的 4 大专业复合列键位与列标题，保证核心参数按逻辑维度分组堆叠
const CATEGORY_COLUMN_PROFILES = {
  gpu: {
    coreLabel: '核心 / 频率 / 制程',
    memoryLabel: '显存 / 位宽 / 带宽',
    accelLabel: 'AI 算力 / 编解码',
    ioLabel: '接口 / 供电 / 物理',
    showAccelDefault: true,
    coreKeys: ['cuda_cores', 'sm_cu_count', 'boost_clock_mhz', 'game_clock_mhz', 'boost_clock_ghz', 'base_clock_mhz', 'process_nm', 'foundry', 'rop_count', 'tmu_count', 'compute_capability', 'die_size_mm2'],
    memoryKeys: ['vram_gb', 'vram_type', 'vram_bus_width_bit', 'vram_speed_gbps', 'memory_bandwidth_gbs', 'l2_cache_mb', 'infinity_cache_mb', 'ecc'],
    accelKeys: ['fp4_tops', 'fp8_tops', 'fp16_tflops', 'int8_tops', 'fp32_tflops', 'tensor_core_count', 'rt_core_count', 'dlss_gen', 'nvenc_count', 'nvdec_count', 'encode_av1', 'decode_av1', 'decode_422_10bit', 'resizable_bar'],
    ioKeys: ['pcie_gen', 'nvlink_bandwidth_gbs', 'mig_instances', 'display_outputs', 'dp_uhbr_tier', 'power_connector', 'power_connectors', 'recommended_psu_w', 'dynamic_boost_w', 'tgp_range_w', 'slot_width', 'length_mm', 'width_mm'],
  },
  cpu: {
    coreLabel: '核心 / 频率 / 制程',
    memoryLabel: '缓存 / 内存 / 通道',
    accelLabel: 'AI / 指令 / 硬解',
    ioLabel: '平台插槽 / 总线',
    showAccelDefault: true,
    coreKeys: ['cores', 'threads', 'p_cores', 'e_cores', 'lp_e_cores', 'boost_clock_ghz', 'all_core_boost_ghz', 'base_clock_ghz', 'e_core_boost_ghz', 'process_nm', 'foundry', 'igpu_model', 'igpu_cores'],
    memoryKeys: ['l3_cache_mb', 'l2_cache_mb', 'l1_cache_kb', 'has_3d_vcache', 'memory_type', 'jedec_memory_mts', 'memory_channels', 'max_memory_gb', 'ecc'],
    accelKeys: ['npu_tops', 'isa_extensions', 'avx512_support', 'amx_support', 'quicksync_422_10bit', 'av1_decode', 'unlocked'],
    ioKeys: ['socket', 'compatible_chipsets', 'pcie_gen', 'pcie_lanes', 'ppt_limit_w', 'max_turbo_power_w', 'tjmax_c'],
  },
  monitor: {
    coreLabel: '面板 / 分辨率 / 刷新',
    memoryLabel: '亮度 / 分区 / 色彩',
    accelLabel: 'HDR / 同步 / 双模',
    ioLabel: '接口 / 带宽 / 涂层',
    showAccelDefault: true,
    coreKeys: ['size_inch', 'panel_type', 'resolution', 'refresh_hz', 'response_time_ms', 'subpixel_layout', 'bit_depth', 'aspect_ratio', 'curvature_r'],
    memoryKeys: ['sdr_brightness_nits', 'hdr_peak_nits', 'hdr_10pct_nits', 'dimming_zones', 'dci_p3_pct', 'srgb_pct', 'static_contrast', 'delta_e_factory', 'panel_model'],
    accelKeys: ['hdr_standard', 'adaptive_sync', 'vrr_sync', 'dimming_type', 'input_lag_ms', 'dual_mode', 'kvm_switch', 'burn_in_warranty_years'],
    ioKeys: ['ports', 'hdmi_ports', 'dp_ports', 'hdmi_bandwidth_gbps', 'dp_bandwidth_gbps', 'usbc_pd_watts', 'vesa_mount', 'stand_adjustments', 'coating'],
  },
  ram: {
    coreLabel: '容量 / 代际 / 颗粒',
    memoryLabel: '速率 / 时序 / 带宽',
    accelLabel: '超频 / 体质 / ECC',
    ioLabel: '形态 / 电压 / 排面',
    showAccelDefault: true,
    coreKeys: ['capacity_gb', 'sticks', 'memory_type', 'die_exact_model', 'die_vendor', 'die_type', 'height_mm', 'part_number'],
    memoryKeys: ['speed_mts', 'jedec_speed_mts', 'cas_latency', 'timings_primary', 'timings', 'bandwidth_dual_gbs', 'first_word_latency_ns'],
    accelKeys: ['expo_xmp', 'oc_tier', 'ecc', 'pmic_unlocked', 'temp_sensor', 'bdiefinder_verified', 'has_rgb'],
    ioKeys: ['form_factor', 'buffered_type', 'rank_config', 'vdd_v', 'vddq_v', 'voltage_v', 'heatspreader'],
  },
  motherboard: {
    coreLabel: '插槽 / 芯片组 / 供电',
    memoryLabel: '内存 / M.2 存储',
    accelLabel: 'PCIe / 拆分 / 网络',
    ioLabel: '扩展槽 / 声卡 / USB',
    showAccelDefault: true,
    coreKeys: ['socket', 'chipset', 'form_factor', 'vrm_vcore_phases', 'vrm_drmos_amps', 'vrm_phases', 'pcb_layers', 'eatx_width_mm', 'back_connect'],
    memoryKeys: ['memory_type', 'memory_slots', 'max_memory_gb', 'max_memory_oc_mts', 'max_memory_speed', 'm2_slots', 'm2_detail', 'ecc_support'],
    accelKeys: ['pcie_gen', 'pcie_bifurcation', 'pcie_m2_sharing_notes', 'lan_wifi', 'lan_chip_model', 'wifi_chip_model', 'wifi_channel_width_mhz'],
    ioKeys: ['pcie_x16_slots', 'sata_ports', 'audio_codec_exact', 'audio_codec', 'rear_usb_detail', 'front_usb_headers', 'debug_features', 'bios_flashback'],
  },
  storage: {
    coreLabel: '容量 / 主控 / 颗粒',
    memoryLabel: '读写速度 / IOPS',
    accelLabel: '耐久 / 缓存 / 保护',
    ioLabel: '接口 / 转速 / 板型',
    showAccelDefault: true,
    coreKeys: ['capacity_tb', 'capacity_gb', 'controller', 'controller_channels', 'nand_type', 'recording_tech', 'nand_layers', 'pcb_sidedness'],
    memoryKeys: ['seq_read_mbs', 'seq_write_mbs', 'random_4k_q1t1_read_mbs', 'sustained_write_after_slc_mbs', 'slc_cache_gb', 'random_4k_iops', 'cache_mb'],
    accelKeys: ['has_dram', 'dram_size_mb', 'hmb_supported', 'tbw', 'dwpd', 'warranty_years', 'backblaze_afr', 'power_loss_protection', 'helium_filled'],
    ioKeys: ['interface', 'form_factor', 'rpm', 'newmaxx_tier', 'heatsink_included', 'part_number'],
  },
  psu: {
    coreLabel: '额定功率 / 认证 / 评级',
    memoryLabel: '规范 / 架构 / 代工',
    accelLabel: '模组 / 质保 / 电压',
    ioLabel: '12V-2x6 / 8-Pin 接口',
    showAccelDefault: true,
    coreKeys: ['rated_watts', 'efficiency_rating', 'cybenetics_eta', 'cybenetics_lambda', 'pplp_rating', 'spl_tier', 'form_factor'],
    memoryKeys: ['atx_standard', 'atx_version', 'rail_12v_amps', 'topology', 'oem_manufacturer', 'oem_odm', 'platform_code_raw', 'primary_capacitor_tier'],
    accelKeys: ['modular', 'fan_size_mm', 'fan_bearing', 'zero_rpm_mode', 'warranty_years', 'rated_temp_c', 'cable_gauge_awg'],
    ioKeys: ['native_12v2x6_count', 'native_12vhpwr_count', 'pcie_8pin_count', 'eps_8pin_count', 'sata_count', 'length_mm'],
  },
  cooler: {
    coreLabel: '形态 / 解热 / 规模',
    memoryLabel: '转速 / 噪音 / 风扇',
    accelLabel: '水冷屏 / 特性',
    ioLabel: '尺寸 / 兼容扣具',
    showAccelDefault: true,
    coreKeys: ['cooler_type', 'max_tdp_watts', 'radiator_mm', 'total_rad_stack_mm', 'radiator_thickness_mm', 'heatpipe_count', 'heatpipe_diameter_mm', 'coldplate_process'],
    memoryKeys: ['fan_rpm_max', 'pump_rpm_max', 'noise_max_dba', 'noise_dba_max', 'fan_cfm_max', 'fan_static_pressure_mmh2o', 'fan_bearing', 'fan_size_mm'],
    accelKeys: ['ram_clearance_mm', 'pcie_offset_clear', 'leak_warranty_covered', 'warranty_years', 'has_lcd', 'pump_model', 'has_rgb'],
    ioKeys: ['height_mm', 'pump_block_height_mm', 'tube_length_mm', 'supported_sockets', 'sockets'],
  },
  pc_case: {
    coreLabel: '板型 / 容积 / 布局',
    memoryLabel: '显卡 / 散热 / 电源限长',
    accelLabel: '冷排 / 盘位 / 扩展槽',
    ioLabel: '尺寸重量 / 前置接口',
    showAccelDefault: true,
    coreKeys: ['form_factor', 'supported_mobo', 'volume_liters', 'front_panel_material', 'side_panel_material', 'eatx_max_width_mm', 'supports_back_connect_mobo'],
    memoryKeys: ['max_gpu_length_mm', 'max_gpu_thickness_slots', 'max_cooler_height_mm', 'max_psu_length_mm', 'gpu_riser_pcie_gen'],
    accelKeys: ['radiator_top_mm', 'radiator_front_mm', 'radiator_side_mm', 'radiator_top_clearance_mm', 'radiator_support', 'included_fans_count', 'max_fans_count', 'pcie_expansion_slots'],
    ioKeys: ['dimensions_mm', 'weight_kg', 'front_usbc_gbps', 'front_panel_io', 'front_io', 'psu_support', 'psu_form_factor_support', 'dust_filters'],
  },
  mobile_soc: {
    coreLabel: '核心 / CPU簇 / GPU / 制程',
    memoryLabel: '内存 / 缓存 / 能效',
    accelLabel: 'NPU / 光追 / 媒体',
    ioLabel: '基带 / 无线 / 接口',
    showAccelDefault: true,
    coreKeys: ['cores', 'threads', 'cpu_cluster', 'boost_clock_ghz', 'gpu_model', 'gpu_cores', 'gpu_clock_mhz', 'process_nm', 'foundry'],
    memoryKeys: ['memory_spec', 'memory_type', 'memory_bandwidth_gbs', 'l2_cache_mb', 'l3_cache_mb', 'slc_cache_mb', 'sustained_5w_score', 'peak_power_w'],
    accelKeys: ['npu_tops', 'npu_int8_tops', 'fp32_tflops', 'vulkan_version', 'graphics_api', 'hardware_raytracing', 'av1_decode', 'video_encode_max', 'isp_spec'],
    ioKeys: ['modem_5g', 'modem', 'modem_peak_dl_gbps', 'wifi_standard', 'bluetooth_version', 'usb_standard', 'supports_mmwave'],
  },
  device: {
    coreLabel: '核心 SoC / 形态 / 屏幕',
    memoryLabel: '内存 / 显存 / 存储',
    accelLabel: 'AI 算力 / 媒体编解码',
    ioLabel: '接口 / 电池 / 便携',
    showAccelDefault: true,
    coreKeys: ['device_type', 'soc_ref', 'display_spec', 'display', 'display_gamut_p3_pct', 'display_brightness_nits', 'os'],
    memoryKeys: ['unified_memory_gb', 'vram_gb', 'ram_spec', 'ram_upgradable', 'memory_bandwidth_gbs', 'storage_slots', 'm2_slots'],
    accelKeys: ['fp4_tops', 'fp8_tops', 'fp16_tflops', 'npu_tops', 'sustained_combined_w', 'noise_full_load_dba', 'encode_av1', 'decode_422_10bit'],
    ioKeys: ['ports', 'wifi_standard', 'battery_wh', 'charger_watts', 'weight_kg', 'weight_g', 'dimensions_mm'],
  },
  expansion: {
    coreLabel: '扩展形态 / 主控 / 接口',
    memoryLabel: '标称 / 实测带宽',
    accelLabel: 'RDMA / 协议特性',
    ioLabel: '机身端口 / 供电',
    showAccelDefault: true,
    coreKeys: ['expansion_type', 'controller', 'interface', 'pcie_gen', 'pci_id', 'gpu_slot'],
    memoryKeys: ['bandwidth_gbps', 'effective_bandwidth_gbps', 'sriov_vf_count'],
    accelKeys: ['os_driver_compat', 'it_mode_native', 'rdma_support', 'active_cooling_required', 'hot_plug_support', 'power_sync'],
    ioKeys: ['ports', 'pd_passthrough_w', 'psu_support', 'low_profile_bracket'],
  },
}

const DEFAULT_PROFILE = {
  coreLabel: '核心规格',
  memoryLabel: '显存 / 容量 / 带宽',
  accelLabel: 'AI / 硬件加速',
  ioLabel: '接口 / 物理工程',
  showAccelDefault: true,
  coreKeys: ['cores', 'threads', 'cuda_cores', 'boost_clock_ghz', 'size_inch', 'panel_type', 'resolution', 'refresh_hz', 'rated_watts', 'cooler_type', 'socket', 'chipset', 'cpu_cluster', 'soc_ref', 'device_type', 'expansion_type'],
  memoryKeys: ['vram_gb', 'vram_type', 'memory_bandwidth_gbs', 'unified_memory_gb', 'capacity_gb', 'capacity_tb', 'speed_mts', 'l3_cache_mb', 'seq_read_mbs', 'hdr_peak_nits', 'bandwidth_gbps'],
  accelKeys: ['fp4_tops', 'fp8_tops', 'fp16_tflops', 'npu_tops', 'dlss_gen', 'nvenc_gen', 'encode_av1', 'decode_422_10bit', 'hdr_standard', 'vrr_sync'],
  ioKeys: ['pcie_gen', 'display_outputs', 'power_connector', 'ports', 'interface', 'front_io', 'length_mm', 'max_gpu_length_mm', 'supported_sockets'],
}

const GPU_CATEGORY_SET = new Set(['desktop_gpu', 'laptop_gpu', 'ai_gpu', 'workstation_gpu', 'gpu'])
const CPU_CATEGORY_SET = new Set(['desktop_cpu', 'laptop_cpu', 'server_cpu', 'cpu'])
const SOC_CATEGORY_SET = new Set(['phone_soc', 'edge_soc', 'mobile_soc'])

// 一级硬件大类聚合范围（与后端 ExpandCategoryKeys 一致，含历史旧分类键，支持搜索“全部显卡/全部处理器/全部 SoC”）
export const CATEGORY_GROUP_SCOPES = [
  { key: 'gpu', label: '全部显卡', shortLabel: '显卡', members: ['desktop_gpu', 'laptop_gpu', 'ai_gpu', 'workstation_gpu', 'gpu'] },
  { key: 'cpu', label: '全部处理器', shortLabel: '处理器', members: ['desktop_cpu', 'laptop_cpu', 'server_cpu', 'cpu'] },
  { key: 'mobile_soc', label: '全部手机 / 边缘 SoC', shortLabel: 'SoC', members: ['phone_soc', 'edge_soc', 'mobile_soc'] },
]

export const CATEGORY_GROUP_SCOPE_MAP = Object.fromEntries(CATEGORY_GROUP_SCOPES.map((g) => [g.key, g]))

export function isGpuCategory(cat) {
  return GPU_CATEGORY_SET.has(cat)
}

export function isCpuCategory(cat) {
  return CPU_CATEGORY_SET.has(cat)
}

export function isSocCategory(cat) {
  return SOC_CATEGORY_SET.has(cat)
}

export function getCategoryColumnProfile(category) {
  if (CATEGORY_COLUMN_PROFILES[category]) return CATEGORY_COLUMN_PROFILES[category]
  if (GPU_CATEGORY_SET.has(category)) return CATEGORY_COLUMN_PROFILES.gpu
  if (CPU_CATEGORY_SET.has(category)) return CATEGORY_COLUMN_PROFILES.cpu
  if (SOC_CATEGORY_SET.has(category)) return CATEGORY_COLUMN_PROFILES.mobile_soc
  return DEFAULT_PROFILE
}

// 精简一览模式列定义（6 列极简高亮：一眼看清硬件长相 + 品牌 + 最核心亮点 + 天梯/功耗/市价 + 操作）
export function buildSimpleCatalogColumns(category) {
  const p = getCategoryColumnProfile(category)
  return [
    { key: 'identity', label: '硬件型号', minWidth: '280px', weight: 2.35, fixed: true, defaultVisible: true },
    { key: 'summary', label: `核心亮点 · ${p.coreLabel.split('/')[0].trim()}`, minWidth: '240px', weight: 2.05, defaultVisible: true },
    { key: 'tierScore', label: '天梯分', width: '86px', minWidth: '80px', align: 'right', defaultVisible: true },
    { key: 'tdpWatts', label: '功耗', width: '78px', minWidth: '72px', align: 'right', defaultVisible: true },
    { key: 'refStreetCny', label: '参考市价', width: '104px', minWidth: '96px', align: 'right', defaultVisible: true },
    { key: 'actions', label: '操作', width: '152px', minWidth: '142px', align: 'left', fixed: true, defaultVisible: true },
  ]
}

// 为精简一览视图提炼「一眼认出是什么设备」的 1~2 行高辨识摘要（最多 5 项关键参数 + 3 个特性徽章）
export function buildGlanceSummary(item) {
  const m = buildMergedRowData(item)
  const cat = item?.category || ''
  let primary
  let secondary

  if (isGpuCategory(cat)) {
    primary = m.memoryRows.filter((r) => ['vram_gb', 'vram_type', 'vram_bus_width_bit', 'memory_bandwidth_gbs'].includes(r.key)).slice(0, 4)
    secondary = [
      ...m.coreRows.filter((r) => ['cuda_cores', 'boost_clock_mhz', 'boost_clock_ghz'].includes(r.key)).slice(0, 1),
      ...m.accelRows.filter((r) => ['fp4_tops', 'fp8_tops', 'fp16_tflops', 'dlss_gen'].includes(r.key)).slice(0, 2),
      ...m.ioRows.filter((r) => ['pcie_gen', 'power_connector'].includes(r.key)).slice(0, 1),
    ].slice(0, 3)
  } else if (isCpuCategory(cat)) {
    primary = [
      ...m.coreRows.filter((r) => ['cores', 'threads', 'boost_clock_ghz', 'base_clock_ghz', 'process_nm'].includes(r.key)).slice(0, 4),
    ]
    secondary = [
      ...m.memoryRows.filter((r) => ['l3_cache_mb', 'l2_cache_mb', 'memory_type'].includes(r.key)).slice(0, 2),
      ...m.ioRows.filter((r) => ['socket', 'pcie_gen'].includes(r.key)).slice(0, 1),
      ...m.coreRows.filter((r) => ['igpu_model'].includes(r.key)).slice(0, 1),
    ].slice(0, 3)
  } else if (isSocCategory(cat)) {
    primary = m.coreRows.slice(0, 4)
    secondary = [...m.accelRows.slice(0, 2), ...m.memoryRows.slice(0, 2)].slice(0, 3)
  } else if (cat === 'monitor') {
    primary = m.coreRows.slice(0, 4)
    secondary = [...m.memoryRows.slice(0, 2), ...m.ioRows.slice(0, 1)].slice(0, 3)
  } else if (cat === 'ram') {
    primary = m.coreRows.slice(0, 4)
    secondary = [...m.memoryRows.slice(0, 3)].slice(0, 3)
  } else if (cat === 'storage') {
    primary = m.coreRows.slice(0, 3)
    secondary = [...m.memoryRows.slice(0, 3), ...m.ioRows.slice(0, 1)].slice(0, 3)
  } else {
    primary = m.coreRows.slice(0, 4)
    secondary = [...m.memoryRows.slice(0, 2), ...m.ioRows.slice(0, 2)].slice(0, 3)
  }

  if (!primary.length) {
    primary = [...m.memoryRows, ...m.coreRows, ...m.ioRows, ...m.extraRows].slice(0, 3)
  }
  if (!secondary.length) {
    const used = new Set(primary.map((r) => r.key))
    secondary = [...m.coreRows, ...m.memoryRows, ...m.accelRows, ...m.ioRows, ...m.extraRows]
      .filter((r) => !used.has(r.key))
      .slice(0, 3)
  }

  const badges = [...m.coreBadges, ...m.memoryBadges, ...m.accelBadges, ...m.ioBadges].slice(0, 4)
  return {
    primary,
    secondary,
    badges,
    topBenchmark: m.topBenchmarks[0] || null,
    totalSpecCount: m.totalSpecCount,
  }
}

// 根据品类动态生成 DataTable 列定义 + 列设置选项（完整参数模式：紧凑等比列宽，确保 17px 字号下表头与内容零裁切）
export function buildCatalogTableColumns(category) {
  const p = getCategoryColumnProfile(category)
  const isAll = !category
  const cols = [
    { key: 'identity', label: '型号 / 芯片', minWidth: '216px', weight: 1.55, fixed: true, defaultVisible: true },
    { key: 'core', label: p.coreLabel, minWidth: '150px', weight: 1.12, defaultVisible: true },
    { key: 'memory', label: p.memoryLabel, minWidth: '132px', weight: 0.92, defaultVisible: true },
    { key: 'accel', label: p.accelLabel, minWidth: '152px', weight: 1.12, defaultVisible: isAll || p.showAccelDefault },
    { key: 'io', label: p.ioLabel, minWidth: '152px', weight: 1.12, defaultVisible: true },
    { key: 'metrics', label: '天梯 / 功耗 / 市价', width: '166px', minWidth: '158px', defaultVisible: true },
    { key: 'extra', label: '其余参数', minWidth: '118px', weight: 0.78, defaultVisible: true },
    { key: 'actions', label: '操作', width: '92px', minWidth: '86px', align: 'left', fixed: true, defaultVisible: true },
  ]
  return cols
}

function makeKVEntry(key, rawValue, deltaSpecs, estimatedSet) {
  const isDelta = Boolean(deltaSpecs && Object.hasOwn(deltaSpecs, key))
  const isEstimated = Boolean(estimatedSet && estimatedSet.has(key))
  const tone = specValueTone(key, rawValue)
  const isBoolTrue = rawValue === true
  const isBoolFalse = rawValue === false
  return {
    key,
    label: compactSpecLabel(key),
    badgeLabel: COMPACT_BADGE_LABELS[key] || compactSpecLabel(key),
    fullLabel: specLabel(key),
    value: formatSpecValue(key, rawValue),
    color: isDelta ? 'var(--tx-warning)' : tone?.color || 'var(--tx-text)',
    bg: tone?.bg || '',
    pill: Boolean(tone?.pill),
    isBoolTrue,
    isBoolFalse,
    isDelta,
    isEstimated,
  }
}

// 把布尔「支持」类规格收进紧凑横排徽章条；对安全/选型关键布尔键（如 has_dram:false 无独立缓存）保留显式灰色/警示徽章
function splitBooleanBadges(rows) {
  const kv = []
  const badges = []
  for (const r of rows) {
    if (r.isBoolTrue) {
      badges.push({
        key: r.key,
        text: r.badgeLabel,
        fullLabel: `${r.fullLabel}：${r.value}`,
        color: r.color || 'var(--tx-success)',
        bg: r.bg || 'var(--tx-success-soft)',
      })
    } else if (r.isBoolFalse && EXPLICIT_FALSE_LABELS[r.key]) {
      const isRisk = r.key === 'raid_compatible'
      badges.push({
        key: r.key,
        text: EXPLICIT_FALSE_LABELS[r.key],
        fullLabel: `${r.fullLabel}：${EXPLICIT_FALSE_LABELS[r.key]}`,
        color: isRisk ? 'var(--tx-danger)' : 'var(--tx-text-muted)',
        bg: isRisk ? 'var(--tx-danger-soft)' : 'var(--tx-surface-sub)',
        isNegative: true,
      })
    } else if (!r.isBoolFalse) {
      kv.push(r)
    }
  }
  return { kv, badges }
}

// 将单条硬件的全部 specs + benchmarks 零遗漏拆入 5 组复合列，供表格与卡片直接渲染
export function buildMergedRowData(item) {
  const specs = item?.specs || {}
  const deltaSpecs = item?.deltaSpecs || null
  const estimatedSet = getEstimatedFieldSet(specs)
  const profile = getCategoryColumnProfile(item?.category)
  const consumed = new Set(['estimated_fields', 'tdp_method', 'price_source', 'msrp_cny_source'])
  // UI 层面消除少量历史同义双键重复显示（优先保留新版精确结构化字段）
  if (isMeaningfulSpecValue('adaptive_sync', specs.adaptive_sync)) consumed.add('vrr_sync')
  if (isMeaningfulSpecValue('cuda_compute_cap', specs.cuda_compute_cap)) consumed.add('compute_capability')
  if (isMeaningfulSpecValue('ports', specs.ports)) consumed.add('port_config')
  if (isMeaningfulSpecValue('static_contrast', specs.static_contrast)) consumed.add('native_contrast')
  if (isMeaningfulSpecValue('instruction_set', specs.instruction_set)) consumed.add('isa')
  if (isMeaningfulSpecValue('igpu_cores', specs.igpu_cores)) consumed.add('gpu_cores')

  const pick = (keys) => {
    const out = []
    for (const k of keys) {
      if (consumed.has(k)) continue
      if (!Object.hasOwn(specs, k)) continue
      const v = specs[k]
      if (!isMeaningfulSpecValue(k, v)) continue
      consumed.add(k)
      out.push(makeKVEntry(k, v, deltaSpecs, estimatedSet))
    }
    return out
  }

  const rawCore = pick(profile.coreKeys)
  // 手机/边缘 SoC 若仅有 cpu_cluster 文本未单拆 cores 字段，自动提炼物理核心数置顶展示
  if (isSocCategory(item?.category) && !consumed.has('cores') && specs.cpu_cluster) {
    const derivedCores = deriveSocCoreCount(specs.cpu_cluster)
    if (derivedCores > 0) {
      rawCore.unshift(makeKVEntry('cores', derivedCores, null, null))
    }
  }
  const rawMemory = pick(profile.memoryKeys)
  const rawAccel = pick(profile.accelKeys)
  const rawIo = pick(profile.ioKeys)

  // 零遗漏：任何未命中 4 大预设键位的规格全部按分组归入 extraRows
  const rawExtra = []
  for (const [k, v] of Object.entries(specs)) {
    if (consumed.has(k)) continue
    if (!isMeaningfulSpecValue(k, v)) continue
    const entry = makeKVEntry(k, v, deltaSpecs, estimatedSet)
    const grp = SPEC_META[k]?.group
    if (!profile.coreKeys.length && grp === 'engineering') rawCore.push(entry)
    else if (!profile.accelKeys.length && grp === 'acceleration') rawAccel.push(entry)
    else rawExtra.push(entry)
  }

  const coreSplit = splitBooleanBadges(rawCore)
  const memorySplit = splitBooleanBadges(rawMemory)
  const accelSplit = splitBooleanBadges(rawAccel)
  const ioSplit = splitBooleanBadges(rawIo)
  const extraSplit = splitBooleanBadges(rawExtra)

  // 提炼前 2 条高价值实测跑分（优先单路 default 场景；HDR 亮度优先 2%/10% 窗口而非 100% 全屏暗态）
  const rawBms = Array.isArray(item?.benchmarks) ? item.benchmarks : []
  const bms = rawBms.length > 1
    ? [...rawBms].sort((a, b) => {
        const scoreScenario = (bm) => {
          const s = parseBenchmarkScenario(bm?.scenario, bm?.source).base.toLowerCase()
          if (bm?.suite === 'display_peak_nits_hdr') {
            if (s.includes('2pct')) return 0
            if (s.includes('10pct')) return 1
            if (s.includes('spec')) return 2
            if (s.includes('100pct')) return 4
            return 3
          }
          if (!s || s === 'default' || s === 'single') return 0
          if (s.includes('dual') || s.includes('quad') || s.includes('multi_socket')) return 2
          return 1
        }
        return scoreScenario(a) - scoreScenario(b)
      })
    : rawBms
  const topBenchmarks = []
  const seenSuite = new Set()
  for (const b of bms) {
    if (!b || !b.suite || !(b.score > 0)) continue
    if (seenSuite.has(b.suite)) continue
    seenSuite.add(b.suite)
    const label = resolveBenchmarkLabel(b.suite)
    const fmtUnit = formatBenchmarkUnit(b.unit)
    const unit = fmtUnit && fmtUnit !== 'pts' ? ` ${fmtUnit}` : ''
    topBenchmarks.push({
      suite: b.suite,
      label,
      text: `${Number(b.score).toLocaleString('en-US')}${unit}`,
      source: b.source || '',
    })
    if (topBenchmarks.length >= 2) break
  }

  return {
    coreRows: coreSplit.kv,
    coreBadges: coreSplit.badges,
    memoryRows: memorySplit.kv,
    memoryBadges: memorySplit.badges,
    accelRows: accelSplit.kv,
    accelBadges: [...accelSplit.badges, ...extraSplit.badges],
    ioRows: ioSplit.kv,
    ioBadges: ioSplit.badges,
    extraRows: extraSplit.kv,
    topBenchmarks,
    totalSpecCount: coreSplit.kv.length + memorySplit.kv.length + accelSplit.kv.length + ioSplit.kv.length + extraSplit.kv.length,
  }
}

// 为卡片网格视图生成最多 8 项高密多维规格键值对（除 GPU 显存优先外，其余品类统一优先核心规格）
export function buildCardSpecRows(item, maxRows = 8) {
  const m = buildMergedRowData(item)
  const cat = item?.category || ''
  const merged = isGpuCategory(cat)
    ? [...m.memoryRows.slice(0, 3), ...m.coreRows.slice(0, 3), ...m.accelRows.slice(0, 2), ...m.ioRows.slice(0, 2), ...m.extraRows]
    : [...m.coreRows.slice(0, 4), ...m.memoryRows.slice(0, 2), ...m.accelRows.slice(0, 2), ...m.ioRows.slice(0, 2), ...m.extraRows]
  return merged.slice(0, maxRows)
}
