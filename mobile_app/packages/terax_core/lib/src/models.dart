double _parseDouble(dynamic value, [double fallback = 0]) {
  if (value is num) return value.isFinite ? value.toDouble() : fallback;
  if (value is String) {
    final parsed = double.tryParse(value.trim());
    if (parsed != null && parsed.isFinite) return parsed;
  }
  return fallback;
}

int _parseInt(dynamic value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.isFinite ? value.toInt() : fallback;
  if (value is String) {
    final trimmed = value.trim();
    final i = int.tryParse(trimmed);
    if (i != null) return i;
    final d = double.tryParse(trimmed);
    if (d != null && d.isFinite) return d.toInt();
  }
  return fallback;
}

bool _parseBool(dynamic value, [bool fallback = false]) {
  if (value is bool) return value;
  if (value is num) return value != 0;
  if (value is String) {
    switch (value.trim().toLowerCase()) {
      case 'true':
      case '1':
      case 'yes':
        return true;
      case 'false':
      case '0':
      case 'no':
        return false;
    }
  }
  return fallback;
}

class ThermalPadSpec {
  const ThermalPadSpec({
    required this.zone,
    required this.thicknessMm,
    this.conductivityWmk = 0,
    this.notes = '',
  });

  final String zone;
  final double thicknessMm;
  final double conductivityWmk;
  final String notes;

  factory ThermalPadSpec.fromJson(Map<String, dynamic> j) => ThermalPadSpec(
        zone: (j['zone'] ?? '').toString(),
        thicknessMm: _parseDouble(j['thicknessMm']),
        conductivityWmk: _parseDouble(j['conductivityWmk']),
        notes: (j['notes'] ?? '').toString(),
      );
}

class HardwareBenchmark {
  const HardwareBenchmark({
    required this.suite,
    required this.score,
    this.scenario = '',
    this.unit = '',
    this.powerWatts = 0,
    this.tempC = 0,
    this.source = '',
  });

  final String suite;
  final String scenario;
  final double score;
  final String unit;
  final double powerWatts;
  final double tempC;
  final String source;

  factory HardwareBenchmark.fromJson(Map<String, dynamic> j) => HardwareBenchmark(
        suite: (j['suite'] ?? '').toString(),
        scenario: (j['scenario'] ?? '').toString(),
        score: _parseDouble(j['score']),
        unit: (j['unit'] ?? '').toString(),
        powerWatts: _parseDouble(j['powerWatts']),
        tempC: _parseDouble(j['tempC']),
        source: (j['source'] ?? '').toString(),
      );
}

class EffectiveHardwareItem {
  const EffectiveHardwareItem({
    required this.slug,
    required this.category,
    required this.kind,
    required this.brand,
    required this.displayName,
    required this.tierScore,
    required this.tdpWatts,
    required this.refStreetCny,
    required this.isModded,
    required this.specs,
    this.series = '',
    this.modelName = '',
    this.variantName = '',
    this.architecture = '',
    this.dieCode = '',
    this.releaseYear = 0,
    this.msrpCny = 0,
    this.imageUrl = '',
    this.modType = '',
    this.modRiskLevel = 'none',
    this.driverNotes = '',
    this.warrantyPolicy = '',
    this.tags = const [],
    this.knownPitfalls = const [],
    this.thermalPads = const [],
    this.benchmarks = const [],
    this.deltaSpecs = const {},
  });

  final String slug;
  final String category;
  final String kind;
  final String brand;
  final String series;
  final String modelName;
  final String variantName;
  final String displayName;
  final String architecture;
  final String dieCode;
  final int releaseYear;
  final double tierScore;
  final double tdpWatts;
  final double msrpCny;
  final double refStreetCny;
  final String imageUrl;
  final bool isModded;
  final String modType;
  final String modRiskLevel;
  final String driverNotes;
  final String warrantyPolicy;
  final List<String> tags;
  final List<String> knownPitfalls;
  final List<ThermalPadSpec> thermalPads;
  final List<HardwareBenchmark> benchmarks;
  final Map<String, dynamic> specs;
  final Map<String, dynamic> deltaSpecs;

  factory EffectiveHardwareItem.fromJson(Map<String, dynamic> j) {
    return EffectiveHardwareItem(
      slug: (j['slug'] ?? '').toString(),
      category: (j['category'] ?? '').toString(),
      kind: (j['kind'] ?? 'base').toString(),
      brand: (j['brand'] ?? '').toString(),
      series: (j['series'] ?? '').toString(),
      modelName: (j['modelName'] ?? '').toString(),
      variantName: (j['variantName'] ?? '').toString(),
      displayName: (j['displayName'] ?? '').toString(),
      architecture: (j['architecture'] ?? '').toString(),
      dieCode: (j['dieCode'] ?? '').toString(),
      releaseYear: _parseInt(j['releaseYear']),
      tierScore: _parseDouble(j['tierScore']),
      tdpWatts: _parseDouble(j['tdpWatts']),
      msrpCny: _parseDouble(j['msrpCny']),
      refStreetCny: _parseDouble(j['refStreetCny']),
      imageUrl: (j['imageUrl'] ?? '').toString(),
      isModded: _parseBool(j['isModded']),
      modType: (j['modType'] ?? '').toString(),
      modRiskLevel: (j['modRiskLevel'] ?? 'none').toString(),
      driverNotes: (j['driverNotes'] ?? '').toString(),
      warrantyPolicy: (j['warrantyPolicy'] ?? '').toString(),
      tags: ((j['tags'] as List?) ?? const []).map((e) => e.toString()).toList(),
      knownPitfalls: ((j['knownPitfalls'] as List?) ?? const []).map((e) => e.toString()).toList(),
      thermalPads: ((j['thermalPads'] as List?) ?? const [])
          .whereType<Map>()
          .map((e) => ThermalPadSpec.fromJson(Map<String, dynamic>.from(e)))
          .toList(),
      benchmarks: ((j['benchmarks'] as List?) ?? const [])
          .whereType<Map>()
          .map((e) => HardwareBenchmark.fromJson(Map<String, dynamic>.from(e)))
          .toList(),
      specs: Map<String, dynamic>.from((j['specs'] as Map?) ?? const {}),
      deltaSpecs: Map<String, dynamic>.from((j['deltaSpecs'] as Map?) ?? const {}),
    );
  }
}

class CatalogPageResult {
  const CatalogPageResult({
    this.items = const [],
    this.total = 0,
    this.page = 1,
    this.pageSize = 30,
  });

  final List<EffectiveHardwareItem> items;
  final int total;
  final int page;
  final int pageSize;

  bool get hasMore => items.length < total;
}

class FacetBucket {
  const FacetBucket({required this.value, required this.count});
  final String value;
  final int count;

  factory FacetBucket.fromJson(Map<String, dynamic> j) => FacetBucket(
        value: (j['value'] ?? '').toString(),
        count: _parseInt(j['count']),
      );
}

class CatalogFacets {
  const CatalogFacets({
    this.total = 0,
    this.moddedTotal = 0,
    this.categories = const [],
    this.brands = const [],
    this.architectures = const [],
  });

  final int total;
  final int moddedTotal;
  final List<FacetBucket> categories;
  final List<FacetBucket> brands;
  final List<FacetBucket> architectures;

  Map<String, int> get byCategory => {for (final b in categories) b.value: b.count};

  int get allCategoryTotal => categories.fold(0, (acc, b) => acc + b.count);

  factory CatalogFacets.fromJson(Map<String, dynamic> j) => CatalogFacets(
        total: _parseInt(j['total']),
        moddedTotal: _parseInt(j['moddedTotal']),
        categories: ((j['categories'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => FacetBucket.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        brands: ((j['brands'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => FacetBucket.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        architectures: ((j['architectures'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => FacetBucket.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
      );
}

class HardwareCategoryMeta {
  const HardwareCategoryMeta({
    required this.key,
    required this.label,
    this.group = '',
    this.order = 0,
  });

  final String key;
  final String label;
  final String group;
  final int order;

  factory HardwareCategoryMeta.fromJson(Map<String, dynamic> j) => HardwareCategoryMeta(
        key: (j['key'] ?? '').toString(),
        label: (j['label'] ?? j['key'] ?? '').toString(),
        group: (j['group'] ?? '').toString(),
        order: _parseInt(j['order']),
      );
}

class CatalogStats {
  const CatalogStats({
    this.totalItems = 0,
    this.moddedItems = 0,
    this.categoryCount = 0,
    this.aiModelCount = 0,
    this.gameCount = 0,
    this.snRuleCount = 0,
    this.mediaDriver = '',
    this.byCategory = const {},
  });

  final int totalItems;
  final int moddedItems;
  final int categoryCount;
  final int aiModelCount;
  final int gameCount;
  final int snRuleCount;
  final String mediaDriver;
  final Map<String, int> byCategory;

  factory CatalogStats.fromJson(Map<String, dynamic> j) {
    final rawByCat = (j['byCategory'] as Map?) ?? const {};
    final mapped = <String, int>{};
    rawByCat.forEach((k, v) {
      mapped[k.toString()] = _parseInt(v);
    });
    return CatalogStats(
      totalItems: _parseInt(j['totalItems']),
      moddedItems: _parseInt(j['moddedItems']),
      categoryCount: _parseInt(j['categoryCount']),
      aiModelCount: _parseInt(j['aiModelCount']),
      gameCount: _parseInt(j['gameCount']),
      snRuleCount: _parseInt(j['snRuleCount']),
      mediaDriver: (j['mediaDriver'] ?? '').toString(),
      byCategory: mapped,
    );
  }
}

class LeaderboardRow {
  const LeaderboardRow({
    required this.rank,
    required this.item,
    required this.metricValue,
    this.metricKey = 'tier_score',
    this.metricUnit = '',
  });

  final int rank;
  final EffectiveHardwareItem item;
  final double metricValue;
  final String metricKey;
  final String metricUnit;

  factory LeaderboardRow.fromJson(Map<String, dynamic> j) => LeaderboardRow(
        rank: _parseInt(j['rank']),
        item: EffectiveHardwareItem.fromJson(Map<String, dynamic>.from((j['item'] as Map?) ?? const {})),
        metricValue: _parseDouble(j['metricValue']),
        metricKey: (j['metricKey'] ?? 'tier_score').toString(),
        metricUnit: (j['metricUnit'] ?? '').toString(),
      );
}

class LeaderboardResponse {
  const LeaderboardResponse({
    this.total = 0,
    this.rows = const [],
  });

  final int total;
  final List<LeaderboardRow> rows;
}

class AIModelProfile {
  const AIModelProfile({
    required this.slug,
    required this.name,
    required this.paramsBillions,
    this.taskType = 'llm',
    this.architecture = '',
  });

  final String slug;
  final String name;
  final double paramsBillions;
  final String taskType;
  final String architecture;

  factory AIModelProfile.fromJson(Map<String, dynamic> j) => AIModelProfile(
        slug: (j['slug'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        paramsBillions: _parseDouble(j['paramsBillions']),
        taskType: (j['taskType'] ?? 'llm').toString(),
        architecture: (j['architecture'] ?? '').toString(),
      );
}

class LLMEstimateResult {
  const LLMEstimateResult({
    required this.modelName,
    required this.fitStatus,
    required this.requiredVramGb,
    required this.totalVramGb,
    required this.estTokPerSecLow,
    required this.estTokPerSecHigh,
    required this.totalTdpWatts,
    required this.elecCostPerHourCny,
    this.advice = const [],
  });

  final String modelName;
  final String fitStatus;
  final double requiredVramGb;
  final double totalVramGb;
  final double estTokPerSecLow;
  final double estTokPerSecHigh;
  final double totalTdpWatts;
  final double elecCostPerHourCny;
  final List<String> advice;

  factory LLMEstimateResult.fromJson(Map<String, dynamic> j) => LLMEstimateResult(
        modelName: (j['modelName'] ?? '').toString(),
        fitStatus: (j['fitStatus'] ?? '').toString(),
        requiredVramGb: _parseDouble(j['requiredVramGb']),
        totalVramGb: _parseDouble(j['totalVramGb']),
        estTokPerSecLow: _parseDouble(j['estTokPerSecLow']),
        estTokPerSecHigh: _parseDouble(j['estTokPerSecHigh']),
        totalTdpWatts: _parseDouble(j['totalTdpWatts']),
        elecCostPerHourCny: _parseDouble(j['elecCostPerHourCny']),
        advice: ((j['advice'] as List?) ?? const []).map((e) => e.toString()).toList(),
      );
}

class GameProfile {
  const GameProfile({
    required this.slug,
    required this.name,
    required this.platform,
    this.genre = '',
  });

  final String slug;
  final String name;
  final String platform;
  final String genre;

  factory GameProfile.fromJson(Map<String, dynamic> j) => GameProfile(
        slug: (j['slug'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        platform: (j['platform'] ?? 'pc').toString(),
        genre: (j['genre'] ?? '').toString(),
      );
}

class GamingEstimateResult {
  const GamingEstimateResult({
    required this.gameName,
    required this.platform,
    required this.resolution,
    required this.estAvgFps,
    required this.est1PctLowFps,
    required this.bottleneck,
    this.bottleneckDetail = '',
    this.vramOverflow = false,
    this.requiredVramGb = 0,
    this.availableVramGb = 0,
    this.advice = const [],
  });

  final String gameName;
  final String platform;
  final String resolution;
  final double estAvgFps;
  final double est1PctLowFps;
  final String bottleneck;
  final String bottleneckDetail;
  final bool vramOverflow;
  final double requiredVramGb;
  final double availableVramGb;
  final List<String> advice;

  factory GamingEstimateResult.fromJson(Map<String, dynamic> j) => GamingEstimateResult(
        gameName: (j['gameName'] ?? '').toString(),
        platform: (j['platform'] ?? 'pc').toString(),
        resolution: (j['resolution'] ?? '').toString(),
        estAvgFps: _parseDouble(j['estAvgFps']),
        est1PctLowFps: _parseDouble(j['est1PctLowFps']),
        bottleneck: (j['bottleneck'] ?? '').toString(),
        bottleneckDetail: (j['bottleneckDetail'] ?? '').toString(),
        vramOverflow: _parseBool(j['vramOverflow']),
        requiredVramGb: _parseDouble(j['requiredVramGb']),
        availableVramGb: _parseDouble(j['availableVramGb']),
        advice: ((j['advice'] as List?) ?? const []).map((e) => e.toString()).toList(),
      );
}

class VideoCodecRow {
  const VideoCodecRow({
    required this.codec,
    required this.decodeHw,
    required this.encodeHw,
    required this.provider,
    this.notes = '',
  });

  final String codec;
  final bool decodeHw;
  final bool encodeHw;
  final String provider;
  final String notes;

  factory VideoCodecRow.fromJson(Map<String, dynamic> j) => VideoCodecRow(
        codec: (j['codec'] ?? '').toString(),
        decodeHw: _parseBool(j['decodeHw']),
        encodeHw: _parseBool(j['encodeHw']),
        provider: (j['provider'] ?? '').toString(),
        notes: (j['notes'] ?? '').toString(),
      );
}

class VideoCodecResult {
  const VideoCodecResult({
    this.matrix = const [],
    this.workflowAdvice = const [],
  });

  final List<VideoCodecRow> matrix;
  final List<String> workflowAdvice;

  factory VideoCodecResult.fromJson(Map<String, dynamic> j) => VideoCodecResult(
        matrix: ((j['matrix'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => VideoCodecRow.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
        workflowAdvice: ((j['workflowAdvice'] as List?) ?? const []).map((e) => e.toString()).toList(),
      );
}

class PCBuildIssue {
  const PCBuildIssue({
    required this.severity,
    required this.message,
    this.rule = '',
  });

  final String severity;
  final String message;
  final String rule;

  factory PCBuildIssue.fromJson(Map<String, dynamic> j) => PCBuildIssue(
        severity: (j['severity'] ?? 'info').toString(),
        message: (j['message'] ?? '').toString(),
        rule: (j['rule'] ?? j['code'] ?? '').toString(),
      );
}

class PCBuildCheckResult {
  const PCBuildCheckResult({
    required this.status,
    required this.continuousWatts,
    required this.transientPeakWatts,
    required this.totalPriceCny,
    this.recommendedPsuWatts = 0,
    this.selectedPsuWatts = 0,
    this.issues = const [],
  });

  final String status;
  final double continuousWatts;
  final double transientPeakWatts;
  final double totalPriceCny;
  final double recommendedPsuWatts;
  final double selectedPsuWatts;
  final List<PCBuildIssue> issues;

  factory PCBuildCheckResult.fromJson(Map<String, dynamic> j) => PCBuildCheckResult(
        status: (j['status'] ?? 'ok').toString(),
        continuousWatts: _parseDouble(j['continuousWatts']),
        transientPeakWatts: _parseDouble(j['transientPeakWatts']),
        totalPriceCny: _parseDouble(j['totalPriceCny']),
        recommendedPsuWatts: _parseDouble(j['recommendedPsuWatts']),
        selectedPsuWatts: _parseDouble(j['selectedPsuWatts']),
        issues: ((j['issues'] as List?) ?? const [])
            .whereType<Map>()
            .map((e) => PCBuildIssue.fromJson(Map<String, dynamic>.from(e)))
            .toList(),
      );
}

class SNRuleProfile {
  const SNRuleProfile({
    required this.brand,
    required this.ruleName,
    this.sampleSn = '',
    this.warrantyYears = 3,
    this.personalRma = false,
    this.notes = '',
  });

  final String brand;
  final String ruleName;
  final String sampleSn;
  final int warrantyYears;
  final bool personalRma;
  final String notes;

  factory SNRuleProfile.fromJson(Map<String, dynamic> j) => SNRuleProfile(
        brand: (j['brand'] ?? '').toString(),
        ruleName: (j['ruleName'] ?? '').toString(),
        sampleSn: (j['sampleSn'] ?? j['exampleSn'] ?? '').toString(),
        warrantyYears: _parseInt(j['warrantyYears'], 3),
        personalRma: _parseBool(j['personalRma']),
        notes: (j['notes'] ?? j['description'] ?? '').toString(),
      );
}

class SNDecodeResult {
  const SNDecodeResult({
    required this.matched,
    this.brand = '',
    this.manufactureLabel = '',
    this.miningEraRisk = 'unknown',
    this.miningEraSummary = '',
    this.estWarrantyUntil = '',
    this.personalRma = false,
  });

  final bool matched;
  final String brand;
  final String manufactureLabel;
  final String miningEraRisk;
  final String miningEraSummary;
  final String estWarrantyUntil;
  final bool personalRma;

  factory SNDecodeResult.fromJson(Map<String, dynamic> j) => SNDecodeResult(
        matched: _parseBool(j['matched']),
        brand: (j['brand'] ?? '').toString(),
        manufactureLabel: (j['manufactureLabel'] ?? '').toString(),
        miningEraRisk: (j['miningEraRisk'] ?? 'unknown').toString(),
        miningEraSummary: (j['miningEraSummary'] ?? '').toString(),
        estWarrantyUntil: (j['estWarrantyUntil'] ?? '').toString(),
        personalRma: _parseBool(j['personalRma']),
      );
}
