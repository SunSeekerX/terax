/**
 * 严格判断 url 是否为合法的 http 或 https URL（禁止 javascript: / 子串拼接绕过）
 * @param {string} url
 * @returns {Boolean}
 */
export function isHttp(url) {
  if (typeof url !== 'string') return false
  const trimmed = url.trim()
  if (!/^https?:\/\//i.test(trimmed)) return false
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

/**
 * 判断 path 是否为外链（仅允许 http / https / mailto / tel）
 * @param {string} path
 * @returns {Boolean}
 */
export function isExternal(path) {
  if (typeof path !== 'string') return false
  const trimmed = path.trim()
  if (isHttp(trimmed)) return true
  return /^(mailto:|tel:)/i.test(trimmed)
}
