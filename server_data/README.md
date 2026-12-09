# 共享资源与本地开发基建

本目录统一承载本地开发/Jenkins CI 工具与运行时共享数据目录。

| 位置 | 用途 | 版本控制 |
| --- | --- | --- |
| [dev_tools](dev_tools/README.md) | 本地三件套编排、一键清库重建、浏览器托管执行器、Jenkins CI/CD 发布脚本 | 提交源码与配置 |
| `shared/snapshots/` | Flutter 移动端离线数据包（`.json.zst`） | 忽略产物 |
| `shared/uploads/` | 本地回退媒体与上传文件（生产主用 RustFS） | 忽略产物 |
| `shared/logs/`、`shared/error_dumps/` | 运行日志与诊断转储 | 忽略产物 |

常用本地开发入口见仓库根 [package.json](../package.json) 与 [README.md](../README.md)；临时脚本、日志与截图统一落 `.agent_tmp/YYYYMMDD_任务名/`。
