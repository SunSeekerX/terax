const METRICS = new Set(['LCP', 'INP', 'CLS', 'FCP', 'TTFB', 'route_ready', 'action', 'http', 'longtask', 'loaf', 'dom_nodes', 'vue_components'])
const THRESHOLDS = { LCP: 2500, INP: 200, CLS: 0.1, FCP: 1800, TTFB: 800, route_ready: 2000, action: 1000, http: 2000, longtask: 50, loaf: 50 }
const MAX_QUEUE = 200
const MAX_QUEUE_BYTES = 256 * 1024
const MAX_BATCH_BYTES = 48 * 1024
const MAX_EVENT_AGE = 30 * 60 * 1000
const MAX_HTTP_DURATION_MS = 300000
const encoder = new TextEncoder()
const decoder = new TextDecoder()
const text = (value, length) => {
  const string = String(value ?? '').replace(/[\u0000-\u001f\u007f]/g, '').slice(0, length)
  const encoded = encoder.encode(string)
  if (encoded.length <= length) return string
  let end = length
  while (end > 0 && (encoded[end] & 0xc0) === 0x80) end--
  return decoder.decode(encoded.subarray(0, end))
}
const bytes = value => encoder.encode(JSON.stringify(value)).length
const identifier = value => typeof value === 'string' && /^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$/.test(value)
const finite = value => typeof value === 'number' && Number.isFinite(value) && value >= 0
const boundedInteger = (value, maximum) => finite(value) ? Math.min(maximum, Math.trunc(value)) : 0
const actionName = value => {
  const name = String(value ?? '').replace(/[^A-Za-z0-9_.:-]/g, '_').slice(0, 128)
  if (!name) return ''
  return identifier(name) ? name : `action_${name}`.slice(0, 128)
}

// Templates are preferred. The fallback removes common growing identifiers, tokens, emails, IPs and never retains query/hash.
export const normalizeRoute = (value = '/') => {
  let path = String(value)
  try { path = new URL(path, 'https://telemetry.invalid').pathname } catch { path = path.split(/[?#]/)[0] }
  return text(path.replace(/\/[^/]+/g, segment => {
    const part = segment.slice(1)
    if (
      /^\d+$/.test(part) ||
      /^[a-f0-9]{16,}$/i.test(part) ||
      /^[a-f0-9]{8}-[a-f0-9-]{27,}$/i.test(part) ||
      /^eyJ[A-Za-z0-9_-]{8,}\./.test(part) ||
      part.includes('@') ||
      /^(?:\d{1,3}\.){3}\d{1,3}$/.test(part) ||
      (/^[A-Za-z0-9_-]{24,}$/.test(part) && /[A-Za-z]/.test(part) && /\d/.test(part))
    ) return '/:id'
    return segment
  }), 256)
}

export const stableSample = (sessionId, rate) => {
  if (rate >= 1) return true
  if (rate <= 0) return false
  let hash = 2166136261
  for (let index = 0; index < sessionId.length; index++) hash = Math.imul(hash ^ sessionId.charCodeAt(index), 16777619)
  return (hash >>> 0) / 4294967296 < rate
}

const flatNumbers = value => Object.fromEntries(Object.entries(value ?? {}).slice(0, 12)
  .filter(([key, item]) => /^[a-zA-Z][a-zA-Z0-9_]{0,47}$/.test(key) && finite(item)).map(([key, item]) => [key, Math.min(item, 86400000)]))
const scriptPath = value => {
  try { return text(new URL(value, 'https://telemetry.invalid').pathname, 256) }
  catch { return '' }
}
const ATTRIBUTION_KEYS = new Set(['phase', 'method', 'path', 'script', 'charPosition', 'function', 'invoker', 'interactionType', 'rating', 'reason', 'component', 'renderKey', 'navigationType', 'visibility', 'truncated'])
const sanitizeInvoker = value => {
  const raw = String(value ?? '').trim()
  if (!raw) return ''
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(raw) || raw.includes('?') || raw.includes('#')) {
    return scriptPath(raw)
  }
  return text(raw, 160)
}
const attribution = value => {
  const result = {}
  for (const [key, item] of Object.entries(value ?? {})) {
    if (!ATTRIBUTION_KEYS.has(key)) continue
    if (key === 'path' || key === 'script') { if (typeof item === 'string' && item) result[key] = key === 'script' ? scriptPath(item) : normalizeRoute(item) }
    else if (key === 'invoker') { if (typeof item === 'string' && item) { const clean = sanitizeInvoker(item); if (clean) result[key] = clean } }
    else if (typeof item === 'string') result[key] = text(item, 160)
    else if (typeof item === 'boolean' || finite(item)) result[key] = item
  }
  return result
}

const browserInfo = navigator => {
  const ua = navigator?.userAgent ?? ''
  const browser = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\/|CriOS\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : 'Other'
  const device = /iPad|Tablet/i.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1) ? 'tablet' : /Mobi|iPhone|Android/i.test(ua) ? 'mobile' : ua ? 'desktop' : 'unknown'
  return { browser, device }
}

// runtime is injectable for browser integration tests; SDK code never depends on application globals.
export const createFrontendObservability = (options = {}) => {
  const runtime = options.runtime ?? globalThis
  const win = runtime.window
  const doc = runtime.document
  const nav = runtime.navigator
  const perf = runtime.performance
  const clock = () => runtime.Date?.now?.() ?? Date.now()
  const monotonic = () => perf?.now?.() ?? clock()
  const schedule = (callback, delay) => runtime.setTimeout(callback, delay)
  const unschedule = timer => runtime.clearTimeout(timer)
  const randomId = () => runtime.crypto?.randomUUID?.() ?? `${clock().toString(36)}-${Math.random().toString(36).slice(2)}`
  const project = text(options.project, 64)
  const app = text(options.app, 32)
  const environment = text(options.environment ?? 'production', 32)
  if (!identifier(project) || !identifier(app) || !identifier(environment)) throw new Error('Telemetry project, app and environment must be stable ASCII identifiers')
  if (typeof options.endpoint !== 'string' && typeof options.endpoint !== 'function') throw new Error('Telemetry endpoint is required')
  const sampleRate = options.sampleRate ?? (environment === 'development' || app === 'admin' ? 1 : 0.1)
  if (!finite(sampleRate) || sampleRate > 1) throw new Error('Telemetry sampleRate must be between 0 and 1')
  const release = text(options.release ?? 'unknown', 128)
  let sessionId = randomId()
  const storageKey = `frontend-observability:${project}:${app}:${environment}:session`
  try {
    const existing = runtime.sessionStorage?.getItem(storageKey)
    if (existing && identifier(existing)) sessionId = existing
    else runtime.sessionStorage?.setItem(storageKey, sessionId)
  } catch { /* A blocked storage API still permits a stable in-memory session. */ }
  const sampled = stableSample(sessionId, sampleRate)
  const pageId = randomId()
  const deviceInfo = browserInfo(nav)
  const capabilities = [...(runtime.PerformanceObserver?.supportedEntryTypes ?? [])].filter(value => ['longtask', 'long-animation-frame', 'event', 'largest-contentful-paint', 'layout-shift', 'paint', 'navigation'].includes(value))
  const listeners = new Set()
  const cleanups = []
  const queue = new Map()
  const queuedBytes = new Map()
  const vitalSnapshots = new Map()
  const recent = []
  const totals = { recorded: 0, sent: 0, rejected: 0, dropped: 0, transportFailures: 0, diagnosticLimited: 0 }
  let context = { route: normalizeRoute(options.route ?? win?.location?.pathname ?? '/'), pageSize: 0 }
  let documentRoute = context.route
  let documentRouteConfirmed = !options.deferDocumentRoute
  const pendingVitals = new Map()
  let debug = options.debug === true
  let debugState = { components: [], totalComponents: null, totalUpdates: 0, domNodes: null }
  let disposed = false
  let active = options.enabled !== false && !!win && !!doc
  let timer = null
  let notifyTimer = null
  let inFlight = null
  let inFlightController = null
  let nextAttemptAt = 0
  let retryMs = 1000
  let diagnosticWindow = 0
  let diagnosticCount = 0
  let localSequence = 0
  let queueBytes = 0
  let lastErrorAt = -Infinity
  let backgroundVersion = 0
  let visibleSince = doc?.visibilityState === 'hidden' ? Infinity : 0
  // Requests that started before the latest return to foreground include throttled or suspended time.
  let foregroundSince = doc?.visibilityState === 'hidden' ? Infinity : -Infinity
  const endpoint = () => {
    const raw = typeof options.endpoint === 'function' ? options.endpoint() : options.endpoint
    const str = String(raw ?? '').trim()
    if (!str) throw new Error('Telemetry endpoint is empty')
    const parsed = new URL(str, win?.location?.href ?? 'https://telemetry.invalid')
    if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
      throw new Error(`Unsupported telemetry endpoint protocol: ${parsed.protocol}`)
    }
    return str
  }
  const snapshot = () => ({ project, app, environment, release, sessionId, sampled, sampleRate, enabled: active && !disposed, debug, route: context.route,
    pageSize: context.pageSize, capabilities: [...capabilities], queueSize: queue.size, queueBytes, ...totals,
    recent: recent.map(row => ({ ...row })), ...debugState })
  const notify = () => {
    if (!listeners.size || notifyTimer != null || disposed) return
    notifyTimer = schedule(() => { notifyTimer = null; const value = snapshot(); for (const listener of listeners) listener(value) }, 100)
  }
  const logError = error => {
    totals.transportFailures++
    if (clock() - lastErrorAt > 60000) {
      lastErrorAt = clock()
      // Do not enter the application's error telemetry pipeline recursively.
      if (options.onError) options.onError(error)
      else runtime.console?.warn?.('[FrontendObservability]', error)
    }
    notify()
  }
  const envelope = events => ({ project, app, environment, release, sessionId, events })
  const remove = id => {
    queueBytes -= queuedBytes.get(id) ?? 0
    queuedBytes.delete(id)
    queue.delete(id)
  }
  const prune = () => {
    // Map insertion order follows updates; dropping oldest entries is amortized O(1), not O(queue size) serialization per event.
    for (const row of queue.values()) {
      if (clock() - row.updatedAt <= MAX_EVENT_AGE && queue.size <= MAX_QUEUE && queueBytes <= MAX_QUEUE_BYTES) break
      remove(row.id)
      totals.dropped++
    }
  }
  const arm = (delay = 5000) => {
    if (disposed || !active || timer != null || !queue.size) return
    timer = schedule(() => { timer = null; void flush() }, Math.max(delay, nextAttemptAt - clock()))
  }
  const nextBatch = () => {
    prune()
    const batch = []
    let size = bytes(envelope([]))
    for (const row of queue.values()) {
      const rowSize = bytes(row) + 1
      if (batch.length === 50 || size + rowSize > MAX_BATCH_BYTES) break
      batch.push(row)
      size += rowSize
    }
    return batch
  }
  const flush = () => {
    if (disposed || !active || inFlight) return inFlight ?? Promise.resolve(false)
    if (clock() < nextAttemptAt) { arm(); return Promise.resolve(false) }
    const batch = nextBatch()
    if (!batch.length) return Promise.resolve(true)
    const controller = new AbortController()
    inFlightController = controller
    const timeout = schedule(() => controller.abort(), 8000)
    inFlight = (async () => {
      try {
        const response = await runtime.fetch(endpoint(), {
          method: 'POST', credentials: 'omit', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(envelope(batch)), signal: controller.signal, keepalive: true,
        })
        if (!response.ok) throw new Error(`Telemetry receiver HTTP ${response.status}`)
        const receipt = await response.json()
        const accepted = receipt?.data?.accepted
        const rejected = receipt?.data?.rejected ?? []
        if (receipt?.code !== 200 || !Number.isInteger(accepted) || accepted < 0 || !Array.isArray(rejected) || accepted + rejected.length !== batch.length ||
          rejected.some(row => !Number.isInteger(row?.index) || row.index < 0 || row.index >= batch.length || typeof row.reason !== 'string') ||
          new Set(rejected.map(row => row.index)).size !== rejected.length) throw new Error('Telemetry receipt was not confirmed')
        for (const row of batch) if (queue.get(row.id) === row) remove(row.id)
        totals.sent += accepted
        totals.rejected += rejected.length
        retryMs = 1000
        nextAttemptAt = 0
        return true
      } catch (error) {
        if (!disposed) logError(error)
        retryMs = Math.min(60000, retryMs * 2)
        nextAttemptAt = clock() + retryMs
        return false
      } finally {
        unschedule(timeout)
        inFlight = null
        inFlightController = null
        notify()
        arm()
      }
    })()
    return inFlight
  }
  const record = (metric, value, extra = {}) => {
    if (!active || disposed || !METRICS.has(metric) || !finite(value) || value > 86400000) return false
    const slow = THRESHOLDS[metric] != null && value > THRESHOLDS[metric]
    const sampleClass = extra.sampleClass === 'diagnostic' || !sampled ? 'diagnostic' : 'baseline'
    if (sampleClass === 'diagnostic') {
      if (!slow && !extra.diagnostic) return false
      const window = Math.floor(clock() / 60000)
      if (window !== diagnosticWindow) { diagnosticWindow = window; diagnosticCount = 0 }
      if (diagnosticCount >= 20) { totals.diagnosticLimited++; notify(); return false }
      diagnosticCount++
    }
    const now = clock()
    const id = identifier(extra.id) ? extra.id : `${pageId}:${++localSequence}`
    const existing = queue.get(id)
    const occurredAt = existing?.occurredAt ?? (finite(extra.occurredAt) ? extra.occurredAt : now)
    const row = { id, occurredAt, updatedAt: Math.max(now, (existing?.updatedAt ?? 0) + 1, finite(extra.updatedAt) ? extra.updatedAt : 0), metric, value,
      sampleClass, sampleRate: sampleClass === 'baseline' ? sampleRate : 1,
      route: normalizeRoute(extra.route ?? context.route), action: actionName(extra.action), ...deviceInfo,
      pageSize: boundedInteger(extra.pageSize ?? context.pageSize, 1000), capabilities,
      durationParts: flatNumbers(extra.durationParts), attribution: attribution(extra.attribution),
      requestId: identifier(extra.requestId) ? extra.requestId : '', traceId: identifier(extra.traceId) ? extra.traceId : '', status: boundedInteger(extra.status, 65535) }
    if (existing) remove(id)
    queue.set(id, row)
    const rowBytes = bytes(row)
    queuedBytes.set(id, rowBytes)
    queueBytes += rowBytes
    totals.recorded++
    if (debug) { recent.push(row); if (recent.length > 50) recent.shift() }
    prune()
    arm()
    notify()
    return true
  }
  const begin = (metric, action, extra = {}) => {
    const start = monotonic()
    const startBackgroundVersion = backgroundVersion
    const startVisible = doc?.visibilityState !== 'hidden'
    const saved = { ...context, ...extra, action }
    let ended = false
    return {
      end: details => {
        if (ended) return false
        ended = true
        if (!startVisible || startBackgroundVersion !== backgroundVersion || doc?.visibilityState === 'hidden') return false
        return record(metric, monotonic() - start, { ...saved, ...details })
      },
      cancel: () => { ended = true },
    }
  }
  const recordHttp = input => {
    if (!finite(input.durationMs) || input.durationMs > MAX_HTTP_DURATION_MS) return false
    if (doc?.visibilityState === 'hidden' || monotonic() - input.durationMs < foregroundSince) return false
    let path
    try {
      const requested = new URL(input.path ?? '/', win?.location?.href ?? 'https://telemetry.invalid')
      const receiver = new URL(endpoint(), win?.location?.href ?? 'https://telemetry.invalid')
      if (requested.origin === receiver.origin && requested.pathname === receiver.pathname) return false
      path = normalizeRoute(options.normalizeRequestPath ? options.normalizeRequestPath(requested.pathname, input.method ?? 'GET') : requested.pathname)
    } catch { return false }
    const phase = ['headers', 'complete', 'error', 'cancelled'].includes(input.phase) ? input.phase : 'complete'
    return record('http', input.durationMs, { ...input, action: `http:${text(input.method ?? 'GET', 16).toUpperCase()}:${path.replace(/^\//, '').replaceAll('/', '.')}`, attribution: { phase, method: text(input.method ?? 'GET', 16), path },
      // Cancellations and open-ended streams have a different lifecycle from completed requests.
      ...(phase === 'cancelled' || phase === 'headers' ? { sampleClass: 'diagnostic', diagnostic: true } : {}) })
  }
  const receiveVital = metric => {
    if (disposed || !active) return
    const key = `${pageId}:${metric.id}`.slice(0, 128)
    let previous = vitalSnapshots.get(key)
    if (!previous) {
      if (vitalSnapshots.size >= 32) vitalSnapshots.delete(vitalSnapshots.keys().next().value)
      // Core Web Vitals describe this document navigation. An idle INP callback may arrive after a SPA route switch.
      previous = { occurredAt: clock(), route: documentRoute, pageSize: 0, updatedAt: 0 }
    }
    previous.updatedAt = Math.max(clock(), previous.updatedAt + 1)
    vitalSnapshots.set(key, previous)
    const attr = metric.attribution ?? {}
    const extra = { id: key, ...previous,
      attribution: attribution({
        rating: metric.rating,
        interactionType: attr.interactionType,
        navigationType: metric.navigationType,
      }),
      durationParts: flatNumbers({ inputDelay: attr.inputDelay, processingDuration: attr.processingDuration, presentationDelay: attr.presentationDelay,
        resourceLoadDelay: attr.resourceLoadDelay, resourceLoadDuration: attr.resourceLoadDuration, elementRenderDelay: attr.elementRenderDelay }) }
    if (!documentRouteConfirmed) {
      if (pendingVitals.size >= 32 && !pendingVitals.has(key)) pendingVitals.delete(pendingVitals.keys().next().value)
      pendingVitals.set(key, { metric: metric.name, value: metric.value, extra })
      return
    }
    record(metric.name, metric.value, extra)
  }
  const confirmDocumentRoute = route => {
    if (disposed || documentRouteConfirmed) return false
    documentRoute = normalizeRoute(route)
    documentRouteConfirmed = true
    for (const [key, pending] of pendingVitals) {
      const previous = vitalSnapshots.get(key)
      if (previous) previous.route = documentRoute
      record(pending.metric, pending.value, { ...pending.extra, route: documentRoute })
    }
    pendingVitals.clear()
    return true
  }
  const restoreDocumentRoute = () => {
    if (disposed) return
    if (!documentRouteConfirmed) confirmDocumentRoute(context.route)
    else documentRoute = context.route
  }
  const observe = (type, callback) => {
    if (!capabilities.includes(type)) return
    const observer = new runtime.PerformanceObserver(list => {
      if (disposed || doc.visibilityState === 'hidden') return
      for (const entry of list.getEntries()) if (entry.startTime >= visibleSince) callback(entry)
    })
    try {
      observer.observe({ type, buffered: false })
      cleanups.push(() => observer.disconnect())
    } catch (error) { observer.disconnect(); logError(error) }
  }
  if (active) {
    observe('longtask', entry => record('longtask', entry.duration))
    observe('long-animation-frame', entry => {
      // Frames without blocking time come from throttled or occluded windows, not main-thread jank.
      if (!(entry.blockingDuration > 0)) return
      const scripts = entry.scripts ?? []
      const longest = scripts.reduce((found, script) => script.duration > (found?.duration ?? -1) ? script : found, null)
      record('loaf', entry.duration, { durationParts: { blockingDuration: entry.blockingDuration, forcedStyleAndLayoutDuration: longest?.forcedStyleAndLayoutDuration },
        attribution: { script: longest?.sourceURL, charPosition: longest?.sourceCharPosition, function: longest?.sourceFunctionName, invoker: longest?.invoker } })
    })
    const hide = () => {
      if (doc.visibilityState === 'hidden') { backgroundVersion++; visibleSince = Infinity; foregroundSince = Infinity }
      else { visibleSince = monotonic(); foregroundSince = visibleSince }
      // web-vitals' own hidden listener runs first; a microtask also covers synchronous library callbacks.
      queueMicrotask(() => { if (!disposed) void flush() })
    }
    const freeze = () => {
      backgroundVersion++
      visibleSince = Infinity
      foregroundSince = Infinity
      queueMicrotask(() => { if (!disposed) void flush() })
    }
    const resume = () => {
      visibleSince = monotonic()
      foregroundSince = visibleSince
    }
    const pagehide = () => { backgroundVersion++; queueMicrotask(() => { if (!disposed) void flush() }) }
    const pageshow = event => { if (event.persisted) restoreDocumentRoute() }
    const online = () => { nextAttemptAt = 0; retryMs = 1000; void flush() }
    doc.addEventListener('visibilitychange', hide)
    doc.addEventListener('freeze', freeze)
    doc.addEventListener('resume', resume)
    win.addEventListener('pagehide', pagehide)
    win.addEventListener('pageshow', pageshow, true)
    win.addEventListener('online', online)
    cleanups.push(() => {
      doc.removeEventListener('visibilitychange', hide)
      doc.removeEventListener('freeze', freeze)
      doc.removeEventListener('resume', resume)
      win.removeEventListener('pagehide', pagehide)
      win.removeEventListener('pageshow', pageshow, true)
      win.removeEventListener('online', online)
    })
  }
  const ready = active && options.vitals !== false
    ? (options.loadVitals ?? (() => import('./vitals.js')))().then(module => { if (!disposed) cleanups.push(module.subscribeVitals(receiveVital, restoreDocumentRoute)); return !disposed }).catch(error => { if (!disposed) logError(error); return false })
    : Promise.resolve(false)
  return {
    ready, record, recordHttp, flush, snapshot,
    getContext: () => ({ route: context.route, pageSize: context.pageSize }),
    confirmDocumentRoute,
    setContext: next => { context = { route: normalizeRoute(next.route ?? context.route), pageSize: boundedInteger(next.pageSize ?? context.pageSize, 1000) }; notify() },
    startAction: (name, extra) => begin('action', text(name, 128), extra),
    startRoute: (route, extra) => begin('route_ready', 'route', { ...extra, route: normalizeRoute(route) }),
    setDebug: value => { debug = value === true; if (!debug) { recent.length = 0; debugState = { components: [], totalComponents: null, totalUpdates: 0, domNodes: null } }; notify() },
    setDebugState: value => { if (debug) { debugState = { ...debugState, ...value }; notify() } },
    subscribe: listener => { listeners.add(listener); listener(snapshot()); return () => listeners.delete(listener) },
    dispose: () => {
      if (disposed) return
      disposed = true
      active = false
      unschedule(timer)
      unschedule(notifyTimer)
      inFlightController?.abort()
      for (const cleanup of cleanups.splice(0)) cleanup()
      listeners.clear()
      queue.clear()
      queuedBytes.clear()
      queueBytes = 0
      vitalSnapshots.clear()
      pendingVitals.clear()
      recent.length = 0
    },
  }
}
