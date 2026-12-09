import { h, render, reactive, watch, onScopeDispose, toValue } from 'vue'
import { useRoute } from 'vue-router'

import { env } from './env.js'

// 构建时由 vite define 注入,标识当前运行的代码是哪一版
const currentHash = env.buildHash

// package.json 版本号,发版时手动更新
export const appVersion = env.appVersion

// 本页构建时间(vite define 注入,与 build-info.txt 同源)
export const buildTime = env.buildTime || ''

// 本页构建 hash; 空值/N/A 视为无效,侧栏不展示
export const buildHash = env.buildHash && env.buildHash !== 'N/A' ? env.buildHash : ''

// 界面展示用:生产带构建 hash(v1.0.0 (59c8cae)),开发只显示版本号(v1.0.0)
export const versionLabel = env.isProd && buildHash ? `v${appVersion} (${buildHash})` : `v${appVersion}`

// 内联版本号登记:按路由 path 计数.自带版本号的组件挂载时登记自己所在 path,
// 全局兜底徽章只看"当前 path"有没有登记,避免路由切换时新旧页登记数相互串扰
const inlineByPath = reactive({})
export const hasInlineVersionFor = (path) => (inlineByPath[path] || 0) > 0

const inc = (path) => {
  inlineByPath[path] = (inlineByPath[path] || 0) + 1
}
const dec = (path) => {
  const next = (inlineByPath[path] || 0) - 1
  if (next > 0) inlineByPath[path] = next
  else delete inlineByPath[path]
}

// 自带版本号的组件调用:登记自身所在路由 path,仅在版本号"真的可见"时计入.
// visible 可传 ref/getter/常量(默认 true),收起/移出屏幕等不可见态会撤销登记,让全局徽章兜底.
// path 变化时跟随迁移,作用域销毁时注销.常驻组件(如 admin sidebar)随路由切换持续把登记迁到当前 path.
export const useInlineVersion = (visible = true) => {
  const route = useRoute()
  let registered = null

  const sync = () => {
    const wantPath = toValue(visible) ? route.path : null
    if (registered === wantPath) return
    if (registered !== null) dec(registered)
    registered = wantPath
    if (registered !== null) inc(registered)
  }

  watch([() => route.path, () => toValue(visible)], sync, { immediate: true })
  onScopeDispose(() => {
    if (registered !== null) dec(registered)
  })
}

// 轮询间隔 5 分钟
const CHECK_INTERVAL = 5 * 60 * 1000

let timer = null
let notified = false
let checking = false

// 客户端主题 CSS 变量注入:biz 主题层(useTheme)启动时注册当前 cssVars getter,
// shared 层据此给 body 级提示套用主题,避免反向 import views/biz
let clientThemeVarsGetter = null
export const setClientThemeVars = (getter) => {
  clientThemeVarsGetter = getter
}

// 拉远端 build-info.txt 解析出最新版本信息,外部数据做容错;空值/N/A 视为无效
const normalizeHash = (hash) => (hash && hash !== 'N/A' ? hash : null)

// 解析 "Key: value" 行,取不到返回 null
const parseField = (text, key) => {
  const line = text.split('\n').find((l) => l.startsWith(key + ':'))
  return line ? line.slice(key.length + 1).trim() : null
}

// 返回 { version, hash, buildTime },hash 走 normalize(空值/N/A -> null)
// 显式超时:避免请求悬挂拖死版本检测
const FETCH_TIMEOUT_MS = 8000
const fetchRemoteInfo = async () => {
  const controller = new AbortController()
  const abortTimer = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS)
  try {
    const res = await fetch('/build-info.txt?t=' + Date.now(), { cache: 'no-store', signal: controller.signal }).catch(
      (e) => {
        console.error(e)
        return null
      },
    )
    if (!res || !res.ok) return null
    const text = await res.text().catch((e) => {
      console.error(e)
      return ''
    })
    return {
      version: parseField(text, 'Version'),
      hash: normalizeHash(parseField(text, 'Build Hash')),
      buildTime: parseField(text, 'Build Time'),
    }
  } finally {
    clearTimeout(abortTimer)
  }
}

// 远端版本展示串:有版本号显示 v1.0.0 (hash),缺版本号(老 build-info)退化为纯 hash
const formatRemoteVersion = (remote) => (remote.version ? `v${remote.version} (${remote.hash})` : remote.hash)

// 供路由层 chunk 自愈判定:远端 hash 有效且与本地不同才算"确实发了新版";
// 拉取失败/无 hash/本地无 hash(开发态) 一律 false--弱网,服务抖动等同类加载报错不触发强刷
export const isNewVersionDeployed = async () => {
  const localHash = normalizeHash(currentHash)
  if (!localHash) return false
  const remote = await fetchRemoteInfo()
  return !!(remote?.hash && remote.hash !== localHash)
}

export const isChunkLoadError = (error) =>
  /Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module|Unable to preload CSS/i.test(error?.message ?? '')

// Admin forms keep their current state; a confirmed new build offers an explicit refresh.
export const notifyChunkUpdate = async (error) => {
  if (!isChunkLoadError(error) || notified || !normalizeHash(currentHash)) return
  const remote = await fetchRemoteInfo()
  if (!notified && remote?.hash && remote.hash !== normalizeHash(currentHash)) notifyNewVersion(remote)
}

// 管理后台:按需加载 Element 通知,避免 client 入口静态打包 element-plus JS 与 CSS.
const notifyAdmin = async (remote) => {
  try {
    const { ElNotification, ElButton } = await import('element-plus')
    ElNotification({
      title: '发现新版本',
      duration: 0,
      type: 'warning',
      position: 'bottom-right',
      message: h('div', { class: 'flex flex-col gap-2' }, [
        h('div', { class: 'flex flex-col gap-0.5 text-sm' }, [
          h('div', `当前版本:${versionLabel}`),
          h('div', `新版本:${formatRemoteVersion(remote)}`),
          h('div', `发布时间:${remote.buildTime ?? '未知'}`),
        ]),
        h(ElButton, { type: 'primary', size: 'small', onClick: () => location.reload() }, () => '立即刷新'),
      ]),
    })
  } catch {
    notifyClient(remote)
  }
}

// 客户端(biz):套用 biz 主题,与其他客户端浮层一致--cssVars 注入到提示根节点,
// 内部用全局主题类 .glass-card(玻璃外壳)/.t-text(文字)/.t-text-secondary(次要)/.t-btn-primary(主操作)/.t-btn(关闭)
const notifyClient = (remote) => {
  const container = document.createElement('div')
  document.body.appendChild(container)
  const dismiss = () => {
    render(null, container)
    container.remove()
  }
  const infoRow = (label, value) =>
    h('div', { class: 'flex items-center justify-between gap-6 text-sm' }, [
      h('span', { class: 't-text-secondary' }, label),
      h('span', { class: 'font-medium tabular-nums' }, value),
    ])
  const vnode = h(
    'div',
    {
      class:
        'glass-card t-text fixed bottom-6 left-1/2 -translate-x-1/2 z-[2000] flex flex-col gap-3 !p-4 w-80 max-w-[calc(100vw-2rem)]',
      style: clientThemeVarsGetter?.() ?? {},
    },
    [
      h('div', { class: 'flex items-center gap-2' }, [
        h('svg', { class: 'w-5 h-5 flex-shrink-0', fill: 'none', stroke: 'currentColor', viewBox: '0 0 24 24' }, [
          h('path', {
            'stroke-linecap': 'round',
            'stroke-linejoin': 'round',
            'stroke-width': '2',
            d: 'M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z',
          }),
        ]),
        h('span', { class: 'text-sm font-semibold flex-1' }, '发现新版本'),
        h(
          'button',
          {
            class: 't-btn flex items-center justify-center w-7 h-7 rounded-lg text-lg leading-none flex-shrink-0',
            onClick: dismiss,
          },
          'x',
        ),
      ]),
      h('div', { class: 'flex flex-col gap-1.5' }, [
        infoRow('当前版本', versionLabel),
        infoRow('新版本', formatRemoteVersion(remote)),
        infoRow('发布时间', remote.buildTime ?? '未知'),
      ]),
      h(
        'button',
        {
          class: 't-btn-primary border-none w-full text-sm font-medium py-2 rounded-xl',
          onClick: () => location.reload(),
        },
        '立即刷新',
      ),
    ],
  )
  render(vnode, container)
}

// 客户端轻提示(自动消失),套 biz 主题玻璃样式;文案由调用方传入(i18n)
const notifyClientMessage = (message) => {
  const container = document.createElement('div')
  document.body.appendChild(container)
  const vnode = h(
    'div',
    {
      class:
        'glass-card t-text fixed bottom-6 left-1/2 -translate-x-1/2 z-[2000] flex items-center gap-2 !px-5 !py-3 text-sm font-medium',
      style: clientThemeVarsGetter?.() ?? {},
    },
    message,
  )
  render(vnode, container)
  setTimeout(() => {
    render(null, container)
    container.remove()
  }, 2500)
}

// 客户端路由且主题已加载时用玻璃提示,否则退回 Element.
const notifyNewVersion = (remote) => {
  notified = true
  if (document.documentElement.hasAttribute('data-client-theme') && clientThemeVarsGetter) notifyClient(remote)
  else void notifyAdmin(remote)
}

const check = async () => {
  if (notified || checking) return
  checking = true
  try {
    const localHash = normalizeHash(currentHash)
    // 本地无有效 hash 无从对比,跳过避免误报
    if (!localHash) return
    const remote = await fetchRemoteInfo()
    if (remote?.hash && remote.hash !== localHash) {
      notifyNewVersion(remote)
      stopVersionCheck()
    }
  } finally {
    checking = false
  }
}

// 手动检查更新:拉远端对比给反馈(文案由调用方按 i18n 传入);不受 notified 限制
// 与自动 check 共用 checking,避免并发双弹
export const checkForUpdates = async ({ latestText, errorText }) => {
  while (checking) await new Promise((resolve) => setTimeout(resolve, 50))
  checking = true
  try {
    const localHash = normalizeHash(currentHash)
    const remote = await fetchRemoteInfo()
    if (!remote?.hash || !localHash) return notifyClientMessage(errorText)
    if (remote.hash !== localHash) {
      notifyNewVersion(remote)
      stopVersionCheck()
    } else {
      notifyClientMessage(latestText)
    }
  } finally {
    checking = false
  }
}

// check 是 async 且经事件/定时器触发,一律带 catch 防 unhandled rejection
const runCheck = () => check().catch((e) => console.error(e))

const onVisible = () => {
  if (document.visibilityState === 'visible') runCheck()
}

// 在 App 挂载时启动:首屏立即检查一次 + 定时轮询 + 标签页重新可见时即时检查
export const startVersionCheck = () => {
  // 开发环境只显示版本号,不跑检测
  if (!env.isProd) return
  runCheck()
  timer = setInterval(runCheck, CHECK_INTERVAL)
  document.addEventListener('visibilitychange', onVisible)
}

export const stopVersionCheck = () => {
  if (timer) clearInterval(timer)
  timer = null
  document.removeEventListener('visibilitychange', onVisible)
}
