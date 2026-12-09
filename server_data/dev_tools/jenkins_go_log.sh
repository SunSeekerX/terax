#!/bin/sh
# 由 Jenkins 流水线与 Go 发布脚本共用,固定北京时间日志格式.
release_date() {
    TZ=Asia/Shanghai date "$@"
}

RELEASE_DAY="${RELEASE_DAY:-$(release_date +%Y%m%d)}"
RELEASE_LOG_DIR="${RELEASE_LOG_DIR:-${WORKSPACE:-$PWD}/.agent_tmp/${RELEASE_DAY}_jenkins_go/${BUILD_NUMBER:-local}}"
mkdir -p "$RELEASE_LOG_DIR"
if [ ! -f "$RELEASE_LOG_DIR/README.md" ]; then
    printf '# TeraX Go Jenkins 发布日志\n\n日期: %s 北京时间 UTC+8\n用途: 本次构建的阶段摘要和完整命令输出。\n复用: 在 Jenkins 构建页下载归档附件,按阶段或传输尝试查看。\n验证: 各阶段以退出码和摘要为准,失败详情见 failure.txt 及对应日志。\n' \
        "$(release_date +%F)" > "$RELEASE_LOG_DIR/README.md"
fi

release_log() {
    printf '[%s 北京时间 UTC+8] [%s] %s\n' "$(release_date '+%Y-%m-%d %H:%M:%S')" "$1" "$2"
}

release_duration() {
    if [ "$1" -ge 60 ]; then
        printf '%s分%02d秒' "$(( $1 / 60 ))" "$(( $1 % 60 ))"
    else
        printf '%s秒' "$1"
    fi
}

release_bytes() {
    awk -v bytes="$1" 'BEGIN {
        if (bytes >= 1048576) printf "%.2f MiB", bytes / 1048576;
        else if (bytes >= 1024) printf "%.1f KiB", bytes / 1024;
        else printf "%d B", bytes;
    }'
}

release_result() {
    result_time=$(release_duration "$(( $(date +%s) - $4 ))")
    printf '%s | %s | %s\n' "$2" "$3" "$result_time" > "$RELEASE_LOG_DIR/$1.txt"
    release_log "$2" "$3 | 耗时 ${result_time}"
}

release_run() {
    if [ "${VERBOSE_LOGS:-false}" = true ]; then
        release_live "$@"
        return $?
    fi
    run_file="$1"
    run_label="$2"
    shift 2
    if "$@" > "$run_file" 2>&1; then
        return 0
    else
        run_rc=$?
        printf '%s | 退出码 %s | %s\n' "$run_label" "$run_rc" "$run_file" > "$RELEASE_LOG_DIR/failure.txt"
        release_log '失败' "${run_label} | 退出码 ${run_rc} | 以下为日志末尾 80 行"
        tail -n 80 "$run_file"
        release_log '详情' "完整日志: ${run_file}"
        return "$run_rc"
    fi
}

release_live() {
    live_file="$1"
    live_label="$2"
    shift 2
    if bash -o pipefail -c 'output=$1; shift; "$@" 2>&1 | tee "$output"' _ "$live_file" "$@"; then
        return 0
    else
        live_rc=$?
        printf '%s | 退出码 %s | %s\n' "$live_label" "$live_rc" "$live_file" > "$RELEASE_LOG_DIR/failure.txt"
        release_log '失败' "${live_label} | 退出码 ${live_rc} | 完整日志: ${live_file}"
        return "$live_rc"
    fi
}

release_sync() {
    sync_key="$1"
    sync_label="$2"
    shift 2
    sync_start=$(date +%s)
    release_log "$sync_label" '正在比对并同步...'
    sync_file="$RELEASE_LOG_DIR/${sync_key}_${RELEASE_ATTEMPT:-1}.log"
    if bash -o pipefail -c 'log=$1; cmd=$2; shift 2; "$cmd" --info=progress2,name0 --outbuf=L "$@" 2>&1 | tee "$log" | node server_data/dev_tools/ci_rsync_progress.mjs' _ "$sync_file" "$@"; then
        :
    else
        sync_rc=$?
        printf '%s | 退出码 %s | %s\n' "$sync_label" "$sync_rc" "$sync_file" > "$RELEASE_LOG_DIR/failure.txt"
        tail -n 20 "$sync_file"
        return "$sync_rc"
    fi
    sync_files=$(awk -F ': ' '/^Number of regular files transferred:/ {gsub(/,/, "", $2); print $2}' "$sync_file")
    sync_sent=$(awk -F ': ' '/^Total bytes sent:/ {gsub(/,/, "", $2); print $2}' "$sync_file")
    release_result "$sync_key" "$sync_label" "更新 ${sync_files:-0} 个文件 | 发送 $(release_bytes "${sync_sent:-0}")" "$sync_start"
}
