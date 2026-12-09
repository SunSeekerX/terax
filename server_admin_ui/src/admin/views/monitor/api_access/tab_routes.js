export const API_ACCESS_BASE = '/admin/api_access'
export const apiAccessViews = [
  { name: 'logs', label: '访问日志' },
  { name: 'settings', label: '监控设置' },
]

const EmptyView = { name: 'ApiAccessView', render: () => null }
const routes = [
  { path: '', name: 'ApiAccessIndex', redirect: `${API_ACCESS_BASE}/logs` },
  ...apiAccessViews.map((view) => ({
    path: view.name, component: EmptyView, meta: { title: view.label, activeMenu: API_ACCESS_BASE },
  })),
]

export const attachApiAccessChildren = (items) => {
  for (const item of items) {
    const path = String(item.path ?? '').replace(/\/+$/, '')
    if (item.component && (path === 'api_access' || path === API_ACCESS_BASE || path.endsWith('/api_access'))) {
      item.children = routes
      item.meta = { ...item.meta, tagAnchor: true }
      return true
    }
    if (item.children && !item.meta?.tagAnchor && attachApiAccessChildren(item.children)) return true
  }
  return false
}

export const activeApiAccessView = (path) => path.split('/').at(-1) === 'settings' ? 'settings' : 'logs'
