import { createHash, randomUUID } from 'node:crypto'
import { createReadStream } from 'node:fs'
import fs from 'node:fs/promises'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const [command, component, directory, expectedJob, expectedBuild, destination, expectedCommit] = process.argv.slice(2)
const components = ['server_go', 'server_admin_ui']
const artifactNames = ['ci_manifest.json', 'release.tar.gz', 'SHA256SUMS']
const DEFAULT_CACHE_KEEP = 5

const requireValue = (condition, message) => { if (!condition) throw new Error(message) }

const detectTool = (cmd, args, matcher) => {
  try {
    const out = execFileSync(cmd, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
    return matcher ? matcher(out) : true
  } catch {
    return false
  }
}

const isGnuTar = detectTool('tar', ['--version'], out => out.includes('GNU tar'))
const hasPigz = detectTool('pigz', ['--version'])

const hash = async file => {
  const digest = createHash('sha256')
  for await (const chunk of createReadStream(file)) digest.update(chunk)
  return digest.digest('hex')
}

const normalizeCacheSalt = () => {
  const raw = String(process.env.CI_CACHE_SALT || '').trim()
  if (!raw) return ''
  requireValue(/^[a-zA-Z0-9_-]{1,64}$/.test(raw), '无效的 CI_CACHE_SALT')
  return raw
}

const validateIdentity = identity => {
  requireValue(identity.schema_version === 1 && identity.project === 'terax' && identity.component === component, '制品项目或组件不匹配')
  requireValue(/^[a-f0-9]{40}$/.test(identity.commit) && /^[1-9][0-9]*$/.test(identity.ci_build), '制品提交或 CI 编号无效')
  requireValue(typeof identity.ci_job === 'string' && identity.ci_job.length > 0 && !/[\r\n\0]/.test(identity.ci_job), '制品 CI 任务名无效')
  requireValue(identity.checks_passed === true, '制品没有通过 CI 检查')
  const expectedSalt = normalizeCacheSalt()
  if (expectedSalt) {
    requireValue((identity.build_salt || '') === expectedSalt, '制品构建参数盐值与当前配置不匹配')
  }
}

const readInnerIdentity = archive => {
  // pack 时将 ./release_identity.json 放在归档第 1 项; GNU tar --occurrence=1 读完首个成员即停,无需解压扫完整个归档.
  const args = isGnuTar
    ? ['--occurrence=1', '-xOzf', archive, './release_identity.json']
    : ['-xOzf', archive, './release_identity.json']
  return JSON.parse(execFileSync('tar', args, { encoding: 'utf8', maxBuffer: 65536 }))
}

const verify = async (artifacts, job, build, commit) => {
  const manifestFile = path.join(artifacts, 'ci_manifest.json')
  const manifest = JSON.parse(await fs.readFile(manifestFile, 'utf8'))
  validateIdentity(manifest)
  requireValue(manifest.ci_job === job, '制品与对应任务不匹配')
  if (build) requireValue(manifest.ci_build === build, '制品与选定构建编号不匹配')
  if (commit) requireValue(manifest.commit === commit, '制品不属于本次提交')
  requireValue(Array.isArray(manifest.files) && manifest.files.length === 1, '制品文件清单无效')
  const file = manifest.files[0]
  requireValue(file.path === 'release.tar.gz' && Number.isSafeInteger(file.bytes) && file.bytes > 0 && /^[a-f0-9]{64}$/.test(file.sha256), '制品归档信息无效')
  const archive = path.join(artifacts, file.path)
  const [stat, archiveHash, sumsContent, manifestHash] = await Promise.all([
    fs.stat(archive),
    hash(archive),
    fs.readFile(path.join(artifacts, 'SHA256SUMS'), 'utf8'),
    hash(manifestFile),
  ])
  requireValue(stat.size === file.bytes && archiveHash === file.sha256, '制品大小或 SHA256 校验失败')
  requireValue(sumsContent === file.sha256 + '  release.tar.gz\n' + manifestHash + '  ci_manifest.json\n', 'SHA256SUMS 与制品清单不一致')
  const inner = readInnerIdentity(archive)
  for (const key of ['schema_version', 'project', 'component', 'commit', 'ci_job', 'ci_build', 'checks_passed']) requireValue(inner[key] === manifest[key], '归档内 ' + key + ' 与清单不一致')
  requireValue((inner.build_salt || '') === (manifest.build_salt || ''), '归档内 build_salt 与清单不一致')
  return manifest
}

const decompressTarArgs = (modeFlag, archive, extraArgs = []) => (
  isGnuTar && hasPigz
    ? ['--use-compress-program=pigz -d', modeFlag, archive, ...extraArgs]
    : [`${modeFlag.replace('-', '-z')}`, archive, ...extraArgs]
)

const extract = async (artifacts, target) => {
  requireValue(target, '缺少解压目录')
  const archive = path.join(artifacts, 'release.tar.gz')
  // 双通道校验：-tvf 严格校验成员文件类型（仅允许常规文件 - 与目录 d，阻断软硬链接/设备节点/管道）；
  // -tf 逐行校验原始路径（免疫用户名含空格或 BSD/GNU tar 日期列数差异导致的列偏移 Tar-Slip 绕过）
  const verboseArgs = decompressTarArgs('-tvf', archive)
  const verboseListing = execFileSync('tar', verboseArgs, { encoding: 'utf8', maxBuffer: 16 * 1024 * 1024 })
    .split(/\r?\n/)
    .filter(Boolean)
  requireValue(verboseListing.length > 0, '归档为空')
  for (const line of verboseListing) {
    const typeChar = line[0]
    requireValue(typeChar === '-' || typeChar === 'd', `归档包含不允许的特殊文件类型 (${typeChar}): ${line}`)
  }
  const pathArgs = decompressTarArgs('-tf', archive)
  const pathListing = execFileSync('tar', pathArgs, { encoding: 'utf8', maxBuffer: 16 * 1024 * 1024 })
    .split(/\r?\n/)
    .filter(Boolean)
  requireValue(pathListing.length === verboseListing.length, '归档成员数量不一致')
  for (const memberPath of pathListing) {
    const hasControl = [...memberPath].some(ch => ch.charCodeAt(0) <= 0x1f || ch.charCodeAt(0) === 0x7f)
    requireValue(
      !hasControl && !memberPath.startsWith('/') && !memberPath.includes('\\') && !memberPath.split('/').includes('..'),
      `归档包含越界或非法路径: ${memberPath}`
    )
  }
  await fs.mkdir(target, { recursive: false })
  const extractArgs = decompressTarArgs('-xf', archive, ['--no-same-owner', '--no-same-permissions', '-C', target])
  execFileSync('tar', extractArgs, { stdio: 'inherit' })
}

const cachePath = (root, commit) => {
  requireValue(/^[a-f0-9]{40}$/.test(commit), '缓存必须使用完整 Git 提交')
  const salt = normalizeCacheSalt()
  const key = salt ? `${commit}_${salt}` : commit
  return path.resolve(root, component, key)
}

const copyBundle = async (source, target) => {
  await fs.mkdir(target, { recursive: true })
  await Promise.all(artifactNames.map(name => fs.copyFile(path.join(source, name), path.join(target, name))))
}

const pruneVerifiedCache = async (root, keepCommit) => {
  const configured = Number.parseInt(process.env.CI_CACHE_KEEP_COUNT || '', 10)
  const keepCount = Number.isInteger(configured) && configured >= 1 ? configured : DEFAULT_CACHE_KEEP
  const compDir = path.resolve(root, component)
  let entries
  try {
    entries = await fs.readdir(compDir, { withFileTypes: true })
  } catch {
    return
  }
  const commits = []
  for (const entry of entries) {
    if (!entry.isDirectory() || !/^[a-f0-9]{40}(?:_[a-zA-Z0-9_-]{1,64})?$/.test(entry.name)) continue
    const full = path.join(compDir, entry.name)
    try {
      const stat = await fs.stat(full)
      commits.push({ name: entry.name, path: full, mtimeMs: stat.mtimeMs })
    } catch {
      // Ignore entries removed concurrently.
    }
  }
  commits.sort((a, b) => b.mtimeMs - a.mtimeMs)
  let kept = 0
  for (const item of commits) {
    if (item.name === keepCommit) {
      kept++
      continue
    }
    if (kept < keepCount) {
      kept++
      continue
    }
    await fs.rm(item.path, { recursive: true, force: true })
  }
}

requireValue(components.includes(component) && directory, '用法: ci_artifact.mjs <操作> <component> <directory> [job build destination commit]')
if (command === 'trigger') {
  const causes = JSON.parse(directory)
  requireValue(Array.isArray(causes), '构建来源无效')
  console.log(causes.some(cause => cause._class === 'hudson.model.Cause$UserIdCause') ? 'true' : 'false')
} else if (command === 'pack') {
  const buildSalt = normalizeCacheSalt()
  const identity = {
    schema_version: 1, project: 'terax', component,
    commit: execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim(),
    ci_job: process.env.JOB_NAME, ci_build: process.env.BUILD_NUMBER, checks_passed: true,
    ...(buildSalt ? { build_salt: buildSalt } : {}),
  }
  validateIdentity(identity)
  const artifacts = path.resolve('ci_artifacts')
  await fs.mkdir(artifacts, { recursive: true })
  const payloadDir = path.resolve(directory)
  await fs.writeFile(path.join(payloadDir, 'release_identity.json'), JSON.stringify(identity, null, 2) + '\n')
  const topNames = (await fs.readdir(payloadDir)).filter(name => name !== 'release_identity.json').sort()
  const orderedEntries = ['./release_identity.json', ...topNames.map(name => `./${name}`)]
  const archive = path.join(artifacts, 'release.tar.gz')
  if (isGnuTar) {
    const compressor = hasPigz ? 'pigz -1' : 'gzip -1'
    execFileSync('tar', [`--use-compress-program=${compressor}`, '-cf', archive, '-C', payloadDir, ...orderedEntries], { stdio: 'inherit' })
  } else {
    execFileSync('tar', ['-czf', archive, '-C', payloadDir, ...orderedEntries], { stdio: 'inherit', env: { ...process.env, GZIP: '-1' } })
  }
  const [stat, archiveHash] = await Promise.all([fs.stat(archive), hash(archive)])
  const manifest = { ...identity, files: [{ path: 'release.tar.gz', bytes: stat.size, sha256: archiveHash }] }
  const manifestFile = path.join(artifacts, 'ci_manifest.json')
  await fs.writeFile(manifestFile, JSON.stringify(manifest, null, 2) + '\n')
  await fs.writeFile(path.join(artifacts, 'SHA256SUMS'), manifest.files[0].sha256 + '  release.tar.gz\n' + await hash(manifestFile) + '  ci_manifest.json\n')
  console.log('制品已封存: ' + component + ' ' + identity.commit + ' | ' + identity.ci_job + ' #' + identity.ci_build)
} else if (command === 'cache-hit') {
  try {
    const manifest = await verify(cachePath(directory, expectedBuild), expectedJob, undefined, expectedBuild)
    console.log(manifest.ci_build)
  } catch (error) {
    console.error('本次提交缓存未命中: ' + error.message)
    process.exitCode = 1
  }
} else if (command === 'cache-save') {
  const manifest = await verify(path.resolve(directory), expectedJob, expectedBuild, expectedCommit)
  const target = cachePath(destination, expectedCommit)
  await fs.mkdir(path.dirname(target), { recursive: true })
  let existing
  try { existing = await verify(target, expectedJob, undefined, expectedCommit) } catch { /* 缺失或损坏的缓存由本次完整制品替换. */ }
  if (!existing) {
    const temporary = target + '.next_' + randomUUID()
    try {
      await copyBundle(path.resolve(directory), temporary)
      await verify(temporary, expectedJob, manifest.ci_build, expectedCommit)
      await fs.rm(target, { recursive: true, force: true })
      await fs.rename(temporary, target)
    } finally {
      await fs.rm(temporary, { recursive: true, force: true })
    }
  }
  const keepKey = normalizeCacheSalt() ? `${expectedCommit}_${normalizeCacheSalt()}` : expectedCommit
  await pruneVerifiedCache(destination, keepKey)
  console.log('已保存本次提交的完整验证制品: ' + expectedCommit)
} else if (command === 'cache-restore') {
  const cached = cachePath(directory, expectedBuild)
  const manifest = await verify(cached, expectedJob, undefined, expectedBuild)
  const outDir = path.resolve('ci_artifacts')
  await fs.rm(outDir, { recursive: true, force: true })
  await copyBundle(cached, outDir)
  await verify(outDir, expectedJob, manifest.ci_build, expectedBuild)
  console.log(manifest.ci_build)
} else if (command === 'cache-load') {
  const cached = cachePath(directory, expectedBuild)
  const manifest = await verify(cached, expectedJob, undefined, expectedBuild)
  const outDir = path.resolve('ci_artifacts')
  await fs.rm(outDir, { recursive: true, force: true })
  await copyBundle(cached, outDir)
  await verify(outDir, expectedJob, manifest.ci_build, expectedBuild)
  await extract(outDir, destination)
  console.log(manifest.ci_build)
} else if (command === 'stage-direct') {
  // 安全门禁：禁止跳过 SHA-256 校验与 Tar-Slip 检查直接复用未逐文件哈希的 .agent_tmp/ci_payload 目录
  const artifacts = path.resolve(directory)
  const manifest = await verify(artifacts, expectedJob, expectedBuild, expectedCommit)
  requireValue(destination, '缺少暂存输出目录')
  await fs.rm(destination, { recursive: true, force: true })
  await extract(artifacts, destination)
  console.log('制品已校验并安全解压至发布输入目录: ' + component + ' ' + manifest.commit)
} else {
  requireValue(['candidate', 'verify', 'extract'].includes(command), '不支持的制品操作')
  const artifacts = path.resolve(directory)
  const manifest = await verify(artifacts, expectedJob, command === 'candidate' ? undefined : expectedBuild, command === 'candidate' ? expectedBuild : expectedCommit)
  if (command === 'extract') await extract(artifacts, destination)
  console.log(command === 'candidate' ? manifest.ci_build : '制品校验通过: ' + component + ' ' + manifest.commit + ' | ' + manifest.ci_job + ' #' + manifest.ci_build)
}
