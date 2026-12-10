#!/usr/bin/env bash
set -euo pipefail
umask 027

# ============================================================
# TeraX Go 后端部署脚本 -- 单二进制 + 非特权 systemd 沙箱（内嵌全量 SQL 迁移与初始化数据）
#
# 用法: bash deploy.sh <APP_NAME> <TAG> <ENV> [DEPLOY_DIR] [SHARED_DIR]
# 示例: bash deploy.sh terax_go 42 production /data/terax/go /data/terax/shared
# ============================================================

APP_NAME="${1:?用法: bash deploy.sh <APP_NAME> <TAG> <ENV> [DEPLOY_DIR] [SHARED_DIR]}"
BUILD_TAG="${2:?用法: bash deploy.sh <APP_NAME> <TAG> <ENV> [DEPLOY_DIR] [SHARED_DIR]}"
DEPLOY_ENV="${3:-production}"

[[ "$APP_NAME" =~ ^[A-Za-z0-9_]+$ ]] || { echo "ERROR: 非法的 APP_NAME: $APP_NAME" >&2; exit 2; }
[[ "$BUILD_TAG" =~ ^[A-Za-z0-9._-]+$ ]] || { echo "ERROR: 非法的 BUILD_TAG: $BUILD_TAG" >&2; exit 2; }

. "$(dirname -- "${BASH_SOURCE[0]}")/deploy_paths.sh"
DIR=$(resolve_deploy_path "${4:-${DEPLOY_DIR:-/data/terax/go}}")
SHARED_DIR=$(resolve_deploy_path "${5:-${SHARED_DIR:-/data/terax/shared}}")
BIN_DIR="${DIR}/bin"
RUN_USER="${TERAX_RUN_USER:-terax}"
RUN_GROUP="${TERAX_RUN_GROUP:-terax}"
[[ "$RUN_USER" =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || { echo "ERROR: 非法的运行用户: $RUN_USER" >&2; exit 2; }
[[ "$RUN_GROUP" =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || { echo "ERROR: 非法的运行用户组: $RUN_GROUP" >&2; exit 2; }
MAX_VERSIONS=3

case "$DEPLOY_ENV" in
    production)
        SERVICE="terax_go"
        ;;
    staging)
        SERVICE="terax_go_staging"
        ;;
    *)
        echo "ERROR: unknown DEPLOY_ENV: $DEPLOY_ENV (expected production | staging)" >&2
        exit 1
        ;;
esac

echo "========================================"
echo " TeraX Go 发布 #${BUILD_TAG} | ${APP_NAME}"
echo " 环境: ${DEPLOY_ENV} | 服务: ${SERVICE} | 运行账号: ${RUN_USER}"
echo " 开始时间: $(TZ=Asia/Shanghai date '+%Y-%m-%d %H:%M:%S 北京时间 UTC+8')"
echo "========================================"

mkdir -p -- "${BIN_DIR}" "${DIR}/config" "${DIR}/logs"
mkdir -p -- "${SHARED_DIR}/uploads" "${SHARED_DIR}/snapshots" "${SHARED_DIR}/error_dumps/go"

cd -- "$DIR"
[[ $(pwd -P) != / && ! . -ef / ]] || { echo 'ERROR: 拒绝在系统根目录发布' >&2; exit 2; }

# 并发部署互斥锁，防止同时修改 symlink 与 systemd
exec 9> "${DIR}/.deploy.lock"
flock -n 9 || { echo "ERROR: 已有部署任务正在运行 (${DIR}/.deploy.lock)" >&2; exit 1; }

# 确保专用无登录运行账号存在，降低应用层漏洞影响面（严禁以 root 运行服务）
if ! id -u "${RUN_USER}" >/dev/null 2>&1; then
    useradd --system --no-create-home --shell /usr/sbin/nologin --user-group "${RUN_USER}"
fi

# ==================== 1. 放置新版本 ====================

echo "[1/5] 安装二进制版本 #${BUILD_TAG}..."
VERSIONED_BIN="${BIN_DIR}/${APP_NAME}.${BUILD_TAG}"
[ -f "${APP_NAME}" ] && [ ! -L "${APP_NAME}" ] || { echo "ERROR: 待安装的二进制不存在或为非法符号链接: ${DIR}/${APP_NAME}" >&2; exit 1; }
mv -- "${APP_NAME}" "${VERSIONED_BIN}"
chown -- root:"${RUN_GROUP}" "${VERSIONED_BIN}"
chmod 0750 -- "${VERSIONED_BIN}"

# ==================== 2. 检查生产配置 ====================

echo "[2/5] 检查生产配置..."
CONFIG_FILE="config/config.${DEPLOY_ENV}.yaml"
if [ -f "${CONFIG_FILE}" ] && [ ! -L "${CONFIG_FILE}" ]; then
    chown -- "${RUN_USER}:${RUN_GROUP}" "${CONFIG_FILE}"
    chmod 0600 -- "${CONFIG_FILE}"
    if [ -f "config/.env.${DEPLOY_ENV}.local" ] && [ ! -L "config/.env.${DEPLOY_ENV}.local" ]; then
        chown -- "${RUN_USER}:${RUN_GROUP}" "config/.env.${DEPLOY_ENV}.local"
        chmod 0600 -- "config/.env.${DEPLOY_ENV}.local"
    fi
    for env_local in ".env.${DEPLOY_ENV}.local" ".env.local"; do
        if [ -f "${env_local}" ] && [ ! -L "${env_local}" ]; then
            chown -- "${RUN_USER}:${RUN_GROUP}" "${env_local}"
            chmod 0600 -- "${env_local}"
        fi
    done
    echo "  配置就绪: ${CONFIG_FILE}"
else
    echo "ERROR: config file not found: ${CONFIG_FILE}" >&2
    echo "first deploy: place config.${DEPLOY_ENV}.yaml in ${DIR}/config/" >&2
    exit 1
fi

chown -- "root:${RUN_GROUP}" "${DIR}" "${BIN_DIR}" "${DIR}/config"
chown -R -- "${RUN_USER}:${RUN_GROUP}" "${DIR}/logs" "${SHARED_DIR}"
chmod 0750 -- "${DIR}" "${BIN_DIR}" "${DIR}/config" "${DIR}/logs" "${SHARED_DIR}"

# ==================== 3. 切换 symlink ====================

echo "[3/5] 切换版本链接..."
CURRENT_LINK="${BIN_DIR}/current"
PREVIOUS=$(readlink -- "${CURRENT_LINK}" 2>/dev/null || echo "")

rollback_symlink() {
    trap - ERR
    echo "ERROR: 部署失败, 回滚 symlink 到上一版本..."
    if [ -n "$PREVIOUS" ] && [ -f "$PREVIOUS" ]; then
        ln -sfn -- "$PREVIOUS" "$CURRENT_LINK"
        systemctl restart "$SERVICE" 2>/dev/null || true
        echo "  已回滚到 $PREVIOUS"
    else
        echo "  无上一版本可回滚(首次部署)"
    fi
    exit 1
}
trap rollback_symlink ERR
ln -sfn -- "${VERSIONED_BIN}" "${CURRENT_LINK}"

# ==================== 4. 安装 systemd + logrotate + 重启 ====================

echo "[4/5] 更新系统服务配置并重启..."

SYSTEMD_CHANGED=false
install_config_if_changed() {
    local target="$1" content tmp_file
    content=$(cat)
    if [ -f "$target" ] && cmp -s "$target" <(printf '%s\n' "$content"); then
        return 0
    fi
    tmp_file=$(mktemp "$(dirname -- "$target")/.terax_cfg.XXXXXX")
    printf '%s\n' "$content" > "$tmp_file"
    chmod 0644 -- "$tmp_file"
    mv -f -- "$tmp_file" "$target"
    case "$target" in
        /etc/systemd/system/*) SYSTEMD_CHANGED=true ;;
    esac
}

install_systemd() {
    local systemd_dir systemd_shared
    systemd_dir=$(systemd_path_value "$DIR")
    systemd_shared=$(systemd_path_value "$SHARED_DIR")
    install_config_if_changed "/etc/systemd/system/${SERVICE}.service" <<UNIT
[Unit]
Description=TeraX Go (${DEPLOY_ENV})
After=network.target

[Service]
Type=simple
User=${RUN_USER}
Group=${RUN_GROUP}
UMask=0027
Environment=APP_ENV=${DEPLOY_ENV}
Environment=GOMEMLIMIT=2048MiB
Environment=GOGC=100
ExecStart=:$(quote_systemd_path "${BIN_DIR}/current") -env ${DEPLOY_ENV}
WorkingDirectory=${systemd_dir}/.
Restart=always
RestartSec=5
LimitNOFILE=65535

NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictNamespaces=true
LockPersonality=true
ReadWritePaths=${systemd_dir}/logs ${systemd_shared}

StandardOutput=append:${systemd_dir}/logs/stdout.log
StandardError=append:${systemd_dir}/logs/stderr.log

[Install]
WantedBy=multi-user.target
UNIT
}

install_logrotate() {
    install_config_if_changed "/etc/logrotate.d/${SERVICE}" <<ROTATE
$(quote_config_path "${DIR}/logs/*.log") {
    su ${RUN_USER} ${RUN_GROUP}
    daily
    rotate 14
    compress
    delaycompress
    missingok
    notifempty
    maxsize 50M
    copytruncate
    create 0640 ${RUN_USER} ${RUN_GROUP}
}
ROTATE
}

config_start=$(date +%s)
install_systemd
install_logrotate
if [ "$SYSTEMD_CHANGED" = true ]; then
    systemctl daemon-reload
fi
if ! systemctl is-enabled --quiet "${SERVICE}"; then
    systemctl enable "${SERVICE}" 2>/dev/null || true
fi
echo "  系统配置检查完成 | 耗时 $(($(date +%s) - config_start))秒 | systemd 变更: ${SYSTEMD_CHANGED}"

# 保留历史运行日志（不再 rm -rf logs），仅确保目录及属主正确
mkdir -p -- "${DIR}/logs"
chown -- "${RUN_USER}:${RUN_GROUP}" "${DIR}/logs"
chmod 0750 -- "${DIR}/logs"

restart_start=$(date +%s)
systemctl restart "${SERVICE}"
echo "  服务重启完成 | 耗时 $(($(date +%s) - restart_start))秒"
trap - ERR

# ==================== 5. 健康检查 ====================

echo "[5/5] 等待服务就绪..."
read_app_yaml_field() {
    local file="$1" field="$2"
    awk -v key="$field" '
        /^app:[[:space:]]*(#.*)?$/ { in_app=1; next }
        in_app && /^[^[:space:]#]/ { exit }
        in_app {
            if (match($0, "^[[:space:]]+" key ":[[:space:]]*")) {
                val = substr($0, RSTART + RLENGTH)
                sub(/[[:space:]]+#.*$/, "", val)
                gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
                if ((val ~ /^".*"$/) || (val ~ /^'\''.*'\''$/)) {
                    val = substr(val, 2, length(val) - 2)
                }
                print val
                exit
            }
        }
    ' "$file"
}
DEPLOY_PORT=$(read_app_yaml_field "${CONFIG_FILE}" port)
DEPLOY_PORT="${DEPLOY_PORT:-9811}"
[[ "$DEPLOY_PORT" =~ ^[1-9][0-9]{0,4}$ ]] || DEPLOY_PORT=9811
DEPLOY_PREFIX=$(read_app_yaml_field "${CONFIG_FILE}" api_prefix)
DEPLOY_PREFIX="${DEPLOY_PREFIX:-/api}"

HEALTH_WAIT_SEC="${HEALTH_WAIT_SEC:-600}"
HEALTHY=false
health_start=$(date +%s)
for i in $(seq 1 "${HEALTH_WAIT_SEC}"); do
    if curl -sf "http://127.0.0.1:${DEPLOY_PORT}${DEPLOY_PREFIX}/health" > /dev/null 2>&1; then
        echo "  服务已就绪 | 等待 $(($(date +%s) - health_start))秒 | 检查 ${i} 次"
        HEALTHY=true
        break
    fi
    if [ $((i % 20)) -eq 0 ]; then
        echo "  正在等待服务监听 | 已检查 ${i} 次 | 数据库启迁可能仍在进行"
    fi
    sleep 1
done

if [ "$HEALTHY" != true ]; then
    echo "ERROR: no response after ${HEALTH_WAIT_SEC}s, rolling back..." >&2
    TZ=Asia/Shanghai journalctl -u "${SERVICE}" --no-pager -n 40 || true
    if [ -n "$PREVIOUS" ] && [ -f "$PREVIOUS" ]; then
        ln -sfn -- "${PREVIOUS}" "${CURRENT_LINK}"
        systemctl restart "${SERVICE}" || true
        echo "  已回滚到 ${PREVIOUS}"
    fi
    exit 1
fi

# ==================== 清理旧版本 ====================

CURRENT_BIN=$(readlink -- "${CURRENT_LINK}")
{ ls -1t -- "${BIN_DIR}/${APP_NAME}".* 2>/dev/null || true; } \
    | { grep -vxF -- "${CURRENT_BIN}" || true; } \
    | tail -n +"${MAX_VERSIONS}" \
    | while IFS= read -r old_binary; do rm -f -- "$old_binary"; done

echo "========================================"
echo " 发布完成 | 版本 #${BUILD_TAG}"
echo " 二进制: ${VERSIONED_BIN}"
echo " 服务状态: $(systemctl is-active "${SERVICE}" 2>/dev/null || echo unknown)"
echo "========================================"
