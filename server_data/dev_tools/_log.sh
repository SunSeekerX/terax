#!/bin/bash
# pull_prod 系列脚本共享的日志/着色助手,4 个脚本统一 source 本文件
# 默认跟随终端,宿主通过 FORCE_COLOR/NO_COLOR 控制容器日志;重定向默认关闭颜色和动画.
# 展示时区固定 Asia/Shanghai(见下方 dev_display_tz),容器内(pull_prod*)与宿主机(reset_dev)运行口径一致
# DEC_20260818_210436 一行一事:`动作 ... 成功/失败/注意`,不再打 section 横幅空行
# DEC_20260818_212000 长任务 step_start/step_ok:有 /dev/tty 则在 tty 上闪光标,否则先打"进行中"
# DEC_20260901_192246 并行 dump 用 flock 整行落盘;ssh/mysqldump/tar 噪声在调用侧压掉,避免与 spinner 粘行
# DEC_20260901_192925 恢复动态光标;串行 step_* 用 spinner,并行 CH 仍只打完成行不碰全局 spinner

if [ -z "${NO_COLOR+x}" ] && [ "${FORCE_COLOR:-}" != 0 ] && { [ -t 1 ] || [ -n "${FORCE_COLOR:-}" ]; }; then
  c_reset=$'\033[0m'; c_dim=$'\033[2m'; c_bold=$'\033[1m'
  c_green=$'\033[32m'; c_yellow=$'\033[33m'; c_red=$'\033[31m'; c_cyan=$'\033[36m'
  c_magenta=$'\033[35m'
else
  c_reset=''; c_dim=''; c_bold=''; c_green=''; c_yellow=''; c_red=''; c_cyan=''; c_magenta=''
fi

# 10MiB:dump/导入尺寸超过此值时尺寸段用黄+粗,扫日志一眼能看出大块
# DEC_20260909_015251 大文件尺寸着色
TERAX_LOG_LARGE_BYTES="${TERAX_LOG_LARGE_BYTES:-10485760}"

# 字节数 -> 可读;无 numfmt 回退裸数字+B
fmt_bytes() {
  local n="${1:-0}"
  if command -v numfmt >/dev/null 2>&1; then
    numfmt --to=iec --suffix=B "$n" 2>/dev/null || echo "${n}B"
  else
    echo "${n}B"
  fi
}

# 尺寸展示:>= 阈值则黄粗,否则原样
fmt_size_hl() {
  local n="${1:-0}" human
  human=$(fmt_bytes "${n}")
  if [ "${n}" -ge "${TERAX_LOG_LARGE_BYTES}" ] 2>/dev/null; then
    printf '%s%s%s' "${c_yellow}${c_bold}" "${human}" "${c_reset}"
  else
    printf '%s' "${human}"
  fi
}

# 闪烁画到真正终端(不依赖 stdout 是否 pipe);无控制终端时退化为两行"进行中/成功"
# 注意:容器里 /dev/tty 节点常在但无控制终端,[ -w ] 仍为真,一写就 ENXIO;用子 shell 实测且吞掉报错
_log_has_tty=0
if [ "${TERAX_STEP_NO_SPINNER:-0}" != 1 ] && [ -z "${NO_COLOR+x}" ] && [ "${FORCE_COLOR:-}" != 0 ] && ( : > /dev/tty ) 2>/dev/null; then _log_has_tty=1; fi

# devtools 运维日志展示时区单点:ts() 内强制,使容器内与宿主机脚本时间戳口径一致,不随执行机器漂移
# DEC_20260629_122517 故意与应用业务时区解耦,见 Dockerfile ENV TZ 处
dev_display_tz="Asia/Shanghai"
ts() { TZ="$dev_display_tz" date '+%Y-%m-%d %H:%M:%S'; }

_show_cursor() { [ "${_log_has_tty}" = "1" ] && printf '\033[?25h' > /dev/tty 2>/dev/null || true; }
_hide_cursor() { [ "${_log_has_tty}" = "1" ] && printf '\033[?25l' > /dev/tty 2>/dev/null || true; }

# 并行 dump 多子进程抢 stdout 时保证整行原子写出(防半行交叉)
# 使用当前用户独占 0700 目录存放锁文件，避免共享 /tmp 下可预测路径符号链接劫持
_log_lock_dir="${TMPDIR:-/tmp}/terax_dev_log_$(id -u)"
mkdir -p -- "${_log_lock_dir}" 2>/dev/null || true
chmod 700 -- "${_log_lock_dir}" 2>/dev/null || true
_log_lock_file="${_log_lock_dir}/output.lock"
_log_emit() {
  # 参数: $1=fd(1 stdout / 2 stderr), $2=整行内容(可含已着色 ANSI)
  local fd="$1" line="$2"
  if command -v flock >/dev/null 2>&1; then
    if [ "${fd}" = "2" ]; then
      flock -w 30 "${_log_lock_file}" bash -c 'printf "%s\n" "$1" >&2' _ "${line}"
    else
      flock -w 30 "${_log_lock_file}" printf '%s\n' "${line}"
    fi
  else
    local lockdir="${_log_lock_file}.d" n=0
    while ! mkdir "${lockdir}" 2>/dev/null; do
      n=$((n + 1))
      # 约 15s 后放弃加锁,仍写出避免卡死
      if [ "${n}" -gt 300 ]; then break; fi
      sleep 0.05
    done
    if [ "${fd}" = "2" ]; then
      printf '%s\n' "${line}" >&2
    else
      printf '%s\n' "${line}"
    fi
    rmdir "${lockdir}" 2>/dev/null || true
  fi
}

# 普通进度行(循环内明细,无成功/失败语义);先停 spinner 再写,避免与闪烁行叠字
log()  { _step_stop_spinner_silent; _show_cursor; _log_emit 1 "${c_dim}[$(ts)]${c_reset} $*"; }
# 一行一事:动作 ... 成功|注意|失败
ok()   { _step_stop_spinner_silent; _show_cursor; _log_emit 1 "${c_dim}[$(ts)]${c_reset} $* ${c_dim}...${c_reset} ${c_green}成功${c_reset}"; }
warn() { _step_stop_spinner_silent; _show_cursor; _log_emit 1 "${c_dim}[$(ts)]${c_reset} $* ${c_dim}...${c_reset} ${c_yellow}注意${c_reset}"; }
err()  { _step_stop_spinner_silent; _show_cursor; _log_emit 2 "${c_dim}[$(ts)]${c_reset} $* ${c_dim}...${c_reset} ${c_red}${c_bold}失败${c_reset}"; }

# 兼容旧调用:横幅已废弃,吞掉避免改漏的 section 再刷空行
section() { :; }

# ========== 长任务进行中(闪烁光标 / 进行中)==========
# 用法:
#   step_start "导入 MySQL terax -> terax_dev"
#   mysql ... || { step_err "mysql 退出 $?"; exit 1; }
#   step_ok
#   step_ok "99M"   # 可选详情 -> 动作 (99M) ... 成功
# 并行任务禁止调 step_start(全局 spinner 会串台),用 ok/err/log 打完成行
_step_label=""
_step_pid=""
_step_started=0

_step_stop_spinner_silent() {
  if [ -n "${_step_pid:-}" ]; then
    kill "${_step_pid}" 2>/dev/null || true
    wait "${_step_pid}" 2>/dev/null || true
    _step_pid=""
    if [ "${_log_has_tty}" = "1" ]; then
      # 清掉 tty 上的闪烁行,避免和随后 stdout 的成功行叠在一起
      printf '\r\033[K' > /dev/tty 2>/dev/null || true
    fi
  fi
}

step_start() {
  _step_stop_spinner_silent
  _step_label="$*"
  _step_started=${SECONDS}
  # TERAX_STEP_NO_SPINNER=1:mysql/CH 并行时禁止抢 /dev/tty,退化为进行中日志行
  if [ "${_log_has_tty}" = "1" ] && [ "${TERAX_STEP_NO_SPINNER:-0}" != "1" ]; then
    _hide_cursor
    (
      label="${_step_label}"
      # braille 旋转帧(数组避免多字节 ${str:i:1} 在 bash 下踩坑)
      frames=( '-' '\' '|' '/' )
      i=0
      n=${#frames[@]}
      # n=0 时禁用闪烁,避免 i%n 除零
      if [ "$n" -eq 0 ]; then
        printf '\r\033[2m[%s]\033[0m %s \033[2m... running\033[0m' "$(TZ=Asia/Shanghai date '+%Y-%m-%d %H:%M:%S')" "${label}" > /dev/tty
        while true; do sleep 1; done
      fi
      while true; do
        cur=$'\033[36m'"${frames[$((i % n))]}"$'\033[0m'
        i=$((i + 1))
        # 时间戳每帧刷新;整行写 /dev/tty,stdout 留给最终成功/失败行(可被日志采集)
        printf '\r\033[2m[%s]\033[0m %s \033[2m...\033[0m %s' "$(TZ=Asia/Shanghai date '+%Y-%m-%d %H:%M:%S')" "${label}" "${cur}" > /dev/tty
        sleep 0.1
      done
    ) &
    _step_pid=$!
  else
    _log_emit 1 "${c_dim}[$(ts)]${c_reset} ${_step_label} ${c_dim}...${c_reset} ${c_cyan}进行中${c_reset}"
  fi
}

step_ok() {
  local detail="${1:-}"
  local label="${_step_label:-}"
  _step_stop_spinner_silent
  _step_label=""
  _show_cursor
  if [ -z "$label" ]; then
    ok "${detail:-done}"
    return
  fi
  if [ -n "$detail" ]; then
    ok "${label} (${detail}, $((SECONDS - _step_started))s)"
  else
    ok "${label} ($((SECONDS - _step_started))s)"
  fi
}

step_err() {
  local detail="$*"
  local label="${_step_label:-}"
  _step_stop_spinner_silent
  _step_label=""
  _show_cursor
  if [ -z "$label" ]; then
    err "${detail:-unknown}"
    return
  fi
  if [ -n "$detail" ]; then
    err "${label}: ${detail}"
  else
    err "${label}"
  fi
}

# 中断时杀掉本 shell 的后台任务;有 job control 时 -- -pid 连同 curl 进程组一起杀
# DEC_20260908_223227 Ctrl-C 必须停 dump,禁止后台 curl 继续拉
_kill_bg_jobs() {
  local p
  for p in $(jobs -pr 2>/dev/null); do
    kill -TERM -- "-$p" 2>/dev/null || kill -TERM "$p" 2>/dev/null || true
  done
}

# 各脚本自己的 EXIT trap 须链式调用本函数(source 后再 trap 会覆盖)
_step_exit_hook() {
  _kill_bg_jobs
  _step_stop_spinner_silent
  _show_cursor
}
