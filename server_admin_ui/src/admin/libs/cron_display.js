// 管理端定时任务 Cron 表达式自然语言解读与分组显示映射
const NAMED_CRON_LABELS = {
  EVERY_SECOND: '每秒',
  EVERY_5_SECONDS: '每 5 秒',
  EVERY_10_SECONDS: '每 10 秒',
  EVERY_30_SECONDS: '每 30 秒',
  EVERY_MINUTE: '每分钟',
  EVERY_5_MINUTES: '每 5 分钟',
  EVERY_10_MINUTES: '每 10 分钟',
  EVERY_30_MINUTES: '每 30 分钟',
  EVERY_HOUR: '每小时整点',
}

const DOW_LABELS = {
  0: '日',
  1: '一',
  2: '二',
  3: '三',
  4: '四',
  5: '五',
  6: '六',
  7: '日',
}

const GROUP_LABELS = {
  catalog: '硬件图谱',
  snapshot: '离线快照',
  security: '安全风控',
  stats: '统计汇总',
  health: '健康探测',
  monitor: '监控清理',
  system: '系统资源',
  admin: '后台运维',
}

const INTERVAL_RE = /^@Interval\((\d+)\)(?:\+(\d+)ms)?$/
const TZ_PREFIX_RE = /^(?:CRON_TZ|TZ)=(\S+)\s+(.+)$/

const pad2 = (val) => String(Number(val)).padStart(2, '0')

const formatIntervalUnit = (ms) => {
  if (ms >= 3600000 && ms % 3600000 === 0) return `${ms / 3600000} 小时`
  if (ms >= 60000 && ms % 60000 === 0) return `${ms / 60000} 分钟`
  if (ms >= 1000) return `${ms % 1000 === 0 ? ms / 1000 : (ms / 1000).toFixed(1)} 秒`
  return `${ms} ms`
}

export const formatCronGroup = (group) => {
  if (!group) return '未分组'
  return GROUP_LABELS[group] ?? group
}

// 紧凑展示原始表达式:剥离已知业务时区前缀减少视觉冗余,复制仍保留原串
export const shortCronExpr = (cronExpr) => {
  const raw = String(cronExpr ?? '').trim()
  if (!raw) return '-'
  const matched = TZ_PREFIX_RE.exec(raw)
  if (!matched) return raw
  return matched[1] === 'Asia/Shanghai' ? matched[2] : raw
}

export const describeCronExpr = (cronExpr) => {
  const raw = String(cronExpr ?? '').trim()
  if (!raw) return '未配置'
  if (raw === 'TTL') return 'CH TTL 自动清理'
  if (raw === '@Interval(dynamic)') return '动态间隔轮询'

  const intervalMatch = INTERVAL_RE.exec(raw)
  if (intervalMatch) {
    const intervalMs = Number(intervalMatch[1])
    const offsetMs = intervalMatch[2] ? Number(intervalMatch[2]) : 0
    const base = `每 ${formatIntervalUnit(intervalMs)}`
    if (!offsetMs) return base
    const offsetText = offsetMs >= 1000 ? `${offsetMs % 1000 === 0 ? offsetMs / 1000 : (offsetMs / 1000).toFixed(1)}s` : `${offsetMs}ms`
    return `${base} (错峰 ${offsetText})`
  }

  let tz = ''
  let body = raw
  const tzMatch = TZ_PREFIX_RE.exec(raw)
  if (tzMatch) {
    tz = tzMatch[1]
    body = tzMatch[2].trim()
  }
  const tzSuffix = tz === 'Asia/Shanghai' ? ' (北京时间)' : tz ? ` (${tz})` : ''

  if (Object.hasOwn(NAMED_CRON_LABELS, body)) return NAMED_CRON_LABELS[body] + tzSuffix

  const parts = body.split(/\s+/)
  if (parts.length !== 5 && parts.length !== 6) return body + tzSuffix

  const [sec, min, hour, dom, month, dow] = parts.length === 6 ? parts : ['0', ...parts]

  // 秒级/每分钟类 (* * * * *)
  if (min === '*' && hour === '*' && dom === '*' && month === '*' && dow === '*') {
    if (sec === '*') return '每秒'
    if (sec.startsWith('*/')) return `每 ${sec.slice(2)} 秒`
    if (sec === '0') return '每分钟'
    if (/^\d+$/.test(sec)) return `每分钟 (第 ${Number(sec)} 秒)`
    if (/^\d+(?:,\d+)+$/.test(sec)) return `每分钟第 ${sec.replaceAll(',', '/')} 秒`
  }

  // 每 N 分钟 (*/N * * * *)
  if ((min.startsWith('*/') || min === '*') && hour === '*' && dom === '*' && month === '*' && dow === '*') {
    const step = min === '*' ? '1' : min.slice(2)
    const base = step === '1' ? '每分钟' : `每 ${step} 分钟`
    const secHint = sec !== '0' && sec !== '*' ? ` (第 ${sec} 秒)` : ''
    return base + secHint
  }

  // 每小时固定分 (0 M * * * *)
  if (/^\d+$/.test(min) && hour === '*' && dom === '*' && month === '*' && dow === '*') {
    const minNum = Number(min)
    if (minNum === 0 && (sec === '0' || sec === '*')) return '每小时整点'
    return `每小时 :${pad2(minNum)}`
  }

  // 每 N 小时 (0 M */H * * *)
  if (/^\d+$/.test(min) && hour.startsWith('*/') && dom === '*' && month === '*' && dow === '*') {
    const step = hour.slice(2)
    const minNum = Number(min)
    const minHint = minNum === 0 ? '整点' : `:${pad2(minNum)}`
    return `每 ${step} 小时 (${minHint})`
  }

  // 固定时刻 (日/周/月)
  if (/^\d+$/.test(min) && /^\d+(?:,\d+)*$/.test(hour)) {
    const times = hour
      .split(',')
      .map((h) => `${pad2(h)}:${pad2(min)}`)
      .join(' / ')
    if (dom === '*' && month === '*' && dow === '*') return `每天 ${times}${tzSuffix}`
    if (dom === '*' && month === '*' && /^\d+(?:,\d+)*$/.test(dow)) {
      const days = dow
        .split(',')
        .map((d) => DOW_LABELS[d] ?? d)
        .join('/')
      return `每周${days} ${times}${tzSuffix}`
    }
    if (/^\d+$/.test(dom) && month === '*' && dow === '*') {
      return `每月 ${Number(dom)} 日 ${times}${tzSuffix}`
    }
  }

  return body + tzSuffix
}
