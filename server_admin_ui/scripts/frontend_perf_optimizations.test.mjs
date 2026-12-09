import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { registerHooks } from 'node:module'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { iconifySubsetPlugin } from './iconify_subset_plugin.js'

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const srcDirUrl = pathToFileURL(path.join(rootDir, 'src') + path.sep).href
const envFileUrl = pathToFileURL(path.join(rootDir, 'src', 'shared', 'libs', 'env.js')).href
const stubEnvUrl = 'virtual:test-env'
const stubFileSaverUrl = 'virtual:test-file-saver'

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === 'file-saver') return { url: stubFileSaverUrl, shortCircuit: true }
    if (specifier.startsWith('@/')) {
      const target = new URL(specifier.slice(2), srcDirUrl).href
      if (target === envFileUrl) return { url: stubEnvUrl, shortCircuit: true }
      return nextResolve(target, context)
    }
    const resolved = nextResolve(specifier, context)
    if (resolved?.url === envFileUrl) return { url: stubEnvUrl, shortCircuit: true }
    return resolved
  },
  load(url, context, nextLoad) {
    if (url === stubFileSaverUrl) {
      return { format: 'module', shortCircuit: true, source: 'export const saveAs = () => {};' }
    }
    if (url === stubEnvUrl) {
      return {
        format: 'module',
        shortCircuit: true,
        source:
          'export const isDevelopment = false; export const loadPerformanceDebugPanel = null; export const env = { isDev: false, isProd: true, bizTimezone: "Asia/Shanghai", performanceEnabled: false };',
      }
    }
    return nextLoad(url, context)
  },
})

const { createHttp, normalizeNonJsonText } = await import('../src/shared/libs/http.js')
const { shouldIgnoreClientNoise } = await import('../src/shared/libs/client_error_reporter.js')
const { sha256Hex } = await import('../src/shared/libs/lib.js')

test('pure-JS sha256Hex matches Node crypto SHA-256 across empty, ASCII, Unicode, and multi-block inputs', () => {
  for (const sample of ['', 'abc', 'terax-device-id-测试-🚀', 'a'.repeat(55), 'a'.repeat(56), 'a'.repeat(64), 'x'.repeat(1024), 123456]) {
    const expected = createHash('sha256').update(String(sample), 'utf8').digest('hex')
    assert.equal(sha256Hex(sample), expected)
  }
})

test('normalizeNonJsonText compacts Cloudflare/gateway HTML error pages into concise messages', () => {
  const html = '<!DOCTYPE html><html><head><title>520: Web server is returning an unknown error</title></head><body>huge body</body></html>'
  assert.equal(normalizeNonJsonText(html, 520, 'text/html; charset=utf-8'), 'HTTP 520 (520: Web server is returning an unknown error)')
  assert.equal(normalizeNonJsonText('<html><body>oops</body></html>', 502, ''), 'HTTP 502 (HTML 响应)')
  assert.equal(normalizeNonJsonText('plain error', 500, 'text/plain'), 'plain error')
})

test('createHttp sets status 408 on body-phase timeout and compacts HTML 520 responses', async () => {
  const origFetch = globalThis.fetch
  try {
    globalThis.fetch = async () => ({
      ok: false,
      status: 520,
      headers: new Headers({ 'content-type': 'text/html; charset=utf-8' }),
      text: async () => '<!DOCTYPE html><html><head><title>520: Origin Error</title></head><body>...</body></html>',
    })
    const req = createHttp({ baseURL: 'https://example.test/api', timeout: 5000 })
    const htmlRes = await req({ url: '/probe', reportError: false })
    assert.equal(htmlRes.code, 520)
    assert.equal(htmlRes.msg, 'HTTP 520 (520: Origin Error)')

    globalThis.fetch = async (_url, init) => ({
      ok: true,
      status: 200,
      headers: new Headers({ 'content-type': 'application/json' }),
      text: () =>
        new Promise((_resolve, reject) => {
          init.signal.addEventListener('abort', () => {
            const abortErr = new Error('The operation was aborted')
            abortErr.name = 'AbortError'
            reject(abortErr)
          })
        }),
    })
    // reportNetworkError: false 必须覆盖 body 阶段超时(不触发 reportClientError), 且返回 code=408 / abortType=timeout
    const timeoutRes = await req({ url: '/slow-body', timeout: 25, reportNetworkError: false })
    assert.equal(timeoutRes.code, 408)
    assert.equal(timeoutRes.abortType, 'timeout')
  } finally {
    globalThis.fetch = origFetch
  }
})

test('shouldIgnoreClientNoise suppresses third-party CF beacon, WeChat WebView, and extension errors', () => {
  assert.equal(shouldIgnoreClientNoise({ resource: true, path: 'https://static.cloudflareinsights.com/beacon.min.js/v1' }), true)
  assert.equal(shouldIgnoreClientNoise({ resource: true, path: 'https://example.com/cdn-cgi/rum/beacon.min.js' }), true)
  assert.equal(shouldIgnoreClientNoise({ message: "TypeError: Cannot read properties of undefined (reading 'weixinPostMessageHandlers')" }), true)
  assert.equal(shouldIgnoreClientNoise({ message: 'Failed to connect to MetaMask' }), true)
  assert.equal(shouldIgnoreClientNoise({ filename: 'chrome-extension://nkbihfbeogaeaoehlefnkodbefgpgknn/scripts/inpage.js', message: 'boom' }), true)
  assert.equal(shouldIgnoreClientNoise({ resource: true, path: 'https://challenges.cloudflare.com/turnstile/v0/api.js' }), false)
  assert.equal(shouldIgnoreClientNoise({ message: 'Real application bug', filename: 'https://example.com/assets/app.js' }), false)
})

test('iconifySubsetPlugin builds compact non-empty subsets for client and admin', () => {
  const plugin = iconifySubsetPlugin({ rootDir })
  const clientId = plugin.resolveId('virtual:client-lucide-icons')
  const adminId = plugin.resolveId('virtual:admin-preloaded-icons')
  assert.ok(clientId && adminId)
  const clientCode = plugin.load(clientId)
  const adminCode = plugin.load(adminId)
  const clientJson = JSON.parse(clientCode.replace(/^export default /, ''))
  const adminJson = JSON.parse(adminCode.replace(/^export default /, ''))
  assert.equal(clientJson.prefix, 'lucide')
  assert.ok(Object.keys(clientJson.icons).length > 10 && Object.keys(clientJson.icons).length < 500)
  assert.ok(Array.isArray(adminJson) && adminJson.length >= 1)
  assert.ok(clientCode.length < 180_000, `client subset unexpectedly large: ${clientCode.length} bytes`)
  assert.ok(adminCode.length < 250_000, `admin subset unexpectedly large: ${adminCode.length} bytes`)
})
