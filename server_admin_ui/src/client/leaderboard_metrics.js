const CATEGORY_ALIASES = {
  gpu: 'desktop_gpu',
  cpu: 'desktop_cpu',
  mobile_soc: 'phone_soc',
}

export function leaderboardMetricsForCategory(categories, category) {
  const key = CATEGORY_ALIASES[category] || category
  const metrics = categories.find((entry) => entry.key === key)?.leaderboardMetrics
  return Array.isArray(metrics) && metrics.length
    ? metrics
    : [{ key: 'tier_score', label: '综合评分' }]
}

export function normalizeLeaderboardMetric(metrics, metric) {
  return metrics.some((entry) => entry.key === metric) ? metric : 'tier_score'
}
