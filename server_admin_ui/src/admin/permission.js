import NProgress from 'nprogress'
import 'nprogress/nprogress.css'

import { getToken, sanitizeAdminRedirect } from '@/admin/libs/auth.js'
import { isHttp } from '@/admin/libs/validate.js'
import { isRelogin } from '@/admin/libs/request.js'
import { useUserStore, useSettingsStore } from '@/admin/store/index.js'
import { loadPaginationPref } from '@/admin/libs/page_pref.js'
import { applyTheme } from '@/admin/libs/theme_tokens.js'
import { isDark } from '@/admin/libs/dark_mode.js'
import { backendUnavailable } from '@/shared/libs/backend_state.js'
import { attachResourceChildren } from '@/admin/views/monitor/resource/tab_routes.js'
import { attachApiAccessChildren } from '@/admin/views/monitor/api_access/tab_routes.js'
import router from './router.js'
import { generateRoutes } from './route_loader.js'

NProgress.configure({ showSpinner: false })

const beforeNavigation = async (to) => {
  NProgress.start()
  if (!document.documentElement.hasAttribute('data-admin-theme')) {
    document.documentElement.setAttribute('data-admin-theme', '')
    if (isDark.value) document.documentElement.classList.add('dark')
    applyTheme(useSettingsStore().dataTheme, isDark.value)
  }

  if (getToken()) {
    if (to.meta.title) {
      useSettingsStore().setTitle(`TeraX 管理后台 · ${to.meta.title}`)
    }
    if (to.path === '/admin/login') {
      NProgress.done()
      return { path: '/admin/dashboard' }
    }
    if (to.path === '/admin/backend_error') {
      if (backendUnavailable.value) return
      return { path: '/admin/dashboard' }
    }
    if (useUserStore().roles.length === 0) {
      isRelogin.show = true
      try {
        await useUserStore().getInfo()
        await loadPaginationPref()
        isRelogin.show = false
        const accessRoutes = await generateRoutes()
        attachResourceChildren(accessRoutes)
        attachApiAccessChildren(accessRoutes)
        accessRoutes.forEach((route) => {
          if (!isHttp(route.path)) router.addRoute(route)
        })
        return { ...to, replace: true }
      } catch {
        isRelogin.show = false
        if (backendUnavailable.value) {
          NProgress.done()
          return { path: '/admin/backend_error', query: { redirect: to.fullPath }, replace: true }
        }
        useUserStore().clearLocalSession()
        const safeRedirect = sanitizeAdminRedirect(to.fullPath, '')
        const redirect = !safeRedirect ? '' : `?redirect=${encodeURIComponent(safeRedirect)}`
        return { path: `/admin/login${redirect}` }
      }
    }
    return
  }
  if (to.path === '/admin/login') return
  NProgress.done()
  return { path: '/admin/login' }
}

export const installAdminPermissionGuards = () => {
  router.beforeEach(beforeNavigation)
  router.afterEach(() => { NProgress.done() })
}
