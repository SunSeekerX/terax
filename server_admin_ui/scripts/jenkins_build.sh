#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
. ./scripts/jenkins_log.sh
ui_start 'TeraX 前端构建与打包'
trap 'ui_failure "$?"' EXIT
trap 'exit 1' HUP INT TERM

log_relative=".agent_tmp/$(ui_date +%Y%m%d)_jenkins_ui_output/${BUILD_NUMBER:-local}"
log_dir="$(cd .. && pwd)/$log_relative"
if [ -n "${BUILD_URL:-}" ]; then ui_logs_url="${BUILD_URL%/}/artifact/$log_relative/"; fi
mkdir -p "$log_dir"
printf '# TeraX Jenkins 前端构建日志\n\n日期: %s\n用途: 保留本次依赖与构建完整日志,供失败定位和 Jenkins 归档。\n' \
    "$(ui_date '+%Y-%m-%d %H:%M:%S') 北京时间" > "$log_dir/README.md"
printf '任务: %s | 构建编号: %s\n' "${JOB_NAME:-本地执行}" "${BUILD_NUMBER:-local}"
printf '完整日志目录: %s\n' "$log_dir"
rm -f dist.tar.gz dist.tar.gz.sha256 dist.publish.sh

ui_step '1/3' '检查并安装锁定的依赖'
ui_run_logged "$log_dir/dependencies.log" pnpm install --frozen-lockfile
ui_step_done
install_seconds=$ui_phase_seconds
ui_warnings "$log_dir/dependencies.log"

ui_step '2/3' '构建生产前端'
ui_run_logged "$log_dir/build.log" pnpm run build:prod
for required_file in index.html admin.html build-info.txt; do
    if [ ! -s "dist/$required_file" ]; then
        printf '缺少构建产物: dist/%s\n' "$required_file" >&2
        exit 1
    fi
done
ui_step_done
build_seconds=$ui_phase_seconds
ui_warnings "$log_dir/build.log"

ui_step '3/3' '生成发布包与校验文件'
if command -v pigz >/dev/null 2>&1; then
    tar --use-compress-program='pigz -1' -cf dist.tar.gz -C dist .
else
    tar --use-compress-program='gzip -1' -cf dist.tar.gz -C dist .
fi
sha256sum dist.tar.gz > dist.tar.gz.sha256
cat scripts/jenkins_log.sh scripts/jenkins_publish.sh > dist.publish.sh
ui_step_done
archive_seconds=$ui_phase_seconds

printf '\n========== 构建完成 ==========\n'
ui_build_info dist/build-info.txt
printf '耗时: 依赖 %s | 构建 %s | 打包 %s | 合计 %s\n' \
    "$(ui_duration "$install_seconds")" "$(ui_duration "$build_seconds")" \
    "$(ui_duration "$archive_seconds")" "$(ui_duration "$(($(date +%s) - ui_started_at))")"
printf '发布包: dist.tar.gz (%s)\n' "$(ui_size "$(wc -c < dist.tar.gz)")"
printf '上传文件: dist.tar.gz, dist.tar.gz.sha256, dist.publish.sh\n'
if [ -n "${BUILD_NUMBER:-}" ] && [ -d ../.agent_tmp ]; then
    (
        cd ..
        kept=0
        find .agent_tmp -mindepth 2 -maxdepth 2 -type d -path '.agent_tmp/[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]_jenkins_ui_output/*' 2>/dev/null | sort -r | while IFS= read -r d; do
            [ -d "$d" ] || continue
            if [ "$d" = "$log_relative" ]; then kept=$((kept + 1)); continue; fi
            if [ "$kept" -lt 5 ]; then kept=$((kept + 1)); continue; fi
            rm -rf -- "$d"
            rmdir -- "$(dirname -- "$d")" 2>/dev/null || true
        done
    )
fi
if [ -n "$ui_logs_url" ]; then
    printf '下载完整日志: %s\n' "$ui_logs_url"
else
    printf '完整日志: %s\n' "$log_dir"
fi
