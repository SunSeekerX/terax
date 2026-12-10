#!/usr/bin/env bash
set +x
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO_ROOT"
RELEASE_INPUT_DIR="${RELEASE_INPUT_DIR:-$REPO_ROOT}"
. ./server_go/deploy_paths.sh
. ./server_admin_ui/scripts/jenkins_log.sh
. ./server_data/dev_tools/ci_staged_input.sh
ui_start 'TeraX 前端上传与发布'
trap 'ui_failure "$?"' EXIT
trap 'exit 1' HUP INT TERM

: "${SSH_HOST:?缺少 SSH_HOST}" "${SSH_PORT:?缺少 SSH_PORT}" "${SSH_USER:?缺少 SSH_USER}"
: "${SSHPASS:?需要 Jenkins 凭据绑定}" "${DEPLOY_DIR:?缺少 DEPLOY_DIR}"
validate_ssh_target "$SSH_HOST" "$SSH_PORT" "$SSH_USER"
DEPLOY_DIR=$(normalize_deploy_path "$DEPLOY_DIR")
STAGING_DIR="${DEPLOY_DIR}.staging"
export SSHPASS

# 在执行任何包管理命令前先屏蔽 SSHPASS，避免生产 SSH 密码泄露给 apt-get 子进程
ensure_cmd() {
    local cmd="$1"
    if command -v "$cmd" >/dev/null 2>&1; then return 0; fi
    if [ "$(id -u)" -eq 0 ] && command -v apt-get >/dev/null 2>&1; then
        env -u SSHPASS apt-get update -qq
        env -u SSHPASS DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$cmd"
        command -v "$cmd" >/dev/null 2>&1 && return 0
    fi
    echo "ERROR: missing ${cmd} in Jenkins agent and cannot auto-install." >&2
    exit 1
}
ensure_cmd sshpass
ensure_cmd rsync
command -v node >/dev/null 2>&1 || { echo 'ERROR: missing node in Jenkins agent.' >&2; exit 1; }

log_relative=".agent_tmp/$(ui_date +%Y%m%d)_jenkins_ui_output/${BUILD_NUMBER:-local}"
log_dir="${REPO_ROOT}/$log_relative"
mkdir -p "$log_dir"
if [ ! -f "$log_dir/README.md" ]; then
    printf '# TeraX Jenkins 前端发布日志\n\n日期: %s 北京时间\n用途: 本次前端上传、发布的完整日志。\n' "$(ui_date '+%Y-%m-%d %H:%M:%S')" > "$log_dir/README.md"
fi
if [ -n "${BUILD_URL:-}" ]; then ui_logs_url="${BUILD_URL%/}/artifact/$log_relative/"; fi

known_hosts="${SSH_KNOWN_HOSTS_FILE:-}"
if [ -z "$known_hosts" ] || [ ! -s "$known_hosts" ] || ! grep -qvE '^[[:space:]]*(#|$)' "$known_hosts"; then
    echo "ERROR: 必须通过 Jenkins Secret File 注入有效的 SSH_KNOWN_HOSTS_FILE" >&2
    exit 1
fi

ssh_control_dir=$(mktemp -d /tmp/terax_ui_ssh.XXXXXX)
chmod 700 "$ssh_control_dir"
ssh_opts=(-o StrictHostKeyChecking=yes -o "UserKnownHostsFile=$known_hosts"
    -o GlobalKnownHostsFile=/dev/null -o ConnectTimeout=15
    -o ServerAliveInterval=15 -o ServerAliveCountMax=3
    -o ControlMaster=auto -o ControlPersist=15
    -o "ControlPath=$ssh_control_dir/master" -p "$SSH_PORT")
printf -v remote_shell '%q ' sshpass -e ssh "${ssh_opts[@]}"
remote_host="${SSH_USER}@${SSH_HOST}"
ssh_command=(sshpass -e ssh "${ssh_opts[@]}" -- "$remote_host")
staged_input=''
trusted_publish_dir=''
cleanup_ui_deploy() {
    local rc=$?
    trap - EXIT
    if [[ -n "$trusted_publish_dir" && -d "$trusted_publish_dir" ]]; then
        rm -rf -- "$trusted_publish_dir"
    fi
    close_staged_input "$staged_input" "${ssh_command[@]}"
    # 仅在失败时兜底清理 Webroot 外侧暂存目录中的上传载荷（成功时已由 dist.publish.sh 清理）
    if [[ "$rc" -ne 0 ]]; then
        printf -v clean_cmd 'rm -f -- %q %q %q' "$STAGING_DIR/dist.tar.gz" "$STAGING_DIR/dist.tar.gz.sha256" "$STAGING_DIR/dist.publish.sh"
        "${ssh_command[@]}" "$clean_cmd" >/dev/null 2>&1 || true
    fi
    sshpass -e ssh "${ssh_opts[@]}" -O exit -- "$remote_host" >/dev/null 2>&1 || true
    rm -rf -- "$ssh_control_dir"
    ui_failure "$rc"
}
trap cleanup_ui_deploy EXIT

ui_step '1/3' '检查发布归档、合成可信发布脚本与检查远端工具'
PAYLOAD_UI_DIR="${RELEASE_INPUT_DIR}/server_admin_ui"
for file in dist.tar.gz dist.tar.gz.sha256; do
    test -s "${PAYLOAD_UI_DIR}/$file"
    test ! -L "${PAYLOAD_UI_DIR}/$file"
done
(cd "${PAYLOAD_UI_DIR}" && sha256sum -c --quiet dist.tar.gz.sha256)
# 始终由受保护分支当前检出源码现场合成发布脚本，绝不执行归档/缓存目录中的 dist.publish.sh
trusted_publish_dir=$(mktemp -d)
cat -- "${REPO_ROOT}/server_admin_ui/scripts/jenkins_log.sh" "${REPO_ROOT}/server_admin_ui/scripts/jenkins_publish.sh" > "${trusted_publish_dir}/dist.publish.sh"
chmod 0600 -- "${trusted_publish_dir}/dist.publish.sh"

printf -v prepare_cmd 'set -e; test -d %q; mkdir -p -- %q; chmod 700 -- %q; for tool in bash tar mv find rm mktemp flock sha256sum rsync; do command -v "$tool" >/dev/null; done' \
    "$DEPLOY_DIR" "$STAGING_DIR" "$STAGING_DIR"
ui_run_logged "$log_dir/prepare.log" "${ssh_command[@]}" "$prepare_cmd"
ui_step_done

ui_step '2/3' '上传归档与可信发布脚本至 Webroot 外侧隔离暂存目录'
ui_log="$log_dir/transfer.log"
staged_input=$(open_staged_input server_admin_ui "${ssh_command[@]}")
if [[ -n "$staged_input" ]]; then
    echo '使用已校验的远端暂存制品（仅复用静态归档，发布脚本仍由可信源码现场推送）'
    printf -v stage_cp_cmd 'cd -- %q && cp -- dist.tar.gz dist.tar.gz.sha256 %q/' \
        "$staged_input/server_admin_ui" "$STAGING_DIR"
    ui_run_logged "$ui_log" "${ssh_command[@]}" "$stage_cp_cmd"
    LC_ALL=C rsync -rt --no-links --no-owner --no-group --no-devices --no-specials --protect-args \
        --info=progress2,name0 --outbuf=L --stats --partial -e "$remote_shell" \
        "${trusted_publish_dir}/dist.publish.sh" \
        "$remote_host:$STAGING_DIR/" 2>&1 | tee -a "$ui_log" | node server_data/dev_tools/ci_rsync_progress.mjs
else
    LC_ALL=C rsync -rt --no-links --no-owner --no-group --no-devices --no-specials --protect-args \
        --info=progress2,name0 --outbuf=L --stats --partial -e "$remote_shell" \
        "${PAYLOAD_UI_DIR}/dist.tar.gz" "${PAYLOAD_UI_DIR}/dist.tar.gz.sha256" "${trusted_publish_dir}/dist.publish.sh" \
        "$remote_host:$STAGING_DIR/" 2>&1 | tee "$ui_log" | node server_data/dev_tools/ci_rsync_progress.mjs
fi
ui_step_done

ui_step '3/3' '清理旧前端文件并发布新版'
ui_log="$log_dir/deploy.log"
printf -v publish_cmd 'cd -- %q && bash ./dist.publish.sh %q %q' "$STAGING_DIR" "$DEPLOY_DIR" "$STAGING_DIR"
env -u FORCE_COLOR NO_COLOR=1 TERM=dumb "${ssh_command[@]}" "$publish_cmd" 2>&1 | tee "$ui_log"
ui_step_done
printf '\n完整日志: %s\n' "${ui_logs_url:-$log_dir}"
