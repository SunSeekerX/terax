import * as httpApis from '@/admin/libs/http_api.js'
import ParentView from '@/admin/components/parent_view/index.vue'
import InnerLink from '@/admin/layout/components/inner_link/index.vue'
import { usePermissionStore, useUserStore } from '@/admin/store/index.js'
import { cloneDeep } from '@/shared/libs/lib.js'
import router, { constantRoutes, dynamicRoutes } from './router.js'

// 动态导入 Layout 避免循环依赖
const Layout = () => import('@/admin/layout/index.vue')

// 匹配 views 里路由页; backend_error 由 App.vue 静态挂载, 不进动态路由表
const modules = import.meta.glob(['./views/**/*.vue', '!./views/backend_error.vue'])

export const loadView = (view) => {
  let res
  for (const path in modules) {
    const dir = path.split('views/')[1].split('.vue')[0]
    if (dir === view) {
      res = () => modules[path]()
    }
  }
  return res
}

const filterChildren = (childrenMap, lastRouter = false) => {
  var children = []
  childrenMap.forEach((el, index) => {
    if (el.children && el.children.length) {
      if (el.component === 'ParentView' && !lastRouter) {
        el.children.forEach((c) => {
          c.path = el.path + '/' + c.path
          if (c.children && c.children.length) {
            children = children.concat(filterChildren(c.children, c))
            return
          }
          children.push(c)
        })
        return
      }
    }
    if (lastRouter) {
      el.path = lastRouter.path + '/' + el.path
    }
    children = children.concat(el)
  })
  return children
}

// 遍历后台传来的路由字符串,转换为组件对象
const filterAsyncRouter = (asyncRouterMap, lastRouter = false, type = false) => {
  return asyncRouterMap.filter((route) => {
    if (type && route.children) {
      route.children = filterChildren(route.children)
    }
    if (route.component) {
      if (route.component === 'Layout') {
        route.component = Layout
      } else if (route.component === 'ParentView') {
        route.component = ParentView
      } else if (route.component === 'InnerLink') {
        route.component = InnerLink
      } else {
        route.component = loadView(route.component)
      }
    }
    if (route.children != null && route.children && route.children.length) {
      route.children = filterAsyncRouter(route.children, route, type)
    } else {
      delete route['children']
      delete route['redirect']
    }
    return true
  })
}

// 动态路由遍历,验证是否具备权限
const filterDynamicRoutes = (routes) => {
  const userStore = useUserStore()
  const res = []
  routes.forEach((route) => {
    if (route.permissions) {
      if (route.permissions.some((p) => userStore.hasPermission(p))) {
        res.push(route)
      }
    } else if (route.roles) {
      if (route.roles.some((r) => userStore.hasRole(r))) {
        res.push(route)
      }
    }
  })
  return res
}

export const generateRoutes = (roles) => {
  const permissionStore = usePermissionStore()
  return new Promise((resolve, reject) => {
    // 向后端请求路由数据
    httpApis.getRouters().then((res) => {
      // 关键初始化失败(封装返回 null):传结构化原因, 由路由守卫据 backendUnavailable 决定保留 token 还是登出
      if (!res) {
        reject(new Error('getRouters failed'))
        return
      }
      const sdata = cloneDeep(res.data)
      const rdata = cloneDeep(res.data)
      const defaultData = cloneDeep(res.data)
      const sidebarRoutes = filterAsyncRouter(sdata)
      const rewriteRoutes = filterAsyncRouter(rdata, false, true)
      const defaultRoutes = filterAsyncRouter(defaultData)
      const asyncRoutes = filterDynamicRoutes(dynamicRoutes)
      asyncRoutes.forEach((route) => {
        router.addRoute(route)
      })
      permissionStore.setRoutes(rewriteRoutes, constantRoutes)
      permissionStore.setSidebarRouters(constantRoutes.concat(sidebarRoutes))
      permissionStore.setDefaultRoutes(sidebarRoutes, constantRoutes)
      permissionStore.setTopbarRoutes(defaultRoutes)
      resolve(rewriteRoutes)
    })
  })
}
