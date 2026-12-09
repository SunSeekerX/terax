import { ref } from 'vue'

import { BACKEND_UNAVAILABLE_STATUSES } from './http_status.js'
import { createClientRequestId, reportApiError, reportFetchApiError } from './client_error_reporter.js'
import { captureFrontendContext, recordFrontendHttp } from './frontend_observability.js'

// 整站故障态:admin 与 client 各持一份.两侧后端选择彼此独立(backendId / clientBackendId),
// 且蒙层实现不同(admin 用 Element Plus,client 禁用改自造玻璃件),同一 ref 会导致
// admin 后端挂了把 client 页也糊上蒙层(反之亦然).二者共用下面的判定纯函数.
export const backendUnavailable = ref(false)
export const clientBackendUnavailable = ref(false)

// 判断错误是否属于后端不可用,是则拉起蒙层并返回 true
// 适用于 el-upload,download 等绕过 request.js 拦截器的场景
export const checkBackendUnavailable = (err, options = {}) => {
  const status = err?.status || err?.response?.status
  const code = err?.code
  // DEC_20260727_131337 本集合[有意不含]529(CLIENT_RETRYABLE_STATUS):529 表示"后端活着,只是这次失败可重试",
  // 与 502/503/504 的"这台后端不可用"语义相反,加进来会把一次上游繁忙误报成整站故障并糊上蒙层.审查勿"顺手补齐"
  if (
    options.criticalBackend &&
    (BACKEND_UNAVAILABLE_STATUSES.includes(status) || code === 'ERR_NETWORK' || code === 'ECONNABORTED')
  ) {
    backendUnavailable.value = true
    return true
  }
  // el-upload 的 err 可能是 UploadAjaxError,message 含 Network Error / timeout
  const msg = err?.message || ''
  if (msg === 'Network Error' || msg.includes('timeout')) {
    backendUnavailable.value = true
    return true
  }
  return false
}

// ========== 故障判定(两侧共用) ==========

// 网关/不可用类 HTTP 状态:502/504 真故障,503 可能是维护中.
// DEC_20260727_131337 529 有意不在集合内;tolerate503 只兜 nginx/上游真 503.
const HARD_GATEWAY_STATUS = new Set([502, 504])
const GATEWAY_STATUS = new Set([502, 503, 504])

// http.js 失败态约定:res 为 null 时 json = { code, msg, abortType },code 408=超时/取消,0=网络层失败(DNS/拒连/CORS).
// abortType==='abort' 是调用方主动取消(切页/中断按钮),绝不能判成故障--否则用户点一次"停止"就糊蒙层.
export const isTransportFailure = (json) => json?.abortType === 'timeout' || json?.code === 0

// 有响应但状态码属网关类
export const isGatewayStatus = (status) => GATEWAY_STATUS.has(status)
// 只认无歧义的网关故障(不含 503):给"503 可能只是维护中"的调用面用
export const isHardGatewayStatus = (status) => HARD_GATEWAY_STATUS.has(status)

// ========== 请求闸门(client 侧统一接入) ==========

// 故障态期间返回的占位结果:形状与各 onResponse 的失败态一致({code,msg,data:null}),调用方原有守卫即可处理.
// 不弹 toast--整站原因由蒙层统一表达,逐个接口报错只会刷屏
const gatedResult = () => ({ code: 503, msg: undefined, data: null, error: { message: undefined } })

// 判定一次请求的返回值是否代表整站故障.只看各 onResponse 归一化后的 { code, abortType }:
// - code 0 / abortType timeout:传输层没拿到响应(DNS/拒连/CORS/超时)
// - 502/504:反代拿不到后端;503:后端自身不可用
// 非普通对象(Blob / 原始 Response)与业务错误码(4xx/500/601)一律不算--那是单接口问题不是整站问题
const isSiteFailure = (result) => {
  if (!result || typeof result !== 'object' || typeof result.code !== 'number') return false
  return isTransportFailure(result) || isGatewayStatus(result.code)
}

// 故障态短路请求,正常态按返回值置位;SSE 与 detect=false 旁路不参与判定.
export const gateHttp =
  (http, flag, { detect = true } = {}) =>
  async (config) => {
    if (config.responseType === 'response') return http(config)
    if (flag.value) return gatedResult()
    const result = await http(config)
    if (detect && config.background !== true && isSiteFailure(result)) flag.value = true
    return result
  }

// 请求目标是否本站同源(chat/agent 可能打本站或用户自填第三方 URL).
// 第三方失败不糊整站蒙层.相对路径同源;绝对 URL 比 origin,解析失败按非本站.
export const isSameOriginUrl = (url) => {
  try {
    const target = typeof Request !== 'undefined' && url instanceof Request ? url.url : String(url ?? '')
    return new URL(target, location.href).origin === location.origin
  } catch {
    return false
  }
}

// 原生 fetch 故障闸门:短路抛错,按 status 置位;sameOriginOnly/tolerate503 控制旁路与 503 放过.
export const gateFetch =
  (flag, { detect = true, sameOriginOnly = false, tolerate503 = false } = {}) =>
  async (url, init) => {
    if (sameOriginOnly && !isSameOriginUrl(url)) return fetch(url, init)
    if (flag.value) throw new Error('backend unavailable')
    const started = performance.now()
    const performanceContext = captureFrontendContext()
    const trusted = isSameOriginUrl(url)
    const request = typeof Request !== 'undefined' && url instanceof Request ? url : null
    const requestUrl = request?.url ?? String(url)
    const method = init?.method ?? request?.method ?? 'GET'
    const headers = new Headers(init?.headers !== undefined ? init.headers : request?.headers)
    const requestId = headers.get('X-Client-Request-Id') ?? createClientRequestId()
    if (trusted) headers.set('X-Client-Request-Id', requestId)
    try {
      const res = await fetch(url, { ...init, headers })
      if (trusted) recordFrontendHttp({ ...performanceContext, method, path: requestUrl, status: res.status, requestId,
        traceId: res.headers.get('X-Relay-Trace-Id'), phase: 'headers', durationMs: performance.now() - started })
      if (trusted && !res.ok) {
        reportFetchApiError(res, { method, path: requestUrl, clientRequestId: requestId, durationMs: performance.now() - started, metadata: { transport: 'fetch', phase: 'response_headers' } })
      }
      const isFailure = tolerate503 ? isHardGatewayStatus(res.status) : isGatewayStatus(res.status)
      if (detect && isFailure) flag.value = true
      return res
    } catch (e) {
      if (trusted) recordFrontendHttp({ ...performanceContext, method, path: requestUrl, status: e?.name === 'TimeoutError' ? 408 : 0,
        requestId, phase: e?.name === 'AbortError' ? 'cancelled' : 'error', durationMs: performance.now() - started })
      if (trusted && e?.name !== 'AbortError') {
        reportApiError({ method, path: requestUrl, status: e?.name === 'TimeoutError' ? 408 : 0, clientRequestId: requestId, durationMs: performance.now() - started, error: e, metadata: { transport: 'fetch', phase: 'request' } })
      }
      // AbortError 是调用方主动取消(切页/中断),不是故障;其余(拒连/DNS/CORS/超时)才算
      if (detect && e?.name !== 'AbortError') flag.value = true
      throw e
    }
  }
