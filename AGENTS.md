# TeraX 架构铁律与协作规范

`TeraX` 是面向未来的超大型全品类硬件参数图谱、变体/魔改血统库、AI/游戏/视频算力计算引擎与多端硬件生态平台（纯 Go 单后端 + MySQL/ClickHouse/Redis + Vue 3 双端 Web + Flutter 手机 App）。

## 一、沟通与基本约定

- 全程中文回复；时间统一转为北京时间（`Asia/Shanghai`，UTC+8）并注明“北京时间”（服务端/DB 存 UTC，不改写原始证据）。
- 本地开发与验证统一使用 Windows 原生工具链（Go `go.exe`、Node.js + `pnpm`、Docker Desktop、Flutter SDK）；严禁在 WSL 另装 Linux `node_modules`。
- Git 仅允许只读查询，写操作由用户执行。
- 严格禁止留下孤儿 Windows 子进程或临时产物，每次执行测试/构建必须有界运行并收尾核验。

## 二、百万行级“搭积木”架构定理与编码铁律（由 `arch_guard_test.go` 自动守卫）

1. **四层单向依赖（ADP + SDP）**：
   - **L0 `pkg/` & `internal/kit/`**：零业务语义原子基础件（日志、Redis、分页、响应、锁看门狗、泛型防抖队列、JSON 合并），严禁反向 import `internal/core`、`internal/base`、`internal/drivers`、`internal/modules`、`internal/shell`。
   - **L1 `internal/core/` & `internal/base/`**：平台微内核（`host` 积木宿主/ServiceStore/EventBus、`contract` 跨模块强类型 DTO/QueryPort、`canonical` 统一硬件 IR 与 Prototype+Delta 继承解析、`dbmigrate` 迁移引擎）+ 纯净系统底座（RBAC/审计/监控/可观测/限流）。严禁 import `internal/drivers`、`internal/modules`、`internal/shell`。
   - **L2 `internal/drivers/`（三轴可插拔驱动）**：
     - `drivers/categories/`：品类驱动轴（1 品类 = 1 独立自包含目录，禁止在业务代码中新增 `switch category`）；
     - `drivers/calculators/`：纯函数能力/算力评估引擎轴（零 DB/HTTP 依赖，100% 单元测试）；
     - `drivers/ingestors/`：外部数据源解析驱动轴（统一输出 `CanonicalHardwareIR` + `RawExtras` 透传袋）。
     - 严禁 import `internal/modules`、`internal/shell`。
   - **L3 `internal/modules/<domain>/`（垂直业务积木）**：1 功能 = 1 域目录，对外通过 `Module` 注册；**同层 `modules/*` 之间严禁互相 `import`**。黄金可删性检验：删 1 个域目录 + 删 1 行注册 = 干净移除完整功能且编译全绿。
   - **L4 `internal/shell/` & `cmd/`**：极薄装配外壳（`< 1,500` 行），唯一负责装配内核、底座与所有积木模块。

2. **五条跨模块防断链铁律**：
   - **单一真源（Single Owner）**：任何跨模块共享的持久化状态或采集器必须在 L1 拥有唯一 Owner 并经 `host.ServiceStore` 注入，严禁两个模块分别缓存写同一份表/文件。
   - **跨模块零 `map[string]any` / 零歧义裸字符串**：跨模块 QueryPort、路由载荷、EventBus 事件一律使用 `internal/core/contract` 定义的强类型 Struct。
   - **读走强类型 QueryPort、写/通知走完整载荷 EventBus**：严禁发布不带数据的残缺同步事件。
   - **先校验能力再提交响应/状态**：流式接口、批量导入、离线快照导出必须先校验目标驱动/编码器能力存在，再写 HTTP 200 或提交状态。
   - **全装配集成回归测试**：任何跨模块接线、可选 ISP 接口（`ShutdownHook`、`SnapshotContributor`、`CronContributor`）必须由 `integration_regression_test.go` 端到端验证。

3. **反熵增 Clean Slate 命名纪律**：
   - 严禁新建 `p0_*`、`fix*`、`audit*`、`recheck*`、`temp*` 等按迭代/补丁轮次命名的生产或测试文件；
   - 目录与文件名采用小写下划线 `snake_case`，禁用连字符 `-`；
   - 单一生产文件控制聚焦规模，避免单结构体字段爆炸；所有 `import` 置文件顶部，TypeScript 类型用 `import type`。

4. **硬件数据建模铁律（Prototype + Delta Override）**：
   - 严禁为非公版或魔改卡整行复制粘贴芯片基础参数；一律遵循 `Chip/Die -> BaseModel -> Variant/SKU (Delta覆写) -> ModProfile (魔改档案/驱动/风险) -> Batch/SNRule`。
   - 硬件可靠主数据、魔改档案、规则配置与用户业务落 **MySQL**；API 访问日志、前端可观测性、查询热词与未来二手价格行情流水落 **ClickHouse**；热点榜单缓存、限流、分布式锁、离线包版本走 **Redis**。

5. **移动端与前端规范**：
   - `server_admin_ui/` 沿用共享动态行高虚拟表格、统一语义着色、固定外框常驻保存弹窗；`src/shared/` 与 `src/admin/components/` 严禁反向引用 `views/biz/*`。
   - `mobile_app/` 采用 Flutter（Impeller 引擎）+ Dart Workspace/Melos 四层多包隔离（`terax_kit` -> `terax_core` -> `terax_drivers` -> `features/*` -> `apps/terax_mobile`），`pubspec.yaml` 物理锁死同层 `features/*` 零互引。
