#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
mkdir -p .agent_tmp/ci_logs
case "${1:?缺少组件名称}" in
    server_go)
        bash server_data/dev_tools/jenkins_go_ci.sh
        ;;
    server_admin_ui)
        sh server_admin_ui/scripts/jenkins_build.sh
        ;;
    *) echo '不支持的组件（仅支持 server_go | server_admin_ui）' >&2; exit 1 ;;
esac
