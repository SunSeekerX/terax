# TeraX

全品类硬件参数图谱、变体/魔改血统库、AI/游戏/视频算力计算引擎与多端硬件生态平台。

## 目录结构

| 目录 | 定位 | 核心技术 |
| :--- | :--- | :--- |
| `server_go/` | 纯 Go 单后端（四层同心圆 + 三轴驱动 + 内嵌 SQL 迁移与硬件初始数据 + AST 门禁） | Go 1.27 + Gin + GORM + MySQL 8 + ClickHouse + Redis |
| `server_admin_ui/` | 双端 Web（`/admin` 管理后台 + `/` 用户端硬件图谱与天梯） | Vue 3 + Vite + Element Plus + UnoCSS + ECharts + Three.js + 虚拟表格 |
| `server_data/` | 开发三件套编排、Jenkins CI/CD 发布脚手架、Job Object 浏览器执行器及运行时共享目录 | Docker Compose + Bash + Node ESM |
| `mobile_app/` | 移动端四层多包积木骨架（就绪态） | Flutter (Impeller) + Dart Workspace/Melos + SQLite FTS5 契约 |
| `packages/` | 共享前端可观测性 SDK (`@terax/frontend-observability`) | ESM |

## 本地端口规划

| 服务 | 端口 | 数据库 / 说明 |
| :--- | :--- | :--- |
| MySQL 8 | `127.0.0.1:33406` | `terax_dev` (`root`/`root`) |
| Redis 8 | `127.0.0.1:26479` | DB `0`（本地开发口令 `terax_dev_redis`） |
| ClickHouse | `127.0.0.1:18223` (HTTP) / `19100` (Native) | `terax_ch_dev` (`default`/`root`) |
| Go 后端 | `127.0.0.1:9811` | API 前缀 `/api` |
| Web 前端 | `127.0.0.1:5188` | `/admin` 管理台 + `/` 用户端 |

## 常用命令（Windows 原生工具链）

```bash
# 1. 启动 / 停止本地三件套 (MySQL + Redis + ClickHouse，自动唤醒 Docker Desktop)
pnpm up
pnpm down

# 2. 一键清库重建本地开发环境（清卷重启三件套 + 执行内嵌 SQL 迁移与全量硬件初始数据 + 重建离线快照）
pnpm rebuild

# 3. 启动 Go 热重载后端 (9811) / Web 前端 (5188)
pnpm dev:go
pnpm dev:web

# 4. 运行 Go 静态检查与全量架构/单测门禁
pnpm test:go

# 5. 构建 Web 生产包
pnpm build:web

# 6. 暂存全部改动，有改动时提交为 1，拉取并依次推送 origin / origin2
pnpm gs
```

首次启动若数据库中尚未存在 `admin` 账号，后端会按环境变量 `BOOTSTRAP_ADMIN_PASSWORD`（生产环境至少 12 位且禁止默认弱口令）创建超级管理员；若未设置，则使用 `crypto/rand` 生成一次性强随机口令并在 `0600` 引导文件及标准错误日志中提示一次（不内置 `admin123` 默认口令）。

## 私有密钥与加密金库配置

TeraX 采用**双层密钥托管**，确保任何真实密钥绝不进入 Git 仓库或以明文落库：

1. **启动与部署密钥（`.env.example` → `.env.local`）**：
   - 复制根目录 [.env.example](.env.example) 为 `.env.local`（或按环境命名为 `.env.development.local` / `.env.production.local`），填入 RustFS、数据库、JWT、Turnstile 等真实密钥；上述 `.local` 文件均已被 `.gitignore` 严格忽略。
   - Go 后端加载优先级：`系统环境变量 > .env.<env>.local > .env.local > config.<env>.local.yaml > config.<env>.yaml > 内置默认值`。
2. **JWT 签名密钥**：
   - 开发环境的 `app.jwt_secret` 留空时，会生成 32 字节随机密钥并保存在配置目录的 `jwt_secret.local`；该文件已被 Git 忽略，重启会复用它。不要把整个工作目录打包当作源码发布。
   - 生产环境必须通过 `APP_JWT_SECRET` 或私有配置的 `app.jwt_secret` 提供至少 32 字节的随机密钥。空值、旧开发默认值和示例占位值会拒绝启动；多个服务实例应使用同一密钥。
   - 更换 JWT 密钥会使旧登录令牌失效。已有审计链若使用 JWT 派生钥，应先为 `SEC_AUDIT_HMAC_KEY` 配置原有效审计钥，再轮换 JWT，避免旧审计签名失配。
3. **跨平台加密金库（`internal/kit/secret_vault`）**：
   - Windows 本机默认走 `DPAPI (CurrentUser)`（`dpapi:v1:`），Linux / macOS 默认走独立 `0600` 随机 256-bit 主密钥 + `AES-256-GCM`（`local:v2:`）；设置 `TERAX_VAULT_MASTER_KEY` 后全平台统一走 `vault:v1:`（推荐用于生产多副本部署）。
   - 管理后台安全中心保存的 Cloudflare API Token、Turnstile Secret Key、RustFS WORM Secret Key 写库前自动经金库加密，接口仅回显脱敏摘要（`****`），绝不返回明文。
   - `.env.local` / YAML 敏感项也支持直接写入经金库封存后的密文，启动时自动解密：

```bash
# 生成 256 位随机生产主密钥（写入 TERAX_VAULT_MASTER_KEY）
cd server_go && go run ./cmd/vault_seal keygen

# 封存敏感配置值（默认域 terax.config.v1，通过 stdin 传入避免进入 shell 历史）
echo -n "your-secret-value" | go run ./cmd/vault_seal seal
```

## Jenkins 发布入口

- 后端 CI：`bash server_data/dev_tools/ci_build.sh server_go` → `bash server_data/dev_tools/ci_package.sh server_go` → `bash server_data/dev_tools/jenkins_go_deploy.sh`
- 前端 CI：`bash server_data/dev_tools/ci_build.sh server_admin_ui` → `bash server_data/dev_tools/ci_package.sh server_admin_ui` → `bash server_admin_ui/scripts/jenkins_deploy.sh`
- 首次发布前请将目标服务器 SSH 公钥指纹（`ssh-keyscan -p <SSH_PORT> <SSH_HOST>`）上传为 Jenkins **Secret File** 凭据并在 `deploy_targets_json` 的 `known_hosts_cred_id` 中引用（本地手工联调请写入已被 `.gitignore` 忽略的 `server_data/dev_tools/jenkins_known_hosts.local`，切勿将真实服务器指纹提交到仓库）。

## 开源协议与治理文档

- 许可证：[LICENSE](LICENSE)（MIT License）
- 安全披露与架构防线：[SECURITY.md](SECURITY.md)
- 贡献指南：[CONTRIBUTING.md](CONTRIBUTING.md)
- 行为准则：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- 第三方开源声明与字体授权：[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)
- 硬件图谱数据来源与更正说明：[DATA_SOURCES.md](DATA_SOURCES.md)
