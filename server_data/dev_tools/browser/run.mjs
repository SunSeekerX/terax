import { spawn } from 'node:child_process'
import { existsSync, writeFileSync } from 'node:fs'
import { mkdir, mkdtemp, readFile, realpath, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const usage = 'node run.mjs [--cwd <project>] [--timeout-ms 300000] [--verbose] -- <script.mjs> [arguments...]'
const main = async () => {
  if (process.platform !== 'win32') throw new Error('Use Windows Node to run browser automation. ' + usage)
  const { values, positionals } = parseArgs({
    options: { cwd: { type: 'string' }, 'timeout-ms': { type: 'string', default: '300000' }, verbose: { type: 'boolean' }, help: { type: 'boolean' } },
    allowPositionals: true,
  })
  if (values.help) { console.log(usage); return }
  if (!positionals.length) throw new Error(usage)
  const timeoutMs = Number(values['timeout-ms'])
  if (!Number.isSafeInteger(timeoutMs) || timeoutMs < 100 || timeoutMs > 3600000) throw new Error('--timeout-ms must be an integer between 100 and 3600000')
  const cwd = await realpath(path.resolve(values.cwd ?? process.cwd()))
  const script = await realpath(path.resolve(cwd, positionals[0]))
  if (!/\.(?:[cm]?js|ts)$/.test(script)) throw new Error('The managed entry must be a Node script')
  let root = cwd
  while (!existsSync(path.join(root, 'AGENTS.md')) && !existsSync(path.join(root, '.git'))) {
    const parent = path.dirname(root)
    if (parent === root) throw new Error('Run from a project with AGENTS.md or .git, or provide --cwd')
    root = parent
  }
  const now = new Date().toISOString()
  const artifactsRoot = path.join(root, '.agent_tmp')
  await mkdir(artifactsRoot, { recursive: true })
  const directory = await mkdtemp(path.join(artifactsRoot, now.slice(0, 10).replaceAll('-', '') + '_browser_run_'))
  const statePath = path.join(directory, 'state.json')
  const cancelPath = path.join(directory, 'cancel')
  const config = { executable: process.execPath, arguments: [script, ...positionals.slice(1)], cwd, timeoutMs, ownerPid: process.pid, directory, statePath, cancelPath }
  const configPath = path.join(directory, 'run.json')
  const describe = status => '# Browser automation\n\n日期: ' + now + '\n\n用途: Windows Job Object 托管本次 Node 脚本及浏览器进程树。\n\n复用: Windows Node 运行 ' + fileURLToPath(import.meta.url) + ' --cwd ' + JSON.stringify(cwd) + ' -- ' + config.arguments.map(item => JSON.stringify(item)).join(' ') + '\n\n验证结果: ' + status + '\n\n日志: run.log 为脚本完整输出, host.log 为托管错误, state.json 为进程回收结果。未执行真实上游或生产验证。\n'
  await writeFile(configPath, JSON.stringify(config, null, 2))
  await writeFile(path.join(directory, 'README.md'), describe('运行中'))
  console.log('[browser] Windows ' + process.version + ', script=' + path.basename(script) + ', timeout=' + timeoutMs + 'ms')
  console.log('[browser] artifacts=' + directory)
  const started = Date.now()
  const host = spawn('powershell.exe', ['-NoLogo', '-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', path.join(path.dirname(fileURLToPath(import.meta.url)), 'windows_job.ps1'), '-ConfigPath', configPath], { cwd, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] })
  let hostOutput = ''
  const capture = chunk => {
    hostOutput = (hostOutput + chunk.toString()).slice(-65536)
    if (values.verbose) process.stdout.write(chunk)
  }
  host.stdout.on('data', capture)
  host.stderr.on('data', capture)
  const cancel = () => writeFileSync(cancelPath, 'cancel')
  process.on('SIGINT', cancel)
  process.on('SIGTERM', cancel)
  let code
  try {
    code = await new Promise((resolve, reject) => { host.once('error', reject); host.once('close', resolve) })
  } finally {
    process.off('SIGINT', cancel)
    process.off('SIGTERM', cancel)
    await writeFile(path.join(directory, 'host.log'), hostOutput)
  }
  let state
  try { state = JSON.parse(await readFile(statePath, 'utf8')) } catch (error) {
    throw new Error('No cleanup result from Windows supervisor; inspect ' + directory, { cause: error })
  }
  const verified = state.activeProcesses === 0 && state.reason !== 'running'
  const passed = code === 0 && state.exitCode === 0 && verified
  const status = 'reason=' + state.reason + ', exit=' + state.exitCode + ', activeProcesses=' + state.activeProcesses + ', elapsed=' + (Date.now() - started) + 'ms'
  await writeFile(path.join(directory, 'README.md'), describe(status))
  console.log('[browser] ' + (passed ? 'PASS ' : 'FAIL ') + status)
  if (values.verbose || !passed) {
    const log = await readFile(path.join(directory, 'run.log'), 'utf8')
    process.stdout.write(values.verbose ? log : log.split(/\r?\n/).slice(-14).join('\n'))
    if (hostOutput && !values.verbose) process.stderr.write(hostOutput)
  }
  if (!verified) throw new Error('Process cleanup was not verified; inspect ' + statePath)
  process.exitCode = passed ? 0 : (Number.isInteger(code) && code > 0 ? code : 1)
}

main().catch(error => { console.error(error); process.exitCode = 1 })
