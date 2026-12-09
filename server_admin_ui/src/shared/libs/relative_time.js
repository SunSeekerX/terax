import { fromUtc } from './lib.js'

// 相对时间"N 秒/分钟/小时/天前":阈值 60s/60m/24h,超过按天计.
// t 为 i18n 翻译函数(key 与 client 词表 t_ago_* 一致);不传时用中文,供 admin 等无 i18n 场景
const ZH_AGO = { t_ago_seconds: '{n}秒前', t_ago_minutes: '{n}分钟前', t_ago_hours: '{n}小时前', t_ago_days: '{n}天前' }
const zhAgo = (key, { n }) => ZH_AGO[key].replace('{n}', n)

// ts 为毫秒时间戳/Date/可被 Date 解析的串;无效返回 ''
export const formatRelative = (ts, t = zhAgo) => {
  const time = new Date(ts).getTime()
  if (!Number.isFinite(time)) return ''
  const sec = Math.round((Date.now() - time) / 1000)
  if (sec < 60) return t('t_ago_seconds', { n: Math.max(0, sec) })
  if (sec < 3600) return t('t_ago_minutes', { n: Math.floor(sec / 60) })
  if (sec < 86400) return t('t_ago_hours', { n: Math.floor(sec / 3600) })
  return t('t_ago_days', { n: Math.floor(sec / 86400) })
}

// 双向相对时间(过去/未来):走 fromUtc 统一兼容 ISO 与 SQL UTC 时间串
export const formatRelativeOffset = (utcInput, nowMs = Date.now()) => {
  if (utcInput === null || utcInput === undefined || utcInput === '') return ''
  const parsed = fromUtc(utcInput)
  if (!parsed.isValid) return ''
  const diffSec = Math.round((parsed.toMillis() - nowMs) / 1000)
  if (diffSec <= 0) {
    const pastSec = -diffSec
    if (pastSec < 5) return '刚刚'
    if (pastSec < 60) return `${pastSec} 秒前`
    if (pastSec < 3600) return `${Math.floor(pastSec / 60)} 分钟前`
    if (pastSec < 86400) return `${Math.floor(pastSec / 3600)} 小时前`
    return `${Math.floor(pastSec / 86400)} 天前`
  }
  if (diffSec < 5) return '即将执行'
  if (diffSec < 60) return `${diffSec} 秒后`
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟后`
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时后`
  return `${Math.floor(diffSec / 86400)} 天后`
}
