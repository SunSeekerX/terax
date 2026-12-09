# 硬件参数补丁重放

在 Windows 原生终端进入 `server_go`，先校验，再同步开发库：

```powershell
go run ./cmd/hw_enrich --patch-dir ../server_data/enrichment
go run ./cmd/hw_enrich --patch-dir ../server_data/enrichment --update-seeds --apply-db --rebuild-snapshot --env development
```

执行同步前保留开发库与 `migrations/seeds/*.json.zst` 的备份。迁移、种子导入与快照构建按顺序执行，整个流程不是跨文件与数据库的单一事务；中途失败后保留现场并重跑上述命令。

## 跑分记录

跑分身份由产品、变体、测试项、原始场景及来源共同决定。来源去除首尾空白后精确区分大小写；空来源独立保留，不自动声称来自 `terax_seed`。不同来源的功耗与温度不能互相补入。场景完整保留，最长 64 个字符；超长内容拒绝导入，不截断。

`deleteBenchmarks` 声明随压缩种子包保存。补丁目录同时支持 `.json.zst`（仓库默认存储格式，使用 Zstandard 无损压缩以减小仓库体积）与明文 `.json`（同一前缀不可同时存在两种格式）；JSON 目录导入时，也可提供独立 `benchmark_deletes.json`（或 `.json.zst`）。撤销与同包跑分写入在同一数据库事务内先删后写，因此可撤销旧记录后写入纠正数据。产品与测试项必填；`variantSlug`、`scenario`、`source` 留空表示不限制该维度。指定变体必须属于指定产品。

迁移 `005_terax_benchmark_sources.sql` 增加来源唯一键；`006_terax_benchmark_baseline.sql` 仅补回活跃产品缺失的 SQL 基线来源记录，已有同来源记录保持原值。

## 标量纠正

补丁中未提供的标量不改变原值。显式提供 `0` 只清零该字段，并通过 `rawExtras.explicit_zero_fields` 保留到种子包和启动导入；后续正值补丁仅撤销自身字段的清零标记。价格字段互不连带清零。

## 文件提交与恢复

同一种子目录一次只允许一个治理进程操作，锁覆盖读取、补丁处理、原子写入与数据库同步。`.enrich.lock` 是持久协调文件，正常完成后保留；不能靠删除它解除正在运行的进程锁。

提交前保存各包的新旧校验和，写入并校验全部暂存包后再切换正式文件。未提交事务自动恢复旧包；已提交事务校验新包后清理备份。Windows 文件占用或恢复证据不完整会停止操作并保留事务清单及备份。解决文件占用后重跑同一命令；不要手动删除 `.enrich_tx.json`、`.enrich_bak` 或 `.enrich_tmp`。
