import { watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'

import { env } from '@/shared/libs/env.js'

// 站名走环境变量单一入口, 与 utils/use_page_title.js 同源: 硬编码字面量会让改站名时标签页标题/OG 卡片不跟
const SITE_NAME = env.siteName
const DEFAULT_DESC = `${SITE_NAME} - AI API Relay Service. Query your API key usage, manage quotas, and monitor AI model access.`

// i18n locale -> html lang 映射
const langMap: Record<string, string> = {
  'zh-CN': 'zh-CN',
  'zh-HK': 'zh-HK',
  'zh-TW': 'zh-TW',
  en: 'en',
  ru: 'ru',
}

const setMeta = (name: string, content: string, attr = 'name') => {
  const el = document.querySelector(`meta[${attr}="${name}"]`)
  if (el) el.setAttribute('content', content)
}

// 恢复为 index.html 中的默认值
const restoreDefaults = (defaultTitle: string) => {
  document.title = defaultTitle
  document.documentElement.lang = 'zh-CN'
  setMeta('description', DEFAULT_DESC)
  setMeta('og:title', `${SITE_NAME} - AI API Relay`, 'property')
  setMeta('og:description', 'AI API Relay Service. Query usage, manage quotas, monitor access.', 'property')
  setMeta('twitter:title', `${SITE_NAME} - AI API Relay`)
  setMeta('twitter:description', 'AI API Relay Service. Query usage, manage quotas, monitor access.')
}

// 页面级 SEO composable
// titleKey / descKey 是 i18n 的 key
export const usePageSeo = (titleKey: string, descKey: string) => {
  const { t, locale } = useI18n()
  const defaultTitle = document.title

  const update = () => {
    const title = t(titleKey)
    const desc = t(descKey)
    document.title = `${title} - ${SITE_NAME}`
    document.documentElement.lang = langMap[locale.value] ?? locale.value
    setMeta('description', desc)
    setMeta('og:title', `${title} - ${SITE_NAME}`, 'property')
    setMeta('og:description', desc, 'property')
    setMeta('twitter:title', `${title} - ${SITE_NAME}`)
    setMeta('twitter:description', desc)
  }

  update()
  watch(locale, update)
  onUnmounted(() => restoreDefaults(defaultTitle))
}
