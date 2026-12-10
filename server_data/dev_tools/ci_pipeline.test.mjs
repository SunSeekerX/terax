import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import {
  computeAdminUiCacheSalt,
  formatKeyValue,
  resolveBuildMeta,
  resolveDeployTarget,
  validateMobileReleaseBase,
} from './ci_deploy_target.mjs'

const devToolsDir = fileURLToPath(new URL('./', import.meta.url))
const repoRoot = path.resolve(devToolsDir, '../..')
const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'terax-ci-pipeline-test-'))
after(() => fs.rmSync(tmpRoot, { recursive: true, force: true }))

const VALID_GROOVY_ESCAPES = new Set(['t', 'b', 'n', 'r', 'f', '\\', "'", '"', '$', 'u', '\n', '\r'])

// 轻量 Groovy 2.4 词法/结构守卫：拦截 '''...''' 与 '...' 非法反斜杠转义（如 \/）、
// 换行前置 ? 三元表达式、括号不配对以及常见 Jenkins Sandbox 踩坑写法。
const auditGroovySource = (label, src) => {
  const errors = []
  const stack = []
  const pairs = { '{': '}', '(': ')', '[': ']' }
  const closers = new Set(['}', ')', ']'])

  let line = 1
  let i = 0
  while (i < src.length) {
    const ch = src[i]
    const next = src[i + 1]
    if (ch === '\n') { line++; i++; continue }
    // 行注释
    if (ch === '/' && next === '/') {
      while (i < src.length && src[i] !== '\n') i++
      continue
    }
    // 块注释
    if (ch === '/' && next === '*') {
      i += 2
      while (i < src.length && !(src[i] === '*' && src[i + 1] === '/')) {
        if (src[i] === '\n') line++
        i++
      }
      i += 2
      continue
    }
    // 三单引号 / 三双引号字符串
    if ((ch === "'" || ch === '"') && src.slice(i, i + 3) === ch.repeat(3)) {
      const quote = ch.repeat(3)
      const startLine = line
      i += 3
      let closed = false
      while (i < src.length) {
        if (src.slice(i, i + 3) === quote) { i += 3; closed = true; break }
        if (src[i] === '\\') {
          const esc = src[i + 1]
          if (!VALID_GROOVY_ESCAPES.has(esc)) {
            errors.push(`${label}:${line} ${quote} 字符串包含非法 Groovy 转义 \\${esc}`)
          }
          i += 2
          continue
        }
        if (src[i] === '\n') line++
        i++
      }
      if (!closed) errors.push(`${label}:${startLine} 未闭合的 ${quote} 字符串`)
      continue
    }
    // 单引号 / 双引号字符串
    if (ch === "'" || ch === '"') {
      const startLine = line
      i++
      let closed = false
      while (i < src.length) {
        if (src[i] === '\n') break
        if (src[i] === '\\') {
          const esc = src[i + 1]
          if (!VALID_GROOVY_ESCAPES.has(esc)) {
            errors.push(`${label}:${line} ${ch} 字符串包含非法 Groovy 转义 \\${esc}`)
          }
          i += 2
          continue
        }
        if (src[i] === ch) { i++; closed = true; break }
        i++
      }
      if (!closed) errors.push(`${label}:${startLine} 未闭合的 ${ch} 字符串`)
      continue
    }
    // Slashy 正则字面量（仅在 ==~ 或 =~ 后出现）
    if (ch === '/' && /(?:==~|=~)\s*$/.test(src.slice(Math.max(0, i - 12), i))) {
      i++
      while (i < src.length && src[i] !== '\n') {
        if (src[i] === '\\') { i += 2; continue }
        if (src[i] === '/') { i++; break }
        i++
      }
      continue
    }
    if (pairs[ch]) {
      stack.push({ ch, line })
    } else if (closers.has(ch)) {
      const top = stack.pop()
      if (!top || pairs[top.ch] !== ch) {
        errors.push(`${label}:${line} 括号不匹配: 遇到 '${ch}'`)
      }
    }
    i++
  }
  for (const unclosed of stack) {
    errors.push(`${label}:${unclosed.line} 未闭合的 '${unclosed.ch}'`)
  }
  // Groovy 2.4 禁止在语句换行后以独立 ? 开头写三元表达式
  const lines = src.split(/\r?\n/)
  for (let idx = 0; idx < lines.length; idx++) {
    if (/^\s*\?\s+/.test(lines[idx])) {
      errors.push(`${label}:${idx + 1} 检测到换行前置 '?' 三元写法（Groovy 2.4 编译会报错）`)
    }
  }
  return errors
}

const auditJenkinsfile = (relPath) => {
  const fullPath = path.join(repoRoot, relPath)
  const src = fs.readFileSync(fullPath, 'utf8')
  return { src, errors: auditGroovySource(relPath, src) }
}

test('Groovy auditor catches illegal slash escapes and multiline leading-question ternaries', () => {
  const badEscape = auditGroovySource('bad.Jenkinsfile', "sh '''node -e '/https:\\/\\/a/' '''\n")
  assert.ok(badEscape.some(e => e.includes('非法 Groovy 转义')), 'should detect \\/ inside triple quotes')
  const badTernary = auditGroovySource('bad.Jenkinsfile', "echo ok\n    ? 'a'\n    : 'b'\n")
  assert.ok(badTernary.some(e => e.includes('换行前置')), 'should detect leading ? ternary')
})

test('both Jenkinsfiles pass Groovy 2.4 lexical/syntax and Sandbox safety audits', () => {
  for (const relPath of ['server_admin_ui/Jenkinsfile', 'server_go/Jenkinsfile']) {
    const { src, errors } = auditJenkinsfile(relPath)
    assert.deepEqual(errors, [], `Jenkinsfile 语法/转义校验失败:\n${errors.join('\n')}`)
    assert.doesNotMatch(src, /JsonSlurper|rawBuild|TARGET_JSON_CACHE/, `${relPath} 不应依赖需审批或泄露环境的写法`)
    assert.doesNotMatch(src, /node\s+-e\s+'/, `${relPath} 不应内联多行 node -e 脚本`)
    assert.doesNotMatch(src, /\.each(?:Line)?\s*\{/, `${relPath} 避免 CPS 不安全的 .each/.eachLine 闭包`)
    assert.match(src, /fileId:\s*'deploy_targets_json'/)
    assert.match(src, /ci_deploy_target\.mjs/)
    assert.match(src, /variable:\s*'SSH_KNOWN_HOSTS_FILE'/)
    assert.match(src, /hudson\.model\.Cause\$UserIdCause/)
    assert.match(src, /def parseKeyValue\(String raw\)/)
  }
})

test('validateMobileReleaseBase accepts valid https or site-relative paths and rejects unsafe values', () => {
  assert.equal(validateMobileReleaseBase(''), '')
  assert.equal(validateMobileReleaseBase('  '), '')
  assert.equal(validateMobileReleaseBase('https://cdn.example.com/downloads'), 'https://cdn.example.com/downloads')
  assert.equal(validateMobileReleaseBase('https://cdn.example.com:8443/terax/apk/'), 'https://cdn.example.com:8443/terax/apk/')
  assert.equal(validateMobileReleaseBase('/downloads'), '/downloads')
  assert.equal(validateMobileReleaseBase('/downloads/android/'), '/downloads/android/')

  for (const bad of [
    'http://cdn.example.com/downloads',
    '//evil.example.com/downloads',
    '/downloads/../secret',
    'https://cdn.example.com/../secret',
    'https://user:pass@cdn.example.com/downloads',
    'javascript:alert(1)',
    'https://cdn.example.com/a\nb',
    'relative/path',
  ]) {
    assert.throws(() => validateMobileReleaseBase(bad), /mobile_release_base_url/)
  }
})

test('ci_deploy_target resolves build-meta and deploy-target via module and CLI', () => {
  const cfg = {
    servers: {
      prod_hk: {
        host: '198.51.100.10',
        port: 2222,
        cred_id: 'prod-ssh-cred',
        known_hosts_cred_id: 'prod-known-hosts',
      },
    },
    projects: {
      terax_admin_ui: {
        server: 'prod_hk',
        deploy_dir: '/www/wwwroot/terax',
        mobile_release_base_url: 'https://cdn.example.com/downloads',
      },
      terax_go: {
        server: 'prod_hk',
      },
    },
  }

  const meta = resolveBuildMeta(cfg, 'terax_admin_ui')
  assert.equal(meta.mobileReleaseBase, 'https://cdn.example.com/downloads')
  assert.equal(meta.cacheSalt, computeAdminUiCacheSalt('https://cdn.example.com/downloads'))
  assert.match(meta.cacheSalt, /^[a-f0-9]{16}$/)

  // 仅验证构建时允许 deploy_targets_json 中尚未配置 server/deploy_dir
  const emptyMeta = resolveBuildMeta({ projects: {} }, 'terax_admin_ui')
  assert.equal(emptyMeta.mobileReleaseBase, '')
  assert.equal(emptyMeta.cacheSalt, computeAdminUiCacheSalt(''))

  const uiTarget = resolveDeployTarget(cfg, 'terax_admin_ui')
  assert.deepEqual(uiTarget, {
    host: '198.51.100.10',
    port: '2222',
    dir: '/www/wwwroot/terax',
    credId: 'prod-ssh-cred',
    knownHostsCredId: 'prod-known-hosts',
  })

  const goTarget = resolveDeployTarget(cfg, 'terax_go')
  assert.deepEqual(goTarget, {
    host: '198.51.100.10',
    port: '2222',
    dir: '/data/terax/go',
    sharedDir: '/data/terax/shared',
    credId: 'prod-ssh-cred',
    knownHostsCredId: 'prod-known-hosts',
  })

  // 校验 CLI key=value 输出可被 Groovy parseKeyValue 等价解析
  const cfgFile = path.join(tmpRoot, 'deploy_targets.json')
  fs.writeFileSync(cfgFile, JSON.stringify(cfg))
  const cliOut = execFileSync(
    process.execPath,
    [path.join(devToolsDir, 'ci_deploy_target.mjs'), 'terax_admin_ui', 'deploy-target'],
    { encoding: 'utf8', env: { ...process.env, DEPLOY_TARGETS_FILE: cfgFile } },
  )
  assert.equal(cliOut, formatKeyValue(uiTarget))
  const parsed = Object.fromEntries(cliOut.trim().split('\n').map(line => {
    const idx = line.indexOf('=')
    return [line.slice(0, idx), line.slice(idx + 1)]
  }))
  assert.deepEqual(parsed, uiTarget)

  // 非法配置阻断
  assert.throws(() => resolveDeployTarget({ projects: {}, servers: {} }, 'terax_go'), /缺少项目配置/)
  assert.throws(() => resolveDeployTarget({
    servers: { s: { host: '-evil', port: 70000, cred_id: 'a b', known_hosts_cred_id: '' } },
    projects: { terax_admin_ui: { server: 's', deploy_dir: '/../etc' } },
  }, 'terax_admin_ui'), /生产部署目标配置不完整或非法/)
  assert.throws(() => formatKeyValue({ host: 'ok\nevil=1' }), /非法换行/)
})

test('ci_artifact pack, cache round-trip and build_salt mismatch guard work end-to-end', () => {
  const workDir = fs.mkdtempSync(path.join(tmpRoot, 'artifact-work-'))
  const payloadDir = path.join(workDir, 'payload')
  const cacheDir = path.join(workDir, '.ci_verified')
  const extractDir = path.join(workDir, 'release_input')
  fs.mkdirSync(path.join(payloadDir, 'server_admin_ui'), { recursive: true })
  fs.writeFileSync(path.join(payloadDir, 'server_admin_ui', 'dist.tar.gz'), 'fixture-archive')

  const fixtureCommit = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: repoRoot, encoding: 'utf8' }).trim()
  assert.match(fixtureCommit, /^[a-f0-9]{40}$/)

  const artifactScript = path.join(devToolsDir, 'ci_artifact.mjs')
  const runArtifact = (args, extraEnv = {}) => execFileSync(
    process.execPath,
    [artifactScript, ...args],
    {
      cwd: workDir,
      encoding: 'utf8',
      stdio: 'pipe',
      env: {
        ...process.env,
        GIT_DIR: path.join(repoRoot, '.git'),
        JOB_NAME: 'terax-admin-ui',
        BUILD_NUMBER: '42',
        CI_CACHE_SALT: '0123456789abcdef',
        ...extraEnv,
      },
    },
  ).trim()

  runArtifact(['pack', 'server_admin_ui', payloadDir])
  runArtifact(['cache-save', 'server_admin_ui', 'ci_artifacts', 'terax-admin-ui', '42', cacheDir, fixtureCommit])
  const hit = runArtifact(['cache-hit', 'server_admin_ui', cacheDir, 'terax-admin-ui', fixtureCommit])
  assert.equal(hit, '42')

  // 变更 CI_CACHE_SALT 后必须缓存未命中并拒绝校验
  assert.throws(
    () => runArtifact(['verify', 'server_admin_ui', 'ci_artifacts', 'terax-admin-ui', '42', '', fixtureCommit], { CI_CACHE_SALT: 'fedcba9876543210' }),
    /盐值/,
  )

  runArtifact(['extract', 'server_admin_ui', 'ci_artifacts', 'terax-admin-ui', '42', extractDir, fixtureCommit])
  assert.equal(fs.readFileSync(path.join(extractDir, 'server_admin_ui', 'dist.tar.gz'), 'utf8'), 'fixture-archive')
})
