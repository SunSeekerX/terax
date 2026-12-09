library feature_pc_builder;

import 'package:flutter/material.dart';
import 'package:terax_core/terax_core.dart';
import 'package:terax_kit/terax_kit.dart';

class PcBuilderFeature implements TeraxFeature {
  const PcBuilderFeature();

  @override
  String get id => 'pc_builder';
  @override
  String get title => '装机';
  @override
  IconData get icon => Icons.build_rounded;

  @override
  Widget buildPage(BuildContext context, TeraxApiClient api) => _PcBuilderPage(api: api);
}

class _PcBuilderPage extends StatefulWidget {
  const _PcBuilderPage({required this.api});
  final TeraxApiClient api;

  @override
  State<_PcBuilderPage> createState() => _PcBuilderPageState();
}

class _PcBuilderPageState extends State<_PcBuilderPage> {
  String _cpu = 'r7_9800x3d';
  String _mobo = 'asus_proart_x870e_creator';
  String _gpu = 'rtx_4090_48g_blower_mod';
  int _gpuCount = 2;
  String _ram = 'hynix_adie_ddr5_6000_64g';
  String _psu = 'superflower_leadex_1600w_atx31';
  String _cooler = '';
  String _pcCase = 'lianli_lancool_216';

  bool _checking = false;
  String? _error;
  PCBuildCheckResult? _result;
  int _lastLinkRev = -1;
  bool _ensuredDefaults = false;
  int _checkSeq = 0;
  TeraxAppState? _appState;

  void _syncPinned(TeraxAppState state) {
    state.setPinnedSlugs('pc_builder', [
      _cpu,
      _mobo,
      _gpu,
      _ram,
      _psu,
      _cooler,
      _pcCase,
    ]);
  }

  @override
  void initState() {
    super.initState();
    _runCheck();
  }

  @override
  void dispose() {
    _appState?.clearPinnedSlugs('pc_builder');
    super.dispose();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final state = TeraxStateScope.of(context);
    _appState = state;
    if (!_ensuredDefaults) {
      _ensuredDefaults = true;
      state.ensureSlugsLoaded([
        _cpu,
        _mobo,
        _gpu,
        _ram,
        _psu,
        if (_cooler.isNotEmpty) _cooler,
        _pcCase,
      ]);
    }
    final part = state.pendingPcBuilderPart;
    if (part != null && state.linkRevision != _lastLinkRev) {
      _lastLinkRev = state.linkRevision;
      if (isCpuCategory(part.category)) {
        _cpu = part.slug;
      } else if (isGpuCategory(part.category)) {
        _gpu = part.slug;
      } else if (part.category == 'motherboard') {
        _mobo = part.slug;
      } else if (part.category == 'ram') {
        _ram = part.slug;
      } else if (part.category == 'psu') {
        _psu = part.slug;
      } else if (part.category == 'cooler') {
        _cooler = part.slug;
      } else if (part.category == 'pc_case') {
        _pcCase = part.slug;
      }
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _runCheck();
      });
    }
    _syncPinned(state);
  }

  Future<void> _runCheck() async {
    if (!mounted) return;
    final seq = ++_checkSeq;
    setState(() {
      _checking = true;
      _error = null;
    });
    final parts = <Map<String, dynamic>>[
      if (_cpu.isNotEmpty) {'slug': _cpu, 'count': 1},
      if (_mobo.isNotEmpty) {'slug': _mobo, 'count': 1},
      if (_gpu.isNotEmpty) {'slug': _gpu, 'count': _gpuCount},
      if (_ram.isNotEmpty) {'slug': _ram, 'count': 1},
      if (_psu.isNotEmpty) {'slug': _psu, 'count': 1},
      if (_cooler.isNotEmpty) {'slug': _cooler, 'count': 1},
      if (_pcCase.isNotEmpty) {'slug': _pcCase, 'count': 1},
    ];
    try {
      final res = await widget.api.checkPCBuild(parts);
      if (!mounted || seq != _checkSeq) return;
      setState(() {
        _result = res;
        _checking = false;
      });
    } catch (e) {
      if (!mounted || seq != _checkSeq) return;
      setState(() {
        _result = null;
        _error = e.toString();
        _checking = false;
      });
    }
  }

  Future<void> _pickPart(
    TeraxAppState state,
    String category,
    String title,
    String currentSlug,
    ValueChanged<String> onSelected,
  ) async {
    final initial = state.byCategory(category);
    final picked = await showTxHardwareSearchSheet(
      context: context,
      title: title,
      api: widget.api,
      category: category,
      initialItems: initial.take(35).toList(),
      selectedSlug: currentSlug,
    );
    if (picked != null && mounted) {
      setState(() {
        onSelected(picked.slug);
        _syncPinned(state);
      });
      state.cacheItem(picked);
      _runCheck();
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);

    final cpuItem = state.itemBySlug(_cpu);
    final moboItem = state.itemBySlug(_mobo);
    final gpuItem = state.itemBySlug(_gpu);
    final ramItem = state.itemBySlug(_ram);
    final psuItem = state.itemBySlug(_psu);
    final coolerItem = _cooler.isNotEmpty ? state.itemBySlug(_cooler) : null;
    final caseItem = state.itemBySlug(_pcCase);
    final psuRated = (_result?.selectedPsuWatts ?? 0) > 0
        ? _result!.selectedPsuWatts
        : parseDouble(psuItem?.specs['rated_watts']);

    return Scaffold(
      backgroundColor: p.canvas,
      body: Column(
        children: [
          const TxTopBar(
            title: '装机兼容与电源防烧',
            subtitle: '插槽 · 内存代际 · 冷排限厚 · ATX 3.1 瞬时峰值',
          ),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 22),
              children: [
                TxCard(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(Icons.checklist_rounded, size: 16, color: p.accent),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              '核心装机配置单',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w800, color: p.text),
                            ),
                          ),
                          const SizedBox(width: 6),
                          const TxPill(label: '全库选配', tone: TxTone.cyan, compact: true),
                        ],
                      ),
                      const SizedBox(height: 10),
                      TxPickerField(
                        label: '处理器 CPU',
                        icon: Icons.developer_board_rounded,
                        valueText: cpuItem?.displayName ?? _cpu,
                        subtitle: cpuItem != null
                            ? '${cpuItem.specs['socket'] ?? '-'} · ${cpuItem.specs['cores'] ?? '-'}核 · ${formatWatts(cpuItem.tdpWatts)}'
                            : null,
                        onTap: () => _pickPart(state, 'cpu', '搜索并选择 CPU', _cpu, (s) => _cpu = s),
                      ),
                      const SizedBox(height: 8),
                      TxPickerField(
                        label: '主板 Motherboard',
                        icon: Icons.grid_view_rounded,
                        valueText: moboItem?.displayName ?? _mobo,
                        subtitle: moboItem != null
                            ? '${moboItem.specs['socket'] ?? '-'} · ${moboItem.specs['memory_type'] ?? ''} · 拆分 ${moboItem.specs['pcie_bifurcation'] ?? '单卡'}'
                            : null,
                        onTap: () => _pickPart(state, 'motherboard', '搜索并选择主板', _mobo, (s) => _mobo = s),
                      ),
                      const SizedBox(height: 8),
                      Row(
                        children: [
                          Expanded(
                            child: TxPickerField(
                              label: '显卡 GPU (×$_gpuCount)',
                              icon: Icons.memory_rounded,
                              valueText: gpuItem?.displayName ?? _gpu,
                              subtitle: gpuItem != null
                                  ? '${gpuItem.specs['vram_gb'] ?? '-'}GB · ${formatWatts(gpuItem.tdpWatts)}/张 · ${displayPriceInfo(gpuItem).text}'
                                  : null,
                              onTap: () => _pickPart(state, 'gpu', '搜索并选择显卡', _gpu, (s) => _gpu = s),
                            ),
                          ),
                          const SizedBox(width: 8),
                          Column(
                            children: [
                              _MiniStep(
                                icon: Icons.add_rounded,
                                onTap: _gpuCount < 4
                                    ? () {
                                        setState(() => _gpuCount++);
                                        _runCheck();
                                      }
                                    : null,
                              ),
                              Padding(
                                padding: const EdgeInsets.symmetric(vertical: 2),
                                child: Text('×$_gpuCount', style: txMonoStyle(p, size: 11.5, color: p.accent)),
                              ),
                              _MiniStep(
                                icon: Icons.remove_rounded,
                                onTap: _gpuCount > 1
                                    ? () {
                                        setState(() => _gpuCount--);
                                        _runCheck();
                                      }
                                    : null,
                              ),
                            ],
                          ),
                        ],
                      ),
                      const SizedBox(height: 8),
                      TxPickerField(
                        label: '内存 RAM',
                        icon: Icons.sd_storage_rounded,
                        valueText: ramItem?.displayName ?? _ram,
                        subtitle: ramItem != null
                            ? '${ramItem.specs['capacity_gb'] ?? '-'}GB · ${ramItem.specs['speed_mts'] ?? '-'} MT/s'
                            : null,
                        onTap: () => _pickPart(state, 'ram', '搜索并选择内存', _ram, (s) => _ram = s),
                      ),
                      const SizedBox(height: 8),
                      TxPickerField(
                        label: '电源 PSU',
                        icon: Icons.bolt_rounded,
                        valueText: psuItem?.displayName ?? _psu,
                        subtitle: psuItem != null
                            ? '${psuItem.specs['rated_watts'] ?? '-'}W · ${psuItem.specs['atx_standard'] ?? ''}'
                            : null,
                        onTap: () => _pickPart(state, 'psu', '搜索并选择电源 PSU', _psu, (s) => _psu = s),
                      ),
                      const SizedBox(height: 8),
                      Row(
                        children: [
                          Expanded(
                            child: TxPickerField(
                              label: '散热器 Cooler（可选，校验限高/冷排限厚）',
                              icon: Icons.ac_unit_rounded,
                              valueText: coolerItem?.displayName ?? (_cooler.isNotEmpty ? _cooler : '未选择（点击添加散热器）'),
                              subtitle: coolerItem != null
                                  ? buildBriefSpecChips(coolerItem).map((c) => c.text).join(' · ')
                                  : null,
                              onTap: () => _pickPart(state, 'cooler', '搜索并选择散热器', _cooler, (s) => _cooler = s),
                            ),
                          ),
                          if (_cooler.isNotEmpty) ...[
                            const SizedBox(width: 6),
                            _MiniStep(
                              icon: Icons.close_rounded,
                              onTap: () {
                                setState(() => _cooler = '');
                                _runCheck();
                              },
                            ),
                          ],
                        ],
                      ),
                      const SizedBox(height: 8),
                      TxPickerField(
                        label: '机箱 Case',
                        icon: Icons.inventory_2_rounded,
                        valueText: caseItem?.displayName ?? _pcCase,
                        subtitle: caseItem != null
                            ? '卡限 ${caseItem.specs['max_gpu_length_mm'] ?? '-'}mm · 风冷 ${caseItem.specs['max_cooler_height_mm'] ?? '-'}mm'
                            : null,
                        onTap: () => _pickPart(state, 'pc_case', '搜索并选择机箱', _pcCase, (s) => _pcCase = s),
                      ),
                      const SizedBox(height: 12),
                      TxActionButton(
                        label: _checking ? '正在全链路校验...' : '执行兼容与防烧校验',
                        icon: Icons.verified_user_outlined,
                        primary: true,
                        expand: true,
                        loading: _checking,
                        onTap: _runCheck,
                      ),
                    ],
                  ),
                ),

                if (_error != null) ...[
                  const SizedBox(height: 10),
                  TxCard(
                    backgroundColor: p.dangerSoft,
                    borderColor: p.danger,
                    child: Text('校验失败：$_error', style: TextStyle(fontSize: 12.5, color: p.danger)),
                  ),
                ],

                if (_result != null) ...[
                  const SizedBox(height: 12),
                  _buildResultCard(p, _result!, psuRated),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildResultCard(TeraxPalette p, PCBuildCheckResult r, double psuRated) {
    final tone = r.status == 'ok'
        ? TxTone.success
        : r.status == 'warn'
            ? TxTone.warning
            : TxTone.danger;
    final ratio = psuRated > 0 ? (r.continuousWatts / psuRated) : 0.0;

    return TxCard(
      borderColor: p.toneColor(tone).withValues(alpha: 0.45),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text('全链路兼容与电源结论', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w800, color: p.text)),
              ),
              TxPill(label: buildStatusLabel(r.status), tone: tone),
            ],
          ),
          const SizedBox(height: 10),

          if (psuRated > 0) ...[
            Row(
              children: [
                Flexible(
                  child: Text(
                    '电源负载余量',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(fontSize: 11.5, color: p.textMuted),
                  ),
                ),
                const SizedBox(width: 8),
                Flexible(
                  flex: 2,
                  child: Align(
                    alignment: Alignment.centerRight,
                    child: FittedBox(
                      fit: BoxFit.scaleDown,
                      alignment: Alignment.centerRight,
                      child: Text(
                        '${r.continuousWatts.toStringAsFixed(0)}/${psuRated.toStringAsFixed(0)}W (${(ratio * 100).round()}%)',
                        style: txMonoStyle(p, size: 12, weight: FontWeight.w800, color: p.toneColor(tone)),
                      ),
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 6),
            ClipRRect(
              borderRadius: BorderRadius.circular(99),
              child: LinearProgressIndicator(
                value: ratio.clamp(0.0, 1.0),
                minHeight: 8,
                backgroundColor: p.surfaceSub,
                valueColor: AlwaysStoppedAnimation(p.toneColor(tone)),
              ),
            ),
            if (r.recommendedPsuWatts > 0) ...[
              const SizedBox(height: 4),
              Text(
                '建议电源额定功率 ≥ ${formatWatts(r.recommendedPsuWatts)}',
                style: txMonoStyle(p, size: 10.5, weight: FontWeight.w500, color: p.textMuted),
              ),
            ],
            const SizedBox(height: 10),
          ],

          Row(
            children: [
              Expanded(
                child: TxKpiTile(
                  label: '持续功耗',
                  value: formatWatts(r.continuousWatts),
                  tone: TxTone.cyan,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TxKpiTile(
                  label: '瞬时峰值',
                  value: formatWatts(r.transientPeakWatts),
                  tone: TxTone.orange,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TxKpiTile(
                  label: '参考总价',
                  value: formatPriceCny(r.totalPriceCny),
                  tone: TxTone.success,
                ),
              ),
            ],
          ),

          if (r.issues.isNotEmpty) ...[
            const SizedBox(height: 10),
            for (final iss in r.issues) _IssueCard(issue: iss),
          ],
        ],
      ),
    );
  }
}

class _IssueCard extends StatelessWidget {
  const _IssueCard({required this.issue});
  final PCBuildIssue issue;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final isErr = issue.severity == 'error';
    final isWarn = issue.severity == 'warn';
    final fg = isErr ? p.danger : (isWarn ? p.warning : p.success);
    final bg = isErr ? p.dangerSoft : (isWarn ? p.warningSoft : p.successSoft);
    final icon = isErr
        ? Icons.error_outline_rounded
        : (isWarn ? Icons.warning_amber_rounded : Icons.check_circle_outline_rounded);
    final ruleName = buildRuleLabel(issue.rule);

    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 7),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(9),
        border: Border.all(color: fg.withValues(alpha: 0.45)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 1),
            child: Icon(icon, size: 15, color: fg),
          ),
          const SizedBox(width: 7),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (ruleName.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 2),
                    child: Text(ruleName, style: TextStyle(fontSize: 11, fontWeight: FontWeight.w800, color: fg)),
                  ),
                Text(
                  issue.message,
                  style: TextStyle(fontSize: 12, height: 1.4, fontWeight: FontWeight.w600, color: p.text),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _MiniStep extends StatelessWidget {
  const _MiniStep({required this.icon, this.onTap});
  final IconData icon;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Material(
      color: p.input,
      borderRadius: BorderRadius.circular(7),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(7),
        child: Container(
          width: 28,
          height: 22,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(7),
            border: Border.all(color: p.border),
          ),
          child: Icon(icon, size: 14, color: onTap == null ? p.textMuted : p.text),
        ),
      ),
    );
  }
}
