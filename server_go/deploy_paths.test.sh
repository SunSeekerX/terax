#!/usr/bin/env bash
set -euo pipefail
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
. "$root/server_go/deploy_paths.sh"
task_root="${DEPLOY_TEST_ROOT:-$root/.agent_tmp/$(date +%Y%m%d)_deploy_paths_tests}"
mkdir -p "$task_root"
fixture=$(mktemp -d "$task_root/case.XXXXXXXX")
printf '# 部署路径隔离回归\n\n只检查路径与渲染配置，不执行 systemctl、SSH 或安装。\n' > "$fixture/README.md"
for invalid in '' relative / // /. /./ ///./ /safe/.. /safe/../site $'/safe\npath'; do
    if normalize_deploy_path "$invalid" >/dev/null 2>&1; then echo "错误地接受了路径: $invalid"; exit 1; fi
done
[[ $(normalize_deploy_path '/data//terax live/go/./') == '/data/terax live/go' ]]
if [[ $(uname -s) == Linux ]]; then
    ln -s / "$fixture/root_alias"
    if resolve_deploy_path "$fixture/root_alias" >/dev/null 2>&1; then echo '错误地接受了根目录符号链接'; exit 1; fi
fi

# 执行实际配置渲染函数，将写入出口替换为本次测试目录。
sed -n '/^install_systemd() {/,/^config_start=/{ /^config_start=/d; p; }' "$root/server_go/deploy.sh" > "$fixture/renderers.sh"
. "$fixture/renderers.sh"
install_config_if_changed() { cat > "$fixture/$(basename -- "$1")"; }
mkdir() { :; }
DIR='/data/terax live %n $literal/go'
SHARED_DIR='/data/terax live %n $literal/shared'
BIN_DIR="$DIR/bin"
RUN_USER=terax
RUN_GROUP=terax
SERVICE=terax_go
DEPLOY_ENV=production
install_systemd
install_logrotate
unset -f mkdir
grep -Fx 'User=terax' "$fixture/terax_go.service"
grep -Fx 'Group=terax' "$fixture/terax_go.service"
grep -Fx 'ExecStart=:"/data/terax live %%n $literal/go/bin/current" -env production' "$fixture/terax_go.service"
grep -Fx 'WorkingDirectory=/data/terax live %%n $literal/go/.' "$fixture/terax_go.service"
grep -Fx 'ReadWritePaths=/data/terax live %%n $literal/go/logs /data/terax live %%n $literal/shared' "$fixture/terax_go.service"
grep -Fx 'StandardOutput=append:/data/terax live %%n $literal/go/logs/stdout.log' "$fixture/terax_go.service"
grep -Fx '"/data/terax live %n $literal/go/logs/*.log" {' "$fixture/terax_go"
grep -Fx '    su terax terax' "$fixture/terax_go"

# 校验 deploy.sh 的 YAML 字段解析：兼容引号、行尾注释以及字段缺失时不因 pipefail 崩溃。
sed -n '/^read_app_yaml_field() {/,/^}/p' "$root/server_go/deploy.sh" > "$fixture/yaml_reader.sh"
. "$fixture/yaml_reader.sh"
cat > "$fixture/config_quoted.yaml" <<'YAML'
app:
  port: "9822" # custom port
  api_prefix: '/v2/api' # custom prefix
other:
  port: 1234
YAML
[[ $(read_app_yaml_field "$fixture/config_quoted.yaml" port) == '9822' ]]
[[ $(read_app_yaml_field "$fixture/config_quoted.yaml" api_prefix) == '/v2/api' ]]
cat > "$fixture/config_minimal.yaml" <<'YAML'
app:
  name: terax
YAML
[[ -z $(read_app_yaml_field "$fixture/config_minimal.yaml" port) ]]
[[ -z $(read_app_yaml_field "$fixture/config_minimal.yaml" api_prefix) ]]

# 使用实际预备命令中的远端脚本，只在临时目录创建目录。
sed -n "/^    cat <<'REMOTE_PREPARE'/,/^REMOTE_PREPARE/{ /^    cat /d; /^REMOTE_PREPARE/d; p; }" "$root/server_data/dev_tools/jenkins_go_deploy.sh" > "$fixture/prepare.sh"
rsync() { :; }
export -f normalize_deploy_path resolve_deploy_path rsync
bash "$fixture/prepare.sh" "$fixture/terax live/go" "$fixture/shared live"
[[ -d "$fixture/terax live/go/config" && -d "$fixture/terax live/go/bin" && -d "$fixture/shared live/uploads" ]]
if bash "$fixture/prepare.sh" /. "$fixture/shared live" >/dev/null 2>&1; then echo '远端预备步骤未拒绝根目录'; exit 1; fi
printf 'PASS: 路径别名拒绝、含空格目录预备与服务配置渲染通过\n'
