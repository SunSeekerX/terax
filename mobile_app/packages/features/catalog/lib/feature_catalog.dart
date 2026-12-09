library feature_catalog;

import 'dart:async';
import 'package:flutter/material.dart';
import 'package:terax_core/terax_core.dart';
import 'package:terax_drivers/terax_drivers.dart';
import 'package:terax_kit/terax_kit.dart';

class CatalogFeature implements TeraxFeature {
  const CatalogFeature();

  @override
  String get id => 'catalog';
  @override
  String get title => '图谱';
  @override
  IconData get icon => Icons.layers_rounded;

  @override
  Widget buildPage(BuildContext context, TeraxApiClient api) => _CatalogPage(api: api);
}

class _CatalogPage extends StatefulWidget {
  const _CatalogPage({required this.api});
  final TeraxApiClient api;

  @override
  State<_CatalogPage> createState() => _CatalogPageState();
}

class _CatalogPageState extends State<_CatalogPage> {
  final TextEditingController _searchCtrl = TextEditingController();
  final ScrollController _scrollCtrl = ScrollController();
  Timer? _searchTimer;

  String _keyword = '';
  String _catFilter = '';
  bool _modOnly = false;
  String _sortBy = 'tier_desc';
  bool _gridMode = false;

  List<EffectiveHardwareItem> _items = const [];
  int _total = 0;
  int _page = 1;
  bool _loading = true;
  bool _loadingMore = false;
  String? _error;
  CatalogFacets? _facets;
  int _reqSeq = 0;

  static const int _pageSize = 30;

  @override
  void initState() {
    super.initState();
    _scrollCtrl.addListener(_onScroll);
    _fetchFirstPage(fetchFacets: true);
  }

  @override
  void dispose() {
    _searchTimer?.cancel();
    _scrollCtrl.dispose();
    _searchCtrl.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (!_scrollCtrl.hasClients || _loading || _loadingMore) return;
    if (_items.length >= _total) return;
    final pos = _scrollCtrl.position;
    if (pos.pixels >= pos.maxScrollExtent - 320) {
      _loadNextPage();
    }
  }

  Future<void> _fetchFirstPage({
    bool fetchFacets = false,
    bool preserveItemsOnError = false,
  }) async {
    _searchTimer?.cancel();
    final seq = ++_reqSeq;
    final cache = TeraxStateScope.read(context);
    final cacheGen = cache.beginItemRead();
    setState(() {
      _loading = true;
      _loadingMore = false;
      _error = null;
    });
    try {
      final kw = _keyword.trim();
      final cat = _modOnly ? '' : _catFilter;
      final pageFuture = widget.api.listItemsPage(
        category: cat,
        keyword: kw,
        moddedOnly: _modOnly,
        sortBy: _sortBy,
        page: 1,
        pageSize: _pageSize,
      );
      CatalogFacets? nextFacets = _facets;
      if (fetchFacets) {
        final results = await Future.wait([
          pageFuture,
          widget.api.getFacets(category: cat, keyword: kw, moddedOnly: _modOnly),
        ]);
        if (!mounted || seq != _reqSeq) return;
        final pageRes = results[0] as CatalogPageResult;
        nextFacets = results[1] as CatalogFacets;
        cache.cacheItems(pageRes.items, notify: false, gen: cacheGen);
        setState(() {
          _items = pageRes.items;
          _total = pageRes.total;
          _page = 1;
          _facets = nextFacets;
          _loading = false;
          _loadingMore = false;
        });
      } else {
        final pageRes = await pageFuture;
        if (!mounted || seq != _reqSeq) return;
        cache.cacheItems(pageRes.items, notify: false, gen: cacheGen);
        setState(() {
          _items = pageRes.items;
          _total = pageRes.total;
          _page = 1;
          _loading = false;
          _loadingMore = false;
        });
      }
    } catch (e) {
      if (!mounted || seq != _reqSeq) return;
      setState(() {
        _error = e.toString();
        _loading = false;
        _loadingMore = false;
        if (!preserveItemsOnError) {
          _items = const [];
          _total = 0;
          _page = 0;
        }
      });
    }
  }

  Future<void> _loadNextPage() async {
    if (_loading || _loadingMore || _items.length >= _total) return;
    final nextPage = _page + 1;
    final seq = _reqSeq;
    final cache = TeraxStateScope.read(context);
    final cacheGen = cache.beginItemRead();
    setState(() => _loadingMore = true);
    try {
      final pageRes = await widget.api.listItemsPage(
        category: _modOnly ? '' : _catFilter,
        keyword: _keyword.trim(),
        moddedOnly: _modOnly,
        sortBy: _sortBy,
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
    } catch (_) {
      if (!mounted || seq != _reqSeq) return;
      setState(() => _loadingMore = false);
    }
  }

  void _onSearchChanged(String val) {
    setState(() => _keyword = val);
    _searchTimer?.cancel();
    _searchTimer = Timer(const Duration(milliseconds: 260), () {
      _fetchFirstPage(fetchFacets: true);
    });
  }

  void _selectScope({String category = '', bool modOnly = false}) {
    setState(() {
      _modOnly = modOnly;
      _catFilter = modOnly ? '' : category;
    });
    _fetchFirstPage(fetchFacets: true);
  }

  int _scopeCount(TeraxAppState state, String scopeKey) {
    final hasKw = _keyword.trim().isNotEmpty;
    final useFacets = hasKw && _facets != null;
    if (scopeKey == '__mod__') {
      return useFacets ? _facets!.moddedTotal : state.moddedCount;
    }
    if (scopeKey.isEmpty) {
      return useFacets ? _facets!.allCategoryTotal : state.totalCatalogItems;
    }
    final byCat = useFacets ? _facets!.byCategory : state.stats.byCategory;
    final keys = expandCategoryKeys(scopeKey);
    if (keys.length > 1) {
      var sum = 0;
      for (final k in keys) {
        sum += byCat[k] ?? 0;
      }
      return sum;
    }
    return byCat[scopeKey] ?? 0;
  }

  String _currentScopeShortLabel(TeraxAppState state) {
    if (_modOnly) return '魔改';
    if (_catFilter.isEmpty) return '全部';
    for (final g in categoryGroupScopes) {
      if (g.key == _catFilter) return g.shortLabel;
    }
    final lbl = state.categoryLabel(_catFilter);
    return lbl.length > 5 ? lbl.substring(0, 5) : lbl;
  }

  Future<void> _pickScope(TeraxAppState state) async {
    final opts = <(String, String, int)>[
      ('', '全部硬件', _scopeCount(state, '')),
      for (final g in categoryGroupScopes) (g.key, g.label, _scopeCount(state, g.key)),
      ('__mod__', '魔改血统档案', _scopeCount(state, '__mod__')),
      for (final c in state.categories) (c.key, c.label, _scopeCount(state, c.key)),
    ];
    final currentKey = _modOnly ? '__mod__' : _catFilter;
    final curLabel = opts.where((o) => o.$1 == currentKey).firstOrNull?.$2;
    final picked = await showTxPickerSheet<(String, String, int)>(
      context: context,
      title: _keyword.trim().isNotEmpty ? '选择「${_keyword.trim()}」搜索范围' : '选择硬件品类范围',
      items: opts,
      labelOf: (o) => o.$2,
      subtitleOf: (o) => '${formatIntWithCommas(o.$3)} 款',
      selectedLabel: curLabel,
    );
    if (picked != null && mounted) {
      if (picked.$1 == '__mod__') {
        _selectScope(modOnly: true);
      } else {
        _selectScope(category: picked.$1, modOnly: false);
      }
    }
  }

  String _sortLabel(String key) {
    switch (key) {
      case 'price_asc':
        return '市价↑';
      case 'price_desc':
        return '市价↓';
      case 'vram_desc':
        return '显存↓';
      case 'release_desc':
        return '年份↓';
      default:
        return '天梯↓';
    }
  }

  Future<void> _pickSort() async {
    const opts = [
      ('tier_desc', '按综合天梯分从高到低'),
      ('price_asc', '按参考市价从低到高'),
      ('price_desc', '按参考市价从高到低'),
      ('vram_desc', '按显存 / 统一内存从大到小'),
      ('release_desc', '按发布年份从新到旧'),
    ];
    final res = await showTxPickerSheet<(String, String)>(
      context: context,
      title: '排序方式',
      items: opts,
      labelOf: (o) => o.$2,
      selectedLabel: opts.firstWhere((o) => o.$1 == _sortBy, orElse: () => opts.first).$2,
    );
    if (res != null && mounted) {
      setState(() => _sortBy = res.$1);
      _fetchFirstPage(fetchFacets: false);
    }
  }

  Future<void> _onRefresh(TeraxAppState state) async {
    await Future.wait([
      state.bootstrap(force: true),
      _fetchFirstPage(fetchFacets: true, preserveItemsOnError: true),
    ]);
  }

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);
    final hasMore = _items.length < _total;

    return Scaffold(
      backgroundColor: p.canvas,
      body: Column(
        children: [
          TxTopBar(
            title: 'TeraX 硬件图谱',
            subtitle: state.stats.totalItems > 0
                ? '全库 ${formatIntWithCommas(state.stats.totalItems)} 款 · ${state.stats.moddedItems} 档魔改 · 18 品类'
                : '全品类参数基线 + 魔改血统库',
          ),
          Expanded(
            child: RefreshIndicator(
              color: p.accent,
              backgroundColor: p.card,
              onRefresh: () => _onRefresh(state),
              child: CustomScrollView(
                controller: _scrollCtrl,
                physics: const AlwaysScrollableScrollPhysics(),
                slivers: [
                  // 搜索栏（内嵌硬件品类范围选择器 + 排序 + 网格/列表切换）
                  SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(12, 10, 12, 6),
                      child: Row(
                        children: [
                          Expanded(
                            child: Container(
                              height: 38,
                              padding: const EdgeInsets.only(left: 4, right: 8),
                              decoration: BoxDecoration(
                                color: p.input,
                                borderRadius: BorderRadius.circular(p.controlRadius),
                                border: Border.all(color: p.border, width: 1),
                              ),
                              child: Row(
                                children: [
                                  // 内嵌范围选择按钮
                                  Material(
                                    color: (_modOnly || _catFilter.isNotEmpty)
                                        ? (_modOnly ? p.dangerSoft : p.accentSoft)
                                        : p.card,
                                    borderRadius: BorderRadius.circular(7),
                                    child: InkWell(
                                      onTap: () => _pickScope(state),
                                      borderRadius: BorderRadius.circular(7),
                                      child: Container(
                                        height: 28,
                                        padding: const EdgeInsets.symmetric(horizontal: 7),
                                        decoration: BoxDecoration(
                                          borderRadius: BorderRadius.circular(7),
                                          border: Border.all(
                                            color: _modOnly
                                                ? p.danger.withValues(alpha: 0.45)
                                                : (_catFilter.isNotEmpty ? p.accentBorder : p.border),
                                            width: 0.8,
                                          ),
                                        ),
                                        child: Row(
                                          mainAxisSize: MainAxisSize.min,
                                          children: [
                                            Text(
                                              _currentScopeShortLabel(state),
                                              style: TextStyle(
                                                fontSize: 11.5,
                                                fontWeight: FontWeight.w700,
                                                color: _modOnly
                                                    ? p.danger
                                                    : (_catFilter.isNotEmpty ? p.accent : p.textSecondary),
                                              ),
                                            ),
                                            const SizedBox(width: 2),
                                            Icon(
                                              Icons.keyboard_arrow_down_rounded,
                                              size: 14,
                                              color: _modOnly
                                                  ? p.danger
                                                  : (_catFilter.isNotEmpty ? p.accent : p.textMuted),
                                            ),
                                          ],
                                        ),
                                      ),
                                    ),
                                  ),
                                  const SizedBox(width: 7),
                                  Icon(Icons.search_rounded, size: 16, color: p.textMuted),
                                  const SizedBox(width: 5),
                                  Expanded(
                                    child: TextField(
                                      controller: _searchCtrl,
                                      onChanged: _onSearchChanged,
                                      onSubmitted: (_) => _fetchFirstPage(fetchFacets: true),
                                      style: TextStyle(fontSize: 13, color: p.text),
                                      decoration: InputDecoration(
                                        hintText: '搜 V100 / 4090 / 9800X3D...',
                                        hintStyle: TextStyle(fontSize: 12, color: p.textMuted),
                                        border: InputBorder.none,
                                        isDense: true,
                                      ),
                                    ),
                                  ),
                                  if (_keyword.isNotEmpty)
                                    GestureDetector(
                                      onTap: () {
                                        _searchTimer?.cancel();
                                        _searchCtrl.clear();
                                        setState(() => _keyword = '');
                                        _fetchFirstPage(fetchFacets: true);
                                      },
                                      child: Icon(Icons.close_rounded, size: 16, color: p.textMuted),
                                    ),
                                ],
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          // 排序按钮
                          Material(
                            color: p.card,
                            borderRadius: BorderRadius.circular(p.controlRadius),
                            child: InkWell(
                              onTap: _pickSort,
                              borderRadius: BorderRadius.circular(p.controlRadius),
                              child: Container(
                                height: 38,
                                padding: const EdgeInsets.symmetric(horizontal: 8),
                                decoration: BoxDecoration(
                                  borderRadius: BorderRadius.circular(p.controlRadius),
                                  border: Border.all(color: p.border),
                                ),
                                child: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    Icon(Icons.sort_rounded, size: 15, color: p.accent),
                                    const SizedBox(width: 3),
                                    Text(_sortLabel(_sortBy), style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: p.text)),
                                  ],
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          // 列表 / 网格切换
                          Material(
                            color: p.card,
                            borderRadius: BorderRadius.circular(p.controlRadius),
                            child: InkWell(
                              onTap: () => setState(() => _gridMode = !_gridMode),
                              borderRadius: BorderRadius.circular(p.controlRadius),
                              child: Container(
                                width: 38,
                                height: 38,
                                decoration: BoxDecoration(
                                  borderRadius: BorderRadius.circular(p.controlRadius),
                                  border: Border.all(color: p.border),
                                ),
                                child: Icon(
                                  _gridMode ? Icons.view_agenda_outlined : Icons.grid_view_rounded,
                                  size: 17,
                                  color: p.accent,
                                ),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),

                  // 横向品类快筛胶囊（全部 + 仅看魔改 + 3 大类聚合 + 18 细分品类，全库/搜索实时精确计数）
                  SliverToBoxAdapter(
                    child: SizedBox(
                      height: (36 * MediaQuery.textScalerOf(context).scale(1.0).clamp(1.0, 1.3)).roundToDouble(),
                      child: ListView(
                        scrollDirection: Axis.horizontal,
                        padding: const EdgeInsets.symmetric(horizontal: 12),
                        children: [
                          TxFilterPill(
                            label: '全部 (${formatIntWithCommas(_scopeCount(state, ''))})',
                            active: !_modOnly && _catFilter.isEmpty,
                            onTap: () => _selectScope(category: '', modOnly: false),
                          ),
                          const SizedBox(width: 7),
                          TxFilterPill(
                            label: '魔改 (${formatIntWithCommas(_scopeCount(state, '__mod__'))})',
                            icon: Icons.local_fire_department_rounded,
                            danger: true,
                            active: _modOnly,
                            onTap: () => _selectScope(modOnly: !_modOnly),
                          ),
                          for (final grp in categoryGroupScopes) ...[
                            const SizedBox(width: 7),
                            TxFilterPill(
                              label: '${grp.label} (${formatIntWithCommas(_scopeCount(state, grp.key))})',
                              icon: categoryIconOf(grp.key),
                              active: !_modOnly && _catFilter == grp.key,
                              onTap: () => _selectScope(
                                category: _catFilter == grp.key ? '' : grp.key,
                                modOnly: false,
                              ),
                            ),
                          ],
                          for (final cat in state.categories) ...[
                            const SizedBox(width: 7),
                            TxFilterPill(
                              label: '${cat.label} (${formatIntWithCommas(_scopeCount(state, cat.key))})',
                              active: !_modOnly && _catFilter == cat.key,
                              onTap: () => _selectScope(
                                category: _catFilter == cat.key ? '' : cat.key,
                                modOnly: false,
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),

                  // 计数条 + 对比台入口
                  SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(14, 7, 14, 6),
                      child: Row(
                        children: [
                          Flexible(
                            child: Text(
                              _modOnly
                                  ? '魔改特种档案'
                                  : (_catFilter.isEmpty ? '全部硬件档案' : state.categoryLabel(_catFilter)),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: p.textSecondary),
                            ),
                          ),
                          const SizedBox(width: 6),
                          TxPill(
                            label: '${formatIntWithCommas(_total)} 款',
                            tone: TxTone.neutral,
                            mono: true,
                            compact: true,
                          ),
                          if (_keyword.trim().isNotEmpty) ...[
                            const SizedBox(width: 5),
                            TxPill(
                              label: '搜: ${_keyword.trim()}',
                              tone: TxTone.cyan,
                              compact: true,
                            ),
                          ],
                          const Spacer(),
                          if (state.compareSlugs.isNotEmpty)
                            GestureDetector(
                              onTap: () => state.navigateTo('compare'),
                              child: TxPill(
                                label: '对比台 ${state.compareSlugs.length}/4',
                                icon: Icons.compare_arrows_rounded,
                                tone: TxTone.accent,
                                compact: true,
                              ),
                            ),
                        ],
                      ),
                    ),
                  ),

                  if (_error != null && _items.isNotEmpty)
                    SliverToBoxAdapter(
                      child: Padding(
                        padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
                        child: TxCard(
                          padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 8),
                          backgroundColor: p.dangerSoft,
                          borderColor: p.danger.withValues(alpha: 0.45),
                          child: Row(
                            children: [
                              Icon(Icons.error_outline_rounded, size: 16, color: p.danger),
                              const SizedBox(width: 7),
                              Expanded(
                                child: Text(
                                  '刷新失败：$_error',
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(fontSize: 11.5, color: p.danger),
                                ),
                              ),
                              const SizedBox(width: 6),
                              TxActionButton(
                                label: '重试',
                                icon: Icons.refresh_rounded,
                                compact: true,
                                onTap: () => _onRefresh(state),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),

                  if (_loading && _items.isEmpty)
                    const SliverFillRemaining(
                      child: Center(child: CircularProgressIndicator()),
                    )
                  else if (_error != null && _items.isEmpty)
                    SliverFillRemaining(
                      child: Center(
                        child: Padding(
                          padding: const EdgeInsets.all(24),
                          child: TxCard(
                            child: Column(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Icon(Icons.cloud_off_rounded, size: 32, color: p.danger),
                                const SizedBox(height: 8),
                                Text('连接 TeraX 后端失败', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w700, color: p.text)),
                                const SizedBox(height: 4),
                                Text(_error!, textAlign: TextAlign.center, style: txMonoStyle(p, size: 11, color: p.textMuted)),
                                const SizedBox(height: 12),
                                TxActionButton(
                                  label: '重新连接',
                                  icon: Icons.refresh_rounded,
                                  primary: true,
                                  onTap: () => _onRefresh(state),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    )
                  else if (_items.isEmpty)
                    SliverFillRemaining(
                      child: Center(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(Icons.search_off_rounded, size: 34, color: p.textMuted),
                            const SizedBox(height: 8),
                            Text('未找到匹配硬件', style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700, color: p.text)),
                            const SizedBox(height: 4),
                            Text('试试切换品类范围或清空搜索关键词', style: TextStyle(fontSize: 12, color: p.textMuted)),
                            if (_keyword.isNotEmpty || _catFilter.isNotEmpty || _modOnly) ...[
                              const SizedBox(height: 12),
                              TxActionButton(
                                label: '重置全部筛选',
                                icon: Icons.restart_alt_rounded,
                                onTap: () {
                                  _searchCtrl.clear();
                                  setState(() {
                                    _keyword = '';
                                    _catFilter = '';
                                    _modOnly = false;
                                  });
                                  _fetchFirstPage(fetchFacets: true);
                                },
                              ),
                            ],
                          ],
                        ),
                      ),
                    )
                  else if (_gridMode)
                    SliverPadding(
                      padding: const EdgeInsets.fromLTRB(12, 2, 12, 10),
                      sliver: SliverGrid(
                        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
                          crossAxisCount: 2,
                          crossAxisSpacing: 10,
                          mainAxisSpacing: 10,
                          mainAxisExtent: (246 * MediaQuery.textScalerOf(context).scale(1.0).clamp(1.0, 1.3)).roundToDouble(),
                        ),
                        delegate: SliverChildBuilderDelegate(
                          (ctx, i) => _HardwareGridCard(item: _items[i]),
                          childCount: _items.length,
                        ),
                      ),
                    )
                  else
                    SliverPadding(
                      padding: const EdgeInsets.fromLTRB(12, 2, 12, 10),
                      sliver: SliverList.separated(
                        itemCount: _items.length,
                        separatorBuilder: (_, __) => const SizedBox(height: 9),
                        itemBuilder: (ctx, i) => _HardwareDenseCard(item: _items[i]),
                      ),
                    ),

                  // 底部加载更多 / 已到底提示
                  if (_items.isNotEmpty)
                    SliverToBoxAdapter(
                      child: Padding(
                        padding: const EdgeInsets.fromLTRB(12, 4, 12, 22),
                        child: Center(
                          child: _loadingMore
                              ? SizedBox(
                                  width: 22,
                                  height: 22,
                                  child: CircularProgressIndicator(strokeWidth: 2.2, color: p.accent),
                                )
                              : hasMore
                                  ? TxActionButton(
                                      label: '加载更多（已显示 ${_items.length}/${formatIntWithCommas(_total)}）',
                                      icon: Icons.expand_more_rounded,
                                      compact: true,
                                      onTap: _loadNextPage,
                                    )
                                  : Text(
                                      '已展示全部 ${formatIntWithCommas(_total)} 款硬件',
                                      style: txMonoStyle(p, size: 11, weight: FontWeight.w500, color: p.textMuted),
                                    ),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// 高密度单卡视图（Studio 缩略图 + 语义三指标 + 彩色规格胶囊 + 明确中文底栏动作）
class _HardwareDenseCard extends StatelessWidget {
  const _HardwareDenseCard({required this.item});
  final EffectiveHardwareItem item;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);
    final compared = state.isCompared(item.slug);
    final chips = CategoryViewRegistry.chipsFor(item);
    final accent = brandAccentColorOf(item);
    final priceInfo = displayPriceInfo(item);
    final powerInfo = displayPowerInfo(item);

    return TxCard(
      padding: const EdgeInsets.all(11),
      onTap: () => showTxHardwareDetailSheet(context, item),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              TxHardwareThumb(item: item, width: 72, height: 54, borderRadius: 9),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Container(
                          width: 7,
                          height: 7,
                          decoration: BoxDecoration(color: accent, shape: BoxShape.circle),
                        ),
                        const SizedBox(width: 6),
                        Expanded(
                          child: Text(
                            item.displayName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(fontSize: 14, fontWeight: FontWeight.w800, color: p.text),
                          ),
                        ),
                        const SizedBox(width: 6),
                        if (item.isModded)
                          const TxPill(label: '魔改', tone: TxTone.danger, compact: true)
                        else if (item.kind == 'variant')
                          const TxPill(label: '非公', tone: TxTone.accent, compact: true)
                        else
                          TxPill(label: state.categoryLabel(item.category), tone: TxTone.neutral, compact: true),
                      ],
                    ),
                    const SizedBox(height: 3),
                    Text(
                      [
                        item.brand,
                        if (item.architecture.isNotEmpty) item.architecture,
                        if (item.dieCode.isNotEmpty) item.dieCode,
                        if (item.releaseYear > 0) '${item.releaseYear}',
                      ].join(' · '),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
                    ),
                    const SizedBox(height: 6),
                    Wrap(
                      spacing: 5,
                      runSpacing: 4,
                      children: chips
                          .map((c) => TxPill(label: c.text, tone: c.tone, mono: true, compact: true))
                          .toList(),
                    ),
                  ],
                ),
              ),
            ],
          ),

          const SizedBox(height: 9),

          // 结构化三列数值带（天梯蓝 / 功耗橙 / 市价绿）
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
            decoration: BoxDecoration(
              color: p.surfaceSub,
              borderRadius: BorderRadius.circular(9),
              border: Border.all(color: p.divider, width: 0.9),
            ),
            child: Row(
              children: [
                Expanded(
                  child: _MiniMetric(
                    label: '天梯分',
                    value: item.tierScore > 0 ? formatCompactNum(item.tierScore) : '-',
                    color: p.accent,
                  ),
                ),
                Container(width: 1, height: 22, color: p.divider),
                Expanded(
                  child: _MiniMetric(
                    label: powerInfo.label,
                    value: powerInfo.text,
                    color: p.orange,
                    alignCenter: true,
                  ),
                ),
                Container(width: 1, height: 22, color: p.divider),
                Expanded(
                  child: _MiniMetric(
                    label: priceInfo.label,
                    value: priceInfo.text,
                    color: p.success,
                    alignEnd: true,
                  ),
                ),
              ],
            ),
          ),

          const SizedBox(height: 8),

          Row(
            children: [
              Expanded(
                child: Wrap(
                  spacing: 5,
                  runSpacing: 4,
                  children: item.tags
                      .where((t) => !t.contains(':'))
                      .take(2)
                      .map((t) => TxPill(label: t, tone: TxTone.neutral, compact: true))
                      .toList(),
                ),
              ),
              TxActionButton(
                label: '规格详情',
                icon: Icons.tune_rounded,
                compact: true,
                onTap: () => showTxHardwareDetailSheet(context, item),
              ),
              const SizedBox(width: 6),
              TxActionButton(
                label: compared ? '已选对比' : '+ 对比',
                icon: compared ? Icons.check_rounded : Icons.compare_arrows_rounded,
                compact: true,
                active: compared,
                onTap: () => state.toggleCompare(item),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

/// 2 列 Studio 网格卡片（溢出零容忍）
class _HardwareGridCard extends StatelessWidget {
  const _HardwareGridCard({required this.item});
  final EffectiveHardwareItem item;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);
    final compared = state.isCompared(item.slug);
    final chips = CategoryViewRegistry.chipsFor(item);
    final priceInfo = displayPriceInfo(item);
    final powerInfo = displayPowerInfo(item);

    return TxCard(
      padding: EdgeInsets.zero,
      onTap: () => showTxHardwareDetailSheet(context, item),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            height: 98,
            width: double.infinity,
            child: TxHardwareThumb(item: item, borderRadius: 0, showBadges: true),
          ),
          Expanded(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(9, 8, 9, 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    item.displayName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w800, color: p.text),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    '${item.brand} · ${item.architecture.isNotEmpty ? item.architecture : state.categoryLabel(item.category)}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: txMonoStyle(p, size: 10, weight: FontWeight.w500, color: p.textMuted),
                  ),
                  const SizedBox(height: 6),
                  Expanded(
                    child: ClipRect(
                      child: Wrap(
                        spacing: 4,
                        runSpacing: 4,
                        children: chips
                            .take(2)
                            .map((c) => TxPill(label: c.text, tone: c.tone, mono: true, compact: true))
                            .toList(),
                      ),
                    ),
                  ),
                  const SizedBox(height: 4),
                  Row(
                    children: [
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              item.tierScore > 0
                                  ? '天梯 ${formatCompactNum(item.tierScore)}'
                                  : powerInfo.text,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: txMonoStyle(
                                p,
                                size: 10.5,
                                weight: FontWeight.w700,
                                color: item.tierScore > 0 ? p.accent : p.orange,
                              ),
                            ),
                            Text(
                              priceInfo.text,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: txMonoStyle(p, size: 12, weight: FontWeight.w800, color: p.success),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(width: 4),
                      TxActionButton(
                        label: compared ? '已选' : '对比',
                        compact: true,
                        active: compared,
                        onTap: () => state.toggleCompare(item),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _MiniMetric extends StatelessWidget {
  const _MiniMetric({
    required this.label,
    required this.value,
    required this.color,
    this.alignCenter = false,
    this.alignEnd = false,
  });

  final String label;
  final String value;
  final Color color;
  final bool alignCenter;
  final bool alignEnd;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final align = alignEnd
        ? CrossAxisAlignment.end
        : (alignCenter ? CrossAxisAlignment.center : CrossAxisAlignment.start);
    return Column(
      crossAxisAlignment: align,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(label, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontSize: 9.5, color: p.textMuted)),
        const SizedBox(height: 1),
        Text(value, maxLines: 1, overflow: TextOverflow.ellipsis, style: txMonoStyle(p, size: 12.5, weight: FontWeight.w800, color: color)),
      ],
    );
  }
}
