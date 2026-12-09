<template>
  <el-drawer
    :model-value="visible"
    :title="item?.displayName || '硬件档案详情'"
    size="620px"
    class="tx-detail-drawer"
    @update:model-value="$emit('update:visible', $event)"
  >
    <div v-if="item" class="flex flex-col gap-4 text-[13px]">
      <!-- 硬件封面图区 -->
      <div
        class="relative rounded-xl overflow-hidden border"
        style="border-color: var(--tx-border); background: var(--tx-media-bg); aspect-ratio: 16 / 10;"
      >
        <img
          v-if="item.imageUrl && !imgFailed"
          :src="item.imageUrl"
          :alt="item.displayName"
          class="w-full h-full object-contain p-3"
          @error="imgFailed = true"
        />
        <div v-else class="w-full h-full flex flex-col items-center justify-center gap-2 text-slate-400">
          <Icon icon="lucide:cpu" class="w-10 h-10 opacity-60" />
          <span class="tx-mono text-xs opacity-70">{{ item.slug }}</span>
        </div>
        <div class="absolute top-2.5 left-2.5 flex flex-wrap items-center gap-1.5">
          <BrandBadge v-if="item.brand" :brand="item.brand" size="sm" class="backdrop-blur-md" />
          <span class="tx-pill tx-pill-neutral backdrop-blur-sm">{{ categoryLabel }}</span>
          <span v-if="item.dieCode" class="tx-pill tx-pill-cyan tx-mono backdrop-blur-sm">{{ item.dieCode }}</span>
        </div>
        <div class="absolute top-2.5 right-2.5">
          <span v-if="item.isModded" class="tx-pill tx-pill-danger">魔改档案 · {{ item.modType || 'mod' }}</span>
          <span v-else-if="item.kind === 'variant'" class="tx-pill tx-pill-accent">非公变体</span>
          <span v-else class="tx-pill tx-pill-neutral">标准基准</span>
        </div>
      </div>

      <!-- 关键指标卡 -->
      <div class="grid grid-cols-3 gap-2.5 tx-tabular">
        <div class="tx-card p-3">
          <div class="text-[11px]" style="color: var(--tx-text-muted)">天梯评分</div>
          <div class="text-lg font-bold tx-mono mt-0.5" style="color: var(--tx-accent)">{{ item.tierScore || '-' }}</div>
        </div>
        <div class="tx-card p-3">
          <div class="text-[11px]" style="color: var(--tx-text-muted)">
            {{ item.category === 'psu' ? '额定功率' : item.category === 'cooler' ? '解热上限' : '标称功耗' }}
          </div>
          <div class="text-lg font-bold tx-mono mt-0.5 inline-flex items-center gap-1" style="color: var(--tx-orange)">
            <span>{{ drawerPowerWatts > 0 ? `${drawerPowerWatts}W` : '-' }}</span>
            <span
              v-if="drawerPowerWatts > 0 && drawerPowerEstimated"
              class="text-[10px] px-1.5 py-0 rounded font-semibold"
              style="background: var(--tx-warning-soft); color: var(--tx-warning)"
            >≈估算</span>
          </div>
        </div>
        <div class="tx-card p-3">
          <div class="text-[11px]" style="color: var(--tx-text-muted)">
            {{ item.refStreetCny > 0 ? '参考市价' : item.msrpCny > 0 ? (isMsrpFxConverted(item) ? '美元折算价' : '参考首发价') : '参考市价' }}
          </div>
          <div class="text-lg font-bold tx-mono mt-0.5 inline-flex items-center gap-1" style="color: var(--tx-success)">
            <span>{{ item.refStreetCny > 0 ? `¥${item.refStreetCny.toLocaleString()}` : item.msrpCny > 0 ? `¥${item.msrpCny.toLocaleString()}` : '-' }}</span>
            <span
              v-if="item.refStreetCny > 0 && isStreetPriceEstimated(item)"
              class="text-[10px] px-1.5 py-0 rounded font-semibold"
              style="background: var(--tx-warning-soft); color: var(--tx-warning)"
            >≈估算</span>
            <span
              v-else-if="!(item.refStreetCny > 0) && item.msrpCny > 0 && isMsrpFxConverted(item)"
              class="text-[10px] px-1.5 py-0 rounded font-semibold"
              style="background: var(--tx-warning-soft); color: var(--tx-warning)"
            >≈汇率</span>
          </div>
        </div>
      </div>

      <!-- 快捷操作条 -->
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="tx-btn-primary flex-1" @click="$emit('toggle-compare', item)">
          <Icon :icon="inCompare ? 'lucide:check' : 'lucide:git-compare-arrows'" class="w-4 h-4" />
          <span>{{ inCompare ? '已在对比台' : '加入横向对比' }}</span>
        </button>
        <button
          v-if="isGpuCategory(item.category) || item.category === 'device'"
          type="button"
          class="tx-btn-ghost"
          @click="$emit('send-ai', item)"
        >
          <Icon icon="lucide:sparkles" class="w-4 h-4" />
          <span>测 AI 算力</span>
        </button>
        <button
          v-if="isGpuCategory(item.category) || isCpuCategory(item.category) || ['motherboard', 'ram', 'psu', 'pc_case', 'cooler'].includes(item.category)"
          type="button"
          class="tx-btn-ghost"
          @click="$emit('send-builder', item)"
        >
          <Icon icon="lucide:wrench" class="w-4 h-4" />
          <span>加入装机单</span>
        </button>
      </div>

      <!-- 魔改 / 避坑警示 -->
      <div
        v-if="item.knownPitfalls?.length"
        class="rounded-xl border p-3.5 space-y-2"
        style="border-color: var(--tx-danger); background: var(--tx-danger-soft);"
      >
        <div class="flex items-center gap-1.5 font-semibold text-xs" style="color: var(--tx-danger)">
          <Icon icon="lucide:triangle-alert" class="w-4 h-4" />
          <span>已知坑点与避雷指南</span>
        </div>
        <ul class="m-0 pl-4 space-y-1 text-xs leading-relaxed" style="color: var(--tx-text)">
          <li v-for="(p, idx) in item.knownPitfalls" :key="idx">{{ p }}</li>
        </ul>
      </div>

      <!-- 驱动 & 质保 -->
      <div class="tx-card p-3.5 space-y-2 text-xs">
        <div class="flex justify-between gap-3">
          <span style="color: var(--tx-text-muted)">标识 Slug</span>
          <span class="tx-mono font-medium">{{ item.slug }}</span>
        </div>
        <div class="flex justify-between gap-3">
          <span style="color: var(--tx-text-muted)">品牌 / 架构</span>
          <span>{{ item.brand }} {{ item.architecture ? `· ${item.architecture}` : '' }}</span>
        </div>
        <div v-if="item.warrantyPolicy" class="flex justify-between gap-3">
          <span style="color: var(--tx-text-muted)">质保政策</span>
          <span class="text-right">{{ item.warrantyPolicy }}</span>
        </div>
        <div v-if="item.driverNotes" class="pt-2 border-t" style="border-color: var(--tx-divider)">
          <div class="mb-1" style="color: var(--tx-text-muted)">驱动 / BIOS 要求</div>
          <div class="leading-relaxed">{{ item.driverNotes }}</div>
        </div>
      </div>

      <!-- 导热垫厚度清单（全量虚拟表格 + 参数列表头） -->
      <div v-if="item.thermalPads?.length" class="tx-card overflow-hidden">
        <div
          class="px-3.5 py-2.5 border-b font-semibold text-xs flex items-center justify-between gap-2"
          style="border-color: var(--tx-divider); background: var(--tx-surface-sub);"
        >
          <span class="flex items-center gap-1.5">
            <Icon icon="lucide:thermometer" class="w-4 h-4" style="color: var(--tx-cyan)" />
            <span>原厂导热垫厚度规格（清灰翻新速查）</span>
          </span>
          <span class="tx-mono text-[11px]" style="color: var(--tx-text-muted)">{{ item.thermalPads.length }} 项</span>
        </div>
        <DataTable
          ref="thermalTableRef"
          compact
          fixed-layout
          :columns="thermalPadColumns"
          :rows="item.thermalPads"
          :row-key="(r, idx) => `${r.zone}_${idx}`"
          max-height="220px"
          :mobile-fill="false"
          :estimate-size="40"
        >
          <template #cell-zone="{ row }">
            <span class="font-medium">{{ row.zone }}</span>
          </template>
          <template #cell-thicknessMm="{ row }">
            <span class="tx-mono font-bold" style="color: var(--tx-cyan)">{{ row.thicknessMm }} mm</span>
          </template>
          <template #cell-conductivityWmk="{ row }">
            <span class="tx-mono" style="color: var(--tx-text-secondary)">
              {{ row.conductivityWmk ? `${row.conductivityWmk} W/mK` : '--' }}
            </span>
          </template>
          <template #cell-notes="{ row }">
            <span class="text-xs" style="color: var(--tx-text-muted)">{{ row.notes || '--' }}</span>
          </template>
        </DataTable>
      </div>

      <!-- 实测基准跑分（全量虚拟表格 + 参数列表头） -->
      <div v-if="item.benchmarks?.length" class="tx-card overflow-hidden">
        <div
          class="px-3.5 py-2.5 border-b font-semibold text-xs flex items-center justify-between gap-2"
          style="border-color: var(--tx-divider); background: var(--tx-surface-sub);"
        >
          <span class="flex items-center gap-1.5">
            <Icon icon="lucide:gauge" class="w-4 h-4" style="color: var(--tx-accent)" />
            <span>实测基准跑分</span>
          </span>
          <span class="tx-mono text-[11px]" style="color: var(--tx-text-muted)">{{ item.benchmarks.length }} 项</span>
        </div>
        <DataTable
          ref="benchmarkTableRef"
          compact
          fixed-layout
          :columns="benchmarkColumns"
          :rows="item.benchmarks"
          :row-key="(bm, idx) => `${bm.suite}_${bm.scenario || ''}_${idx}`"
          max-height="240px"
          :mobile-fill="false"
          :estimate-size="38"
        >
          <template #cell-suite="{ row }">
            <span class="tx-mono font-semibold text-xs" :title="row.suite">{{ resolveBenchmarkLabel(row.suite) }}</span>
          </template>
          <template #cell-scenario="{ row }">
            <span class="text-xs" style="color: var(--tx-text-secondary)" :title="row.scenario || 'default'">{{ formatBenchmarkScenario(row.scenario, row.source) }}</span>
          </template>
          <template #cell-source="{ row }">
            <span class="text-xs break-words" style="color: var(--tx-text-secondary)" :title="row.source?.trim() || '来源未标注'">{{ row.source?.trim() || '来源未标注' }}</span>
          </template>
          <template #cell-score="{ row }">
            <span class="tx-mono font-bold" :style="{ color: benchmarkColor(row.suite) }">
              {{ row.score }}
            </span>
          </template>
          <template #cell-unit="{ row }">
            <span class="tx-mono text-xs" style="color: var(--tx-text-muted)">{{ formatBenchmarkUnit(row.unit) || '--' }}</span>
          </template>
        </DataTable>
      </div>

      <!-- 完整规格参数表 -->
      <div class="tx-card overflow-hidden">
        <div
          class="px-3.5 py-2.5 border-b space-y-2"
          style="border-color: var(--tx-divider); background: var(--tx-surface-sub);"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="font-semibold text-xs">完整规格参数</span>
            <div class="flex items-center gap-1.5">
              <span class="tx-pill tx-pill-neutral tx-mono">{{ filteredSpecRows.length }}/{{ allSpecRows.length }} 项</span>
              <span v-if="deltaKeys.size" class="tx-pill tx-pill-warning">含 {{ deltaKeys.size }} 项非公/魔改改动</span>
            </div>
          </div>
          <div class="flex flex-wrap items-center gap-1">
            <button
              type="button"
              class="px-2 py-0.5 rounded-full text-[11px] font-medium border cursor-pointer transition"
              :style="specGroupFilter === 'all' ? activePillStyle : idlePillStyle"
              @click="specGroupFilter = 'all'"
            >
              全部 ({{ allSpecRows.length }})
            </button>
            <button
              v-for="group in groupedSpecs"
              :key="group.key"
              type="button"
              class="px-2 py-0.5 rounded-full text-[11px] font-medium border cursor-pointer transition"
              :style="specGroupFilter === group.key ? activePillStyle : idlePillStyle"
              @click="specGroupFilter = group.key"
            >
              {{ group.label }} ({{ group.rows.length }})
            </button>
            <button
              v-if="deltaKeys.size"
              type="button"
              class="px-2 py-0.5 rounded-full text-[11px] font-medium border cursor-pointer transition"
              :style="specGroupFilter === 'delta' ? warningPillStyle : idlePillStyle"
              @click="specGroupFilter = 'delta'"
            >
              仅看改动项 ({{ deltaKeys.size }})
            </button>
          </div>
        </div>

        <DataTable
          ref="specTableRef"
          compact
          fixed-layout
          :columns="specColumns"
          :rows="filteredSpecRows"
          row-key="key"
          max-height="420px"
          :mobile-fill="false"
          :estimate-size="38"
          empty-text="暂无工程参数记录"
        >
          <template #cell-groupLabel="{ row }">
            <span class="inline-flex items-center gap-1 text-[11px] whitespace-nowrap" :style="{ color: row.groupColor }">
              <Icon :icon="row.groupIcon" class="w-3 h-3 shrink-0" />
              <span>{{ row.groupLabel }}</span>
            </span>
          </template>
          <template #cell-label="{ row }">
            <span class="font-medium text-xs">{{ row.label }}</span>
          </template>
          <template #cell-value="{ row }">
            <span
              class="tx-mono font-semibold text-xs"
              :class="row.tone?.pill && !row.isDelta ? 'px-2 py-0.5 rounded-full text-[11px]' : ''"
              :style="row.isDelta
                ? { color: 'var(--tx-warning)' }
                : row.tone?.pill
                  ? { color: row.tone.color, background: row.tone.bg }
                  : { color: row.tone?.color || 'var(--tx-text)' }"
            >
              {{ row.value }}
            </span>
          </template>
          <template #cell-source="{ row }">
            <span
              class="tx-pill !py-0 !text-[10.5px]"
              :class="row.isDelta ? 'tx-pill-warning' : row.isEstimated ? 'tx-pill-warning' : row.derivedFromCluster ? 'tx-pill-accent' : 'tx-pill-neutral'"
              :title="row.isEstimated ? '该字段基于同级结构规律估算，装机/采购前请核对官方实测规格' : undefined"
            >
              {{ row.isDelta ? '改版覆盖' : row.isEstimated ? '≈估算' : row.derivedFromCluster ? '核心簇解析' : '原厂规格' }}
            </span>
          </template>
        </DataTable>
      </div>
    </div>
  </el-drawer>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BrandBadge from './BrandBadge.vue'
import { formatBenchmarkScenario, formatBenchmarkUnit, isCpuCategory, isGpuCategory, resolveBenchmarkLabel } from '../catalog_columns.js'
import { groupItemSpecs, isMsrpFxConverted, isSpecEstimated, isStreetPriceEstimated } from '../specLabels.js'
import DataTable from './data_table.vue'

const props = defineProps({
  visible: Boolean,
  item: { type: Object, default: null },
  categoryLabel: { type: String, default: '' },
  inCompare: Boolean,
})

defineEmits(['update:visible', 'toggle-compare', 'send-ai', 'send-builder'])

const imgFailed = ref(false)
const specGroupFilter = ref('all')
const thermalTableRef = ref(null)
const benchmarkTableRef = ref(null)
const specTableRef = ref(null)

const drawerPowerWatts = computed(() => {
  const it = props.item
  if (!it || !(it.tdpWatts > 0)) return 0
  if (it.category === 'pc_case' && it.tdpWatts <= 10) return 0
  return it.tdpWatts
})
const drawerPowerEstimated = computed(() => Boolean(props.item?.category === 'cooler' && isSpecEstimated(props.item?.specs, 'max_tdp_watts')))

watch(() => props.item?.slug, () => {
  imgFailed.value = false
  specGroupFilter.value = 'all'
  thermalTableRef.value?.scrollToTop()
  benchmarkTableRef.value?.scrollToTop()
  specTableRef.value?.scrollToTop()
}, { flush: 'post' })

watch(specGroupFilter, () => {
  specTableRef.value?.scrollToTop()
}, { flush: 'post' })

const activePillStyle = { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)', borderColor: 'var(--tx-accent-border)' }
const warningPillStyle = { background: 'var(--tx-warning-soft)', color: 'var(--tx-warning)', borderColor: 'var(--tx-warning)' }
const idlePillStyle = { background: 'var(--tx-card)', color: 'var(--tx-text-secondary)', borderColor: 'var(--tx-border)' }

const thermalPadColumns = [
  { key: 'zone', label: '散热区域', minWidth: '140px' },
  { key: 'thicknessMm', label: '厚度 (mm)', width: '98px', align: 'right' },
  { key: 'conductivityWmk', label: '导热系数', width: '104px', align: 'right' },
  { key: 'notes', label: '翻新备注', minWidth: '140px' },
]

const benchmarkColumns = [
  { key: 'suite', label: '测试套件', minWidth: '140px' },
  { key: 'scenario', label: '测试场景', minWidth: '120px' },
  { key: 'source', label: '来源', minWidth: '140px' },
  { key: 'score', label: '实测成绩', width: '104px', align: 'right' },
  { key: 'unit', label: '单位', width: '88px', align: 'right' },
]

const specColumns = [
  { key: 'groupLabel', label: '所属维度', minWidth: '126px' },
  { key: 'label', label: '工程参数名', minWidth: '148px' },
  { key: 'value', label: '有效规格值', minWidth: '132px', align: 'right' },
  { key: 'source', label: '参数来源', width: '96px', align: 'center' },
]

const deltaKeys = computed(() => new Set(Object.keys(props.item?.deltaSpecs || {})))
const groupedSpecs = computed(() => groupItemSpecs(props.item?.specs || {}))

const allSpecRows = computed(() => {
  const list = []
  for (const g of groupedSpecs.value) {
    for (const r of g.rows) {
      list.push({
        ...r,
        groupKey: g.key,
        groupLabel: g.label,
        groupIcon: g.icon,
        groupColor: g.color,
        isDelta: deltaKeys.value.has(r.key),
      })
    }
  }
  return list
})

const filteredSpecRows = computed(() => {
  if (specGroupFilter.value === 'all') return allSpecRows.value
  if (specGroupFilter.value === 'delta') return allSpecRows.value.filter((r) => r.isDelta)
  return allSpecRows.value.filter((r) => r.groupKey === specGroupFilter.value)
})

function benchmarkColor(suite) {
  const s = String(suite || '').toLowerCase()
  if (s.includes('llama') || s.includes('ai') || s.includes('llm') || s.includes('sd')) return 'var(--tx-purple)'
  if (s.includes('3dmark') || s.includes('timespy')) return 'var(--tx-accent)'
  if (s.includes('cinebench') || s.includes('bandwidth')) return 'var(--tx-cyan)'
  return 'var(--tx-orange)'
}
</script>
