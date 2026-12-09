# TeraX Mobile (`terax_mobile`)

TeraX 硬件参数图谱、AI 算力估算、游戏帧率推演、装机兼容与 SN 验卡多端 Flutter 应用（Impeller 渲染引擎）。

## 架构分层

本应用遵循 Dart Workspace 四层单向隔离（由 `mobile_app/tool/arch_guard.dart` 守护）：

- **L0 `terax_kit`**：纯基础工具
- **L1 `terax_core`**：主题色板与对比度护栏、安全 API 客户端、有界 LRU 状态缓存、通用组件
- **L2 `terax_drivers`**：本地纯计算驱动
- **L3 `packages/features/*`**：6 个互相零依赖的垂直业务积木（`catalog`、`compare`、`ai_lab`、`gaming`、`pc_builder`、`verify_kit`）
- **L4 `apps/terax_mobile`**：极薄装配壳

## 本地运行与测试

```bash
# 在 mobile_app 目录执行架构守卫
dart run tool/arch_guard.dart

# 运行单元测试与回归测试
cd apps/terax_mobile
flutter test
```

## Android Release 签名配置

Release 构建强制 Fail-Closed 正式签名（拒绝回退到 Debug Keystore），并开启 R8 混淆与资源裁剪：

1. 复制 `android/key.properties.example` 为 `android/key.properties`（已加入 `.gitignore`）并填写正式 Keystore 信息；
2. 或在 CI 中注入环境变量：`TERAX_KEYSTORE_PATH`、`TERAX_KEYSTORE_PASSWORD`、`TERAX_KEY_ALIAS`、`TERAX_KEY_PASSWORD`；
3. 发布前务必传入 HTTPS 生产后端地址：`--dart-define=TERAX_API_BASE=https://your-domain/api/terax`。
