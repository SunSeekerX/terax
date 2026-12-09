// TeraX 本地开发环境编排入口：
//   node server_data/dev_tools/dev_env.mjs rebuild
// 清卷重建 MySQL + Redis + ClickHouse → 等待健康 → 执行内嵌 SQL 迁移与全量硬件初始化 → 重建唯一最新离线快照
import { spawnSync } from 'node:child_process'
import { createRequire } from 'node:module'
import fs from 'node:fs/promises'
import path from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

const require = createRequire(import.meta.url)
const { assertDevelopmentStopped } = require('./assert_development_stopped.cjs')

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '../..')
const COMPOSE = path.join(HERE, 'dev_env.compose.yml')
const SERVER_GO = path.join(ROOT, 'server_go')
const SNAPSHOT_DIR = path.join(ROOT, 'server_data/shared/snapshots')

const tty = !Object.hasOwn(process.env, 'NO_COLOR') && process.env.FORCE_COLOR !== '0' && (process.stdout.isTTY || Boolean(process.env.FORCE_COLOR))
const paint = (code, s) => (tty ? `\x1b[${code}m${s}\x1b[0m` : s)
const cyan = (s) => paint('36', s)
const green = (s) => paint('32', s)
const yellow = (s) => paint('33', s)
const red = (s) => paint('31', s)

function beijingNow() {
  const parts = new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).formatToParts(new Date())
  const get = (t) => parts.find((p) => p.type === t)?.value || '00'
  return `${get('year')}-${get('month')}-${get('day')} ${get('hour')}:${get('minute')}:${get('second')} 北京时间`
}

function run(cmd, args, opts = {}) {
  const res = spawnSync(cmd, args, {
    cwd: opts.cwd || ROOT,
    stdio: opts.capture ? ['ignore', 'pipe', 'pipe'] : 'inherit',
    encoding: opts.capture ? 'utf8' : undefined,
    windowsHide: true,
    env: { ...process.env, COMPOSE_COMPATIBILITY: 'true', ...(opts.env || {}) },
    timeout: opts.timeout || 300000,
  })
  if (res.error) throw res.error
  if (res.status !== 0) {
    const detail = opts.capture ? `\n${res.stderr || res.stdout || ''}` : ''
    throw new Error(`命令失败 (${res.status}): ${cmd} ${args.join(' ')}${detail}`)
  }
  return res.stdout || ''
}

async function waitService(name, checkFn, maxSec = 90) {
  const deadline = Date.now() + maxSec * 1000
  while (Date.now() < deadline) {
    try {
      if (await checkFn()) return
    } catch {}
    await delay(1000)
  }
  throw new Error(`等待 ${name} 就绪超时 (${maxSec}s)`)
}

async function waitAllReady() {
  const mysqlPwd = process.env.DEV_MYSQL_ROOT_PASSWORD || 'root'
  const redisPwd = process.env.DEV_REDIS_PASSWORD || 'terax_dev_redis'
  await waitService('MySQL (33406)', () => {
    const r = spawnSync('docker', ['exec', '-e', `MYSQL_PWD=${mysqlPwd}`, 'terax_dev_mysql_1', 'mysqladmin', 'ping', '-h', '127.0.0.1', '-uroot', '--silent'], {
      stdio: 'ignore', windowsHide: true, timeout: 5000,
    })
    return r.status === 0
  }, 90)
  await waitService('Redis (26479)', () => {
    const r = spawnSync('docker', ['exec', '-e', `REDISCLI_AUTH=${redisPwd}`, 'terax_dev_redis_1', 'redis-cli', 'ping'], {
      stdio: ['ignore', 'pipe', 'ignore'], encoding: 'utf8', windowsHide: true, timeout: 5000,
    })
    return r.status === 0 && (r.stdout || '').trim() === 'PONG'
  }, 30)
  await waitService('ClickHouse (18223)', async () => {
    const res = await fetch('http://127.0.0.1:18223/ping')
    return res.ok && (await res.text()).trim() === 'Ok.'
  }, 60)
}

async function cleanOldSnapshots() {
  await fs.mkdir(SNAPSHOT_DIR, { recursive: true })
  const entries = await fs.readdir(SNAPSHOT_DIR)
  let removed = 0
  for (const name of entries) {
    if (name.endsWith('.json.zst')) {
      await fs.rm(path.join(SNAPSHOT_DIR, name), { force: true })
      removed++
    }
  }
  return removed
}

async function rebuild() {
  const started = Date.now()
  console.log(cyan(`\n========== TeraX 本地开发环境一键重建 (${beijingNow()}) ==========`))

  console.log(cyan('\n[1/5] 检查本机开发后端端口空闲状态...'))
  await assertDevelopmentStopped([9811], 'Go 后端 (9811)')
  console.log(green('  端口 9811 空闲，可安全重建本地库'))

  console.log(cyan('\n[2/5] 销毁旧容器与数据卷并启动全新三件套 (MySQL 33406 / Redis 26479 / ClickHouse 18223)...'))
  run('docker', ['compose', '-f', COMPOSE, 'down', '-v', '--remove-orphans'])
  run('docker', ['compose', '-f', COMPOSE, 'up', '-d', 'mysql', 'redis', 'clickhouse'])

  console.log(cyan('\n[3/5] 等待 MySQL / Redis / ClickHouse 全部就绪...'))
  await waitAllReady()
  console.log(green('  三件套健康检查全部通过'))

  console.log(cyan('\n[4/5] 执行内嵌 SQL 迁移与全品类硬件初始种子包（系统底座、硬件表结构+规模索引、全量硬件/跑分/AI/游戏/SN 与 ClickHouse 基线）...'))
  run('go', ['run', './cmd/dbmigrate', '-env', 'development', '-target', 'all'], { cwd: SERVER_GO })

  console.log(cyan('\n[5/5] 清理历史旧快照并构建最新移动端离线快照...'))
  const removed = await cleanOldSnapshots()
  if (removed > 0) console.log(yellow(`  已清理旧快照 ${removed} 份`))
  run('go', ['run', './cmd/hw_snapshot', '-env', 'development', '-out', '../server_data/shared/snapshots'], { cwd: SERVER_GO })

  const mysqlPwd = process.env.DEV_MYSQL_ROOT_PASSWORD || 'root'
  const counts = run('docker', [
    'exec', '-e', `MYSQL_PWD=${mysqlPwd}`, 'terax_dev_mysql_1', 'mysql', '-uroot', '-N', '-B', 'terax_dev',
    '-e',
    "SELECT CONCAT('chips=',(SELECT COUNT(*) FROM terax_chip),' products=',(SELECT COUNT(*) FROM terax_product),' variants=',(SELECT COUNT(*) FROM terax_variant),' benchmarks=',(SELECT COUNT(*) FROM terax_benchmark),' ai_models=',(SELECT COUNT(*) FROM terax_ai_model),' games=',(SELECT COUNT(*) FROM terax_game_profile),' sn_rules=',(SELECT COUNT(*) FROM terax_sn_rule),' admin_users=',(SELECT COUNT(*) FROM sys_user));",
  ], { capture: true }).trim()

  const sec = ((Date.now() - started) / 1000).toFixed(1)
  console.log(green(`\n========== TeraX 本地开发环境重建完成 | 耗时 ${sec}s (${beijingNow()}) ==========`))
  console.log(`  MySQL 入库核验: ${counts}`)
  console.log('  提示: 首次启动 Go 后端时将自动初始化 admin 账号（可通过 BOOTSTRAP_ADMIN_PASSWORD 指定或查看 logs/bootstrap_admin_once.txt）')
  console.log('  下一步: pnpm dev:go 启动后端 (9811) | pnpm dev:web 启动前端 (5188)\n')
}

const action = process.argv[2] || 'rebuild'
if (action === 'rebuild') {
  rebuild().catch((err) => {
    console.error(red(`\n[TeraX rebuild 失败] ${err.message}`))
    process.exit(1)
  })
} else {
  console.error(red(`不支持的操作: ${action}（当前仅支持 rebuild）`))
  process.exit(2)
}
