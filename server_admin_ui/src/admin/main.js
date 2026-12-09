// DEC_20260621_141359 入口文件:副作用导入顺序敏感(@/assets/styles/index.scss 夹在 element-plus CSS 间做层叠,virtual:svg-icons-register),不适用导入分组规范,保持现状
import { createApp, computed } from 'vue'
import { ElMessageBox, ElDialog, makeInstaller } from 'element-plus'
import epComponents from 'element-plus/es/component.mjs'
import epPlugins from 'element-plus/es/plugin.mjs'
import zhCn from 'element-plus/dist/locale/zh-cn.mjs'
import { Icon } from '@iconify/vue'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import 'virtual:uno.css'
import '@/admin/assets/styles/index.scss'

import { installIconLoaders } from '@/admin/components/icon_select/icon_sets.js'
import SvgIcon from '@/admin/components/svg_icon/index.vue'
import MenuIcon from '@/admin/components/menu_icon/index.vue'
import elementIcons from '@/admin/components/svg_icon/svgicon.js'
// 分页组件
import Pagination from '@/admin/components/pagination/index.vue'
// 自定义表格工具组件
import RightToolbar from '@/admin/components/right_toolbar/index.vue'
// 富文本组件
import Editor from '@/admin/components/editor/index.vue'
// 字典标签组件
import DictTag from '@/admin/components/dict_tag/index.vue'
import BuildInfo from '@/admin/components/build_info.vue'
import App from './App.vue'
import store, { useAppStore } from './store/index.js'
import router from './router.js'
import ElDialogMaskLock from '@/admin/components/el_dialog_mask_lock.vue'
import { installDialogMaskLock } from '@/admin/libs/dialog_mask_lock.js'
import { filterScopeDirective } from '@/admin/libs/filter_scope_directive.js'
import { configureClientErrorReporter } from '@/shared/libs/client_error_reporter.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'
import { env } from '@/shared/libs/env.js'
import { configureFrontendObservability } from '@/shared/libs/frontend_observability.js'

// svg图标
import 'virtual:svg-icons-register'
import { installAdminPermissionGuards } from './permission.js'

// 菜单及选择器共用同站图标集,按集合加载且不请求外部 Iconify API.
installIconLoaders()

const app = createApp(App)
configureFrontendObservability({ app, router, appName: 'admin', getBase: getBaseApi })
installAdminPermissionGuards()

// 全局组件挂载
app.component('DictTag', DictTag)
app.component('Pagination', Pagination)
app.component('RightToolbar', RightToolbar)
app.component('Editor', Editor)
app.component('BuildInfo', BuildInfo)

app.use(router)
app.use(store)
app.use(elementIcons)
app.directive('filter-scope', filterScopeDirective)
app.component('svg-icon', SvgIcon)
app.component('menu-icon', MenuIcon)
app.component('Icon', Icon)

// 组件尺寸唯一收口:传 computed 给 app.use 使 app 级 provide 响应式;函数式服务(ElMessage 等)只见 app 级 provides,默认标准档.
const appStore = useAppStore()
// DEC_20260911_150346 排除原生 ElDialog 再注册遮罩锁包装,避免 Vue "already been registered" warn
// 全量 EP = components + plugins(ElLoading/v-loading、Message 等);只装 components 会丢 v-loading
const epWithoutDialog = makeInstaller([
  ...epComponents.filter((c) => c !== ElDialog && c?.name !== 'ElDialog'),
  ...epPlugins,
])
app.use(
  epWithoutDialog,
  computed(() => ({ locale: zhCn, size: appStore.size })),
)
// DEC_20260908_151602 点遮罩不关: 遮罩文案 + 晃动(全局 el-dialog 入口,仅此一处注册)
app.component('ElDialog', ElDialogMaskLock)
app.component('el-dialog', ElDialogMaskLock)
installDialogMaskLock(ElMessageBox)

configureClientErrorReporter({ appName: 'admin', appInstance: app, router, getBase: getBaseApi, release: env.buildHash || env.appVersion })

app.mount('#app')

// 首屏 loader 在 #app 外, mount 后整层淡出再卸, 避免全局 CSS 冲色导致旋转环闪白
const bootLoader = document.getElementById('loader-wrapper')
if (bootLoader) {
  bootLoader.classList.add('ld-out')
  window.setTimeout(() => bootLoader.remove(), 240)
}
