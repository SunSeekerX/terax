library terax_kit;

/// 安全数值解析（兼容后端允许的数值字符串如 "24" / "1,600"，严禁直接 `as num` 抛 TypeError）
num? parseNum(dynamic value) {
  if (value == null) return null;
  if (value is num) return value.isNaN ? null : value;
  if (value is String) {
    final cleaned = value.trim().replaceAll(',', '');
    if (cleaned.isEmpty) return null;
    final parsed = num.tryParse(cleaned);
    return (parsed == null || parsed.isNaN) ? null : parsed;
  }
  return null;
}

double parseDouble(dynamic value, [double fallback = 0.0]) {
  return parseNum(value)?.toDouble() ?? fallback;
}

int parseInt(dynamic value, [int fallback = 0]) {
  final n = parseNum(value);
  return n == null ? fallback : n.round();
}

/// 通用硬件数值格式化（零业务语义 L0 原子件）
String formatWatts(num? w) {
  if (w == null || w <= 0) return '-';
  return '${formatIntWithCommas(w.round())}W';
}

String formatPriceCny(num? p) {
  if (p == null || p <= 0) return '-';
  return '¥${formatIntWithCommas(p.round())}';
}

String formatBandwidth(num? bw, {bool preservePrecision = false}) {
  if (bw == null || bw <= 0) return '-';
  if (bw >= 1000000) {
    final pb = bw / 1000000.0;
    final v = preservePrecision
        ? formatPreciseNum(pb)
        : (pb == pb.roundToDouble() ? pb.toStringAsFixed(0) : pb.toStringAsFixed(1));
    return '$v PB/s';
  }
  if (bw >= 10000) {
    final tb = bw / 1000.0;
    final v = preservePrecision
        ? formatPreciseNum(tb)
        : (tb == tb.roundToDouble() ? tb.toStringAsFixed(0) : tb.toStringAsFixed(1));
    return '$v TB/s';
  }
  final v = preservePrecision
      ? formatPreciseNum(bw)
      : (bw == bw.roundToDouble()
          ? formatIntWithCommas(bw.round())
          : bw.toStringAsFixed(1));
  return '$v GB/s';
}

String formatIntWithCommas(int value) {
  final neg = value < 0;
  final s = value.abs().toString();
  final buf = StringBuffer();
  for (var i = 0; i < s.length; i++) {
    final posFromEnd = s.length - i;
    if (i > 0 && posFromEnd % 3 == 0) buf.write(',');
    buf.write(s[i]);
  }
  return neg ? '-${buf.toString()}' : buf.toString();
}

String formatCompactNum(num? v) {
  if (v == null) return '-';
  if (v == v.roundToDouble()) return formatIntWithCommas(v.round());
  return v.toStringAsFixed(1);
}

/// 保留有效小数位（最多 3 位，去除多余尾零），避免如 3.33 与 3.3 被四舍五入抹平差异
String formatPreciseNum(num? v) {
  if (v == null) return '-';
  if (v == v.roundToDouble()) return formatIntWithCommas(v.round());
  var s = v.toStringAsFixed(3);
  while (s.contains('.') && (s.endsWith('0') || s.endsWith('.'))) {
    s = s.substring(0, s.length - 1);
  }
  final dot = s.indexOf('.');
  if (dot < 0) return formatIntWithCommas(int.tryParse(s) ?? v.round());
  final intPart = int.tryParse(s.substring(0, dot));
  if (intPart == null) return s;
  return '${formatIntWithCommas(intPart)}${s.substring(dot)}';
}

String formatScaleCount(int n) {
  if (n <= 0) return '0';
  if (n >= 10000) {
    return '${(n / 10000.0).toStringAsFixed(1)}万';
  }
  return formatIntWithCommas(n);
}
