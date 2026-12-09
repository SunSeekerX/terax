// 公开页面请求(无需登录,不会 reject,且不带 token/不做 401 跳登录副作用)
import { createHttp, httpErrorMessage } from '@/shared/libs/http.js'

import { getBaseApi } from '@/shared/libs/backend_config.js'
import { clientBackendUnavailable, gateHttp } from '@/shared/libs/backend_state.js'

const createOnResponse = (fallbackMsg) => (res, json) => {
  if (!res) return json
  if (!res.ok) {
    const message = httpErrorMessage(json) || fallbackMsg
    return {
      code: res.status,
      msg: message,
      data: null,
      error: json.error || { message },
    }
  }
  return json
}

const request = createHttp({ baseURL: getBaseApi, timeout: 30000, onResponse: createOnResponse('请求失败') })

export default request

// 公开请求工厂: 指定 baseURL 的匿名请求实例.用于 @Public() 接口(如 web3 nonce/login 匿名登录链),
// 与 createAuthRequest 隔离--不注入 token,401 不清 token 不跳登录页, 避免匿名登录链被鉴权副作用误杀
// gated: 套 client 故障闸门(默认开).本工厂只服务 client 页面, 故绑 clientBackendUnavailable
// fallbackMsg: 响应体无错误文案时的回退(默认 '请求失败'; 显式传 undefined 则保留 undefined 交由调用方 i18n 回落)
export const createPublicRequest = (options = {}) => {
  const { getBase = getBaseApi, gated = true } = options
  const fallbackMsg = 'fallbackMsg' in options ? options.fallbackMsg : '请求失败'
  const http = createHttp({ baseURL: getBase, timeout: 30000, onResponse: createOnResponse(fallbackMsg) })
  return gated ? gateHttp(http, clientBackendUnavailable) : (config) => http(config)
}
