import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:terax_core/terax_core.dart';
import 'package:feature_catalog/feature_catalog.dart';
import 'package:feature_compare/feature_compare.dart';
import 'package:feature_ai_lab/feature_ai_lab.dart';
import 'package:feature_gaming/feature_gaming.dart';
import 'package:feature_pc_builder/feature_pc_builder.dart';
import 'package:feature_verify_kit/feature_verify_kit.dart';

const _apiBase = String.fromEnvironment('TERAX_API_BASE', defaultValue: 'http://127.0.0.1:9811/api/terax');

/// 极薄装配外壳：增删 1 行 Feature 即可完整插拔该垂直业务域
final List<TeraxFeature> _features = const [
  CatalogFeature(),
  CompareFeature(),
  AiLabFeature(),
  GamingFeature(),
  PcBuilderFeature(),
  VerifyKitFeature(),
];

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final themeStorage = await SharedPreferencesThemeStorage.open();
  final platformBrightness = WidgetsBinding.instance.platformDispatcher.platformBrightness;
  final themeCtrl = TeraxThemeController(
    storage: themeStorage,
    platformBrightness: platformBrightness,
  );
  runApp(
    TeraxApp(
      api: TeraxApiClient(baseUrl: _apiBase),
      themeController: themeCtrl,
    ),
  );
}

class TeraxApp extends StatefulWidget {
  const TeraxApp({
    super.key,
    required this.api,
    this.themeController,
    this.themeStorage,
  });
  final TeraxApiClient api;
  final TeraxThemeController? themeController;
  final TeraxThemeStorage? themeStorage;

  @override
  State<TeraxApp> createState() => _TeraxAppState();
}

class _TeraxAppState extends State<TeraxApp> with WidgetsBindingObserver {
  late final TeraxThemeController _themeCtrl;
  late final bool _ownsThemeCtrl;
  late final TeraxAppState _appState;
  int _activeIndex = 0;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _ownsThemeCtrl = widget.themeController == null;
    _themeCtrl = widget.themeController ??
        TeraxThemeController(
          storage: widget.themeStorage,
          platformBrightness: WidgetsBinding.instance.platformDispatcher.platformBrightness,
        );
    _appState = TeraxAppState(
      api: widget.api,
      onNavigateFeature: _switchFeatureById,
    );
    _appState.bootstrap();
  }

  @override
  void didChangePlatformBrightness() {
    _themeCtrl.setPlatformBrightness(
      WidgetsBinding.instance.platformDispatcher.platformBrightness,
    );
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    if (_ownsThemeCtrl) {
      _themeCtrl.dispose();
    }
    _appState.dispose();
    super.dispose();
  }

  void _switchFeatureById(String featureId) {
    final idx = _features.indexWhere((f) => f.id == featureId);
    if (idx >= 0 && mounted) {
      setState(() => _activeIndex = idx);
    }
  }

  @override
  Widget build(BuildContext context) {
    return TeraxThemeScope(
      controller: _themeCtrl,
      child: TeraxStateScope(
        state: _appState,
        child: ListenableBuilder(
          listenable: _themeCtrl,
          builder: (context, _) {
            final p = _themeCtrl.palette;
            SystemChrome.setSystemUIOverlayStyle(
              SystemUiOverlayStyle(
                statusBarColor: Colors.transparent,
                statusBarIconBrightness: p.dark ? Brightness.light : Brightness.dark,
                systemNavigationBarColor: p.rail,
                systemNavigationBarIconBrightness: p.dark ? Brightness.light : Brightness.dark,
              ),
            );
            return MaterialApp(
              title: 'TeraX',
              debugShowCheckedModeBanner: false,
              theme: _themeCtrl.buildThemeData(),
              builder: (ctx, child) {
                final mq = MediaQuery.of(ctx);
                return MediaQuery(
                  data: mq.copyWith(
                    textScaler: TextScaler.linear(_themeCtrl.fontScale),
                    boldText: _themeCtrl.boldText,
                  ),
                  child: child ?? const SizedBox.shrink(),
                );
              },
              home: _TeraxShell(
                api: widget.api,
                index: _activeIndex,
                onSelect: (i) => setState(() => _activeIndex = i),
              ),
            );
          },
        ),
      ),
    );
  }
}

class _TeraxShell extends StatelessWidget {
  const _TeraxShell({
    required this.api,
    required this.index,
    required this.onSelect,
  });

  final TeraxApiClient api;
  final int index;
  final ValueChanged<int> onSelect;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final wide = MediaQuery.sizeOf(context).width >= 760;

    final body = IndexedStack(
      index: index,
      children: _features.map((f) => f.buildPage(context, api)).toList(),
    );

    if (wide) {
      // 平板 / Windows 桌面横屏：自动呈现左侧深邃工作台导航栏
      return Scaffold(
        backgroundColor: p.canvas,
        body: Row(
          children: [
            Container(
              width: 196,
              decoration: BoxDecoration(
                color: p.rail,
                border: Border(right: BorderSide(color: p.divider, width: 1)),
              ),
              child: SafeArea(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 14, 14, 12),
                      child: Row(
                        children: [
                          const TxBrandLogo(size: 32),
                          const SizedBox(width: 9),
                          Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text('TERAX', style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w900, color: p.text, letterSpacing: 0.8)),
                              Text('HARDWARE GRAPH', style: TextStyle(fontSize: 9, color: p.textMuted, letterSpacing: 0.6)),
                            ],
                          ),
                        ],
                      ),
                    ),
                    Divider(height: 1, color: p.divider),
                    const SizedBox(height: 8),
                    Expanded(
                      child: ListView.builder(
                        padding: const EdgeInsets.symmetric(horizontal: 10),
                        itemCount: _features.length,
                        itemBuilder: (_, i) {
                          final f = _features[i];
                          final active = i == index;
                          return Padding(
                            padding: const EdgeInsets.only(bottom: 4),
                            child: Material(
                              color: active ? p.accentSoft : Colors.transparent,
                              borderRadius: BorderRadius.circular(10),
                              child: InkWell(
                                onTap: () => onSelect(i),
                                borderRadius: BorderRadius.circular(10),
                                child: Container(
                                  padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 10),
                                  decoration: BoxDecoration(
                                    borderRadius: BorderRadius.circular(10),
                                    border: Border.all(
                                      color: active ? p.accentBorder : Colors.transparent,
                                      width: 1,
                                    ),
                                  ),
                                  child: Row(
                                    children: [
                                      Icon(f.icon, size: 18, color: active ? p.accent : p.textSecondary),
                                      const SizedBox(width: 10),
                                      Expanded(
                                        child: Text(
                                          f.title,
                                          style: TextStyle(
                                            fontSize: 13,
                                            fontWeight: active ? FontWeight.w700 : FontWeight.w500,
                                            color: active ? p.accent : p.textSecondary,
                                          ),
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                              ),
                            ),
                          );
                        },
                      ),
                    ),
                  ],
                ),
              ),
            ),
            Expanded(child: body),
          ],
        ),
      );
    }

    // 手机端：1px 精描护眼底部导航栏（高亮流光胶囊 + 清晰中文标签）
    return Scaffold(
      backgroundColor: p.canvas,
      body: body,
      bottomNavigationBar: Container(
        decoration: BoxDecoration(
          color: p.rail,
          border: Border(top: BorderSide(color: p.divider, width: 1)),
        ),
        child: SafeArea(
          top: false,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 6),
            child: Row(
              children: List.generate(_features.length, (i) {
                final f = _features[i];
                final active = i == index;
                return Expanded(
                  child: GestureDetector(
                    behavior: HitTestBehavior.opaque,
                    onTap: () => onSelect(i),
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 160),
                      padding: const EdgeInsets.symmetric(vertical: 5, horizontal: 2),
                      decoration: BoxDecoration(
                        color: active ? p.accentSoft : Colors.transparent,
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(
                          color: active ? p.accentBorder : Colors.transparent,
                          width: 0.9,
                        ),
                      ),
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            f.icon,
                            size: 19,
                            color: active ? p.accent : p.textSecondary,
                          ),
                          const SizedBox(height: 2),
                          Text(
                            f.title,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: 10.5,
                              fontWeight: active ? FontWeight.w700 : FontWeight.w600,
                              color: active ? p.accent : p.textSecondary,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                );
              }),
            ),
          ),
        ),
      ),
    );
  }
}
