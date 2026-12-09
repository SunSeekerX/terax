<template>
  <div class="flex-1 min-h-0 flex flex-col gap-2.5">
    <!-- 顶栏标题 + 控制条 -->
    <div class="shrink-0 flex flex-wrap items-end justify-between gap-2">
      <div>
        <div class="flex items-center gap-2">
          <h1 class="m-0 text-lg font-bold">硬件性能 / 性价比多列天梯图</h1>
          <span class="tx-pill tx-pill-accent tx-mono">{{ rankList.length }} 款</span>
        </div>
        <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
          同一水平梯队内横向对齐不同品牌与平台，一眼看清同级卡皇、魔改大显存与甜品卡定位；点击任意卡片打开右侧详情抽屉。
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <!-- 四视图切换：天梯画布 / 彩条排行 / 3D 峰阵 / 性价比前沿 -->
        <div class="tx-seg-track flex-wrap">
          <button
            type="button"
            data-testid="tier-mode-proportional"
            class="tx-seg-item"
            :class="{ 'is-active': boardMode === 'proportional' }"
            @click="boardMode = 'proportional'"
          >
            <Icon icon="lucide:move" class="w-3.5 h-3.5" />
            <span>天梯画布</span>
          </button>
          <button
            type="button"
            data-testid="tier-mode-list"
            class="tx-seg-item"
            :class="{ 'is-active': boardMode === 'list' }"
            @click="boardMode = 'list'"
          >
            <Icon icon="lucide:bar-chart-horizontal" class="w-3.5 h-3.5" />
            <span>彩条排行</span>
          </button>
          <button
            type="button"
            data-testid="tier-mode-3d"
            class="tx-seg-item"
            :class="{ 'is-active': boardMode === 'stage3d' }"
            @click="boardMode = 'stage3d'"
          >
            <Icon icon="lucide:box" class="w-3.5 h-3.5" />
            <span>3D 峰阵</span>
          </button>
          <button
            type="button"
            data-testid="tier-mode-scatter"
            class="tx-seg-item"
            :class="{ 'is-active': boardMode === 'scatter' }"
            @click="boardMode = 'scatter'"
          >
            <Icon icon="lucide:scatter-chart" class="w-3.5 h-3.5" />
            <span>性价比前沿</span>
          </button>
        </div>

        <!-- 多列/3D/气泡分列维度：按阵营/品牌 vs 按架构/平台 -->
        <div v-if="boardMode !== 'list'" class="tx-seg-track">
          <button
            type="button"
            class="tx-seg-item"
            :class="{ 'is-active': groupBy === 'brand' }"
            @click="groupBy = 'brand'"
          >
            按品牌/阵营
          </button>
          <button
            type="button"
            class="tx-seg-item"
            :class="{ 'is-active': groupBy === 'platform' }"
            @click="groupBy = 'platform'"
          >
            按架构/平台
          </button>
        </div>
      </div>
    </div>

    <!-- 品类 + 指标选择器 -->
    <div class="shrink-0 flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          v-for="cat in categoryTabs"
          :key="cat.value"
          type="button"
          class="px-3 py-1.5 rounded-full text-xs font-semibold border cursor-pointer flex items-center gap-1.5 transition"
          :style="rankCat === cat.value ? activePillStyle : idlePillStyle"
          @click="$emit('update:rankCat', cat.value)"
        >
          <Icon :icon="cat.icon" class="w-3.5 h-3.5" />
          <span>{{ cat.label }}</span>
        </button>
      </div>

      <el-select
        :model-value="rankMetric"
        class="!w-[240px]"
        @update:model-value="$emit('update:rankMetric', $event)"
      >
        <el-option
          v-for="metric in metricOptions"
          :key="metric.key"
          :label="metric.unit ? `${metric.label} (${metric.unit})` : metric.label"
          :value="metric.key"
        />
      </el-select>
    </div>

    <!-- ==================== 模式 0：快科技风格竖轴真实比例天梯 ==================== -->
    <TierLadderProportional
      v-if="boardMode === 'proportional'"
      :rank-list="rankList"
      :columns="columns"
      :resolve-column="resolveColumnMeta"
      :compare-slugs="compareSlugs"
      @select-item="$emit('select-item', $event)"
      @toggle-compare="$emit('toggle-compare', $event)"
    />

    <!-- ==================== 模式 1：Three.js 3D 立体旋转算力峰阵 ==================== -->
    <TierLadder3DStage
      v-else-if="boardMode === 'stage3d'"
      :rank-list="rankList"
      :columns="columns"
      :resolve-column="resolveColumnMeta"
      @select-item="$emit('select-item', $event)"
    />

    <!-- ==================== 模式 2：ECharts 性价比/能效帕累托前沿气泡图 ==================== -->
    <TierLadderEChartsScatter
      v-else-if="boardMode === 'scatter'"
      :rank-cat="rankCat"
      :rank-metric="rankMetric"
      :rank-list="rankList"
      :columns="columns"
      :resolve-column="resolveColumnMeta"
      @select-item="$emit('select-item', $event)"
    />

    <!-- ==================== 模式 3：鲁大师风格分段多色彩条排行榜（占满剩余高度 + 表格内部滚动） ==================== -->
    <div v-else class="tx-card flex-1 min-h-0 flex flex-col overflow-hidden" data-testid="tier-ludashi-bars">
      <!-- 顶部彩条图例说明 -->
      <div
        class="shrink-0 px-4 py-2 border-b flex flex-wrap items-center justify-between gap-2 text-xs"
        style="background: var(--tx-surface-sub); border-color: var(--tx-divider);"
      >
        <span class="font-bold">鲁大师风格分段多维彩条总榜（总长按 #1 = 100% 等比绘制）</span>
        <div class="flex flex-wrap items-center gap-3 text-[11px]">
          <span class="flex items-center gap-1.5"><i class="inline-block w-2.5 h-2.5 rounded-sm" style="background: #3B82F6;" /> 核心性能</span>
          <span class="flex items-center gap-1.5"><i class="inline-block w-2.5 h-2.5 rounded-sm" style="background: #06B6D4;" /> 显存 / 带宽</span>
          <span class="flex items-center gap-1.5"><i class="inline-block w-2.5 h-2.5 rounded-sm" style="background: #A855F7;" /> AI / 算力加速</span>
          <span class="flex items-center gap-1.5"><i class="inline-block w-2.5 h-2.5 rounded-sm" style="background: #FB923C;" /> 功耗</span>
          <span class="flex items-center gap-1.5"><i class="inline-block w-2.5 h-2.5 rounded-sm" style="background: #10B981;" /> 参考市价</span>
        </div>
      </div>

      <DataTable
        ref="rankTableRef"
        compact
        fixed-layout
        :columns="rankTableColumns"
        :rows="sortedRankList"
        :row-key="(r) => r.item.slug"
        :sort="rankTableSort"
        row-clickable
        fill-height
        :estimate-size="76"
        empty-text="当前品类暂无排行数据"
        @sort="onRankTableSort"
        @row-click="(r) => $emit('select-item', r.item)"
      >
        <template #cell-rank="{ row }">
          <div
            class="w-9 h-9 mx-auto rounded-xl tx-mono font-extrabold text-sm flex items-center justify-center border"
            :style="medalBadgeStyle(row.rank)"
          >
            #{{ row.rank }}
          </div>
        </template>

        <template #cell-cover="{ row }">
          <div
            class="w-[84px] h-[60px] mx-auto rounded-lg overflow-hidden border flex items-center justify-center"
            style="background: var(--tx-media-bg); border-color: var(--tx-border);"
          >
            <img
              v-if="row.item.imageUrl"
              :src="row.item.imageUrl"
              :alt="row.item.displayName"
              loading="lazy"
              decoding="async"
              class="w-full h-full object-contain p-1"
            />
            <Icon v-else icon="lucide:cpu" class="w-6 h-6 text-slate-400" />
          </div>
        </template>

        <template #cell-modelBar="{ row }">
          <div class="min-w-0 space-y-1.5">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="font-bold text-[13.5px]">{{ row.item.displayName }}</span>
              <span v-if="row.item.isModded" class="tx-pill tx-pill-purple !py-0 !text-[10px]">魔改</span>
              <span v-else-if="row.item.kind === 'variant'" class="tx-pill tx-pill-accent !py-0 !text-[10px]">非公</span>
            </div>
            <div class="flex items-center gap-2">
              <div class="flex-1 h-2.5 rounded-full overflow-hidden flex" style="background: var(--tx-surface-sub);">
                <div
                  class="h-full"
                  :style="{ width: `${row._bar.corePct}%`, background: 'linear-gradient(90deg, #2563EB, #3B82F6)' }"
                  title="核心综合性能占比"
                />
                <div
                  class="h-full"
                  :style="{ width: `${row._bar.bwPct}%`, background: 'linear-gradient(90deg, #06B6D4, #22D3EE)' }"
                  title="显存与带宽贡献"
                />
                <div
                  class="h-full"
                  :style="{ width: `${row._bar.aiPct}%`, background: 'linear-gradient(90deg, #9333EA, #C084FC)' }"
                  title="AI / 加速引擎贡献"
                />
              </div>
              <span class="text-[11px] tx-mono font-bold w-11 text-right shrink-0" style="color: var(--tx-text-muted)">
                {{ row._pct }}%
              </span>
            </div>
          </div>
        </template>

        <template #cell-camp="{ row }">
          <span
            class="inline-block px-2 py-0.5 rounded-full text-[11px] font-semibold whitespace-nowrap"
            :style="{ background: `${row._colMeta.color}20`, color: row._colMeta.color }"
          >
            {{ row._colMeta.label }}
          </span>
          <div class="flex items-center gap-1.5 text-[11px] tx-mono mt-1 min-w-0" style="color: var(--tx-text-muted)">
            <BrandBadge :brand="row.item.brand" variant="plain" size="xs" />
            <span v-if="row.item.dieCode || row.item.architecture" class="truncate">
              · {{ row.item.dieCode || row.item.architecture }}
            </span>
          </div>
        </template>

        <template #cell-specs="{ row }">
          <div class="flex flex-wrap gap-1 tx-mono text-[10.5px]">
            <span
              v-for="(chip, ci) in row._chips"
              :key="ci"
              class="px-1.5 py-0.5 rounded font-semibold whitespace-nowrap"
              :style="chipStyle(chip.tone)"
            >
              {{ chip.text }}
            </span>
          </div>
        </template>

        <template #cell-tdpWatts="{ row }">
          <span class="tx-mono font-bold" style="color: var(--tx-orange)">
            {{ row.item.tdpWatts ? `${row.item.tdpWatts}W` : '--' }}
          </span>
        </template>

        <template #cell-metricValue="{ row }">
          <span class="tx-mono text-[15px] font-extrabold" :style="{ color: row._colMeta.color }">
            {{ row.metricValue }}
          </span>
        </template>

        <template #cell-refStreetCny="{ row }">
          <span class="tx-mono font-bold" style="color: var(--tx-success)">
            {{ row._priceText }}
          </span>
        </template>

        <template #cell-actions="{ row }">
          <button
            type="button"
            class="tx-btn-ghost !px-2.5 !py-1 text-xs whitespace-nowrap"
            :style="compareSlugSet.has(row.item.slug) ? activePillStyle : undefined"
            @click.stop="$emit('toggle-compare', row.item)"
          >
            {{ compareSlugSet.has(row.item.slug) ? '已选对比' : '+ 对比' }}
          </button>
        </template>
      </DataTable>
    </div>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { isCpuCategory, isGpuCategory } from '../catalog_columns.js'
import { leaderboardMetricsForCategory } from '../leaderboard_metrics.js'
import { buildBriefSpecChips } from '../specLabels.js'
import BrandBadge from './BrandBadge.vue'
import DataTable from './data_table.vue'
import TierLadderProportional from './TierLadderProportional.vue'
import TierLadder3DStage from './TierLadder3DStage.vue'
import TierLadderEChartsScatter from './TierLadderEChartsScatter.vue'

const props = defineProps({
  rankCat: { type: String, required: true },
  rankMetric: { type: String, required: true },
  metricOptions: { type: Array, default: () => leaderboardMetricsForCategory([], '') },
  rankList: { type: Array, default: () => [] },
  compareSlugs: { type: Array, default: () => [] },
})

defineEmits(['update:rankCat', 'update:rankMetric', 'select-item', 'toggle-compare'])

const boardMode = ref('proportional')
const groupBy = ref('brand')
const rankTableRef = ref(null)

const categoryTabs = [
  { value: 'desktop_gpu', label: '桌面显卡', icon: 'lucide:cpu' },
  { value: 'ai_gpu', label: 'AI 计算卡', icon: 'lucide:sparkles' },
  { value: 'workstation_gpu', label: '工作站显卡', icon: 'lucide:briefcase' },
  { value: 'laptop_gpu', label: '笔记本显卡', icon: 'lucide:laptop' },
  { value: 'desktop_cpu', label: '桌面 CPU', icon: 'lucide:microchip' },
  { value: 'laptop_cpu', label: '笔记本 CPU', icon: 'lucide:laptop' },
  { value: 'server_cpu', label: '服务器 CPU', icon: 'lucide:server' },
  { value: 'phone_soc', label: '手机 SoC', icon: 'lucide:smartphone' },
  { value: 'edge_soc', label: '边缘 / 掌机 SoC', icon: 'lucide:circuit-board' },
]

const activePillStyle = { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)', borderColor: 'var(--tx-accent-border)' }
const idlePillStyle = { background: 'var(--tx-card)', color: 'var(--tx-text-secondary)', borderColor: 'var(--tx-border)' }

const compareSlugSet = computed(() => new Set(props.compareSlugs))

const metricLabel = computed(() => props.metricOptions.find((metric) => metric.key === props.rankMetric)?.label || '综合评分')

const rankTableSort = reactive({ orderBy: '', isAsc: false })
function onRankTableSort(orderBy, isAsc) {
  rankTableSort.orderBy = orderBy
  rankTableSort.isAsc = isAsc
}

watch(
  [() => props.rankCat, () => props.rankMetric, () => rankTableSort.orderBy, () => rankTableSort.isAsc],
  () => {
    rankTableRef.value?.scrollToTop()
  },
  { flush: 'post' },
)

const rankTableColumns = computed(() => [
  { key: 'rank', label: '排名', width: '64px', align: 'center', sortable: true },
  { key: 'cover', label: '封面', width: '96px', align: 'center' },
  { key: 'modelBar', label: '硬件型号与分段性能条', minWidth: '220px', weight: 1.55 },
  { key: 'camp', label: '阵营 / 架构', width: '138px', minWidth: '126px' },
  { key: 'specs', label: '核心规格参数', minWidth: '180px', weight: 1.15 },
  { key: 'tdpWatts', label: '功耗', width: '82px', align: 'right', sortable: true },
  { key: 'metricValue', label: metricLabel.value, width: '100px', align: 'right', sortable: true },
  { key: 'refStreetCny', label: '参考市价', width: '102px', align: 'right', sortable: true },
  { key: 'actions', label: '对比', width: '92px', align: 'center' },
])

const maxMetricValue = computed(() => {
  let maxVal = 1
  for (const r of props.rankList) {
    const v = Number(r.metricValue) || 0
    if (v > maxVal) maxVal = v
  }
  return maxVal
})

// 预计算行渲染元数据，消除表格滚动期 O(N^2) 与重复正则/芯片数组分配
const enrichedRankList = computed(() => {
  const maxVal = maxMetricValue.value
  return props.rankList.map((row) => {
    const pct = Math.min(100, Math.max(8, Math.round(((Number(row.metricValue) || 0) / maxVal) * 100)))
    const s = row.item?.specs || {}
    const hasAI = Boolean(s.fp16_tflops || s.fp4_tops || s.npu_tops || s.avx512_support)
    const hasBW = Boolean(s.memory_bandwidth_gbs || s.l3_cache_mb || s.sustained_5w_score)
    const aiRatio = hasAI ? 0.24 : 0.08
    const bwRatio = hasBW ? 0.28 : 0.16
    const coreRatio = 1 - aiRatio - bwRatio
    return {
      ...row,
      _pct: pct,
      _bar: {
        corePct: Number((pct * coreRatio).toFixed(1)),
        bwPct: Number((pct * bwRatio).toFixed(1)),
        aiPct: Number((pct * aiRatio).toFixed(1)),
      },
      _colMeta: resolveColumnMeta(row.item),
      _chips: buildBriefSpecChips(row.item),
      _priceText: row.item?.refStreetCny > 0 ? `¥${row.item.refStreetCny.toLocaleString()}` : '--',
    }
  })
})

const sortedRankList = computed(() => {
  if (!rankTableSort.orderBy) return enrichedRankList.value
  const dir = rankTableSort.isAsc ? 1 : -1
  const list = [...enrichedRankList.value]
  list.sort((a, b) => {
    const key = rankTableSort.orderBy
    let va = 0
    let vb = 0
    if (key === 'rank') {
      va = Number(a.rank) || 0
      vb = Number(b.rank) || 0
    } else if (key === 'tdpWatts') {
      va = Number(a.item?.tdpWatts) || 0
      vb = Number(b.item?.tdpWatts) || 0
    } else if (key === 'refStreetCny') {
      va = Number(a.item?.refStreetCny) || 0
      vb = Number(b.item?.refStreetCny) || 0
    } else if (key === 'metricValue') {
      va = Number(a.metricValue) || 0
      vb = Number(b.metricValue) || 0
    }
    return (va - vb) * dir
  })
  return list
})

const paletteCycle = ['#3B82F6', '#10B981', '#F43F5E', '#F59E0B', '#8B5CF6', '#06B6D4']

function resolveColumnMeta(item) {
  if (groupBy.value === 'platform') {
    if (isCpuCategory(props.rankCat)) {
      const sock = item.specs?.socket || (item.isModded ? '魔改转接平台' : '通用平台')
      const color = sock.includes('AM5') ? '#F97316' : sock.includes('LGA1700') ? '#3B82F6' : '#F43F5E'
      return { key: `sock_${sock}`, label: sock, sub: item.architecture || item.brand, color, order: sock.includes('AM5') ? 1 : sock.includes('LGA1700') ? 2 : 3 }
    }
    const arch = item.architecture || item.brand || '其他架构'
    const orderMap = { Blackwell: 1, 'Ada Lovelace': 2, Ampere: 3, 'RDNA 3': 4, Turing: 5, Pascal: 6 }
    const colorMap = { Blackwell: '#10B981', 'Ada Lovelace': '#06B6D4', Ampere: '#3B82F6', 'RDNA 3': '#EF4444', Turing: '#F59E0B', Pascal: '#A855F7' }
    return {
      key: `arch_${arch}`,
      label: arch,
      sub: item.dieCode || item.brand,
      color: colorMap[arch] || paletteCycle[Math.abs(hashStr(arch)) % paletteCycle.length],
      order: orderMap[arch] || 20,
    }
  }

  // 默认按品牌 / 阵营分列（高分离度色相：绿 / 紫 / 红 / 蓝，绝不撞色）
  if (isGpuCategory(props.rankCat)) {
    const slug = (item.slug || '').toLowerCase()
    const name = `${item.displayName || ''} ${item.modelName || ''} ${item.series || ''}`
    const brand = (item.brand || '').toUpperCase()
    const tags = Array.isArray(item.tags) ? item.tags.join(' ') : ''
    const isPureComputeTab = props.rankCat === 'ai_gpu' || props.rankCat === 'workstation_gpu'
    if (isPureComputeTab) {
      if (brand === 'AMD' || /radeon|instinct|mi\d{3}|w\d{4}/i.test(`${slug} ${name}`)) {
        return { key: 'gpu_amd', label: 'AMD 专业 / 计算卡', sub: 'Instinct · Radeon PRO', color: '#EF4444', order: 2 }
      }
      if (brand === 'NVIDIA' || /nvidia|rtx|quadro|tesla|h100|h200|b200|a100|l40/i.test(`${slug} ${name}`)) {
        return { key: 'gpu_nvidia', label: 'NVIDIA 专业 / 算力', sub: 'Blackwell · Hopper · RTX PRO', color: '#10B981', order: 1 }
      }
      return { key: 'gpu_intel_other', label: 'Intel / 国产 / ASIC', sub: 'Arc PRO · 昇腾 · TPU · 寒武纪', color: '#3B82F6', order: 3 }
    }
    const isComputeOrWorkstation =
      item.isModded ||
      /tesla|nvidia_b200|nvidia_h200|nvidia_h100|nvidia_h20_|nvidia_a100|nvidia_l40|nvidia_l4_|nvidia_v100|nvidia_t4_|nvidia_p100|nvidia_p40|nvidia_m40|cmp_|mi300|ascend|rtx_pro_|rtx_6000_ada|rtx_a\d{4}|radeon_pro|w7900/i.test(slug) ||
      /Data Center|Workstation|Instinct|Ascend|昇腾|计算卡|工作站|专业卡/i.test(`${name} ${tags}`)
    if (isComputeOrWorkstation) {
      return { key: 'gpu_mod', label: '魔改 / 计算卡阵营', sub: '扩容显存 · 数据中心 · 工作站', color: '#A855F7', order: 2 }
    }
    if (brand === 'AMD' || /rx_|radeon|\brx\s*\d{4}/i.test(`${slug} ${name}`)) {
      return { key: 'gpu_amd', label: 'AMD Radeon', sub: 'RDNA 游戏阵营', color: '#EF4444', order: 3 }
    }
    if (brand === 'INTEL' || /\barc\b|arc_/i.test(`${slug} ${name}`) || /moore|摩尔|jingjia|景嘉微|glenfly|格兰菲/i.test(`${brand} ${name}`)) {
      return { key: 'gpu_intel_other', label: 'Intel Arc / 国产独显', sub: 'Xe · Battlemage · 国产 GPU', color: '#3B82F6', order: 4 }
    }
    return { key: 'gpu_nvidia', label: 'NVIDIA GeForce', sub: '公版 · 非公游戏阵营', color: '#10B981', order: 1 }
  }

  if (isCpuCategory(props.rankCat)) {
    if (item.isModded) {
      return { key: 'cpu_mod', label: '魔改 / 工程版 U', sub: '移动芯转接 · ES/QS', color: '#A855F7', order: 3 }
    }
    if (/apple/i.test(item.brand)) {
      return { key: 'cpu_apple', label: 'Apple Silicon', sub: 'M 系列统一内存芯片', color: '#06B6D4', order: 4 }
    }
    if (/amd/i.test(item.brand)) {
      return { key: 'cpu_amd', label: 'AMD Ryzen / EPYC', sub: 'AM5 / X3D / 霄龙', color: '#F97316', order: 1 }
    }
    return { key: 'cpu_intel', label: 'Intel Core / Xeon', sub: 'LGA1851 / 1700 / 至强', color: '#3B82F6', order: 2 }
  }

  // mobile_soc
  if (/qualcomm/i.test(item.brand)) {
    return { key: 'soc_qcom', label: 'Qualcomm 高通骁龙', sub: 'Android / ARM PC 旗舰', color: '#EF4444', order: 1 }
  }
  if (/mediatek/i.test(item.brand)) {
    return { key: 'soc_mtk', label: 'MediaTek 联发科天玑', sub: '全大核能效阵营', color: '#F59E0B', order: 2 }
  }
  if (/apple/i.test(item.brand)) {
    return { key: 'soc_apple', label: 'Apple 苹果自研', sub: 'A / M 系列芯片', color: '#06B6D4', order: 3 }
  }
  if (/huawei|hisilicon|华为|麒麟/i.test(`${item.brand} ${item.displayName}`)) {
    return { key: 'soc_kirin', label: 'Huawei 海思麒麟', sub: '自研架构阵营', color: '#EC4899', order: 4 }
  }
  return { key: 'soc_edge', label: '掌机 / 边缘 AI SoC', sub: 'AMD / Intel / Jetson', color: '#8B5CF6', order: 5 }
}

const columns = computed(() => {
  const map = new Map()
  for (const row of props.rankList) {
    const meta = resolveColumnMeta(row.item)
    if (!map.has(meta.key)) {
      map.set(meta.key, { ...meta, count: 0 })
    }
    map.get(meta.key).count++
  }
  return Array.from(map.values()).sort((a, b) => a.order - b.order || b.count - a.count)
})

function medalBadgeStyle(rank) {
  if (rank === 1) return { background: 'rgba(245, 158, 11, 0.18)', color: '#F59E0B', borderColor: 'rgba(245, 158, 11, 0.45)' }
  if (rank === 2) return { background: 'rgba(148, 163, 184, 0.2)', color: '#CBD5E1', borderColor: 'rgba(148, 163, 184, 0.45)' }
  if (rank === 3) return { background: 'rgba(234, 88, 12, 0.18)', color: '#FB923C', borderColor: 'rgba(234, 88, 12, 0.45)' }
  return { background: 'var(--tx-surface-sub)', color: 'var(--tx-text-muted)', borderColor: 'var(--tx-divider)' }
}

const CHIP_STYLES = {
  accent: { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)' },
  cyan: { background: 'var(--tx-cyan-soft)', color: 'var(--tx-cyan)' },
  purple: { background: 'var(--tx-purple-soft)', color: 'var(--tx-purple)' },
  orange: { background: 'var(--tx-orange-soft)', color: 'var(--tx-orange)' },
  default: { background: 'var(--tx-surface-sub)', color: 'var(--tx-text-secondary)' },
}

function chipStyle(tone) {
  return CHIP_STYLES[tone] || CHIP_STYLES.default
}

function hashStr(s) {
  let h = 0
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0
  return h
}
</script>
