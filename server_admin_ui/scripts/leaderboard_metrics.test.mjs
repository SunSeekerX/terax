import assert from 'node:assert/strict'
import { test } from 'node:test'

import { leaderboardMetricsForCategory, normalizeLeaderboardMetric } from '../src/client/leaderboard_metrics.js'

const categories = [
  {
    key: 'desktop_gpu',
    leaderboardMetrics: [
      { key: 'tier_score', label: '综合评分' },
      { key: 'vram_per_1k_cny', label: '每千元显存', unit: 'GB/千元' },
    ],
  },
  {
    key: 'desktop_cpu',
    leaderboardMetrics: [
      { key: 'tier_score', label: '综合评分' },
      { key: 'cores', label: '物理核心' },
      { key: 'l3_cache_mb', label: 'L3三级缓存', unit: 'MB' },
    ],
  },
  {
    key: 'phone_soc',
    leaderboardMetrics: [
      { key: 'tier_score', label: '综合评分' },
      { key: 'sustained_5w_score', label: '5W稳态分' },
    ],
  },
]

test('leaderboard options come exclusively from the selected category metadata', () => {
  const gpu = leaderboardMetricsForCategory(categories, 'desktop_gpu')
  const cpu = leaderboardMetricsForCategory(categories, 'desktop_cpu')
  assert.deepEqual(gpu, categories[0].leaderboardMetrics)
  assert.deepEqual(cpu, categories[1].leaderboardMetrics)
  assert.equal(cpu.some((metric) => metric.key === 'vram_per_1k_cny'), false)
  assert.equal(gpu.some((metric) => metric.key === 'sustained_5w_score'), false)
})

test('changing categories resets unsupported metrics while preserving supported metrics', () => {
  const gpu = leaderboardMetricsForCategory(categories, 'desktop_gpu')
  let metric = normalizeLeaderboardMetric(gpu, 'vram_per_1k_cny')
  assert.equal(metric, 'vram_per_1k_cny')
  const cpu = leaderboardMetricsForCategory(categories, 'desktop_cpu')
  metric = normalizeLeaderboardMetric(cpu, metric)
  assert.equal(metric, 'tier_score')
  assert.equal(normalizeLeaderboardMetric(cpu, 'l3_cache_mb'), 'l3_cache_mb')
  assert.equal(normalizeLeaderboardMetric(cpu, 'invented_metric'), 'tier_score')
})

test('legacy aggregate categories use their registered default category metadata', () => {
  for (const [alias, key] of [['gpu', 'desktop_gpu'], ['cpu', 'desktop_cpu'], ['mobile_soc', 'phone_soc']]) {
    assert.deepEqual(leaderboardMetricsForCategory(categories, alias), leaderboardMetricsForCategory(categories, key))
  }
})

test('missing metadata exposes only the universal tier score', () => {
  for (const list of [[], [{ key: 'desktop_gpu' }], [{ key: 'desktop_gpu', leaderboardMetrics: [] }]]) {
    const metrics = leaderboardMetricsForCategory(list, 'desktop_gpu')
    assert.deepEqual(metrics, [{ key: 'tier_score', label: '综合评分' }])
    assert.equal(normalizeLeaderboardMetric(metrics, 'vram_per_1k_cny'), 'tier_score')
  }
})
