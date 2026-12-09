import defaultSettings, { TAGS_VIEW_MODE_OPTIONS, normalizeMenuItemHeight } from '@/admin/settings.js'
import * as httpApis from '@/admin/libs/http_api.js'
import { ADMIN_LAYOUT_DEFAULTS } from '@/admin/libs/display_defaults.js'
import { isUnderAnchor } from '@/admin/libs/route_anchor.js'
import { setReloginHandler } from '@/admin/libs/request.js'
import { getToken, setToken, removeToken } from '@/admin/libs/auth.js'
import { setBackendId } from '@/shared/libs/backend_config.js'
import { storage, SysKeys } from '@/shared/libs/storage/index.js'
import { env } from '@/shared/libs/env.js'
import defAva from '@/admin/assets/logo/logo.webp'

const store = createPinia()
export default store

// ========== App ==========

export const MOBILE_WIDTH = 992
export const ADMIN_BASE_FONT_SIZES = Object.freeze([12, 14, 15, 16, 17, 18])
export const DEFAULT_ADMIN_BASE_FONT_SIZE = ADMIN_LAYOUT_DEFAULTS.baseFontSize

const normalizeBaseFontSize = (value) =>
  ADMIN_BASE_FONT_SIZES.includes(value) ? value : DEFAULT_ADMIN_BASE_FONT_SIZE

export const useAppStore = defineStore('app', {
  state: () => ({
    sidebar: {
      opened: storage.get(SysKeys.sidebarStatus, true),
      withoutAnimation: false,
      hide: false,
    },
    device: window.innerWidth < MOBILE_WIDTH ? 'mobile' : 'desktop',
    // 组件尺寸: main.js 的 app.use(ElementPlus, computed) 读它驱动全站 EP 组件与函数式弹层, 见该处注释
    size: storage.get(SysKeys.componentSize, ADMIN_LAYOUT_DEFAULTS.size),
    baseFontSize: normalizeBaseFontSize(storage.get(SysKeys.baseFontSize, DEFAULT_ADMIN_BASE_FONT_SIZE)),
  }),
  actions: {
    toggleSideBar(withoutAnimation) {
      if (this.sidebar.hide) {
        return false
      }
      this.sidebar.opened = !this.sidebar.opened
      this.sidebar.withoutAnimation = withoutAnimation
      if (this.sidebar.opened) {
        storage.set(SysKeys.sidebarStatus, true)
      } else {
        storage.set(SysKeys.sidebarStatus, false)
      }
    },
    closeSideBar({ withoutAnimation }) {
      storage.set(SysKeys.sidebarStatus, false)
      this.sidebar.opened = false
      this.sidebar.withoutAnimation = withoutAnimation
    },
    toggleDevice(device) {
      this.device = device
    },
    setSize(size) {
      this.size = size
      storage.set(SysKeys.componentSize, size)
    },
    setBaseFontSize(value) {
      this.baseFontSize = normalizeBaseFontSize(value)
      storage.set(SysKeys.baseFontSize, this.baseFontSize)
    },
    toggleSideBarHide(status) {
      this.sidebar.hide = status
    },
    initResize() {
      const handleResize = () => {
        this.device = window.innerWidth < MOBILE_WIDTH ? 'mobile' : 'desktop'
      }
      window.addEventListener('resize', handleResize)
    },
  },
})

// ========== Dict ==========

export const useDictStore = defineStore('dict', {
  state: () => ({
    dict: {},
  }),
  actions: {
    getDict(key) {
      return this.dict[key] ?? null
    },
    setDict(key, value) {
      this.dict[key] = value
    },
    removeDict(key) {
      delete this.dict[key]
    },
    cleanDict() {
      this.dict = {}
    },
    // 返回当前已缓存的所有 dictType 列表(供全量重拉用)
    trackedTypes() {
      return Object.keys(this.dict)
    },
    initDict() {},
  },
})

// ========== Settings ==========

const {
  dataTheme,
  sideTheme,
  showSettings,
  topNav,
  bottomDock,
  tagsViewMode,
  fixedHeader,
  sidebarLogo,
  dynamicTitle,
  menuUniqueOpened,
  menuExpandAll,
} = defaultSettings

const storageSetting = storage.get(SysKeys.layoutSetting, '')

// 手风琴与展开全部语义互斥,读入存量配置时归一化:展开全部优先,命中则强制关掉手风琴,避免脏状态被持久化回写
const storedExpandAll = storageSetting.menuExpandAll === undefined ? menuExpandAll : storageSetting.menuExpandAll
const storedUniqueOpened =
  storageSetting.menuUniqueOpened === undefined ? menuUniqueOpened : storageSetting.menuUniqueOpened
const normalizedUniqueOpened = storedExpandAll ? false : storedUniqueOpened
// DEC_20260926_144506 本地存储只认合法的 tagsViewMode, 缺失或非法一律取默认
const storedTagsViewMode = TAGS_VIEW_MODE_OPTIONS.some((option) => option.value === storageSetting.tagsViewMode)
  ? storageSetting.tagsViewMode
  : tagsViewMode

export const useSettingsStore = defineStore('settings', {
  state: () => ({
    title: '',
    dataTheme: storageSetting.dataTheme || dataTheme,
    theme: storageSetting.theme || '#409EFF',
    sideTheme: storageSetting.sideTheme || sideTheme,
    showSettings: showSettings,
    topNav: storageSetting.topNav === undefined ? topNav : storageSetting.topNav,
    bottomDock: storageSetting.bottomDock === undefined ? bottomDock : storageSetting.bottomDock,
    tagsViewMode: storedTagsViewMode,
    fixedHeader: storageSetting.fixedHeader === undefined ? fixedHeader : storageSetting.fixedHeader,
    sidebarLogo: storageSetting.sidebarLogo === undefined ? sidebarLogo : storageSetting.sidebarLogo,
    dynamicTitle: storageSetting.dynamicTitle === undefined ? dynamicTitle : storageSetting.dynamicTitle,
    menuUniqueOpened: normalizedUniqueOpened,
    menuExpandAll: storedExpandAll,
    menuItemHeight: normalizeMenuItemHeight(storageSetting.menuItemHeight),
    backendId: storage.get(SysKeys.backendChoice, 'go'), // admin 默认 go(Go 后台接口已补齐,见 backend_config.js 注释)
  }),
  getters: {
    // DEC_20260926_144506 TopNav 占用面包屑位置或移动端时, 面包屑右侧自动回落为独立一行, 设置值不变
    tagsViewPlacement() {
      if (this.tagsViewMode !== 'inline') return this.tagsViewMode
      return this.topNav || useAppStore().device === 'mobile' ? 'row' : 'inline'
    },
  },
  actions: {
    // 切换后端(持久化 + 广播事件供 SSE 等长连接重建)
    switchBackend(id) {
      this.backendId = id
      setBackendId(id)
      location.reload()
    },
    // 修改布局设置(自动持久化到 localStorage)
    changeSetting(data) {
      const { key, value } = data
      if (Reflect.has(this, key)) {
        this[key] = key === 'menuItemHeight' ? normalizeMenuItemHeight(value) : value
      }
      const layoutSetting = {
        dataTheme: this.dataTheme,
        topNav: this.topNav,
        bottomDock: this.bottomDock,
        tagsViewMode: this.tagsViewMode,
        fixedHeader: this.fixedHeader,
        sidebarLogo: this.sidebarLogo,
        dynamicTitle: this.dynamicTitle,
        menuUniqueOpened: this.menuUniqueOpened,
        menuExpandAll: this.menuExpandAll,
        menuItemHeight: this.menuItemHeight,
      }
      storage.set(SysKeys.layoutSetting, layoutSetting)
    },
    // 设置网页标题(逻辑与 libs/dynamic_title.js 一致,内联避免 store->libs 反向依赖)
    setTitle(title) {
      this.title = title
      document.title = this.dynamicTitle ? this.title + ' - ' + defaultSettings.title : defaultSettings.title
    },
  },
})

// ========== Tags View ==========

export const useTagsViewStore = defineStore('tags-view', {
  state: () => ({
    visitedViews: [],
    cachedViews: [],
    iframeViews: [],
  }),
  actions: {
    addView(view) {
      this.addVisitedView(view)
      this.addCachedView(view)
    },
    addIframeView(view) {
      if (this.iframeViews.some((v) => v.path === view.path)) return
      this.iframeViews.push(
        Object.assign({}, view, {
          title: view.meta.title || 'no-name',
        }),
      )
    },
    addVisitedView(view) {
      if (this.visitedViews.some((v) => v.path === view.path)) return
      this.visitedViews.push(
        Object.assign({}, view, {
          title: view.meta.title || 'no-name',
        }),
      )
    },
    addCachedView(view) {
      if (this.cachedViews.includes(view.name)) return
      if (!view.meta.noCache) {
        this.cachedViews.push(view.name)
      }
    },
    // 锚点页面单标签: 标签绑定当前真实子路由(path/fullPath=当前路由, 与框架按 path 匹配一致),
    // 切子 tab 时原位更新同一标签而非新增, 标题固定用锚点菜单名
    addAnchoredView(view, anchor) {
      const title = anchor.meta.title || 'no-name'
      const existing = this.visitedViews.find((v) => isUnderAnchor(v.path, anchor.path, view.params))
      if (existing) {
        Object.assign(existing, {
          path: view.path,
          fullPath: view.fullPath,
          query: view.query,
          name: anchor.name,
          meta: view.meta,
          title,
        })
      } else {
        this.visitedViews.push(Object.assign({}, view, { name: anchor.name, title }))
      }
    },
    delView(view) {
      return new Promise((resolve) => {
        this.delVisitedView(view)
        this.delCachedView(view)
        resolve({
          visitedViews: [...this.visitedViews],
          cachedViews: [...this.cachedViews],
        })
      })
    },
    delVisitedView(view) {
      return new Promise((resolve) => {
        for (const [i, v] of this.visitedViews.entries()) {
          if (v.path === view.path) {
            this.visitedViews.splice(i, 1)
            break
          }
        }
        this.iframeViews = this.iframeViews.filter((item) => item.path !== view.path)
        resolve([...this.visitedViews])
      })
    },
    delIframeView(view) {
      return new Promise((resolve) => {
        this.iframeViews = this.iframeViews.filter((item) => item.path !== view.path)
        resolve([...this.iframeViews])
      })
    },
    delCachedView(view) {
      return new Promise((resolve) => {
        const index = this.cachedViews.indexOf(view.name)
        index > -1 && this.cachedViews.splice(index, 1)
        resolve([...this.cachedViews])
      })
    },
    delOthersViews(view) {
      return new Promise((resolve) => {
        this.delOthersVisitedViews(view)
        this.delOthersCachedViews(view)
        resolve({
          visitedViews: [...this.visitedViews],
          cachedViews: [...this.cachedViews],
        })
      })
    },
    delOthersVisitedViews(view) {
      return new Promise((resolve) => {
        this.visitedViews = this.visitedViews.filter((v) => {
          return v.meta.affix || v.path === view.path
        })
        this.iframeViews = this.iframeViews.filter((item) => item.path === view.path)
        resolve([...this.visitedViews])
      })
    },
    delOthersCachedViews(view) {
      return new Promise((resolve) => {
        const index = this.cachedViews.indexOf(view.name)
        if (index > -1) {
          this.cachedViews = this.cachedViews.slice(index, index + 1)
        } else {
          this.cachedViews = []
        }
        resolve([...this.cachedViews])
      })
    },
    delAllViews(view) {
      return new Promise((resolve) => {
        this.delAllVisitedViews(view)
        this.delAllCachedViews(view)
        resolve({
          visitedViews: [...this.visitedViews],
          cachedViews: [...this.cachedViews],
        })
      })
    },
    delAllVisitedViews(view) {
      return new Promise((resolve) => {
        const affixTags = this.visitedViews.filter((tag) => tag.meta.affix)
        this.visitedViews = affixTags
        this.iframeViews = []
        resolve([...this.visitedViews])
      })
    },
    delAllCachedViews(view) {
      return new Promise((resolve) => {
        this.cachedViews = []
        resolve([...this.cachedViews])
      })
    },
    updateVisitedView(view) {
      for (let v of this.visitedViews) {
        if (v.path === view.path) {
          v = Object.assign(v, view)
          break
        }
      }
    },
    delRightTags(view) {
      return new Promise((resolve) => {
        const index = this.visitedViews.findIndex((v) => v.path === view.path)
        if (index === -1) {
          return
        }
        this.visitedViews = this.visitedViews.filter((item, idx) => {
          if (idx <= index || (item.meta && item.meta.affix)) {
            return true
          }
          const i = this.cachedViews.indexOf(item.name)
          if (i > -1) {
            this.cachedViews.splice(i, 1)
          }
          if (item.meta.link) {
            const fi = this.iframeViews.findIndex((v) => v.path === item.path)
            this.iframeViews.splice(fi, 1)
          }
          return false
        })
        resolve([...this.visitedViews])
      })
    },
    delLeftTags(view) {
      return new Promise((resolve) => {
        const index = this.visitedViews.findIndex((v) => v.path === view.path)
        if (index === -1) {
          return
        }
        this.visitedViews = this.visitedViews.filter((item, idx) => {
          if (idx >= index || (item.meta && item.meta.affix)) {
            return true
          }
          const i = this.cachedViews.indexOf(item.name)
          if (i > -1) {
            this.cachedViews.splice(i, 1)
          }
          if (item.meta.link) {
            const fi = this.iframeViews.findIndex((v) => v.path === item.path)
            this.iframeViews.splice(fi, 1)
          }
          return false
        })
        resolve([...this.visitedViews])
      })
    },
  },
})

// ========== Permission ==========

export const usePermissionStore = defineStore('permission', {
  state: () => ({
    baseRoutes: [],
    routes: [],
    addRoutes: [],
    defaultRoutes: [],
    topbarRouters: [],
    sidebarRouters: [],
  }),
  actions: {
    setRoutes(routes, baseRoutes = this.baseRoutes) {
      this.baseRoutes = baseRoutes
      this.addRoutes = routes
      this.routes = baseRoutes.concat(routes)
    },
    setDefaultRoutes(routes, baseRoutes = this.baseRoutes) {
      this.baseRoutes = baseRoutes
      this.defaultRoutes = baseRoutes.concat(routes)
    },
    setTopbarRoutes(routes) {
      this.topbarRouters = routes
    },
    setSidebarRouters(routes) {
      this.sidebarRouters = routes
    },
  },
})

// ========== User ==========

export const useUserStore = defineStore('user', {
  state: () => ({
    token: getToken(),
    name: '',
    avatar: '',
    roles: [],
    permissions: [],
  }),
  actions: {
    // 权限/角色校验原语 - permissions/roles 的领域判断归属本 store,libs/utils.js 的 hasPermi*/hasRole* 系列是其转发壳
    hasPermission(permission) {
      return this.permissions.some((v) => v === '*:*:*' || v === permission)
    },
    hasRole(role) {
      return this.roles.some((v) => v === 'admin' || v === role)
    },
    // 登录（后端已下发 HttpOnly Cookie 与 CSRF Cookie，前端仅同步非敏感会话指纹）
    login(userInfo) {
      const username = userInfo.username.trim()
      const password = userInfo.password
      const code = userInfo.code
      const uuid = userInfo.uuid
      const turnstileToken = userInfo.turnstileToken || ''
      return new Promise((resolve, reject) => {
        httpApis
          .login(username, password, code, uuid, turnstileToken)
          .then((res) => {
            if (!res) {
              reject()
              return
            }
            const csrf = setToken()
            this.token = csrf || res.data?.csrfToken || 'cookie-session'
            resolve()
          })
          .catch((error) => {
            reject(error)
          })
      })
    },
    // OIDC/SSO 回调后同步会话指纹（JWT 由后端通过 HttpOnly Cookie 下发，绝不落盘）
    loginByToken(csrfHint = '') {
      const csrf = setToken()
      this.token = csrf || csrfHint || 'cookie-session'
    },
    // 获取用户信息
    getInfo() {
      return new Promise((resolve, reject) => {
        httpApis
          .getInfo()
          .then((res) => {
            // 关键初始化失败(封装返回 null):传结构化原因, 由路由守卫据 backendUnavailable 决定保留 token 还是登出
            if (!res) {
              reject(new Error('getInfo failed'))
              return
            }
            const user = res.data.user
            const avatar = user.avatar == '' || user.avatar == null ? defAva : env.uploadBase + user.avatar

            if (res.data.roles && res.data.roles.length > 0) {
              // 验证返回的roles是否是一个非空数组
              this.roles = res.data.roles
              this.permissions = res.data.permissions
            } else {
              this.roles = ['ROLE_DEFAULT']
            }
            this.name = user.userName
            this.avatar = avatar
            resolve(res)
          })
          .catch((error) => {
            reject(error)
          })
      })
    },
    clearLocalSession() {
      this.token = ''
      this.roles = []
      this.permissions = []
      removeToken()
    },
    // 退出系统：仅在服务端确认撤销（200）或会话已失效（401）时才清理本地态，
    // 防止 503/断网时误报“已退出”而浏览器 HttpOnly Cookie 会话仍有效。
    logOut() {
      return new Promise((resolve, reject) => {
        httpApis
          .logout()
          .then((res) => {
            if (res && (res.code === 200 || res.code === 401)) {
              this.clearLocalSession()
              resolve(res)
              return
            }
            const err = new Error(res?.msg || '退出登录失败，服务端会话可能仍然有效，请重试')
            err.code = res?.code ?? 500
            reject(err)
          })
          .catch((error) => {
            if (error?.status === 401 || error?.code === 401) {
              this.clearLocalSession()
              resolve()
              return
            }
            reject(error)
          })
      })
    },
  },
})

// 注入 401 登出回调(服务端已明确返回 401 会话失效，仅清理前端状态并跳转登录)
setReloginHandler(() => useUserStore().clearLocalSession())
