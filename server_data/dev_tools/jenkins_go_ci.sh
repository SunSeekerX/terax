#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
. ./server_data/dev_tools/jenkins_go_log.sh
GO_VERSION=$(awk '$1=="toolchain" {sub(/^go/,"",$2); print $2; exit}' server_go/go.mod)
if [ -z "$GO_VERSION" ]; then
    GO_VERSION=$(awk '/^go / {print $2; exit}' server_go/go.mod)
fi
if [[ ! "$GO_VERSION" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]; then
    echo "ERROR: 无法从 server_go/go.mod 解析有效 Go 版本: $GO_VERSION" >&2
    exit 2
fi
: "${BUILD_NUMBER:?缺少 CI 编号}"
if [[ ! "$BUILD_NUMBER" =~ ^[0-9A-Za-z._-]+$ ]]; then
    echo "ERROR: 非法的 BUILD_NUMBER: $BUILD_NUMBER" >&2
    exit 2
fi

if [ -n "${JENKINS_HOME:-}" ] && [ -d "$JENKINS_HOME" ] && [ -w "$JENKINS_HOME" ]; then
    TOOLCHAIN_ROOT="$JENKINS_HOME/.cache/go-toolchains"
else
    TOOLCHAIN_ROOT="${WORKSPACE:?缺少 WORKSPACE}/.go"
fi
GO_DIR="${TOOLCHAIN_ROOT}/go${GO_VERSION}_linux_amd64"

install_go_toolchain() {
    if [ -x "$GO_DIR/bin/go" ] && "$GO_DIR/bin/go" version | grep -qx "go version go${GO_VERSION} linux/amd64"; then
        return 0
    fi
    test "$(uname -sm)" = 'Linux x86_64' || { echo 'CI 需要 Linux amd64 agent' >&2; exit 1; }
    command -v node >/dev/null 2>&1 || { echo 'ERROR: 校验 Go 工具链官方 SHA256 需要 node' >&2; exit 2; }
    command -v sha256sum >/dev/null 2>&1 || { echo 'ERROR: 校验 Go 工具链需要 sha256sum' >&2; exit 2; }
    mkdir -p -- "$TOOLCHAIN_ROOT"
    local toolchain_tmp go_sha
    toolchain_tmp=$(mktemp -d "${TOOLCHAIN_ROOT}/.install_${GO_VERSION}_XXXXXX")
    trap 'rm -rf -- "${toolchain_tmp:-}"' RETURN
    curl --fail --location --silent --show-error --connect-timeout 15 --max-time 90 --retry 2 \
        'https://go.dev/dl/?mode=json&include=all' -o "$toolchain_tmp/dl.json"
    go_sha=$(node -e '
        const fs = require("node:fs");
        const [file, ver] = process.argv.slice(1);
        const entry = JSON.parse(fs.readFileSync(file, "utf8")).find(i => i.version === "go" + ver);
        const f = entry?.files?.find(i => i.os === "linux" && i.arch === "amd64" && i.kind === "archive");
        if (!f || !/^[0-9a-f]{64}$/.test(f.sha256)) process.exit(1);
        process.stdout.write(f.sha256);
    ' "$toolchain_tmp/dl.json" "$GO_VERSION") || {
        echo "ERROR: 无法从 go.dev 官方清单解析 Go ${GO_VERSION} linux/amd64 SHA256" >&2
        exit 2
    }
    curl --fail --location --silent --show-error --connect-timeout 15 --max-time 300 --retry 2 \
        "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o "$toolchain_tmp/go.tar.gz"
    if ! printf '%s  %s\n' "$go_sha" "$toolchain_tmp/go.tar.gz" | sha256sum -c -; then
        echo "ERROR: Go ${GO_VERSION} 官方 SHA256 校验失败" >&2
        exit 2
    fi
    tar --no-same-owner -xzf "$toolchain_tmp/go.tar.gz" -C "$toolchain_tmp"
    rm -rf -- "$GO_DIR"
    mv -- "$toolchain_tmp/go" "$GO_DIR"
}

if [ ! -x "$GO_DIR/bin/go" ] || ! "$GO_DIR/bin/go" version | grep -qx "go version go${GO_VERSION} linux/amd64"; then
    mkdir -p -- "$TOOLCHAIN_ROOT"
    if command -v flock >/dev/null 2>&1; then
        exec 9>"${TOOLCHAIN_ROOT}/.go_${GO_VERSION}_linux_amd64.lock"
        flock 9
        install_go_toolchain
        exec 9>&-
    else
        install_go_toolchain
    fi
fi

export PATH="$GO_DIR/bin:$PATH" GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1
if [ -n "${JENKINS_HOME:-}" ] && [ -d "$JENKINS_HOME" ]; then
    export GOCACHE="${GOCACHE:-$JENKINS_HOME/.cache/go-build}"
    export GOMODCACHE="${GOMODCACHE:-$JENKINS_HOME/.cache/go-mod}"
    mkdir -p -- "$GOCACHE" "$GOMODCACHE"
fi
go version
cd server_go
release_run "$RELEASE_LOG_DIR/go_vet.log" 'Go 静态检查' go vet ./...
release_run "$RELEASE_LOG_DIR/go_test.log" 'Go 架构门禁与单测' go test -buildvcs=false -count=1 ./...
release_run "$RELEASE_LOG_DIR/compile.log" 'Go 编译' go build \
    -buildvcs=false \
    -trimpath \
    -tags=timetzdata \
    -ldflags="-s -w -X terax_server/config.BuildTag=${BUILD_NUMBER}" \
    -o terax_go ./cmd/server
test -s terax_go
if [ -n "${BUILD_NUMBER:-}" ] && [ -d "$WORKSPACE/.agent_tmp" ]; then
    (
        cd -- "$WORKSPACE"
        current_log_real=$(cd -- "$RELEASE_LOG_DIR" && pwd -P)
        kept=0
        while IFS= read -r -d '' d; do
            [ -d "$d" ] || continue
            d_real=$(cd -- "$d" && pwd -P)
            if [ "$d_real" = "$current_log_real" ]; then kept=$((kept + 1)); continue; fi
            if [ "$kept" -lt 5 ]; then kept=$((kept + 1)); continue; fi
            rm -rf -- "$d"
            rmdir -- "$(dirname -- "$d")" 2>/dev/null || true
        done < <(find .agent_tmp -mindepth 2 -maxdepth 2 -type d -path '.agent_tmp/[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]_jenkins_go/*' -printf '%T@\t%p\0' 2>/dev/null | sort -zr -k1,1 | cut -z -f2-)
    )
fi
release_log 'Go 编译' 'TeraX Linux amd64 静态二进制编译完成（已内嵌全量 SQL 迁移与硬件初始数据）'
