#!/usr/bin/env bash
set +x
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO_ROOT"
RELEASE_INPUT_DIR="${RELEASE_INPUT_DIR:-$REPO_ROOT}"
. ./server_go/deploy_paths.sh

APP_NAME="${APP_NAME:-terax_go}"
[[ "$APP_NAME" =~ ^[A-Za-z0-9_]+$ ]] || { echo "ERROR: 非法的 APP_NAME: $APP_NAME" >&2; exit 2; }
DEPLOY_DIR=$(normalize_deploy_path "${DEPLOY_DIR:-/data/terax/go}")
SHARED_DIR=$(normalize_deploy_path "${SHARED_DIR:-/data/terax/shared}")
DEPLOY_ENV="${DEPLOY_ENV:-production}"
[[ "$DEPLOY_ENV" == "production" || "$DEPLOY_ENV" == "staging" ]] || { echo "ERROR: 非法的 DEPLOY_ENV: $DEPLOY_ENV" >&2; exit 2; }
: "${SSH_HOST:?缺少 SSH_HOST}" "${SSH_PORT:?缺少 SSH_PORT}"
: "${SSH_USER:?缺少 SSH_USER}" "${SSHPASS:?需要 Jenkins 凭据绑定}" "${BUILD_NUMBER:?缺少发布编号}"
[[ "$BUILD_NUMBER" =~ ^[0-9A-Za-z._-]+$ ]] || { echo "ERROR: 非法的 BUILD_NUMBER: $BUILD_NUMBER" >&2; exit 2; }
validate_ssh_target "$SSH_HOST" "$SSH_PORT" "$SSH_USER"

. ./server_data/dev_tools/jenkins_go_log.sh
. ./server_data/dev_tools/ci_staged_input.sh

RELEASE_ATTEMPT=1
if [ -f "$RELEASE_LOG_DIR/attempt.txt" ]; then
    RELEASE_ATTEMPT=$(( $(cat "$RELEASE_LOG_DIR/attempt.txt") + 1 ))
fi
printf '%s\n' "$RELEASE_ATTEMPT" > "$RELEASE_LOG_DIR/attempt.txt"
release_log '传输与部署' "第 ${RELEASE_ATTEMPT}/2 次尝试 | ${SSH_HOST}:${SSH_PORT}"

# 在执行任何包管理命令前先屏蔽 SSHPASS，避免生产 SSH 密码泄露给 apt-get 子进程
ensure_cmd() {
    cmd="$1"
    if command -v "$cmd" >/dev/null 2>&1; then return 0; fi
    release_log '环境准备' "缺少 ${cmd},正在安装..."
    if [ "$(id -u)" -eq 0 ] && command -v apt-get >/dev/null 2>&1; then
        env -u SSHPASS apt-get update -qq
        env -u SSHPASS DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$cmd"
        command -v "$cmd" >/dev/null 2>&1 && return 0
    fi
    echo "ERROR: missing ${cmd} in Jenkins agent and cannot auto-install."
    exit 1
}
ensure_cmd sshpass
ensure_cmd rsync

KH="${SSH_KNOWN_HOSTS_FILE:-}"
if [ -z "$KH" ] || [ ! -s "$KH" ] || ! grep -qvE '^[[:space:]]*(#|$)' "$KH"; then
    echo "ERROR: 必须通过 Jenkins Secret File 注入有效的 SSH_KNOWN_HOSTS_FILE" >&2
    exit 1
fi
SSH_CONTROL_DIR=$(mktemp -d /tmp/terax_go_ssh.XXXXXX)
chmod 700 "$SSH_CONTROL_DIR"
export SSHPASS
SSH_ARGS=(sshpass -e ssh -o StrictHostKeyChecking=yes -o "UserKnownHostsFile=$KH"
    -o GlobalKnownHostsFile=/dev/null -o ConnectTimeout=15 -o ServerAliveInterval=15
    -o ServerAliveCountMax=3 -o ControlMaster=auto -o ControlPersist=15
    -o "ControlPath=$SSH_CONTROL_DIR/master" -p "$SSH_PORT")
printf -v RSH '%q ' "${SSH_ARGS[@]}"
REMOTE="${SSH_USER}@${SSH_HOST}"
staged_input=''
cleanup_ssh() {
    close_staged_input "$staged_input" "${SSH_ARGS[@]}" -- "$REMOTE"
    "${SSH_ARGS[@]}" -O exit -- "$REMOTE" >/dev/null 2>&1 || true
    rm -rf -- "$SSH_CONTROL_DIR"
}
trap cleanup_ssh EXIT
trap 'exit 1' HUP INT TERM
start_ts=$(date +%s)
phase_ts=$start_ts
phase_done() {
    release_result "$1" "$2" "$3" "$phase_ts"
    phase_ts=$(date +%s)
}
sync_files() {
    local key=$1 label=$2 dest=$3 command started
    shift 3
    if [[ -z "$staged_input" ]]; then
        release_sync "$key" "$label" rsync "$@" -e "$RSH" "$REMOTE:$dest/"
    else
        started=$(date +%s)
        printf -v command '%q ' rsync "$@" "$dest/"
        release_run "$RELEASE_LOG_DIR/${key}_${RELEASE_ATTEMPT}.log" "$label" \
            "${SSH_ARGS[@]}" -- "$REMOTE" "cd -- $(printf '%q' "$staged_input") && $command"
        release_result "$key" "$label" '使用已校验的远端暂存制品，无需上传' "$started"
    fi
}

release_log '远端准备' '正在检查连接、rsync 和发布目录...'
printf -v prepare_cmd 'bash -s -- %q %q' "$DEPLOY_DIR" "$SHARED_DIR"
{
    declare -f normalize_deploy_path resolve_deploy_path
    cat <<'REMOTE_PREPARE'
set -euo pipefail
deploy_dir=$(resolve_deploy_path "$1")
shared_dir=$(resolve_deploy_path "$2")
if ! command -v rsync >/dev/null 2>&1; then
    apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq rsync
fi
mkdir -p -- "$shared_dir/uploads" "$shared_dir/snapshots" "$shared_dir/error_dumps/go" "$deploy_dir/config" "$deploy_dir/bin"
REMOTE_PREPARE
} | release_run "$RELEASE_LOG_DIR/prepare_${RELEASE_ATTEMPT}.log" '远端准备' "${SSH_ARGS[@]}" -- "$REMOTE" "$prepare_cmd"
phase_done prepare '远端准备' '连接和发布目录就绪'
staged_input=$(open_staged_input server_go "${SSH_ARGS[@]}" -- "$REMOTE")

if [[ -z "$staged_input" ]]; then
    release_log '程序同步' '正在以上一版本为基底传输增量...'
    printf -v baseline_cmd 'if [ ! -e %q ] && [ -f %q ] && [ ! -L %q ]; then cp --reflink=auto -- %q %q; fi' \
        "$DEPLOY_DIR/$APP_NAME" "$DEPLOY_DIR/bin/current" "$DEPLOY_DIR/$APP_NAME" "$DEPLOY_DIR/bin/current" "$DEPLOY_DIR/$APP_NAME"
    "${SSH_ARGS[@]}" -- "$REMOTE" "$baseline_cmd"
fi
BINARY_SRC="${RELEASE_INPUT_DIR}/server_go/${APP_NAME}"
[ -f "$BINARY_SRC" ] && [ ! -L "$BINARY_SRC" ] || { echo "ERROR: 待发布二进制缺失或非法: $BINARY_SRC" >&2; exit 1; }
if [[ -n "$staged_input" ]]; then
    # 远端已预传仅复用二进制，deploy.sh / deploy_paths.sh 始终由受保护分支检出源码现场推送
    LC_ALL=C sync_files binary '远端暂存二进制同步' "$DEPLOY_DIR" \
        -rt --no-links --no-owner --no-group --no-devices --no-specials --protect-args --ignore-times --stats --partial \
        "server_go/${APP_NAME}"
    LC_ALL=C release_sync scripts '可信发布脚本同步' rsync \
        -rtz --no-links --no-owner --no-group --no-devices --no-specials --protect-args --ignore-times --stats --partial \
        "${REPO_ROOT}/server_go/deploy.sh" "${REPO_ROOT}/server_go/deploy_paths.sh" \
        -e "$RSH" "$REMOTE:$DEPLOY_DIR/"
else
    LC_ALL=C sync_files binary '程序和发布脚本同步' "$DEPLOY_DIR" \
        -rtz --no-links --no-owner --no-group --no-devices --no-specials --protect-args --ignore-times --stats --partial \
        "$BINARY_SRC" \
        "${REPO_ROOT}/server_go/deploy.sh" "${REPO_ROOT}/server_go/deploy_paths.sh"
fi
phase_ts=$(date +%s)

release_log '远端部署' '开始安装、启迁、重启和就绪检查...'
printf -v remote_deploy_cmd 'cd -- %q && chmod 0750 -- deploy.sh && bash ./deploy.sh %q %q %q %q %q' \
    "${DEPLOY_DIR}" "${APP_NAME}" "${BUILD_NUMBER}" "${DEPLOY_ENV}" "${DEPLOY_DIR}" "${SHARED_DIR}"
release_live "$RELEASE_LOG_DIR/deploy_${RELEASE_ATTEMPT}.log" '远端部署' \
    "${SSH_ARGS[@]}" -- "$REMOTE" "$remote_deploy_cmd"
phase_done deploy '远端部署' '安装、重启和就绪检查完成'
rm -f "$RELEASE_LOG_DIR/failure.txt"

end_ts=$(date +%s)
release_result transfer '传输与部署' "成功 | 第 ${RELEASE_ATTEMPT} 次尝试" "$start_ts"
