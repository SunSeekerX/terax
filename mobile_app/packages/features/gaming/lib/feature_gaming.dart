library feature_gaming;

import 'package:flutter/material.dart';
import 'package:terax_core/terax_core.dart';
import 'package:terax_kit/terax_kit.dart';

class GamingFeature implements TeraxFeature {
  const GamingFeature();

  @override
  String get id => 'gaming';
  @override
  String get title => '帧率';
  @override
  IconData get icon => Icons.sports_esports_rounded;

  @override
  Widget buildPage(BuildContext context, TeraxApiClient api) => _GamingPage(api: api);
}

class _GamingPage extends StatefulWidget {
  const _GamingPage({required this.api});
  final TeraxApiClient api;

  @override
  State<_GamingPage> createState() => _GamingPageState();
}

class _GamingPageState extends State<_GamingPage> {
  String _tab = 'gaming'; // 'gaming' | 'video'

  List<GameProfile> _games = const [];
  String _gameSlug = '';
  String _gpuSlug = 'rtx_4090_24g';
  String _cpuSlug = 'r7_9800x3d';
  String _mobileSocSlug = 'snapdragon_8_elite';
  String _resolution = '2160p';
  String _upscale = 'dlss_q';
  bool _frameGen = false;
  String _powerMode = '5w';
  bool _loadingGames = false;
  String? _gamesError;
  bool _loadingGame = false;
  String? _gameError;
  GamingEstimateResult? _gameResult;

  String _videoGpuSlug = 'rtx_5090_32g';
  String _videoCpuSlug = 'i5_13600k';
  bool _loadingVideo = false;
  String? _videoError;
  VideoCodecResult? _videoResult;
  bool _ensuredDefaults = false;
  int _gamesSeq = 0;
  int _gameSeq = 0;
  int _videoSeq = 0;
  TeraxAppState? _appState;

  void _syncPinned(TeraxAppState state) {
    state.setPinnedSlugs('gaming', [
      _gpuSlug,
      _cpuSlug,
      _mobileSocSlug,
      _videoGpuSlug,
      _videoCpuSlug,
    ]);
  }

  @override
  void initState() {
    super.initState();
    _init();
  }

  @override
  void dispose() {
    _appState?.clearPinnedSlugs('gaming');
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
        _gpuSlug,
        _cpuSlug,
        _mobileSocSlug,
        _videoGpuSlug,
        _videoCpuSlug,
      ]);
    }
    _syncPinned(state);
  }

  Future<bool> _loadGames() async {
    if (!mounted) return false;
    final seq = ++_gamesSeq;
    setState(() {
      _loadingGames = true;
      _gamesError = null;
    });
    try {
      final list = await widget.api.listGames();
      if (!mounted || seq != _gamesSeq) return false;
      final firstPc = list.where((g) => g.platform == 'pc').firstOrNull ?? list.firstOrNull;
      setState(() {
        _games = list;
        if (_gameSlug.isEmpty || !list.any((g) => g.slug == _gameSlug)) {
          _gameSlug = firstPc?.slug ?? '';
        }
        _loadingGames = false;
        _gamesError = list.isEmpty ? '暂无可用游戏基准数据' : null;
      });
      return list.isNotEmpty;
    } catch (e) {
      if (!mounted || seq != _gamesSeq) return false;
      setState(() {
        _loadingGames = false;
        _gamesError = e.toString();
      });
      return false;
    }
  }

  Future<void> _init() async {
    await _loadGames();
    if (!mounted) return;
    await Future.wait([
      if (_gameSlug.isNotEmpty) _runGaming(),
      _runVideo(),
    ]);
  }

  GameProfile? get _selectedGame => _games.where((g) => g.slug == _gameSlug).firstOrNull;
  bool get _isMobile => _selectedGame?.platform == 'mobile';

  Future<void> _runGaming() async {
    if (!mounted) return;
    if (_games.isEmpty || _gameSlug.isEmpty) {
      final loaded = await _loadGames();
      if (!mounted || !loaded || _gameSlug.isEmpty) return;
    }
    final seq = ++_gameSeq;
    setState(() {
      _loadingGame = true;
      _gameError = null;
    });
    try {
      final payload = _isMobile
          ? {
              'gameSlug': _gameSlug,
              'mobileSocSlug': _mobileSocSlug,
              'powerMode': _powerMode,
            }
          : {
              'gameSlug': _gameSlug,
              'gpuSlug': _gpuSlug,
              'cpuSlug': _cpuSlug,
              'resolution': _resolution,
              'upscale': _upscale,
              'frameGen': _frameGen,
            };
      final res = await widget.api.estimateGaming(payload);
      if (!mounted || seq != _gameSeq) return;
      setState(() {
        _gameResult = res;
        _loadingGame = false;
      });
    } catch (e) {
      if (!mounted || seq != _gameSeq) return;
      setState(() {
        _gameResult = null;
        _gameError = e.toString();
        _loadingGame = false;
      });
    }
  }

  Future<void> _runVideo() async {
    if (!mounted) return;
    final seq = ++_videoSeq;
    setState(() {
      _loadingVideo = true;
      _videoError = null;
    });
    try {
      final res = await widget.api.checkVideoCodecs(
        gpuSlug: _videoGpuSlug,
        cpuSlug: _videoCpuSlug,
      );
      if (!mounted || seq != _videoSeq) return;
      setState(() {
        _videoResult = res;
        _loadingVideo = false;
      });
    } catch (e) {
      if (!mounted || seq != _videoSeq) return;
      setState(() {
        _videoResult = null;
        _videoError = e.toString();
        _loadingVideo = false;
      });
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
            title: '游戏帧率与视频引擎',
            subtitle: 'PC / 手游 FPS 瓶颈推演 · 4:2:2 10-bit & AV1 矩阵',
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 8),
            child: TxSegmentedToggle<String>(
              value: _tab,
              items: const [
                ('gaming', '游戏帧率推演', Icons.sports_esports_rounded),
                ('video', '视频编解码矩阵', Icons.movie_filter_rounded),
              ],
              onChanged: (v) => setState(() => _tab = v),
            ),
          ),
          Expanded(
            child: _tab == 'gaming'
                ? _buildGamingTab(context, p, state)
                : _buildVideoTab(context, p, state),
          ),
        ],
      ),
    );
  }

  Widget _buildGamingTab(BuildContext context, TeraxPalette p, TeraxAppState state) {
    final gpus = state.byCategory('gpu');
    final cpus = state.byCategory('cpu');
    final socs = state.byCategory('mobile_soc');
    final curGpu = state.itemBySlug(_gpuSlug);
    final curCpu = state.itemBySlug(_cpuSlug);
    final curSoc = state.itemBySlug(_mobileSocSlug);

    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 22),
      children: [
        TxCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              TxPickerField(
                label: '游戏基准 (${_isMobile ? '手机端' : 'PC端'})',
                icon: Icons.videogame_asset_rounded,
                valueText: _selectedGame != null
                    ? '${_selectedGame!.name} · ${_selectedGame!.platform == 'mobile' ? '手游' : 'PC'}'
                    : (_loadingGames ? '正在加载游戏列表...' : '点击加载并选择游戏基准'),
                subtitle: _gamesError != null && _games.isEmpty ? '加载失败：$_gamesError（点击重试）' : null,
                onTap: () async {
                  if (_games.isEmpty) {
                    final ok = await _loadGames();
                    if (!mounted || !ok || _games.isEmpty) return;
                  }
                  final picked = await showTxPickerSheet<GameProfile>(
                    context: context,
                    title: '选择游戏测试基准',
                    items: _games,
                    labelOf: (g) => '${g.name} · ${g.platform == 'mobile' ? '手机端' : 'PC端'}',
                    subtitleOf: (g) => g.genre,
                  );
                  if (picked != null && mounted) {
                    setState(() => _gameSlug = picked.slug);
                    _runGaming();
                  }
                },
              ),
              const SizedBox(height: 9),
              if (_isMobile) ...[
                TxPickerField(
                  label: '手机 / 掌机 SoC',
                  icon: Icons.smartphone_rounded,
                  valueText: curSoc?.displayName ?? _mobileSocSlug,
                  subtitle: curSoc != null
                      ? '5W 稳态 ${curSoc.specs['sustained_5w_score'] ?? '-'} · ${curSoc.specs['process_nm'] ?? ''}'
                      : null,
                  onTap: () async {
                    final picked = await showTxHardwareSearchSheet(
                      context: context,
                      title: '选择移动端 SoC',
                      api: widget.api,
                      category: 'mobile_soc',
                      initialItems: socs.take(35).toList(),
                      selectedSlug: _mobileSocSlug,
                      subtitleOf: (s) => '5W 稳态 ${s.specs['sustained_5w_score'] ?? '-'} · ${s.specs['process_nm'] ?? ''}',
                    );
                    if (picked != null && mounted) {
                      setState(() => _mobileSocSlug = picked.slug);
                      _syncPinned(state);
                      state.cacheItem(picked);
                      _runGaming();
                    }
                  },
                ),
                const SizedBox(height: 10),
                Text('稳态功耗档位', style: TextStyle(fontSize: 11, color: p.textMuted)),
                const SizedBox(height: 6),
                TxSegmentedToggle<String>(
                  value: _powerMode,
                  items: const [
                    ('3w', '3W 低温', null),
                    ('5w', '5W 常规', null),
                    ('8w', '8W 满血', null),
                  ],
                  onChanged: (v) {
                    setState(() => _powerMode = v);
                    _runGaming();
                  },
                ),
              ] else ...[
                TxPickerField(
                  label: '显卡 GPU',
                  icon: Icons.memory_rounded,
                  valueText: curGpu?.displayName ?? _gpuSlug,
                  subtitle: curGpu != null
                      ? '${curGpu.specs['vram_gb'] ?? '-'}GB ${curGpu.specs['vram_type'] ?? ''} · 天梯 ${formatCompactNum(curGpu.tierScore)}'
                      : null,
                  onTap: () async {
                    final picked = await showTxHardwareSearchSheet(
                      context: context,
                      title: '搜索并选择显卡 GPU',
                      api: widget.api,
                      category: 'gpu',
                      initialItems: gpus.take(35).toList(),
                      selectedSlug: _gpuSlug,
                      subtitleOf: (d) => '${d.specs['vram_gb'] ?? '-'}GB · 天梯 ${formatCompactNum(d.tierScore)}',
                    );
                    if (picked != null && mounted) {
                      setState(() => _gpuSlug = picked.slug);
                      _syncPinned(state);
                      state.cacheItem(picked);
                      _runGaming();
                    }
                  },
                ),
                const SizedBox(height: 8),
                TxPickerField(
                  label: '搭配处理器 CPU',
                  icon: Icons.developer_board_rounded,
                  valueText: curCpu?.displayName ?? _cpuSlug,
                  subtitle: curCpu != null
                      ? '${curCpu.specs['cores'] ?? '-'}核 · L3 ${curCpu.specs['l3_cache_mb'] ?? '-'}MB'
                      : null,
                  onTap: () async {
                    final picked = await showTxHardwareSearchSheet(
                      context: context,
                      title: '搜索并选择处理器 CPU',
                      api: widget.api,
                      category: 'cpu',
                      initialItems: cpus.take(35).toList(),
                      selectedSlug: _cpuSlug,
                      subtitleOf: (c) => '${c.specs['cores'] ?? '-'}核 · L3 ${c.specs['l3_cache_mb'] ?? '-'}MB',
                    );
                    if (picked != null && mounted) {
                      setState(() => _cpuSlug = picked.slug);
                      _syncPinned(state);
                      state.cacheItem(picked);
                      _runGaming();
                    }
                  },
                ),
                const SizedBox(height: 10),
                Text('渲染分辨率', style: TextStyle(fontSize: 11, color: p.textMuted)),
                const SizedBox(height: 6),
                TxSegmentedToggle<String>(
                  value: _resolution,
                  items: const [
                    ('1080p', '1080P FHD', null),
                    ('1440p', '2K QHD', null),
                    ('2160p', '4K UHD', null),
                  ],
                  onChanged: (v) {
                    setState(() => _resolution = v);
                    _runGaming();
                  },
                ),
                const SizedBox(height: 10),
                Text('超分技术', style: TextStyle(fontSize: 11, color: p.textMuted)),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: const [
                    ('off', '原生分辨率'),
                    ('dlss_q', 'DLSS 质量'),
                    ('dlss_b', 'DLSS 平衡'),
                    ('fsr_q', 'FSR 质量'),
                  ].map((u) {
                    return TxFilterPill(
                      label: u.$2,
                      active: _upscale == u.$1,
                      onTap: () {
                        setState(() => _upscale = u.$1);
                        _runGaming();
                      },
                    );
                  }).toList(),
                ),
                const SizedBox(height: 8),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                  decoration: BoxDecoration(
                    color: p.surfaceSub,
                    borderRadius: BorderRadius.circular(9),
                    border: Border.all(color: p.divider),
                  ),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text('开启帧生成 (DLSS FG / FSR FG)', style: TextStyle(fontSize: 12.5, color: p.text)),
                      ),
                      Switch(
                        value: _frameGen,
                        activeThumbColor: p.accent,
                        onChanged: (v) {
                          setState(() => _frameGen = v);
                          _runGaming();
                        },
                      ),
                    ],
                  ),
                ),
              ],
              const SizedBox(height: 10),
              TxActionButton(
                label: _loadingGame ? '推演中...' : '开始帧率推演',
                icon: Icons.play_arrow_rounded,
                primary: true,
                expand: true,
                loading: _loadingGame,
                onTap: _runGaming,
              ),
            ],
          ),
        ),
        if (_gamesError != null && _games.isEmpty) ...[
          const SizedBox(height: 10),
          TxCard(
            backgroundColor: p.dangerSoft,
            borderColor: p.danger,
            child: Row(
              children: [
                Expanded(
                  child: Text('游戏列表加载失败：$_gamesError', style: TextStyle(fontSize: 12, color: p.danger)),
                ),
                const SizedBox(width: 8),
                TxActionButton(
                  label: '重试加载',
                  icon: Icons.refresh_rounded,
                  compact: true,
                  onTap: () async {
                    final ok = await _loadGames();
                    if (ok && mounted) _runGaming();
                  },
                ),
              ],
            ),
          ),
        ],
        if (_gameError != null) ...[
          const SizedBox(height: 10),
          TxCard(
            backgroundColor: p.dangerSoft,
            borderColor: p.danger,
            child: Text('帧率推演失败：$_gameError', style: TextStyle(fontSize: 12.5, color: p.danger)),
          ),
        ],
        if (_gameResult != null) ...[
          const SizedBox(height: 12),
          _buildGameResultCard(p, _gameResult!),
        ],
      ],
    );
  }

  Widget _buildGameResultCard(TeraxPalette p, GamingEstimateResult r) {
    final tone = r.vramOverflow
        ? TxTone.danger
        : r.bottleneck == 'balanced'
            ? TxTone.success
            : TxTone.accent;
    return TxCard(
      borderColor: p.toneColor(tone).withValues(alpha: 0.45),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  '${r.gameName} · ${r.resolution}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 14, fontWeight: FontWeight.w800, color: p.text),
                ),
              ),
              const SizedBox(width: 6),
              TxPill(
                label: r.vramOverflow ? '显存爆仓' : bottleneckLabel(r.bottleneck),
                tone: tone,
              ),
            ],
          ),
          const SizedBox(height: 12),
          Row(
            children: [
              Expanded(
                child: TxKpiTile(
                  label: '预估平均帧',
                  value: r.estAvgFps.toStringAsFixed(0),
                  unit: 'FPS',
                  tone: TxTone.success,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TxKpiTile(
                  label: '1% Low 帧',
                  value: r.est1PctLowFps.toStringAsFixed(0),
                  unit: 'FPS',
                  tone: TxTone.cyan,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TxKpiTile(
                  label: r.requiredVramGb > 0 ? '显存需/有' : '平台',
                  value: r.requiredVramGb > 0
                      ? '${r.requiredVramGb.toStringAsFixed(0)}/${r.availableVramGb.toStringAsFixed(0)}G'
                      : r.platform.toUpperCase(),
                  tone: r.vramOverflow ? TxTone.danger : TxTone.orange,
                ),
              ),
            ],
          ),
          if (r.bottleneckDetail.isNotEmpty) ...[
            const SizedBox(height: 10),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: p.surfaceSub,
                borderRadius: BorderRadius.circular(9),
                border: Border.all(color: p.divider),
              ),
              child: Text(r.bottleneckDetail, style: TextStyle(fontSize: 12, color: p.textSecondary, height: 1.4)),
            ),
          ],
          if (r.advice.isNotEmpty) ...[
            const SizedBox(height: 10),
            for (final a in r.advice)
              Padding(
                padding: const EdgeInsets.only(bottom: 4),
                child: Text('• $a', style: TextStyle(fontSize: 12, color: p.textSecondary, height: 1.4)),
              ),
          ],
        ],
      ),
    );
  }

  Widget _buildVideoTab(BuildContext context, TeraxPalette p, TeraxAppState state) {
    final devs = state.computeDevices;
    final cpus = state.byCategory('cpu');
    final curGpu = state.itemBySlug(_videoGpuSlug);
    final curCpu = state.itemBySlug(_videoCpuSlug);

    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 22),
      children: [
        TxCard(
          child: Column(
            children: [
              TxPickerField(
                label: '独立显卡 / 整机设备',
                icon: Icons.memory_rounded,
                valueText: curGpu?.displayName ?? _videoGpuSlug,
                subtitle: curGpu != null ? (curGpu.specs['nvenc_gen']?.toString() ?? curGpu.architecture) : null,
                onTap: () async {
                  final picked = await showTxHardwareSearchSheet(
                    context: context,
                    title: '选择显卡或整机设备',
                    api: widget.api,
                    computeOnly: true,
                    initialItems: devs.take(35).toList(),
                    selectedSlug: _videoGpuSlug,
                  );
                  if (picked != null && mounted) {
                    setState(() => _videoGpuSlug = picked.slug);
                    _syncPinned(state);
                    state.cacheItem(picked);
                    _runVideo();
                  }
                },
              ),
              const SizedBox(height: 8),
              TxPickerField(
                label: '搭配 CPU（查 Intel QuickSync 4:2:2 协同）',
                icon: Icons.developer_board_rounded,
                valueText: curCpu?.displayName ?? _videoCpuSlug,
                subtitle: curCpu?.specs['igpu_model']?.toString(),
                onTap: () async {
                  final picked = await showTxHardwareSearchSheet(
                    context: context,
                    title: '选择搭配 CPU',
                    api: widget.api,
                    category: 'cpu',
                    initialItems: cpus.take(35).toList(),
                    selectedSlug: _videoCpuSlug,
                    subtitleOf: (c) => c.specs['igpu_model']?.toString() ?? '${c.specs['cores'] ?? '-'}核',
                  );
                  if (picked != null && mounted) {
                    setState(() => _videoCpuSlug = picked.slug);
                    _syncPinned(state);
                    state.cacheItem(picked);
                    _runVideo();
                  }
                },
              ),
              const SizedBox(height: 10),
              TxActionButton(
                label: _loadingVideo ? '查询中...' : '刷新编解码硬件矩阵',
                icon: Icons.movie_creation_outlined,
                primary: true,
                expand: true,
                loading: _loadingVideo,
                onTap: _runVideo,
              ),
            ],
          ),
        ),
        if (_videoError != null) ...[
          const SizedBox(height: 10),
          TxCard(
            backgroundColor: p.dangerSoft,
            borderColor: p.danger,
            child: Text('查询编解码矩阵失败：$_videoError', style: TextStyle(fontSize: 12.5, color: p.danger)),
          ),
        ],
        if (_videoResult != null) ...[
          const SizedBox(height: 10),
          for (final row in _videoResult!.matrix)
            TxCard(
              margin: const EdgeInsets.only(bottom: 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(row.codec, style: txMonoStyle(p, size: 12.5, weight: FontWeight.w800)),
                      ),
                      TxPill(
                        label: row.decodeHw ? '硬解支持' : '软解',
                        tone: row.decodeHw ? TxTone.success : TxTone.danger,
                        compact: true,
                      ),
                      const SizedBox(width: 5),
                      TxPill(
                        label: row.encodeHw ? '硬编支持' : '无硬编',
                        tone: row.encodeHw ? TxTone.accent : TxTone.neutral,
                        compact: true,
                      ),
                    ],
                  ),
                  const SizedBox(height: 5),
                  Text('执行单元：${row.provider}', style: TextStyle(fontSize: 12, color: p.textSecondary)),
                  if (row.notes.isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(row.notes, style: TextStyle(fontSize: 11, color: p.textMuted)),
                  ],
                ],
              ),
            ),
          if (_videoResult!.workflowAdvice.isNotEmpty)
            TxCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('剪辑与压制工作流建议', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: p.text)),
                  const SizedBox(height: 6),
                  for (final n in _videoResult!.workflowAdvice)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 4),
                      child: Text('• $n', style: TextStyle(fontSize: 12, color: p.textSecondary, height: 1.4)),
                    ),
                ],
              ),
            ),
        ],
      ],
    );
  }
}
