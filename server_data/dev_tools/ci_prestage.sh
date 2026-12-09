#!/usr/bin/env bash
set -euo pipefail

case "${1:-}" in server_go|server_admin_ui) component=$1 ;; *) exit 2 ;; esac
: "${SSH_HOST:?}" "${SSH_PORT:?}" "${STAGE_SSH_USER:?}" "${STAGE_SSH_KEY:?}" "${SSH_KNOWN_HOSTS_FILE:?必须通过 Secret File 注入 SSH_KNOWN_HOSTS_FILE}"
if [[ "$STAGE_SSH_USER" == root ]]; then
    echo '预传必须使用仅能写非公开暂存区的专用账号' >&2
    exit 1
fi
[[ "$SSH_HOST" =~ ^[A-Za-z0-9._:-]+$ ]] || { echo "非法的 SSH_HOST: $SSH_HOST" >&2; exit 2; }
[[ "$SSH_PORT" =~ ^[1-9][0-9]{0,4}$ && "$SSH_PORT" -le 65535 ]] || { echo "非法的 SSH_PORT: $SSH_PORT" >&2; exit 2; }
[[ "$STAGE_SSH_USER" =~ ^[A-Za-z0-9._-]+$ ]] || { echo "非法的 STAGE_SSH_USER: $STAGE_SSH_USER" >&2; exit 2; }
if [ ! -s "$SSH_KNOWN_HOSTS_FILE" ] || ! grep -qvE '^[[:space:]]*(#|$)' "$SSH_KNOWN_HOSTS_FILE"; then
    echo "ERROR: SSH_KNOWN_HOSTS_FILE 无效或为空" >&2
    exit 1
fi

cd "$(dirname "$0")/../.."
# 预传前强制校验 SHA256SUMS，禁止将未校验或损坏的制品传至远端暂存区
(cd ci_artifacts && sha256sum -c --quiet SHA256SUMS)

scratch=$(mktemp -d)
chmod 700 "$scratch"
trap 'rm -rf -- "$scratch"' EXIT
gzip -dc -- ci_artifacts/release.tar.gz > "$scratch/$component.tar"
printf -v transport '%q ' ssh -i "$STAGE_SSH_KEY" -o IdentitiesOnly=yes -o BatchMode=yes \
    -o StrictHostKeyChecking=yes -o "UserKnownHostsFile=$SSH_KNOWN_HOSTS_FILE" \
    -o GlobalKnownHostsFile=/dev/null -o ConnectTimeout=15 -o ServerAliveInterval=15 -o ServerAliveCountMax=3 -p "$SSH_PORT"
echo "预传 $component 到非公开暂存区，不执行发布脚本"
LC_ALL=C rsync -zc --protect-args --info=progress2,name0 --outbuf=L --stats --timeout=300 \
    -e "$transport" "$scratch/$component.tar" "$STAGE_SSH_USER@$SSH_HOST:$component.tar" |
    node server_data/dev_tools/ci_rsync_progress.mjs
