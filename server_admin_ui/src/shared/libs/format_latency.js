// 延迟显示格式化的单一实现收口.
// mode 锁定旧调用面文案,禁止静默改默认行为:
// - probe: 后端探测(backend_config);undefined->'' / -1->超时 / 其余固定 Nms
// - duration: 请求耗时;空/0->'-' / >=1000 进位到 0.1s
// - proxy: 代理池均延(proxy_pool);与 duration 同形,保留 mode 名对齐调用语义
// - trace: 链路阶段耗时(request_trace);null/空串/非数字->'-' / 0 显示 0ms / <1000 取整 ms

export const formatLatency = (ms, mode = 'duration') => {
  if (mode === 'probe') {
    if (ms === undefined) return ''
    if (ms === -1) return '超时'
    return `${ms}ms`
  }
  if (mode === 'trace') {
    if (ms == null || ms === '') return '-'
    const n = Number(ms)
    if (!Number.isFinite(n)) return '-'
    return n >= 1000 ? `${(n / 1000).toFixed(1)}s` : `${Math.round(n)}ms`
  }
  if (mode === 'proxy') {
    if (!ms || ms === 0) return '-'
    if (ms >= 1000) return (ms / 1000).toFixed(1) + 's'
    return ms + 'ms'
  }
  // duration(默认,最常见调用面)
  if (!ms) return '-'
  return ms >= 1000 ? (ms / 1000).toFixed(1) + 's' : ms + 'ms'
}
