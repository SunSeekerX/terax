import { storage, AuthKeys } from '@/shared/libs/storage/index.js'

const CSRF_COOKIE_NAME = 'terax_csrf_token'
let legacyPurged = false

function purgeLegacyStoredToken() {
  if (legacyPurged) return
  legacyPurged = true
  try {
    storage.remove(AuthKeys.adminToken)
  } catch {
    // ignore storage errors
  }
}

export function getCsrfToken() {
  purgeLegacyStoredToken()
  if (typeof document === 'undefined' || !document.cookie) return ''
  const pairs = document.cookie.split(';')
  for (const raw of pairs) {
    const idx = raw.indexOf('=')
    if (idx === -1) continue
    const name = raw.slice(0, idx).trim()
    if (name === CSRF_COOKIE_NAME) {
      try {
        return decodeURIComponent(raw.slice(idx + 1).trim())
      } catch {
        return raw.slice(idx + 1).trim()
      }
    }
  }
  return ''
}

// 管理员 JWT 仅由后端通过 HttpOnly Cookie（terax_admin_token）管理，前端永不读写或落盘 JWT。
// getToken() 返回本次登录会话的 CSRF 令牌指纹，仅用于判断已登录态与检测会话切换。
export function getToken() {
  return getCsrfToken()
}

export function setToken() {
  purgeLegacyStoredToken()
  return getCsrfToken()
}

export function removeToken() {
  try {
    storage.remove(AuthKeys.adminToken)
  } catch {
    // ignore storage errors
  }
  if (typeof document !== 'undefined') {
    const secure = typeof location !== 'undefined' && location.protocol === 'https:' ? '; Secure' : ''
    document.cookie = `${CSRF_COOKIE_NAME}=; Path=/; Max-Age=0; SameSite=Lax${secure}`
  }
}

function hasControlChars(str) {
  for (let i = 0; i < str.length; i++) {
    const code = str.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) return true
  }
  return false
}

// 严格收敛管理端登录/故障恢复跳转目标，阻止开放重定向、协议相对 URL（//evil）与登录死循环。
export function sanitizeAdminRedirect(raw, fallback = '/admin/dashboard') {
  if (typeof raw !== 'string') return fallback
  const target = raw.trim()
  if (!target || target.length > 512) return fallback
  if (!target.startsWith('/admin') || target.startsWith('//') || target.includes('\\')) return fallback
  if (hasControlChars(target)) return fallback
  if (target === '/admin/login' || target.startsWith('/admin/login?') || target.startsWith('/admin/login#')) {
    return fallback
  }
  if (target === '/admin/backend_error' || target.startsWith('/admin/backend_error?')) {
    return fallback
  }
  try {
    const base = typeof location !== 'undefined' ? location.origin : 'https://terax.invalid'
    const parsed = new URL(target, base)
    if (parsed.origin !== base || !parsed.pathname.startsWith('/admin')) return fallback
    return parsed.pathname + parsed.search + parsed.hash
  } catch {
    return fallback
  }
}
