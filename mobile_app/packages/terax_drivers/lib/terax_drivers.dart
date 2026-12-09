library terax_drivers;

import 'package:terax_core/terax_core.dart';
import 'package:terax_kit/terax_kit.dart';

/// 移动端品类摘要呈现驱动注册表（覆盖全 18 个细分品类 + 3 个聚合键，禁止业务页写 switch category）
typedef CategorySummaryFormatter = String Function(EffectiveHardwareItem item);

class CategoryViewRegistry {
  static String _gpuSummary(EffectiveHardwareItem it) {
    final parts = <String>[];
    final vram = parseNum(it.specs['vram_gb'] ?? it.specs['unified_memory_gb']);
    if (vram != null && vram > 0) {
      final vtype = (it.specs['vram_type'] ?? '').toString().trim();
      parts.add('${formatCompactNum(vram)}GB${vtype.isNotEmpty ? ' $vtype' : ''}');
    }
    final bw = parseNum(it.specs['memory_bandwidth_gbs']);
    if (bw != null && bw > 0) parts.add(formatBandwidth(bw));
    final fp16 = parseNum(it.specs['fp16_tflops']);
    if (fp16 != null && fp16 > 0) parts.add('FP16 ${formatCompactNum(fp16)}T');
    return parts.isNotEmpty ? parts.join(' · ') : _fallback(it);
  }

  static String _cpuSummary(EffectiveHardwareItem it) {
    final parts = <String>[];
    final socket = (it.specs['socket'] ?? '').toString().trim();
    if (socket.isNotEmpty) parts.add(socket);
    final cores = parseNum(it.specs['cores']);
    final threads = parseNum(it.specs['threads']);
    if (cores != null && cores > 0) {
      parts.add(threads != null && threads > 0 ? '${cores.round()}C/${threads.round()}T' : '${cores.round()}核');
    }
    final l3 = parseNum(it.specs['l3_cache_mb']);
    if (l3 != null && l3 > 0) parts.add('L3 ${formatCompactNum(l3)}MB');
    return parts.isNotEmpty ? parts.join(' · ') : _fallback(it);
  }

  static String _socSummary(EffectiveHardwareItem it) {
    final parts = <String>[];
    final cores = parseNum(it.specs['cores']);
    if (cores != null && cores > 0) parts.add('${cores.round()}核');
    final npu = parseNum(it.specs['npu_tops']);
    if (npu != null && npu > 0) parts.add('NPU ${formatCompactNum(npu)}T');
    final s5w = parseNum(it.specs['sustained_5w_score']);
    if (s5w != null && s5w > 0) parts.add('5W稳态 ${formatCompactNum(s5w)}');
    return parts.isNotEmpty ? parts.join(' · ') : _fallback(it);
  }

  static final Map<String, CategorySummaryFormatter> _registry = {
    'gpu': _gpuSummary,
    'desktop_gpu': _gpuSummary,
    'laptop_gpu': _gpuSummary,
    'ai_gpu': _gpuSummary,
    'workstation_gpu': _gpuSummary,
    'cpu': _cpuSummary,
    'desktop_cpu': _cpuSummary,
    'laptop_cpu': _cpuSummary,
    'server_cpu': _cpuSummary,
    'mobile_soc': _socSummary,
    'phone_soc': _socSummary,
    'edge_soc': _socSummary,
    'motherboard': (it) => [
          if ((it.specs['socket'] ?? '').toString().isNotEmpty) it.specs['socket'].toString(),
          if ((it.specs['chipset'] ?? '').toString().isNotEmpty) it.specs['chipset'].toString(),
          if ((it.specs['form_factor'] ?? '').toString().isNotEmpty) it.specs['form_factor'].toString(),
        ].join(' · '),
    'ram': (it) {
      final cap = parseNum(it.specs['capacity_gb']);
      final spd = parseNum(it.specs['speed_mts']);
      return [
        if (cap != null && cap > 0) '${formatCompactNum(cap)}GB',
        if (spd != null && spd > 0) '${formatCompactNum(spd)} MT/s',
        if ((it.specs['memory_type'] ?? '').toString().isNotEmpty) it.specs['memory_type'].toString(),
      ].join(' · ');
    },
    'storage': (it) {
      final cap = parseNum(it.specs['capacity_tb']);
      final rd = parseNum(it.specs['seq_read_mbs']);
      return [
        if (cap != null && cap > 0) '${formatCompactNum(cap)}TB',
        if (rd != null && rd > 0) '读 ${formatCompactNum(rd)} MB/s',
        if ((it.specs['interface'] ?? '').toString().isNotEmpty) it.specs['interface'].toString(),
      ].join(' · ');
    },
    'psu': (it) {
      final watts = parseNum(it.specs['rated_watts']);
      return [
        if (watts != null && watts > 0) '${watts.round()}W',
        if ((it.specs['atx_standard'] ?? '').toString().isNotEmpty) it.specs['atx_standard'].toString(),
        if ((it.specs['efficiency_rating'] ?? '').toString().isNotEmpty) it.specs['efficiency_rating'].toString(),
      ].join(' · ');
    },
    'cooler': (it) {
      final rad = parseNum(it.specs['radiator_mm']);
      final tdp = parseNum(it.specs['max_tdp_watts']);
      return [
        if ((it.specs['cooler_type'] ?? '').toString().isNotEmpty) formatSpecValue('cooler_type', it.specs['cooler_type']),
        if (rad != null && rad > 0) '${rad.round()}冷排',
        if (tdp != null && tdp > 0) '解热 ${tdp.round()}W',
      ].join(' · ');
    },
    'pc_case': (it) {
      final gpuLen = parseNum(it.specs['max_gpu_length_mm']);
      final coolerH = parseNum(it.specs['max_cooler_height_mm']);
      return [
        if ((it.specs['form_factor'] ?? '').toString().isNotEmpty) it.specs['form_factor'].toString(),
        if (gpuLen != null && gpuLen > 0) '显卡限长 ${gpuLen.round()}mm',
        if (coolerH != null && coolerH > 0) '风冷 ${coolerH.round()}mm',
      ].join(' · ');
    },
    'monitor': (it) {
      final inch = parseNum(it.specs['size_inch']);
      final hz = parseNum(it.specs['refresh_hz']);
      return [
        if (inch != null && inch > 0) '${formatCompactNum(inch)}英寸',
        if ((it.specs['resolution'] ?? '').toString().isNotEmpty) it.specs['resolution'].toString(),
        if (hz != null && hz > 0) '${hz.round()}Hz',
      ].join(' · ');
    },
    'device': _gpuSummary,
    'expansion': (it) {
      final bw = parseNum(it.specs['bandwidth_gbps']);
      return [
        if ((it.specs['expansion_type'] ?? '').toString().isNotEmpty) it.specs['expansion_type'].toString(),
        if (bw != null && bw > 0) '${formatCompactNum(bw)} Gbps',
        if ((it.specs['interface'] ?? '').toString().isNotEmpty) it.specs['interface'].toString(),
      ].join(' · ');
    },
  };

  static String _fallback(EffectiveHardwareItem item) {
    final chips = buildBriefSpecChips(item);
    return chips.map((c) => c.text).join(' · ');
  }

  static String summarize(EffectiveHardwareItem item) {
    final fn = _registry[item.category];
    if (fn != null) {
      final res = fn(item).trim();
      if (res.isNotEmpty) return res;
    }
    return _fallback(item);
  }

  static List<SpecChip> chipsFor(EffectiveHardwareItem item) => buildBriefSpecChips(item);
}
