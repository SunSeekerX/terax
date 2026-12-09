import assert from 'node:assert/strict'
import { test } from 'node:test'

import { buildMergedRowData, formatBenchmarkScenario } from '../src/client/catalog_columns.js'

const sourceHash = '0123456789abcdef0123456789abcdef'

test('benchmark labels retain their base scenario with legacy and hashed source suffixes', () => {
  const cases = [
    [undefined, '默认场景'],
    ['default', '默认场景'],
    ['default__lab', '默认场景 (lab)'],
    ['single__lab', '单路单卡 (lab)'],
    [` single__src_${sourceHash} `, `单路单卡 (src_${sourceHash})`],
    [`hdr_peak_10pct__src_${sourceHash}`, `HDR 10% 窗口峰值 (src_${sourceHash})`],
  ]
  for (const [scenario, label] of cases) {
    assert.equal(formatBenchmarkScenario(scenario), label)
  }
})

test('single and default benchmarks remain preferred to peak after source disambiguation', () => {
  for (const base of ['single', 'default']) {
    for (const [suffix, source] of [['', 'single lab'], ['__lab', 'lab'], [`__src_${sourceHash}`, 'single lab'], ['__quad_lab', 'quad lab']]) {
      const benchmarks = [
        { suite: 'passmark_cpu_mark', scenario: 'peak', score: 999, unit: 'pts', source: 'peak lab' },
        { suite: 'passmark_cpu_mark', scenario: base + suffix, score: 123, unit: 'pts', source },
      ]
      const result = buildMergedRowData({ category: 'desktop_cpu', specs: {}, benchmarks })
      assert.equal(result.topBenchmarks[0].text, '123', base + suffix)
      assert.equal(result.topBenchmarks[0].source, source)
      assert.equal(benchmarks[0].scenario, 'peak', 'selection must not reorder the source records')
    }
  }
})

test('HDR source labels cannot masquerade as measurement windows or specifications', () => {
  const benchmarks = [
    { suite: 'display_peak_nits_hdr', scenario: 'hdr_peak_100pct__2pct_spec_lab', score: 250, unit: 'nits' },
    { suite: 'display_peak_nits_hdr', scenario: `hdr_peak_10pct__src_${sourceHash}`, score: 444, unit: 'nits' },
  ]
  const result = buildMergedRowData({ category: 'monitor', specs: {}, benchmarks })
  assert.equal(result.topBenchmarks[0].text, '444 nit')
})

test('HDR 2 percent measurements retain priority with hashed source suffixes', () => {
  const benchmarks = [
    { suite: 'display_peak_nits_hdr', scenario: 'hdr_peak_10pct', score: 444, unit: 'nits' },
    { suite: 'display_peak_nits_hdr', scenario: `hdr_peak_2pct__src_${sourceHash}`, score: 1000, unit: 'nits' },
  ]
  const result = buildMergedRowData({ category: 'monitor', specs: {}, benchmarks })
  assert.equal(result.topBenchmarks[0].text, '1,000 nit')
})

test('custom double-underscore scenarios retain their complete display text', () => {
  for (const scenario of ['original__scenario', 'custom_scene__lab', 'original__scenario__detail', 'original__src_short']) {
    assert.equal(formatBenchmarkScenario(scenario), scenario)
    assert.equal(formatBenchmarkScenario(scenario, 'lab'), scenario)
  }
  assert.equal(formatBenchmarkScenario('single__custom_mode', 'another lab'), 'single__custom_mode')
  assert.equal(formatBenchmarkScenario('single__lab', 'Lab'), '单路单卡 (lab)')
})

test('custom scenario segments continue participating in ranking', () => {
  const benchmarks = [
    { suite: 'passmark_cpu_mark', scenario: 'original__multi_socket', score: 3000, unit: 'pts', source: 'custom lab' },
    { suite: 'passmark_cpu_mark', scenario: 'peak', score: 999, unit: 'pts', source: 'peak lab' },
  ]
  const result = buildMergedRowData({ category: 'desktop_cpu', specs: {}, benchmarks })
  assert.equal(result.topBenchmarks[0].text, '999')
})

test('an unmatched source does not turn a custom scenario into a single-socket result', () => {
  const benchmarks = [
    { suite: 'passmark_cpu_mark', scenario: 'peak', score: 999, unit: 'pts', source: 'peak lab' },
    { suite: 'passmark_cpu_mark', scenario: 'single__custom_mode', score: 123, unit: 'pts', source: 'another lab' },
  ]
  const result = buildMergedRowData({ category: 'desktop_cpu', specs: {}, benchmarks })
  assert.equal(result.topBenchmarks[0].text, '999')
})
