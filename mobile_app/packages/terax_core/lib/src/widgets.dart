import 'dart:async';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:terax_kit/terax_kit.dart';
import 'api_client.dart';
import 'app_state.dart';
import 'models.dart';
import 'spec_meta.dart';
import 'theme.dart';

bool _isSafeImageUrl(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) return false;
  final uri = Uri.tryParse(trimmed);
  if (uri == null || uri.host.isEmpty) return false;
  final scheme = uri.scheme.toLowerCase();
  if (scheme == 'https') return true;
  return !kReleaseMode && scheme == 'http';
}

int _decodeCacheExtent(BuildContext context, double? logicalExtent) {
  final dpr = MediaQuery.devicePixelRatioOf(context).clamp(1.0, 3.0);
  final base = (logicalExtent != null && logicalExtent.isFinite && logicalExtent > 0) ? logicalExtent : 180.0;
  return (base * dpr).round().clamp(64, 768);
}

/// 公共等宽数字样式（tabular-nums）
TextStyle txMonoStyle(
  TeraxPalette p, {
  double size = 12,
  FontWeight weight = FontWeight.w600,
  Color? color,
}) {
  return TextStyle(
    fontFamily: 'monospace',
    fontSize: size,
    fontWeight: weight,
    color: color ?? p.text,
    fontFeatures: const [FontFeature.tabularFigures()],
  );
}

/// 1px 精描卡片容器
class TxCard extends StatelessWidget {
  const TxCard({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.all(12),
    this.margin,
    this.onTap,
    this.selected = false,
    this.borderColor,
    this.backgroundColor,
    this.radius,
  });

  final Widget child;
  final EdgeInsetsGeometry padding;
  final EdgeInsetsGeometry? margin;
  final VoidCallback? onTap;
  final bool selected;
  final Color? borderColor;
  final Color? backgroundColor;
  final double? radius;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final r = radius ?? p.cardRadius;
    final bg = backgroundColor ?? (selected ? p.cardSelected : p.card);
    final bc = borderColor ?? (selected ? p.accentBorder : p.border);
    final box = Container(
      margin: margin,
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(r),
        border: Border.all(color: bc, width: 1),
        boxShadow: [
          BoxShadow(
            color: p.dark ? const Color(0x30000000) : const Color(0x0C0F172A),
            blurRadius: p.dark ? 10 : 8,
            offset: const Offset(0, 2),
          ),
        ],
      ),
      child: Material(
        color: Colors.transparent,
        borderRadius: BorderRadius.circular(r),
        clipBehavior: Clip.antiAlias,
        child: onTap != null
            ? InkWell(
                onTap: onTap,
                splashColor: p.accentSoft,
                highlightColor: p.accentSoft.withValues(alpha: 0.08),
                child: Padding(padding: padding, child: child),
              )
            : Padding(padding: padding, child: child),
      ),
    );
    return box;
  }
}

/// 语义彩色胶囊（金额绿 / 核心蓝 / 带宽青 / AI紫 / 功耗橙 / 危险红）
class TxPill extends StatelessWidget {
  const TxPill({
    super.key,
    required this.label,
    this.tone = TxTone.neutral,
    this.icon,
    this.mono = false,
    this.compact = false,
    this.customColor,
  });

  final String label;
  final TxTone tone;
  final IconData? icon;
  final bool mono;
  final bool compact;
  final Color? customColor;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final fg = customColor ?? p.toneColor(tone);
    final bg = customColor != null ? customColor!.withValues(alpha: 0.14) : p.toneBg(tone);
    return Container(
      padding: EdgeInsets.symmetric(horizontal: compact ? 6 : 8, vertical: compact ? 2 : 3),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(compact ? 6 : 999),
        border: Border.all(
          color: fg.withValues(
            alpha: tone == TxTone.neutral && customColor == null
                ? (p.dark ? 0.24 : 0.16)
                : (p.dark ? 0.38 : 0.28),
          ),
          width: 0.85,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(icon, size: compact ? 11 : 12, color: fg),
            const SizedBox(width: 3),
          ],
          Flexible(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: mono
                  ? txMonoStyle(p, size: compact ? 10.5 : 11, weight: FontWeight.w700, color: fg)
                  : TextStyle(fontSize: compact ? 10.5 : 11, fontWeight: FontWeight.w600, color: fg, height: 1.15),
            ),
          ),
        ],
      ),
    );
  }
}

/// 可选筛选项胶囊（顶部筛选栏）
class TxFilterPill extends StatelessWidget {
  const TxFilterPill({
    super.key,
    required this.label,
    required this.active,
    required this.onTap,
    this.icon,
    this.danger = false,
  });

  final String label;
  final bool active;
  final VoidCallback onTap;
  final IconData? icon;
  final bool danger;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final activeFg = danger ? p.danger : p.accent;
    final activeBg = danger ? p.dangerSoft : p.accentSoft;
    final activeBorder = danger ? p.danger.withValues(alpha: 0.55) : p.accentBorder;
    return Material(
      color: active ? activeBg : p.card,
      borderRadius: BorderRadius.circular(999),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 6),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(999),
            border: Border.all(color: active ? activeBorder : p.border, width: 1),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (icon != null) ...[
                Icon(icon, size: 13, color: active ? activeFg : p.textSecondary),
                const SizedBox(width: 4),
              ],
              Text(
                label,
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: active ? FontWeight.w700 : FontWeight.w500,
                  color: active ? activeFg : p.textSecondary,
                  height: 1.1,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// 分段切换胶囊（视图模式切换器）
class TxSegmentedToggle<T> extends StatelessWidget {
  const TxSegmentedToggle({
    super.key,
    required this.value,
    required this.items,
    required this.onChanged,
  });

  final T value;
  final List<(T, String, IconData?)> items;
  final ValueChanged<T> onChanged;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Container(
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(
        color: p.input,
        borderRadius: BorderRadius.circular(p.controlRadius),
        border: Border.all(color: p.border, width: 1),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: items.map((entry) {
          final isSel = entry.$1 == value;
          return Expanded(
            child: GestureDetector(
              onTap: () => onChanged(entry.$1),
              child: AnimatedContainer(
                duration: const Duration(milliseconds: 160),
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
                decoration: BoxDecoration(
                  color: isSel ? p.card : Colors.transparent,
                  borderRadius: BorderRadius.circular(p.controlRadius - 2),
                  border: isSel ? Border.all(color: p.border, width: 0.8) : null,
                ),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    if (entry.$3 != null) ...[
                      Icon(entry.$3, size: 13.5, color: isSel ? p.accent : p.textSecondary),
                      const SizedBox(width: 4),
                    ],
                    Flexible(
                      child: Text(
                        entry.$2,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: isSel ? FontWeight.w700 : FontWeight.w500,
                          color: isSel ? p.accent : p.textSecondary,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          );
        }).toList(),
      ),
    );
  }
}

/// 按钮组件（图标 + 简洁明确中文文案）
class TxActionButton extends StatelessWidget {
  const TxActionButton({
    super.key,
    required this.label,
    required this.onTap,
    this.icon,
    this.primary = false,
    this.active = false,
    this.compact = false,
    this.loading = false,
    this.expand = false,
  });

  final String label;
  final VoidCallback? onTap;
  final IconData? icon;
  final bool primary;
  final bool active;
  final bool compact;
  final bool loading;
  final bool expand;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final fg = primary
        ? p.onAccentButton
        : active
            ? p.accent
            : p.textSecondary;
    final box = Container(
      height: compact ? 30 : 38,
      padding: EdgeInsets.symmetric(horizontal: compact ? 10 : 14),
      decoration: BoxDecoration(
        gradient: primary
            ? LinearGradient(colors: [p.accentButtonStart, p.accentButtonEnd])
            : null,
        color: primary ? null : (active ? p.accentSoft : p.surfaceSub),
        borderRadius: BorderRadius.circular(compact ? 8 : p.controlRadius),
        border: primary
            ? null
            : Border.all(color: active ? p.accentBorder : p.border, width: 1),
      ),
      child: Row(
        mainAxisSize: expand ? MainAxisSize.max : MainAxisSize.min,
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          if (loading) ...[
            SizedBox(
              width: 13,
              height: 13,
              child: CircularProgressIndicator(strokeWidth: 2, color: fg),
            ),
            const SizedBox(width: 6),
          ] else if (icon != null) ...[
            Icon(icon, size: compact ? 13.5 : 15, color: fg),
            const SizedBox(width: 5),
          ],
          Flexible(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: compact ? 11.5 : 12.5,
                fontWeight: FontWeight.w600,
                color: fg,
              ),
            ),
          ),
        ],
      ),
    );
    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: loading ? null : onTap,
        borderRadius: BorderRadius.circular(compact ? 8 : p.controlRadius),
        child: box,
      ),
    );
  }
}

/// 仪表 KPI 卡（顶部数据卡片）
class TxKpiTile extends StatelessWidget {
  const TxKpiTile({
    super.key,
    required this.label,
    required this.value,
    required this.tone,
    this.unit = '',
    this.caption = '',
  });

  final String label;
  final String value;
  final TxTone tone;
  final String unit;
  final String caption;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final c = p.toneColor(tone);
    return TxCard(
      padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 9),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(label, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontSize: 11, color: p.textSecondary, fontWeight: FontWeight.w600)),
          const SizedBox(height: 3),
          Row(
            crossAxisAlignment: CrossAxisAlignment.baseline,
            textBaseline: TextBaseline.alphabetic,
            children: [
              Flexible(
                child: Text(
                  value,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: txMonoStyle(p, size: 17, weight: FontWeight.w800, color: c),
                ),
              ),
              if (unit.isNotEmpty) ...[
                const SizedBox(width: 3),
                Text(unit, style: TextStyle(fontSize: 10.5, color: p.textSecondary)),
              ],
            ],
          ),
          if (caption.isNotEmpty) ...[
            const SizedBox(height: 2),
            Text(caption, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontSize: 10.5, color: p.textMuted)),
          ],
        ],
      ),
    );
  }
}

/// 官方 TeraX 品牌 Logo（复用 server_admin_ui/public/logo.webp）
class TxBrandLogo extends StatelessWidget {
  const TxBrandLogo({super.key, this.size = 34});
  final double size;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(size * 0.27),
        boxShadow: [
          BoxShadow(
            color: p.accent.withValues(alpha: p.dark ? 0.28 : 0.16),
            blurRadius: 8,
            offset: const Offset(0, 2),
          ),
        ],
      ),
      clipBehavior: Clip.antiAlias,
      child: Image.asset(
        'assets/logo.webp',
        package: 'terax_core',
        width: size,
        height: size,
        fit: BoxFit.contain,
      ),
    );
  }
}

/// 顶栏命令条（TX 品牌标志 + 状态绿点 + 10 套主题抽屉 + 日夜切换）
class TxTopBar extends StatelessWidget {
  const TxTopBar({
    super.key,
    required this.title,
    this.subtitle,
    this.trailing,
  });

  final String title;
  final String? subtitle;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final themeCtrl = TeraxThemeScope.of(context);
    final p = themeCtrl.palette;
    final state = TeraxStateScope.of(context);
    final online = state.error == null && (state.stats.totalItems > 0 || state.allItems.isNotEmpty);
    final totalCount = state.totalCatalogItems;

    return Container(
      padding: EdgeInsets.only(
        top: MediaQuery.paddingOf(context).top + 8,
        left: 14,
        right: 12,
        bottom: 9,
      ),
      decoration: BoxDecoration(
        color: p.topBar,
        border: Border(bottom: BorderSide(color: p.divider, width: 1)),
      ),
      child: Row(
        children: [
          // 官方 TeraX 品牌 Logo
          const TxBrandLogo(size: 34),
          const SizedBox(width: 9),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Row(
                  children: [
                    Flexible(
                      child: Text(
                        title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w800,
                          color: p.text,
                          letterSpacing: 0.2,
                        ),
                      ),
                    ),
                    const SizedBox(width: 6),
                    // 在线状态绿点胶囊
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                      decoration: BoxDecoration(
                        color: online ? p.successSoft : p.warningSoft,
                        borderRadius: BorderRadius.circular(999),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Container(
                            width: 6,
                            height: 6,
                            decoration: BoxDecoration(
                              color: online ? p.success : p.warning,
                              shape: BoxShape.circle,
                            ),
                          ),
                          const SizedBox(width: 4),
                          Text(
                            online ? '${formatScaleCount(totalCount)}款' : (state.loading ? '同步中' : '离线'),
                            style: txMonoStyle(
                              p,
                              size: 10,
                              weight: FontWeight.w700,
                              color: online ? p.success : p.warning,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                if (subtitle != null && subtitle!.isNotEmpty)
                  Text(
                    subtitle!,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(fontSize: 11, color: p.textSecondary),
                  ),
              ],
            ),
          ),
          if (trailing != null) ...[
            trailing!,
            const SizedBox(width: 6),
          ],
          // 主题设置按钮（彩色点 + 调色盘图标）
          Material(
            color: p.card,
            borderRadius: BorderRadius.circular(9),
            child: InkWell(
              onTap: () => showTxThemeSheet(context),
              borderRadius: BorderRadius.circular(9),
              child: Container(
                height: 32,
                padding: const EdgeInsets.symmetric(horizontal: 8),
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(9),
                  border: Border.all(color: p.border, width: 1),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      width: 8,
                      height: 8,
                      decoration: BoxDecoration(color: p.accent, shape: BoxShape.circle),
                    ),
                    const SizedBox(width: 5),
                    Icon(Icons.palette_outlined, size: 15, color: p.accent),
                  ],
                ),
              ),
            ),
          ),
          const SizedBox(width: 6),
          // 一键日夜切换
          Material(
            color: p.card,
            borderRadius: BorderRadius.circular(9),
            child: InkWell(
              onTap: themeCtrl.toggleDark,
              borderRadius: BorderRadius.circular(9),
              child: Container(
                width: 32,
                height: 32,
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(9),
                  border: Border.all(color: p.border, width: 1),
                ),
                child: Icon(
                  p.dark ? Icons.wb_sunny_outlined : Icons.dark_mode_outlined,
                  size: 16,
                  color: p.textSecondary,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// 硬件 Studio WebP 缩略图（失败或无图时渲染精致品牌芯片铭牌）
class TxHardwareThumb extends StatelessWidget {
  const TxHardwareThumb({
    super.key,
    required this.item,
    this.width,
    this.height,
    this.borderRadius = 10,
    this.showBadges = false,
  });

  final EffectiveHardwareItem item;
  final double? width;
  final double? height;
  final double borderRadius;
  final bool showBadges;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final accent = brandAccentColorOf(item);
    return Container(
      width: width,
      height: height,
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        color: p.mediaBg,
        borderRadius: BorderRadius.circular(borderRadius),
        border: Border.all(color: p.border, width: 0.9),
      ),
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (_isSafeImageUrl(item.imageUrl))
            Padding(
              padding: const EdgeInsets.all(6),
              child: Image.network(
                item.imageUrl,
                fit: BoxFit.contain,
                cacheWidth: _decodeCacheExtent(context, width),
                cacheHeight: _decodeCacheExtent(context, height),
                loadingBuilder: (ctx, child, progress) {
                  if (progress == null) return child;
                  return _SiliconPlate(item: item, accent: accent);
                },
                errorBuilder: (_, __, ___) => _SiliconPlate(item: item, accent: accent),
              ),
            )
          else
            _SiliconPlate(item: item, accent: accent),
          if (showBadges)
            Positioned(
              top: 6,
              left: 6,
              right: 6,
              child: Row(
                children: [
                  Flexible(
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                      decoration: BoxDecoration(
                        color: const Color(0xCC0F172A),
                        borderRadius: BorderRadius.circular(6),
                        border: Border.all(color: const Color(0x33FFFFFF), width: 0.6),
                      ),
                      child: Text(
                        TeraxStateScope.of(context).categoryLabel(item.category),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 9.5, fontWeight: FontWeight.w700, color: Color(0xFFF1F5F9)),
                      ),
                    ),
                  ),
                  if (item.dieCode.isNotEmpty) ...[
                    const SizedBox(width: 4),
                    Flexible(
                      child: Container(
                        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                        decoration: BoxDecoration(
                          color: const Color(0xCC0C2239),
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(color: const Color(0x7738BDF8), width: 0.7),
                        ),
                        child: Text(
                          item.dieCode,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontFamily: 'monospace',
                            fontSize: 9.5,
                            fontWeight: FontWeight.w700,
                            color: Color(0xFFBAE6FD),
                          ),
                        ),
                      ),
                    ),
                  ],
                  const Spacer(),
                  if (item.isModded || item.kind == 'variant')
                    Container(
                      margin: const EdgeInsets.only(left: 4),
                      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                      decoration: BoxDecoration(
                        color: item.isModded ? const Color(0xE6F43F5E) : const Color(0xE62563EB),
                        borderRadius: BorderRadius.circular(6),
                      ),
                      child: Text(
                        item.isModded ? '魔改' : '非公',
                        style: const TextStyle(fontSize: 9.5, fontWeight: FontWeight.w700, color: Colors.white),
                      ),
                    ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

class _SiliconPlate extends StatelessWidget {
  const _SiliconPlate({required this.item, required this.accent});
  final EffectiveHardwareItem item;
  final Color accent;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return LayoutBuilder(
      builder: (context, constraints) {
        final h = constraints.maxHeight.isFinite ? constraints.maxHeight : 54.0;
        final compact = h < 70;
        final boxSize = compact ? (h * 0.56).clamp(18.0, 28.0) : (h >= 140 ? 44.0 : 32.0);
        final iconSize = boxSize * 0.58;
        return Container(
          decoration: BoxDecoration(
            gradient: RadialGradient(
              center: const Alignment(0, -0.15),
              radius: 0.95,
              colors: [accent.withValues(alpha: 0.26), p.mediaBg],
            ),
          ),
          alignment: Alignment.center,
          padding: EdgeInsets.all(compact ? 3 : 8),
          child: FittedBox(
            fit: BoxFit.scaleDown,
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              mainAxisSize: MainAxisSize.min,
              children: [
                Container(
                  width: boxSize,
                  height: boxSize,
                  decoration: BoxDecoration(
                    color: accent.withValues(alpha: 0.18),
                    borderRadius: BorderRadius.circular(compact ? 7 : 10),
                    border: Border.all(color: accent.withValues(alpha: 0.45), width: 0.9),
                  ),
                  child: Icon(categoryIconOf(item.category), size: iconSize, color: accent),
                ),
                if (!compact && item.brand.isNotEmpty) ...[
                  const SizedBox(height: 6),
                  Text(
                    item.brand,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: h >= 140 ? 12.5 : 10.5,
                      fontWeight: FontWeight.w800,
                      color: p.textSecondary,
                    ),
                  ),
                  if (h >= 140 && item.architecture.isNotEmpty) ...[
                    const SizedBox(height: 2),
                    Text(
                      item.architecture,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
                    ),
                  ],
                ],
              ],
            ),
          ),
        );
      },
    );
  }
}

/// 表单选择器行（点击弹出带搜索的 BottomSheet，手机端比下拉框顺滑十倍）
class TxPickerField extends StatelessWidget {
  const TxPickerField({
    super.key,
    required this.label,
    required this.valueText,
    required this.onTap,
    this.subtitle,
    this.icon,
  });

  final String label;
  final String valueText;
  final String? subtitle;
  final IconData? icon;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Material(
      color: p.input,
      borderRadius: BorderRadius.circular(p.controlRadius),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(p.controlRadius),
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 9),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(p.controlRadius),
            border: Border.all(color: p.border, width: 1),
          ),
          child: Row(
            children: [
              if (icon != null) ...[
                Icon(icon, size: 16, color: p.accent),
                const SizedBox(width: 8),
              ],
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(label, style: TextStyle(fontSize: 11, color: p.textSecondary, fontWeight: FontWeight.w500)),
                    const SizedBox(height: 2),
                    Text(
                      valueText,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(fontSize: 13, fontWeight: FontWeight.w600, color: p.text),
                    ),
                    if (subtitle != null && subtitle!.isNotEmpty)
                      Text(
                        subtitle!,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
                      ),
                  ],
                ),
              ),
              Icon(Icons.unfold_more_rounded, size: 18, color: p.textSecondary),
            ],
          ),
        ),
      ),
    );
  }
}

/// 通用带搜索的底部选择面板
Future<T?> showTxPickerSheet<T>({
  required BuildContext context,
  required String title,
  required List<T> items,
  required String Function(T) labelOf,
  String Function(T)? subtitleOf,
  String? selectedLabel,
  bool allowClear = false,
}) {
  return showModalBottomSheet<T>(
    context: context,
    isScrollControlled: true,
    backgroundColor: Colors.transparent,
    builder: (ctx) => _TxPickerSheetBody<T>(
      title: title,
      items: items,
      labelOf: labelOf,
      subtitleOf: subtitleOf,
      selectedLabel: selectedLabel,
      allowClear: allowClear,
    ),
  );
}

class _TxPickerSheetBody<T> extends StatefulWidget {
  const _TxPickerSheetBody({
    required this.title,
    required this.items,
    required this.labelOf,
    this.subtitleOf,
    this.selectedLabel,
    this.allowClear = false,
  });

  final String title;
  final List<T> items;
  final String Function(T) labelOf;
  final String Function(T)? subtitleOf;
  final String? selectedLabel;
  final bool allowClear;

  @override
  State<_TxPickerSheetBody<T>> createState() => _TxPickerSheetBodyState<T>();
}

class _TxPickerSheetBodyState<T> extends State<_TxPickerSheetBody<T>> {
  String _q = '';

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final filtered = _q.trim().isEmpty
        ? widget.items
        : widget.items.where((it) {
            final needle = _q.trim().toLowerCase();
            final l = widget.labelOf(it).toLowerCase();
            final s = (widget.subtitleOf?.call(it) ?? '').toLowerCase();
            return l.contains(needle) || s.contains(needle);
          }).toList();

    return Container(
      height: MediaQuery.sizeOf(context).height * 0.72,
      decoration: BoxDecoration(
        color: p.card,
        borderRadius: const BorderRadius.vertical(top: Radius.circular(18)),
        border: Border(top: BorderSide(color: p.border, width: 1)),
      ),
      child: Column(
        children: [
          const SizedBox(height: 8),
          Container(
            width: 38,
            height: 4,
            decoration: BoxDecoration(color: p.borderStrong, borderRadius: BorderRadius.circular(99)),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 12, 8),
            child: Row(
              children: [
                Expanded(
                  child: Text(widget.title, style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800, color: p.text)),
                ),
                Text('${filtered.length} 项', style: txMonoStyle(p, size: 11.5, color: p.textMuted)),
                const SizedBox(width: 8),
                IconButton(
                  icon: Icon(Icons.close_rounded, size: 20, color: p.textSecondary),
                  onPressed: () => Navigator.pop(context),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 0, 14, 10),
            child: Container(
              height: 38,
              padding: const EdgeInsets.symmetric(horizontal: 10),
              decoration: BoxDecoration(
                color: p.input,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: p.border),
              ),
              child: Row(
                children: [
                  Icon(Icons.search_rounded, size: 17, color: p.textMuted),
                  const SizedBox(width: 7),
                  Expanded(
                    child: TextField(
                      onChanged: (v) => setState(() => _q = v),
                      style: TextStyle(fontSize: 13, color: p.text),
                      decoration: InputDecoration(
                        hintText: '输入关键词快速过滤...',
                        hintStyle: TextStyle(fontSize: 12.5, color: p.textMuted),
                        border: InputBorder.none,
                        isDense: true,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
          Divider(height: 1, color: p.divider),
          Expanded(
            child: ListView.separated(
              itemCount: filtered.length,
              separatorBuilder: (_, __) => Divider(height: 1, color: p.divider),
              itemBuilder: (ctx, i) {
                final it = filtered[i];
                final lbl = widget.labelOf(it);
                final sub = widget.subtitleOf?.call(it) ?? '';
                final active = lbl == widget.selectedLabel;
                return InkWell(
                  onTap: () => Navigator.pop(ctx, it),
                  child: Container(
                    color: active ? p.cardSelected : Colors.transparent,
                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 11),
                    child: Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                lbl,
                                style: TextStyle(
                                  fontSize: 13,
                                  fontWeight: active ? FontWeight.w700 : FontWeight.w500,
                                  color: active ? p.accent : p.text,
                                ),
                              ),
                              if (sub.isNotEmpty) ...[
                                const SizedBox(height: 2),
                                Text(sub, style: txMonoStyle(p, size: 11, weight: FontWeight.w500, color: p.textMuted)),
                              ],
                            ],
                          ),
                        ),
                        if (active) Icon(Icons.check_circle_rounded, size: 18, color: p.accent),
                      ],
                    ),
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

/// 服务端实时检索硬件选择器（支持 39,000+ 全库毫秒搜索，首屏即显缓存热门型号）
Future<EffectiveHardwareItem?> showTxHardwareSearchSheet({
  required BuildContext context,
  required String title,
  required TeraxApiClient api,
  String category = '',
  bool computeOnly = false,
  List<EffectiveHardwareItem> initialItems = const [],
  String? selectedSlug,
  String Function(EffectiveHardwareItem)? subtitleOf,
}) {
  return showModalBottomSheet<EffectiveHardwareItem>(
    context: context,
    isScrollControlled: true,
    backgroundColor: Colors.transparent,
    builder: (ctx) => _TxHardwareSearchSheetBody(
      title: title,
      api: api,
      category: category,
      computeOnly: computeOnly,
      initialItems: initialItems,
      selectedSlug: selectedSlug,
      subtitleOf: subtitleOf,
    ),
  );
}

class _TxHardwareSearchSheetBody extends StatefulWidget {
  const _TxHardwareSearchSheetBody({
    required this.title,
    required this.api,
    required this.category,
    required this.computeOnly,
    required this.initialItems,
    this.selectedSlug,
    this.subtitleOf,
  });

  final String title;
  final TeraxApiClient api;
  final String category;
  final bool computeOnly;
  final List<EffectiveHardwareItem> initialItems;
  final String? selectedSlug;
  final String Function(EffectiveHardwareItem)? subtitleOf;

  @override
  State<_TxHardwareSearchSheetBody> createState() => _TxHardwareSearchSheetBodyState();
}

class _TxHardwareSearchSheetBodyState extends State<_TxHardwareSearchSheetBody> {
  final TextEditingController _ctrl = TextEditingController();
  final ScrollController _scrollCtrl = ScrollController();
  Timer? _debounce;
  List<EffectiveHardwareItem> _items = const [];
  final Map<String, EffectiveHardwareItem> _computeMerged = {};
  int _total = 0;
  int _page = 1;
  int _gpuPage = 1;
  int _gpuTotal = 0;
  int _gpuLoaded = 0;
  int _devPage = 1;
  int _devTotal = 0;
  int _devLoaded = 0;
  String _activeKeyword = '';
  bool _loading = false;
  bool _loadingMore = false;
  String? _error;
  int _reqSeq = 0;

  static const int _pageSize = 40;
  static const int _computeGpuPageSize = 35;
  static const int _computeDevPageSize = 15;

  bool get _hasMore {
    if (widget.computeOnly) {
      return _gpuLoaded < _gpuTotal || _devLoaded < _devTotal;
    }
    return _items.length < _total;
  }

  @override
  void initState() {
    super.initState();
    _scrollCtrl.addListener(_onScroll);
    _items = widget.initialItems;
    _total = widget.initialItems.length;
    _queryRemote('');
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _scrollCtrl.dispose();
    _ctrl.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (!_scrollCtrl.hasClients || _loading || _loadingMore || !_hasMore) return;
    final pos = _scrollCtrl.position;
    if (pos.pixels >= pos.maxScrollExtent - 220) {
      _loadNextPage();
    }
  }

  void _onSearchChanged(String val) {
    setState(() {});
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 240), () => _queryRemote(val.trim()));
  }

  Future<void> _queryRemote(String kw) async {
    _debounce?.cancel();
    final seq = ++_reqSeq;
    final cache = TeraxStateScope.read(context);
    final cacheGen = cache.beginItemRead();
    final keywordChanged = kw != _activeKeyword;
    _activeKeyword = kw;
    setState(() {
      _loading = true;
      _loadingMore = false;
      _error = null;
      _page = 1;
      _gpuPage = 1;
      _devPage = 1;
      _gpuLoaded = 0;
      _devLoaded = 0;
      _gpuTotal = 0;
      _devTotal = 0;
    });
    try {
      List<EffectiveHardwareItem> list;
      int total;
      if (widget.computeOnly) {
        final pages = await Future.wait([
          widget.api.listItemsPage(category: 'gpu', keyword: kw, page: 1, pageSize: _computeGpuPageSize),
          widget.api.listItemsPage(category: 'device', keyword: kw, page: 1, pageSize: _computeDevPageSize),
        ]);
        if (!mounted || seq != _reqSeq) return;
        _computeMerged.clear();
        for (final p in pages) {
          for (final it in p.items) {
            _computeMerged[it.slug] = it;
          }
        }
        _gpuPage = 1;
        _gpuLoaded = pages[0].items.length;
        _gpuTotal = pages[0].total;
        _devPage = 1;
        _devLoaded = pages[1].items.length;
        _devTotal = pages[1].total;
        list = _computeMerged.values.toList()..sort((a, b) => b.tierScore.compareTo(a.tierScore));
        total = _gpuTotal + _devTotal;
      } else {
        final page = await widget.api.listItemsPage(
          category: widget.category,
          keyword: kw,
          page: 1,
          pageSize: _pageSize,
        );
        if (!mounted || seq != _reqSeq) return;
        list = page.items;
        total = page.total;
      }
      cache.cacheItems(list, notify: false, gen: cacheGen);
      setState(() {
        _items = list;
        _total = total;
        _page = 1;
        _loading = false;
        _loadingMore = false;
        _error = null;
      });
    } catch (e) {
      if (!mounted || seq != _reqSeq) return;
      setState(() {
        _error = e.toString();
        _loading = false;
        _loadingMore = false;
        if (keywordChanged) {
          _items = const [];
          _total = 0;
        }
      });
    }
  }

  Future<void> _loadNextPage() async {
    if (_loading || _loadingMore || !_hasMore) return;
    final seq = _reqSeq;
    final kw = _activeKeyword;
    final cache = TeraxStateScope.read(context);
    final cacheGen = cache.beginItemRead();
    setState(() => _loadingMore = true);
    try {
      if (widget.computeOnly) {
        final fetchGpu = _gpuLoaded < _gpuTotal;
        final fetchDev = _devLoaded < _devTotal;
        final futures = <Future<CatalogPageResult>>[];
        if (fetchGpu) {
          futures.add(widget.api.listItemsPage(category: 'gpu', keyword: kw, page: _gpuPage + 1, pageSize: _computeGpuPageSize));
        }
        if (fetchDev) {
          futures.add(widget.api.listItemsPage(category: 'device', keyword: kw, page: _devPage + 1, pageSize: _computeDevPageSize));
        }
        if (futures.isEmpty) {
          if (mounted && seq == _reqSeq) setState(() => _loadingMore = false);
          return;
        }
        final results = await Future.wait(futures);
        if (!mounted || seq != _reqSeq) return;
        var idx = 0;
        var addedAny = false;
        if (fetchGpu) {
          final p = results[idx++];
          _gpuPage++;
          _gpuTotal = p.total;
          _gpuLoaded = p.items.isEmpty ? _gpuTotal : _gpuLoaded + p.items.length;
          for (final it in p.items) {
            _computeMerged[it.slug] = it;
            addedAny = true;
          }
        }
        if (fetchDev) {
          final p = results[idx++];
          _devPage++;
          _devTotal = p.total;
          _devLoaded = p.items.isEmpty ? _devTotal : _devLoaded + p.items.length;
          for (final it in p.items) {
            _computeMerged[it.slug] = it;
            addedAny = true;
          }
        }
        final list = _computeMerged.values.toList()..sort((a, b) => b.tierScore.compareTo(a.tierScore));
        cache.cacheItems(results.expand((p) => p.items), notify: false, gen: cacheGen);
        setState(() {
          _items = list;
          _total = _gpuTotal + _devTotal;
          if (!addedAny) {
            _gpuLoaded = _gpuTotal;
            _devLoaded = _devTotal;
          }
          _loadingMore = false;
        });
      } else {
        final nextPage = _page + 1;
        final pageRes = await widget.api.listItemsPage(
          category: widget.category,
          keyword: kw,
          page: nextPage,
          pageSize: _pageSize,
        );
        if (!mounted || seq != _reqSeq) return;
        final seen = _items.map((e) => e.slug).toSet();
        final fresh = pageRes.items.where((e) => seen.add(e.slug)).toList();
        cache.cacheItems(fresh, notify: false, gen: cacheGen);
        setState(() {
          _items = [..._items, ...fresh];
          _total = pageRes.items.isEmpty ? _items.length : pageRes.total;
          _page = nextPage;
          _loadingMore = false;
        });
      }
    } catch (_) {
      if (!mounted || seq != _reqSeq) return;
      setState(() => _loadingMore = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);
    final bottomInset = MediaQuery.viewInsetsOf(context).bottom;

    return Padding(
      padding: EdgeInsets.only(bottom: bottomInset),
      child: Container(
        height: MediaQuery.sizeOf(context).height * 0.78,
        decoration: BoxDecoration(
          color: p.card,
          borderRadius: const BorderRadius.vertical(top: Radius.circular(18)),
          border: Border(top: BorderSide(color: p.border, width: 1)),
        ),
        child: Column(
          children: [
            const SizedBox(height: 8),
            Container(
              width: 38,
              height: 4,
              decoration: BoxDecoration(color: p.borderStrong, borderRadius: BorderRadius.circular(99)),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 10, 10, 8),
              child: Row(
                children: [
                  Expanded(
                    child: Text(widget.title, style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800, color: p.text)),
                  ),
                  if (_loading)
                    SizedBox(
                      width: 14,
                      height: 14,
                      child: CircularProgressIndicator(strokeWidth: 2, color: p.accent),
                    )
                  else
                    TxPill(label: '${formatIntWithCommas(_total)} 项', tone: TxTone.neutral, mono: true, compact: true),
                  const SizedBox(width: 6),
                  IconButton(
                    icon: Icon(Icons.close_rounded, size: 20, color: p.textSecondary),
                    onPressed: () => Navigator.pop(context),
                  ),
                ],
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(14, 0, 14, 10),
              child: Container(
                height: 38,
                padding: const EdgeInsets.symmetric(horizontal: 10),
                decoration: BoxDecoration(
                  color: p.input,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: p.border),
                ),
                child: Row(
                  children: [
                    Icon(Icons.search_rounded, size: 17, color: p.textMuted),
                    const SizedBox(width: 7),
                    Expanded(
                      child: TextField(
                        controller: _ctrl,
                        onChanged: _onSearchChanged,
                        style: TextStyle(fontSize: 13, color: p.text),
                        decoration: InputDecoration(
                          hintText: '搜索型号 / 品牌 / 芯片（全库实时检索）...',
                          hintStyle: TextStyle(fontSize: 12.5, color: p.textMuted),
                          border: InputBorder.none,
                          isDense: true,
                        ),
                      ),
                    ),
                    if (_ctrl.text.isNotEmpty)
                      GestureDetector(
                        onTap: () {
                          _debounce?.cancel();
                          _ctrl.clear();
                          setState(() {});
                          _queryRemote('');
                        },
                        child: Icon(Icons.close_rounded, size: 16, color: p.textMuted),
                      ),
                  ],
                ),
              ),
            ),
            Divider(height: 1, color: p.divider),
            Expanded(
              child: _error != null && _items.isEmpty && !_loading
                  ? Center(
                      child: Padding(
                        padding: const EdgeInsets.all(20),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text('检索失败：$_error', textAlign: TextAlign.center, style: TextStyle(fontSize: 12.5, color: p.danger)),
                            const SizedBox(height: 10),
                            TxActionButton(
                              label: '重试检索',
                              icon: Icons.refresh_rounded,
                              compact: true,
                              onTap: () => _queryRemote(_ctrl.text.trim()),
                            ),
                          ],
                        ),
                      ),
                    )
                  : _items.isEmpty && !_loading
                      ? Center(
                          child: Text('未找到匹配硬件，试试换个关键词', style: TextStyle(fontSize: 13, color: p.textMuted)),
                        )
                      : ListView.separated(
                          controller: _scrollCtrl,
                          itemCount: _items.length + 1,
                          separatorBuilder: (_, idx) => idx < _items.length - 1
                              ? Divider(height: 1, color: p.divider)
                              : const SizedBox.shrink(),
                          itemBuilder: (ctx, i) {
                            if (i == _items.length) {
                              return Padding(
                                padding: const EdgeInsets.fromLTRB(14, 12, 14, 18),
                                child: Center(
                                  child: _loadingMore
                                      ? SizedBox(
                                          width: 18,
                                          height: 18,
                                          child: CircularProgressIndicator(strokeWidth: 2, color: p.accent),
                                        )
                                      : _hasMore
                                          ? TxActionButton(
                                              label: '加载更多（已显示 ${_items.length}/${formatIntWithCommas(_total)}）',
                                              icon: Icons.expand_more_rounded,
                                              compact: true,
                                              onTap: _loadNextPage,
                                            )
                                          : Text(
                                              '已加载全部 ${formatIntWithCommas(_items.length)} 项匹配结果',
                                              style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
                                            ),
                                ),
                              );
                            }
                            final it = _items[i];
                        final active = it.slug == widget.selectedSlug;
                        final price = displayPriceInfo(it);
                        final sub = widget.subtitleOf?.call(it) ??
                            '${state.categoryLabel(it.category)} · ${buildBriefSpecChips(it).take(2).map((c) => c.text).join(' · ')}';
                        return InkWell(
                          onTap: () {
                            state.cacheItem(it, notify: false);
                            Navigator.pop(ctx, it);
                          },
                          child: Container(
                            color: active ? p.cardSelected : Colors.transparent,
                            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
                            child: Row(
                              children: [
                                TxHardwareThumb(item: it, width: 46, height: 34, borderRadius: 7),
                                const SizedBox(width: 10),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        it.displayName,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: TextStyle(
                                          fontSize: 13,
                                          fontWeight: active ? FontWeight.w800 : FontWeight.w600,
                                          color: active ? p.accent : p.text,
                                        ),
                                      ),
                                      if (sub.isNotEmpty) ...[
                                        const SizedBox(height: 2),
                                        Text(
                                          sub,
                                          maxLines: 1,
                                          overflow: TextOverflow.ellipsis,
                                          style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
                                        ),
                                      ],
                                    ],
                                  ),
                                ),
                                const SizedBox(width: 8),
                                Column(
                                  crossAxisAlignment: CrossAxisAlignment.end,
                                  children: [
                                    if (price.text != '-')
                                      Text(price.text, style: txMonoStyle(p, size: 11.5, weight: FontWeight.w700, color: p.success)),
                                    if (active)
                                      Icon(Icons.check_circle_rounded, size: 16, color: p.accent)
                                    else if (it.tierScore > 0)
                                      Text('天梯 ${formatCompactNum(it.tierScore)}', style: txMonoStyle(p, size: 10, color: p.accent)),
                                  ],
                                ),
                              ],
                            ),
                          ),
                        );
                      },
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

/// 外观与 10 套主题设置底部抽屉
void showTxThemeSheet(BuildContext context) {
  showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    backgroundColor: Colors.transparent,
    builder: (ctx) => const _TxThemeSheetBody(),
  );
}

class _TxThemeSheetBody extends StatelessWidget {
  const _TxThemeSheetBody();

  static const _fontPresets = [
    (0.92, '紧凑 92%'),
    (1.00, '标准 100%'),
    (1.10, '偏大 110%'),
    (1.20, '大字 120%'),
  ];

  @override
  Widget build(BuildContext context) {
    final ctrl = TeraxThemeScope.of(context);
    final p = ctrl.palette;
    final groups = ['现代质感', '国风雅韵'];
    final mutedRatio = TeraxPalette.contrastRatio(p.textMuted, p.card);
    final ratioGrade = mutedRatio >= 7.0 ? 'AAA 极清' : (mutedRatio >= 4.5 ? 'AA 清晰' : '偏低');
    final (persistHeaderText, persistFooterText, persistColor, persistIcon) = switch (ctrl.persistStatus) {
      TeraxPersistStatus.saved => (
        '已自动保存到本机 · 重启保持不变',
        '所有外观与清晰度选项已保存到本机，重启 App 后生效',
        p.success,
        Icons.save_rounded,
      ),
      TeraxPersistStatus.saving => (
        '正在保存外观配置到本机...',
        '正在写入本机存储，请稍候...',
        p.cyan,
        Icons.sync_rounded,
      ),
      TeraxPersistStatus.memoryOnly => (
        '当前为临时内存模式 · 重启将恢复默认',
        '本机存储暂不可用，当前仅本次会话生效，重启后将恢复默认',
        p.warning,
        Icons.warning_amber_rounded,
      ),
      TeraxPersistStatus.failed => (
        '配置保存失败 · 重启可能无法保留',
        '本机配置保存失败${ctrl.lastPersistError != null ? '（${ctrl.lastPersistError}）' : ''}，请点击重试保存',
        p.danger,
        Icons.error_outline_rounded,
      ),
    };

    return Container(
      height: MediaQuery.sizeOf(context).height * 0.84,
      decoration: BoxDecoration(
        color: p.canvas,
        borderRadius: const BorderRadius.vertical(top: Radius.circular(18)),
        border: Border(top: BorderSide(color: p.border, width: 1)),
      ),
      child: Column(
        children: [
          const SizedBox(height: 8),
          Container(
            width: 38,
            height: 4,
            decoration: BoxDecoration(color: p.borderStrong, borderRadius: BorderRadius.circular(99)),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 12, 8),
            child: Row(
              children: [
                Icon(Icons.tune_rounded, size: 18, color: p.accent),
                const SizedBox(width: 8),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('外观与清晰度设置', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800, color: p.text)),
                      Text(
                        persistHeaderText,
                        style: TextStyle(
                          fontSize: 11,
                          color: ctrl.persistStatus == TeraxPersistStatus.failed ||
                                  ctrl.persistStatus == TeraxPersistStatus.memoryOnly
                              ? persistColor
                              : p.textSecondary,
                        ),
                      ),
                    ],
                  ),
                ),
                TxPill(label: ctrl.presetMeta.name, tone: TxTone.accent, compact: true),
                IconButton(
                  icon: Icon(Icons.close_rounded, size: 20, color: p.textSecondary),
                  onPressed: () => Navigator.pop(context),
                ),
              ],
            ),
          ),
          Divider(height: 1, color: p.divider),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(14, 12, 14, 24),
              children: [
                // 0. 实时清晰度预览卡片（用户调任何一项都能直观看到主字/次字/弱字对比效果）
                TxCard(
                  padding: const EdgeInsets.all(11),
                  borderColor: p.accentBorder,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(Icons.visibility_rounded, size: 14, color: p.accent),
                          const SizedBox(width: 5),
                          Expanded(
                            child: Text('实时文字清晰度预览', style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: p.text)),
                          ),
                          TxPill(
                            label: '弱字 ${mutedRatio.toStringAsFixed(1)}:1 · $ratioGrade',
                            tone: mutedRatio >= 7.0 ? TxTone.success : TxTone.cyan,
                            mono: true,
                            compact: true,
                          ),
                        ],
                      ),
                      const SizedBox(height: 8),
                      Container(
                        width: double.infinity,
                        padding: const EdgeInsets.all(10),
                        decoration: BoxDecoration(
                          color: p.surfaceSub,
                          borderRadius: BorderRadius.circular(9),
                          border: Border.all(color: p.border, width: 0.9),
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              'NVIDIA RTX 5090 32GB 旗舰桌面卡',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w800, color: p.text),
                            ),
                            const SizedBox(height: 3),
                            Text(
                              '次要参数：Blackwell · 512-bit · 1,792 GB/s · PCIe 5.0',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 11.5, color: p.textSecondary),
                            ),
                            const SizedBox(height: 2),
                            Text(
                              '辅助标注：暗色下弱提示文字、表单说明与规格项名称预览',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 11, color: p.textMuted),
                            ),
                            const SizedBox(height: 7),
                            const Wrap(
                              spacing: 6,
                              runSpacing: 4,
                              children: [
                                TxPill(label: '天梯 380', tone: TxTone.accent, mono: true, compact: true),
                                TxPill(label: '575W', tone: TxTone.orange, mono: true, compact: true),
                                TxPill(label: '¥16,499', tone: TxTone.success, mono: true, compact: true),
                                TxPill(label: '魔改预警', tone: TxTone.danger, compact: true),
                              ],
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 11),

                // 1. 明暗模式 + 文字清晰度 + 字体加粗 + 字号缩放
                TxCard(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('明暗外观模式', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                      const SizedBox(height: 8),
                      TxSegmentedToggle<TeraxAppearanceMode>(
                        value: ctrl.mode,
                        items: const [
                          (TeraxAppearanceMode.light, '柔和日间', Icons.wb_sunny_outlined),
                          (TeraxAppearanceMode.dark, '深邃夜间', Icons.dark_mode_outlined),
                          (TeraxAppearanceMode.system, '跟随系统', Icons.brightness_auto_outlined),
                        ],
                        onChanged: ctrl.setMode,
                      ),
                      const SizedBox(height: 13),
                      Row(
                        children: [
                          Text('文字清晰度与对比度', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                          const Spacer(),
                          TxPill(label: ctrl.contrast.label, tone: TxTone.accent, compact: true),
                        ],
                      ),
                      const SizedBox(height: 4),
                      Text(ctrl.contrast.hint, style: TextStyle(fontSize: 11, color: p.textMuted)),
                      const SizedBox(height: 8),
                      TxSegmentedToggle<TeraxContrastLevel>(
                        value: ctrl.contrast,
                        items: const [
                          (TeraxContrastLevel.soft, '柔和护眼', Icons.nightlight_round),
                          (TeraxContrastLevel.clear, '清晰增强', Icons.contrast_rounded),
                          (TeraxContrastLevel.high, '极清高对比', Icons.hdr_strong_rounded),
                        ],
                        onChanged: ctrl.setContrast,
                      ),
                      const SizedBox(height: 12),
                      Divider(height: 1, color: p.divider),
                      const SizedBox(height: 10),
                      Row(
                        children: [
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text('文字加粗防发虚', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                                const SizedBox(height: 2),
                                Text('增强深色模式下小字与细体字的轮廓清晰度', style: TextStyle(fontSize: 11, color: p.textMuted)),
                              ],
                            ),
                          ),
                          Switch.adaptive(
                            value: ctrl.boldText,
                            activeTrackColor: p.accent,
                            onChanged: ctrl.setBoldText,
                          ),
                        ],
                      ),
                      const SizedBox(height: 8),
                      Divider(height: 1, color: p.divider),
                      const SizedBox(height: 10),
                      Row(
                        children: [
                          Text('界面字号缩放', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                          const Spacer(),
                          TxPill(
                            label: '${(ctrl.fontScale * 100).round()}%',
                            tone: TxTone.cyan,
                            mono: true,
                            compact: true,
                          ),
                        ],
                      ),
                      const SizedBox(height: 8),
                      Wrap(
                        spacing: 6,
                        runSpacing: 6,
                        children: _fontPresets.map((preset) {
                          final active = (ctrl.fontScale - preset.$1).abs() < 0.015;
                          return TxFilterPill(
                            label: preset.$2,
                            active: active,
                            onTap: () => ctrl.setFontScale(preset.$1),
                          );
                        }).toList(),
                      ),
                      SliderTheme(
                        data: SliderTheme.of(context).copyWith(
                          activeTrackColor: p.accent,
                          inactiveTrackColor: p.surfaceSub,
                          thumbColor: p.accent,
                          trackHeight: 4,
                        ),
                        child: Slider(
                          value: ctrl.fontScale,
                          min: 0.88,
                          max: 1.24,
                          divisions: 9,
                          onChanged: ctrl.setFontScale,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 14),
                // 2. 分组主题卡网格（2 列色板预览）
                for (final g in groups) ...[
                  Padding(
                    padding: const EdgeInsets.only(left: 2, bottom: 8, top: 4),
                    child: Text(g, style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: p.textSecondary)),
                  ),
                  GridView.count(
                    crossAxisCount: 2,
                    shrinkWrap: true,
                    physics: const NeverScrollableScrollPhysics(),
                    crossAxisSpacing: 10,
                    mainAxisSpacing: 10,
                    childAspectRatio: 2.0,
                    children: teraxThemePresets
                        .where((m) => m.group == g)
                        .map((meta) {
                          final active = meta.id == ctrl.presetId;
                          return TxCard(
                            selected: active,
                            borderColor: active ? p.accent : p.border,
                            padding: const EdgeInsets.all(10),
                            onTap: () => ctrl.setPreset(meta.id),
                            child: Row(
                              children: [
                                // 迷你预览窗口（主题缩略卡）
                                Container(
                                  width: 42,
                                  height: 42,
                                  padding: const EdgeInsets.all(5),
                                  decoration: BoxDecoration(
                                    color: meta.previewBg,
                                    borderRadius: BorderRadius.circular(9),
                                    border: Border.all(color: p.border, width: 0.8),
                                  ),
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      Row(
                                        children: [
                                          Container(
                                            width: 7,
                                            height: 7,
                                            decoration: BoxDecoration(color: meta.previewAccent, shape: BoxShape.circle),
                                          ),
                                          const SizedBox(width: 3),
                                          Expanded(
                                            child: Container(
                                              height: 4,
                                              decoration: BoxDecoration(
                                                color: meta.previewAccent.withValues(alpha: 0.45),
                                                borderRadius: BorderRadius.circular(2),
                                              ),
                                            ),
                                          ),
                                        ],
                                      ),
                                      const SizedBox(height: 5),
                                      Expanded(
                                        child: Container(
                                          decoration: BoxDecoration(
                                            color: meta.previewCard,
                                            borderRadius: BorderRadius.circular(4),
                                          ),
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                                const SizedBox(width: 9),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    mainAxisAlignment: MainAxisAlignment.center,
                                    children: [
                                      Row(
                                        children: [
                                          Expanded(
                                            child: Text(
                                              meta.name,
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style: TextStyle(
                                                fontSize: 12.5,
                                                fontWeight: FontWeight.w700,
                                                color: active ? p.accent : p.text,
                                              ),
                                            ),
                                          ),
                                          if (active) Icon(Icons.check_circle_rounded, size: 15, color: p.accent),
                                        ],
                                      ),
                                      const SizedBox(height: 2),
                                      Text(
                                        meta.hint,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: TextStyle(fontSize: 10.5, color: p.textMuted),
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                            ),
                          );
                        })
                        .toList(),
                  ),
                  const SizedBox(height: 10),
                ],
                const SizedBox(height: 4),
                Row(
                  children: [
                    Icon(persistIcon, size: 15, color: persistColor),
                    const SizedBox(width: 5),
                    Expanded(
                      child: Text(
                        persistFooterText,
                        style: TextStyle(
                          fontSize: 11,
                          color: ctrl.persistStatus == TeraxPersistStatus.failed ||
                                  ctrl.persistStatus == TeraxPersistStatus.memoryOnly
                              ? persistColor
                              : p.textSecondary,
                        ),
                      ),
                    ),
                    if (ctrl.persistStatus == TeraxPersistStatus.failed) ...[
                      TxActionButton(
                        label: '重试保存',
                        icon: Icons.refresh_rounded,
                        compact: true,
                        onTap: ctrl.retryPersist,
                      ),
                      const SizedBox(width: 6),
                    ],
                    TxActionButton(
                      label: '恢复默认',
                      icon: Icons.restart_alt_rounded,
                      compact: true,
                      onTap: ctrl.resetDefaults,
                    ),
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// 全量硬件血统与工程规格抽屉（对齐 Web HardwareDetailDrawer，自动补全完整明细）
void showTxHardwareDetailSheet(BuildContext context, EffectiveHardwareItem item) {
  showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    backgroundColor: Colors.transparent,
    builder: (ctx) => _TxHardwareDetailBody(item: item),
  );
}

class _TxHardwareDetailBody extends StatefulWidget {
  const _TxHardwareDetailBody({required this.item});
  final EffectiveHardwareItem item;

  @override
  State<_TxHardwareDetailBody> createState() => _TxHardwareDetailBodyState();
}

class _TxHardwareDetailBodyState extends State<_TxHardwareDetailBody> {
  late EffectiveHardwareItem _item;
  bool _hydrated = false;

  @override
  void initState() {
    super.initState();
    _item = widget.item;
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_hydrated) {
      _hydrated = true;
      _loadFullDetail();
    }
  }

  Future<void> _loadFullDetail() async {
    final state = TeraxStateScope.of(context);
    final cacheGen = state.beginItemRead();
    try {
      final full = await state.api.getItemBySlug(_item.slug);
      if (full != null && mounted) {
        state.cacheItem(full, notify: false, gen: cacheGen);
        setState(() => _item = state.itemBySlug(full.slug) ?? full);
      }
    } catch (_) {}
  }

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);
    final item = _item;
    final inCompare = state.isCompared(item.slug);
    final grouped = groupItemSpecs(item.specs);
    final deltaKeys = item.deltaSpecs.keys.toSet();
    final canAi = isComputeCategory(item.category);
    final canBuild = isPcBuilderCategory(item.category);
    final priceInfo = displayPriceInfo(item);
    final powerInfo = displayPowerInfo(item);

    return DraggableScrollableSheet(
      initialChildSize: 0.86,
      minChildSize: 0.55,
      maxChildSize: 0.96,
      expand: false,
      builder: (ctx, scrollCtrl) {
        return Container(
          decoration: BoxDecoration(
            color: p.canvas,
            borderRadius: const BorderRadius.vertical(top: Radius.circular(18)),
            border: Border(top: BorderSide(color: p.border, width: 1)),
          ),
          child: Column(
            children: [
              const SizedBox(height: 8),
              Container(
                width: 38,
                height: 4,
                decoration: BoxDecoration(color: p.borderStrong, borderRadius: BorderRadius.circular(99)),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 10, 10, 8),
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            item.displayName,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800, color: p.text, height: 1.25),
                          ),
                          const SizedBox(height: 3),
                          Text(
                            [
                              item.brand,
                              item.architecture.isNotEmpty ? item.architecture : state.categoryLabel(item.category),
                              if (item.releaseYear > 0) '${item.releaseYear}年',
                              item.slug,
                            ].join(' · '),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
                          ),
                        ],
                      ),
                    ),
                    IconButton(
                      icon: Icon(Icons.close_rounded, size: 20, color: p.textSecondary),
                      onPressed: () => Navigator.pop(ctx),
                    ),
                  ],
                ),
              ),
              Divider(height: 1, color: p.divider),
              Expanded(
                child: ListView(
                  controller: scrollCtrl,
                  padding: const EdgeInsets.fromLTRB(14, 12, 14, 28),
                  children: [
                    // Studio WebP Hero
                    SizedBox(
                      height: 170,
                      child: TxHardwareThumb(item: item, borderRadius: p.cardRadius, showBadges: true),
                    ),
                    const SizedBox(height: 10),

                    // 3 列核心语义指标卡
                    Row(
                      children: [
                        Expanded(
                          child: TxKpiTile(
                            label: '天梯评分',
                            value: item.tierScore > 0 ? formatCompactNum(item.tierScore) : '-',
                            tone: TxTone.accent,
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: TxKpiTile(
                            label: powerInfo.label,
                            value: powerInfo.text,
                            tone: TxTone.orange,
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: TxKpiTile(
                            label: priceInfo.label,
                            value: priceInfo.text,
                            tone: TxTone.success,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 10),

                    // 快捷联动操作条（自适应多按钮，不溢出）
                    Row(
                      children: [
                        Expanded(
                          child: TxActionButton(
                            label: inCompare ? '已在对比台' : '加入对比',
                            icon: inCompare ? Icons.check_rounded : Icons.compare_arrows_rounded,
                            primary: !inCompare,
                            active: inCompare,
                            expand: true,
                            onTap: () => state.toggleCompare(item),
                          ),
                        ),
                        if (canAi) ...[
                          const SizedBox(width: 7),
                          Expanded(
                            child: TxActionButton(
                              label: 'AI 算力',
                              icon: Icons.auto_awesome_rounded,
                              expand: true,
                              onTap: () {
                                Navigator.pop(ctx);
                                state.sendToAiLab(item);
                              },
                            ),
                          ),
                        ],
                        if (canBuild) ...[
                          const SizedBox(width: 7),
                          Expanded(
                            child: TxActionButton(
                              label: '加入装机',
                              icon: Icons.build_rounded,
                              expand: true,
                              onTap: () {
                                Navigator.pop(ctx);
                                state.sendToPcBuilder(item);
                              },
                            ),
                          ),
                        ],
                      ],
                    ),

                    // 魔改避坑警告
                    if (item.knownPitfalls.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      TxCard(
                        backgroundColor: p.dangerSoft,
                        borderColor: p.danger.withValues(alpha: 0.5),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Icon(Icons.warning_amber_rounded, size: 16, color: p.danger),
                                const SizedBox(width: 6),
                                Text('已知坑点与避雷指南', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.danger)),
                              ],
                            ),
                            const SizedBox(height: 6),
                            for (final pit in item.knownPitfalls)
                              Padding(
                                padding: const EdgeInsets.only(bottom: 4),
                                child: Text('• $pit', style: TextStyle(fontSize: 12, color: p.text, height: 1.4)),
                              ),
                          ],
                        ),
                      ),
                    ],

                    // 驱动 & 质保信息
                    if (item.driverNotes.isNotEmpty || item.warrantyPolicy.isNotEmpty) ...[
                      const SizedBox(height: 10),
                      TxCard(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (item.warrantyPolicy.isNotEmpty) ...[
                              Row(
                                children: [
                                  Text('质保政策', style: TextStyle(fontSize: 12, color: p.textMuted)),
                                  const SizedBox(width: 12),
                                  Expanded(
                                    child: Text(
                                      item.warrantyPolicy,
                                      textAlign: TextAlign.right,
                                      style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: p.text),
                                    ),
                                  ),
                                ],
                              ),
                            ],
                            if (item.driverNotes.isNotEmpty) ...[
                              if (item.warrantyPolicy.isNotEmpty) Divider(height: 16, color: p.divider),
                              Text('驱动 / BIOS 要求', style: TextStyle(fontSize: 11.5, color: p.textMuted)),
                              const SizedBox(height: 4),
                              Text(item.driverNotes, style: TextStyle(fontSize: 12, color: p.textSecondary, height: 1.45)),
                            ],
                          ],
                        ),
                      ),
                    ],

                    // 导热垫规格清单
                    if (item.thermalPads.isNotEmpty) ...[
                      const SizedBox(height: 10),
                      TxCard(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Icon(Icons.thermostat_rounded, size: 15, color: p.cyan),
                                const SizedBox(width: 6),
                                Text('原厂导热垫厚度规格（清灰速查）', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                              ],
                            ),
                            const SizedBox(height: 6),
                            for (final pad in item.thermalPads) ...[
                              Divider(height: 12, color: p.divider),
                              Row(
                                children: [
                                  Expanded(
                                    child: Column(
                                      crossAxisAlignment: CrossAxisAlignment.start,
                                      children: [
                                        Text(pad.zone, style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: p.text)),
                                        if (pad.notes.isNotEmpty)
                                          Text(pad.notes, style: TextStyle(fontSize: 11, color: p.textMuted)),
                                      ],
                                    ),
                                  ),
                                  Column(
                                    crossAxisAlignment: CrossAxisAlignment.end,
                                    children: [
                                      Text('${pad.thicknessMm} mm', style: txMonoStyle(p, size: 12.5, weight: FontWeight.w800, color: p.cyan)),
                                      if (pad.conductivityWmk > 0)
                                        Text('${pad.conductivityWmk} W/mK', style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted)),
                                    ],
                                  ),
                                ],
                              ),
                            ],
                          ],
                        ),
                      ),
                    ],

                    // 实测跑分基准（保留完整功耗/温度/来源遥测）
                    if (item.benchmarks.isNotEmpty) ...[
                      const SizedBox(height: 10),
                      TxCard(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Icon(Icons.speed_rounded, size: 15, color: p.accent),
                                const SizedBox(width: 6),
                                Text('实测基准跑分', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                                const Spacer(),
                                TxPill(label: '${item.benchmarks.length} 项', tone: TxTone.neutral, mono: true, compact: true),
                              ],
                            ),
                            const SizedBox(height: 8),
                            LayoutBuilder(
                              builder: (_, box) {
                                final tileW = ((box.maxWidth - 8) / 2).clamp(110.0, 260.0);
                                return Wrap(
                                  spacing: 8,
                                  runSpacing: 8,
                                  children: item.benchmarks.map((bm) {
                                    final s = bm.suite.toLowerCase();
                                    final tone = s.contains('llama') || s.contains('ai') || s.contains('llm')
                                        ? TxTone.purple
                                        : s.contains('3dmark') || s.contains('timespy')
                                            ? TxTone.accent
                                            : TxTone.cyan;
                                    final telemetry = [
                                      if (bm.powerWatts > 0) '${bm.powerWatts.toStringAsFixed(0)}W',
                                      if (bm.tempC > 0) '${bm.tempC.toStringAsFixed(0)}°C',
                                      if (bm.source.isNotEmpty) bm.source,
                                    ].join(' · ');
                                    return Container(
                                      width: tileW,
                                      padding: const EdgeInsets.all(9),
                                      decoration: BoxDecoration(
                                        color: p.surfaceSub,
                                        borderRadius: BorderRadius.circular(9),
                                        border: Border.all(color: p.divider),
                                      ),
                                      child: Column(
                                        crossAxisAlignment: CrossAxisAlignment.start,
                                        children: [
                                          Text(
                                            bm.scenario.isNotEmpty && bm.scenario != 'default'
                                                ? '${bm.suite} (${bm.scenario})'
                                                : bm.suite,
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: txMonoStyle(p, size: 10.5, color: p.textMuted),
                                          ),
                                          const SizedBox(height: 3),
                                          Text(
                                            '${formatCompactNum(bm.score)} ${bm.unit}'.trim(),
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: txMonoStyle(p, size: 13.5, weight: FontWeight.w800, color: p.toneColor(tone)),
                                          ),
                                          if (telemetry.isNotEmpty) ...[
                                            const SizedBox(height: 2),
                                            Text(
                                              telemetry,
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style: txMonoStyle(p, size: 9.5, weight: FontWeight.w500, color: p.textMuted),
                                            ),
                                          ],
                                        ],
                                      ),
                                    );
                                  }).toList(),
                                );
                              },
                            ),
                          ],
                        ),
                      ),
                    ],

                    // 4 维工程规格分组
                    const SizedBox(height: 12),
                    Row(
                      children: [
                        Expanded(
                          child: Text('完整工程参数 (Prototype + Delta)', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                        ),
                        if (deltaKeys.isNotEmpty)
                          TxPill(label: '含 ${deltaKeys.length} 项覆写', tone: TxTone.warning, compact: true),
                      ],
                    ),
                    const SizedBox(height: 8),
                    for (final g in grouped) ...[
                      TxCard(
                        margin: const EdgeInsets.only(bottom: 10),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Icon(g.icon, size: 15, color: p.toneColor(g.tone)),
                                const SizedBox(width: 6),
                                Text(g.label, style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                                const Spacer(),
                                Text('${g.rows.length} 项', style: txMonoStyle(p, size: 10.5, color: p.textMuted)),
                              ],
                            ),
                            const SizedBox(height: 4),
                            for (final r in g.rows) ...[
                              Divider(height: 12, color: p.divider),
                              Row(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Expanded(
                                    flex: 5,
                                    child: Text(r.label, style: TextStyle(fontSize: 12, color: p.textMuted)),
                                  ),
                                  const SizedBox(width: 8),
                                  Expanded(
                                    flex: 6,
                                    child: Align(
                                      alignment: Alignment.centerRight,
                                      child: r.isPill && !deltaKeys.contains(r.key)
                                          ? TxPill(label: r.value, tone: r.tone, compact: true)
                                          : Text(
                                              r.isEstimated ? '≈ ${r.value}' : r.value,
                                              textAlign: TextAlign.right,
                                              style: txMonoStyle(
                                                p,
                                                size: 12,
                                                weight: FontWeight.w700,
                                                color: deltaKeys.contains(r.key)
                                                    ? p.warning
                                                    : (r.tone == TxTone.neutral ? p.text : p.toneColor(r.tone)),
                                              ),
                                            ),
                                    ),
                                  ),
                                ],
                              ),
                            ],
                          ],
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}
