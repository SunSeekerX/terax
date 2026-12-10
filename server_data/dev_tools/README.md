# TeraX 开发与发布工具

本目录承载 TeraX 本地开发三件套与 CI/CD 工具（纯单 Go + Vue 3 架构）：

| 工具 | 用途 |
| --- | --- |
| `dev_env.compose.yml` + `clickhouse/config.d/zz_dev_local.xml` | 独立本地开发三件套 `terax_dev`（MySQL `33406` / Redis `26479` / ClickHouse `18223`/`19100`，保留 MySQL 内存硬封顶与 CH 本地瘦身） |
| `run_docker.js` | Docker Desktop 自动唤醒与 `COMPOSE_COMPATIBILITY=true` 包装器 |
| `dev_env.mjs` + `assert_development_stopped.cjs` | 一键清库重建本地开发环境（端口占用守卫 → 清卷重建三件套 → 健康等待 → MySQL/CH 迁移与内嵌全量硬件初始数据 → 重建最新离线快照） |
| `browser/` | Windows Job Object 托管浏览器/脚本执行器（防止孤儿进程残留） |
| `ci_artifact.mjs`、`ci_deploy_target.mjs`、`ci_build.sh`、`ci_package.sh`、`ci_prestage.sh`、`ci_staged_input.sh`、`ci_rsync_progress.mjs` | Jenkins 制品封存、部署目标解析校验、SHA256 校验、暂存预传与拆包工具链（`server_go` / `server_admin_ui`） |
| `jenkins_go_ci.sh`、`jenkins_go_deploy.sh`、`jenkins_go_log.sh` | Go Linux amd64 交叉编译、单测门禁、SSH ControlMaster 复用传输与远端发布入口 |
| `host_ip.js`、`_log.sh` | WSL2 宿主机 IP 探测与 Shell 彩色日志助手 |

首次配置生产 Jenkins 发布前，请将目标服务器 SSH 公钥指纹上传为 Jenkins **Secret File** 凭据并在 `deploy_targets_json` 中配置 `known_hosts_cred_id`（本地手工测试时可写入已被 `.gitignore` 忽略的 `jenkins_known_hosts.local`，切勿提交真实主机指纹到仓库）：

```bash
ssh-keyscan -p <SSH_PORT> <SSH_HOST> >> server_data/dev_tools/jenkins_known_hosts.local
```
