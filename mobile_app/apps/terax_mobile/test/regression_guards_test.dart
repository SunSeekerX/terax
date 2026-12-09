import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:terax_core/terax_core.dart';
import 'package:terax_drivers/terax_drivers.dart';
import 'package:feature_ai_lab/feature_ai_lab.dart';
import 'package:feature_catalog/feature_catalog.dart';
import 'package:feature_compare/feature_compare.dart';
import 'package:feature_gaming/feature_gaming.dart';
import 'package:feature_pc_builder/feature_pc_builder.dart';
import 'package:feature_verify_kit/feature_verify_kit.dart';

typedef _Handler = Future<http.StreamedResponse> Function(http.BaseRequest req);

class _ScriptedHttpClient extends http.BaseClient {
  _ScriptedHttpClient(this.handler);
  final _Handler handler;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) => handler(request);
}

http.StreamedResponse _jsonResp(Map<String, dynamic> payload, {int status = 200}) {
  final bytes = utf8.encode(jsonEncode(payload));
  return http.StreamedResponse(
    Stream<List<int>>.value(bytes),
    status,
    headers: const {'content-type': 'application/json; charset=utf-8'},
  );
}

Map<String, dynamic> _makeItem(
  String slug,
  String name, {
  String category = 'desktop_gpu',
  double tierScore = 300,
  Map<String, dynamic> specs = const {},
}) =>
    {
      'slug': slug,
      'category': category,
      'kind': 'base',
      'brand': 'TestBrand',
      'displayName': name,
      'architecture': 'TestArch',
      'tierScore': tierScore,
      'tdpWatts': 250,
      'refStreetCny': 4999,
      'isModded': false,
      'specs': specs,
    };

Widget _wrapFeature({
  required TeraxAppState appState,
  required TeraxThemeController themeCtrl,
  required Widget Function(BuildContext ctx) builder,
}) {
  return TeraxThemeScope(
    controller: themeCtrl,
    child: TeraxStateScope(
      state: appState,
      child: MaterialApp(
        theme: themeCtrl.buildThemeData(),
        home: Builder(builder: builder),
      ),
    ),
  );
}

void main() {
  test('#7 & #9(recheck) All 60 palettes satisfy >=4.5:1 across all surfaces, selected cards, pills & button gradients', () {
    for (final preset in teraxThemePresets) {
      for (final dark in [true, false]) {
        for (final contrast in TeraxContrastLevel.values) {
          final p = TeraxPalette.forPreset(preset.id, dark, contrast: contrast);
          final surfaces = [p.canvas, p.rail, p.card, p.cardSelected, p.surfaceSub, p.input];
          final mid = Color.lerp(p.accentButtonStart, p.accentButtonEnd, 0.5)!;
          for (final stop in [p.accentButtonStart, mid, p.accentButtonEnd]) {
            expect(
              TeraxPalette.contrastRatio(p.onAccentButton, stop),
              greaterThanOrEqualTo(4.5),
              reason: '${preset.id} dark=$dark contrast=$contrast button stop failed >=4.5:1',
            );
          }
          for (final bg in surfaces) {
            expect(TeraxPalette.contrastRatio(p.text, bg), greaterThanOrEqualTo(4.5),
                reason: '${preset.id} dark=$dark contrast=$contrast text failed on surface');
            expect(TeraxPalette.contrastRatio(p.textSecondary, bg), greaterThanOrEqualTo(4.5),
                reason: '${preset.id} dark=$dark contrast=$contrast textSecondary failed on surface');
            expect(TeraxPalette.contrastRatio(p.textMuted, bg), greaterThanOrEqualTo(4.5),
                reason: '${preset.id} dark=$dark contrast=$contrast textMuted failed on surface');
          }
          for (final tone in TxTone.values) {
            final fg = p.toneColor(tone);
            final bgOverlay = p.toneBg(tone);
            for (final s in surfaces) {
              final blended = Color.alphaBlend(bgOverlay, s);
              expect(
                TeraxPalette.contrastRatio(fg, blended),
                greaterThanOrEqualTo(4.5),
                reason: '${preset.id} dark=$dark contrast=$contrast tone=$tone over surface pill failed >=4.5:1',
              );
            }
          }
        }
      }
    }
  });

  testWidgets('#8 Appearance settings accurately surfaces save failure and memory-only fallback', (tester) async {
    final failingStore = MemoryThemeStorage(isPersistent: true, failWrites: true);
    final ctrl = TeraxThemeController(storage: failingStore);
    ctrl.setMode(TeraxAppearanceMode.light);
    final ok = await ctrl.lastSaveFuture;
    expect(ok, isFalse);
    expect(ctrl.persistStatus, TeraxPersistStatus.failed);

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((_) async => _jsonResp({'code': 200, 'data': {}})),
    );
    final appState = TeraxAppState(api: api);
    await tester.pumpWidget(
      _wrapFeature(
        appState: appState,
        themeCtrl: ctrl,
        builder: (ctx) => Scaffold(
          body: ElevatedButton(
            onPressed: () => showTxThemeSheet(ctx),
            child: const Text('OPEN_SHEET'),
          ),
        ),
      ),
    );
    await tester.tap(find.text('OPEN_SHEET'));
    await tester.pumpAndSettle();
    expect(find.textContaining('配置保存失败'), findsOneWidget);
    expect(find.textContaining('已自动保存到本机'), findsNothing);

    // Retry succeeds once storage write recovers
    failingStore.failWrites = false;
    await tester.drag(find.byType(ListView).last, const Offset(0, -1400));
    await tester.pumpAndSettle();
    await tester.tap(find.text('重试保存'));
    await tester.pumpAndSettle();
    expect(ctrl.persistStatus, TeraxPersistStatus.saved);

    // Fallback non-persistent memory storage must report memoryOnly, never saved
    final memCtrl = TeraxThemeController(storage: MemoryThemeStorage(isPersistent: false));
    expect(memCtrl.persistStatus, TeraxPersistStatus.memoryOnly);
  });

  test('#9 Wrong-type value in SharedPreferences does not crash startup before runApp', () async {
    SharedPreferences.setMockInitialValues({SharedPreferencesThemeStorage.storageKey: 12345});
    final store = await SharedPreferencesThemeStorage.open();
    expect(store.load(), isNull);
    final ctrl = TeraxThemeController(storage: store);
    expect(ctrl.presetId, 'default');
    expect(ctrl.dark, isTrue);
  });

  testWidgets('#10 & #11 Catalog resets _loadingMore across filter refresh and clears stale items on new-query error', (tester) async {
    final stalePage2Gate = Completer<void>();
    var page2Calls = 0;

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        final p = req.url.path;
        final q = req.url.queryParameters;
        final kw = q['keyword'] ?? '';
        final cat = q['category'] ?? '';
        if (p.endsWith('/facets')) {
          if (kw == 'boom') return _jsonResp({'code': 500, 'msg': 'search boom'}, status: 500);
          return _jsonResp({'code': 200, 'data': {'total': 32, 'moddedTotal': 0, 'categories': []}});
        }
        if (p.endsWith('/items')) {
          if (kw == 'boom') return _jsonResp({'code': 500, 'msg': 'search boom'}, status: 500);
          final page = int.tryParse(q['page'] ?? '1') ?? 1;
          if (page == 2) {
            page2Calls++;
            if (page2Calls == 1) {
              await stalePage2Gate.future;
            }
            return _jsonResp({
              'code': 200,
              'data': {
                'total': 32,
                'page': 2,
                'pageSize': 30,
                'list': [_makeItem('p2_item_$cat', 'Loaded Page2 Item $cat')],
              },
            });
          }
          return _jsonResp({
            'code': 200,
            'data': {
              'total': 32,
              'page': 1,
              'pageSize': 30,
              'list': List.generate(30, (i) => _makeItem('p1_${cat}_$i', 'Initial Card $cat #$i')),
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {}});
      }),
    );

    final appState = TeraxAppState(api: api);
    final themeCtrl = TeraxThemeController();
    await tester.pumpWidget(
      _wrapFeature(
        appState: appState,
        themeCtrl: themeCtrl,
        builder: (ctx) => const CatalogFeature().buildPage(ctx, api),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Initial Card  #0'), findsOneWidget);

    // #10: scroll to bottom to trigger page 2 (in-flight), switch filter while page 2 is pending, then resolve stale page 2
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -10000));
    await tester.pump();
    expect(page2Calls, 1);

    // Switch scope to '全部显卡' while stale page 2 is still pending -> resets _loadingMore
    await tester.drag(find.byType(CustomScrollView), const Offset(0, 10000));
    await tester.pump();
    await tester.tap(find.textContaining('全部显卡'));
    await tester.pumpAndSettle();

    // Release stale page 2 now (must be ignored and must not re-lock pagination)
    stalePage2Gate.complete();
    await tester.pumpAndSettle();

    // Now paginate on the new filter — page 2 must load cleanly!
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -10000));
    await tester.pumpAndSettle();
    expect(page2Calls, 2);
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -800));
    await tester.pumpAndSettle();
    expect(find.textContaining('Loaded Page2 Item gpu'), findsOneWidget);

    // #11: entering a new keyword whose request fails must clear stale results and show explicit error
    await tester.drag(find.byType(CustomScrollView), const Offset(0, 10000));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'boom');
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpAndSettle();
    expect(find.text('连接 TeraX 后端失败'), findsOneWidget);
    expect(find.text('Initial Card gpu #0'), findsNothing);
  });

  testWidgets('#12 & #11(recheck) Out-of-order responses on Ladder & AI Lab genuinely suspend and never overwrite newer selections', (tester) async {
    final slowGpuLadder = Completer<http.StreamedResponse>();
    final slowAi2Card = Completer<http.StreamedResponse>();
    var slowGpuTriggered = false;
    var slowAi2CardTriggered = false;

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        final p = req.url.path;
        if (p.endsWith('/leaderboard')) {
          final cat = req.url.queryParameters['category'] ?? '';
          if (cat == 'desktop_gpu') {
            slowGpuTriggered = true;
            return slowGpuLadder.future;
          }
          return _jsonResp({
            'code': 200,
            'data': {
              'total': 1,
              'list': [
                {'rank': 1, 'metricValue': 260, 'metricKey': 'tier_score', 'item': _makeItem('cpu_9800', 'Ryzen 9800X3D Fresh CPU', category: 'desktop_cpu')},
              ],
            },
          });
        }
        if (p.endsWith('/ai/models')) {
          return _jsonResp({
            'code': 200,
            'data': {
              'list': [
                {'slug': 'qwen3_32b', 'name': 'Qwen3-32B', 'paramsBillions': 32.8, 'taskType': 'llm', 'architecture': 'Dense'},
              ],
            },
          });
        }
        if (p.endsWith('/ai/llm/estimate')) {
          final body = jsonDecode((req as http.Request).body) as Map<String, dynamic>;
          final devices = body['devices'] as List;
          final count = (devices.first as Map)['count'];
          if (count == 2) {
            slowAi2CardTriggered = true;
            return slowAi2Card.future;
          }
          return _jsonResp({
            'code': 200,
            'data': {
              'modelName': 'Qwen3-32B',
              'fitStatus': 'ok',
              'requiredVramGb': 24.6,
              'totalVramGb': 66.0,
              'estTokPerSecLow': 45,
              'estTokPerSecHigh': 55,
              'totalTdpWatts': 750,
              'elecCostPerHourCny': 0.5,
              'advice': ['3-card fresh result'],
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {}});
      }),
    );

    final appState = TeraxAppState(api: api);
    final themeCtrl = TeraxThemeController();

    // Part A: Compare Ladder switches to desktop_cpu while desktop_gpu is genuinely pending
    await tester.pumpWidget(
      _wrapFeature(appState: appState, themeCtrl: themeCtrl, builder: (ctx) => const CompareFeature().buildPage(ctx, api)),
    );
    await tester.pump();
    expect(slowGpuTriggered, isTrue, reason: 'Slow GPU leaderboard request must actually be in-flight');
    await tester.tap(find.text('桌面 CPU'));
    await tester.pumpAndSettle();
    expect(find.text('Ryzen 9800X3D Fresh CPU'), findsOneWidget);

    slowGpuLadder.complete(_jsonResp({
      'code': 200,
      'data': {
        'total': 1,
        'list': [
          {'rank': 1, 'metricValue': 450, 'metricKey': 'tier_score', 'item': _makeItem('stale_gpu', 'Stale GPU Overwrite')},
        ],
      },
    }));
    await tester.pumpAndSettle();
    expect(find.text('Ryzen 9800X3D Fresh CPU'), findsOneWidget);
    expect(find.text('Stale GPU Overwrite'), findsNothing);

    // Part B: AI Lab increases card count from 2 -> 3 while 2-card estimate is genuinely pending
    await tester.pumpWidget(
      _wrapFeature(appState: appState, themeCtrl: themeCtrl, builder: (ctx) => const AiLabFeature().buildPage(ctx, api)),
    );
    await tester.pump();
    await tester.pump();
    expect(slowAi2CardTriggered, isTrue, reason: 'Slow 2-card AI estimate must actually be in-flight before count change');
    await tester.tap(find.byIcon(Icons.add_rounded));
    await tester.pumpAndSettle();
    expect(find.textContaining('3-card fresh result'), findsOneWidget);

    slowAi2Card.complete(_jsonResp({
      'code': 200,
      'data': {
        'modelName': 'Qwen3-32B',
        'fitStatus': 'ok',
        'requiredVramGb': 24.6,
        'totalVramGb': 44.0,
        'estTokPerSecLow': 20,
        'estTokPerSecHigh': 25,
        'totalTdpWatts': 500,
        'elecCostPerHourCny': 0.3,
        'advice': ['2-card STALE result'],
      },
    }));
    await tester.pumpAndSettle();
    expect(find.textContaining('3-card fresh result'), findsOneWidget);
    expect(find.textContaining('2-card STALE result'), findsNothing);
  });

  test('#13 AppState bootstrap generation guard prevents slow initial bootstrap from clobbering newer refresh', () async {
    final slowFirstStats = Completer<http.StreamedResponse>();
    var statsCalls = 0;

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        final p = req.url.path;
        if (p.endsWith('/stats')) {
          statsCalls++;
          if (statsCalls == 1) return slowFirstStats.future;
          return _jsonResp({'code': 200, 'data': {'totalItems': 39999, 'moddedItems': 200, 'categoryCount': 18, 'byCategory': {}}});
        }
        if (p.endsWith('/categories')) return _jsonResp({'code': 200, 'data': []});
        return _jsonResp({'code': 200, 'data': {'list': [], 'items': []}});
      }),
    );

    final state = TeraxAppState(api: api);
    final first = state.bootstrap();
    final second = state.bootstrap(force: true);
    await second;
    expect(state.stats.totalItems, 39999);
    expect(state.loading, isFalse);

    // Slow initial request resolves later with stale total=100 -> must NOT overwrite 39999!
    slowFirstStats.complete(_jsonResp({'code': 200, 'data': {'totalItems': 100, 'moddedItems': 1, 'categoryCount': 3, 'byCategory': {}}}));
    await first;
    expect(state.stats.totalItems, 39999);
  });

  testWidgets('#14 & #15 Hardware Search Picker cancels debounce on clear and paginates past 40 items', (tester) async {
    final queriedKeywords = <String>[];
    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        if (req.url.path.endsWith('/items')) {
          final kw = req.url.queryParameters['keyword'] ?? '';
          final page = int.tryParse(req.url.queryParameters['page'] ?? '1') ?? 1;
          queriedKeywords.add('$kw#$page');
          if (kw.isNotEmpty) {
            return _jsonResp({
              'code': 200,
              'data': {
                'total': 1,
                'page': 1,
                'pageSize': 40,
                'list': [_makeItem('kw_$kw', 'Keyword Match $kw')],
              },
            });
          }
          if (page == 1) {
            return _jsonResp({
              'code': 200,
              'data': {
                'total': 41,
                'page': 1,
                'pageSize': 40,
                'list': List.generate(40, (i) => _makeItem('item_$i', 'GPU Item #${i + 1}')),
              },
            });
          }
          return _jsonResp({
            'code': 200,
            'data': {
              'total': 41,
              'page': 2,
              'pageSize': 40,
              'list': [_makeItem('item_40', 'GPU Item #41')],
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {}});
      }),
    );

    final appState = TeraxAppState(api: api);
    final themeCtrl = TeraxThemeController();
    await tester.pumpWidget(
      _wrapFeature(
        appState: appState,
        themeCtrl: themeCtrl,
        builder: (ctx) => Scaffold(
          body: ElevatedButton(
            onPressed: () => showTxHardwareSearchSheet(
              context: ctx,
              title: '选择显卡',
              api: api,
              category: 'gpu',
              initialItems: const [],
            ),
            child: const Text('OPEN_PICKER'),
          ),
        ),
      ),
    );
    await tester.tap(find.text('OPEN_PICKER'));
    await tester.pumpAndSettle();

    // #14: type 'v100', immediately clear before 240ms debounce fires -> 'v100' must NEVER fire later!
    await tester.enterText(find.byType(TextField), 'v100');
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(find.byIcon(Icons.close_rounded).last);
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpAndSettle();
    expect(queriedKeywords.any((k) => k.startsWith('v100#')), isFalse);
    expect(find.text('GPU Item #1'), findsOneWidget);

    // #15: scroll down to bottom of 40 items -> page 2 loads and shows GPU Item #41!
    await tester.drag(find.byType(ListView).last, const Offset(0, -10000));
    await tester.pumpAndSettle();
    expect(queriedKeywords.contains('#2'), isTrue);
    expect(find.text('GPU Item #41'), findsOneWidget);
  });

  testWidgets('#16 Compare diff-only keeps 3.33 vs 3.3 GHz difference and preserves precision', (tester) async {
    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((_) async => _jsonResp({'code': 200, 'data': {'total': 0, 'list': []}})),
    );
    final appState = TeraxAppState(api: api);
    appState.clearCompare();
    appState.addCompareItem(EffectiveHardwareItem.fromJson(_makeItem('cpu_a', 'CPU Alpha', category: 'desktop_cpu', specs: {'boost_clock_ghz': 3.33})));
    appState.addCompareItem(EffectiveHardwareItem.fromJson(_makeItem('cpu_b', 'CPU Beta', category: 'desktop_cpu', specs: {'boost_clock_ghz': 3.3})));

    await tester.pumpWidget(
      _wrapFeature(
        appState: appState,
        themeCtrl: TeraxThemeController(),
        builder: (ctx) => const CompareFeature().buildPage(ctx, api),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.textContaining('横向对比台'));
    await tester.pumpAndSettle();

    // Enable "仅看差异"
    await tester.tap(find.text('仅看差异'));
    await tester.pumpAndSettle();
    expect(find.text('最高加速频率'), findsOneWidget);
    expect(find.text('3.33 GHz'), findsOneWidget);
    expect(find.text('3.3 GHz'), findsOneWidget);
  });

  testWidgets('#17 Verify Kit shows unknown SN risk as neutral unknown, never green low-risk', (tester) async {
    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        if (req.url.path.endsWith('/verify/sn-decode')) {
          return _jsonResp({
            'code': 200,
            'data': {
              'matched': true,
              'brand': 'ASUS',
              'manufactureLabel': '未知批次',
              'miningEraRisk': 'unknown',
              'miningEraSummary': '无法确认是否处于矿潮期',
              'estWarrantyUntil': '',
              'personalRma': false,
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {'list': []}});
      }),
    );

    await tester.pumpWidget(
      _wrapFeature(
        appState: TeraxAppState(api: api),
        themeCtrl: TeraxThemeController(),
        builder: (ctx) => const VerifyKitFeature().buildPage(ctx, api),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('矿潮风险未知'), findsOneWidget);
    expect(find.text('非矿潮低风险'), findsNothing);
  });

  testWidgets('#18 Numeric strings in specs ("24", "1600") render without TypeError across AI Lab, PC Builder & Drivers', (tester) async {
    final strGpu = EffectiveHardwareItem.fromJson(_makeItem(
      'rtx_2080ti_22g_blower_mod',
      'String Spec GPU',
      category: 'desktop_gpu',
      specs: {'vram_gb': '24', 'memory_bandwidth_gbs': '1008', 'fp16_tflops': '165.2'},
    ));
    final strPsu = EffectiveHardwareItem.fromJson(_makeItem(
      'superflower_leadex_1600w_atx31',
      'String Spec PSU',
      category: 'psu',
      specs: {'rated_watts': '1600'},
    ));
    expect(CategoryViewRegistry.summarize(strGpu), contains('24GB'));
    expect(CategoryViewRegistry.summarize(strPsu), contains('1600W'));

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        if (req.url.path.endsWith('/ai/models')) return _jsonResp({'code': 200, 'data': {'list': []}});
        if (req.url.path.endsWith('/ai/llm/estimate')) return _jsonResp({'code': 200, 'data': {'modelName': 'M', 'fitStatus': 'ok'}});
        if (req.url.path.endsWith('/pc-builder/check')) {
          return _jsonResp({'code': 200, 'data': {'status': 'ok', 'continuousWatts': 600, 'transientPeakWatts': 900, 'totalPriceCny': 10000, 'issues': []}});
        }
        return _jsonResp({'code': 200, 'data': {'items': [], 'list': []}});
      }),
    );
    final appState = TeraxAppState(api: api);
    appState.cacheItems([strGpu, strPsu], notify: false);

    await tester.pumpWidget(
      _wrapFeature(appState: appState, themeCtrl: TeraxThemeController(), builder: (ctx) => const AiLabFeature().buildPage(ctx, api)),
    );
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.text('总显存 48GB'), findsOneWidget);

    await tester.pumpWidget(
      _wrapFeature(appState: appState, themeCtrl: TeraxThemeController(), builder: (ctx) => const PcBuilderFeature().buildPage(ctx, api)),
    );
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('#19 Disposing AI Lab & Gaming pages before failing init completes never triggers setState after dispose', (tester) async {
    final aiModelsGate = Completer<http.StreamedResponse>();
    final gamesGate = Completer<http.StreamedResponse>();

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) {
        if (req.url.path.endsWith('/ai/models')) return aiModelsGate.future;
        if (req.url.path.endsWith('/gaming/games')) return gamesGate.future;
        return Future.value(_jsonResp({'code': 200, 'data': {}}));
      }),
    );
    final appState = TeraxAppState(api: api);
    final themeCtrl = TeraxThemeController();

    await tester.pumpWidget(
      _wrapFeature(appState: appState, themeCtrl: themeCtrl, builder: (ctx) => const AiLabFeature().buildPage(ctx, api)),
    );
    await tester.pump();
    // Dispose AI Lab BEFORE /ai/models fails
    await tester.pumpWidget(const SizedBox.shrink());
    aiModelsGate.completeError(StateError('init boom'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);

    await tester.pumpWidget(
      _wrapFeature(appState: appState, themeCtrl: themeCtrl, builder: (ctx) => const GamingFeature().buildPage(ctx, api)),
    );
    await tester.pump();
    // Dispose Gaming BEFORE /gaming/games fails
    await tester.pumpWidget(const SizedBox.shrink());
    gamesGate.completeError(StateError('games init boom'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('#3(recheck) Catalog failed refresh preserves current page cursor and loads page 4 without duplicating page 2', (tester) async {
    final requestedPages = <int>[];
    var failRefreshPage1 = false;

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        final p = req.url.path;
        if (p.endsWith('/facets')) {
          if (failRefreshPage1) return _jsonResp({'code': 500, 'msg': 'refresh boom'}, status: 500);
          return _jsonResp({'code': 200, 'data': {'total': 120, 'moddedTotal': 0, 'categories': []}});
        }
        if (p.endsWith('/items')) {
          final page = int.tryParse(req.url.queryParameters['page'] ?? '1') ?? 1;
          requestedPages.add(page);
          if (page == 1 && failRefreshPage1) {
            return _jsonResp({'code': 500, 'msg': 'refresh boom'}, status: 500);
          }
          final start = (page - 1) * 30;
          return _jsonResp({
            'code': 200,
            'data': {
              'total': 120,
              'page': page,
              'pageSize': 30,
              'list': List.generate(30, (i) => _makeItem('item_${start + i}', 'Hardware #${start + i + 1}')),
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {'byCategory': {}}});
      }),
    );

    await tester.pumpWidget(
      _wrapFeature(appState: TeraxAppState(api: api), themeCtrl: TeraxThemeController(), builder: (ctx) => const CatalogFeature().buildPage(ctx, api)),
    );
    await tester.pumpAndSettle();

    // Load page 2 and page 3 (90/120 items loaded)
    for (var step = 0; step < 2; step++) {
      await tester.drag(find.byType(CustomScrollView), const Offset(0, -15000));
      await tester.pumpAndSettle();
    }
    expect(requestedPages, [1, 2, 3]);

    // Trigger pull-to-refresh at top which FAILS on page 1
    await tester.drag(find.byType(CustomScrollView), const Offset(0, 30000));
    await tester.pumpAndSettle();
    failRefreshPage1 = true;
    await tester.fling(find.byType(CustomScrollView), const Offset(0, 500), 1000);
    await tester.pumpAndSettle();
    expect(find.textContaining('刷新失败'), findsOneWidget);

    // Next pagination MUST request page 4 (NOT duplicate page 2!)
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -30000));
    await tester.pumpAndSettle();
    expect(requestedPages.last, 4, reason: 'Failed refresh must preserve _page=3 so next page is 4, got $requestedPages');
  });

  testWidgets('#4(recheck) Pinned ladder baseline survives failed refresh without StateError: No element', (tester) async {
    var failNext = false;
    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        if (req.url.path.endsWith('/leaderboard')) {
          if (failNext) return _jsonResp({'code': 500, 'msg': 'ladder fail'}, status: 500);
          return _jsonResp({
            'code': 200,
            'data': {
              'total': 1,
              'list': [
                {'rank': 1, 'metricValue': 450, 'metricKey': 'tier_score', 'item': _makeItem('gpu_5090', 'RTX 5090 Base')},
              ],
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {}});
      }),
    );

    await tester.pumpWidget(
      _wrapFeature(appState: TeraxAppState(api: api), themeCtrl: TeraxThemeController(), builder: (ctx) => const CompareFeature().buildPage(ctx, api)),
    );
    await tester.pumpAndSettle();

    // Pin baseline (#1)
    await tester.tap(find.byIcon(Icons.push_pin_rounded).first);
    await tester.pumpAndSettle();

    // Switch category while API fails -> must show error text with ZERO StateError crash!
    failNext = true;
    await tester.tap(find.text('桌面 CPU'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.textContaining('天梯加载失败'), findsOneWidget);
  });

  test('#5(recheck) Stale bootstrap ensureSlugsLoaded (/compare) cannot overwrite fresher cached item', () async {
    final slowOldCompare = Completer<http.StreamedResponse>();
    var compareCalls = 0;
    var statsCalls = 0;

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        final p = req.url.path;
        if (p.endsWith('/stats')) {
          statsCalls++;
          return _jsonResp({'code': 200, 'data': {'totalItems': statsCalls * 1000, 'moddedItems': 10, 'categoryCount': 18, 'byCategory': {}}});
        }
        if (p.endsWith('/categories')) return _jsonResp({'code': 200, 'data': []});
        if (p.endsWith('/compare')) {
          compareCalls++;
          if (compareCalls == 1) return slowOldCompare.future;
          return _jsonResp({
            'code': 200,
            'data': {
              'items': [
                {'item': _makeItem('rtx_4090_48g_blower_mod', 'Fresh 4090 Mod')},
              ],
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {'list': []}});
      }),
    );

    final state = TeraxAppState(api: api);
    final first = state.bootstrap();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(compareCalls, 1, reason: 'First bootstrap must have entered /compare');

    await state.bootstrap(force: true);
    expect(state.itemBySlug('rtx_4090_48g_blower_mod')?.displayName, 'Fresh 4090 Mod');

    slowOldCompare.complete(_jsonResp({
      'code': 200,
      'data': {
        'items': [
          {'item': _makeItem('rtx_4090_48g_blower_mod', 'Old Stale 4090')},
        ],
      },
    }));
    await first;
    expect(state.itemBySlug('rtx_4090_48g_blower_mod')?.displayName, 'Fresh 4090 Mod');
  });

  testWidgets('#6(recheck) Editing brand or SN in Verify Kit invalidates in-flight decode result', (tester) async {
    final slowAsusDecode = Completer<http.StreamedResponse>();
    var slowAsusTriggered = false;

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        final p = req.url.path;
        if (p.endsWith('/verify/sn-rules')) {
          return _jsonResp({
            'code': 200,
            'data': {
              'list': [
                {'brand': 'ASUS', 'ruleName': '华硕', 'exampleSn': 'M5YVCM012345678', 'warrantyYears': 3, 'personalRma': true},
                {'brand': 'MSI', 'ruleName': '微星', 'exampleSn': '602-V510-01SB2406001234', 'warrantyYears': 3, 'personalRma': true},
              ],
            },
          });
        }
        if (p.endsWith('/verify/sn-decode')) {
          final body = jsonDecode((req as http.Request).body) as Map<String, dynamic>;
          if (body['brand'] == 'ASUS') {
            slowAsusTriggered = true;
            return slowAsusDecode.future;
          }
        }
        return _jsonResp({'code': 200, 'data': {'list': []}});
      }),
    );

    await tester.pumpWidget(
      _wrapFeature(appState: TeraxAppState(api: api), themeCtrl: TeraxThemeController(), builder: (ctx) => const VerifyKitFeature().buildPage(ctx, api)),
    );
    await tester.pump();
    await tester.pump();
    expect(slowAsusTriggered, isTrue);

    await tester.tap(find.text('MSI'));
    await tester.pump();

    slowAsusDecode.complete(_jsonResp({
      'code': 200,
      'data': {
        'matched': true,
        'brand': 'ASUS',
        'manufactureLabel': '2021-05',
        'miningEraRisk': 'high',
        'miningEraSummary': 'STALE ASUS REPORT',
        'estWarrantyUntil': '2024-05',
        'personalRma': true,
      },
    }));
    await tester.pumpAndSettle();
    expect(find.textContaining('STALE ASUS REPORT'), findsNothing);
  });

  testWidgets('#7 & #8(recheck) 3-item compare preserves precision for 3.33/3.3/4.0 GHz and 34.13/34.1/100 GB/s bandwidth', (tester) async {
    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((_) async => _jsonResp({'code': 200, 'data': {'total': 0, 'list': []}})),
    );
    final appState = TeraxAppState(api: api);
    appState.clearCompare();
    appState.addCompareItem(EffectiveHardwareItem.fromJson(_makeItem('c1', 'Item 1', specs: {'boost_clock_ghz': 3.33, 'memory_bandwidth_gbs': 34.13})));
    appState.addCompareItem(EffectiveHardwareItem.fromJson(_makeItem('c2', 'Item 2', specs: {'boost_clock_ghz': 3.3, 'memory_bandwidth_gbs': 34.1})));
    appState.addCompareItem(EffectiveHardwareItem.fromJson(_makeItem('c3', 'Item 3', specs: {'boost_clock_ghz': 4.0, 'memory_bandwidth_gbs': 100.0})));

    await tester.pumpWidget(
      _wrapFeature(appState: appState, themeCtrl: TeraxThemeController(), builder: (ctx) => const CompareFeature().buildPage(ctx, api)),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.textContaining('横向对比台'));
    await tester.pumpAndSettle();

    expect(find.text('3.33 GHz'), findsOneWidget);
    expect(find.text('3.3 GHz'), findsOneWidget);
    expect(find.text('4 GHz'), findsOneWidget);
    expect(find.text('34.13 GB/s'), findsOneWidget);
    expect(find.text('34.1 GB/s'), findsOneWidget);
    expect(find.text('100 GB/s'), findsOneWidget);
  });

  testWidgets('#10(recheck) Gaming page surfaces initial games load failure and recovers in-page on retry', (tester) async {
    var gamesShouldFail = true;
    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        final p = req.url.path;
        if (p.endsWith('/gaming/games')) {
          if (gamesShouldFail) return _jsonResp({'code': 500, 'msg': 'games unavailable'}, status: 500);
          return _jsonResp({
            'code': 200,
            'data': {
              'list': [
                {'slug': 'wukong', 'name': '黑神话：悟空', 'platform': 'pc', 'genre': 'ARPG'},
              ],
            },
          });
        }
        if (p.endsWith('/gaming/estimate')) {
          return _jsonResp({
            'code': 200,
            'data': {
              'gameName': '黑神话：悟空',
              'platform': 'pc',
              'resolution': '2160p',
              'estAvgFps': 88,
              'est1PctLowFps': 64,
              'bottleneck': 'gpu_bound',
              'vramOverflow': false,
              'requiredVramGb': 14,
              'availableVramGb': 24,
              'advice': [],
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {'matrix': [], 'workflowAdvice': []}});
      }),
    );

    await tester.pumpWidget(
      _wrapFeature(appState: TeraxAppState(api: api), themeCtrl: TeraxThemeController(), builder: (ctx) => const GamingFeature().buildPage(ctx, api)),
    );
    await tester.pumpAndSettle();

    await tester.drag(find.byType(ListView).first, const Offset(0, -400));
    await tester.pumpAndSettle();
    expect(find.textContaining('游戏列表加载失败'), findsOneWidget);

    gamesShouldFail = false;
    await tester.tap(find.text('开始帧率推演'));
    await tester.pumpAndSettle();
    await tester.drag(find.byType(ListView).first, const Offset(0, -400));
    await tester.pumpAndSettle();
    expect(find.text('黑神话：悟空 · 2160p'), findsOneWidget);
    expect(find.text('88'), findsOneWidget);
    expect(find.text('预估平均帧'), findsOneWidget);
  });

  test('Failed refresh keeps successful pending hydration available', () async {
    final oldResponse = Completer<http.StreamedResponse>();
    final oldStarted = Completer<void>();
    var round = 1;
    var compareCalls = 0;
    final api = TeraxApiClient(baseUrl: 'http://fixture/api/terax', client: _ScriptedHttpClient((req) async {
      if (req.url.path.endsWith('/stats')) {
        return round == 1 ? _jsonResp({'code': 200, 'data': {}}) : _jsonResp({'code': 500}, status: 500);
      }
      if (req.url.path.endsWith('/categories')) return _jsonResp({'code': 200, 'data': []});
      if (req.url.path.endsWith('/compare')) {
        compareCalls++;
        if (compareCalls == 1) { oldStarted.complete(); return oldResponse.future; }
      }
      return _jsonResp({'code': 200, 'data': {'list': [], 'items': []}});
    }));
    final state = TeraxAppState(api: api);
    final first = state.bootstrap();
    await oldStarted.future;
    round = 2;
    await state.bootstrap(force: true);
    expect(state.error, isNotNull);
    oldResponse.complete(_jsonResp({'code': 200, 'data': {'items': [
      {'item': _makeItem('rtx_4090_48g_blower_mod', 'Available Default')},
    ]}}));
    await first;
    expect(compareCalls, 2, reason: 'The interrupted default hydration must finish both batches');
    expect(state.itemBySlug('rtx_4090_48g_blower_mod')?.displayName, 'Available Default');
  });

  testWidgets('Late leaderboard and old selected cards cannot replace fresher cached hardware', (tester) async {
    final old = Completer<http.StreamedResponse>();
    var started = false;
    final api = TeraxApiClient(baseUrl: 'http://fixture/api/terax', client: _ScriptedHttpClient((req) async {
      final path = req.url.path;
      if (path.endsWith('/leaderboard')) { started = true; return old.future; }
      if (path.endsWith('/categories')) return _jsonResp({'code': 200, 'data': []});
      if (path.endsWith('/stats')) return _jsonResp({'code': 200, 'data': {}});
      if (path.endsWith('/items')) return _jsonResp({'code': 200, 'data': {
        'list': req.url.queryParameters['category'] == 'desktop_gpu' ? [_makeItem('gpu_x', 'Fresh')] : [],
      }});
      return _jsonResp({'code': 200, 'data': {'items': []}});
    }));
    final state = TeraxAppState(api: api);
    await tester.pumpWidget(_wrapFeature(appState: state, themeCtrl: TeraxThemeController(),
        builder: (ctx) => const CompareFeature().buildPage(ctx, api)));
    await tester.pump();
    expect(started, isTrue);
    final fresh = state.bootstrap(force: true);
    await tester.pump();
    await fresh;
    expect(state.itemBySlug('gpu_x')?.displayName, 'Fresh');
    old.complete(_jsonResp({'code': 200, 'data': {'total': 1, 'list': [
      {'rank': 1, 'metricValue': 300, 'item': _makeItem('gpu_x', 'Old')},
    ]}}));
    await tester.pumpAndSettle();
    expect(state.itemBySlug('gpu_x')?.displayName, 'Fresh');
    state.addCompareItem(EffectiveHardwareItem.fromJson(_makeItem('gpu_x', 'Old')));
    expect(state.compareItems.where((it) => it.slug == 'gpu_x').single.displayName, 'Fresh');
  });

  testWidgets('Solid Material controls keep contrasting foregrounds including high contrast bold switch', (tester) async {
    for (final preset in teraxThemePresets) {
      for (final dark in [true, false]) {
        for (final contrast in TeraxContrastLevel.values) {
          final ctrl = TeraxThemeController(presetId: preset.id, dark: dark, contrast: contrast);
          final colors = ctrl.buildThemeData().colorScheme;
          expect(TeraxPalette.contrastRatio(colors.onPrimary, colors.primary), greaterThanOrEqualTo(4.5));
          expect(TeraxPalette.contrastRatio(colors.onSecondary, colors.secondary), greaterThanOrEqualTo(4.5));
          expect(TeraxPalette.contrastRatio(colors.onError, colors.error), greaterThanOrEqualTo(4.5));
          ctrl.dispose();
        }
      }
    }
    final theme = TeraxThemeController(dark: true, contrast: TeraxContrastLevel.high, boldText: true);
    final api = TeraxApiClient(baseUrl: 'http://fixture/api/terax', client: _ScriptedHttpClient((_) async => _jsonResp({'code': 200, 'data': {}})));
    await tester.pumpWidget(_wrapFeature(appState: TeraxAppState(api: api), themeCtrl: theme,
        builder: (ctx) => Scaffold(body: ElevatedButton(onPressed: () => showTxThemeSheet(ctx), child: const Text('OPEN_CONTROLS')))));
    await tester.tap(find.text('OPEN_CONTROLS'));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byType(Switch));
    await tester.pumpAndSettle();
    final paints = tester.widgetList<CustomPaint>(find.descendant(of: find.byType(Switch), matching: find.byType(CustomPaint)));
    final dynamic painter = paints.map((e) => e.painter).firstWhere((e) => e.runtimeType.toString() == '_SwitchPainter');
    expect(TeraxPalette.contrastRatio(painter.activeColor as Color, painter.activeTrackColor as Color), greaterThanOrEqualTo(4.5));
  });

  for (final cancel in [false, true]) {
    testWidgets(cancel ? 'Canceling a retried model picker preserves selection and result'
        : 'Old model initialization cannot replace a later user selection', (tester) async {
      tester.view.physicalSize = const Size(900, 1500);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final old = Completer<http.StreamedResponse>();
      final retry = Completer<http.StreamedResponse>();
      var modelCalls = 0;
      final estimates = <String>[];
      final api = TeraxApiClient(baseUrl: 'http://fixture/api/terax', client: _ScriptedHttpClient((req) async {
        final path = req.url.path;
        if (path.endsWith('/ai/models')) {
          modelCalls++;
          if (modelCalls == 1) return cancel ? _jsonResp({'code': 500}, status: 500) : old.future;
          return retry.future;
        }
        if (path.endsWith('/ai/llm/estimate')) {
          final model = (jsonDecode((req as http.Request).body) as Map)['modelSlug'] as String;
          estimates.add(model);
          return _jsonResp({'code': 200, 'data': {'modelName': 'Result for $model', 'fitStatus': 'ok', 'totalVramGb': 48}});
        }
        return _jsonResp({'code': 200, 'data': {'items': []}});
      }));
      await tester.pumpWidget(_wrapFeature(appState: TeraxAppState(api: api), themeCtrl: TeraxThemeController(),
          builder: (ctx) => const AiLabFeature().buildPage(ctx, api)));
      await tester.pumpAndSettle();
      expect(modelCalls, 1);
      await tester.tap(find.text('开源大模型'));
      await tester.pump();
      await tester.tap(find.text('开源大模型'));
      await tester.pump();
      expect(modelCalls, 2, reason: 'Repeated taps must share one picker attempt');
      retry.complete(_jsonResp({'code': 200, 'data': {'list': [
        {'slug': 'new_model', 'name': 'New Model', 'paramsBillions': 70},
      ]}}));
      await tester.pumpAndSettle();
      expect(find.text('选择开源大模型'), findsOneWidget);
      if (cancel) {
        await tester.tap(find.byIcon(Icons.close_rounded));
        await tester.pumpAndSettle();
        expect(find.text('New Model (70B)'), findsNothing);
        expect(find.text('qwen3_32b'), findsOneWidget);
        expect(find.text('Result for qwen3_32b'), findsOneWidget);
        expect(estimates, ['qwen3_32b']);
      } else {
        await tester.tap(find.text('New Model (70B)').last);
        await tester.pumpAndSettle();
        expect(estimates, ['new_model']);
        old.complete(_jsonResp({'code': 200, 'data': {'list': [
          {'slug': 'old_model', 'name': 'Old Model', 'paramsBillions': 32},
        ]}}));
        await tester.pumpAndSettle();
        expect(estimates, ['new_model']);
        expect(find.text('New Model (70B)'), findsOneWidget);
        expect(find.text('Result for new_model'), findsOneWidget);
      }
    });
  }

  test('TeraxApiClient enforces response byte limit, JSON object shape, and valid URL scheme', () async {
    expect(() => TeraxApiClient(baseUrl: 'javascript:alert(1)'), throwsArgumentError);
    expect(() => TeraxApiClient(baseUrl: 'not-a-url'), throwsArgumentError);

    final tinyLimitApi = TeraxApiClient(
      baseUrl: 'https://api.example.test/api/terax',
      maxResponseBytes: 32,
      client: _ScriptedHttpClient((_) async => _jsonResp({'code': 200, 'data': {'blob': 'x' * 128}})),
    );
    await expectLater(tinyLimitApi.getJson('/stats'), throwsStateError);

    final nonMapApi = TeraxApiClient(
      baseUrl: 'https://api.example.test/api/terax',
      client: _ScriptedHttpClient((_) async => http.StreamedResponse(
            Stream<List<int>>.value(utf8.encode('[1,2,3]')),
            200,
          )),
    );
    await expectLater(nonMapApi.getJson('/stats'), throwsFormatException);
  });

  test('Models safely parse string-encoded numeric and boolean fields without TypeError', () {
    final item = EffectiveHardwareItem.fromJson({
      'slug': 'rtx_mod',
      'category': 'desktop_gpu',
      'brand': 'NVIDIA',
      'displayName': 'RTX Mod',
      'releaseYear': '2025',
      'tierScore': '420.5',
      'tdpWatts': '450',
      'msrpCny': '12999',
      'refStreetCny': '14500',
      'isModded': 'true',
      'specs': {'vram_gb': '48'},
    });
    expect(item.releaseYear, 2025);
    expect(item.tierScore, 420.5);
    expect(item.isModded, isTrue);

    final decode = SNDecodeResult.fromJson({
      'matched': '1',
      'personalRma': 'false',
      'brand': 'ASUS',
    });
    expect(decode.matched, isTrue);
    expect(decode.personalRma, isFalse);
  });

  test('TeraxAppState bounds item cache via LRU while preserving pinned compare slugs', () {
    final api = TeraxApiClient(
      baseUrl: 'https://api.example.test/api/terax',
      client: _ScriptedHttpClient((_) async => _jsonResp({'code': 200, 'data': {}})),
    );
    final state = TeraxAppState(api: api);
    final pinnedSlug = state.compareSlugs.first;
    state.cacheItem(EffectiveHardwareItem.fromJson(_makeItem(pinnedSlug, 'Pinned Card')), notify: false, gen: 1);
    for (var i = 0; i < TeraxAppState.maxCachedItems + 40; i++) {
      state.cacheItem(EffectiveHardwareItem.fromJson(_makeItem('item_$i', 'Card $i')), notify: false, gen: 1);
    }
    expect(state.allItems.length, lessThanOrEqualTo(TeraxAppState.maxCachedItems));
    expect(state.itemBySlug(pinnedSlug), isNotNull);
    expect(state.itemBySlug('item_0'), isNull);
    expect(state.itemBySlug('item_${TeraxAppState.maxCachedItems + 39}'), isNotNull);
  });

  test('#14 TeraxApiClient timeout immediately cancels underlying response stream', () async {
    var streamCanceled = false;
    final ctrl = StreamController<List<int>>(
      onCancel: () {
        streamCanceled = true;
      },
    );
    final api = TeraxApiClient(
      baseUrl: 'https://api.example.test/api/terax',
      requestTimeout: const Duration(milliseconds: 60),
      client: _ScriptedHttpClient((_) async => http.StreamedResponse(ctrl.stream, 200)),
    );
    await expectLater(api.getJson('/stats'), throwsA(isA<TimeoutException>()));
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(streamCanceled, isTrue, reason: 'Underlying response stream must be canceled immediately on timeout');
    await ctrl.close();
  });

  testWidgets('#15 LRU cache never evicts non-default CPU/GPU actively selected in PC Builder', (tester) async {
    final customCpu = EffectiveHardwareItem.fromJson(_makeItem('custom_cpu_9950x', 'Ryzen 9 9950X Custom', category: 'desktop_cpu'));
    final customGpu = EffectiveHardwareItem.fromJson(_makeItem('custom_gpu_5080', 'RTX 5080 Custom', category: 'desktop_gpu'));

    final api = TeraxApiClient(
      baseUrl: 'http://localhost:9811/api/terax',
      client: _ScriptedHttpClient((req) async {
        if (req.url.path.endsWith('/pc-builder/check')) {
          return _jsonResp({
            'code': 200,
            'data': {
              'totalPowerW': 550,
              'recommendedPsuW': 850,
              'totalPriceCny': 15000,
              'issues': [],
            },
          });
        }
        return _jsonResp({'code': 200, 'data': {'list': [], 'items': []}});
      }),
    );

    final state = TeraxAppState(api: api);
    state.cacheItem(customCpu, notify: false, gen: 1);
    state.cacheItem(customGpu, notify: false, gen: 1);

    await tester.pumpWidget(
      _wrapFeature(
        appState: state,
        themeCtrl: TeraxThemeController(),
        builder: (ctx) => const PcBuilderFeature().buildPage(ctx, api),
      ),
    );
    await tester.pumpAndSettle();

    // Send non-default CPU then non-default GPU to PC Builder sequentially
    state.sendToPcBuilder(customCpu);
    await tester.pumpAndSettle();
    state.sendToPcBuilder(customGpu);
    await tester.pumpAndSettle();

    // Flood cache with 550 unrelated items to trigger LRU eviction
    for (var i = 0; i < TeraxAppState.maxCachedItems + 50; i++) {
      state.cacheItem(EffectiveHardwareItem.fromJson(_makeItem('flood_$i', 'Flood Card $i')), notify: false, gen: 1);
    }
    await tester.pumpAndSettle();

    expect(state.itemBySlug('custom_cpu_9950x'), isNotNull, reason: 'Active PC Builder CPU must remain pinned');
    expect(state.itemBySlug('custom_gpu_5080'), isNotNull, reason: 'Active PC Builder GPU must remain pinned');
    expect(find.text('Ryzen 9 9950X Custom'), findsOneWidget);
    expect(find.text('RTX 5080 Custom'), findsOneWidget);
  });

  test('R3-#5 TeraxApiClient aborts underlying TCP socket on pre-headers timeout', () async {
    final server = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    final accepted = Completer<void>();
    final serverSocketClosed = Completer<void>();
    final openSockets = <Socket>[];

    server.listen((socket) {
      openSockets.add(socket);
      if (!accepted.isCompleted) accepted.complete();
      // Read incoming request bytes but NEVER send HTTP response headers.
      socket.listen(
        (_) {},
        onError: (_) {
          if (!serverSocketClosed.isCompleted) serverSocketClosed.complete();
        },
        onDone: () {
          if (!serverSocketClosed.isCompleted) serverSocketClosed.complete();
        },
        cancelOnError: true,
      );
    });

    final prevOverrides = HttpOverrides.current;
    HttpOverrides.global = null;
    final api = TeraxApiClient(
      baseUrl: 'http://127.0.0.1:${server.port}/api/terax',
      requestTimeout: const Duration(milliseconds: 150),
    );

    addTearDown(() async {
      HttpOverrides.global = prevOverrides;
      api.close();
      for (final s in openSockets) {
        s.destroy();
      }
      await server.close();
    });

    await expectLater(api.getJson('/stats'), throwsA(isA<TimeoutException>()));

    await accepted.future.timeout(const Duration(seconds: 2));
    await serverSocketClosed.future.timeout(
      const Duration(seconds: 2),
      onTimeout: () => fail('Underlying TCP socket remained open after pre-headers timeout'),
    );
  });
}
