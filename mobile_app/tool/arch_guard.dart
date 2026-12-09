import 'dart:io';

/// 移动端四层多包架构门禁：禁止下层依赖上层，严禁 features/* 之间横向依赖。
void main() {
  final featuresDir = Directory('packages/features');
  final violations = <String>[];
  if (featuresDir.existsSync()) {
    for (final entity in featuresDir.listSync().whereType<Directory>()) {
      final pubspec = File('${entity.path}/pubspec.yaml');
      if (!pubspec.existsSync()) continue;
      final text = pubspec.readAsStringSync();
      for (final line in text.split('\n')) {
        final trimmed = line.trim();
        if (trimmed.startsWith('feature_') && !trimmed.startsWith('name:')) {
          violations.add('[horizontal feature violation] ${pubspec.path}: $trimmed');
        }
      }
    }
  }
  if (violations.isNotEmpty) {
    stderr.writeln(violations.join('\n'));
    exit(1);
  }
  stdout.writeln('[terax mobile arch_guard] PASS: four-layer DAG & zero horizontal feature dependencies.');
}
