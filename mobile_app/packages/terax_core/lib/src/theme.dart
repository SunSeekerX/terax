import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'spec_meta.dart';

/// 外观明暗模式（支持手动日间 / 手动夜间 / 跟随系统，并自动持久化保存）
enum TeraxAppearanceMode {
  light('light', '柔和日间'),
  dark('dark', '深邃夜间'),
  system('system', '跟随系统');

  const TeraxAppearanceMode(this.key, this.label);
  final String key;
  final String label;

  static TeraxAppearanceMode fromKey(String? raw) {
    switch (raw) {
      case 'light':
        return TeraxAppearanceMode.light;
      case 'system':
        return TeraxAppearanceMode.system;
      case 'dark':
      default:
        return TeraxAppearanceMode.dark;
    }
  }
}

/// 文字与界面清晰度档位（动态保障暗色/亮色下所有层级文字均清晰可读）
enum TeraxContrastLevel {
  soft('soft', '柔和护眼', '低眩光柔光，仍保证 ≥4.5:1 基础可读'),
  clear('clear', '清晰增强', '推荐默认：暗色次要文字与标签提亮更清晰'),
  high('high', '极清高对比', '纯白/墨黑主字 + 高亮次字与清晰边框');

  const TeraxContrastLevel(this.key, this.label, this.hint);
  final String key;
  final String label;
  final String hint;

  static TeraxContrastLevel fromKey(String? raw) {
    switch (raw) {
      case 'soft':
        return TeraxContrastLevel.soft;
      case 'high':
        return TeraxContrastLevel.high;
      case 'clear':
      default:
        return TeraxContrastLevel.clear;
    }
  }
}

/// 可持久化的用户外观配置快照
class TeraxThemePrefs {
  const TeraxThemePrefs({
    this.presetId = 'default',
    this.mode = TeraxAppearanceMode.dark,
    this.contrast = TeraxContrastLevel.clear,
    this.fontScale = 1.0,
    this.boldText = false,
  });

  final String presetId;
  final TeraxAppearanceMode mode;
  final TeraxContrastLevel contrast;
  final double fontScale;
  final bool boldText;

  Map<String, dynamic> toJson() => {
        'presetId': presetId,
        'mode': mode.key,
        'contrast': contrast.key,
        'fontScale': fontScale,
        'boldText': boldText,
      };

  static TeraxThemePrefs fromJson(Map<String, dynamic> j) {
    final rawPreset = (j['presetId'] ?? 'default').toString();
    final validPreset = teraxThemePresets.any((p) => p.id == rawPreset) ? rawPreset : 'default';
    final rawScale = j['fontScale'];
    final parsedScale = rawScale is num ? rawScale.toDouble() : double.tryParse('$rawScale') ?? 1.0;
    return TeraxThemePrefs(
      presetId: validPreset,
      mode: TeraxAppearanceMode.fromKey(j['mode']?.toString()),
      contrast: TeraxContrastLevel.fromKey(j['contrast']?.toString()),
      fontScale: parsedScale.clamp(0.88, 1.24).toDouble(),
      boldText: j['boldText'] == true,
    );
  }
}

/// 外观配置本地持久化状态（严禁在保存失败或退化为内存模式时虚报“已自动保存”）
enum TeraxPersistStatus {
  saved,
  saving,
  failed,
  memoryOnly,
}

/// 外观配置本地持久化接口（便于真机落盘与单测内存模拟）
abstract class TeraxThemeStorage {
  bool get isPersistent;
  String? get initError => null;
  TeraxThemePrefs? load();
  Future<bool> save(TeraxThemePrefs prefs);
  Future<bool> clear();
}

class MemoryThemeStorage implements TeraxThemeStorage {
  MemoryThemeStorage({
    TeraxThemePrefs? initial,
    this.isPersistent = false,
    this.initError,
    this.failWrites = false,
  }) : _saved = initial;

  TeraxThemePrefs? _saved;
  @override
  final bool isPersistent;
  @override
  final String? initError;
  bool failWrites;

  @override
  TeraxThemePrefs? load() => _saved;

  @override
  Future<bool> save(TeraxThemePrefs prefs) async {
    if (failWrites) return false;
    _saved = prefs;
    return true;
  }

  @override
  Future<bool> clear() async {
    if (failWrites) return false;
    _saved = null;
    return true;
  }
}

class SharedPreferencesThemeStorage implements TeraxThemeStorage {
  SharedPreferencesThemeStorage(this._prefs);

  static const String storageKey = 'terax.appearance.v1';
  final SharedPreferences _prefs;

  @override
  bool get isPersistent => true;

  @override
  String? get initError => null;

  static Future<TeraxThemeStorage> open() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      return SharedPreferencesThemeStorage(prefs);
    } catch (e) {
      return MemoryThemeStorage(isPersistent: false, initError: e.toString());
    }
  }

  @override
  TeraxThemePrefs? load() {
    try {
      final raw = _prefs.getString(storageKey);
      if (raw == null || raw.isEmpty) return null;
      final decoded = jsonDecode(raw);
      if (decoded is Map<String, dynamic>) {
        return TeraxThemePrefs.fromJson(decoded);
      }
      if (decoded is Map) {
        return TeraxThemePrefs.fromJson(Map<String, dynamic>.from(decoded));
      }
    } catch (_) {
      // 键类型损坏（如被写成 int/bool/List）或 JSON 损坏时安全降级回默认配置，严禁阻断启动
    }
    return null;
  }

  @override
  Future<bool> save(TeraxThemePrefs prefs) async {
    try {
      return await _prefs.setString(storageKey, jsonEncode(prefs.toJson()));
    } catch (_) {
      return false;
    }
  }

  @override
  Future<bool> clear() async {
    try {
      return await _prefs.remove(storageKey);
    } catch (_) {
      return false;
    }
  }
}

/// 护眼日夜双模 + 多预设主题色板
class TeraxThemePresetMeta {
  const TeraxThemePresetMeta({
    required this.id,
    required this.name,
    required this.group,
    required this.hint,
    required this.previewBg,
    required this.previewCard,
    required this.previewAccent,
  });

  final String id;
  final String name;
  final String group;
  final String hint;
  final Color previewBg;
  final Color previewCard;
  final Color previewAccent;
}

const List<TeraxThemePresetMeta> teraxThemePresets = [
  // 现代质感
  TeraxThemePresetMeta(
    id: 'default',
    name: '护眼默认',
    group: '现代质感',
    hint: '曜石蓝灰 / 柔和冷雾纸',
    previewBg: Color(0xFFECEFF4),
    previewCard: Color(0xFFF5F7FA),
    previewAccent: Color(0xFF2563EB),
  ),
  TeraxThemePresetMeta(
    id: 'liquid_glass',
    name: '液态玻璃',
    group: '现代质感',
    hint: '通透冰晶高光描边',
    previewBg: Color(0xFFDCE9F8),
    previewCard: Color(0xFFFFFFFF),
    previewAccent: Color(0xFF007AFF),
  ),
  TeraxThemePresetMeta(
    id: 'macos',
    name: '苹果',
    group: '现代质感',
    hint: '极简中性灰蓝质感',
    previewBg: Color(0xFFF5F5F7),
    previewCard: Color(0xFFFFFFFF),
    previewAccent: Color(0xFF007AFF),
  ),
  TeraxThemePresetMeta(
    id: 'azure',
    name: '晴空',
    group: '现代质感',
    hint: '清透冰蓝视觉氛围',
    previewBg: Color(0xFFDFF1FE),
    previewCard: Color(0xFFF8FCFF),
    previewAccent: Color(0xFF2563EB),
  ),
  TeraxThemePresetMeta(
    id: 'smartisan',
    name: '锤子胡桃',
    group: '现代质感',
    hint: '拟物温润胡桃与朱红',
    previewBg: Color(0xFF3C3028),
    previewCard: Color(0xFFF5F0EB),
    previewAccent: Color(0xFFC0392B),
  ),
  TeraxThemePresetMeta(
    id: 'neon_hk',
    name: '霓虹港',
    group: '现代质感',
    hint: '赛博绛红夜色霓虹',
    previewBg: Color(0xFF110D1E),
    previewCard: Color(0xFF1E1530),
    previewAccent: Color(0xFFE63950),
  ),
  // 国风雅韵
  TeraxThemePresetMeta(
    id: 'celadon',
    name: '青瓷',
    group: '国风雅韵',
    hint: '汝窑天青淡雅水色',
    previewBg: Color(0xFFD4EAEC),
    previewCard: Color(0xFFF6FBFC),
    previewAccent: Color(0xFF52858A),
  ),
  TeraxThemePresetMeta(
    id: 'cinnabar',
    name: '朱砂',
    group: '国风雅韵',
    hint: '故宫朱墙温润暖调',
    previewBg: Color(0xFFE8DBD5),
    previewCard: Color(0xFFF8F0EB),
    previewAccent: Color(0xFFB84A4A),
  ),
  TeraxThemePresetMeta(
    id: 'jade',
    name: '墨玉',
    group: '国风雅韵',
    hint: '深翠松烟 / 温润玉白',
    previewBg: Color(0xFF1F4A30),
    previewCard: Color(0xFF356649),
    previewAccent: Color(0xFF7EB08C),
  ),
  TeraxThemePresetMeta(
    id: 'indigo',
    name: '靛青',
    group: '国风雅韵',
    hint: '宣纸黛蓝沉稳质感',
    previewBg: Color(0xFFF0ECE4),
    previewCard: Color(0xFFFFFDF8),
    previewAccent: Color(0xFF3A5A8C),
  ),
];

class TeraxPalette {
  const TeraxPalette({
    required this.presetId,
    required this.dark,
    required this.contrast,
    required this.cardRadius,
    required this.controlRadius,
    required this.canvas,
    required this.rail,
    required this.topBar,
    required this.card,
    required this.cardSelected,
    required this.surfaceSub,
    required this.input,
    required this.mediaBg,
    required this.border,
    required this.borderStrong,
    required this.divider,
    required this.text,
    required this.textSecondary,
    required this.textMuted,
    required this.accent,
    required this.accentSoft,
    required this.accentBorder,
    required this.accentGradEnd,
    required this.accentButtonStart,
    required this.accentButtonEnd,
    required this.onAccentButton,
    required this.cyan,
    required this.cyanSoft,
    required this.success,
    required this.successSoft,
    required this.warning,
    required this.warningSoft,
    required this.orange,
    required this.orangeSoft,
    required this.danger,
    required this.dangerSoft,
    required this.purple,
    required this.purpleSoft,
  });

  final String presetId;
  final bool dark;
  final TeraxContrastLevel contrast;
  final double cardRadius;
  final double controlRadius;

  final Color canvas;
  final Color rail;
  final Color topBar;
  final Color card;
  final Color cardSelected;
  final Color surfaceSub;
  final Color input;
  final Color mediaBg;

  final Color border;
  final Color borderStrong;
  final Color divider;

  final Color text;
  final Color textSecondary;
  final Color textMuted;

  final Color accent;
  final Color accentSoft;
  final Color accentBorder;
  final Color accentGradEnd;
  final Color accentButtonStart;
  final Color accentButtonEnd;
  final Color onAccentButton;

  final Color cyan;
  final Color cyanSoft;
  final Color success;
  final Color successSoft;
  final Color warning;
  final Color warningSoft;
  final Color orange;
  final Color orangeSoft;
  final Color danger;
  final Color dangerSoft;
  final Color purple;
  final Color purpleSoft;

  /// 计算 WCAG 相对亮度对比度（范围 1.0 ~ 21.0）
  static double contrastRatio(Color a, Color b) {
    final l1 = a.computeLuminance();
    final l2 = b.computeLuminance();
    final hi = l1 > l2 ? l1 : l2;
    final lo = l1 > l2 ? l2 : l1;
    return (hi + 0.05) / (lo + 0.05);
  }

  /// 在全部实际底色集合上联合保证最小对比度
  static Color _ensureContrastAll(
    Color rawColor,
    List<Color> surfaces,
    double minRatio, {
    required bool dark,
  }) {
    var fg = rawColor;
    for (final bg in surfaces) {
      if (contrastRatio(fg, bg) < minRatio) {
        fg = _ensureContrast(fg, bg, minRatio + 0.04, dark: dark);
      }
    }
    return fg;
  }

  /// 针对胶囊前景与所有承载底色（canvas / rail / card / cardSelected / surfaceSub / input）及其半透明叠加底色联合保证最小对比度
  static Color _ensurePillTone(
    Color rawColor,
    List<Color> surfaces,
    double softAlpha,
    double minRatio, {
    required bool dark,
  }) {
    var fg = rawColor;
    for (var pass = 0; pass < 4; pass++) {
      final softBg = fg.withValues(alpha: softAlpha);
      final candidates = <Color>[
        ...surfaces,
        for (final s in surfaces) Color.alphaBlend(softBg, s),
      ];
      var worstBg = candidates.first;
      var worstRatio = contrastRatio(fg, worstBg);
      for (final bg in candidates.skip(1)) {
        final r = contrastRatio(fg, bg);
        if (r < worstRatio) {
          worstRatio = r;
          worstBg = bg;
        }
      }
      if (worstRatio >= minRatio) return fg;
      fg = _ensureContrast(fg, worstBg, minRatio + 0.08, dark: dark);
    }
    return fg;
  }

  /// 针对渐变实心按钮的起点 / 中点 / 终点三处实际背景联合保证文字对比度 >= minRatio
  static (Color, Color, Color) _ensureButtonGradient(
    Color rawStart,
    Color rawEnd, {
    double minRatio = 4.6,
  }) {
    const white = Color(0xFFFFFFFF);
    const ink = Color(0xFF0A111F);
    // 优先保证白字在渐变起/中/终点全部清晰（必要时适度压深偏亮的渐变端点，保留主色相）
    Color darkenForWhite(Color c) {
      if (contrastRatio(white, c) >= minRatio) return c;
      var lo = 0.0;
      var hi = 1.0;
      for (var i = 0; i < 12; i++) {
        final mid = (lo + hi) * 0.5;
        final cand = Color.lerp(c, const Color(0xFF07111F), mid)!;
        if (contrastRatio(white, cand) >= minRatio) {
          hi = mid;
        } else {
          lo = mid;
        }
      }
      return Color.lerp(c, const Color(0xFF07111F), hi)!;
    }

    var s = darkenForWhite(rawStart);
    var e = darkenForWhite(rawEnd);
    var mid = Color.lerp(s, e, 0.5)!;
    // 二次微调确保中点同样满足最小对比度
    for (var i = 0; i < 4 && contrastRatio(white, mid) < minRatio; i++) {
      s = Color.lerp(s, const Color(0xFF07111F), 0.12)!;
      e = Color.lerp(e, const Color(0xFF07111F), 0.12)!;
      mid = Color.lerp(s, e, 0.5)!;
    }
    final minWhite = [
      contrastRatio(white, s),
      contrastRatio(white, mid),
      contrastRatio(white, e),
    ].reduce((a, b) => a < b ? a : b);
    final minInk = [
      contrastRatio(ink, s),
      contrastRatio(ink, mid),
      contrastRatio(ink, e),
    ].reduce((a, b) => a < b ? a : b);
    return (s, e, minWhite >= minInk ? white : ink);
  }

  /// 保持原色相，按需向纯白（暗色模式）或深墨（亮色模式）柔和提亮/压暗至满足最小对比度
  static Color _ensureContrast(Color fg, Color bg, double minRatio, {required bool dark}) {
    if (contrastRatio(fg, bg) >= minRatio) return fg;
    final target = dark ? const Color(0xFFFFFFFF) : const Color(0xFF0A0F1A);
    var lo = 0.0;
    var hi = 1.0;
    for (var i = 0; i < 12; i++) {
      final mid = (lo + hi) * 0.5;
      final candidate = Color.lerp(fg, target, mid)!;
      if (contrastRatio(candidate, bg) >= minRatio) {
        hi = mid;
      } else {
        lo = mid;
      }
    }
    return Color.lerp(fg, target, hi)!;
  }

  Color toneColor(TxTone tone) {
    switch (tone) {
      case TxTone.accent:
        return accent;
      case TxTone.cyan:
        return cyan;
      case TxTone.purple:
        return purple;
      case TxTone.orange:
        return orange;
      case TxTone.success:
        return success;
      case TxTone.warning:
        return warning;
      case TxTone.danger:
        return danger;
      case TxTone.neutral:
        return textSecondary;
    }
  }

  Color toneBg(TxTone tone) {
    switch (tone) {
      case TxTone.accent:
        return accentSoft;
      case TxTone.cyan:
        return cyanSoft;
      case TxTone.purple:
        return purpleSoft;
      case TxTone.orange:
        return orangeSoft;
      case TxTone.success:
        return successSoft;
      case TxTone.warning:
        return warningSoft;
      case TxTone.danger:
        return dangerSoft;
      case TxTone.neutral:
        return surfaceSub;
    }
  }

  static TeraxPalette forPreset(
    String id,
    bool dark, {
    TeraxContrastLevel contrast = TeraxContrastLevel.clear,
  }) {
    switch (id) {
      case 'liquid_glass':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 14,
                canvas: const Color(0xFF0C1218),
                rail: const Color(0xFF090E14),
                card: const Color(0xFF151E2E),
                border: const Color(0xFF2E405B),
                text: const Color(0xFFF5F9FF),
                textSecondary: const Color(0xFFB8C9E2),
                accent: const Color(0xFF389BFF),
                accentGradEnd: const Color(0xFF38BDF8),
                buttonStart: const Color(0xFF0A84FF),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 14,
                canvas: const Color(0xFFECF1F6),
                rail: const Color(0xFFE3EAF2),
                card: const Color(0xFFFAFCFF),
                border: const Color(0xFFC9D7E8),
                text: const Color(0xFF0A1628),
                textSecondary: const Color(0xFF3A4A66),
                accent: const Color(0xFF007AFF),
                accentGradEnd: const Color(0xFF0EA5E9),
              );
      case 'macos':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFF161618),
                rail: const Color(0xFF111113),
                card: const Color(0xFF1E1E22),
                border: const Color(0xFF35353C),
                text: const Color(0xFFF5F5F7),
                textSecondary: const Color(0xFFB5B5BE),
                accent: const Color(0xFF4BA3FF),
                accentGradEnd: const Color(0xFF60A5FA),
                buttonStart: const Color(0xFF0A84FF),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFFEFEFF2),
                rail: const Color(0xFFE6E6EB),
                card: const Color(0xFFF9F9FB),
                border: const Color(0xFFD4D4DA),
                text: const Color(0xFF1D1D1F),
                textSecondary: const Color(0xFF56565E),
                accent: const Color(0xFF007AFF),
                accentGradEnd: const Color(0xFF3B82F6),
              );
      case 'azure':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFF12192D),
                rail: const Color(0xFF0D1323),
                card: const Color(0xFF1B243B),
                border: const Color(0xFF303F62),
                text: const Color(0xFFF2F6FC),
                textSecondary: const Color(0xFFB4C5E0),
                accent: const Color(0xFF60A5FA),
                accentGradEnd: const Color(0xFF22D3EE),
                buttonStart: const Color(0xFF2563EB),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFFE8F4FE),
                rail: const Color(0xFFDCEEFB),
                card: const Color(0xFFFCFEFF),
                border: const Color(0xFFC2DBF6),
                text: const Color(0xFF1E3A5F),
                textSecondary: const Color(0xFF476280),
                accent: const Color(0xFF2563EB),
                accentGradEnd: const Color(0xFF0284C7),
              );
      case 'smartisan':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 9,
                canvas: const Color(0xFF18120E),
                rail: const Color(0xFF110C08),
                card: const Color(0xFF261D16),
                border: const Color(0xFF4B3D2F),
                text: const Color(0xFFF0E7DD),
                textSecondary: const Color(0xFFC4B6A8),
                accent: const Color(0xFFFF7A6B),
                accentGradEnd: const Color(0xFFE74C3C),
                buttonStart: const Color(0xFFC0392B),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 9,
                canvas: const Color(0xFFE8E0D8),
                rail: const Color(0xFFDDD3C8),
                card: const Color(0xFFF5F0EB),
                border: const Color(0xFFC4B9AE),
                text: const Color(0xFF2C2016),
                textSecondary: const Color(0xFF5D4D42),
                accent: const Color(0xFFC0392B),
                accentGradEnd: const Color(0xFFE74C3C),
              );
      case 'neon_hk':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFF0B0814),
                rail: const Color(0xFF08060F),
                card: const Color(0xFF170F28),
                border: const Color(0xFF54253B),
                text: const Color(0xFFFFF2F6),
                textSecondary: const Color(0xFFDFB0BD),
                accent: const Color(0xFFFF6B81),
                accentGradEnd: const Color(0xFFE63950),
                buttonStart: const Color(0xFFD62B47),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFFFCECEF),
                rail: const Color(0xFFF8DFE5),
                card: const Color(0xFFFFFAFB),
                border: const Color(0xFFEBC3CE),
                text: const Color(0xFF3A0D1A),
                textSecondary: const Color(0xFF7B4052),
                accent: const Color(0xFFC8385A),
                accentGradEnd: const Color(0xFFE8637A),
              );
      case 'celadon':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 14,
                canvas: const Color(0xFF0E1E20),
                rail: const Color(0xFF0A1618),
                card: const Color(0xFF152E32),
                border: const Color(0xFF2E565C),
                text: const Color(0xFFE5FAFC),
                textSecondary: const Color(0xFFB1D8DD),
                accent: const Color(0xFF7FC4CA),
                accentGradEnd: const Color(0xFF52858A),
                buttonStart: const Color(0xFF3A7379),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 14,
                canvas: const Color(0xFFE2F0F1),
                rail: const Color(0xFFD5E9EB),
                card: const Color(0xFFF9FCFD),
                border: const Color(0xFFC0D9DC),
                text: const Color(0xFF1A3A3C),
                textSecondary: const Color(0xFF3E6A70),
                accent: const Color(0xFF3B6E73),
                accentGradEnd: const Color(0xFF52858A),
              );
      case 'cinnabar':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 11,
                canvas: const Color(0xFF180A08),
                rail: const Color(0xFF100605),
                card: const Color(0xFF2A1512),
                border: const Color(0xFF613129),
                text: const Color(0xFFF7E7DF),
                textSecondary: const Color(0xFFD7B2A0),
                accent: const Color(0xFFF08B8B),
                accentGradEnd: const Color(0xFFC95A5A),
                buttonStart: const Color(0xFFB84A4A),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 11,
                canvas: const Color(0xFFEFE4DF),
                rail: const Color(0xFFE6D7D0),
                card: const Color(0xFFF8F0EB),
                border: const Color(0xFFD9C1B8),
                text: const Color(0xFF3A1515),
                textSecondary: const Color(0xFF754437),
                accent: const Color(0xFFB84A4A),
                accentGradEnd: const Color(0xFFD97878),
              );
      case 'jade':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 12,
                canvas: const Color(0xFF0A1A0E),
                rail: const Color(0xFF071208),
                card: const Color(0xFF132D1C),
                border: const Color(0xFF2E593D),
                text: const Color(0xFFEEFFF4),
                textSecondary: const Color(0xFFB0D9BF),
                accent: const Color(0xFF79C791),
                accentGradEnd: const Color(0xFF34D399),
                buttonStart: const Color(0xFF237A4B),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 12,
                canvas: const Color(0xFFE6F0EA),
                rail: const Color(0xFFD9E8DF),
                card: const Color(0xFFF6FBF8),
                border: const Color(0xFFB9D5C4),
                text: const Color(0xFF122E1E),
                textSecondary: const Color(0xFF345D47),
                accent: const Color(0xFF226B45),
                accentGradEnd: const Color(0xFF15803D),
              );
      case 'indigo':
        return dark
            ? _build(
                id: id,
                dark: true,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFF0A0B1B),
                rail: const Color(0xFF070714),
                card: const Color(0xFF151833),
                border: const Color(0xFF323D68),
                text: const Color(0xFFEDF2FF),
                textSecondary: const Color(0xFFB5C7E8),
                accent: const Color(0xFF7CA5E0),
                accentGradEnd: const Color(0xFF3B82F6),
                buttonStart: const Color(0xFF345995),
              )
            : _build(
                id: id,
                dark: false,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFFF4F0E9),
                rail: const Color(0xFFECE6DC),
                card: const Color(0xFFFFFDF8),
                border: const Color(0xFFD6CFC4),
                text: const Color(0xFF1A2A44),
                textSecondary: const Color(0xFF475878),
                accent: const Color(0xFF3A5A8C),
                accentGradEnd: const Color(0xFF5C7EB0),
              );
      default:
        return dark
            ? _build(
                id: 'default',
                dark: true,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFF0E121A),
                rail: const Color(0xFF0A0D14),
                card: const Color(0xFF151B27),
                border: const Color(0xFF283347),
                text: const Color(0xFFECF2FA),
                textSecondary: const Color(0xFFB4C2D8),
                accent: const Color(0xFF60A5FA),
                accentGradEnd: const Color(0xFF0EA5E9),
                buttonStart: const Color(0xFF2563EB),
                surfaceSubOverride: const Color(0xFF1A2232),
                inputOverride: const Color(0xFF111722),
                mediaBgOverride: const Color(0xFF101622),
              )
            : _build(
                id: 'default',
                dark: false,
                contrast: contrast,
                radius: 13,
                canvas: const Color(0xFFECEFF4),
                rail: const Color(0xFFE4E8F0),
                card: const Color(0xFFF5F7FA),
                border: const Color(0xFFD5DCE7),
                text: const Color(0xFF1B2230),
                textSecondary: const Color(0xFF475469),
                accent: const Color(0xFF2563EB),
                accentGradEnd: const Color(0xFF0284C7),
                surfaceSubOverride: const Color(0xFFE7ECF3),
                inputOverride: const Color(0xFFE5E9F1),
                mediaBgOverride: const Color(0xFFE9EEF5),
              );
    }
  }

  static TeraxPalette _build({
    required String id,
    required bool dark,
    required TeraxContrastLevel contrast,
    required double radius,
    required Color canvas,
    required Color rail,
    required Color card,
    required Color border,
    required Color text,
    required Color textSecondary,
    required Color accent,
    required Color accentGradEnd,
    Color? buttonStart,
    Color? surfaceSubOverride,
    Color? inputOverride,
    Color? mediaBgOverride,
  }) {
    final surfaceSub = surfaceSubOverride ?? Color.lerp(card, canvas, 0.45)!;
    final input = inputOverride ?? Color.lerp(canvas, card, 0.35)!;
    final mediaBg = mediaBgOverride ?? (dark ? Color.lerp(rail, card, 0.45)! : Color.lerp(canvas, card, 0.5)!);

    // 针对 3 档清晰度设定目标对比度下限（严格满足 WCAG AA / AAA）
    final double minText;
    final double minSecondary;
    final double minMuted;
    final double minAccent;
    final double minSemantic;
    final double borderBoost;
    final double softAlpha;
    switch (contrast) {
      case TeraxContrastLevel.soft:
        minText = dark ? 11.2 : 10.5;
        minSecondary = dark ? 6.6 : 5.8;
        minMuted = dark ? 4.6 : 4.6;
        minAccent = dark ? 5.0 : 4.6;
        minSemantic = dark ? 5.0 : 4.5;
        borderBoost = 0.0;
        softAlpha = dark ? 0.14 : 0.11;
      case TeraxContrastLevel.clear:
        minText = dark ? 13.8 : 12.2;
        minSecondary = dark ? 8.6 : 7.0;
        minMuted = dark ? 6.0 : 5.2;
        minAccent = dark ? 6.4 : 5.0;
        minSemantic = dark ? 6.0 : 4.9;
        borderBoost = dark ? 0.14 : 0.08;
        softAlpha = dark ? 0.17 : 0.12;
      case TeraxContrastLevel.high:
        minText = dark ? 16.5 : 15.0;
        minSecondary = dark ? 11.8 : 9.4;
        minMuted = dark ? 8.4 : 7.0;
        minAccent = dark ? 8.4 : 6.8;
        minSemantic = dark ? 7.8 : 6.4;
        borderBoost = dark ? 0.30 : 0.24;
        softAlpha = dark ? 0.22 : 0.15;
    }

    // 先基于初始强调色与真实承载底色列表计算选中卡底色，再联合校准所有文本与胶囊
    final initialSelected = Color.alphaBlend(accent.withValues(alpha: dark ? 0.15 : 0.09), card);
    final prelimSurfaces = [canvas, rail, card, initialSelected, surfaceSub, input];
    var effAccent = _ensurePillTone(accent, prelimSurfaces, softAlpha, minAccent, dark: dark);
    final cardSelected = Color.alphaBlend(effAccent.withValues(alpha: dark ? 0.15 : 0.09), card);
    final allSurfaces = [canvas, rail, card, cardSelected, surfaceSub, input];
    // 复校强调色在最终 cardSelected 及其叠加胶囊底色上的对比度
    effAccent = _ensurePillTone(effAccent, allSurfaces, softAlpha, minAccent, dark: dark);

    final effText = _ensureContrastAll(text, allSurfaces, minText, dark: dark);
    final effSecondary = _ensureContrastAll(textSecondary, allSurfaces, minSecondary, dark: dark);
    final rawMuted = Color.lerp(effSecondary, canvas, dark ? 0.14 : 0.20)!;
    final effMuted = _ensureContrastAll(rawMuted, allSurfaces, minMuted, dark: dark);

    final effBorder = borderBoost > 0 ? Color.lerp(border, effText, borderBoost)! : border;
    final effBorderStrong = Color.lerp(effBorder, effText, dark ? 0.22 : 0.18)!;
    final effDivider = Color.lerp(effBorder, card, contrast == TeraxContrastLevel.high ? 0.18 : 0.34)!;

    // 实心主按钮渐变起/中/终点与按钮文字色联合保障 >= 4.6:1
    final (btnStart, btnEnd, onBtn) = _ensureButtonGradient(buttonStart ?? accent, accentGradEnd);

    final cyan = _ensurePillTone(
      dark ? const Color(0xFF38BDF8) : const Color(0xFF0369A1),
      allSurfaces,
      softAlpha,
      minSemantic,
      dark: dark,
    );
    final success = _ensurePillTone(
      dark ? const Color(0xFF34D399) : const Color(0xFF0E8A5D),
      allSurfaces,
      softAlpha,
      minSemantic,
      dark: dark,
    );
    final warning = _ensurePillTone(
      dark ? const Color(0xFFFBBF24) : const Color(0xFFB45309),
      allSurfaces,
      softAlpha + 0.01,
      minSemantic,
      dark: dark,
    );
    final orange = _ensurePillTone(
      dark ? const Color(0xFFFB923C) : const Color(0xFFEA580C),
      allSurfaces,
      softAlpha,
      minSemantic,
      dark: dark,
    );
    final danger = _ensurePillTone(
      dark ? const Color(0xFFF87171) : const Color(0xFFC81E1E),
      allSurfaces,
      softAlpha,
      minSemantic,
      dark: dark,
    );
    final purple = _ensurePillTone(
      dark ? const Color(0xFFC084FC) : const Color(0xFF6D28D9),
      allSurfaces,
      softAlpha,
      minSemantic,
      dark: dark,
    );

    return TeraxPalette(
      presetId: id,
      dark: dark,
      contrast: contrast,
      cardRadius: radius,
      controlRadius: (radius - 3).clamp(6, 12).toDouble(),
      canvas: canvas,
      rail: rail,
      topBar: canvas,
      card: card,
      cardSelected: cardSelected,
      surfaceSub: surfaceSub,
      input: input,
      mediaBg: mediaBg,
      border: effBorder,
      borderStrong: effBorderStrong,
      divider: effDivider,
      text: effText,
      textSecondary: effSecondary,
      textMuted: effMuted,
      accent: effAccent,
      accentSoft: effAccent.withValues(alpha: softAlpha),
      accentBorder: effAccent.withValues(alpha: dark ? 0.44 : 0.34),
      accentGradEnd: accentGradEnd,
      accentButtonStart: btnStart,
      accentButtonEnd: btnEnd,
      onAccentButton: onBtn,
      cyan: cyan,
      cyanSoft: cyan.withValues(alpha: softAlpha),
      success: success,
      successSoft: success.withValues(alpha: softAlpha),
      warning: warning,
      warningSoft: warning.withValues(alpha: softAlpha + 0.01),
      orange: orange,
      orangeSoft: orange.withValues(alpha: softAlpha),
      danger: danger,
      dangerSoft: danger.withValues(alpha: softAlpha),
      purple: purple,
      purpleSoft: purple.withValues(alpha: softAlpha),
    );
  }
}

class TeraxThemeController extends ChangeNotifier {
  TeraxThemeController({
    TeraxThemeStorage? storage,
    String presetId = 'default',
    bool? dark,
    TeraxAppearanceMode? mode,
    TeraxContrastLevel contrast = TeraxContrastLevel.clear,
    double fontScale = 1.0,
    bool boldText = false,
    Brightness platformBrightness = Brightness.dark,
  })  : _storage = storage,
        _platformBrightness = platformBrightness {
    final saved = storage?.load();
    if (saved != null) {
      _presetId = saved.presetId;
      _mode = saved.mode;
      _contrast = saved.contrast;
      _fontScale = saved.fontScale;
      _boldText = saved.boldText;
    } else {
      _presetId = presetId;
      _mode = mode ?? (dark == false ? TeraxAppearanceMode.light : TeraxAppearanceMode.dark);
      _contrast = contrast;
      _fontScale = fontScale.clamp(0.88, 1.24).toDouble();
      _boldText = boldText;
    }
    _persistStatus = (storage != null && storage.isPersistent)
        ? TeraxPersistStatus.saved
        : TeraxPersistStatus.memoryOnly;
    _lastPersistError = storage?.initError;
  }

  final TeraxThemeStorage? _storage;
  Brightness _platformBrightness;
  late String _presetId;
  late TeraxAppearanceMode _mode;
  late TeraxContrastLevel _contrast;
  late double _fontScale;
  late bool _boldText;
  late TeraxPersistStatus _persistStatus;
  String? _lastPersistError;
  int _persistSeq = 0;
  bool _disposed = false;
  Future<bool> _lastSave = Future.value(true);

  String get presetId => _presetId;
  TeraxAppearanceMode get mode => _mode;
  TeraxContrastLevel get contrast => _contrast;
  double get fontScale => _fontScale;
  bool get boldText => _boldText;
  bool get isPersisted => _storage?.isPersistent ?? false;
  TeraxPersistStatus get persistStatus => _persistStatus;
  String? get lastPersistError => _lastPersistError;
  Future<bool> get lastSaveFuture => _lastSave;

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }

  bool get dark {
    switch (_mode) {
      case TeraxAppearanceMode.light:
        return false;
      case TeraxAppearanceMode.dark:
        return true;
      case TeraxAppearanceMode.system:
        return _platformBrightness == Brightness.dark;
    }
  }

  TeraxPalette get palette => TeraxPalette.forPreset(_presetId, dark, contrast: _contrast);

  TeraxThemePresetMeta get presetMeta => teraxThemePresets.firstWhere(
        (m) => m.id == _presetId,
        orElse: () => teraxThemePresets.first,
      );

  TeraxThemePrefs snapshot() => TeraxThemePrefs(
        presetId: _presetId,
        mode: _mode,
        contrast: _contrast,
        fontScale: _fontScale,
        boldText: _boldText,
      );

  Future<bool> _persist() {
    final store = _storage;
    if (store == null || !store.isPersistent) {
      _persistStatus = TeraxPersistStatus.memoryOnly;
      _lastSave = Future.value(false);
      return _lastSave;
    }
    final seq = ++_persistSeq;
    _persistStatus = TeraxPersistStatus.saving;
    _lastPersistError = null;
    final snap = snapshot();
    final future = () async {
      try {
        final ok = await store.save(snap);
        if (!_disposed && seq == _persistSeq) {
          _persistStatus = ok ? TeraxPersistStatus.saved : TeraxPersistStatus.failed;
          _lastPersistError = ok ? null : '本地存储写入返回失败';
          notifyListeners();
        }
        return ok;
      } catch (e) {
        if (!_disposed && seq == _persistSeq) {
          _persistStatus = TeraxPersistStatus.failed;
          _lastPersistError = e.toString();
          notifyListeners();
        }
        return false;
      }
    }();
    _lastSave = future;
    return future;
  }

  Future<bool> retryPersist() {
    final f = _persist();
    if (!_disposed) notifyListeners();
    return f;
  }

  void setPlatformBrightness(Brightness b) {
    if (_platformBrightness == b) return;
    _platformBrightness = b;
    if (_mode == TeraxAppearanceMode.system) {
      notifyListeners();
    }
  }

  void setPreset(String id) {
    if (_presetId == id) return;
    _presetId = id;
    _persist();
    notifyListeners();
  }

  void setMode(TeraxAppearanceMode next) {
    if (_mode == next) return;
    _mode = next;
    _persist();
    notifyListeners();
  }

  void setDark(bool dark) {
    setMode(dark ? TeraxAppearanceMode.dark : TeraxAppearanceMode.light);
  }

  void toggleDark() => setDark(!dark);

  void setContrast(TeraxContrastLevel level) {
    if (_contrast == level) return;
    _contrast = level;
    _persist();
    notifyListeners();
  }

  void setFontScale(double v) {
    final next = v.clamp(0.88, 1.24).toDouble();
    if ((_fontScale - next).abs() < 0.005) return;
    _fontScale = next;
    _persist();
    notifyListeners();
  }

  void setBoldText(bool enabled) {
    if (_boldText == enabled) return;
    _boldText = enabled;
    _persist();
    notifyListeners();
  }

  void resetDefaults() {
    _presetId = 'default';
    _mode = TeraxAppearanceMode.dark;
    _contrast = TeraxContrastLevel.clear;
    _fontScale = 1.0;
    _boldText = false;
    _persist();
    notifyListeners();
  }

  ThemeData buildThemeData() {
    final p = palette;
    final brightness = p.dark ? Brightness.dark : Brightness.light;
    Color onSolid(Color background) {
      const light = Color(0xFFFFFFFF);
      const dark = Color(0xFF0A0F1A);
      return TeraxPalette.contrastRatio(light, background) >= TeraxPalette.contrastRatio(dark, background)
          ? light
          : dark;
    }
    return ThemeData(
      useMaterial3: true,
      brightness: brightness,
      scaffoldBackgroundColor: p.canvas,
      canvasColor: p.canvas,
      cardColor: p.card,
      dividerColor: p.divider,
      colorScheme: ColorScheme(
        brightness: brightness,
        primary: p.accent,
        onPrimary: onSolid(p.accent),
        secondary: p.cyan,
        onSecondary: onSolid(p.cyan),
        error: p.danger,
        onError: onSolid(p.danger),
        surface: p.card,
        onSurface: p.text,
      ),
      textTheme: (p.dark ? Typography.whiteMountainView : Typography.blackMountainView).apply(
        bodyColor: p.text,
        displayColor: p.text,
      ),
      snackBarTheme: SnackBarThemeData(
        backgroundColor: p.card,
        contentTextStyle: TextStyle(color: p.text, fontSize: 13),
        behavior: SnackBarBehavior.floating,
      ),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: p.card,
        surfaceTintColor: Colors.transparent,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(18)),
        ),
      ),
    );
  }
}

class TeraxThemeScope extends InheritedNotifier<TeraxThemeController> {
  const TeraxThemeScope({
    super.key,
    required TeraxThemeController controller,
    required super.child,
  }) : super(notifier: controller);

  static TeraxThemeController of(BuildContext context) {
    final scope = context.dependOnInheritedWidgetOfExactType<TeraxThemeScope>();
    assert(scope != null, 'TeraxThemeScope not found in widget tree');
    return scope!.notifier!;
  }

  static TeraxPalette paletteOf(BuildContext context) => of(context).palette;
}
