#!/bin/sh

ui_date() {
    TZ=Asia/Shanghai date "$@"
}

ui_duration() {
    if [ "$1" -ge 60 ]; then
        printf '%s 分 %s 秒' "$(($1 / 60))" "$(($1 % 60))"
    else
        printf '%s 秒' "$1"
    fi
}

ui_size() {
    if [ "$1" -ge 1048576 ]; then
        printf '%s.%s MiB' "$(($1 / 1048576))" "$(($1 % 1048576 * 10 / 1048576))"
    elif [ "$1" -ge 1024 ]; then
        printf '%s.%s KiB' "$(($1 / 1024))" "$(($1 % 1024 * 10 / 1024))"
    else
        printf '%s B' "$1"
    fi
}

ui_start() {
    ui_started_at=$(date +%s)
    ui_phase='准备'
    ui_log=''
    ui_logs_url=''
    printf '\n========== %s ==========\n' "$1"
    printf '开始时间: %s 北京时间\n' "$(ui_date '+%Y-%m-%d %H:%M:%S')"
}

ui_step() {
    ui_phase="$1 $2"
    ui_phase_started_at=$(date +%s)
    ui_log=''
    printf '\n[%s] %s\n' "$1" "$2"
}

ui_step_done() {
    ui_phase_seconds=$(($(date +%s) - ui_phase_started_at))
    printf '  完成 | 用时 %s\n' "$(ui_duration "$ui_phase_seconds")"
}

ui_run_logged() {
    ui_log=$1
    shift
    if env -u FORCE_COLOR NO_COLOR=1 TERM=dumb "$@" > "$ui_log" 2>&1; then
        return 0
    else
        return $?
    fi
}

ui_failure() {
    if [ "$1" -eq 0 ]; then return 0; fi
    printf '\n[失败] %s | 退出码 %s | 已用时 %s\n' \
        "$ui_phase" "$1" "$(ui_duration "$(($(date +%s) - ui_started_at))")" >&2
    if [ -n "$ui_logs_url" ]; then printf '归档完成后下载日志: %s\n' "$ui_logs_url" >&2; fi
    if [ -n "$ui_log" ] && [ -f "$ui_log" ]; then
        printf '完整错误日志: %s\n' "$ui_log" >&2
        cat "$ui_log" >&2
    fi
    exit "$1"
}

ui_warnings() {
    if ui_warning_summary=$(grep -Ein '(^|[^[:alnum:]_])warn(ing)?([^[:alnum:]_]|$)|\[EVAL\]|\[PLUGIN_TIMINGS\]|imported multiple times|Some chunks are larger' "$1"); then
        printf '  提示(最多显示 8 行,完整内容见 %s):\n' "$(basename "$1")"
        printf '%s\n' "$ui_warning_summary" | head -n 8
    fi
}

ui_build_info() {
    sed -n -e 's/^Version: /版本: /p' -e 's/^Build Time: /构建时间(北京时间): /p' -e 's/^Build Hash: /提交: /p' "$1"
    printf '\n'
}
