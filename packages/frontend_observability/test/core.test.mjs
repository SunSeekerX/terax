import assert from 'node:assert/strict'
import test from 'node:test'

import { createFrontendObservability, normalizeRoute, stableSample } from '../src/index.js'
import { installVueObservability, resolveRouteTemplate } from '../src/vue.js'

const fixture = (overrides = {}) => {
  let time = 1800000000000
  let sequence = 0
  let timerSequence = 0
  const timers = new Map()
  const storage = new Map()
  const observers = []
  const uploads = []
  const window = new EventTarget()
  window.location = { pathname: '/accounts/123', href: 'https://example.test/accounts/123' }
  const document = new EventTarget()
  document.visibilityState = 'visible'
  class Observer {
    static supportedEntryTypes = ['longtask', 'long-animation-frame', 'event', 'paint']
    constructor(callback) { this.callback = callback; observers.push(this) }
    observe(options) { this.options = options }
    disconnect() { this.disconnected = true }
  }
  const runtime = {
    window, document, navigator: { userAgent: 'Chrome/130.0' },
    crypto: { randomUUID: () => `page-${++sequence}` },
    Date: { now: () => time }, performance: { now: () => time - 1800000000000 },
    sessionStorage: { getItem: key => storage.get(key), setItem: (key, value) => storage.set(key, value) },
    setTimeout: (callback, delay) => { const id = ++timerSequence; timers.set(id, { callback, at: time + delay }); return id },
    clearTimeout: id => timers.delete(id),
    requestAnimationFrame: callback => { const id = ++timerSequence; queueMicrotask(callback); return id },
    cancelAnimationFrame: () => {},
    PerformanceObserver: Observer,
    fetch: async (_endpoint, init) => {
      const body = JSON.parse(init.body)
      uploads.push({ body, init })
      return { ok: true, json: async () => ({ code: 200, data: { accepted: body.events.length } }) }
    },
    console: { warn: () => {} },
    ...overrides,
  }
  const options = { project: 'fixture', app: 'admin', environment: 'development', release: 'test', endpoint: '/api/monitor/frontend/events', sampleRate: 1, vitals: false, debug: true, runtime }
  return {
    runtime, options, timers, storage, observers, uploads,
    advance: value => { time += value },
    setHidden: hidden => { document.visibilityState = hidden ? 'hidden' : 'visible'; document.dispatchEvent(new Event('visibilitychange')) },
    sdk: input => createFrontendObservability({ ...options, ...input }),
    runTimers: () => {
      for (const [id, timer] of [...timers]) if (timer.at <= time) { timers.delete(id); timer.callback() }
    },
  }
}

test('route fallback strips query/hash and dynamic identifiers', () => {
  assert.equal(normalizeRoute('https://example.test/accounts/123?token=secret#private'), '/accounts/:id')
  assert.equal(normalizeRoute('/accounts/:id'), '/accounts/:id')
  assert.equal(normalizeRoute('/sessions/550e8400-e29b-41d4-a716-446655440000'), '/sessions/:id')
  assert.equal(normalizeRoute('/users/alice@example.test/profile'), '/users/:id/profile')
  assert.equal(normalizeRoute('/nodes/192.0.2.10/status'), '/nodes/:id/status')
})

test('fixed navigation tabs stay distinct without exposing growing route identifiers', () => {
  const route = { path: '/admin/catalog/items/123', matched: [{ path: '/admin/catalog/:tab(items|variants)/:id' }], params: { tab: 'items', id: '123' } }
  assert.equal(resolveRouteTemplate(route), '/admin/catalog/items/:id')
  assert.equal(resolveRouteTemplate({ ...route, params: { ...route.params, tab: 'variants' } }), '/admin/catalog/variants/:id')
  assert.equal(resolveRouteTemplate({ ...route, params: { tab: 'secret', id: '123' } }), '/admin/catalog/:tab(items|variants)/:id')
})

test('partial receipts release rejected events without retrying accepted samples', async () => {
  let calls = 0
  const f = fixture({ fetch: async () => { calls++; return { ok: true, json: async () => ({ code: 200, data: { accepted: 1, rejected: [{ index: 1, reason: 'updatedAt invalid' }] } }) } } })
  const sdk = f.sdk()
  sdk.record('INP', 100)
  sdk.record('INP', 200)
  assert.equal(await sdk.flush(), true)
  assert.equal(sdk.snapshot().queueSize, 0)
  assert.equal(sdk.snapshot().sent, 1)
  assert.equal(sdk.snapshot().rejected, 1)
  assert.equal(sdk.snapshot().transportFailures, 0)
  await sdk.flush()
  assert.equal(calls, 1)
  sdk.dispose()
})

test('session sampling is repeatable across reloads with expected population share', () => {
  const selected = Array.from({ length: 10000 }, (_, index) => stableSample(`session-${index}`, 0.1))
  assert.ok(selected.filter(Boolean).length > 700 && selected.filter(Boolean).length < 1300)
  const f = fixture()
  const first = f.sdk({ sampleRate: 0.1 })
  const second = f.sdk({ sampleRate: 0.1 })
  assert.equal(first.snapshot().sessionId, second.snapshot().sessionId)
  assert.equal(first.snapshot().sampled, second.snapshot().sampled)
  first.dispose(); second.dispose()
})

test('unsampled slow diagnostics are capped and never become baseline', () => {
  const f = fixture()
  const sdk = f.sdk({ sampleRate: 0 })
  assert.equal(sdk.record('action', 100), false)
  for (let index = 0; index < 30; index++) sdk.record('action', 1500)
  assert.equal(sdk.snapshot().queueSize, 20)
  assert.equal(sdk.snapshot().diagnosticLimited, 10)
  assert.ok(sdk.snapshot().recent.every(row => row.sampleClass === 'diagnostic'))
  f.advance(60000)
  assert.equal(sdk.record('action', 1500), true)
  sdk.dispose()
})

test('vital updates keep occurrence, identity and route across queue flushes', async () => {
  const f = fixture()
  let report
  let detached = false
  const sdk = f.sdk({ vitals: true, loadVitals: async () => ({ subscribeVitals: callback => { report = callback; return () => { detached = true } } }) })
  await sdk.ready
  report({ id: 'vital-1', name: 'INP', value: 200, attribution: { inputDelay: 20, interactionTarget: '#secret' } })
  f.advance(200)
  report({ id: 'vital-1', name: 'INP', value: 300 })
  assert.equal(sdk.snapshot().queueSize, 1)
  await sdk.flush()
  sdk.setContext({ route: '/different-page' })
  f.advance(300)
  report({ id: 'vital-1', name: 'INP', value: 400 })
  await sdk.flush()
  const first = f.uploads[0].body.events[0]
  const second = f.uploads[1].body.events[0]
  assert.equal(first.id, second.id)
  assert.equal(first.occurredAt, second.occurredAt)
  assert.equal(first.route, second.route)
  assert.ok(second.updatedAt > first.updatedAt)
  assert.equal(JSON.stringify(f.uploads).includes('#secret'), false)
  sdk.dispose()
  assert.equal(detached, true)
})

test('delayed first INP belongs to the document route, not the new SPA route', async () => {
  const f = fixture()
  let report
  const sdk = f.sdk({ route: '/prompt/shared/:token', vitals: true, loadVitals: async () => ({ subscribeVitals: callback => { report = callback; return () => {} } }) })
  await sdk.ready
  sdk.setContext({ route: '/page-b', pageSize: 500 })
  report({ id: 'delayed-inp', name: 'INP', value: 300 })
  assert.equal(sdk.snapshot().recent[0].route, '/prompt/shared/:token')
  assert.equal(sdk.snapshot().recent[0].pageSize, 0)
  sdk.record('loaf', 100)
  assert.equal(sdk.snapshot().recent[1].route, '/page-b')
  sdk.dispose()
})

test('BFCache restoration changes only new vital IDs and preserves existing snapshots', async () => {
  const f = fixture()
  let report
  const sdk = f.sdk({ route: '/page-a', vitals: true, loadVitals: async () => ({ subscribeVitals: callback => { report = callback; return () => {} } }) })
  await sdk.ready
  report({ id: 'original-inp', name: 'INP', value: 100 })
  const first = sdk.snapshot().recent[0]
  sdk.setContext({ route: '/page-b' })
  f.advance(100)
  const ordinaryShow = new Event('pageshow')
  Object.defineProperty(ordinaryShow, 'persisted', { value: false })
  f.runtime.window.dispatchEvent(ordinaryShow)
  report({ id: 'original-cls', name: 'CLS', value: 0.1 })
  assert.equal(sdk.snapshot().recent.at(-1).route, '/page-a')
  const restored = new Event('pageshow')
  Object.defineProperty(restored, 'persisted', { value: true })
  f.runtime.window.dispatchEvent(restored)
  report({ id: 'restored-ttfb', name: 'TTFB', value: 0, navigationType: 'back-forward-cache' })
  assert.equal(sdk.snapshot().recent.at(-1).route, '/page-b')
  sdk.setContext({ route: '/page-c' })
  report({ id: 'restored-inp', name: 'INP', value: 150, navigationType: 'back-forward-cache' })
  assert.equal(sdk.snapshot().recent.at(-1).route, '/page-b')
  report({ id: 'original-inp', name: 'INP', value: 200 })
  const updated = sdk.snapshot().recent.at(-1)
  assert.equal(updated.route, '/page-a')
  assert.equal(updated.occurredAt, first.occurredAt)
  sdk.dispose()
})

test('first confirmed navigation owns buffered vitals and later SPA navigation cannot relabel them', async () => {
  const f = fixture()
  let report
  const sdk = f.sdk({ route: '/admin/catalog/items', deferDocumentRoute: true, vitals: true,
    loadVitals: async () => ({ subscribeVitals: callback => { report = callback; return () => {} } }) })
  await sdk.ready
  report({ id: 'early-lcp', name: 'LCP', value: 100, attribution: { element: { privateDom: true }, inputDelay: 5 } })
  f.advance(100)
  report({ id: 'early-lcp', name: 'LCP', value: 200 })
  await sdk.flush()
  assert.equal(f.uploads.length, 0, 'unresolved document metrics must not leave the browser')
  assert.equal(sdk.confirmDocumentRoute('/admin/catalog/:tab'), true)
  await sdk.flush()
  const first = f.uploads[0].body.events[0]
  assert.equal(first.route, '/admin/catalog/:tab')
  assert.equal(first.value, 200)
  assert.equal(first.occurredAt, 1800000000000)
  sdk.setContext({ route: '/admin/other' })
  assert.equal(sdk.confirmDocumentRoute('/admin/other'), false)
  report({ id: 'late-inp', name: 'INP', value: 300 })
  report({ id: 'early-lcp', name: 'LCP', value: 400 })
  await sdk.flush()
  assert.ok(f.uploads[1].body.events.every(row => row.route === '/admin/catalog/:tab'))
  assert.equal(f.uploads[1].body.events.find(row => row.id === first.id).occurredAt, first.occurredAt)
  assert.equal(JSON.stringify(f.uploads).includes('privateDom'), false)
  sdk.dispose()
  assert.equal(sdk.confirmDocumentRoute('/disposed'), false)
})

test('deferred document metrics follow only successful Vue navigation, including startup redirects', async () => {
  const f = fixture()
  let report, after
  const sdk = f.sdk({ deferDocumentRoute: true, vitals: true,
    loadVitals: async () => ({ subscribeVitals: callback => { report = callback; return () => {} } }) })
  await sdk.ready
  const router = { currentRoute: { value: { path: '/', matched: [] } }, beforeEach: () => () => {},
    afterEach: callback => { after = callback; return () => {} }, onError: () => () => {} }
  const adapter = installVueObservability({ app: { config: {} }, router, sdk, nextTick: async () => {}, runtime: f.runtime })
  report({ id: 'initial-ttfb', name: 'TTFB', value: 50 })
  after({ path: '/admin/rejected' }, {}, new Error('guard redirect'))
  assert.equal(sdk.snapshot().queueSize, 0)
  after({ path: '/admin/catalog/items', matched: [{ path: '/admin/catalog/:tab' }] }, {})
  assert.equal(sdk.snapshot().recent[0].route, '/admin/catalog/:tab')
  after({ path: '/admin/monitor', matched: [{ path: '/admin/monitor' }] }, {})
  report({ id: 'initial-inp', name: 'INP', value: 100 })
  assert.equal(sdk.snapshot().recent.at(-1).route, '/admin/catalog/:tab')
  adapter.dispose(); sdk.dispose()
})

test('adapter confirms an already resolved router but leaves a startup catch-all pending', async () => {
  for (const path of ['/resolved/:id', '/:pathMatch(.*)*']) {
    const f = fixture(), confirmed = []
    const sdk = f.sdk({ deferDocumentRoute: true })
    const confirm = sdk.confirmDocumentRoute
    sdk.confirmDocumentRoute = route => { confirmed.push(route); return confirm(route) }
    const router = { currentRoute: { value: { path: '/resolved/42', matched: [{ path }] } },
      beforeEach: () => () => {}, afterEach: () => () => {}, onError: () => () => {} }
    const adapter = installVueObservability({ app: { config: {} }, router, sdk, nextTick: async () => {}, runtime: f.runtime })
    assert.deepEqual(confirmed, path.includes('pathMatch') ? [] : ['/resolved/:id'])
    adapter.dispose(); sdk.dispose()
  }
})

test('acknowledging older in-flight batch preserves a newer metric snapshot', async () => {
  const f = fixture()
  let accept
  f.runtime.fetch = async () => new Promise(resolve => { accept = () => resolve({ ok: true, json: async () => ({ code: 200, data: { accepted: 1 } }) }) })
  const sdk = f.sdk()
  sdk.record('INP', 100, { id: 'same-id' })
  const flushed = sdk.flush()
  f.advance(1)
  sdk.record('INP', 300, { id: 'same-id' })
  accept()
  assert.equal(await flushed, true)
  assert.equal(sdk.snapshot().queueSize, 1)
  sdk.dispose()
})

test('queue/event/byte bounds and failed transport preserve bounded pending data', async () => {
  const f = fixture()
  const sdk = f.sdk()
  for (let index = 0; index < 300; index++) sdk.record('action', 20, { action: '字'.repeat(1000) })
  assert.ok(sdk.snapshot().queueSize <= 200)
  assert.ok(sdk.snapshot().dropped >= 100)
  assert.equal(await sdk.flush(), true)
  assert.ok(f.uploads[0].body.events.length <= 50)
  assert.ok(new TextEncoder().encode(f.uploads[0].init.body).length <= 48 * 1024)
  f.runtime.fetch = async () => { throw new Error('offline') }
  const count = sdk.snapshot().queueSize
  assert.equal(await sdk.flush(), false)
  assert.equal(sdk.snapshot().queueSize, count)
  assert.equal(sdk.snapshot().transportFailures, 1)
  sdk.dispose()
  assert.equal(f.timers.size, 0)
})

test('HTTP phases distinguish body completion from headers/cancellation and exclude collector recursion', () => {
  const f = fixture()
  const sdk = f.sdk()
  assert.equal(sdk.recordHttp({ path: '/api/monitor/frontend/events?secret=x', durationMs: 50 }), false)
  for (const phase of ['complete', 'headers', 'cancelled', 'error']) sdk.recordHttp({ path: '/api/accounts/55?token=private', durationMs: 100, phase, status: 200 })
  assert.deepEqual(sdk.snapshot().recent.map(row => row.sampleClass), ['baseline', 'diagnostic', 'diagnostic', 'baseline'])
  assert.ok(sdk.snapshot().recent.every(row => row.action === 'http:GET:api.accounts.:id'))
  assert.equal(JSON.stringify(sdk.snapshot()).includes('private'), false)
  sdk.dispose()
})

test('wire labels follow collector identifiers and UTF-8 byte limits', () => {
  const f = fixture()
  const sdk = f.sdk({ release: '版'.repeat(100) })
  sdk.record('action', 100, { action: '保存 rows', attribution: { component: '组件'.repeat(200) }, requestId: 'bad id\n', pageSize: NaN })
  const row = sdk.snapshot().recent[0]
  assert.match(row.action, /^[A-Za-z0-9][A-Za-z0-9_.:-]*$/)
  assert.equal(row.requestId, '')
  assert.equal(row.pageSize, 0)
  assert.ok(new TextEncoder().encode(row.attribution.component).length <= 160)
  assert.ok(new TextEncoder().encode(sdk.snapshot().release).length <= 128)
  assert.equal(sdk.record('http', Infinity), false)
  sdk.dispose()
})

test('application request templates remove nonnumeric tokens without changing HTTP behavior', () => {
  const f = fixture()
  const sdk = f.sdk({ normalizeRequestPath: (path, method) => {
    assert.equal(method, 'GET')
    assert.equal(path.includes('?'), false)
    return path.replace(/(\/invites\/)[^/]+/, '$1:code')
  } })
  sdk.recordHttp({ path: '/api/invites/abX4-nQ8_fT7mP2w/preview?secret=1', method: 'GET', durationMs: 50 })
  assert.equal(sdk.snapshot().recent[0].attribution.path, '/api/invites/:code/preview')
  assert.equal(JSON.stringify(sdk.snapshot()).includes('abX4-nQ8_fT7mP2w'), false)
  sdk.dispose()
})

test('actions capture originating route and discard time spanning hidden tabs', () => {
  const f = fixture()
  const sdk = f.sdk()
  const action = sdk.startAction('filter', { pageSize: 100 })
  sdk.setContext({ route: '/other' })
  f.advance(150)
  assert.equal(action.end(), true)
  assert.equal(action.end(), false)
  assert.equal(sdk.snapshot().recent[0].route, '/accounts/:id')
  assert.equal(sdk.snapshot().recent[0].value, 150)
  const hidden = sdk.startAction('hidden')
  f.setHidden(true)
  f.advance(5000)
  f.setHidden(false)
  assert.equal(hidden.end(), false)
  sdk.dispose()
})

test('HTTP measurements spanning a hidden tab are discarded', () => {
  const f = fixture()
  const sdk = f.sdk()
  f.advance(1000)
  f.setHidden(true)
  assert.equal(sdk.recordHttp({ path: '/api/accounts/55', durationMs: 100 }), false)
  f.advance(60000)
  f.setHidden(false)
  f.advance(200)
  assert.equal(sdk.recordHttp({ path: '/api/accounts/55', durationMs: 61000 }), false)
  assert.equal(sdk.recordHttp({ path: '/api/accounts/55', durationMs: 150 }), true)
  assert.equal(sdk.snapshot().recent.length, 1)
  sdk.dispose()
})

test('observer collection respects foreground and disconnects on dispose', () => {
  const f = fixture()
  const sdk = f.sdk()
  const observer = f.observers.find(item => item.options.type === 'longtask')
  observer.callback({ getEntries: () => [{ startTime: 0, duration: 80 }] })
  assert.equal(sdk.snapshot().queueSize, 1)
  f.setHidden(true)
  observer.callback({ getEntries: () => [{ startTime: 0, duration: 90 }] })
  assert.equal(sdk.snapshot().queueSize, 1)
  sdk.dispose()
  assert.ok(f.observers.every(item => item.disconnected))
  assert.equal(f.timers.size, 0)
  assert.equal(sdk.record('action', 100), false)
})

test('LoAF keeps hashed asset path and available source offset for offline mapping', () => {
  const f = fixture()
  const sdk = f.sdk()
  const observer = f.observers.find(item => item.options.type === 'long-animation-frame')
  observer.callback({ getEntries: () => [{ startTime: 0, duration: 1000, blockingDuration: 0, scripts: [] }] })
  assert.equal(sdk.snapshot().recent.length, 0)
  observer.callback({ getEntries: () => [{ startTime: 0, duration: 100, blockingDuration: 50, scripts: [{ duration: 80, sourceURL: 'https://example.test/assets/aabbccdd00112233/index-deadbeef.js?secret=1#x', sourceCharPosition: 123, sourceFunctionName: 'filter' }] }] })
  assert.deepEqual(sdk.snapshot().recent[0].attribution, { script: '/assets/aabbccdd00112233/index-deadbeef.js', charPosition: 123, function: 'filter' })
  assert.deepEqual(sdk.getContext(), { route: '/accounts/:id', pageSize: 0 })
  observer.callback({ getEntries: () => [{ startTime: 0, duration: 100, blockingDuration: 50, scripts: [{ duration: 80, sourceCharPosition: -1 }] }] })
  assert.equal('charPosition' in sdk.snapshot().recent[1].attribution, false)
  sdk.dispose()
})

test('Vue route completion needs explicit readiness and preserves original business errors', async () => {
  const f = fixture()
  const sdk = f.sdk()
  const hooks = {}
  const app = { config: { performance: false }, mixin: value => { Object.assign(hooks, value) } }
  const guards = {}
  let detached = 0
  const router = { currentRoute: { value: { path: '/accounts/1', matched: [{ path: '/accounts/:id' }] } },
    beforeEach: fn => { guards.before = fn; return () => { detached++ } },
    afterEach: fn => { guards.after = fn; return () => { detached++ } },
    onError: fn => { guards.error = fn; return () => { detached++ } } }
  const adapter = installVueObservability({ app, router, sdk, nextTick: async () => {}, runtime: f.runtime })
  assert.deepEqual(hooks, {})
  guards.before(router.currentRoute.value)
  guards.after(router.currentRoute.value)
  assert.equal(sdk.snapshot().queueSize, 0)
  f.advance(500)
  assert.equal(await adapter.markRouteReady(router.currentRoute.value), true)
  assert.equal(sdk.snapshot().recent[0].metric, 'route_ready')
  const error = new Error('business failure')
  await assert.rejects(adapter.measureAction('save', async () => { throw error }), item => item === error)
  assert.equal(sdk.snapshot().queueSize, 1)
  adapter.dispose(); sdk.dispose()
  assert.equal(detached, 3)
})

test('Vue diagnostics ignore the panel subtree and reactivation never doubles mounted instances', () => {
  const f = fixture()
  const sdk = f.sdk({ debug: false })
  const hooks = {}
  const root = { $options: { name: 'AppRoot' }, $parent: null }
  const table = { $options: { name: 'AccountTable' }, $parent: root }
  const panel = { $options: { name: 'PerformanceDebugPanel' }, $parent: root }
  const panelChild = { $options: { name: 'ElButton' }, $parent: panel }
  const vnode = proxy => ({ component: { proxy, subTree: {} } })
  const rootVNode = vnode(root)
  rootVNode.component.subTree = { children: [vnode(table), vnode(panel)] }
  const app = { config: { performance: false }, _instance: { vnode: rootVNode }, mixin: value => Object.assign(hooks, value) }
  const router = { currentRoute: { value: { path: '/' } }, beforeEach: () => () => {}, afterEach: () => () => {}, onError: () => () => {} }
  const adapter = installVueObservability({ app, router, sdk, development: true, nextTick: async () => {}, runtime: f.runtime })
  for (let index = 0; index < 3; index++) {
    adapter.setDebug(true)
    f.advance(300); f.runTimers()
    assert.equal(app.config.performance, true)
    assert.equal(sdk.snapshot().totalComponents, 2)
    assert.equal(sdk.snapshot().components.some(row => row.name === 'PerformanceDebugPanel'), false)
    hooks.beforeUpdate.call(panelChild)
    hooks.updated.call(panelChild)
    hooks.renderTriggered.call(table, { type: 'set', key: 'rows', newValue: 'secret' })
    hooks.beforeUpdate.call(table)
    f.advance(20)
    hooks.updated.call(table)
    f.advance(300); f.runTimers()
    assert.equal(sdk.snapshot().totalUpdates, 1)
    assert.equal(sdk.snapshot().components.find(row => row.name === 'AccountTable').reason, 'set:rows')
    assert.equal(JSON.stringify(sdk.snapshot()).includes('secret'), false)
    adapter.setDebug(false)
    assert.equal(app.config.performance, false)
  }
  adapter.dispose(); sdk.dispose()
  assert.equal(f.timers.size, 0)
})

test('disposing an adapter releases outstanding paint wait without fabricating readiness', async () => {
  const f = fixture({ requestAnimationFrame: () => 1 })
  const sdk = f.sdk()
  const guards = {}
  const app = { config: { performance: false }, mixin() {} }
  const router = { currentRoute: { value: { path: '/' } }, beforeEach: fn => { guards.before = fn; return () => {} }, afterEach: () => () => {}, onError: () => () => {} }
  const adapter = installVueObservability({ app, router, sdk, nextTick: async () => {}, runtime: f.runtime })
  guards.before({ path: '/' })
  const ready = adapter.markRouteReady('/')
  await Promise.resolve(); await Promise.resolve()
  adapter.dispose()
  assert.equal(await ready, false)
  assert.equal(sdk.snapshot().queueSize, 0)
  sdk.dispose()
  assert.equal(f.timers.size, 0)
})

test('web vitals exclude DOM selectors, LoAF scrubs invoker URLs, and HTTP drops sleep-inflated durations', async () => {
  const f = fixture()
  let emitVital
  const sdk = f.sdk({
    vitals: true,
    loadVitals: async () => ({
      subscribeVitals: (listener) => {
        emitVital = listener
        return () => {}
      },
    }),
  })
  await sdk.ready
  emitVital({
    id: 'v1-cls',
    name: 'CLS',
    value: 0.25,
    rating: 'poor',
    navigationType: 'navigate',
    attribution: { largestShiftTarget: 'main > div.product-grid' },
  })
  emitVital({
    id: 'v1-lcp',
    name: 'LCP',
    value: 3200,
    rating: 'needs-improvement',
    navigationType: 'navigate',
    attribution: { target: 'img.hero-cover' },
  })
  const recent = sdk.snapshot().recent
  assert.equal(recent.find(item => item.metric === 'CLS')?.attribution.target, undefined)
  assert.equal(recent.find(item => item.metric === 'LCP')?.attribution.target, undefined)

  // LoAF invoker URL must strip origin and query/hash tokens.
  const loafObserver = f.observers.find(item => item.options.type === 'long-animation-frame')
  loafObserver.callback({
    getEntries: () => [{
      startTime: 0,
      duration: 90,
      blockingDuration: 40,
      scripts: [{ duration: 70, sourceURL: 'https://example.test/assets/app.js?t=1', invoker: 'https://example.test/api/auth?token=secret#x' }],
    }],
  })
  const loafEvent = sdk.snapshot().recent.at(-1)
  assert.equal(loafEvent.attribution.invoker, '/api/auth')
  assert.equal(JSON.stringify(loafEvent).includes('secret'), false)

  // Sleep-inflated HTTP durations (> 300000ms) must be discarded.
  assert.equal(sdk.recordHttp({ path: '/api/terax/catalog', durationMs: 45_000_000 }), false)
  assert.equal(sdk.recordHttp({ path: '/api/terax/catalog', durationMs: 300_001 }), false)
  assert.equal(sdk.recordHttp({ path: '/api/terax/catalog', durationMs: 1200 }), true)
  sdk.dispose()

  // Unsupported endpoint protocol must be rejected on flush.
  const bad = f.sdk({ endpoint: 'javascript:alert(1)' })
  bad.record('action', 200)
  assert.equal(await bad.flush(), false)
  assert.equal(bad.snapshot().transportFailures, 1)
  bad.dispose()
})
