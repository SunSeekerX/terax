import { createHash } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const PROJECTS = new Set(['terax_admin_ui', 'terax_go'])
const MODES = new Set(['build-meta', 'deploy-target'])

const hasControlChars = value => /[\r\n\0\x00-\x1f\x7f]/.test(value)

export const validateMobileReleaseBase = raw => {
  const value = String(raw || '').trim()
  if (!value) return ''
  if (hasControlChars(value)) {
    throw new Error(`非法的 mobile_release_base_url（包含控制字符）: ${value}`)
  }
  if (value.startsWith('https://')) {
    if (!/^https:\/\/[A-Za-z0-9._:/-]+$/.test(value)) {
      throw new Error(`非法的 mobile_release_base_url（仅允许 https:// 或站内 / 路径）: ${value}`)
    }
    let parsed
    try {
      parsed = new URL(value)
    } catch {
      throw new Error(`非法的 mobile_release_base_url（无效 URL）: ${value}`)
    }
    if (parsed.protocol !== 'https:' || !parsed.hostname || parsed.username || parsed.password) {
      throw new Error(`非法的 mobile_release_base_url（仅允许无凭据 https:// 地址）: ${value}`)
    }
    if (value.slice('https://'.length).split('/').includes('..')) {
      throw new Error(`非法的 mobile_release_base_url（禁止路径穿越）: ${value}`)
    }
    return value
  }
  if (value.startsWith('/') && !value.startsWith('//') && /^\/[A-Za-z0-9._/-]+$/.test(value)) {
    if (value.split('/').includes('..')) {
      throw new Error(`非法的 mobile_release_base_url（禁止路径穿越）: ${value}`)
    }
    return value
  }
  throw new Error(`非法的 mobile_release_base_url（仅允许 https:// 或站内 / 路径）: ${value}`)
}

export const computeAdminUiCacheSalt = mobileBase =>
  createHash('sha256').update(`mobile_base=${mobileBase}`).digest('hex').slice(0, 16)

const isValidDeployPath = value => {
  if (!value || !value.startsWith('/') || hasControlChars(value)) return false
  const parts = value.split('/').filter(Boolean)
  if (parts.length === 0) return false
  return parts.every(part => part !== '..' && part !== '.' && !part.startsWith('-') && /^[A-Za-z0-9._@ +-]+$/.test(part))
}

export const resolveBuildMeta = (cfg, project) => {
  if (!PROJECTS.has(project)) {
    throw new Error(`不支持的项目: ${project}`)
  }
  const proj = (cfg && typeof cfg.projects === 'object' && cfg.projects[project]) || {}
  if (project === 'terax_admin_ui') {
    const mobileReleaseBase = validateMobileReleaseBase(proj.mobile_release_base_url)
    return {
      mobileReleaseBase,
      cacheSalt: computeAdminUiCacheSalt(mobileReleaseBase),
    }
  }
  return {}
}

export const resolveDeployTarget = (cfg, project) => {
  if (!PROJECTS.has(project)) {
    throw new Error(`不支持的项目: ${project}`)
  }
  const proj = cfg && typeof cfg.projects === 'object' ? cfg.projects[project] : null
  if (!proj || typeof proj !== 'object') {
    throw new Error(`deploy_targets_json 缺少项目配置: ${project}`)
  }
  const srv = cfg && typeof cfg.servers === 'object' ? cfg.servers[proj.server] : null
  if (!srv || typeof srv !== 'object') {
    throw new Error(`deploy_targets_json 缺少服务器配置: ${String(proj.server || '')}`)
  }

  const host = String(srv.host || '').trim()
  const port = String(srv.port ?? '').trim()
  const dir = String(proj.deploy_dir || (project === 'terax_go' ? '/data/terax/go' : '')).trim()
  const sharedDir = project === 'terax_go'
    ? String(proj.shared_dir || '/data/terax/shared').trim()
    : ''
  const credId = String(srv.cred_id || '').trim()
  const knownHostsCredId = String(srv.known_hosts_cred_id || '').trim()

  const missing = []
  if (!/^[A-Za-z0-9._:-]+$/.test(host) || host.startsWith('-')) missing.push(`valid host (projects.${project})`)
  if (!/^[1-9][0-9]{0,4}$/.test(port) || Number(port) > 65535) missing.push('valid port')
  if (!isValidDeployPath(dir)) missing.push('valid deploy_dir')
  if (project === 'terax_go' && !isValidDeployPath(sharedDir)) missing.push('valid shared_dir')
  if (!credId || hasControlChars(credId) || /\s/.test(credId)) missing.push('cred_id')
  if (!knownHostsCredId || hasControlChars(knownHostsCredId) || /\s/.test(knownHostsCredId)) {
    missing.push('known_hosts_cred_id (Secret File)')
  }
  if (missing.length > 0) {
    throw new Error(`TeraX (${project}) 生产部署目标配置不完整或非法，缺少: ${missing.join(', ')}`)
  }

  const result = { host, port, dir, credId, knownHostsCredId }
  if (project === 'terax_go') result.sharedDir = sharedDir
  return result
}

export const formatKeyValue = record => {
  const lines = []
  for (const [key, raw] of Object.entries(record)) {
    if (!/^[A-Za-z0-9_]+$/.test(key)) throw new Error(`非法的输出键名: ${key}`)
    const value = String(raw ?? '')
    if (/[\r\n\0]/.test(value)) throw new Error(`输出字段 ${key} 包含非法换行或空字符`)
    lines.push(`${key}=${value}`)
  }
  return `${lines.join('\n')}\n`
}

const main = () => {
  const args = process.argv.slice(2)
  let filePath = process.env.DEPLOY_TARGETS_FILE || ''
  const positional = []
  for (let i = 0; i < args.length; i++) {
    if (args[i] === '--file') {
      filePath = args[++i] || ''
    } else {
      positional.push(args[i])
    }
  }
  const [project, mode = 'deploy-target'] = positional
  if (!PROJECTS.has(project) || !MODES.has(mode)) {
    throw new Error('用法: ci_deploy_target.mjs <terax_admin_ui|terax_go> [build-meta|deploy-target] [--file <path>]')
  }
  if (!filePath) {
    throw new Error('缺少 DEPLOY_TARGETS_FILE 环境变量或 --file 参数')
  }
  const cfg = JSON.parse(fs.readFileSync(filePath, 'utf8'))
  const record = mode === 'build-meta' ? resolveBuildMeta(cfg, project) : resolveDeployTarget(cfg, project)
  process.stdout.write(formatKeyValue(record))
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main()
}
