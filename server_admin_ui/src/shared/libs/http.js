// 基于原生 fetch 的请求封装,替代 axios
// 配置接口:{ url, method, params, data, headers, timeout, responseType }
import { createClientRequestId, reportApiError, reportFetchApiError } from './client_error_reporter.js'
import { captureFrontendContext, recordFrontendHttp } from './frontend_observability.js'

// 后端业务错误的三种响应形状,列表校验消息保留为可读文本.
export const httpErrorMessage = (body) => {
  for (const value of [body?.msg, body?.message, body?.error?.message, body?.error]) {
    if (typeof value === 'string' && value.trim()) return value
    if (Array.isArray(value)) {
      const messages = value.filter((item) => typeof item === 'string' && item.trim())
      if (messages.length) return messages.join('\n')
    }
  }
  return undefined
}

const HTML_PREFIX_RE = /^\s*(?:<!doctype\s+html|<html[\s>])/i
const HTML_TITLE_RE = /<title[^>]*>([^<]{1,200})<\/title>/i

// 网关/CDN 拦截返回的 HTML 错误页收口为短摘要,避免整页 HTML 落入业务消息与错误观测日志.
export const normalizeNonJsonText = (text, status, contentType = '') => {
  const raw = String(text ?? '')
  const isHtml = String(contentType ?? '').toLowerCase().includes('text/html') || HTML_PREFIX_RE.test(raw)
  if (!isHtml) return raw
  const titleMatch = raw.match(HTML_TITLE_RE)
  const title = titleMatch ? titleMatch[1].replace(/\s+/g, ' ').trim().slice(0, 120) : ''
  return title ? `HTTP ${status} (${title})` : `HTTP ${status} (HTML 响应)`
}

const defaultSerializeParams = (params) => {
  const entries = Object.entries(params).filter(([, v]) => v != null)
  return entries.length ? new URLSearchParams(entries).toString() : ''
}

export const createHttp =
  ({ baseURL, timeout = 30000, serializeParams, onRequest, onResponse } = {}) =>
  async (config) => {
    const {
      url,
      method = 'GET',
      params,
      data,
      headers: rawHeaders = {},
      timeout: reqTimeout,
      responseType,
      signal,
    } = config
    const base = typeof baseURL === 'function' ? baseURL() : baseURL || ''
    const requestStartedAt = performance.now()
    const performanceContext = captureFrontendContext()
    const durationParts = {}
    let performancePhase = 'complete'
    let performanceStatus = 0
    let phase = 'request'
    let response = null
    let reported = false

    let fullUrl = base + url
    if (params) {
      const serialize = serializeParams || defaultSerializeParams
      const qs = serialize(params)
      if (qs) fullUrl += (fullUrl.includes('?') ? '&' : '?') + qs
    }

    // 分离配置标记和真实请求头
    const configFlags = {}
    const headers = {}
    const reservedFlags = new Set(['isToken', 'repeatSubmit'])
    for (const [k, v] of Object.entries(rawHeaders)) {
      if (reservedFlags.has(k)) configFlags[k] = v
      else headers[k] = v
    }

    // 请求体（默认同源携带 HttpOnly Cookie，绝不向跨源泄露凭证）
    const init = { method, headers, credentials: config.credentials ?? 'same-origin' }
    let clientRequestId = createClientRequestId()
    const providedRequestId = Object.entries(headers).find(([name]) => name.toLowerCase() === 'x-client-request-id')?.[1]
    if (providedRequestId) clientRequestId = providedRequestId
    else headers['X-Client-Request-Id'] = clientRequestId
    if (data && method !== 'GET') {
      if (data instanceof FormData) {
        init.body = data
      } else if (typeof data === 'string') {
        init.body = data
        if (!headers['Content-Type']) headers['Content-Type'] = 'application/x-www-form-urlencoded'
      } else {
        init.body = JSON.stringify(data)
        if (!headers['Content-Type']) headers['Content-Type'] = 'application/json'
      }
    }

    if (onRequest) onRequest(config, init, configFlags)

    // 超时控制 + 外部取消
    const controller = new AbortController()
    let timedOut = false
    const responseTimeout = reqTimeout ?? timeout
    const timer = responseTimeout === 0 ? undefined : setTimeout(() => { timedOut = true; controller.abort(new DOMException('timeout', 'TimeoutError')) }, responseTimeout)
    // 原始 Response 返回后正文仍在读取,用户取消必须贯穿整个 fetch 生命周期.
    // 原生组合信号无需手动解绑监听;请求阶段的总超时仍可在收到响应头后单独解除.
    init.signal = signal ? AbortSignal.any([controller.signal, signal]) : controller.signal
    const reportFailure = (json, error, preview = false) => {
      if (response?.status === 304 && !error) return
      // reportNetworkError: false 供后台轮询使用: 断网/超时(含 body 读取阶段超时)不上报, 已收到的完整 4xx/5xx 与业务错误照常上报
      if (error && config.reportNetworkError === false) return
      if (reported || config.reportError === false || url.endsWith('/monitor/observability/client-errors') || error?.name === 'AbortError') return
      reported = true
      const status = error ? (error.name === 'TimeoutError' ? 408 : 0) : (response?.status ?? 0)
      const message = error?.message ?? json?.msg ?? json?.message ?? json?.error?.message ?? ('HTTP ' + status + ' ' + (response?.statusText ?? ''))
      const input = {
        method, path: fullUrl, status, code: Number.isInteger(json?.code) ? json.code : undefined,
        message: Array.isArray(message) ? message.join('\n') : message, error, clientRequestId,
        traceId: response?.headers.get('X-Relay-Trace-Id') ?? json?.error?.trace_id ?? json?.trace_id,
        durationMs: performance.now() - requestStartedAt,
        metadata: { phase, timeoutMs: reqTimeout ?? timeout, transport: 'fetch', reason: json?.error?.code },
      }
      if (preview) reportFetchApiError(response, input)
      else reportApiError(input)
    }

    try {
      const res = await fetch(fullUrl, init)
      response = res
      performanceStatus = res.status
      durationParts.headers = performance.now() - requestStartedAt
      phase = 'response_body'

      // 原始 Response(流式/SSE 场景):显式移交,收到 header 即切独立 idle 生命周期,不被整体 timeout 误杀(finally 会清 timer,流由调用方自管)[AUDIT-046]
      if (responseType === 'response') {
        performancePhase = 'headers'
        if (!res.ok) reportFailure(undefined, undefined, true)
        return res
      }

      // 二进制响应:body 读取纳入同一 try 并 await -- timer 覆盖整个 body 消费,防"有头无 body"永久挂起;await 让 body rejection 落入本 catch 而非逃逸 [AUDIT-046]
      if (responseType === 'blob' || responseType === 'arraybuffer') {
        if (!res.ok && onResponse) {
          const errText = await res.text().catch(() => '')
          let errJson
          try {
            errJson = JSON.parse(errText)
          } catch {
            errJson = { code: res.status, data: null, msg: normalizeNonJsonText(errText, res.status, res.headers?.get('content-type')) || res.statusText }
          }
          reportFailure(errJson)
          return onResponse(res, errJson, config)
        }
        if (!res.ok) reportFailure()
        return responseType === 'blob' ? await res.blob() : await res.arrayBuffer()
      }

      const text = await res.text()
      durationParts.body = performance.now() - requestStartedAt - durationParts.headers
      const parseStartedAt = performance.now()
      let json
      try {
        json = JSON.parse(text)
      } catch {
        json = { code: res.status, data: null, msg: normalizeNonJsonText(text, res.status, res.headers?.get('content-type')) }
      }
      durationParts.parse = performance.now() - parseStartedAt

      const businessFailure = Number.isInteger(json?.code) && json.code >= 400
      if (res.status >= 400 || businessFailure) performancePhase = 'error'
      if (!res.ok || businessFailure) reportFailure(json)
      if (onResponse) return onResponse(res, json, config)
      return json
    } catch (e) {
      const isTimeout = timedOut || e.name === 'TimeoutError'
      const isAbort = !isTimeout && (signal?.aborted || e.name === 'AbortError')
      performancePhase = isAbort ? 'cancelled' : 'error'
      performanceStatus = isTimeout ? 408 : 0
      if (!isAbort) reportFailure(undefined, isTimeout ? new DOMException('请求超时', 'TimeoutError') : e)
      if (responseType === 'response') throw e
      const status = isAbort || isTimeout ? 408 : 0
      const msg = isAbort ? '请求已取消' : isTimeout ? '请求超时' : '请求失败'
      const result = { code: status, data: null, msg, abortType: isAbort ? 'abort' : isTimeout ? 'timeout' : undefined }
      if (onResponse) return onResponse(null, result, config)
      return result
    } finally {
      // 直到 body(text/blob/arraybuffer) 读完或出错才清 timer:SSE(responseType==='response')经 return 也走 finally 清,之后流由调用方独立管理 [AUDIT-046]
      clearTimeout(timer)
      if (config.performance !== false) recordFrontendHttp({
        ...performanceContext, path: fullUrl, method, status: performanceStatus,
        performancePath: config.performancePath,
        phase: performancePhase, durationMs: performance.now() - requestStartedAt,
        durationParts, requestId: clientRequestId, traceId: response?.headers.get('X-Relay-Trace-Id'),
      })
    }
  }
