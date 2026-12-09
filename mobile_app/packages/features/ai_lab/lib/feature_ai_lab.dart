library feature_ai_lab;

import 'package:flutter/material.dart';
import 'package:terax_core/terax_core.dart';
import 'package:terax_kit/terax_kit.dart';

class AiLabFeature implements TeraxFeature {
  const AiLabFeature();

  @override
  String get id => 'ai_lab';
  @override
  String get title => 'AI算力';
  @override
  IconData get icon => Icons.auto_awesome_rounded;

  @override
  Widget buildPage(BuildContext context, TeraxApiClient api) => _AiLabPage(api: api);
}

class _AiLabPage extends StatefulWidget {
  const _AiLabPage({required this.api});
  final TeraxApiClient api;

  @override
  State<_AiLabPage> createState() => _AiLabPageState();
}

class _AiLabPageState extends State<_AiLabPage> {
  List<AIModelProfile> _models = const [];
  String _deviceSlug = 'rtx_2080ti_22g_blower_mod';
  int _count = 2;
  String _modelSlug = 'qwen3_32b';
  String _quant = 'q4_k_m';
  int _contextLen = 16384;
  bool _running = false;
  String? _error;
  LLMEstimateResult? _result;
  int _lastLinkRev = -1;
  bool _ensuredDefault = false;
  int _estimateSeq = 0;
  int _modelsSeq = 0;
  bool _loadingModels = false;
  bool _modelPickerOpen = false;
  String? _modelsError;
  TeraxAppState? _appState;

  @override
  void initState() {
    super.initState();
    _init();
  }

  @override
  void dispose() {
    _appState?.clearPinnedSlugs('ai_lab');
    super.dispose();
  }

  Future<bool> _loadModels(int seq) async {
    setState(() {
      _loadingModels = true;
      _modelsError = null;
    });
    try {
      final list = await widget.api.listAIModels(taskType: 'llm');
      if (!mounted || seq != _modelsSeq) return false;
      setState(() {
        _models = list;
        _loadingModels = false;
        _modelsError = list.isEmpty ? '暂无可用模型，请稍后重试' : null;
      });
      return list.isNotEmpty;
    } catch (e) {
      if (!mounted || seq != _modelsSeq) return false;
      setState(() {
        _loadingModels = false;
        _modelsError = e.toString();
      });
      return false;
    }
  }

  Future<void> _init() async {
    final seq = ++_modelsSeq;
    final estimateSeq = _estimateSeq;
    final loaded = await _loadModels(seq);
    if (!mounted || seq != _modelsSeq || estimateSeq != _estimateSeq) return;
    if (loaded && !_models.any((m) => m.slug == _modelSlug)) {
      setState(() => _modelSlug = _models.first.slug);
    }
    await _runEstimate();
  }

  Future<void> _pickModel() async {
    if (_modelPickerOpen) return;
    _modelPickerOpen = true;
    try {
      if (_models.isEmpty) {
        final loaded = await _loadModels(++_modelsSeq);
        if (!mounted || !loaded) return;
      }
      final currentModel = _models.where((m) => m.slug == _modelSlug).firstOrNull;
      final picked = await showTxPickerSheet<AIModelProfile>(
        context: context,
        title: '选择开源大模型',
        items: _models,
        labelOf: (m) => '${m.name} (${formatCompactNum(m.paramsBillions)}B)',
        subtitleOf: (m) => m.architecture,
        selectedLabel: currentModel == null
            ? null
            : '${currentModel.name} (${formatCompactNum(currentModel.paramsBillions)}B)',
      );
      if (picked != null && mounted) {
        setState(() => _modelSlug = picked.slug);
        _runEstimate();
      }
    } finally {
      _modelPickerOpen = false;
    }
  }

  Future<void> _runEstimate() async {
    if (!mounted) return;
    final seq = ++_estimateSeq;
    setState(() {
      _running = true;
      _error = null;
      _result = null;
    });
    try {
      final res = await widget.api.estimateLLM(
        deviceSlug: _deviceSlug,
        count: _count,
        modelSlug: _modelSlug,
        quant: _quant,
        contextLen: _contextLen,
      );
      if (!mounted || seq != _estimateSeq) return;
      setState(() {
        _result = res;
        _running = false;
      });
    } catch (e) {
      if (!mounted || seq != _estimateSeq) return;
      setState(() {
        _result = null;
        _error = e.toString();
        _running = false;
      });
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final state = TeraxStateScope.of(context);
    _appState = state;
    if (!_ensuredDefault) {
      _ensuredDefault = true;
      state.ensureSlugsLoaded([_deviceSlug]);
    }
    if (state.pendingAiDeviceSlug != null && state.linkRevision != _lastLinkRev) {
      _lastLinkRev = state.linkRevision;
      _deviceSlug = state.pendingAiDeviceSlug!;
      state.ensureSlugsLoaded([_deviceSlug]);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _runEstimate();
      });
    }
    state.setPinnedSlugs('ai_lab', [_deviceSlug]);
  }

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    final state = TeraxStateScope.of(context);
    final devices = state.computeDevices;
    final currentDev = state.itemBySlug(_deviceSlug);
    final currentModel = _models.where((m) => m.slug == _modelSlug).firstOrNull;
    final singleVram = parseDouble(currentDev?.specs['vram_gb'] ?? currentDev?.specs['unified_memory_gb']);

    const quants = [
      ('q4_k_m', 'Q4_K_M'),
      ('q6_k', 'Q6_K'),
      ('fp8', 'FP8 / Q8'),
      ('fp16', 'FP16'),
      ('fp4', 'NVFP4'),
    ];
    const contexts = [
      (8192, '8K'),
      (16384, '16K'),
      (32768, '32K'),
      (65536, '64K'),
    ];

    return Scaffold(
      backgroundColor: p.canvas,
      body: Column(
        children: [
          const TxTopBar(
            title: 'AI 算力实验室',
            subtitle: '显存带宽 · KV Cache · 多卡通信损耗实时推演',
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
                          Icon(Icons.memory_rounded, size: 16, color: p.accent),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              '多卡 / 统一内存推理配置',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w800, color: p.text),
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 10),
                      TxPickerField(
                        label: '计算显卡 / AI 卡 / Mac Studio',
                        icon: Icons.developer_board_rounded,
                        valueText: currentDev?.displayName ?? _deviceSlug,
                        subtitle: currentDev != null
                            ? '${singleVram > 0 ? '${formatCompactNum(singleVram)}GB' : '-'} · ${formatBandwidth(parseNum(currentDev.specs['memory_bandwidth_gbs']))} · ${displayPriceInfo(currentDev).text}'
                            : '点击搜索全库显卡与统一内存设备',
                        onTap: () async {
                          final picked = await showTxHardwareSearchSheet(
                            context: context,
                            title: '选择计算显卡 / 整机设备',
                            api: widget.api,
                            computeOnly: true,
                            initialItems: devices.take(35).toList(),
                            selectedSlug: _deviceSlug,
                            subtitleOf: (d) {
                              final v = parseNum(d.specs['vram_gb'] ?? d.specs['unified_memory_gb']);
                              return '${v != null && v > 0 ? '${formatCompactNum(v)}GB' : '-'} · ${formatBandwidth(parseNum(d.specs['memory_bandwidth_gbs']))}';
                            },
                          );
                          if (picked != null && mounted) {
                            setState(() => _deviceSlug = picked.slug);
                            state.setPinnedSlugs('ai_lab', [_deviceSlug]);
                            state.cacheItem(picked);
                            _runEstimate();
                          }
                        },
                      ),
                      const SizedBox(height: 9),

                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 8),
                        decoration: BoxDecoration(
                          color: p.input,
                          borderRadius: BorderRadius.circular(p.controlRadius),
                          border: Border.all(color: p.border),
                        ),
                        child: Row(
                          children: [
                            Text('并行卡数', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600, color: p.textSecondary)),
                            const SizedBox(width: 8),
                            if (singleVram > 0)
                              Flexible(
                                child: TxPill(
                                  label: '总显存 ${formatCompactNum(singleVram * _count)}GB',
                                  tone: TxTone.cyan,
                                  mono: true,
                                  compact: true,
                                ),
                              ),
                            const Spacer(),
                            _StepBtn(
                              icon: Icons.remove_rounded,
                              onTap: _count > 1
                                  ? () {
                                      setState(() => _count--);
                                      _runEstimate();
                                    }
                                  : null,
                            ),
                            Padding(
                              padding: const EdgeInsets.symmetric(horizontal: 12),
                              child: Text('$_count 张', style: txMonoStyle(p, size: 14, weight: FontWeight.w800, color: p.accent)),
                            ),
                            _StepBtn(
                              icon: Icons.add_rounded,
                              onTap: _count < 8
                                  ? () {
                                      setState(() => _count++);
                                      _runEstimate();
                                    }
                                  : null,
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 9),

                      TxPickerField(
                        label: '开源大模型',
                        icon: Icons.hub_outlined,
                        valueText: currentModel != null
                            ? '${currentModel.name} (${formatCompactNum(currentModel.paramsBillions)}B)'
                            : _modelSlug,
                        subtitle: _loadingModels ? '正在加载模型列表...' : currentModel?.architecture,
                        onTap: _pickModel,
                      ),
                      if (_modelsError != null) ...[
                        const SizedBox(height: 6),
                        Text('模型列表加载失败：$_modelsError，点击模型字段重试',
                            style: TextStyle(fontSize: 12, color: p.danger)),
                      ],
                      const SizedBox(height: 10),

                      Text('量化精度', style: TextStyle(fontSize: 11, color: p.textMuted)),
                      const SizedBox(height: 6),
                      Wrap(
                        spacing: 6,
                        runSpacing: 6,
                        children: quants.map((q) {
                          return TxFilterPill(
                            label: q.$2,
                            active: _quant == q.$1,
                            onTap: () {
                              setState(() => _quant = q.$1);
                              _runEstimate();
                            },
                          );
                        }).toList(),
                      ),
                      const SizedBox(height: 10),

                      Text('上下文长度 (KV Cache)', style: TextStyle(fontSize: 11, color: p.textMuted)),
                      const SizedBox(height: 6),
                      Wrap(
                        spacing: 6,
                        runSpacing: 6,
                        children: contexts.map((c) {
                          return TxFilterPill(
                            label: c.$2,
                            active: _contextLen == c.$1,
                            onTap: () {
                              setState(() => _contextLen = c.$1);
                              _runEstimate();
                            },
                          );
                        }).toList(),
                      ),
                      const SizedBox(height: 12),

                      TxActionButton(
                        label: _running ? '正在实时推演...' : '重新实时测算',
                        icon: Icons.bolt_rounded,
                        primary: true,
                        expand: true,
                        loading: _running,
                        onTap: _runEstimate,
                      ),
                    ],
                  ),
                ),

                if (_error != null) ...[
                  const SizedBox(height: 10),
                  TxCard(
                    backgroundColor: p.dangerSoft,
                    borderColor: p.danger,
                    child: Text('测算失败：$_error', style: TextStyle(fontSize: 12.5, color: p.danger)),
                  ),
                ],

                if (_result != null) ...[
                  const SizedBox(height: 12),
                  _buildResultCard(context, p, _result!),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildResultCard(BuildContext context, TeraxPalette p, LLMEstimateResult r) {
    final fitTone = r.fitStatus == 'ok'
        ? TxTone.success
        : r.fitStatus == 'tight'
            ? TxTone.warning
            : TxTone.danger;
    final fitLabel = r.fitStatus == 'ok'
        ? '显存充裕 · 畅跑'
        : r.fitStatus == 'tight'
            ? '显存吃紧 · 控上下文'
            : '显存爆仓';
    final ratio = r.totalVramGb > 0 ? (r.requiredVramGb / r.totalVramGb) : 1.0;

    return TxCard(
      borderColor: p.toneColor(fitTone).withValues(alpha: 0.45),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  r.modelName,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 14, fontWeight: FontWeight.w800, color: p.text),
                ),
              ),
              const SizedBox(width: 6),
              TxPill(label: fitLabel, tone: fitTone),
            ],
          ),
          const SizedBox(height: 12),

          Row(
            children: [
              Flexible(
                child: Text(
                  '显存占用估算',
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
                      '${r.requiredVramGb.toStringAsFixed(1)}/${r.totalVramGb.toStringAsFixed(0)} GB (${(ratio * 100).round()}%)',
                      style: txMonoStyle(p, size: 12, weight: FontWeight.w800, color: p.toneColor(fitTone)),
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
              minHeight: 9,
              backgroundColor: p.surfaceSub,
              valueColor: AlwaysStoppedAnimation(p.toneColor(fitTone)),
            ),
          ),
          const SizedBox(height: 12),

          Row(
            children: [
              Expanded(
                child: _ResultStatBox(
                  title: '预估速度',
                  value: '${r.estTokPerSecLow.toStringAsFixed(0)}~${r.estTokPerSecHigh.toStringAsFixed(0)}',
                  caption: 'tokens/s',
                  color: p.success,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: _ResultStatBox(
                  title: '满载功耗',
                  value: formatWatts(r.totalTdpWatts),
                  caption: '多卡峰值',
                  color: p.orange,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: _ResultStatBox(
                  title: '小时电费',
                  value: '¥${r.elecCostPerHourCny.toStringAsFixed(2)}',
                  caption: '峰谷估算',
                  color: p.cyan,
                ),
              ),
            ],
          ),

          if (r.advice.isNotEmpty) ...[
            const SizedBox(height: 12),
            Text('工程部署建议', style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: p.text)),
            const SizedBox(height: 6),
            for (final tip in r.advice)
              Padding(
                padding: const EdgeInsets.only(bottom: 5),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Padding(
                      padding: const EdgeInsets.only(top: 2),
                      child: Icon(Icons.check_circle_outline_rounded, size: 14, color: p.accent),
                    ),
                    const SizedBox(width: 6),
                    Expanded(
                      child: Text(tip, style: TextStyle(fontSize: 12, color: p.textSecondary, height: 1.4)),
                    ),
                  ],
                ),
              ),
          ],
        ],
      ),
    );
  }
}

class _ResultStatBox extends StatelessWidget {
  const _ResultStatBox({
    required this.title,
    required this.value,
    required this.caption,
    required this.color,
  });

  final String title;
  final String value;
  final String caption;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
      decoration: BoxDecoration(
        color: p.surfaceSub,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: p.divider),
      ),
      child: Column(
        children: [
          Text(title, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontSize: 10.5, color: p.textMuted)),
          const SizedBox(height: 4),
          FittedBox(
            fit: BoxFit.scaleDown,
            child: Text(value, style: txMonoStyle(p, size: 15.5, weight: FontWeight.w800, color: color)),
          ),
          const SizedBox(height: 1),
          Text(caption, maxLines: 1, overflow: TextOverflow.ellipsis, style: txMonoStyle(p, size: 10, color: p.textMuted)),
        ],
      ),
    );
  }
}

class _StepBtn extends StatelessWidget {
  const _StepBtn({required this.icon, this.onTap});
  final IconData icon;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final p = TeraxThemeScope.paletteOf(context);
    return Material(
      color: p.card,
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(8),
        child: Container(
          width: 30,
          height: 30,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: p.border),
          ),
          child: Icon(icon, size: 16, color: onTap == null ? p.textMuted : p.text),
        ),
      ),
    );
  }
}
