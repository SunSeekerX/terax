library feature_verify_kit;

import 'package:flutter/material.dart';
import 'package:terax_core/terax_core.dart';

class VerifyKitFeature implements TeraxFeature {
  const VerifyKitFeature();

  @override
  String get id => 'verify_kit';
  @override
  String get title => '验卡';
  @override
  IconData get icon => Icons.verified_user_rounded;

  @override
  Widget buildPage(BuildContext context, TeraxApiClient api) => _VerifyKitPage(api: api);
}

class _VerifyKitPage extends StatefulWidget {
  const _VerifyKitPage({required this.api});
  final TeraxApiClient api;

  @override
  State<_VerifyKitPage> createState() => _VerifyKitPageState();
}

class _VerifyKitPageState extends State<_VerifyKitPage> {
  final TextEditingController _snCtrl = TextEditingController(text: 'M5YVCM012345678');
  final TextEditingController _modSearchCtrl = TextEditingController();
  List<SNRuleProfile> _rules = const [];
  List<EffectiveHardwareItem> _modGallery = const [];
  bool _loadingMods = true;
  String _modKeyword = '';
  String _brand = 'ASUS';
  bool _decoding = false;
  String? _decodeError;
  SNDecodeResult? _result;
  int _rulesSeq = 0;
  int _gallerySeq = 0;
  int _decodeSeq = 0;

  @override
  void initState() {
    super.initState();
    _init();
  }

  @override
  void dispose() {
    _snCtrl.dispose();
    _modSearchCtrl.dispose();
    super.dispose();
  }

  Future<void> _init() async {
    await Future.wait([
      _loadRules(),
      _loadModGallery(),
      _runDecode(),
    ]);
  }

  Future<void> _loadRules() async {
    final seq = ++_rulesSeq;
    try {
      final list = await widget.api.listSNRules();
      if (!mounted || seq != _rulesSeq) return;
      setState(() => _rules = list);
    } catch (_) {}
  }

  Future<void> _loadModGallery() async {
    if (!mounted) return;
    final seq = ++_gallerySeq;
    final cache = TeraxStateScope.read(context);
    final cacheGen = cache.beginItemRead();
    setState(() => _loadingMods = true);
    try {
      final list = await widget.api.listModGallery();
      if (!mounted || seq != _gallerySeq) return;
      cache.cacheItems(list, notify: false, gen: cacheGen);
      setState(() {
        _modGallery = list;
        _loadingMods = false;
      });
    } catch (_) {
      if (!mounted || seq != _gallerySeq) return;
      setState(() => _loadingMods = false);
    }
  }

  void _invalidatePendingDecode({String? nextBrand}) {
    _decodeSeq++;
    setState(() {
      if (nextBrand != null) _brand = nextBrand;
      _decoding = false;
      _decodeError = null;
      _result = null;
    });
  }

  Future<void> _runDecode() async {
    final sn = _snCtrl.text.trim();
    if (!mounted || sn.isEmpty) return;
    final seq = ++_decodeSeq;
    final brand = _brand;
    setState(() {
      _decoding = true;
      _decodeError = null;
      _result = null;
    });
    try {
      final res = await widget.api.decodeSN(brand, sn);
      if (!mounted || seq != _decodeSeq) return;
      setState(() {
        _result = res;
        _decoding = false;
      });
    } catch (e) {
      if (!mounted || seq != _decodeSeq) return;
      setState(() {
        _result = null;
        _decodeError = e.toString();
        _decoding = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final kw = _modKeyword.trim().toLowerCase();
    final moddedItems = kw.isEmpty
        ? _modGallery
        : _modGallery.where((it) {
            final hay = '${it.displayName} ${it.brand} ${it.modType} ${it.slug} ${it.tags.join(' ')}'.toLowerCase();
            return hay.contains(kw);
          }).toList();

    final uniqueBrands = <String>[];
    for (final r in _rules) {
      if (r.brand.isNotEmpty && !uniqueBrands.contains(r.brand)) {
        uniqueBrands.add(r.brand);
      }
    }

    return Scaffold(
      backgroundColor: p.canvas,
      body: Column(
        children: [
          const TxTopBar(
            title: 'SN 验卡与魔改避坑',
            subtitle: '出厂日期解码 · 矿潮高危预警 · 全量导热垫速查',
          ),
          Expanded(
            child: RefreshIndicator(
              color: p.accent,
              backgroundColor: p.card,
              onRefresh: _init,
              child: ListView(
                padding: const EdgeInsets.fromLTRB(12, 10, 12, 22),
                children: [
                  // 1. SN 解码器卡片
                  TxCard(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(Icons.qr_code_scanner_rounded, size: 16, color: p.accent),
                            const SizedBox(width: 6),
                            Text('显卡 SN 编码解码器', style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w800, color: p.text)),
                            const Spacer(),
                            TxPill(label: '${_rules.length} 套规则', tone: TxTone.cyan, mono: true, compact: true),
                          ],
                        ),
                        const SizedBox(height: 10),

                        SizedBox(
                          height: 32,
                          child: ListView(
                            scrollDirection: Axis.horizontal,
                            children: [
                              TxFilterPill(
                                label: '自动匹配',
                                active: _brand.isEmpty,
                                onTap: () => _invalidatePendingDecode(nextBrand: ''),
                              ),
                              for (final b in uniqueBrands) ...[
                                const SizedBox(width: 6),
                                TxFilterPill(
                                  label: b,
                                  active: _brand == b,
                                  onTap: () {
                                    _invalidatePendingDecode(nextBrand: b);
                                    final sample = _rules.where((r) => r.brand == b && r.sampleSn.isNotEmpty).firstOrNull;
                                    if (sample != null) {
                                      _snCtrl.text = sample.sampleSn;
                                    }
                                  },
                                ),
                              ],
                            ],
                          ),
                        ),
                        const SizedBox(height: 10),

                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 2),
                          decoration: BoxDecoration(
                            color: p.input,
                            borderRadius: BorderRadius.circular(p.controlRadius),
                            border: Border.all(color: p.border),
                          ),
                          child: TextField(
                            controller: _snCtrl,
                            style: txMonoStyle(p, size: 13, weight: FontWeight.w700),
                            onChanged: (_) => _invalidatePendingDecode(),
                            onSubmitted: (_) => _runDecode(),
                            decoration: InputDecoration(
                              hintText: '输入显卡 SN，如 M5YVCM012345678',
                              hintStyle: TextStyle(fontSize: 12, color: p.textMuted),
                              border: InputBorder.none,
                            ),
                          ),
                        ),
                        const SizedBox(height: 10),

                        Row(
                          children: [
                            TxActionButton(
                              label: '华硕示例',
                              compact: true,
                              onTap: () {
                                setState(() => _brand = 'ASUS');
                                _snCtrl.text = 'M5YVCM012345678';
                                _runDecode();
                              },
                            ),
                            const SizedBox(width: 6),
                            TxActionButton(
                              label: '微星示例',
                              compact: true,
                              onTap: () {
                                setState(() => _brand = 'MSI');
                                _snCtrl.text = '602-V510-01SB2406001234';
                                _runDecode();
                              },
                            ),
                            const Spacer(),
                            TxActionButton(
                              label: _decoding ? '解码中...' : '立即解码',
                              icon: Icons.shield_outlined,
                              primary: true,
                              loading: _decoding,
                              onTap: _runDecode,
                            ),
                          ],
                        ),

                        if (_decodeError != null) ...[
                          const SizedBox(height: 10),
                          Text('解码请求失败：$_decodeError', style: TextStyle(fontSize: 12, color: p.danger)),
                        ],

                        if (_result != null) ...[
                          const SizedBox(height: 12),
                          _buildDecodeResultBox(p, _result!),
                        ],
                      ],
                    ),
                  ),

                  // 2. 全量魔改避坑与导热垫速查库（直连 /verify/mod-gallery，全 173 档不截断）
                  const SizedBox(height: 14),
                  Row(
                    children: [
                      Icon(Icons.local_fire_department_rounded, size: 16, color: p.danger),
                      const SizedBox(width: 5),
                      Expanded(
                        child: Text('魔改血统避坑 & 导热垫速查', style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w800, color: p.text)),
                      ),
                      TxPill(label: '${moddedItems.length} 档', tone: TxTone.danger, mono: true, compact: true),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Container(
                    height: 36,
                    padding: const EdgeInsets.symmetric(horizontal: 10),
                    decoration: BoxDecoration(
                      color: p.input,
                      borderRadius: BorderRadius.circular(p.controlRadius),
                      border: Border.all(color: p.border),
                    ),
                    child: Row(
                      children: [
                        Icon(Icons.search_rounded, size: 16, color: p.textMuted),
                        const SizedBox(width: 6),
                        Expanded(
                          child: TextField(
                            controller: _modSearchCtrl,
                            onChanged: (v) => setState(() => _modKeyword = v),
                            style: TextStyle(fontSize: 12.5, color: p.text),
                            decoration: InputDecoration(
                              hintText: '筛选魔改卡：4090 48G / 2080Ti / P106 / EPYC...',
                              hintStyle: TextStyle(fontSize: 12, color: p.textMuted),
                              border: InputBorder.none,
                              isDense: true,
                            ),
                          ),
                        ),
                        if (_modKeyword.isNotEmpty)
                          GestureDetector(
                            onTap: () {
                              _modSearchCtrl.clear();
                              setState(() => _modKeyword = '');
                            },
                            child: Icon(Icons.close_rounded, size: 15, color: p.textMuted),
                          ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 9),

                  if (_loadingMods && moddedItems.isEmpty)
                    const Padding(
                      padding: EdgeInsets.all(24),
                      child: Center(child: CircularProgressIndicator()),
                    )
                  else
                    for (final it in moddedItems) _ModGalleryCard(item: it),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildDecodeResultBox(TeraxPalette p, SNDecodeResult r) {
    final risk = r.miningEraRisk.trim().toLowerCase();
    final isHigh = risk == 'high';
    final isMed = risk == 'medium';
    final isLow = risk == 'low';
    final riskTone = !r.matched
        ? TxTone.neutral
        : isHigh
            ? TxTone.danger
            : isMed
                ? TxTone.warning
                : isLow
                    ? TxTone.success
                    : TxTone.neutral;
    final riskText = isHigh
        ? '矿潮高危期'
        : isMed
            ? '矿潮中风险'
            : isLow
                ? '非矿潮低风险'
                : '矿潮风险未知';

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(11),
      decoration: BoxDecoration(
        color: p.surfaceSub,
        borderRadius: BorderRadius.circular(11),
        border: Border.all(color: p.toneColor(riskTone).withValues(alpha: 0.45)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  r.matched ? '${r.brand} · 出厂 ${r.manufactureLabel}' : '未匹配到已知 SN 规则',
                  style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w800, color: p.text),
                ),
              ),
              if (r.matched) TxPill(label: riskText, tone: riskTone),
            ],
          ),
          if (r.miningEraSummary.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(r.miningEraSummary, style: TextStyle(fontSize: 12, color: p.textSecondary, height: 1.4)),
          ],
          if (r.estWarrantyUntil.isNotEmpty) ...[
            const SizedBox(height: 6),
            Row(
              children: [
                Icon(Icons.verified_outlined, size: 14, color: p.success),
                const SizedBox(width: 5),
                Expanded(
                  child: Text(
                    '估算质保至：${r.estWarrantyUntil}（${r.personalRma ? '支持个人送保' : '需核验购买凭证'}）',
                    style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: p.success),
                  ),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _ModGalleryCard extends StatelessWidget {
  const _ModGalleryCard({required this.item});
  final EffectiveHardwareItem item;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final risk = modRiskMeta(item.modRiskLevel);
    final price = displayPriceInfo(item);

    return TxCard(
      margin: const EdgeInsets.only(bottom: 9),
      padding: const EdgeInsets.all(11),
      onTap: () => showTxHardwareDetailSheet(context, item),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              TxHardwareThumb(item: item, width: 54, height: 40, borderRadius: 7),
              const SizedBox(width: 9),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.displayName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w800, color: p.text),
                    ),
                    const SizedBox(height: 4),
                    Wrap(
                      spacing: 5,
                      runSpacing: 4,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        TxPill(label: risk.label, tone: risk.tone, compact: true),
                        if (item.thermalPads.isNotEmpty)
                          TxPill(label: '导热垫×${item.thermalPads.length}', tone: TxTone.cyan, compact: true),
                        if (price.text != '-')
                          Text(price.text, style: txMonoStyle(p, size: 11, weight: FontWeight.w700, color: p.success)),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
          if (item.thermalPads.isNotEmpty) ...[
            const SizedBox(height: 7),
            Wrap(
              spacing: 5,
              runSpacing: 4,
              children: item.thermalPads
                  .take(3)
                  .map((pad) => TxPill(
                        label: '${pad.zone} ${pad.thicknessMm}mm',
                        tone: TxTone.neutral,
                        mono: true,
                        compact: true,
                      ))
                  .toList(),
            ),
          ],
          if (item.knownPitfalls.isNotEmpty) ...[
            const SizedBox(height: 7),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 6),
              decoration: BoxDecoration(
                color: p.dangerSoft,
                borderRadius: BorderRadius.circular(8),
              ),
              child: Text(
                '⚠ ${item.knownPitfalls.first}',
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 11.5, color: p.danger, height: 1.35),
              ),
            ),
          ],
        ],
      ),
    );
  }
}
