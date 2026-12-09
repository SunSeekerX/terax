import { addCollection, setCustomIconsLoader } from '@iconify/vue'
import { shallowReactive } from 'vue'
import adminPreloadedIcons from 'virtual:admin-preloaded-icons'
import lucideUrl from '@iconify-json/lucide/icons.json?url'
import tablerUrl from '@iconify-json/tabler/icons.json?url'
import logosUrl from '@iconify-json/logos/icons.json?url'
import simpleIconsUrl from '@iconify-json/simple-icons/icons.json?url'

import { createHttp } from '@/shared/libs/http.js'

const svgNames = []
const svgModules = import.meta.glob('./../../components/svg_icon/svg/*.svg')
for (const path in svgModules) {
  const match = path.match(/\/([^/]+)\.svg$/)
  if (match) svgNames.push(match[1])
}

// ?url 保留完整 JSON 静态资源,不将 SVG 数据转换成 JavaScript.
export const ICON_SETS = [
  { prefix: 'lucide', label: 'Lucide', type: 'iconify', url: lucideUrl, total: __ADMIN_ICON_COUNTS__.lucide },
  { prefix: 'tabler', label: 'Tabler', type: 'iconify', url: tablerUrl, total: __ADMIN_ICON_COUNTS__.tabler },
  { prefix: 'logos', label: 'Logos', type: 'iconify', url: logosUrl, total: __ADMIN_ICON_COUNTS__.logos },
  { prefix: 'simple-icons', label: 'Simple Icons', type: 'iconify', url: simpleIconsUrl, total: __ADMIN_ICON_COUNTS__['simple-icons'] },
  { prefix: 'svg', label: '本地', type: 'svg', names: svgNames, total: svgNames.length },
]

const request = createHttp()
const collections = new Map()
const iconifyLoads = new Map()
export const iconSetErrors = shallowReactive(new Map())

const fetchIconSetApi = async (set) => {
  for (let attempt = 0; attempt < 3; attempt++) {
    if (attempt > 0) await new Promise((resolve) => setTimeout(resolve, attempt === 1 ? 500 : 1500))
    const json = await request({ url: set.url })
    if (json?.prefix === set.prefix && json.icons && addCollection(json)) return json
    const error = new Error(`图标集 ${set.label} 加载失败`)
    console.error('[icon-sets] load failed', { prefix: set.prefix, attempt: attempt + 1, code: json?.code }, error)
    const retryable = json?.code === 0 || json?.code === 408 || json?.code === 429 || json?.code >= 500
    if (attempt === 2 || !retryable) throw error
  }
}

export const loadIconSetApi = (prefix) => {
  if (collections.has(prefix)) return collections.get(prefix)
  const set = ICON_SETS.find((item) => item.prefix === prefix)
  const pending = fetchIconSetApi(set).then((json) => {
    iconSetErrors.delete(prefix)
    // 成功后兑现原 Iconify 请求,让已挂载图标收到加载回调.
    iconifyLoads.get(prefix)?.resolve(json)
    iconifyLoads.delete(prefix)
    return json
  }).catch((error) => {
    collections.delete(prefix)
    iconSetErrors.set(prefix, error.message)
    throw error
  })
  collections.set(prefix, pending)
  return pending
}

export const retryFailedIconSetsApi = () => Promise.allSettled([...iconSetErrors.keys()].map(loadIconSetApi))

const loadForIconify = (prefix) => {
  if (!iconifyLoads.has(prefix)) {
    let resolve
    const promise = new Promise((onLoaded) => { resolve = onLoaded })
    iconifyLoads.set(prefix, { promise, resolve })
    // Iconify 会把拒绝的请求永久记成 missing;四个集合各保留一个等待项,
    // 自动重试耗尽后停止请求,由手动重试或网络恢复兑现,不保留后台轮询.
    loadIconSetApi(prefix).catch(() => {})
  }
  return iconifyLoads.get(prefix).promise
}

export const installIconLoaders = () => {
  // 启动先同步注册静态/菜单引用的精简子集,避免首屏下载 2.2MB-8.4MB 全量图标集;
  // 仅打开 IconSelect 选择器或命中未预置动态图标时再走下方 loader 懒拉本地完整集.
  for (const collection of adminPreloadedIcons) {
    if (collection?.prefix && collection.icons) addCollection(collection)
  }
  for (const set of ICON_SETS) {
    if (set.type === 'iconify') setCustomIconsLoader(() => loadForIconify(set.prefix), set.prefix)
  }
  window.addEventListener('online', retryFailedIconSetsApi)
}
