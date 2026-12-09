import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:terax_core/terax_core.dart';
import 'package:terax_drivers/terax_drivers.dart';
import 'package:terax_mobile/main.dart';

class _FakeTeraxHttpClient extends http.BaseClient {
  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final path = request.url.path;
    Map<String, dynamic> payload;

    if (path.endsWith('/stats')) {
      payload = {
        'code': 200,
        'data': {
          'totalItems': 39318,
          'moddedItems': 173,
          'categoryCount': 18,
          'aiModelCount': 25,
          'gameCount': 20,
          'snRuleCount': 42,
          'mediaDriver': 'rustfs',
          'byCategory': {
            'desktop_gpu': 944,
            'ai_gpu': 138,
            'desktop_cpu': 2529,
            'phone_soc': 637,
            'motherboard': 4957,
            'ram': 9246,
            'psu': 3382,
            'cooler': 3134,
            'pc_case': 3639,
          },
        },
      };
    } else if (path.endsWith('/categories')) {
      payload = {
        'code': 200,
        'data': [
          {'key': 'desktop_gpu', 'label': '桌面显卡', 'group': 'gpu', 'order': 10},
          {'key': 'ai_gpu', 'label': 'AI 计算卡', 'group': 'gpu', 'order': 14},
          {'key': 'desktop_cpu', 'label': '桌面 CPU', 'group': 'cpu', 'order': 20},
          {'key': 'phone_soc', 'label': '手机 SoC', 'group': 'soc', 'order': 30},
          {'key': 'psu', 'label': '电源 PSU', 'group': 'platform', 'order': 70},
          {'key': 'cooler', 'label': '散热器', 'group': 'platform', 'order': 80},
        ],
      };
    } else if (path.endsWith('/facets')) {
      payload = {
        'code': 200,
        'data': {
          'total': 39318,
          'moddedTotal': 173,
          'categories': [
            {'value': 'desktop_gpu', 'count': 944},
            {'value': 'ai_gpu', 'count': 138},
            {'value': 'desktop_cpu', 'count': 2529},
          ],
          'brands': [],
          'architectures': [],
        },
      };
    } else if (path.endsWith('/items') || path.contains('/verify/mod-gallery')) {
      payload = {
        'code': 200,
        'data': {
          'total': 2,
          'page': 1,
          'pageSize': 30,
          'list': [_sampleAiGpu(), _sampleModGpu()],
        },
      };
    } else if (path.contains('/items/')) {
      payload = {'code': 200, 'data': {'item': _sampleModGpu()}};
    } else if (path.endsWith('/compare')) {
      payload = {
        'code': 200,
        'data': {
          'items': [
            {'item': _sampleAiGpu()},
            {'item': _sampleModGpu()},
          ],
        },
      };
    } else if (path.endsWith('/leaderboard')) {
      payload = {
        'code': 200,
        'data': {
          'total': 944,
          'list': [
            {'rank': 1, 'metricValue': 350, 'metricKey': 'tier_score', 'item': _sampleModGpu()},
          ],
        },
      };
    } else if (path.endsWith('/ai/models')) {
      payload = {
        'code': 200,
        'data': {
          'list': [
            {'slug': 'qwen3_32b', 'name': 'Qwen3-32B', 'paramsBillions': 32.8, 'taskType': 'llm', 'architecture': 'Dense'},
          ],
        },
      };
    } else if (path.endsWith('/ai/llm/estimate')) {
      payload = {
        'code': 200,
        'data': {
          'modelName': 'Qwen3-32B',
          'fitStatus': 'ok',
          'requiredVramGb': 24.6,
          'totalVramGb': 44.0,
          'estTokPerSecLow': 29,
          'estTokPerSecHigh': 38,
          'totalTdpWatts': 500,
          'elecCostPerHourCny': 0.33,
          'advice': ['显存充裕，可全量常驻 GPU 满速推理。'],
        },
      };
    } else if (path.endsWith('/gaming/games')) {
      payload = {
        'code': 200,
        'data': {
          'list': [
            {'slug': 'wukong', 'name': '黑神话：悟空', 'platform': 'pc', 'genre': 'ARPG'},
          ],
        },
      };
    } else if (path.endsWith('/gaming/estimate')) {
      payload = {
        'code': 200,
        'data': {
          'gameName': '黑神话：悟空',
          'platform': 'pc',
          'resolution': '2160p',
          'estAvgFps': 77,
          'est1PctLowFps': 57,
          'bottleneck': 'gpu_bound',
          'vramOverflow': false,
          'requiredVramGb': 15,
          'availableVramGb': 24,
          'advice': [],
        },
      };
    } else if (path.endsWith('/video/codecs')) {
      payload = {
        'code': 200,
        'data': {
          'matrix': [
            {'codec': 'AV1 10-bit', 'decodeHw': true, 'encodeHw': true, 'provider': 'NVENC Gen9', 'notes': ''},
          ],
          'workflowAdvice': [],
        },
      };
    } else if (path.endsWith('/pc-builder/check')) {
      payload = {
        'code': 200,
        'data': {
          'status': 'warn',
          'continuousWatts': 1092,
          'transientPeakWatts': 1677,
          'recommendedPsuWatts': 1500,
          'selectedPsuWatts': 1600,
          'totalPriceCny': 60618,
          'issues': [
            {'severity': 'warn', 'rule': 'mod_risk', 'message': '包含魔改显卡，请确认双槽散热风道。'},
          ],
        },
      };
    } else if (path.endsWith('/verify/sn-rules')) {
      payload = {
        'code': 200,
        'data': {
          'list': [
            {'brand': 'ASUS', 'ruleName': '华硕规则', 'exampleSn': 'M5YVCM012345678', 'warrantyYears': 3, 'personalRma': true},
          ],
        },
      };
    } else if (path.endsWith('/verify/sn-decode')) {
      payload = {
        'code': 200,
        'data': {
          'matched': true,
          'brand': 'ASUS',
          'manufactureLabel': '2021-05',
          'miningEraRisk': 'high',
          'miningEraSummary': '出厂日期落在矿潮高危窗口。',
          'estWarrantyUntil': '2024-05',
          'personalRma': true,
        },
      };
    } else {
      payload = {'code': 200, 'data': {}};
    }

    final bytes = utf8.encode(jsonEncode(payload));
    return http.StreamedResponse(
      Stream<List<int>>.value(bytes),
      200,
      headers: const {'content-type': 'application/json; charset=utf-8'},
    );
  }

  static Map<String, dynamic> _sampleAiGpu() => {
        'slug': 'cerebras_wse3_44g',
        'category': 'ai_gpu',
        'kind': 'base',
        'brand': 'Cerebras',
        'displayName': 'Cerebras WSE-3 (44GB 片上 SRAM 晶圆级 AI 引擎)',
        'architecture': 'WSE-3 (Wafer-Scale Engine)',
        'dieCode': 'CEREBRAS_WSE3',
        'releaseYear': 2024,
        'tierScore': 1200,
        'tdpWatts': 23000,
        'refStreetCny': 0,
        'isModded': false,
        'tags': ['数据中心', 'AI计算卡'],
        'specs': {
          'vram_gb': 44,
          'vram_type': 'SRAM',
          'memory_bandwidth_gbs': 21000000,
          'fp8_tops': 125000,
          'compute_capability': 'Cerebras SDK / PyTorch / CS-3',
          'estimated_fields': ['tdp_watts'],
        },
      };

  static Map<String, dynamic> _sampleModGpu() => {
        'slug': 'rtx_4090_48g_blower_mod',
        'category': 'desktop_gpu',
        'kind': 'mod',
        'brand': 'NVIDIA',
        'displayName': 'RTX 4090 48GB 涡轮双槽魔改卡',
        'architecture': 'Ada Lovelace',
        'dieCode': 'AD102',
        'releaseYear': 2023,
        'tierScore': 350,
        'tdpWatts': 450,
        'refStreetCny': 24800,
        'isModded': true,
        'modRiskLevel': 'medium',
        'tags': ['涡轮魔改', 'AI炼丹'],
        'knownPitfalls': ['确认满载显存结温不超过 95°C'],
        'thermalPads': [
          {'zone': '正面显存颗粒', 'thicknessMm': 2.0, 'conductivityWmk': 12.8},
        ],
        'benchmarks': [
          {'suite': 'llama_q4', 'scenario': 'q4_k_m', 'score': 58.2, 'unit': 'tok/s', 'powerWatts': 420, 'tempC': 76, 'source': '实验室实测'},
        ],
        'specs': {
          'vram_gb': 48,
          'vram_type': 'GDDR6X',
          'memory_bandwidth_gbs': 1008,
          'fp16_tflops': 165.2,
          'cooling_type': 'blower',
          'price_source': 'market_est',
        },
        'deltaSpecs': {'vram_gb': 48},
      };
}

void main() {
  test('18-category expansion and concise spec chips cover all modern categories', () {
    expect(isGpuCategory('ai_gpu'), isTrue);
    expect(isGpuCategory('desktop_gpu'), isTrue);
    expect(isCpuCategory('desktop_cpu'), isTrue);
    expect(isSocCategory('phone_soc'), isTrue);
    expect(isComputeCategory('ai_gpu'), isTrue);
    expect(isPcBuilderCategory('cooler'), isTrue);
    expect(expandCategoryKeys('gpu'), containsAll(['desktop_gpu', 'laptop_gpu', 'ai_gpu', 'workstation_gpu', 'gpu']));

    final aiGpu = EffectiveHardwareItem.fromJson(_FakeTeraxHttpClient._sampleAiGpu());
    final chips = CategoryViewRegistry.chipsFor(aiGpu);
    expect(chips.length, 3);
    expect(chips[0].text, '44GB SRAM');
    expect(chips[1].text, '21 PB/s');
    expect(chips[2].text, 'FP8 125,000T');

    // Internal meta keys must never leak into detail engineering specs
    final groups = groupItemSpecs(aiGpu.specs);
    final allKeys = groups.expand((g) => g.rows).map((r) => r.key).toSet();
    expect(allKeys.contains('estimated_fields'), isFalse);

    // PSU & Cooler power labels adapt to rated_watts / max_tdp_watts
    const psu = EffectiveHardwareItem(
      slug: 'psu_1600',
      category: 'psu',
      kind: 'base',
      brand: 'SuperFlower',
      displayName: 'Leadex 1600W',
      tierScore: 100,
      tdpWatts: 0,
      refStreetCny: 0,
      msrpCny: 2499,
      isModded: false,
      specs: {'rated_watts': 1600, 'msrp_cny_source': 'fx_usd'},
    );
    expect(displayPowerInfo(psu).label, '额定功率');
    expect(displayPowerInfo(psu).text, '1,600W');
    expect(displayPriceInfo(psu).label, '首发折算');
    expect(displayPriceInfo(psu).text, '≈¥2,499');
  });

  testWidgets('TxPill never overflows in narrow 2-column grid container', (tester) async {
    final ctrl = TeraxThemeController(presetId: 'default', dark: true);
    await tester.pumpWidget(
      TeraxThemeScope(
        controller: ctrl,
        child: MaterialApp(
          theme: ctrl.buildThemeData(),
          home: const Scaffold(
            body: SizedBox(
              width: 140,
              child: Wrap(
                children: [
                  TxPill(
                    label: '计算架构 / Cerebras SDK / PyTorch / CS-3 超长文案测试',
                    tone: TxTone.cyan,
                    mono: true,
                    compact: true,
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('TeraxApp renders all 6 tabs and grid view at 360dp width without overflow', (tester) async {
    tester.view.physicalSize = const Size(360, 780);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final api = TeraxApiClient(baseUrl: 'http://127.0.0.1:9811/api/terax', client: _FakeTeraxHttpClient());
    await tester.pumpWidget(TeraxApp(api: api));
    await tester.pumpAndSettle();

    // Topbar reflects true scale (3.9万款), never truncated 500款
    expect(find.text('3.9万款'), findsOneWidget);
    expect(tester.takeException(), isNull);

    // Switch to Grid view and verify zero overflow on Cerebras WSE-3 card
    await tester.tap(find.byIcon(Icons.grid_view_rounded));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);

    // Toggle light mode via topbar sun button and open Detail sheet
    await tester.tap(find.byIcon(Icons.wb_sunny_outlined).first);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);

    await tester.tap(find.textContaining('Cerebras WSE-3').first);
    await tester.pumpAndSettle();
    expect(find.text('AI 算力'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.tap(find.byIcon(Icons.close_rounded).last);
    await tester.pumpAndSettle();

    // Visit remaining 5 bottom tabs
    for (final tabTitle in ['天梯', 'AI算力', '帧率', '装机', '验卡']) {
      await tester.tap(find.text(tabTitle));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: 'Tab $tabTitle threw layout/runtime exception');
    }
  });

  test('All 10 presets x Day/Night x 3 contrast levels satisfy WCAG contrast guarantees', () {
    for (final preset in teraxThemePresets) {
      for (final dark in [true, false]) {
        for (final contrast in TeraxContrastLevel.values) {
          final p = TeraxPalette.forPreset(preset.id, dark, contrast: contrast);
          expect(p.dark, dark, reason: '${preset.id} dark=$dark must match requested brightness');
          final bg = dark
              ? (p.surfaceSub.computeLuminance() > p.card.computeLuminance() ? p.surfaceSub : p.card)
              : (p.surfaceSub.computeLuminance() < p.card.computeLuminance() ? p.surfaceSub : p.card);
          expect(TeraxPalette.contrastRatio(p.text, bg), greaterThanOrEqualTo(10.0),
              reason: '${preset.id} dark=$dark contrast=$contrast text contrast too low');
          expect(TeraxPalette.contrastRatio(p.textSecondary, bg), greaterThanOrEqualTo(5.5),
              reason: '${preset.id} dark=$dark contrast=$contrast textSecondary contrast too low');
          expect(TeraxPalette.contrastRatio(p.textMuted, bg), greaterThanOrEqualTo(4.5),
              reason: '${preset.id} dark=$dark contrast=$contrast textMuted failed WCAG AA');
          expect(TeraxPalette.contrastRatio(p.accent, bg), greaterThanOrEqualTo(4.5),
              reason: '${preset.id} dark=$dark contrast=$contrast accent failed WCAG AA');
          if (contrast == TeraxContrastLevel.high) {
            expect(TeraxPalette.contrastRatio(p.textMuted, bg), greaterThanOrEqualTo(7.0),
                reason: '${preset.id} dark=$dark high-contrast textMuted failed WCAG AAA');
          }
        }
      }
    }
  });

  test('TeraxThemeController persists appearance & readability settings across restarts', () async {
    final storage = MemoryThemeStorage(isPersistent: true);
    final ctrl1 = TeraxThemeController(storage: storage);
    expect(ctrl1.dark, isTrue);
    expect(ctrl1.contrast, TeraxContrastLevel.clear);
    expect(ctrl1.persistStatus, TeraxPersistStatus.saved);

    ctrl1.setMode(TeraxAppearanceMode.light);
    ctrl1.setPreset('celadon');
    ctrl1.setContrast(TeraxContrastLevel.high);
    ctrl1.setFontScale(1.20);
    ctrl1.setBoldText(true);
    await ctrl1.lastSaveFuture;

    // Simulate full cold restart with a fresh controller reading the same storage
    final ctrl2 = TeraxThemeController(storage: storage);
    expect(ctrl2.mode, TeraxAppearanceMode.light);
    expect(ctrl2.dark, isFalse);
    expect(ctrl2.presetId, 'celadon');
    expect(ctrl2.contrast, TeraxContrastLevel.high);
    expect(ctrl2.fontScale, closeTo(1.20, 0.001));
    expect(ctrl2.boldText, isTrue);

    // Follow-system mode tracks live platform brightness
    ctrl2.setMode(TeraxAppearanceMode.system);
    ctrl2.setPlatformBrightness(Brightness.dark);
    expect(ctrl2.dark, isTrue);
    ctrl2.setPlatformBrightness(Brightness.light);
    expect(ctrl2.dark, isFalse);
  });

  testWidgets('Appearance settings sheet + 120% bold high-contrast mode renders cleanly at 360dp', (tester) async {
    tester.view.physicalSize = const Size(360, 780);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final storage = MemoryThemeStorage(isPersistent: true);
    final api = TeraxApiClient(baseUrl: 'http://127.0.0.1:9811/api/terax', client: _FakeTeraxHttpClient());
    await tester.pumpWidget(TeraxApp(api: api, themeStorage: storage));
    await tester.pumpAndSettle();

    // Open appearance & readability sheet
    await tester.tap(find.byIcon(Icons.palette_outlined).first);
    await tester.pumpAndSettle();
    expect(find.text('外观与清晰度设置'), findsOneWidget);
    expect(find.text('实时文字清晰度预览'), findsOneWidget);
    expect(tester.takeException(), isNull);

    // Configure high contrast, 120% large font, bold text, and light mode
    await tester.tap(find.text('极清高对比'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('大字 120%'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('柔和日间'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);

    // Close sheet and verify saved preferences
    await tester.tap(find.byIcon(Icons.close_rounded).last);
    await tester.pumpAndSettle();
    final saved = storage.load();
    expect(saved, isNotNull);
    expect(saved!.mode, TeraxAppearanceMode.light);
    expect(saved.contrast, TeraxContrastLevel.high);
    expect(saved.fontScale, closeTo(1.20, 0.001));

    // Switch to Grid view at 120% font scale and verify zero overflow
    await tester.tap(find.byIcon(Icons.grid_view_rounded));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });
}
