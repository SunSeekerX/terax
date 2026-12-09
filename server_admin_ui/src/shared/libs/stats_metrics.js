// DEC_20260801_155702 统计指标口径单一实现
// admin/client 共用,避免两端命中率分叉.

// 总 Token = input + output + cacheWrite + cacheRead(不含 reasoning,它是 output 子集)
// admin/client tools.js 原各有一份逐字相同实现,收口于此防分叉
export const calcTotalTokens = (stats) => {
  if (!stats) return 0
  // 画图任务仅写 cachedTokens 时,inputTokens 已含缓存;转发画图日志用 cacheReadTokens 单列记录.
  const cacheReadTokens = Number(stats.imageCount) > 0 ? Number(stats.cacheReadTokens || 0) : getCacheReadTokens(stats)
  return (
    Number(stats.inputTokens || 0) +
    Number(stats.outputTokens || 0) +
    Number(stats.cacheWriteTokens || 0) +
    cacheReadTokens
  )
}

// 兼容旧日志:cacheReadTokens 与 cachedTokens 取较大值
export const getCacheReadTokens = (stats) =>
  Math.max(Number(stats?.cacheReadTokens) || 0, Number(stats?.cachedTokens) || 0)

// 缓存命中率 = 缓存读 / (读+净输入+写)
// DEC_20260801_155702 分母含 cacheWrite,对齐行业口径.
export const cacheHitRate = ({ read, input, write }) => {
  const total = read + input + write
  if (total === 0) return null
  return ((read / total) * 100).toFixed(1)
}

// 标准 stats 对象(日志行/聚合行)的命中率:字段取值 + 计算的组合,调用方直接传整行
export const calcCacheHitRate = (stats) =>
  cacheHitRate({
    read: getCacheReadTokens(stats),
    input: Number(stats?.inputTokens) || 0,
    write: Number(stats?.cacheWriteTokens) || 0,
  })

// DEC_20260801_155702 请求级缓存命中率 = 命中请求数 / 总请求数
// 与 token 级命中率并列,问题不同.
// 聚合表未下发 cacheHitRequests 时返回 null(显示 -),禁止当成 0% 误导
// DEC_20260818_000000 period=total 时后端下发 requestHitRateRequests=近90天 requests 作分母(与 cacheHitRequests 同窗),
// 禁止用永久累计 requests 当分子是近窗命中时的分母
export const calcRequestHitRate = (stats) => {
  const total = Number(stats?.requestHitRateRequests ?? stats?.request_hit_rate_requests ?? stats?.requests) || 0
  if (!total) return null
  if (stats?.cacheHitRequests == null && stats?.cache_hit_requests == null) return null
  const hit = Number(stats?.cacheHitRequests ?? stats?.cache_hit_requests) || 0
  // 迁移前聚合行本列 DEFAULT 0,但 cache 读 token>0 说明当时确有命中 -- 当"未采集"显示 -,避免假 0%
  // 近窗口径(requestHitRateWindowDays)下 cache 读仍可能是全历史,不用 cache 读守卫,避免把真 0% 打成 -
  const windowed = Number(stats?.requestHitRateWindowDays ?? stats?.request_hit_rate_window_days) > 0
  if (!windowed && hit === 0 && getCacheReadTokens(stats) > 0) return null
  return ((hit / total) * 100).toFixed(1)
}

// period=total 请求命中列标签后缀
export const requestHitRateLabelSuffix = (statsOrPeriod) => {
  if (statsOrPeriod === 'total') return '(近90天)'
  const days = Number(statsOrPeriod?.requestHitRateWindowDays ?? statsOrPeriod?.request_hit_rate_window_days) || 0
  return days > 0 ? `(近${days}天)` : ''
}

// DEC_20260801_155702 token 来源分布 按上游/估算/混合/未记录拆请求数.
export const tokenSourceBreakdown = (stats) => {
  const total = Number(stats?.requests) || 0
  if (!total) return null
  const upstream = Number(stats?.srcUpstream) || 0
  const estimated = Number(stats?.srcEstimated) || 0
  const mixed = Number(stats?.srcMixed) || 0
  const unrecorded = Math.max(total - upstream - estimated - mixed, 0)
  const pct = (n) => Math.round((n / total) * 100)
  return {
    total,
    items: [
      { key: 'upstream', count: upstream, percent: pct(upstream) },
      { key: 'mixed', count: mixed, percent: pct(mixed) },
      { key: 'estimated', count: estimated, percent: pct(estimated) },
      { key: 'unrecorded', count: unrecorded, percent: pct(unrecorded) },
    ].filter((item) => item.count > 0),
  }
}

// DEC_20260801_000000 维度1/2 是否同源 已计数请求全部来自本地估算.
// 分母用 countedRequests,不用 requests.
export const isCountedSameSource = (stats) => {
  const counted = Number(stats?.countedRequests) || 0
  const estimated = Number(stats?.countedEstimatedRequests) || 0
  return counted > 0 && estimated >= counted
}

// DEC_20260801_155702 维度1 覆盖率:已计数请求 / 总请求
export const statsCoverage = (stats) => {
  const total = Number(stats?.requests) || 0
  const counted = Number(stats?.countedRequests) || 0
  if (!total) return null
  return { total, counted, percent: Math.round((counted / total) * 100), full: counted >= total }
}

// 速度用的 output 量:优先 adapter_meta ro=(放大前真实 output),否则 realOutputTokens 列,再退 billed outputTokens
// DEC_20260908_124814 tokenScale 渠道 outputTokens 是计费放大值,直接当生成速度会虚高
export const resolveSpeedOutputTokens = (row) => {
  const meta = String(row?.adapterMeta || '')
  const m = /(?:^|,)ro=([^,]*)/.exec(meta)
  const fromMeta = m ? Number(m[1]) : NaN
  if (Number.isFinite(fromMeta) && fromMeta > 0) return fromMeta
  const realOut = Number(row?.realOutputTokens)
  if (Number.isFinite(realOut) && realOut > 0) return realOut
  return Number(row?.outputTokens) || 0
}

// 完整请求耗时下限,排除无法可靠计算平均速度的短样本.与 Go/NestJS 同值
export const MIN_OUTPUT_SPEED_DURATION_MS = 50

// 平均输出速度(t/s):真实输出量除以完整请求耗时,包含推理阶段.
// client 日志优先使用服务端按真实输出快照计算的值,不依赖内部 adapterMeta.
export const calcOutputTokenSpeed = (row) => {
  if (Number(row?.imageCount) > 0) return null
  if (row && Object.hasOwn(row, 'outputTokenSpeed')) {
    const speed = row.outputTokenSpeed
    return typeof speed === 'number' && Number.isFinite(speed) && speed > 0 ? speed : null
  }
  const outputTokens = resolveSpeedOutputTokens(row)
  const duration = Number(row?.duration) || 0
  if (!Number.isFinite(outputTokens) || outputTokens <= 0 || !Number.isFinite(duration) || duration < MIN_OUTPUT_SPEED_DURATION_MS) return null
  return outputTokens / duration * 1000
}

export const formatOutputTokenSpeed = (row) => {
  const speed = calcOutputTokenSpeed(row)
  if (speed == null) return '-'
  if (speed >= 100) return `${Math.round(speed)} t/s`
  if (speed >= 10) return `${speed.toFixed(1)} t/s`
  return `${speed.toFixed(2)} t/s`
}

export const formatOutputTps = (row) => {
  const tps = row && Object.hasOwn(row, 'outputTps') ? row.outputTps : calcOutputTokenSpeed(row)
  return typeof tps === 'number' && Number.isFinite(tps) && tps > 0 ? `${tps >= 100 ? Math.round(tps) : tps.toFixed(1)} tok/s` : '—'
}
