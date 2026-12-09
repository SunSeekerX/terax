// 管理页 tab 子路由工厂:navGroups + savedOrDefault + routes + attach 单一实现.
// 各模块 tab_routes.js 只提供 base/path/storageKey/navGroups/defaultTab/indexName
// relay 等有 extraRoutes 的用 extraRoutes 注入,禁止再抄 savedOrDefault/attach 骨架

/**
 * @param {object} opts
 * @param {string} opts.base 如 /admin/monitor/resource
 * @param {string} opts.menuPath 后端菜单 path 段,如 resource(用于 attach 匹配 route.path)
 * @param {string} opts.indexName 裸路径 redirect 的 route name,如 ResourceIndex
 * @param {Function} opts.getSaved  () => string|null 读 localStorage 记忆 tab
 * @param {Array} opts.navGroups  [{ key, label, icon, items:[{ name, label, icon, component }]}]
 * @param {string} opts.defaultTab 记忆失效时的默认 tab name
 * @param {(item:any)=>any[]|null|undefined} [opts.mapItemRoutes] 自定义某 item 的路由数组;返回 null/undefined 则用默认单 path
 * @param {()=>any[]} [opts.extraRoutes] 追加路由(如 upstream 裸 path redirect)
 * @param {string} [opts.routesExportName] 导出的 routes 常量名提示,仅文档
 */
export const createTabRoutes = ({
  base,
  menuPath,
  indexName,
  getSaved,
  navGroups,
  defaultTab,
  mapItemRoutes,
  extraRoutes,
}) => {
  const allItems = navGroups.flatMap((group) => group.items)
  const allTabNames = new Set(allItems.map((item) => item.name))

  const savedOrDefaultTab = () => {
    const saved = getSaved()
    if (saved && allTabNames.has(saved)) return saved
    return defaultTab
  }

  const tabRoutes = [
    { path: '', name: indexName, redirect: () => `${base}/${savedOrDefaultTab()}` },
    ...allItems.flatMap((item) => {
      if (mapItemRoutes) {
        const custom = mapItemRoutes(item)
        if (custom) return custom
      }
      return [
        {
          path: item.name,
          component: item.component,
          meta: { title: item.label, activeMenu: base },
        },
      ]
    }),
    ...(extraRoutes ? extraRoutes() : []),
  ]

  const attachChildren = (routes) => {
    for (const route of routes) {
      if (route.path === menuPath && route.component) {
        route.children = tabRoutes
        route.meta = { ...route.meta, tagAnchor: true }
        return true
      }
      // 跳过已挂 tab 的节点(meta.tagAnchor):已挂子路由里可能有同名 path,误匹配会 404
      if (route.children && !route.meta?.tagAnchor && attachChildren(route.children)) return true
    }
    return false
  }

  return { allItems, allTabNames, savedOrDefaultTab, tabRoutes, attachChildren }
}

export const attachPageTabs = (routes, config) => {
  for (const route of routes) {
    if (route.path === config.menuPath && route.component) {
      route.children = [{ path: `:${config.param}(${config.names.join('|')})`, component: route.component, meta: { ...route.meta, activeMenu: config.base } }]
      route.meta = { ...route.meta, tagAnchor: true }
      return true
    }
    if (route.children && !route.meta?.tagAnchor && attachPageTabs(route.children, config)) return true
  }
  return false
}
