import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync, gunzipSync } from 'node:zlib'
import { after, test } from 'node:test'

const repository = fileURLToPath(new URL('../../', import.meta.url))
const scripts = fileURLToPath(new URL('./', import.meta.url))
const artifacts = fs.mkdtempSync(path.join(os.tmpdir(), 'terax-ui-publish-test-'))
const bash = process.platform === 'win32' ? 'C:/Program Files/Git/bin/bash.exe' : 'bash'
const shellPath = value => process.platform === 'win32' ? value.replaceAll('\\', '/').replace(/^([A-Za-z]):/, (_, drive) => '/' + drive.toLowerCase()) : value
after(() => {
  fs.rmSync(artifacts, { recursive: true, force: true })
})
const bin = fs.mkdtempSync(path.join(artifacts, 'bin-'))
// Windows Git Bash 没有 flock;本测试只验证发布主流程和加锁失败分支,不声称验证 Linux 文件锁.
fs.writeFileSync(path.join(bin, 'flock'), '#!/bin/sh\nexit "${UI_FIXTURE_LOCKED:-0}"\n', { mode: 0o777 })
fs.writeFileSync(path.join(bin, 'mv'), '#!/bin/sh\nlast=""\nsource_file=""\nfor argument do source_file=$last; last=$argument; done\nif [ "$last" = index.html ] || [ "$last" = admin.html ]; then\n if [ "${UI_FIXTURE_FAIL_HTML:-0}" = 1 ]; then echo "fixture HTML rename error" >&2; exit 9; fi\n asset=$(sed -n \'s,.*src="/\\(assets/[^" ]*\\)".*,\\1,p\' "$source_file")\n if [ -n "$asset" ] && [ ! -f "$asset" ]; then echo "HTML published before its asset" >&2; exit 10; fi\nfi\nexec /usr/bin/mv "$@"\n', { mode: 0o777 })
const run = (command, args = [], options = {}) => execFileSync(bash, ['-c', 'export PATH="$1:$PATH"; shift; exec "$@"', 'fixture', shellPath(bin), command, ...args.map(shellPath)], { encoding: 'utf8', timeout: 30000, ...options })
const write = (root, name, content) => {
  const target = path.join(root, name)
  fs.mkdirSync(path.dirname(target), { recursive: true })
  fs.writeFileSync(target, content)
}
const workspace = () => {
  const root = fs.mkdtempSync(path.join(artifacts, 'site with spaces-'))
  fs.mkdirSync(path.join(root, 'site', 'assets'), { recursive: true })
  return root
}
const createRelease = (root, version, complete = true) => {
  const source = path.join(root, `source-${version}`)
  for (const entry of ['index.html', 'admin.html']) {
    const html = `<html><script src="/assets/page-${version}.js"></script></html>`
    write(source, entry, html)
    write(source, `${entry}.gz`, gzipSync(html))
  }
  write(source, `assets/page-${version}.js`, version)
  write(source, 'assets/shared-unchanged.js', 'shared')
  if (complete) write(source, 'build-info.txt', `Build Hash: ${version}`)
  const archive = path.join(root, 'site', 'dist.tar.gz')
  run('tar', ['-czf', archive, '-C', source, '.'])
  const hash = createHash('sha256').update(fs.readFileSync(archive)).digest('hex')
  fs.writeFileSync(`${archive}.sha256`, `${hash}  dist.tar.gz\n`)
}
const publish = (root, options) => run('bash', [path.join(scripts, 'jenkins_publish.sh'), path.join(root, 'site')], options)

test('publication removes old frontend files and preserves site configuration', () => {
  const root = workspace(), site = path.join(root, 'site')
  write(site, '.htaccess', 'site configuration')
  write(site, '.user.ini', 'php site configuration')
  write(site, '.well-known/acme-challenge/proof', 'certificate validation')
  write(site, 'downloads/terax_mobile_latest.apk', 'existing apk payload')
  write(site, '.asset_manifest', './bootstrap-old.js\0')
  write(site, 'bg/old.webp', 'old frontend background')
  write(site, 'monacoeditorwork/old.worker.js', 'old editor worker')
  write(site, 'assets/bootstrap-old.js', 'existing current build')
  for (const version of ['1', '2']) {
    createRelease(root, version)
    publish(root)
    assert.match(fs.readFileSync(path.join(site, 'index.html'), 'utf8'), new RegExp(`page-${version}`))
    assert.match(gunzipSync(fs.readFileSync(path.join(site, 'admin.html.gz'))).toString(), new RegExp(`page-${version}`))
    assert.equal(fs.readFileSync(path.join(site, 'build-info.txt'), 'utf8'), `Build Hash: ${version}`)
    assert.deepEqual(fs.readdirSync(path.join(site, 'assets')).sort(), [`page-${version}.js`, 'shared-unchanged.js'])
    assert.equal(fs.existsSync(path.join(site, '.asset_manifest')), false)
    assert.ok(fs.existsSync(path.join(site, '.ui-publish.lock')))
    assert.equal(fs.readdirSync(site).some(name => name.startsWith('.ui-stage.')), false)
  }
  assert.equal(fs.existsSync(path.join(site, 'assets/page-1.js')), false)
  assert.equal(fs.readFileSync(path.join(site, '.htaccess'), 'utf8'), 'site configuration')
  assert.equal(fs.readFileSync(path.join(site, '.user.ini'), 'utf8'), 'php site configuration')
  assert.equal(fs.readFileSync(path.join(site, '.well-known/acme-challenge/proof'), 'utf8'), 'certificate validation')
  assert.equal(fs.readFileSync(path.join(site, 'downloads/terax_mobile_latest.apk'), 'utf8'), 'existing apk payload')
  assert.equal(fs.existsSync(path.join(site, 'bg/old.webp')), false)
  assert.equal(fs.existsSync(path.join(site, 'monacoeditorwork/old.worker.js')), false)
  assert.equal(fs.readFileSync(path.join(site, 'assets/shared-unchanged.js'), 'utf8'), 'shared')
})

test('corrupt packages, missing required files and lock failures preserve current pages and assets', () => {
  const root = workspace(), site = path.join(root, 'site')
  createRelease(root, 'healthy')
  publish(root)
  for (const failure of ['checksum', 'incomplete', 'locked']) {
    createRelease(root, failure, failure !== 'incomplete')
    if (failure === 'checksum') fs.appendFileSync(path.join(site, 'dist.tar.gz'), 'corrupted transfer')
    assert.throws(() => publish(root, { stdio: 'pipe', env: { ...process.env, UI_FIXTURE_LOCKED: failure === 'locked' ? '1' : '0' } }))
    assert.match(fs.readFileSync(path.join(site, 'index.html'), 'utf8'), /page-healthy/)
    assert.equal(fs.readFileSync(path.join(site, 'build-info.txt'), 'utf8'), 'Build Hash: healthy')
    assert.equal(fs.readFileSync(path.join(site, 'assets/page-healthy.js'), 'utf8'), 'healthy')
    assert.equal(fs.readdirSync(site).some(name => name.startsWith('.ui-stage.')), false)
  }
})

test('build produces a self-contained verified package and rejects stale output after a failed build', () => {
  const root = fs.mkdtempSync(path.join(artifacts, 'build-'))
  for (const name of ['jenkins_build.sh', 'jenkins_publish.sh', 'jenkins_log.sh']) write(root, `scripts/${name}`, fs.readFileSync(path.join(scripts, name)))
  write(bin, 'pnpm', '#!/bin/sh\nset -eu\nif [ "${UI_FIXTURE_FAIL:-0}" = 1 ]; then echo "fixture dependency error" >&2; exit 7; fi\nif [ "$1" = run ]; then\n mkdir -p dist/assets\n echo index > dist/index.html\n echo admin > dist/admin.html\n echo build > dist/build-info.txt\n echo asset > dist/assets/page-test.js\nfi\n')
  fs.chmodSync(path.join(bin, 'pnpm'), 0o777)
  const build = () => run('sh', [path.join(root, 'scripts/jenkins_build.sh')])
  build()
  run('sha256sum', ['-c', 'dist.tar.gz.sha256'], { cwd: root })
  const files = run('tar', ['-tzf', path.join(root, 'dist.tar.gz')])
  assert.doesNotMatch(files, /retain_assets|asset_manifest/)
  assert.match(files, /\.\/assets\/page-test.js/)
  // 只转移 Publish over SSH 配置中的三个文件,远端没有仓库源码或共享函数.
  const site = path.join(root, 'isolated site')
  fs.mkdirSync(site)
  write(site, 'assets/previous.js', 'existing page')
  for (const name of ['dist.tar.gz', 'dist.tar.gz.sha256', 'dist.publish.sh']) fs.copyFileSync(path.join(root, name), path.join(site, name))
  run('bash', [path.join(site, 'dist.publish.sh'), site])
  assert.equal(fs.readFileSync(path.join(site, 'index.html'), 'utf8').trim(), 'index')
  assert.equal(fs.existsSync(path.join(site, 'assets/previous.js')), false)
  assert.equal(fs.existsSync(path.join(site, '.asset_manifest')), false)
  build()
  assert.throws(() => run('sh', [path.join(root, 'scripts/jenkins_build.sh')], { env: { ...process.env, UI_FIXTURE_FAIL: '1' }, stdio: 'pipe' }), error => {
    assert.equal(error.status, 7)
    assert.match(error.stderr, /fixture dependency error/)
    return true
  })
  for (const file of ['dist.tar.gz', 'dist.tar.gz.sha256', 'dist.publish.sh']) assert.equal(fs.existsSync(path.join(root, file)), false)
})

test('failed HTML publication returns nonzero after cleanup', () => {
  const root = workspace(), site = path.join(root, 'site')
  createRelease(root, 'healthy')
  publish(root)
  write(site, 'assets/expired.js', 'expired evidence')
  createRelease(root, 'next')
  assert.throws(() => publish(root, { env: { ...process.env, UI_FIXTURE_FAIL_HTML: '1' }, stdio: 'pipe' }), error => error.status === 9)
  assert.equal(fs.existsSync(path.join(site, 'build-info.txt')), false, 'failed publish must not claim a completed version')
  assert.equal(fs.existsSync(path.join(site, 'assets/expired.js')), false)
})

test('pipeline build and SSH deployment share the verified publisher and stop on transfer failure', () => {
  const root = fs.mkdtempSync(path.join(artifacts, 'pipeline workspace-'))
  const ui = path.join(root, 'server_admin_ui'), site = path.join(root, 'site')
  fs.mkdirSync(site)
  write(site, 'assets/previous.js', 'old browser resource')
  for (const name of ['jenkins_build.sh', 'jenkins_deploy.sh', 'jenkins_publish.sh', 'jenkins_log.sh']) write(ui, `scripts/${name}`, fs.readFileSync(path.join(scripts, name)))
  write(root, 'server_data/dev_tools/ci_rsync_progress.mjs', fs.readFileSync(path.join(repository, 'server_data/dev_tools/ci_rsync_progress.mjs')))
  write(root, 'server_data/dev_tools/ci_staged_input.sh', fs.readFileSync(path.join(repository, 'server_data/dev_tools/ci_staged_input.sh')))
  write(root, 'server_go/deploy_paths.sh', fs.readFileSync(path.join(repository, 'server_go/deploy_paths.sh')))
  write(bin, 'sshpass', '#!/bin/sh\nset -eu\n[ "$1" = -e ]\nshift\nexec "$@"\n')
  write(bin, 'ssh', '#!/bin/sh\nset -eu\nprintf "%s\\n" "$@" >> "$UI_FIXTURE_SSH_CALLS"\nwhile [ "$#" -gt 0 ]; do\n case "$1" in -o|-p) shift 2;; -O) exit 0;; --) shift;; root@fixture.invalid) shift; break;; *) exit 31;; esac\ndone\nexec /usr/bin/bash -c "$1"\n')
  write(bin, 'rsync', '#!/bin/sh\nset -eu\nwhile [ "$#" -gt 0 ]; do\n case "$1" in -e) remote_shell=$2; shift 2;; -*) shift;; *) break;; esac\ndone\n[ "$#" = 4 ]\nif [ "${UI_FIXTURE_TRANSFER_FAIL:-0}" = 1 ]; then echo "fixture transfer error" >&2; exit 23; fi\n# Exercise the exact rsync remote-shell quoting with a workspace containing spaces.\neval "$remote_shell -- root@fixture.invalid true"\ncp -- "$1" "$2" "$3" "${4#root@fixture.invalid:}"\n')
  for (const name of ['sshpass', 'ssh', 'rsync']) fs.chmodSync(path.join(bin, name), 0o777)
  write(bin, 'pnpm', '#!/bin/sh\nset -eu\nif [ "$1" = run ]; then\n mkdir -p dist/assets\n echo index > dist/index.html\n echo admin > dist/admin.html\n echo build > dist/build-info.txt\n echo asset > dist/assets/page-test.js\nfi\n')
  fs.chmodSync(path.join(bin, 'pnpm'), 0o777)
  const pipeline = fs.readFileSync(path.join(scripts, '../Jenkinsfile'), 'utf8')
  // 安全门禁：Jenkinsfile 严禁硬编码真实部署主机、端口、目录或凭据 ID，且必须执行受保护分支可信脚本而非缓存内脚本
  assert.doesNotMatch(pipeline, /\b(?:DEPLOY_DIR|SSH_HOST|SSH_PORT|SSH_CREDENTIALS_ID)\s*=\s*'[^']+'/)
  assert.doesNotMatch(pipeline, /JsonSlurper|TARGET_JSON_CACHE/)
  assert.match(pipeline, /fileId:\s*'deploy_targets_json'/)
  assert.match(pipeline, /ci_deploy_target\.mjs terax_admin_ui build-meta/)
  assert.match(pipeline, /ci_deploy_target\.mjs terax_admin_ui deploy-target/)
  assert.match(pipeline, /credentialsId:\s*credId/)
  assert.match(pipeline, /known_hosts_cred_id/)
  assert.match(pipeline, /variable:\s*'SSH_KNOWN_HOSTS_FILE'/)
  const ciBuild = fs.readFileSync(path.join(repository, 'server_data/dev_tools/ci_build.sh'), 'utf8')
  const buildEntry = ciBuild.match(/\n\s+(sh server_admin_ui\/scripts\/jenkins_build\.sh)/)[1]
  assert.match(pipeline, /ci_build\.sh server_admin_ui/)
  assert.doesNotMatch(pipeline, /jenkins_build\.sh/)
  const deployMatch = pipeline.match(/sh\s+'set \+x; bash (server_admin_ui\/scripts\/jenkins_deploy\.sh)'/)
  assert.ok(deployMatch, 'Jenkinsfile must invoke trusted checkout server_admin_ui/scripts/jenkins_deploy.sh')
  const deployEntry = `bash ${deployMatch[1]}`
  const calls = path.join(root, 'ssh-calls.log')
  const externalKnownHosts = path.join(root, 'secret-known-hosts')
  fs.writeFileSync(externalKnownHosts, 'fixture external secret known_hosts\n')
  const environment = {
    ...process.env,
    SSH_HOST: 'fixture.invalid',
    SSH_PORT: '2222',
    SSH_USER: 'root',
    SSHPASS: 'fixture-password',
    SSH_KNOWN_HOSTS_FILE: shellPath(externalKnownHosts),
    DEPLOY_DIR: shellPath(site),
    BUILD_NUMBER: '301',
    UI_FIXTURE_SSH_CALLS: shellPath(calls),
  }
  run('bash', ['-c', buildEntry], { cwd: root, env: environment })
  const output = run('bash', ['-c', deployEntry], { cwd: root, env: environment })
  assert.equal(fs.readFileSync(path.join(site, 'index.html'), 'utf8').trim(), 'index')
  assert.equal(fs.existsSync(path.join(site, '.asset_manifest')), false)
  assert.equal(fs.existsSync(path.join(site, 'assets/previous.js')), false)
  assert.equal(fs.existsSync(path.join(site, 'dist.tar.gz')), false, 'webroot must never contain dist.tar.gz')
  assert.equal(fs.existsSync(path.join(site, 'dist.publish.sh')), false, 'webroot must never contain dist.publish.sh')
  assert.match(fs.readFileSync(calls, 'utf8'), /StrictHostKeyChecking=yes/)
  assert.match(fs.readFileSync(calls, 'utf8'), /UserKnownHostsFile=.*secret-known-hosts/)
  assert.equal(output.includes('fixture-password'), false)
  assert.throws(() => run('bash', ['-c', deployEntry], { cwd: root, env: { ...environment, UI_FIXTURE_TRANSFER_FAIL: '1' }, stdio: 'pipe' }), error => error.status === 23)
  assert.equal([...fs.readFileSync(calls, 'utf8').matchAll(/bash \.\/dist\.publish\.sh/g)].length, 1, 'a failed transfer cannot execute the publisher')
  assert.throws(() => run('bash', ['-c', deployEntry], { cwd: root, env: { ...environment, UI_FIXTURE_FAIL_HTML: '1' }, stdio: 'pipe' }), error => error.status === 9)
  assert.equal(fs.existsSync(path.join(site, 'build-info.txt')), false)
})
