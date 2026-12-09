<template>
  <div class="tx-card p-3.5 flex-1 min-h-0 flex flex-col gap-2.5" data-testid="tier-echarts-scatter">
    <div class="shrink-0 flex flex-wrap items-center justify-between gap-2">
      <div>
        <div class="font-bold text-sm flex items-center gap-2">
          <Icon icon="lucide:scatter-chart" class="w-4 h-4" style="color: var(--tx-accent)" />
          <span>ECharts 性价比 / 能效帕累托前沿气泡图</span>
        </div>
        <div class="text-xs mt-0.5" style="color: var(--tx-text-muted)">
          虚线标出同价位 / 同功耗下的帕累托最优天花板；气泡面积映射显存 / 核心规模，滚轮缩放，点击气泡打开硬件详情。
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div
          class="flex items-center p-0.5 rounded-[9px] border"
          style="background: var(--tx-input); border-color: var(--tx-border);"
        >
          <button
            v-for="opt in scatterLimitOptions"
            :key="opt.value"
            type="button"
            class="px-2 py-1 rounded-[7px] border-0 text-xs font-semibold cursor-pointer transition"
            :style="maxPoints === opt.value ? activeToggleStyle : idleToggleStyle"
            @click="maxPoints = opt.value"
          >
            {{ opt.value === 0 ? `全部(${rankList.length})` : opt.label }}
          </button>
        </div>

        <div
          class="flex items-center p-0.5 rounded-[9px] border"
          style="background: var(--tx-input); border-color: var(--tx-border);"
        >
          <button
            v-for="ax in xAxisModes"
            :key="ax.id"
            type="button"
            class="px-2.5 py-1 rounded-[7px] border-0 text-xs font-semibold cursor-pointer transition"
            :style="xMode === ax.id ? activeToggleStyle : idleToggleStyle"
            @click="xMode = ax.id"
          >
            {{ ax.label }}
          </button>
        </div>
      </div>
    </div>

    <div ref="chartElRef" class="w-full flex-1 min-h-[380px]" />
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'

const props = defineProps({
  rankCat: { type: String, required: true },
  rankMetric: { type: String, required: true },
  rankList: { type: Array, default: () => [] },
  columns: { type: Array, default: () => [] },
  resolveColumn: { type: Function, required: true },
})

const emit = defineEmits(['select-item'])

const chartElRef = ref(null)
const xMode = ref('price')
const maxPoints = ref(120)

const scatterLimitOptions = [
  { value: 120, label: 'Top 120' },
  { value: 300, label: 'Top 300' },
  { value: 0, label: '全部' },
]

const xAxisModes = [
  { id: 'price', label: 'X轴：参考市价 (¥)', unit: '元', lowerIsBetter: true },
  { id: 'tdp', label: 'X轴：标称功耗 (W)', unit: 'W', lowerIsBetter: true },
  { id: 'bw', label: 'X轴：显存/内存带宽', unit: 'GB/s', lowerIsBetter: false },
]

const activeToggleStyle = { background: 'var(--tx-card)', color: 'var(--tx-accent)', boxShadow: 'var(--tx-shadow-card)' }
const idleToggleStyle = { background: 'transparent', color: 'var(--tx-text-muted)' }

let chart = null
let resizeObserver = null
let themeObserver = null

function extractX(item) {
  if (xMode.value === 'price') return Number(item.refStreetCny) || 0
  if (xMode.value === 'tdp') return Number(item.tdpWatts) || 0
  return Number(item.specs?.memory_bandwidth_gbs) || Number(item.specs?.l3_cache_mb) || Number(item.specs?.npu_tops) || 0
}

function extractSize(item) {
  const s = item.specs || {}
  if (['gpu', 'desktop_gpu', 'laptop_gpu', 'ai_gpu', 'workstation_gpu'].includes(item.category)) return Math.max(18, Math.min(54, 14 + Math.sqrt(Number(s.vram_gb) || 8) * 5.2))
  if (['cpu', 'desktop_cpu', 'laptop_cpu', 'server_cpu'].includes(item.category)) return Math.max(20, Math.min(50, 14 + Math.sqrt(Number(s.cores) || 8) * 6.5))
  return Math.max(20, Math.min(48, 16 + Math.sqrt(Number(s.npu_tops) || 30) * 3.5))
}

// 计算帕累托最优前沿（当 lowerIsBetter=true：相同或更低 X 下获得最高 Y）
function computePareto(points, lowerIsBetter) {
  const valid = points.filter((p) => p.x > 0 && p.y > 0)
  if (valid.length < 2) return []
  const sorted = valid.slice().sort((a, b) => (lowerIsBetter ? a.x - b.x || b.y - a.y : b.x - a.x || b.y - a.y))
  const frontier = []
  let bestY = -Infinity
  for (const p of sorted) {
    if (p.y > bestY) {
      frontier.push(p)
      bestY = p.y
    }
  }
  return frontier.sort((a, b) => a.x - b.x)
}

function renderChart() {
  if (!chart) return
  const style = getComputedStyle(document.documentElement)
  const textColor = style.getPropertyValue('--tx-text').trim() || '#e2e8f2'
  const mutedColor = style.getPropertyValue('--tx-text-muted').trim() || '#66748d'
  const dividerColor = style.getPropertyValue('--tx-divider').trim() || '#1e2636'
  const cardBg = style.getPropertyValue('--tx-card-solid').trim() || style.getPropertyValue('--tx-card').trim() || '#151b27'
  const accentColor = style.getPropertyValue('--tx-accent').trim() || '#3b82f6'
  const cyanColor = style.getPropertyValue('--tx-cyan').trim() || '#38bdf8'

  const axMeta = xAxisModes.find((m) => m.id === xMode.value) || xAxisModes[0]
  const sourceList = maxPoints.value > 0 ? props.rankList.slice(0, maxPoints.value) : props.rankList
  const allPoints = []
  const seriesByCol = new Map()

  for (const row of sourceList) {
    const xVal = extractX(row.item)
    const yVal = Number(row.metricValue) || 0
    if (xVal <= 0 || yVal <= 0) continue
    const col = props.resolveColumn(row.item)
    const pt = {
      name: row.item.displayName,
      x: xVal,
      y: yVal,
      value: [xVal, yVal, extractSize(row.item)],
      row,
      col,
    }
    allPoints.push(pt)
    if (!seriesByCol.has(col.key)) {
      seriesByCol.set(col.key, { meta: col, data: [] })
    }
    seriesByCol.get(col.key).data.push(pt)
  }

  const pareto = computePareto(allPoints, axMeta.lowerIsBetter)
  const paretoSet = new Set(pareto.map((p) => p.row.item.slug))
  const isDense = allPoints.length > 90

  const series = Array.from(seriesByCol.values()).map(({ meta, data }) => ({
    name: meta.label,
    type: 'scatter',
    large: isDense,
    largeThreshold: 200,
    symbolSize: (val) => (isDense ? Math.max(10, Math.round((val[2] || 22) * 0.62)) : val[2] || 24),
    data,
    itemStyle: isDense
      ? {
          color: meta.color,
          opacity: 0.82,
          borderColor: '#ffffff44',
          borderWidth: 1,
        }
      : {
          color: new echarts.graphic.RadialGradient(0.35, 0.3, 0.85, [
            { offset: 0, color: '#ffffff' },
            { offset: 0.25, color: meta.color },
            { offset: 1, color: meta.color },
          ]),
          opacity: 0.88,
          shadowBlur: 10,
          shadowColor: `${meta.color}44`,
          borderColor: '#ffffff55',
          borderWidth: 1.5,
        },
    emphasis: {
      scale: 1.25,
      focus: 'series',
    },
    label: {
      show: true,
      position: 'top',
      distance: 5,
      color: textColor,
      fontSize: 11,
      fontWeight: 600,
      formatter: (p) => {
        const slug = p.data?.row?.item?.slug
        const rank = p.data?.row?.rank || 9999
        if (isDense && rank > 24 && !paretoSet.has(slug)) return ''
        return String(p.data?.name || '').replace(/^(NVIDIA|AMD|Intel|Qualcomm|MediaTek|Apple)\s+/i, '').slice(0, 18)
      },
    },
    labelLayout: isDense
      ? { hideOverlap: true }
      : { hideOverlap: true, moveOverlap: 'shiftY' },
  }))

  if (pareto.length >= 2) {
    series.push({
      name: '帕累托最优前沿',
      type: 'line',
      smooth: 0.28,
      symbol: 'circle',
      symbolSize: 6,
      z: 1,
      silent: true,
      data: pareto.map((p) => [p.x, p.y]),
      lineStyle: {
        color: cyanColor,
        width: 2,
        type: 'dashed',
        shadowBlur: 8,
        shadowColor: `${cyanColor}66`,
      },
      itemStyle: { color: cyanColor },
    })
  }

  chart.setOption({
    backgroundColor: 'transparent',
    animationDuration: 420,
    grid: { top: 52, left: 62, right: 32, bottom: 52 },
    legend: {
      top: 4,
      textStyle: { color: mutedColor, fontSize: 12 },
      itemGap: 14,
    },
    tooltip: {
      trigger: 'item',
      backgroundColor: cardBg,
      borderColor: accentColor,
      borderWidth: 1,
      textStyle: { color: textColor, fontSize: 12 },
      formatter: (params) => {
        const d = params.data
        if (!d?.row) return ''
        const esc = (v) =>
          String(v ?? '')
            .replace(/&/g, '&amp;')
            .replace(/</g, '&lt;')
            .replace(/>/g, '&gt;')
            .replace(/"/g, '&quot;')
            .replace(/'/g, '&#39;')
        const it = d.row.item
        const s = it.specs || {}
        const vram = s.vram_gb ? `${s.vram_gb}GB ${s.vram_type || ''}` : s.cores ? `${s.cores}C/${s.threads}T` : it.architecture || ''
        const safeAccent = /^#[0-9a-fA-F]{3,8}$|^rgb\([\d,\s.]+\)$/.test(String(accentColor || '').trim())
          ? String(accentColor).trim()
          : '#38bdf8'
        return [
          `<div style="font-weight:700;margin-bottom:4px;">${esc(it.displayName)} ${it.isModded ? '<span style="color:#f43f5e">[魔改]</span>' : ''}</div>`,
          `<div style="opacity:.85">总榜排名：<b>#${esc(d.row.rank)}</b> · 阵营：${esc(d.col.label)}</div>`,
          `<div>当前指标：<b style="color:${safeAccent}">${esc(d.y)}</b></div>`,
          `<div>${esc(axMeta.label.replace('X轴：', ''))}：<b>${esc(d.x.toLocaleString())} ${esc(axMeta.unit)}</b></div>`,
          vram ? `<div style="opacity:.8;margin-top:2px;">核心规格：${esc(vram)}</div>` : '',
          `<div style="opacity:.65;font-size:11px;margin-top:4px;">点击气泡查看完整接口与算力规格</div>`,
        ].join('')
      },
    },
    dataZoom: [
      { type: 'inside', xAxisIndex: 0 },
      { type: 'inside', yAxisIndex: 0 },
    ],
    xAxis: {
      type: 'value',
      name: axMeta.label.replace('X轴：', ''),
      nameLocation: 'middle',
      nameGap: 30,
      nameTextStyle: { color: mutedColor, fontSize: 12 },
      axisLabel: { color: mutedColor },
      axisLine: { lineStyle: { color: dividerColor } },
      splitLine: { lineStyle: { color: dividerColor, type: 'dashed' } },
      scale: true,
    },
    yAxis: {
      type: 'value',
      name: '当前评分 / 指标',
      nameTextStyle: { color: mutedColor, fontSize: 12 },
      axisLabel: { color: mutedColor },
      axisLine: { lineStyle: { color: dividerColor } },
      splitLine: { lineStyle: { color: dividerColor, type: 'dashed' } },
      scale: true,
    },
    series,
  }, true)
}

onMounted(() => {
  if (!chartElRef.value) return
  chart = echarts.init(chartElRef.value)
  chart.on('click', (params) => {
    if (params?.data?.row?.item) {
      emit('select-item', params.data.row.item)
    }
  })
  renderChart()

  resizeObserver = new ResizeObserver(() => {
    chart?.resize()
  })
  resizeObserver.observe(chartElRef.value)

  themeObserver = new MutationObserver(() => renderChart())
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['data-terax-theme', 'data-terax-preset', 'style'],
  })
})

watch(() => [props.rankList, props.columns, props.rankMetric, xMode.value, maxPoints.value], () => renderChart())

onBeforeUnmount(() => {
  if (resizeObserver) resizeObserver.disconnect()
  if (themeObserver) themeObserver.disconnect()
  if (chart) {
    chart.dispose()
    chart = null
  }
})
</script>
