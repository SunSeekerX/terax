// 资源监控页 tab 子路由:顶部 radio 与 URL path 同步,可深链

export const RESOURCE_BASE = '/admin/resource'
export const REDIS_GUARD_TABS = ['basic', 'relay']

export const VIEW_MODE_ITEMS = [
  { name: 'tables', label: '数据库' },
  { name: 'redis', label: 'Redis' },
  { name: 'worker', label: 'Worker' },
  { name: 'redis_guard', label: 'Redis 护栏' },
]

export const allTabNames = new Set(VIEW_MODE_ITEMS.map((item) => item.name))
export const defaultTab = 'tables'

const EmptyTab = { name: 'ResourceEmptyTab', render: () => null }
const PassThrough = { name: 'ResourcePassThrough', template: '<router-view />' }

const redisGuardInnerRoutes = (base) => [
  { path: '', redirect: () => `${base}/basic` },
  {
    path: 'basic',
    component: EmptyTab,
    meta: { title: '基础配置', activeMenu: RESOURCE_BASE },
  },
  {
    path: 'relay',
    component: EmptyTab,
    meta: { title: 'relay 中继', activeMenu: RESOURCE_BASE },
  },
]

export const resourceTabRoutes = [
  {
    path: '',
    name: 'ResourceMonitorIndex',
    redirect: () => `${RESOURCE_BASE}/${defaultTab}`,
  },
  ...VIEW_MODE_ITEMS.map((item) => {
    if (item.name === 'redis_guard') {
      return {
        path: item.name,
        component: PassThrough,
        meta: { title: item.label, activeMenu: RESOURCE_BASE },
        children: redisGuardInnerRoutes(`${RESOURCE_BASE}/redis_guard`),
      }
    }
    return {
      path: item.name,
      component: EmptyTab,
      meta: { title: item.label, activeMenu: RESOURCE_BASE },
    }
  }),
]

/** @param {any[]} routes */
export const attachResourceChildren = (routes) => {
  for (const route of routes) {
    const path = String(route.path || '')
      .replace(/\/+$/, '')
      .toLowerCase()
    if (
      route.component &&
      (path === 'resource' || path.endsWith('/resource') || path === '/admin/resource')
    ) {
      route.children = resourceTabRoutes
      route.meta = { ...route.meta, tagAnchor: true }
      return true
    }
    if (route.children && !route.meta?.tagAnchor && attachResourceChildren(route.children)) return true
  }
  return false
}

export const activeResourceTab = (path) => {
  const pathname = String(path ?? '').toLowerCase()
  const base = RESOURCE_BASE.replace(/\/+$/, '').toLowerCase()
  if (pathname !== base && !pathname.startsWith(`${base}/`)) return defaultTab
  const name = pathname.slice(base.length).split('/').find(Boolean) || defaultTab
  return allTabNames.has(name) ? name : defaultTab
}

export const activeRedisGuardTab = (path) => {
  const name = String(path ?? '')
    .split('/')
    .filter(Boolean)
    .at(-1)
  return REDIS_GUARD_TABS.includes(name) ? name : 'basic'
}
