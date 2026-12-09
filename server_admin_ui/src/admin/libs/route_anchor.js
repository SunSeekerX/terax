// 锚点路由 pattern 填入当前 params,得到实际 path 前缀(切子 tab 仍同一页,换 :id 则换页)

export const resolveAnchorPath = (pattern, params) => {
  let path = String(pattern || '')
  for (const [key, val] of Object.entries(params || {})) {
    if (val == null || val === '') continue
    path = path.replace(new RegExp(`:${key}(\\([^)]*\\))?\\??`, 'g'), String(val))
  }
  return path.replace(/\/+$/, '')
}

export const isUnderAnchor = (viewPath, pattern, params) => {
  const resolved = resolveAnchorPath(pattern, params)
  if (!resolved) return false
  const actual = String(viewPath || '')
  return actual === resolved || actual.startsWith(`${resolved}/`)
}
