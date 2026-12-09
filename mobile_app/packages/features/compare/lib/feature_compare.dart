library feature_compare;

import 'package:flutter/material.dart';
import 'package:terax_core/terax_core.dart';
import 'package:terax_drivers/terax_drivers.dart';
import 'package:terax_kit/terax_kit.dart';

class CompareFeature implements TeraxFeature {
  const CompareFeature();

  @override
  String get id => 'compare';
  @override
  String get title => '天梯';
  @override
  IconData get icon => Icons.leaderboard_rounded;

  @override
  Widget buildPage(BuildContext context, TeraxApiClient api) => _ComparePage(api: api);
}

class _ComparePage extends StatefulWidget {
  const _ComparePage({required this.api});
  final TeraxApiClient api;

  @override
  State<_ComparePage> createState() => _ComparePageState();
}

class _ComparePageState extends State<_ComparePage> {
  String _mode = 'ladder'; // 'ladder' | 'compare'
  String _rankCat = 'desktop_gpu';
  String _rankMetric = 'tier_score';
  String _campFilter = 'all';
  String? _baselineSlug;
  bool _diffOnly = false;
  bool _loading = true;
  String? _error;
  int _totalScored = 0;
  List<LeaderboardRow> _rows = const [];
  int _leaderboardSeq = 0;

  static const _ladderCategories = [
    ('desktop_gpu', '桌面显卡', Icons.memory_rounded),
    ('ai_gpu', 'AI 计算卡', Icons.auto_awesome_rounded),
    ('laptop_gpu', '笔记本显卡', Icons.laptop_rounded),
    ('desktop_cpu', '桌面 CPU', Icons.developer_board_rounded),
    ('laptop_cpu', '移动 CPU', Icons.laptop_chromebook_rounded),
    ('server_cpu', '服务器 CPU', Icons.dns_rounded),
    ('phone_soc', '手机 SoC', Icons.smartphone_rounded),
    ('gpu', '全部显卡', Icons.layers_rounded),
    ('cpu', '全部处理器', Icons.layers_rounded),
  ];

  List<(String, String)> _metricsForCategory(String cat) {
    if (isCpuCategory(cat)) {
      return const [
        ('tier_score', '综合天梯'),
        ('cores', '物理核数'),
        ('l3_cache_mb', 'L3 缓存'),
        ('score_per_watt', '每瓦能效'),
      ];
    }
    if (isSocCategory(cat)) {
      return const [
        ('tier_score', '综合天梯'),
        ('sustained_5w_score', '5W稳态'),
        ('npu_tops', 'NPU算力'),
      ];
    }
    return const [
      ('tier_score', '综合天梯'),
      ('vram_gb', '显存容量'),
      ('vram_per_1k_cny', '显存/千元'),
      ('bw_per_1k_cny', '带宽/千元'),
      ('fp16_per_1k_cny', 'FP16/千元'),
    ];
  }

  @override
  void initState() {
    super.initState();
    _loadLeaderboard();
  }

  Future<void> _loadLeaderboard() async {
    final seq = ++_leaderboardSeq;
    final cache = TeraxStateScope.read(context);
    final cacheGen = cache.beginItemRead();
    final reqCat = _rankCat;
    final reqMetric = _rankMetric;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await widget.api.getLeaderboardPage(reqCat, reqMetric, limit: 200);
      if (!mounted || seq != _leaderboardSeq) return;
      cache.cacheItems(res.rows.map((r) => r.item), notify: false, gen: cacheGen);
      setState(() {
        _rows = res.rows;
        _totalScored = res.total;
        _baselineSlug = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted || seq != _leaderboardSeq) return;
      setState(() {
        _rows = const [];
        _totalScored = 0;
        _error = e.toString();
        _loading = false;
      });
    }
  }

  String _campOf(EffectiveHardwareItem it) {
    if (it.isModded) return '魔改';
    final b = it.brand.toUpperCase();
    if (b.contains('NVIDIA')) return 'NVIDIA';
    if (b.contains('AMD')) return 'AMD';
    if (b.contains('INTEL')) return 'Intel';
    if (b.contains('APPLE')) return 'Apple';
    if (b.contains('QUALCOMM')) return '高通';
    if (b.contains('MEDIATEK')) return '联发科';
    return it.brand.isNotEmpty ? it.brand : '其他';
  }

  (double core, double bw, double ai) _segmentedPcts(LeaderboardRow row, double baseVal) {
    final totalRatio = baseVal > 0 ? (row.metricValue / baseVal).clamp(0.06, 1.0) : 0.1;
    final s = row.item.specs;
    final hasBw = parseDouble(s['memory_bandwidth_gbs']) > 0 || parseDouble(s['l3_cache_mb']) > 0;
    final hasAi = parseDouble(s['fp16_tflops']) > 0 || parseDouble(s['npu_tops']) > 0;
    if (hasBw && hasAi) {
      return (totalRatio * 0.56, totalRatio * 0.24, totalRatio * 0.20);
    }
    if (hasBw) {
      return (totalRatio * 0.70, totalRatio * 0.30, 0.0);
    }
    return (totalRatio, 0.0, 0.0);
  }

  String _formatMetricValue(double v, String metricKey) {
    switch (metricKey) {
      case 'cores':
        return '${v.round()}核';
      case 'l3_cache_mb':
        return '${formatCompactNum(v)}MB';
      case 'vram_gb':
        return '${formatCompactNum(v)}GB';
      case 'npu_tops':
        return '${formatCompactNum(v)}T';
      default:
        return formatCompactNum(v);
    }
  }

  Future<void> _addCompareItem(TeraxAppState state) async {
    final picked = await showTxHardwareSearchSheet(
      context: context,
      title: '搜索并添加硬件到对比台',
      api: widget.api,
      initialItems: state.allItems.take(30).toList(),
    );
    if (picked != null) {
      state.addCompareItem(picked);
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);

    return Scaffold(
      backgroundColor: p.canvas,
      body: Column(
        children: [
          const TxTopBar(
            title: '天梯与横向对比',
            subtitle: '全量品类排序 · 100% 基准锚定 · 差异高亮 PK',
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 8),
            child: TxSegmentedToggle<String>(
              value: _mode,
              items: [
                ('ladder', '分段彩条天梯', Icons.bar_chart_rounded),
                ('compare', '横向对比台 (${state.compareSlugs.length})', Icons.compare_arrows_rounded),
              ],
              onChanged: (v) {
                setState(() => _mode = v);
                if (v == 'compare' && state.compareSlugs.isNotEmpty) {
                  state.ensureSlugsLoaded(state.compareSlugs);
                }
              },
            ),
          ),
          Expanded(
            child: _mode == 'ladder'
                ? _buildLadderView(context, p)
                : _buildCompareView(context, p, state),
          ),
        ],
      ),
    );
  }

  Widget _buildLadderView(BuildContext context, TeraxPalette p) {
    final camps = <String>{'all'};
    for (final r in _rows) {
      camps.add(_campOf(r.item));
    }
    final filtered = _campFilter == 'all'
        ? _rows
        : _rows.where((r) => _campOf(r.item) == _campFilter).toList();
    final baselineRow = filtered.isEmpty
        ? null
        : (_baselineSlug == null
            ? filtered.first
            : filtered.firstWhere((r) => r.item.slug == _baselineSlug, orElse: () => filtered.first));
    final baseVal = baselineRow?.metricValue ?? 1.0;
    final metrics = _metricsForCategory(_rankCat);
    final textScale = MediaQuery.textScalerOf(context).scale(1.0).clamp(1.0, 1.3);

    return RefreshIndicator(
      color: p.accent,
      backgroundColor: p.card,
      onRefresh: _loadLeaderboard,
      child: CustomScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        slivers: [
          // 品类 + 指标 + 阵营筛选（全部横滑，高缩放绝不溢出）
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(
                    height: (34 * textScale).roundToDouble(),
                    child: ListView.separated(
                      scrollDirection: Axis.horizontal,
                      itemCount: _ladderCategories.length,
                      separatorBuilder: (_, __) => const SizedBox(width: 6),
                      itemBuilder: (_, i) {
                        final cat = _ladderCategories[i];
                        return TxFilterPill(
                          label: cat.$2,
                          icon: cat.$3,
                          active: _rankCat == cat.$1,
                          onTap: () {
                            final nextMetrics = _metricsForCategory(cat.$1);
                            setState(() {
                              _rankCat = cat.$1;
                              _campFilter = 'all';
                              if (!nextMetrics.any((m) => m.$1 == _rankMetric)) {
                                _rankMetric = nextMetrics.first.$1;
                              }
                            });
                            _loadLeaderboard();
                          },
                        );
                      },
                    ),
                  ),
                  const SizedBox(height: 7),
                  SizedBox(
                    height: (32 * textScale).roundToDouble(),
                    child: ListView.separated(
                      scrollDirection: Axis.horizontal,
                      itemCount: metrics.length,
                      separatorBuilder: (_, __) => const SizedBox(width: 6),
                      itemBuilder: (_, i) {
                        final m = metrics[i];
                        return TxFilterPill(
                          label: m.$2,
                          active: _rankMetric == m.$1,
                          onTap: () {
                            setState(() => _rankMetric = m.$1);
                            _loadLeaderboard();
                          },
                        );
                      },
                    ),
                  ),
                  const SizedBox(height: 7),
                  SizedBox(
                    height: (30 * textScale).roundToDouble(),
                    child: ListView(
                      scrollDirection: Axis.horizontal,
                      children: camps.map((c) {
                        return Padding(
                          padding: const EdgeInsets.only(right: 6),
                          child: TxFilterPill(
                            label: c == 'all'
                                ? '全部阵营 (${formatIntWithCommas(_totalScored > 0 ? _totalScored : _rows.length)})'
                                : c,
                            danger: c == '魔改',
                            active: _campFilter == c,
                            onTap: () => setState(() => _campFilter = c),
                          ),
                        );
                      }).toList(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
                    decoration: BoxDecoration(
                      color: p.surfaceSub,
                      borderRadius: BorderRadius.circular(9),
                      border: Border.all(color: p.divider),
                    ),
                    child: Row(
                      children: [
                        const _LegendDot(color: Color(0xFF3B82F6), label: '核心'),
                        const SizedBox(width: 10),
                        const _LegendDot(color: Color(0xFF06B6D4), label: '带宽'),
                        const SizedBox(width: 10),
                        const _LegendDot(color: Color(0xFFA855F7), label: 'AI'),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            baselineRow != null
                                ? '基准: ${baselineRow.item.displayName}'
                                : '点图钉设100%',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            textAlign: TextAlign.right,
                            style: txMonoStyle(p, size: 10, color: p.textMuted),
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),

          if (_loading)
            const SliverFillRemaining(child: Center(child: CircularProgressIndicator()))
          else if (_error != null)
            SliverFillRemaining(
              child: Center(
                child: Padding(
                  padding: const EdgeInsets.all(20),
                  child: Text('天梯加载失败：$_error', style: TextStyle(color: p.danger)),
                ),
              ),
            )
          else if (filtered.isEmpty)
            SliverFillRemaining(
              child: Center(
                child: Text('当前筛选下暂无天梯条目', style: TextStyle(fontSize: 13, color: p.textMuted)),
              ),
            )
          else
            SliverPadding(
              padding: const EdgeInsets.fromLTRB(12, 0, 12, 18),
              sliver: SliverList.separated(
                itemCount: filtered.length,
                separatorBuilder: (_, __) => const SizedBox(height: 8),
                itemBuilder: (ctx, i) {
                  final row = filtered[i];
                  final it = row.item;
                  final campColor = brandAccentColorOf(it);
                  final isBase = baselineRow?.item.slug == it.slug;
                  final relPct = baseVal > 0 ? ((row.metricValue / baseVal) * 100).round() : 0;
                  final segs = _segmentedPcts(row, baseVal);
                  final chips = CategoryViewRegistry.chipsFor(it);
                  final priceInfo = displayPriceInfo(it);
                  final powerInfo = displayPowerInfo(it);

                  return TxCard(
                    padding: const EdgeInsets.all(10),
                    selected: isBase,
                    onTap: () => showTxHardwareDetailSheet(context, it),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            _RankMedal(rank: row.rank),
                            const SizedBox(width: 8),
                            TxHardwareThumb(item: it, width: 48, height: 36, borderRadius: 7),
                            const SizedBox(width: 8),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    it.displayName,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: TextStyle(fontSize: 13, fontWeight: FontWeight.w800, color: p.text),
                                  ),
                                  const SizedBox(height: 3),
                                  Row(
                                    children: [
                                      TxPill(label: _campOf(it), customColor: campColor, compact: true),
                                      const SizedBox(width: 5),
                                      if (chips.isNotEmpty)
                                        Expanded(
                                          child: Text(
                                            chips.take(2).map((c) => c.text).join(' · '),
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
                                          ),
                                        ),
                                    ],
                                  ),
                                ],
                              ),
                            ),
                            const SizedBox(width: 6),
                            Column(
                              crossAxisAlignment: CrossAxisAlignment.end,
                              children: [
                                Text(
                                  _formatMetricValue(row.metricValue, _rankMetric),
                                  style: txMonoStyle(p, size: 14, weight: FontWeight.w800, color: campColor),
                                ),
                                Text(
                                  priceInfo.text != '-' ? priceInfo.text : powerInfo.text,
                                  style: txMonoStyle(
                                    p,
                                    size: 10.5,
                                    weight: FontWeight.w700,
                                    color: priceInfo.text != '-' ? p.success : p.orange,
                                  ),
                                ),
                              ],
                            ),
                          ],
                        ),
                        const SizedBox(height: 8),
                        Row(
                          children: [
                            Expanded(
                              child: ClipRRect(
                                borderRadius: BorderRadius.circular(99),
                                child: Container(
                                  height: 8,
                                  color: p.surfaceSub,
                                  child: LayoutBuilder(
                                    builder: (_, box) {
                                      final w = box.maxWidth;
                                      return Row(
                                        children: [
                                          Container(
                                            width: (w * segs.$1).clamp(0, w),
                                            decoration: const BoxDecoration(
                                              gradient: LinearGradient(colors: [Color(0xFF2563EB), Color(0xFF3B82F6)]),
                                            ),
                                          ),
                                          Container(
                                            width: (w * segs.$2).clamp(0, w),
                                            decoration: const BoxDecoration(
                                              gradient: LinearGradient(colors: [Color(0xFF06B6D4), Color(0xFF22D3EE)]),
                                            ),
                                          ),
                                          Container(
                                            width: (w * segs.$3).clamp(0, w),
                                            decoration: const BoxDecoration(
                                              gradient: LinearGradient(colors: [Color(0xFF9333EA), Color(0xFFC084FC)]),
                                            ),
                                          ),
                                        ],
                                      );
                                    },
                                  ),
                                ),
                              ),
                            ),
                            const SizedBox(width: 8),
                            SizedBox(
                              width: 42,
                              child: Text(
                                '$relPct%',
                                textAlign: TextAlign.right,
                                style: txMonoStyle(p, size: 11, weight: FontWeight.w800, color: isBase ? p.accent : p.textSecondary),
                              ),
                            ),
                            const SizedBox(width: 4),
                            GestureDetector(
                              onTap: () => setState(() => _baselineSlug = isBase ? null : it.slug),
                              child: Icon(
                                isBase ? Icons.push_pin_rounded : Icons.push_pin_outlined,
                                size: 15,
                                color: isBase ? p.accent : p.textMuted,
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  );
                },
              ),
            ),
        ],
      ),
    );
  }

  Widget _buildCompareView(BuildContext context, TeraxPalette p, TeraxAppState state) {
    final list = state.compareItems;
    final unionKeys = <String>{};
    for (final it in list) {
      for (final entry in it.specs.entries) {
        if (hiddenMetaSpecKeys.contains(entry.key)) continue;
        if (entry.value == null || entry.value == '') continue;
        unionKeys.add(entry.key);
      }
    }

    String canonicalRaw(dynamic v) {
      if (v == null || v == '') return '';
      if (v is bool) return v ? 'b:1' : 'b:0';
      final n = parseNum(v);
      if (n != null) {
        final d = n.toDouble();
        return 'n:${d == d.roundToDouble() ? d.round().toString() : d.toString()}';
      }
      if (v is List) return 'l:${v.map(canonicalRaw).join('\u0001')}';
      return 's:${v.toString().trim().toLowerCase()}';
    }

    final rows = <({String label, List<String> values, TxTone tone, bool hasDiff})>[
      (
        label: '天梯评分',
        values: list.map((it) => it.tierScore > 0 ? formatPreciseNum(it.tierScore) : '-').toList(),
        tone: TxTone.accent,
        hasDiff: list.map((it) => it.tierScore).toSet().length > 1,
      ),
      (
        label: '参考市价 / 官价',
        values: list.map((it) => displayPriceInfo(it).text).toList(),
        tone: TxTone.success,
        hasDiff: list
                .map((it) => '${it.refStreetCny}|${it.msrpCny}|${displayPriceInfo(it).text}')
                .toSet()
                .length >
            1,
      ),
      (
        label: '功耗 / 额定 / 解热',
        values: list.map((it) => displayPowerInfo(it).text).toList(),
        tone: TxTone.orange,
        hasDiff: list
                .map((it) => '${it.tdpWatts}|${canonicalRaw(it.specs['rated_watts'])}|${canonicalRaw(it.specs['max_tdp_watts'])}')
                .toSet()
                .length >
            1,
      ),
      for (final k in unionKeys)
        () {
          final rawKeys = list.map((it) => canonicalRaw(it.specs[k])).toList();
          final distinctRaw = rawKeys.toSet().length;
          final hasDiff = distinctRaw > 1;
          var vals = list.map((it) => formatSpecValue(k, it.specs[k])).toList();
          // 只要任意两项原始值不同（如 3.33 / 3.3 / 4.0 GHz 或 34.13 / 34.1 GB/s）被紧凑舍入折叠为同一文本，即升精度展示真实差异
          if (distinctRaw > vals.toSet().length) {
            vals = list.map((it) => formatSpecValue(k, it.specs[k], preservePrecision: true)).toList();
          }
          return (
            label: specLabel(k),
            values: vals,
            tone: specToneFor(k, list.first.specs[k]),
            hasDiff: hasDiff,
          );
        }(),
    ];

    final visibleRows = (_diffOnly && list.length > 1)
        ? rows.where((r) => r.hasDiff).toList()
        : rows;

    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 20),
      children: [
        Row(
          children: [
            Expanded(
              child: TxActionButton(
                label: '添加硬件 (${state.compareSlugs.length}/4)',
                icon: Icons.add_rounded,
                primary: true,
                expand: true,
                onTap: state.compareSlugs.length >= 4 ? null : () => _addCompareItem(state),
              ),
            ),
            const SizedBox(width: 8),
            TxActionButton(
              label: '清空',
              icon: Icons.delete_outline_rounded,
              onTap: state.compareSlugs.isEmpty ? null : state.clearCompare,
            ),
          ],
        ),
        const SizedBox(height: 10),
        if (state.compareSlugs.isNotEmpty && list.isEmpty)
          const Padding(
            padding: EdgeInsets.all(28),
            child: Center(child: CircularProgressIndicator()),
          )
        else if (list.isEmpty)
          TxCard(
            padding: const EdgeInsets.all(28),
            child: Column(
              children: [
                Icon(Icons.compare_arrows_rounded, size: 36, color: p.textMuted),
                const SizedBox(height: 8),
                Text('暂未加入对比硬件', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w700, color: p.text)),
                const SizedBox(height: 4),
                Text('点上方「添加硬件」搜索全库，或在图谱点「+ 对比」即可横向 PK', textAlign: TextAlign.center, style: TextStyle(fontSize: 12, color: p.textMuted)),
              ],
            ),
          )
        else ...[
          SizedBox(
            height: 152,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              itemCount: list.length,
              separatorBuilder: (_, __) => const SizedBox(width: 9),
              itemBuilder: (_, i) {
                final it = list[i];
                final price = displayPriceInfo(it);
                return SizedBox(
                  width: 172,
                  child: TxCard(
                    padding: const EdgeInsets.all(9),
                    onTap: () => showTxHardwareDetailSheet(context, it),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            TxHardwareThumb(item: it, width: 50, height: 38, borderRadius: 7),
                            const Spacer(),
                            GestureDetector(
                              onTap: () => state.toggleCompare(it),
                              child: Icon(Icons.close_rounded, size: 17, color: p.textMuted),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text(
                          it.displayName,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontSize: 12, fontWeight: FontWeight.w800, color: p.text, height: 1.25),
                        ),
                        const Spacer(),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: [
                            Text('天梯 ${it.tierScore > 0 ? formatCompactNum(it.tierScore) : '-'}', style: txMonoStyle(p, size: 11, color: p.accent)),
                            Text(price.text, style: txMonoStyle(p, size: 11.5, color: p.success)),
                          ],
                        ),
                      ],
                    ),
                  ),
                );
              },
            ),
          ),
          const SizedBox(height: 10),
          TxCard(
            padding: const EdgeInsets.all(11),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Text('核心规格逐项对比', style: TextStyle(fontSize: 13, fontWeight: FontWeight.w800, color: p.text)),
                    const Spacer(),
                    if (list.length > 1)
                      TxFilterPill(
                        label: _diffOnly ? '仅看差异 ✓' : '仅看差异',
                        active: _diffOnly,
                        onTap: () => setState(() => _diffOnly = !_diffOnly),
                      ),
                  ],
                ),
                const SizedBox(height: 8),
                // 列头型号提示条
                Container(
                  padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 6),
                  decoration: BoxDecoration(
                    color: p.surfaceSub,
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Row(
                    children: list.map((it) {
                      return Expanded(
                        child: Padding(
                          padding: const EdgeInsets.only(right: 6),
                          child: Text(
                            it.displayName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.w700, color: p.accent),
                          ),
                        ),
                      );
                    }).toList(),
                  ),
                ),
                const SizedBox(height: 4),
                for (final r in visibleRows)
                  _CompareRow(
                    label: r.label,
                    values: r.values,
                    tone: r.tone,
                    highlightDiff: list.length > 1 && r.hasDiff,
                  ),
              ],
            ),
          ),
        ],
      ],
    );
  }
}

class _RankMedal extends StatelessWidget {
  const _RankMedal({required this.rank});
  final int rank;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    Color fg;
    Color bg;
    if (rank == 1) {
      fg = const Color(0xFFF59E0B);
      bg = const Color(0x26F59E0B);
    } else if (rank == 2) {
      fg = const Color(0xFF94A3B8);
      bg = const Color(0x2694A3B8);
    } else if (rank == 3) {
      fg = const Color(0xFFD97706);
      bg = const Color(0x26D97706);
    } else {
      fg = p.textMuted;
      bg = p.surfaceSub;
    }
    return Container(
      width: 32,
      height: 30,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: fg.withValues(alpha: 0.35)),
      ),
      child: Text('#$rank', style: txMonoStyle(p, size: 10.5, weight: FontWeight.w800, color: fg)),
    );
  }
}

class _LegendDot extends StatelessWidget {
  const _LegendDot({required this.color, required this.label});
  final Color color;
  final String label;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(width: 8, height: 8, decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(2))),
        const SizedBox(width: 4),
        Text(label, style: TextStyle(fontSize: 10.5, color: p.textSecondary)),
      ],
    );
  }
}

class _CompareRow extends StatelessWidget {
  const _CompareRow({
    required this.label,
    required this.values,
    required this.tone,
    this.highlightDiff = false,
  });

  final String label;
  final List<String> values;
  final TxTone tone;
  final bool highlightDiff;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Container(
      padding: const EdgeInsets.symmetric(vertical: 7),
      decoration: BoxDecoration(border: Border(top: BorderSide(color: p.divider))),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(label, style: TextStyle(fontSize: 10.5, color: p.textMuted)),
              ),
              if (highlightDiff)
                Container(
                  width: 6,
                  height: 6,
                  decoration: BoxDecoration(color: p.warning, shape: BoxShape.circle),
                ),
            ],
          ),
          const SizedBox(height: 4),
          Row(
            children: values.map((v) {
              return Expanded(
                child: Padding(
                  padding: const EdgeInsets.only(right: 6),
                  child: Text(
                    v,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: txMonoStyle(
                      p,
                      size: 11.5,
                      weight: FontWeight.w700,
                      color: tone == TxTone.neutral ? p.text : p.toneColor(tone),
                    ),
                  ),
                ),
              );
            }).toList(),
          ),
        ],
      ),
    );
  }
}
