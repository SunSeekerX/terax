# TeraX Mobile App (Flutter + Impeller 四层多包积木骨架)

与 `server_go` 保持**完全同构的四层同心圆多包架构**，在 `pubspec.yaml` 编译器级别物理禁止同层 `features/*` 互相引用：

```text
L0 packages/terax_kit        # 零业务原子件：格式化、zstd 解压、SQLite FTS5 底层
L1 packages/terax_core       # 设计系统 UIKit(暗色科技风)、路由宿主、API Client、离线包增量同步器、单一真源状态端口
L2 packages/terax_drivers    # 12 品类展示适配器注册表 + 硬件/魔改强类型领域模型
L3 packages/features/*       # 6 个完全隔离的垂直业务积木（catalog / compare / ai_lab / gaming / pc_builder / verify_kit）
L4 apps/terax_mobile         # 极薄外壳：仅装配导航轨、主题与 Feature 注册（未来加 desktop_app 复用 95% 代码）
```

## 安装 Windows Flutter SDK 后 3 步启动

```powershell
# 1. 安装 Flutter SDK (推荐 3.27+，默认开启 Impeller 渲染引擎) 并加入 PATH
flutter doctor

# 2. 在 mobile_app 目录拉取多包依赖
flutter pub get

# 3. 校验四层架构边界并启动 App（默认直连 http://127.0.0.1:9811/api/terax）
dart run tool/arch_guard.dart
cd apps/terax_mobile
flutter run --dart-define=TERAX_API_BASE=http://10.0.2.2:9811/api/terax
```
