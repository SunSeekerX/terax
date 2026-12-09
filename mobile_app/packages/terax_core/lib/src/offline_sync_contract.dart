/// 移动端 SQLite(FTS5) 离线数据包增量同步契约（对接 Go 后端 /api/terax/sync/latest 与 /download/:version）
class OfflineSnapshotMeta {
  const OfflineSnapshotMeta({
    required this.version,
    required this.fileName,
    required this.sha256,
    required this.sizeBytes,
    required this.itemCount,
  });

  final String version;
  final String fileName;
  final String sha256;
  final int sizeBytes;
  final int itemCount;
}

abstract class OfflineCatalogRepository {
  Future<OfflineSnapshotMeta?> currentLocalVersion();
  Future<void> syncFromServer(String downloadUrl, OfflineSnapshotMeta meta);
  Future<List<Map<String, dynamic>>> searchLocalFts(String query, {String? category});
}
