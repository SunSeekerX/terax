// 后端注册表 - TeraX Go 单后端接入配置
// 生产环境强制同源 /api，禁止 localStorage 覆盖为跨源自定义 URL（防 XSS/存储篡改劫持管理端流量）
import { ref } from 'vue'

import { env } from '@/shared/libs/env.js'
import { formatLatency as formatLatencyShared } from '@/shared/libs/format_latency.js'
import { storage, SysKeys } from '@/shared/libs/storage/index.js'

export const BACKEND_OPTIONS = [
  {
    id: 'go',
    label: 'TeraX Go',
    devPath: '/api',
    prodPath: '/api',
    wsPath: '/ws',
    color: '#00ADD8',
  },
]

export const isProd = env.appEnv === 'production'

const sanitizeDevCustomUrl = (raw) => {
  if (isProd) return ''
  const trimmed = String(raw || '').trim().replace(/\/+$/, '')
  if (!trimmed) return ''
  if (trimmed.startsWith('/') && !trimmed.startsWith('//')) return trimmed
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') return parsed.href.replace(/\/+$/, '')
  } catch {
    return ''
  }
  return ''
}

// ========== admin 端 ==========

export const backendId = ref('go')
export const customUrl = ref(isProd ? '' : sanitizeDevCustomUrl(storage.get(SysKeys.backendCustomUrl, '')))

export const setBackendId = (id) => {
  const valid = BACKEND_OPTIONS.some((b) => b.id === id) ? id : 'go'
  backendId.value = valid
  storage.set(SysKeys.backendChoice, valid)
}

export const setCustomUrl = (url) => {
  if (isProd) {
    customUrl.value = ''
    storage.remove(SysKeys.backendCustomUrl)
    return
  }
  customUrl.value = sanitizeDevCustomUrl(url)
  if (customUrl.value) {
    storage.set(SysKeys.backendCustomUrl, customUrl.value)
  } else {
    storage.remove(SysKeys.backendCustomUrl)
  }
}

export const getBaseApi = () => {
  if (!isProd && customUrl.value) return customUrl.value
  const backend = BACKEND_OPTIONS.find((b) => b.id === backendId.value) || BACKEND_OPTIONS[0]
  return isProd ? backend.prodPath : backend.devPath
}

// ========== client 端 ==========

export const clientBackendId = ref('go')
export const clientCustomUrl = ref(isProd ? '' : sanitizeDevCustomUrl(storage.get(SysKeys.clientBackendCustomUrl, '')))

export const setClientBackendId = (id) => {
  const valid = BACKEND_OPTIONS.some((b) => b.id === id) ? id : 'go'
  clientBackendId.value = valid
  storage.set(SysKeys.clientBackendChoice, valid)
}

export const setClientCustomUrl = (url) => {
  if (isProd) {
    clientCustomUrl.value = ''
    storage.remove(SysKeys.clientBackendCustomUrl)
    return
  }
  clientCustomUrl.value = sanitizeDevCustomUrl(url)
  if (clientCustomUrl.value) {
    storage.set(SysKeys.clientBackendCustomUrl, clientCustomUrl.value)
  } else {
    storage.remove(SysKeys.clientBackendCustomUrl)
  }
}

export const canClientFallbackToMain = () => {
  if (isProd || !clientCustomUrl.value) return true
  try {
    return new URL(clientCustomUrl.value, location.origin).origin === location.origin
  } catch {
    return false
  }
}

export const getClientBaseApi = () => {
  if (!isProd && clientCustomUrl.value) return clientCustomUrl.value
  const backend = BACKEND_OPTIONS.find((b) => b.id === clientBackendId.value) || BACKEND_OPTIONS[0]
  return isProd ? backend.prodPath : backend.devPath
}

// ========== WebSocket ==========

export const getWsPath = () => {
  const backend = BACKEND_OPTIONS.find((b) => b.id === backendId.value) || BACKEND_OPTIONS[0]
  return backend.wsPath
}

export const getWsOrigin = () => {
  if (isProd || !customUrl.value) return null
  try {
    const url = new URL(customUrl.value)
    const wsProtocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
    return `${wsProtocol}//${url.host}`
  } catch {
    return null
  }
}

// ========== 后端延迟测速 ==========

export const latencyMap = ref({})
const PING_INTERVAL = 30_000
const PING_TIMEOUT = 5_000
const MAX_PING_INTERVAL = 300_000
const pingSchedule = new Map()

const pingOne = async (baseUrl) => {
  const url = `${baseUrl}/check-captcha-required`
  const start = performance.now()
  try {
    const res = await fetch(url, {
      method: 'GET',
      mode: 'cors',
      cache: 'no-store',
      signal: AbortSignal.timeout(PING_TIMEOUT),
    })
    if (!res.ok) return -1
    return Math.round(performance.now() - start)
  } catch {
    return -1
  }
}

const getPingUrl = (backend) => (isProd ? backend.prodPath : backend.devPath)

let pendingRefresh = null
export const refreshLatency = (automatic = false) => {
  if (pendingRefresh) return pendingRefresh
  pendingRefresh = (async () => {
    const results = { ...latencyMap.value }
    const probe = async (id, url) => {
      const previous = pingSchedule.get(url)
      if (automatic === true && previous && Date.now() < previous.next) return
      const ms = await pingOne(url)
      const failures = ms < 0 ? Math.min((previous?.failures ?? 0) + 1, 4) : 0
      pingSchedule.set(url, { failures, next: Date.now() + Math.min(PING_INTERVAL * 2 ** failures, MAX_PING_INTERVAL) })
      if (pingSchedule.size > 16) pingSchedule.delete(pingSchedule.keys().next().value)
      results[id] = ms
    }
    const tasks = BACKEND_OPTIONS.map(async (backend) => {
      await probe(backend.id, getPingUrl(backend))
    })
    if (!isProd && customUrl.value) {
      tasks.push(
        probe('custom', customUrl.value).then(() => {
          if (clientCustomUrl.value === customUrl.value) results['clientCustom'] = results['custom']
        }),
      )
    }
    if (!isProd && clientCustomUrl.value && clientCustomUrl.value !== customUrl.value) {
      tasks.push(probe('clientCustom', clientCustomUrl.value))
    }
    await Promise.all(tasks)
    latencyMap.value = results
  })().finally(() => {
    pendingRefresh = null
  })
  return pendingRefresh
}

export const refreshLatencyFresh = async () => {
  if (pendingRefresh) await pendingRefresh.catch(() => {})
  return refreshLatency()
}

export const formatLatency = (ms) => formatLatencyShared(ms, 'probe')

export const latencyColor = (ms) => {
  if (ms === undefined || ms === -1) return '#909399'
  if (ms < 100) return '#67C23A'
  if (ms < 300) return '#E6A23C'
  return '#F56C6C'
}

let pingTimer = null
let pingRefCount = 0
const onPingVisibility = () => {
  if (pingTimer) clearInterval(pingTimer)
  pingTimer = null
  if (!pingRefCount || document.hidden) return
  refreshLatencyFresh()
  pingTimer = setInterval(() => refreshLatency(true), PING_INTERVAL)
}
export const startPingLoop = () => {
  pingRefCount++
  if (pingRefCount !== 1) return
  document.addEventListener('visibilitychange', onPingVisibility)
  onPingVisibility()
}

export const stopPingLoop = () => {
  pingRefCount = Math.max(0, pingRefCount - 1)
  if (pingRefCount > 0) return
  document.removeEventListener('visibilitychange', onPingVisibility)
  if (pingTimer) clearInterval(pingTimer)
  pingTimer = null
}
