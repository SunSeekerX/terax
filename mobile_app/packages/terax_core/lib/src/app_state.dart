import 'package:flutter/widgets.dart';
import 'api_client.dart';
import 'models.dart';
import 'spec_meta.dart';

/// 跨 L3 模块共享只读图谱缓存、对比列表与工作台联动路由（严格归属 L1，消除横向依赖）
class TeraxAppState extends ChangeNotifier {
  TeraxAppState({
    required this.api,
    this.onNavigateFeature,
  });

  final TeraxApiClient api;
  final void Function(String featureId)? onNavigateFeature;

  bool loading = false;
  String? error;
  CatalogStats stats = const CatalogStats();
  List<HardwareCategoryMeta> categories = const [];
  List<EffectiveHardwareItem> allItems = const [];

  static const int maxCachedItems = 500;

  final Map<String, EffectiveHardwareItem> _itemBySlug = {};
  final Map<String, int> _itemCacheGen = {};
  final Map<String, int> _inflightSlugGen = {};
  final Map<String, Set<String>> _pinnedByOwner = {};

  /// 由各业务工作台（装机/AI算力/游戏帧率等）登记当前正在引用的型号 slug，
  /// 防止在浏览大列表触发 LRU 淘汰时误删正在使用的非默认配件。
  void setPinnedSlugs(String owner, Iterable<String> slugs) {
    if (owner.isEmpty) return;
    final clean = slugs.where((s) => s.isNotEmpty).toSet();
    if (clean.isEmpty) {
      _pinnedByOwner.remove(owner);
    } else {
      _pinnedByOwner[owner] = clean;
    }
  }

  void clearPinnedSlugs(String owner) {
    _pinnedByOwner.remove(owner);
  }

  final List<String> compareSlugs = [
    'rtx_4090_48g_blower_mod',
    'rtx_2080ti_22g_blower_mod',
  ];

  // 联动选品信号：由详情抽屉触发，目标 Tab 监听并自动切换计算
  String? pendingAiDeviceSlug;
  EffectiveHardwareItem? pendingPcBuilderPart;
  int linkRevision = 0;

  bool _bootstrapped = false;
  int _bootstrapSeq = 0;
  int _itemReadSeq = 0;

  /// 网络请求发起时领取序号；迟到响应只能补缺，不能覆盖较新请求已写入的同型号。
  int beginItemRead() => ++_itemReadSeq;

  static const List<String> _toolSeedCategories = [
    'desktop_gpu',
    'ai_gpu',
    'desktop_cpu',
    'phone_soc',
    'motherboard',
    'ram',
    'psu',
    'cooler',
    'pc_case',
    'device',
  ];

  static const List<String> _defaultReferencedSlugs = [
    'rtx_4090_48g_blower_mod',
    'rtx_2080ti_22g_blower_mod',
    'rtx_4090_24g',
    'rtx_5090_32g',
    'r7_9800x3d',
    'i5_13600k',
    'snapdragon_8_elite',
    'asus_proart_x870e_creator',
    'hynix_adie_ddr5_6000_64g',
    'superflower_leadex_1600w_atx31',
    'lianli_lancool_216',
  ];

  Future<void> bootstrap({bool force = false}) async {
    if (_bootstrapped && !force) return;
    _bootstrapped = true;
    final seq = ++_bootstrapSeq;
    final itemGen = beginItemRead();
    loading = true;
    error = null;
    notifyListeners();
    try {
      final metaFutures = Future.wait([
        api.getStats(),
        api.getCategories(),
        ..._toolSeedCategories.map((c) => api.listItems(category: c, pageSize: 25)),
      ]);
      final results = await metaFutures;
      if (seq != _bootstrapSeq) return;
      stats = results[0] as CatalogStats;
      categories = results[1] as List<HardwareCategoryMeta>;
      for (var i = 2; i < results.length; i++) {
        cacheItems(results[i] as List<EffectiveHardwareItem>, notify: false, gen: itemGen);
      }
      allItems = _itemBySlug.values.toList();
      error = null;
      loading = false;
      notifyListeners();
    } catch (e) {
      if (seq != _bootstrapSeq) return;
      error = e.toString();
      loading = false;
      notifyListeners();
      return;
    }
    // 后台补齐默认引用型号（装机单 / AI 实验室 / 游戏帧率 / 默认对比卡），携带请求代次防止旧启动回写覆盖新刷新
    if (seq != _bootstrapSeq) return;
    final missingDefaults = _defaultReferencedSlugs
        .where((s) => !_itemBySlug.containsKey(s) || (force && (_itemCacheGen[s] ?? 0) < itemGen))
        .toList();
    if (missingDefaults.isNotEmpty) {
      await ensureSlugsLoaded(missingDefaults, expectedGen: itemGen, force: force);
    }
  }

  void _putCached(String slug, EffectiveHardwareItem item, int gen) {
    _itemBySlug.remove(slug);
    _itemBySlug[slug] = item;
    _itemCacheGen[slug] = gen;
    _evictCacheOverflow();
  }

  void _evictCacheOverflow() {
    if (_itemBySlug.length <= maxCachedItems) return;
    final pinned = <String>{
      ...compareSlugs,
      ..._defaultReferencedSlugs,
      if (pendingAiDeviceSlug != null) pendingAiDeviceSlug!,
      if (pendingPcBuilderPart != null) pendingPcBuilderPart!.slug,
      for (final group in _pinnedByOwner.values) ...group,
    };
    final keys = _itemBySlug.keys.toList();
    for (final slug in keys) {
      if (_itemBySlug.length <= maxCachedItems) break;
      if (pinned.contains(slug)) continue;
      _itemBySlug.remove(slug);
      _itemCacheGen.remove(slug);
    }
  }

  void cacheItem(EffectiveHardwareItem item, {bool notify = true, int? gen}) {
    if (item.slug.isEmpty) return;
    // 选中旧卡片等同步操作只补入缺失型号，不把旧显示对象重新标为最新数据。
    if (gen == null && _itemBySlug.containsKey(item.slug)) return;
    final effectiveGen = gen ?? 0;
    final existingGen = _itemCacheGen[item.slug] ?? 0;
    if (effectiveGen < existingGen) return;
    _putCached(item.slug, item, effectiveGen);
    allItems = _itemBySlug.values.toList();
    if (notify) notifyListeners();
  }

  void cacheItems(Iterable<EffectiveHardwareItem> items, {bool notify = true, int? gen}) {
    final effectiveGen = gen ?? 0;
    var touched = false;
    for (final it in items) {
      if (it.slug.isEmpty) continue;
      if (gen == null && _itemBySlug.containsKey(it.slug)) continue;
      final existingGen = _itemCacheGen[it.slug] ?? 0;
      if (effectiveGen < existingGen) continue;
      _putCached(it.slug, it, effectiveGen);
      touched = true;
    }
    if (touched) {
      allItems = _itemBySlug.values.toList();
      if (notify) notifyListeners();
    }
  }

  EffectiveHardwareItem? itemBySlug(String slug) {
    final item = _itemBySlug.remove(slug);
    if (item != null) {
      _itemBySlug[slug] = item;
    }
    return item;
  }

  Future<void> ensureSlugsLoaded(
    List<String> slugs, {
    int? expectedGen,
    bool force = false,
  }) async {
    final gen = expectedGen ?? beginItemRead();
    final need = slugs.where((s) {
      if (s.isEmpty) return false;
      final inflight = _inflightSlugGen[s] ?? -1;
      if (inflight >= gen || (!force && inflight >= 0)) return false;
      if (force) return (_itemCacheGen[s] ?? 0) < gen;
      return !_itemBySlug.containsKey(s);
    }).toList();
    if (need.isEmpty) return;
    for (final s in need) {
      _inflightSlugGen[s] = gen;
    }
    try {
      // 后端 /compare 单次最多 6 个 slug，按批拉取最省请求数
      for (var i = 0; i < need.length; i += 6) {
        final chunk = need.sublist(i, (i + 6).clamp(0, need.length));
        try {
          final fetched = await api.compareBySlugs(chunk);
          cacheItems(fetched, notify: false, gen: gen);
        } catch (_) {
          for (final s in chunk) {
            try {
              final one = await api.getItemBySlug(s);
              if (one != null) cacheItem(one, notify: false, gen: gen);
            } catch (_) {}
          }
        }
      }
      notifyListeners();
    } finally {
      for (final s in need) {
        if (_inflightSlugGen[s] == gen) {
          _inflightSlugGen.remove(s);
        }
      }
    }
  }

  String categoryLabel(String key) {
    for (final g in categoryGroupScopes) {
      if (g.key == key) return g.label;
    }
    for (final c in categories) {
      if (c.key == key) return c.label;
    }
    return categoryLabelFallback(key);
  }

  int categoryStatCount(String key) {
    if (key.isEmpty) return stats.totalItems;
    final keys = expandCategoryKeys(key);
    if (keys.length > 1) {
      var sum = 0;
      for (final k in keys) {
        sum += stats.byCategory[k] ?? 0;
      }
      return sum;
    }
    return stats.byCategory[key] ?? 0;
  }

  List<EffectiveHardwareItem> byCategory(String category) {
    if (category.isEmpty) return allItems;
    final keys = expandCategoryKeys(category);
    final matched = allItems.where((i) => keys.contains(i.category)).toList();
    matched.sort((a, b) => b.tierScore.compareTo(a.tierScore));
    return matched;
  }

  List<EffectiveHardwareItem> get computeDevices {
    final matched = allItems.where((i) => isComputeCategory(i.category)).toList();
    matched.sort((a, b) => b.tierScore.compareTo(a.tierScore));
    return matched;
  }

  int get moddedCount => stats.moddedItems > 0
      ? stats.moddedItems
      : allItems.where((i) => i.isModded).length;

  int get totalCatalogItems => stats.totalItems > 0 ? stats.totalItems : allItems.length;

  bool isCompared(String slug) => compareSlugs.contains(slug);

  bool toggleCompare(EffectiveHardwareItem item) {
    cacheItem(item, notify: false);
    final idx = compareSlugs.indexOf(item.slug);
    if (idx >= 0) {
      compareSlugs.removeAt(idx);
      notifyListeners();
      return false;
    }
    if (compareSlugs.length >= 4) {
      return false;
    }
    compareSlugs.add(item.slug);
    notifyListeners();
    return true;
  }

  void addCompareItem(EffectiveHardwareItem item) {
    cacheItem(item, notify: false);
    addCompareSlug(item.slug);
  }

  void addCompareSlug(String slug) {
    if (slug.isEmpty || compareSlugs.contains(slug) || compareSlugs.length >= 4) return;
    compareSlugs.add(slug);
    notifyListeners();
    if (!_itemBySlug.containsKey(slug)) {
      ensureSlugsLoaded([slug]);
    }
  }

  void clearCompare() {
    compareSlugs.clear();
    notifyListeners();
  }

  List<EffectiveHardwareItem> get compareItems =>
      compareSlugs.map((s) => _itemBySlug[s]).whereType<EffectiveHardwareItem>().toList();

  void sendToAiLab(EffectiveHardwareItem item) {
    cacheItem(item, notify: false);
    pendingAiDeviceSlug = item.slug;
    linkRevision++;
    notifyListeners();
    onNavigateFeature?.call('ai_lab');
  }

  void sendToPcBuilder(EffectiveHardwareItem item) {
    cacheItem(item, notify: false);
    pendingPcBuilderPart = _itemBySlug[item.slug] ?? item;
    linkRevision++;
    notifyListeners();
    onNavigateFeature?.call('pc_builder');
  }

  void navigateTo(String featureId) {
    onNavigateFeature?.call(featureId);
  }
}

class TeraxStateScope extends InheritedNotifier<TeraxAppState> {
  const TeraxStateScope({
    super.key,
    required TeraxAppState state,
    required super.child,
  }) : super(notifier: state);

  static TeraxAppState read(BuildContext context) {
    final scope = context.getInheritedWidgetOfExactType<TeraxStateScope>();
    assert(scope != null, 'TeraxStateScope not found in widget tree');
    return scope!.notifier!;
  }

  static TeraxAppState of(BuildContext context) {
    final scope = context.dependOnInheritedWidgetOfExactType<TeraxStateScope>();
    assert(scope != null, 'TeraxStateScope not found in widget tree');
    return scope!.notifier!;
  }
}
