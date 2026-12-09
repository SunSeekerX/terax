#!/usr/bin/env bash
# 由手工发布脚本在已钉死指纹的 SSH 会话中调用.
open_staged_input() {
    local component=$1 digest selected source_file status
    shift
    case "$component" in server_go|server_admin_ui) ;; *) return 2 ;; esac
    [[ -n "${CI_STAGE_ARCHIVE:-}" ]] || return 0
    source_file="/data/terax/ci_incoming/$component.tar"
    "$@" "if test -f '$source_file' && test ! -L '$source_file'; then exit 0; else exit 3; fi" || {
        status=$?
        [[ "$status" != 3 ]] || return 0
        return "$status"
    }
    digest=$(gzip -dc -- "$CI_STAGE_ARCHIVE" | sha256sum) || return 1
    digest=${digest%% *}
    [[ "$digest" =~ ^[0-9a-f]{64}$ ]] || return 1
    selected=$("$@" "bash -s -- '$source_file' '$digest' '/var/tmp'" <<'REMOTE'
set -euo pipefail
source_file=$1
snapshot=$(mktemp -d "$3/terax_release.XXXXXXXX")
chmod 700 "$snapshot"
trap 'rm -rf -- "$snapshot"' EXIT
# 防符号链接 TOCTOU：不跟随软链接拷贝，拷贝后再次确认目标是常规文件而非软链接
cp --no-dereference --reflink=auto -- "$source_file" "$snapshot/archive.tar"
[[ -f "$snapshot/archive.tar" && ! -L "$snapshot/archive.tar" ]] || {
    echo '暂存包不是常规文件，已拒绝' >&2
    exit 0
}
if ! (cd "$snapshot" && printf '%s  archive.tar\n' "$2" | sha256sum --check --status); then
    echo '暂存包不属于本次已验证制品，改用本次构建直接上传' >&2
    exit 0
fi
# 双通道校验归档：-tvf 校验成员类型（仅 - 与 d），-tf 逐行校验原始路径（免疫列偏移 Tar-Slip 绕过）
type_count=0
while IFS= read -r line; do
    [[ -n "$line" ]] || continue
    type_char=${line:0:1}
    if [[ "$type_char" != '-' && "$type_char" != 'd' ]]; then
        echo "暂存归档包含不允许的文件类型 ($type_char)" >&2
        exit 1
    fi
    type_count=$((type_count + 1))
done < <(tar -tvf "$snapshot/archive.tar")
path_count=0
while IFS= read -r member_path; do
    [[ -n "$member_path" ]] || continue
    if [[ "$member_path" == /* || "/$member_path/" == *"/../"* || "$member_path" == *'\'* ]]; then
        echo "暂存归档包含越界路径: $member_path" >&2
        exit 1
    fi
    path_count=$((path_count + 1))
done < <(tar -tf "$snapshot/archive.tar")
if [[ "$type_count" -eq 0 || "$type_count" -ne "$path_count" ]]; then
    echo "暂存归档为空或成员计数不一致" >&2
    exit 1
fi
mkdir "$snapshot/input"
tar --no-same-owner --no-same-permissions -xf "$snapshot/archive.tar" -C "$snapshot/input"
rm -- "$snapshot/archive.tar"
printf '%s\n' "$snapshot/input"
trap - EXIT
REMOTE
    ) || return 1
    if [[ -n "$selected" && ! "$selected" =~ ^/var/tmp/terax_release\.[a-zA-Z0-9]{8}/input$ ]]; then
        echo '远端暂存快照路径无效' >&2
        return 1
    fi
    printf '%s' "$selected"
}

close_staged_input() {
    local input=$1
    shift
    if [[ "$input" =~ ^/var/tmp/terax_release\.[a-zA-Z0-9]{8}/input$ ]]; then
        "$@" "rm -rf -- '${input%/input}'" || echo "无法回收本次发布快照: $input" >&2
    fi
}
