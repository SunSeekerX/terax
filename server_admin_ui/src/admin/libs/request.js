// src/utils/request.js
import { ElNotification, ElMessage, ElLoading } from 'element-plus'
import { saveAs } from 'file-saver'

import { createHttp } from '@/shared/libs/http.js'
import { getCsrfToken, sanitizeAdminRedirect } from '@/admin/libs/auth.js'
import { confirmBool } from '@/admin/libs/modal.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { tansParams, blobValidate } from '@/admin/libs/utils.js'
import { backendUnavailable } from '@/shared/libs/backend_state.js'
import { BACKEND_UNAVAILABLE_STATUSES } from '@/shared/libs/http_status.js'

const errorCode = {
  401: '认证失败,无法访问系统资源',
  403: '当前操作没有权限',
  404: '访问资源不存在',
  default: '系统未知错误,请反馈给管理员',
}

let downloadLoadingInstance
export let isRelogin = { show: false }

// 401 登出处理器 - 由 store/index.js 加载时通过 setReloginHandler 注入(传输层不感知 store,消除 request->store 循环依赖)
let reloginHandler = null
export const setReloginHandler = (handler) => {
  reloginHandler = handler
}

export const triggerRelogin = async () => {
  if (isRelogin.show) return
  isRelogin.show = true
  const ok = await confirmBool('登录状态已过期,您可以继续留在该页面,或者重新登录', {
    title: '系统提示',
    confirmButtonText: '重新登录',
    cancelButtonText: '取消',
  })
  isRelogin.show = false
  if (!ok) return
  await reloginHandler()
  const fullPath = window.location.pathname + window.location.search + window.location.hash
  const safeRedirect = sanitizeAdminRedirect(fullPath, '')
  location.href = !safeRedirect || fullPath.startsWith('/admin/login')
    ? '/admin/login'
    : '/admin/login?redirect=' + encodeURIComponent(safeRedirect)
}

// tansParams 去掉末尾 &
const serializeParams = (params) => tansParams(params).slice(0, -1)

const httpOptions = {
  timeout: 120000,
  serializeParams,
  onRequest: (config, init, configFlags) => {
    // 会话凭据仅走同源 HttpOnly Cookie；写请求附加 Double-Submit CSRF Token 头
    init.credentials = 'same-origin'
    const upperMethod = String(init.method || 'GET').toUpperCase()
    const isWrite = upperMethod !== 'GET' && upperMethod !== 'HEAD' && upperMethod !== 'OPTIONS'
    if (configFlags.isToken !== false && isWrite) {
      const csrf = getCsrfToken()
      if (csrf) init.headers['X-CSRF-Token'] = csrf
    }
    // Server-Timing 标记:本客户端所有请求均来自 Admin UI,后端据此头(默认关的开关下)采集 DB/redis/依赖耗时并回 Server-Timing 头
    init.headers['X-Admin-UI-Request'] = '1'
  },
  onResponse: (res, json, config) => {
    // 本封装永不 reject.失败默认返回 null(调用方用 if (!res) / res?.code === 200 守卫);
    // returnErrorBody: true 时失败返回错误体 { code, msg, data:null };silent: true 不弹全局错误提示.
    // 401 重登录,backendUnavailable 整站故障判定是全局副作用,不受 silent 抑制.
    const silent = config?.silent === true
    // criticalBackend: 关键初始化请求(getInfo/getRouters).任何非 401 失败都置整站故障态, 保留 token 交由路由守卫跳后端错误页(只有明确 401/会话失效才登出)
    const critical = config?.criticalBackend === true
    const errorReturn = config?.returnErrorBody ? json : null
    if (!res) {
      // 网络异常/超时
      if (json.code === 408) {
        if (!silent) ElMessage({ message: '系统接口请求超时', type: 'error', duration: 5000 })
        if (critical) backendUnavailable.value = true
      } else if (config?.background !== true) {
        backendUnavailable.value = true
      }
      return errorReturn
    }
    const status = res.status
    // ETag/304:命中协商缓存(304 空体)直接 resolve code:304,调用方据此跳过更新(不走 !res.ok 报错分支)
    if (status === 304) return { code: 304, data: null, etag: res.headers.get('etag') }
    // 后端不可用: 仅由调用点显式声明 criticalBackend 的请求参与整站故障判定
    // DEC_20260727_131337 本集合[有意不含]529(CLIENT_RETRYABLE_STATUS):529 表示"后端活着,只是这次失败可重试",
    // 与 502/503/504 的"这台后端不可用"语义相反,加进来会把一次上游繁忙误报成整站故障并糊上蒙层.审查勿"顺手补齐"
    if (BACKEND_UNAVAILABLE_STATUSES.includes(status) && critical) {
      backendUnavailable.value = true
      return errorReturn
    }
    // HTTP 401
    if (status === 401) {
      triggerRelogin()
      return errorReturn
    }
    // HTTP 400 验证错误
    if (status === 400) {
      const msg = Array.isArray(json.msg) ? json.msg.join('\n') : json.msg
      if (!silent) ElMessage({ message: msg, type: 'error', duration: 5000 })
      if (critical) backendUnavailable.value = true
      return errorReturn
    }
    // 非 2xx 其他错误
    if (!res.ok) {
      const msg = json.msg || `系统接口${status}异常`
      if (!silent) ElMessage({ message: msg, type: 'error', duration: 5000 })
      if (critical) backendUnavailable.value = true
      return errorReturn
    }
    // 业务状态码
    const code = json.code || 200
    const msg = errorCode[code] || json.msg || errorCode['default']
    if (code === 401) {
      triggerRelogin()
      return errorReturn
    }
    // 非 200 业务错误: 关键初始化请求置整站故障态(保留 token)
    if (code !== 200 && critical) backendUnavailable.value = true
    if (code === 500) {
      if (!silent) ElMessage({ message: msg, type: 'error' })
      return errorReturn
    }
    if (code === 601) {
      if (!silent) ElMessage({ message: msg, type: 'warning' })
      return errorReturn
    }
    if (code !== 200) {
      if (!silent) ElNotification.error({ title: msg })
      return errorReturn
    }
    // 透传 ETag 响应头供轮询协商缓存(仅有该头时附加,不污染普通响应)
    const etag = res.headers.get('etag')
    if (etag) json.etag = etag
    return json
  },
}

const rawService = createHttp({ baseURL: getBaseApi, ...httpOptions })

// 整站故障态(蒙层已弹出)期间短路请求:各页自身的轮询定时器仍在跑,放行只是持续打必然失败的请求(刷失败日志/占连接/拖慢恢复后的首屏).
// 恢复探测由 backend_error 蒙层用裸 fetch 独立进行(不经本封装),故不受短路影响;蒙层探测到恢复即清 backendUnavailable,闸门自动放开.
// 返回形状与失败态一致(默认 null / returnErrorBody 给错误体),调用方原有守卫即可处理;不弹提示--原因由蒙层统一表达.
// 例外 responseType==='response'(SSE/流式测试):调用方按 Response 语义消费,返回 null 会炸,且这类请求全是用户手动触发(已被蒙层挡住)
const gatedResult = (config) => (config.returnErrorBody ? { code: 503, data: null, msg: '后端不可用' } : null)
const isGated = (config) => backendUnavailable.value && config.responseType !== 'response'

export const service = (config) => (isGated(config) ? Promise.resolve(gatedResult(config)) : rawService(config))

const request = (config) => service(config)

request.get = (url, config) => request({ url, method: 'GET', ...config })
request.post = (url, data, config) => request({ url, method: 'POST', data, ...config })
request.put = (url, data, config) => request({ url, method: 'PUT', data, ...config })
request.delete = (url, config) => request({ url, method: 'DELETE', ...config })

// 业务 http_api 统一入口: 传输层失败已返回 null/错误体, 这里只兜住意外异常, 返回可按 code 判定的失败体
export const safeRequest = (config) =>
  request(config).catch((error) => {
    console.error('[request]', config.method ?? 'GET', config.url, error)
    return { code: 500, msg: error?.message ?? String(error), data: null }
  })

// 通用下载方法
export const download = (url, params, filename, config) => {
  downloadLoadingInstance = ElLoading.service({ text: '正在下载数据,请稍候', background: 'rgba(0, 0, 0, 0.7)' })
  return service({
    url,
    method: 'POST',
    data: tansParams(params),
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    responseType: 'blob',
    returnErrorBody: true, // 失败时让 onResponse 返回错误体 { code, msg } 而非 null,便于提示后端真实 msg
    ...config,
  })
    .then(async (data) => {
      if (data instanceof Blob) {
        if (blobValidate(data)) {
          saveAs(new Blob([data]), filename)
        } else {
          // HTTP 200 但返回 JSON 错误体(as blob)
          const rspObj = JSON.parse(await data.text())
          ElMessage.error(errorCode[rspObj.code] || rspObj.msg || errorCode['default'])
        }
      } else {
        // 非 2xx / 网络异常:onResponse 返回错误体对象 { code, msg }(失败默认 null 时兜底通用提示)
        ElMessage.error((data && (errorCode[data.code] || data.msg)) || errorCode['default'])
      }
      downloadLoadingInstance.close()
    })
    .catch((r) => {
      console.error(r)
      if (!backendUnavailable.value) {
        ElMessage.error('下载文件出现错误,请联系管理员!')
      }
      downloadLoadingInstance.close()
    })
}

export default request
