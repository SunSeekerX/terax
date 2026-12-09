#!/usr/bin/env bash
set -euo pipefail

if ! command -v ui_start >/dev/null 2>&1; then
    . "$(dirname "$0")/jenkins_log.sh"
fi
ui_start 'TeraX 前端发布'
stage_dir=''
staging_dir=''
cleanup_publish() {
    local ui_exit_status=$?
    if [ -n "$stage_dir" ]; then rm -rf -- "$stage_dir"; fi
    if [ -n "$staging_dir" ]; then
        rm -f -- "$staging_dir/dist.tar.gz" "$staging_dir/dist.tar.gz.sha256" "$staging_dir/dist.publish.sh"
    fi
    ui_failure "$ui_exit_status"
}
trap cleanup_publish EXIT
trap 'exit 1' HUP INT TERM

[[ "$#" -eq 1 || "$#" -eq 2 ]] || { echo '用法: bash dist.publish.sh 发布目录 [隔离暂存目录]' >&2; exit 1; }
deploy_dir=$1
staging_dir=${2:-$1}
cd -- "$deploy_dir"
deploy_dir=$(pwd -P)
[[ "$deploy_dir" != / ]] || { echo '发布目录不能是根目录' >&2; exit 1; }
staging_dir=$(cd -- "$staging_dir" && pwd -P)
[[ "$staging_dir" != / ]] || { echo '暂存目录不能是根目录' >&2; exit 1; }
printf '发布目录: %s\n发布方式: 清理旧前端文件后写入新版本\n' "$deploy_dir"

ui_step '1/3' '校验发布包与归档成员并解压'
exec 9> "$staging_dir/.ui-publish.lock"
flock -n 9 || { echo '已有发布任务正在执行,本次停止' >&2; exit 1; }
(cd -- "$staging_dir" && sha256sum -c --quiet dist.tar.gz.sha256)

# 双通道校验 tar 归档：-tvzf 检验文件类型（仅 - 与 d），-tzf 逐行检验原始路径（免疫列偏移 Tar-Slip 绕过）
type_count=0
while IFS= read -r line; do
    [[ -n "$line" ]] || continue
    type_char=${line:0:1}
    if [[ "$type_char" != '-' && "$type_char" != 'd' ]]; then
        printf '发布包包含不允许的文件类型 (%s): %s\n' "$type_char" "$line" >&2
        exit 1
    fi
    type_count=$((type_count + 1))
done < <(tar -tvzf "$staging_dir/dist.tar.gz")
path_count=0
while IFS= read -r member_path; do
    [[ -n "$member_path" ]] || continue
    if [[ "$member_path" == /* || "/$member_path/" == *"/../"* || "$member_path" == *'\'* ]]; then
        printf '发布包包含越界路径: %s\n' "$member_path" >&2
        exit 1
    fi
    path_count=$((path_count + 1))
done < <(tar -tzf "$staging_dir/dist.tar.gz")
if [[ "$type_count" -eq 0 || "$type_count" -ne "$path_count" ]]; then
    printf '发布包为空或成员计数不一致\n' >&2
    exit 1
fi

stage_dir=$(mktemp -d "$staging_dir/.ui-stage.XXXXXX")
tar --no-same-owner --no-same-permissions -xzf "$staging_dir/dist.tar.gz" -C "$stage_dir"
for required_file in index.html admin.html build-info.txt; do
    if [ ! -s "$stage_dir/$required_file" ] || [ -L "$stage_dir/$required_file" ]; then
        printf '发布包缺少合法文件: %s\n' "$required_file" >&2
        exit 1
    fi
done
if [ ! -d "$stage_dir/assets" ] || [ -L "$stage_dir/assets" ]; then
    printf '发布包缺少目录: assets\n' >&2
    exit 1
fi
ui_step_done

ui_step '2/3' '清理旧前端文件'
preserve_downloads=()
if [ ! -d "$stage_dir/downloads" ]; then
    preserve_downloads=(! -name downloads)
fi
find "$deploy_dir" -mindepth 1 -maxdepth 1 ! -path "$stage_dir" \
    ! -name .htaccess ! -name .user.ini ! -name .well-known ! -name .ui-publish.lock \
    ! -name dist.tar.gz ! -name dist.tar.gz.sha256 ! -name dist.publish.sh \
    "${preserve_downloads[@]}" \
    -exec rm -rf -- {} +
ui_step_done

ui_step '3/3' '写入新版资源、页面与版本信息'
find "$stage_dir" -mindepth 1 -maxdepth 1 \
    ! -name .htaccess ! -name .user.ini ! -name .well-known \
    ! -name index.html ! -name index.html.gz ! -name admin.html ! -name admin.html.gz \
    ! -name build-info.txt -exec mv -t "$deploy_dir" -- {} +
mv -f -- "$stage_dir/index.html" index.html
mv -f -- "$stage_dir/admin.html" admin.html
for html_gzip in index.html.gz admin.html.gz; do
    if [ -f "$stage_dir/$html_gzip" ]; then mv -f -- "$stage_dir/$html_gzip" "$html_gzip"; fi
done
mv -f -- "$stage_dir/build-info.txt" build-info.txt
ui_step_done

rm -f -- "$staging_dir/dist.tar.gz" "$staging_dir/dist.tar.gz.sha256" "$staging_dir/dist.publish.sh"
printf '\n========== 发布命令完成 ==========\n'
ui_build_info "$deploy_dir/build-info.txt"
printf '发布用时: %s\n' "$(ui_duration "$(($(date +%s) - ui_started_at))")"
printf '检查入口: /admin, /, /build-info.txt\n'
