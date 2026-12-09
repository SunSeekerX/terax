// 前端环境变量单一入口:所有 import.meta.env 只在此读取,业务代码从 env 取值
// Vite 在构建期把 import.meta.env.VITE_* 静态内联,集中读取不影响替换
// Build-time flags and dev loader stay at this single import.meta.env boundary.
export const isDevelopment = import.meta.env.DEV
// Keep the dynamic import behind the directly replaced flag: cross-module constants can
// leave an orphan development chunk in Rolldown even when the runtime branch disappears.
export const loadPerformanceDebugPanel = import.meta.env.DEV
  ? () => import('../components/performance_debug_panel.vue')
  : null
export const env = {
  // Vite 内置
  isDev: isDevelopment,
  isProd: import.meta.env.PROD,
  mode: import.meta.env.MODE,
  appEnv: import.meta.env.VITE_APP_ENV,

  // 站点
  siteName: import.meta.env.VITE_SITE_NAME,
  siteUrl: import.meta.env.VITE_SITE_URL,
  siteHideMarketing: import.meta.env.VITE_SITE_HIDE_MARKETING === 'true',
  docUrl: import.meta.env.VITE_DOC_URL,
  docUrlCn: import.meta.env.VITE_DOC_URL_CN,

  // API
  apiBase: import.meta.env.VITE_APP_BASE_API,
  uploadBase: import.meta.env.VITE_APP_BASE_API_UPLOAD,

  // 业务时区(与后端 BIZ_TIMEZONE 对应)
  bizTimezone: import.meta.env.VITE_BIZ_TIMEZONE || 'Asia/Shanghai',

  // 版本
  appVersion: import.meta.env.VITE_APP_VERSION,
  buildHash: import.meta.env.VITE_BUILD_HASH,
  buildTime: import.meta.env.VITE_BUILD_TIME,

  // 可复用性能 SDK 的本站接入;空 endpoint 跟随当前选定后端.
  performanceEnabled: import.meta.env.VITE_FRONTEND_PERFORMANCE !== 'false',
  performanceProject: import.meta.env.VITE_FRONTEND_PERFORMANCE_PROJECT || 'terax',
  performanceEndpoint: import.meta.env.VITE_FRONTEND_PERFORMANCE_ENDPOINT,

  // 移动端 App 下载目录或 CDN 根地址（默认同站 /downloads）
  mobileReleaseBaseUrl: import.meta.env.VITE_MOBILE_RELEASE_BASE_URL || '/downloads',
}
