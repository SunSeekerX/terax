#!/usr/bin/env bash

normalize_deploy_path() {
    local value=${1-} part normalized=''
    local -a parts
    if [[ $value != /* || $value == *[[:cntrl:]]* ]]; then
        echo 'ERROR: 部署目录必须是无控制字符的绝对路径' >&2
        return 2
    fi
    IFS=/ read -r -a parts <<< "$value"
    for part in "${parts[@]}"; do
        case "$part" in
            ''|.) continue ;;
            ..) echo 'ERROR: 部署目录不能包含 .. 路径段' >&2; return 2 ;;
        esac
        if [[ "$part" == -* || ! "$part" =~ ^[A-Za-z0-9._@\ +-]+$ ]]; then
            echo "ERROR: 部署目录包含非法字符段: $part" >&2
            return 2
        fi
        normalized+="/$part"
    done
    [[ -n $normalized ]] || { echo 'ERROR: 部署目录不能是系统根目录' >&2; return 2; }
    printf '%s\n' "$normalized"
}

resolve_deploy_path() {
    local value
    value=$(normalize_deploy_path "${1-}") || return
    value=$(realpath -m -- "$value") || return
    [[ ! "$value" -ef / ]] || { echo 'ERROR: 部署目录不能指向系统根目录' >&2; return 2; }
    normalize_deploy_path "$value"
}

validate_ssh_target() {
    local host=${1-} port=${2-} user=${3-}
    if [[ ! "$host" =~ ^[A-Za-z0-9._:-]+$ || "$host" == -* ]]; then
        echo "ERROR: 非法的 SSH_HOST: $host" >&2
        return 2
    fi
    if [[ ! "$port" =~ ^[1-9][0-9]{0,4}$ || "$port" -gt 65535 ]]; then
        echo "ERROR: 非法的 SSH_PORT: $port" >&2
        return 2
    fi
    if [[ ! "$user" =~ ^[A-Za-z0-9._-]+$ || "$user" == -* ]]; then
        echo "ERROR: 非法的 SSH_USER: $user" >&2
        return 2
    fi
}

quote_config_path() {
    local value=$1
    value=${value//\\/\\\\}
    value=${value//\"/\\\"}
    printf '"%s"' "$value"
}

systemd_path_value() {
    printf '%s' "${1//%/%%}"
}

quote_systemd_path() {
    quote_config_path "$(systemd_path_value "$1")"
}
