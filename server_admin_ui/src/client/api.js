const BASE = '/api/terax'

const READ_CACHE = new Map()
const READ_CACHE_TTL_MS = 60_000
const READ_CACHE_MAX = 80

function cacheGet(key) {
  const ent = READ_CACHE.get(key)
  if (!ent) return null
  if (Date.now() > ent.expiresAt) {
    READ_CACHE.delete(key)
    return null
  }
  // LRU 触活
  READ_CACHE.delete(key)
  READ_CACHE.set(key, ent)
  return ent.data
}

function cacheSet(key, data, ttlMs = READ_CACHE_TTL_MS) {
  if (READ_CACHE.size >= READ_CACHE_MAX) {
    const oldestKey = READ_CACHE.keys().next().value
    if (oldestKey !== undefined) READ_CACHE.delete(oldestKey)
  }
  READ_CACHE.set(key, { data, expiresAt: Date.now() + ttlMs })
}

export function clearCatalogClientCache() {
  READ_CACHE.clear()
}

async function call(path, options = {}) {
  const resp = await fetch(`${BASE}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  })
  const json = await resp.json()
  if (json.code && json.code !== 200) {
    throw new Error(json.msg || '请求失败')
  }
  return json.data
}

async function callCached(path, { signal, bypassCache = false, ttlMs = READ_CACHE_TTL_MS } = {}) {
  if (!bypassCache) {
    const hit = cacheGet(path)
    if (hit !== null) return hit
  }
  const data = await call(path, signal ? { signal } : {})
  cacheSet(path, data, ttlMs)
  return data
}

export const getStats = () => call('/stats')
export const getCategories = () => call('/categories')
export const listItems = (params = {}, opts = {}) => {
  const qs = new URLSearchParams(Object.entries(params).filter(([, v]) => v !== '' && v !== null && v !== undefined && v !== false))
  return callCached(`/items?${qs.toString()}`, opts)
}
export const getFacets = (params = {}, opts = {}) => {
  const qs = new URLSearchParams(Object.entries(params).filter(([, v]) => v !== '' && v !== null && v !== undefined && v !== false))
  return callCached(`/facets?${qs.toString()}`, opts)
}
export const getLeaderboard = (category, metric, opts = {}) =>
  callCached(`/leaderboard?category=${encodeURIComponent(category)}&metric=${encodeURIComponent(metric)}`, opts)
export const compareItems = (slugs) => call('/compare', { method: 'POST', body: JSON.stringify({ slugs }) })
export const listAIModels = (taskType = '') => call(`/ai/models?taskType=${encodeURIComponent(taskType)}`)
export const estimateLLM = (payload) => call('/ai/llm/estimate', { method: 'POST', body: JSON.stringify(payload) })
export const estimateMedia = (payload) => call('/ai/media/estimate', { method: 'POST', body: JSON.stringify(payload) })
export const listGames = () => call('/gaming/games')
export const estimateGaming = (payload) => call('/gaming/estimate', { method: 'POST', body: JSON.stringify(payload) })
export const checkVideoCodecs = (payload) => call('/video/codecs', { method: 'POST', body: JSON.stringify(payload) })
export const checkPCBuild = (parts) => call('/pc-builder/check', { method: 'POST', body: JSON.stringify({ parts }) })
export const listSNRules = () => call('/verify/sn-rules')
export const decodeSN = (brand, serialNumber) => call('/verify/sn-decode', { method: 'POST', body: JSON.stringify({ brand, serialNumber }) })
