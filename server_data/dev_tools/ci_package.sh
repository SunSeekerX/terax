#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
component="${1:?缺少组件名称}"
payload=".agent_tmp/ci_payload/$component"
rm -rf "$payload" ci_artifacts
mkdir -p "$payload/server_data/dev_tools"

case "$component" in
    server_go)
        mkdir -p "$payload/server_go"
        cp -l server_go/terax_go "$payload/server_go/" 2>/dev/null || cp server_go/terax_go "$payload/server_go/"
        cp server_go/deploy.sh server_go/deploy_paths.sh "$payload/server_go/"
        cp server_data/dev_tools/ci_rsync_progress.mjs "$payload/server_data/dev_tools/"
        cp server_data/dev_tools/ci_staged_input.sh "$payload/server_data/dev_tools/"
        cp server_data/dev_tools/jenkins_go_log.sh "$payload/server_data/dev_tools/"
        cp server_data/dev_tools/jenkins_go_deploy.sh "$payload/server_data/dev_tools/"
        ;;
    server_admin_ui)
        mkdir -p "$payload/server_admin_ui/scripts"
        cp server_data/dev_tools/ci_rsync_progress.mjs "$payload/server_data/dev_tools/"
        cp server_data/dev_tools/ci_staged_input.sh "$payload/server_data/dev_tools/"
        cp server_admin_ui/dist.tar.gz server_admin_ui/dist.tar.gz.sha256 server_admin_ui/dist.publish.sh "$payload/server_admin_ui/"
        cp server_admin_ui/scripts/jenkins_deploy.sh server_admin_ui/scripts/jenkins_log.sh "$payload/server_admin_ui/scripts/"
        ;;
    *) echo "不支持的组件: $component" >&2; exit 1 ;;
esac

node server_data/dev_tools/ci_artifact.mjs pack "$component" "$payload"
