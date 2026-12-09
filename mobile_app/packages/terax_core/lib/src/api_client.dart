import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';
import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'api_client_http_stub.dart'
    if (dart.library.io) 'api_client_http_io.dart';
import 'models.dart';

/// 单一真源 HTTP 客户端，对接 TeraX Go 后端 /api/terax/*
class TeraxApiClient {
  TeraxApiClient({
    required String baseUrl,
    http.Client? client,
    this.maxResponseBytes = defaultMaxResponseBytes,
    this.requestTimeout = defaultRequestTimeout,
    bool allowInsecureHttp = false,
  })  : baseUrl = _validateBaseUrl(baseUrl, allowInsecureHttp: allowInsecureHttp),
        _client = client ?? createDefaultHttpClient(requestTimeout),
        _ownsClient = client == null;

  static const int defaultMaxResponseBytes = 5 * 1024 * 1024; // 5 MiB 响应体上限
  static const Duration defaultRequestTimeout = Duration(seconds: 12);

  final String baseUrl;
  final http.Client _client;
  final bool _ownsClient;
  final int maxResponseBytes;
  final Duration requestTimeout;

  void close() {
    if (_ownsClient) {
      _client.close();
    }
  }

  static String _validateBaseUrl(String raw, {required bool allowInsecureHttp}) {
    final trimmed = raw.trim().replaceAll(RegExp(r'/+$'), '');
    final uri = Uri.tryParse(trimmed);
    if (uri == null || !uri.hasScheme || uri.host.isEmpty) {
      throw ArgumentError.value(raw, 'baseUrl', 'Invalid TeraX API base URL');
    }
    final scheme = uri.scheme.toLowerCase();
    if (scheme != 'https' && scheme != 'http') {
      throw ArgumentError.value(raw, 'baseUrl', 'Only http/https schemes are allowed');
    }
    if (kReleaseMode && !allowInsecureHttp) {
      if (scheme != 'https') {
        throw StateError('Release builds require an HTTPS TERAX_API_BASE endpoint');
      }
      final host = uri.host
          .toLowerCase()
          .replaceAll(RegExp(r'^\[|\]$'), '')
          .replaceAll(RegExp(r'\.+$'), '');
      final isLoopback = host.isEmpty ||
          host == 'localhost' ||
          host.endsWith('.localhost') ||
          host == '10.0.2.2' ||
          host == '0.0.0.0' ||
          host == '::1' ||
          host == '::' ||
          RegExp(r'^127(?:\.\d{1,3}){3}$').hasMatch(host) ||
          RegExp(r'^::ffff:(?:127(?:\.\d{1,3}){3}|7f[0-9a-f]{2}:[0-9a-f]{1,4}|0\.0\.0\.0|0:0)$',
                  caseSensitive: false)
              .hasMatch(host);
      if (isLoopback) {
        throw StateError('Release builds must not target loopback API host: $host');
      }
    }
    return trimmed;
  }

  static int _asInt(dynamic value, int fallback) {
    if (value is int) return value;
    if (value is num) return value.toInt();
    if (value is String) {
      final parsed = num.tryParse(value.trim());
      if (parsed != null) return parsed.toInt();
    }
    return fallback;
  }

  void _cancelResponseStream(http.ByteStream stream) {
    final sub = stream.listen((_) {}, onError: (_) {}, cancelOnError: true);
    unawaited(sub.cancel().catchError((_) {}));
  }

  /// 带统一超时、字节上限与底层连接立即中止的响应读取：
  /// 无论在建连/等待响应头阶段还是流读取阶段超时或超限，都会立刻触发 abortTrigger（中止底层 HttpClientRequest / TCP 套接字）
  /// 并 cancel 底层流订阅以释放连接。
  Future<List<int>> _sendAndReadBoundedBytes(
    http.BaseRequest Function(Future<void> abortTrigger) buildRequest,
  ) {
    final completer = Completer<List<int>>();
    final abortCompleter = Completer<void>();
    StreamSubscription<List<int>>? activeSub;
    var timedOut = false;

    void triggerAbort() {
      if (!abortCompleter.isCompleted) {
        abortCompleter.complete();
      }
    }

    void finishError(Object error, [StackTrace? stackTrace]) {
      triggerAbort();
      if (completer.isCompleted) return;
      final sub = activeSub;
      activeSub = null;
      if (sub != null) {
        unawaited(sub.cancel().catchError((_) {}));
      }
      completer.completeError(error, stackTrace);
    }

    final timer = Timer(requestTimeout, () {
      timedOut = true;
      finishError(TimeoutException('TeraX API request timed out', requestTimeout));
    });

    void finishOk(List<int> bytes) {
      timer.cancel();
      if (completer.isCompleted) return;
      activeSub = null;
      completer.complete(bytes);
    }

    final request = buildRequest(abortCompleter.future);
    _client.send(request).then((streamed) {
      if (timedOut || completer.isCompleted) {
        triggerAbort();
        _cancelResponseStream(streamed.stream);
        return;
      }
      final contentLength = streamed.contentLength;
      if (contentLength != null && contentLength > maxResponseBytes) {
        timer.cancel();
        triggerAbort();
        _cancelResponseStream(streamed.stream);
        finishError(StateError('Response exceeds maximum allowed size ($maxResponseBytes bytes)'));
        return;
      }
      if (streamed.statusCode >= 400) {
        timer.cancel();
        triggerAbort();
        _cancelResponseStream(streamed.stream);
        finishError(StateError('HTTP ${streamed.statusCode}'));
        return;
      }
      final builder = BytesBuilder(copy: false);
      var totalBytes = 0;
      activeSub = streamed.stream.listen(
        (chunk) {
          if (timedOut || completer.isCompleted) return;
          totalBytes += chunk.length;
          if (totalBytes > maxResponseBytes) {
            timer.cancel();
            finishError(StateError('Response exceeds maximum allowed size ($maxResponseBytes bytes)'));
            return;
          }
          builder.add(chunk);
        },
        onError: (Object error, StackTrace st) {
          timer.cancel();
          finishError(error, st);
        },
        onDone: () {
          finishOk(builder.takeBytes());
        },
        cancelOnError: true,
      );
    }).catchError((Object error, StackTrace st) {
      timer.cancel();
      finishError(error, st);
    });

    return completer.future;
  }

  Future<Map<String, dynamic>> _sendAndDecode(
    http.BaseRequest Function(Future<void> abortTrigger) buildRequest,
  ) async {
    final bytes = await _sendAndReadBoundedBytes(buildRequest);
    final bodyText = utf8.decode(bytes, allowMalformed: false);
    final decoded = jsonDecode(bodyText);
    if (decoded is! Map) {
      throw const FormatException('Expected JSON object response from TeraX API');
    }
    final map = Map<String, dynamic>.from(decoded);
    final code = map['code'];
    if (code != null && code != 200) {
      throw StateError(map['msg']?.toString() ?? 'TeraX API error');
    }
    return map;
  }

  Future<dynamic> _getRaw(String path) async {
    final decoded = await _sendAndDecode(
      (abortTrigger) => http.AbortableRequest('GET', Uri.parse('$baseUrl$path'), abortTrigger: abortTrigger),
    );
    return decoded['data'];
  }

  Future<Map<String, dynamic>> getJson(String path) async {
    final raw = await _getRaw(path);
    return Map<String, dynamic>.from((raw as Map?) ?? const {});
  }

  Future<Map<String, dynamic>> postJson(String path, Map<String, dynamic> body) async {
    final decoded = await _sendAndDecode(
      (abortTrigger) => http.AbortableRequest('POST', Uri.parse('$baseUrl$path'), abortTrigger: abortTrigger)
        ..headers['Content-Type'] = 'application/json'
        ..body = jsonEncode(body),
    );
    return Map<String, dynamic>.from((decoded['data'] as Map?) ?? const {});
  }

  Future<CatalogStats> getStats() async {
    final data = await getJson('/stats');
    return CatalogStats.fromJson(data);
  }

  Future<List<HardwareCategoryMeta>> getCategories() async {
    final raw = await _getRaw('/categories');
    final list = raw is List ? raw : ((raw is Map ? raw['list'] : null) as List?) ?? const [];
    return list
        .whereType<Map>()
        .map((e) => HardwareCategoryMeta.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<CatalogFacets> getFacets({
    String category = '',
    String keyword = '',
    bool moddedOnly = false,
  }) async {
    final q = Uri(queryParameters: {
      if (category.isNotEmpty) 'category': category,
      if (keyword.isNotEmpty) 'keyword': keyword,
      if (moddedOnly) 'moddedOnly': 'true',
    }).query;
    final data = await getJson(q.isEmpty ? '/facets' : '/facets?$q');
    return CatalogFacets.fromJson(data);
  }

  Future<CatalogPageResult> listItemsPage({
    String category = '',
    String keyword = '',
    bool moddedOnly = false,
    String brand = '',
    String kind = '',
    String sortBy = 'tier_desc',
    int page = 1,
    int pageSize = 30,
  }) async {
    final safeSize = pageSize.clamp(1, 500);
    final q = Uri(queryParameters: {
      if (category.isNotEmpty) 'category': category,
      if (keyword.isNotEmpty) 'keyword': keyword,
      if (moddedOnly) 'moddedOnly': 'true',
      if (brand.isNotEmpty) 'brand': brand,
      if (kind.isNotEmpty) 'kind': kind,
      if (sortBy.isNotEmpty) 'sortBy': sortBy,
      'page': '$page',
      'pageSize': '$safeSize',
    }).query;
    final data = await getJson('/items?$q');
    final list = (data['list'] as List?) ?? const [];
    final items = list
        .whereType<Map>()
        .map((e) => EffectiveHardwareItem.fromJson(Map<String, dynamic>.from(e)))
        .toList();
    return CatalogPageResult(
      items: items,
      total: _asInt(data['total'], items.length),
      page: _asInt(data['page'], page),
      pageSize: _asInt(data['pageSize'], safeSize),
    );
  }

  Future<List<EffectiveHardwareItem>> listItems({
    String category = '',
    String keyword = '',
    bool moddedOnly = false,
    String brand = '',
    String sortBy = 'tier_desc',
    int page = 1,
    int pageSize = 40,
  }) async {
    final res = await listItemsPage(
      category: category,
      keyword: keyword,
      moddedOnly: moddedOnly,
      brand: brand,
      sortBy: sortBy,
      page: page,
      pageSize: pageSize,
    );
    return res.items;
  }

  Future<EffectiveHardwareItem?> getItemBySlug(String slug) async {
    if (slug.trim().isEmpty) return null;
    final data = await getJson('/items/${Uri.encodeComponent(slug.trim())}');
    final raw = data['item'];
    if (raw is Map) {
      return EffectiveHardwareItem.fromJson(Map<String, dynamic>.from(raw));
    }
    return null;
  }

  Future<List<EffectiveHardwareItem>> compareBySlugs(List<String> slugs) async {
    if (slugs.length < 2) {
      final out = <EffectiveHardwareItem>[];
      for (final s in slugs) {
        final it = await getItemBySlug(s);
        if (it != null) out.add(it);
      }
      return out;
    }
    final data = await postJson('/compare', {'slugs': slugs.take(6).toList()});
    final list = (data['items'] as List?) ?? const [];
    final out = <EffectiveHardwareItem>[];
    for (final entry in list) {
      if (entry is Map && entry['item'] is Map) {
        out.add(EffectiveHardwareItem.fromJson(Map<String, dynamic>.from(entry['item'] as Map)));
      }
    }
    return out;
  }

  Future<LeaderboardResponse> getLeaderboardPage(
    String category,
    String metric, {
    int limit = 200,
  }) async {
    final q = Uri(queryParameters: {
      'category': category,
      'metric': metric,
      'limit': '$limit',
    }).query;
    final data = await getJson('/leaderboard?$q');
    final list = (data['list'] as List?) ?? const [];
    final rows = list
        .whereType<Map>()
        .map((e) => LeaderboardRow.fromJson(Map<String, dynamic>.from(e)))
        .toList();
    return LeaderboardResponse(
      total: _asInt(data['total'], rows.length),
      rows: rows,
    );
  }

  Future<List<LeaderboardRow>> getLeaderboard(String category, String metric) async {
    final res = await getLeaderboardPage(category, metric);
    return res.rows;
  }

  Future<List<AIModelProfile>> listAIModels({String taskType = 'llm'}) async {
    final q = Uri(queryParameters: {if (taskType.isNotEmpty) 'taskType': taskType}).query;
    final data = await getJson('/ai/models?$q');
    final list = (data['list'] as List?) ?? const [];
    return list
        .whereType<Map>()
        .map((e) => AIModelProfile.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<LLMEstimateResult> estimateLLM({
    required String deviceSlug,
    required int count,
    required String modelSlug,
    required String quant,
    required int contextLen,
  }) async {
    final data = await postJson('/ai/llm/estimate', {
      'devices': [
        {'slug': deviceSlug, 'count': count},
      ],
      'modelSlug': modelSlug,
      'quant': quant,
      'contextLen': contextLen,
    });
    return LLMEstimateResult.fromJson(data);
  }

  Future<List<GameProfile>> listGames() async {
    final data = await getJson('/gaming/games');
    final list = (data['list'] as List?) ?? const [];
    return list
        .whereType<Map>()
        .map((e) => GameProfile.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<GamingEstimateResult> estimateGaming(Map<String, dynamic> payload) async {
    final data = await postJson('/gaming/estimate', payload);
    return GamingEstimateResult.fromJson(data);
  }

  Future<VideoCodecResult> checkVideoCodecs({String? gpuSlug, String? cpuSlug}) async {
    final data = await postJson('/video/codecs', {
      if (gpuSlug != null && gpuSlug.isNotEmpty) 'gpuSlug': gpuSlug,
      if (cpuSlug != null && cpuSlug.isNotEmpty) 'cpuSlug': cpuSlug,
    });
    return VideoCodecResult.fromJson(data);
  }

  Future<PCBuildCheckResult> checkPCBuild(List<Map<String, dynamic>> parts) async {
    final data = await postJson('/pc-builder/check', {'parts': parts});
    return PCBuildCheckResult.fromJson(data);
  }

  Future<List<SNRuleProfile>> listSNRules() async {
    final data = await getJson('/verify/sn-rules');
    final list = (data['list'] as List?) ?? const [];
    return list
        .whereType<Map>()
        .map((e) => SNRuleProfile.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<List<EffectiveHardwareItem>> listModGallery() async {
    final data = await getJson('/verify/mod-gallery');
    final list = (data['list'] as List?) ?? const [];
    return list
        .whereType<Map>()
        .map((e) => EffectiveHardwareItem.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }

  Future<SNDecodeResult> decodeSN(String brand, String serialNumber) async {
    final data = await postJson('/verify/sn-decode', {
      'brand': brand,
      'serialNumber': serialNumber,
    });
    return SNDecodeResult.fromJson(data);
  }
}
