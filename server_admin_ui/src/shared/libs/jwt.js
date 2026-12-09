// JWT 客户端工具: 仅解码 payload, 不做校验(校验在后端)

// 解出 JWT payload 的 exp(毫秒时间戳); 解不出返回 0(外部 token, 边界容错)
export const decodeJwtExpMs = (token) => {
  try {
    const seg = (token || '').split('.')[1]
    if (!seg) return 0
    const b64 = seg.replace(/-/g, '+').replace(/_/g, '/')
    const payload = JSON.parse(atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4)))
    return payload.exp ? payload.exp * 1000 : 0
  } catch (e) {
    console.error(e)
    return 0
  }
}

// 入口守卫 fail-closed: 必须解出未过期的 exp 才放行.
// 解不出 / 无 exp / 已过期一律无效(本站 JWT 签发必带 exp).
// 只解码 payload, 不验签名; 签名错误与服务端撤销仍由后端 401 判定
export const isTokenLive = (token) => {
  if (!token) return false
  const expMs = decodeJwtExpMs(token)
  return expMs > Date.now()
}
