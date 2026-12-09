import { createApp } from 'vue'
import ElementPlus from 'element-plus'
import { Icon, addCollection, setCustomIconsLoader } from '@iconify/vue'
import lucideSubset from 'virtual:client-lucide-icons'
import brandSubset from 'virtual:client-brand-icons'
import lucideFullUrl from '@iconify-json/lucide/icons.json?url'
import 'normalize.css'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import 'virtual:uno.css'
import 'virtual:svg-icons-register'

import { configureClientErrorReporter } from '@/shared/libs/client_error_reporter.js'
import { getClientBaseApi } from '@/shared/libs/backend_config.js'
import { env } from '@/shared/libs/env.js'
import { configureFrontendObservability } from '@/shared/libs/frontend_observability.js'
import { initClientDisplayPrefs } from './displayPrefs.js'
import './theme.css'
import App from './App.vue'
import router from './router.js'

// 首屏挂起前即刻应用字号、字体、密度、明暗与强调色，杜绝首帧字体闪烁
initClientDisplayPrefs()

// 首屏仅离线注册 client 静态引用的 lucide + 硬件品牌 simple-icons 精简子集, 绝不请求外部 Iconify API.
addCollection(lucideSubset)
addCollection(brandSubset)
let lucideFullPromise = null
setCustomIconsLoader(async () => {
  if (!lucideFullPromise) {
    lucideFullPromise = fetch(lucideFullUrl)
      .then((res) => (res.ok ? res.json() : null))
      .then((json) => {
        if (json?.prefix === 'lucide' && json.icons) {
          addCollection(json)
          return json
        }
        return null
      })
      .catch(() => {
        lucideFullPromise = null
        return null
      })
  }
  return lucideFullPromise
}, 'lucide')

const app = createApp(App)

// 完整接入前端性能可观测 (INP/LCP/CLS/route_ready/action/http) 与控制台错误/异常上报基建
configureFrontendObservability({ app, router, appName: 'client', getBase: getClientBaseApi })
app.component('Icon', Icon)
app.use(ElementPlus)
app.use(router)
configureClientErrorReporter({
  appName: 'client',
  appInstance: app,
  router,
  getBase: getClientBaseApi,
  release: env.buildHash || env.appVersion,
})

app.mount('#app')

// 首屏 loader 在 #app 外, mount 后整层淡出再卸, 避免遮挡主界面
const bootLoader = document.getElementById('loader-wrapper')
if (bootLoader) {
  bootLoader.classList.add('ld-out')
  window.setTimeout(() => bootLoader.remove(), 240)
}
