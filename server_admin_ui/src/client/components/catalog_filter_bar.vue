<!-- TeraX 高密度筛选与视图控制栏（筛选条 + 高级筛选浮层 + ActiveFilterChips） -->
<template>
  <section class="space-y-1.5" data-testid="catalog-filter-section">
    <!-- 第一行：极简标题 + 形态分段 + 右侧列设置/全宽/刷新（去除与顶栏重复的视图切换） -->
    <div class="flex flex-wrap items-center justify-between gap-1.5">
      <div class="flex flex-wrap items-center gap-1.5 min-w-0">
        <h1 class="m-0 text-[15px] font-bold tracking-tight whitespace-nowrap">
          {{ modFilter === 'true' ? '魔改血统与特种硬件档案' : categoryLabel }}
        </h1>
        <span class="tx-pill tx-pill-accent tx-mono !py-0 !px-2 !text-[11px]">
          {{ total.toLocaleString('en-US') }} 款
        </span>

        <!-- 固定形态分段切换（精简标签，不占过多横向空间） -->
        <div
          v-if="modFilter !== 'true'"
          class="tx-seg-track !p-[2px]"
          role="group"
          aria-label="硬件形态筛选"
        >
          <button
            v-for="opt in kindOptions"
            :key="opt.value"
            type="button"
            class="tx-seg-item !py-[2px] !px-2 !text-[11.5px]"
            :class="{ 'is-active': filters.kind === opt.value, 'is-danger': opt.value === 'mod' }"
            @click="selectKind(opt.value)"
          >
            <span>{{ opt.label }}</span>
            <span class="tx-mono text-[10.5px] opacity-75">{{ formatFacetCount(opt.count) }}</span>
          </button>
        </div>
        <span v-else class="tx-pill tx-pill-danger !py-0 !text-[11px]">含导热垫厚度与避坑警示</span>
      </div>

      <!-- 右侧精简/完整切换、列显隐、全宽与刷新控制 -->
      <div class="flex items-center gap-1 shrink-0">
        <span v-if="facets.status === 'error'" role="status" class="text-[11px]" style="color: var(--tx-warning)">统计未取得</span>
        <div
          v-if="viewMode === 'list'"
          class="tx-seg-track !p-[2px]"
          role="group"
          aria-label="表格参数详略"
        >
          <button
            type="button"
            class="tx-seg-item !py-[2px] !px-2 !text-[11.5px]"
            :class="{ 'is-active': tableMode === 'simple' }"
            title="一眼看清硬件型号与核心亮点"
            @click="emit('update:tableMode', 'simple')"
          >
            精简
          </button>
          <button
            type="button"
            class="tx-seg-item !py-[2px] !px-2 !text-[11.5px]"
            :class="{ 'is-active': tableMode === 'full' }"
            title="展开全部工程参数列"
            @click="emit('update:tableMode', 'full')"
          >
            完整参数
          </button>
        </div>

        <ClientColumnSetting
          v-if="viewMode === 'list' && tableMode === 'full'"
          :model-value="visibleColumns"
          :columns="tableColumns"
          :storage-key="`cat:${category || 'all'}`"
          @update:model-value="emit('update:visibleColumns', $event)"
        />

        <button
          type="button"
          class="tx-btn-ghost !py-[3px] !px-2 !text-[11.5px]"
          :style="contentWidth === 'full' ? activeOutlineStyle : undefined"
          :title="contentWidth === 'full' ? '当前已铺满宽屏，点击切至 1440px 居中' : '点击取消左右边距铺满全宽'"
          @click="emit('toggle-full-width')"
        >
          <Icon :icon="contentWidth === 'full' ? 'lucide:minimize-2' : 'lucide:maximize-2'" class="w-3 h-3" />
          <span class="hidden sm:inline">{{ contentWidth === 'full' ? '全宽' : '居中' }}</span>
        </button>

        <button
          type="button"
          class="tx-btn-ghost !py-[3px] !px-2 !text-[11.5px]"
          :disabled="loading && facets.status !== 'error'"
          :title="facets.status === 'error' ? '重新获取列表与统计' : '刷新当前列表与统计'"
          @click="emit('refresh')"
        >
          <Icon icon="lucide:refresh-cw" class="w-3 h-3" :class="{ 'animate-spin': loading || facets.status === 'loading' }" />
          <span :class="facets.status === 'error' ? '' : 'hidden md:inline'">{{ facets.status === 'error' ? '重试' : '刷新' }}</span>
        </button>
      </div>
    </div>

    <!-- 第二行：轻薄单行工具带（左侧多维下拉筛选 + 右侧内联分页，去掉与顶栏重复的第二搜索框） -->
    <div class="tx-filter-surface px-2 py-1 flex flex-col gap-1">
      <div class="flex flex-wrap items-center gap-1.5">
        <!-- 硬件品类选择（支持「全部显卡/全部处理器/全部 SoC」聚合大类 + 18 细分品类，与顶栏搜索框/左栏双向同步） -->
        <div
          v-if="modFilter !== 'true'"
          class="tx-filter-control"
          :class="{ 'is-active': Boolean(category) }"
        >
          <el-select
            :model-value="category"
            size="small"
            clearable
            filterable
            placeholder="硬件品类"
            data-testid="catalog-category-filter"
            class="tx-filter-w-cat"
            @change="emit('select-category', $event || '')"
          >
            <el-option label="全部品类" value="">
              <div class="flex items-center justify-between gap-2 w-full">
                <span>全部品类</span>
                <span class="tx-mono text-[11px] opacity-70">{{ formatFacetCount(scopeCount('')) }}</span>
              </div>
            </el-option>
            <el-option-group label="按硬件大类">
              <el-option
                v-for="grp in CATEGORY_GROUP_SCOPES"
                :key="grp.key"
                :label="grp.label"
                :value="grp.key"
              >
                <div class="flex items-center justify-between gap-2 w-full">
                  <span class="font-medium">{{ grp.label }}</span>
                  <span class="tx-mono text-[11px] opacity-70">{{ formatFacetCount(scopeCount(grp.key)) }}</span>
                </div>
              </el-option>
            </el-option-group>
            <el-option-group
              v-for="grp in groupedCategories"
              :key="grp.key"
              :label="grp.label"
            >
              <el-option
                v-for="cat in grp.items"
                :key="cat.key"
                :label="cat.label"
                :value="cat.key"
              >
                <div class="flex items-center justify-between gap-2 w-full">
                  <span>{{ cat.label }}</span>
                  <span class="tx-mono text-[11px] opacity-70">{{ formatFacetCount(scopeCount(cat.key)) }}</span>
                </div>
              </el-option>
            </el-option-group>
          </el-select>
        </div>

        <!-- 品牌分面（下拉展开时按需挂载完整选项，切换左栏 Tab 零组件卸载/挂载卡顿） -->
        <div class="tx-filter-control" :class="af.fieldClass('brand')">
          <el-select
            :model-value="filters.brand"
            size="small"
            clearable
            filterable
            placeholder="品牌"
            data-testid="catalog-brand-filter"
            class="tx-filter-w-brand"
            @visible-change="brandOpen = $event"
            @change="patchAndSearch({ brand: $event || '' })"
          >
            <template #label="{ value }">
              <BrandBadge v-if="value" :brand="value" variant="plain" size="sm" />
              <span v-else>全部品牌</span>
            </template>
            <el-option label="全部品牌" value="" />
            <el-option
              v-for="b in renderedBrands"
              :key="b.value"
              :label="b.value"
              :value="b.value"
            >
              <div class="flex items-center justify-between gap-2 w-full">
                <BrandBadge :brand="b.value" variant="plain" size="sm" />
                <span class="tx-mono text-[11px] opacity-70">{{ b.count }}</span>
              </div>
            </el-option>
          </el-select>
        </div>

        <!-- 架构 / 面板族分面（惰性挂载选项） -->
        <div v-if="facets.architectures.length" class="tx-filter-control" :class="af.fieldClass('architecture')">
          <el-select
            :model-value="filters.architecture"
            size="small"
            clearable
            filterable
            placeholder="架构"
            data-testid="catalog-arch-filter"
            class="tx-filter-w-arch"
            @visible-change="archOpen = $event"
            @change="patchAndSearch({ architecture: $event || '' })"
          >
            <el-option label="全部架构" value="" />
            <el-option
              v-for="a in renderedArchitectures"
              :key="a.value"
              :label="`${a.value} (${a.count})`"
              :value="a.value"
            />
          </el-select>
        </div>

        <!-- 发布年份（惰性挂载具体年份列表） -->
        <div v-if="facets.releaseYears.length" class="tx-filter-control" :class="af.fieldClass('yearPreset')">
          <el-select
            :model-value="filters.yearPreset"
            size="small"
            clearable
            filterable
            placeholder="发布年份"
            data-testid="catalog-year-filter"
            class="tx-filter-w-year"
            @visible-change="yearOpen = $event"
            @change="onYearPresetChange($event || '')"
          >
            <el-option label="全部年份" value="" />
            <el-option-group label="快捷年代">
              <el-option label="2025 - 2026 新品" value="range:2025:2026" />
              <el-option label="2023 - 2024 主流" value="range:2023:2024" />
              <el-option label="2020 - 2022 经典" value="range:2020:2022" />
              <el-option label="2015 - 2019 复古" value="range:2015:2019" />
              <el-option label="2014 及更早" value="range:1945:2014" />
            </el-option-group>
            <el-option-group v-if="renderedYears.length" label="按具体年份">
              <el-option
                v-for="y in renderedYears"
                :key="y.value"
                :label="`${y.value}年 (${y.count})`"
                :value="`exact:${y.value}`"
              />
            </el-option-group>
          </el-select>
        </div>

        <!-- 排序下拉（与表头点击双向同步） -->
        <div class="tx-filter-control" :class="af.fieldClass('sortBy')">
          <el-select
            :model-value="filters.sortBy"
            size="small"
            placeholder="排序"
            class="tx-filter-w-sort"
            @change="patchAndSearch({ sortBy: $event || 'tier_desc' })"
          >
            <el-option label="天梯分 高→低" value="tier_desc" />
            <el-option label="天梯分 低→高" value="tier_asc" />
            <el-option label="参考市价 低→高" value="price_asc" />
            <el-option label="参考市价 高→低" value="price_desc" />
            <el-option v-if="!category || isGpuCategory(category) || category === 'device'" label="显存容量 高→低" value="vram_desc" />
            <el-option label="标称功耗 高→低" value="tdp_desc" />
            <el-option label="标称功耗 低→高" value="tdp_asc" />
            <el-option label="发布年份 新→旧" value="release_desc" />
            <el-option label="发布年份 旧→新" value="release_asc" />
            <el-option label="型号名称 A→Z" value="name_asc" />
          </el-select>
        </div>

        <!-- 高级筛选 Popover（低频区间条件收进浮层不挤主栏） -->
        <el-popover
          v-model:visible="advancedOpen"
          placement="bottom-start"
          :width="440"
          trigger="click"
          :persistent="false"
        >
          <template #reference>
            <button
              type="button"
              class="tx-btn-ghost !py-[3px] !px-2 !text-[11.5px]"
              :style="advancedActiveCount > 0 ? activeOutlineStyle : undefined"
              data-testid="catalog-advanced-filter-btn"
            >
              <Icon icon="lucide:sliders-horizontal" class="w-3 h-3" />
              <span>筛选{{ advancedActiveCount ? ` (${advancedActiveCount})` : '' }}</span>
            </button>
          </template>

          <div class="space-y-3 text-xs" style="color: var(--tx-text)">
            <div class="flex items-center justify-between border-b pb-2" style="border-color: var(--tx-divider)">
              <span class="font-bold text-[13px]">高级区间与质量筛选</span>
              <button
                v-if="advancedActiveCount > 0"
                type="button"
                class="border-0 bg-transparent p-0 cursor-pointer text-xs font-semibold"
                style="color: var(--tx-accent)"
                @click="clearAdvanced"
              >
                重置高级项
              </button>
            </div>

            <!-- 价格区间 + 快捷档位 -->
            <div class="space-y-1.5">
              <div class="flex items-center justify-between">
                <span class="font-semibold" style="color: var(--tx-text-secondary)">参考市价区间 (CNY)</span>
                <label class="inline-flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    :checked="filters.pricedOnly"
                    style="accent-color: var(--tx-accent)"
                    @change="patchAndSearch({ pricedOnly: $event.target.checked })"
                  />
                  <span>仅看有报价</span>
                </label>
              </div>
              <div class="flex items-center gap-1.5">
                <el-input-number
                  :model-value="filters.priceMin || undefined"
                  size="small"
                  :min="0"
                  :controls="false"
                  placeholder="最低价 ¥"
                  class="!w-[120px]"
                  @update:model-value="patchFilter({ priceMin: Number($event) || 0 })"
                />
                <span style="color: var(--tx-text-muted)">~</span>
                <el-input-number
                  :model-value="filters.priceMax || undefined"
                  size="small"
                  :min="0"
                  :controls="false"
                  placeholder="最高价 ¥"
                  class="!w-[120px]"
                  @update:model-value="patchFilter({ priceMax: Number($event) || 0 })"
                />
                <button type="button" class="tx-btn-primary !py-1 !px-2.5 text-xs ml-auto" @click="applyAdvanced">
                  应用
                </button>
              </div>
              <div class="flex flex-wrap gap-1">
                <button
                  v-for="pr in PRICE_PRESETS"
                  :key="pr.label"
                  type="button"
                  class="px-2 py-0.5 rounded-md border text-[11px] cursor-pointer transition"
                  :style="isPricePreset(pr) ? activeOutlineStyle : idlePillStyle"
                  @click="applyPricePreset(pr)"
                >
                  {{ pr.label }}
                </button>
              </div>
            </div>

            <!-- 功耗区间 + 快捷档位 -->
            <div class="space-y-1.5 pt-2 border-t" style="border-color: var(--tx-divider)">
              <div class="font-semibold" style="color: var(--tx-text-secondary)">标称功耗区间 (TDP W)</div>
              <div class="flex items-center gap-1.5">
                <el-input-number
                  :model-value="filters.tdpMin || undefined"
                  size="small"
                  :min="0"
                  :controls="false"
                  placeholder="最低 W"
                  class="!w-[120px]"
                  @update:model-value="patchFilter({ tdpMin: Number($event) || 0 })"
                />
                <span style="color: var(--tx-text-muted)">~</span>
                <el-input-number
                  :model-value="filters.tdpMax || undefined"
                  size="small"
                  :min="0"
                  :controls="false"
                  placeholder="最高 W"
                  class="!w-[120px]"
                  @update:model-value="patchFilter({ tdpMax: Number($event) || 0 })"
                />
                <button type="button" class="tx-btn-primary !py-1 !px-2.5 text-xs ml-auto" @click="applyAdvanced">
                  应用
                </button>
              </div>
              <div class="flex flex-wrap gap-1">
                <button
                  v-for="tp in TDP_PRESETS"
                  :key="tp.label"
                  type="button"
                  class="px-2 py-0.5 rounded-md border text-[11px] cursor-pointer transition"
                  :style="isTdpPreset(tp) ? activeOutlineStyle : idlePillStyle"
                  @click="applyTdpPreset(tp)"
                >
                  {{ tp.label }}
                </button>
              </div>
            </div>

            <!-- 实测数据过滤 -->
            <div class="pt-2 border-t flex items-center justify-between" style="border-color: var(--tx-divider)">
              <label class="inline-flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  :checked="filters.hasBenchmarks"
                  style="accent-color: var(--tx-accent)"
                  @change="patchAndSearch({ hasBenchmarks: $event.target.checked })"
                />
                <span>仅显示含实测跑分/显示基准的型号</span>
              </label>
            </div>
          </div>
        </el-popover>

        <!-- 重置按钮（所有下拉选择自动实时查询，仅在有生效条件时展示清除） -->
        <button
          v-if="af.activeCount.value > 0"
          type="button"
          class="tx-btn-ghost !py-[3px] !px-2 !text-[11.5px]"
          :style="activeOutlineStyle"
          @click="emit('reset')"
        >
          <Icon icon="lucide:rotate-ccw" class="w-3 h-3" />
          <span>清除 ({{ af.activeCount.value }})</span>
        </button>

        <!-- 右侧内联插槽（承载紧凑分页条，与筛选共享同一条极薄工具带） -->
        <div class="ml-auto flex flex-wrap items-center gap-1.5">
          <slot name="trailing" />
        </div>
      </div>

      <!-- 搜索命中硬件品类快捷胶囊（输入关键词如 v100 / t10 后直接按命中大类/细分品类一键收敛） -->
      <div
        v-if="modFilter !== 'true' && searchHitPills.length"
        class="pt-1 border-t flex flex-wrap items-center gap-1"
        style="border-color: var(--tx-divider)"
        data-testid="search-hit-categories"
      >
        <span class="text-[11px] font-semibold mr-0.5 shrink-0" style="color: var(--tx-text-muted)">命中硬件：</span>
        <button
          type="button"
          class="px-2 py-[1px] rounded-full text-[11px] font-medium border cursor-pointer transition inline-flex items-center gap-1"
          :style="!category ? activePillStyle : idlePillStyle"
          @click="emit('select-category', '')"
        >
          <span>全部</span>
          <span class="tx-mono text-[10.5px] opacity-80">{{ formatFacetCount(searchHitTotal) }}</span>
        </button>
        <button
          v-for="pill in searchHitPills"
          :key="pill.key"
          type="button"
          class="px-2 py-[1px] rounded-full text-[11px] border cursor-pointer transition inline-flex items-center gap-1"
          :class="pill.isGroup ? 'font-semibold' : 'font-medium'"
          :style="category === pill.key ? activePillStyle : idlePillStyle"
          @click="emit('select-category', pill.key)"
        >
          <span>{{ pill.label }}</span>
          <span class="tx-mono text-[10.5px] opacity-80">{{ pill.count.toLocaleString('en-US') }}</span>
        </button>
      </div>

      <!-- 已选筛选 Chips（零条件时占 0 高度） -->
      <div v-if="af.activeItems.value.length" class="pt-1 border-t" style="border-color: var(--tx-divider)">
        <ClientActiveFilterChips
          :items="af.activeItems.value"
          @clear="emit('reset')"
        />
      </div>
    </div>

    <!-- 第三行：18 品类横向直达胶囊条（桌面侧栏展开时不重复占位，侧栏收起或移动端自动显示） -->
    <div
      class="flex-wrap items-center gap-1"
      :class="showCategoryPills ? 'flex' : 'flex lg:hidden'"
    >
      <button
        type="button"
        class="px-2.5 py-0.5 rounded-full text-xs font-medium border cursor-pointer transition"
        :style="!category && modFilter !== 'true' ? activePillStyle : idlePillStyle"
        @click="emit('select-category', '')"
      >
        全部 ({{ formatFacetCount(scopeCount('')) }})
      </button>
      <button
        type="button"
        class="px-2.5 py-0.5 rounded-full text-xs font-medium border cursor-pointer transition"
        :style="modFilter === 'true' ? dangerPillStyle : idlePillStyle"
        @click="emit('toggle-mod-only')"
      >
        仅看魔改 ({{ formatFacetCount(scopeCount('__mod__')) }})
      </button>
      <button
        v-for="cat in categories"
        :key="cat.key"
        type="button"
        class="px-2.5 py-0.5 rounded-full text-xs font-medium border cursor-pointer transition"
        :style="category === cat.key && modFilter !== 'true' ? activePillStyle : idlePillStyle"
        @click="emit('select-category', cat.key)"
      >
        {{ cat.label }} ({{ formatFacetCount(scopeCount(cat.key)) }})
      </button>
    </div>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { Icon } from '@iconify/vue'

import { useActiveFilters } from '@/shared/libs/filter_state.js'
import { CATEGORY_GROUP_SCOPES, CATEGORY_GROUP_SCOPE_MAP, isGpuCategory } from '../catalog_columns.js'
import { catalogScopeCount, createCatalogFacetState, formatFacetCount, summarizeCatalogFacetCategories } from '../catalog_facets.js'
import BrandBadge from './BrandBadge.vue'
import ClientActiveFilterChips from './client_active_filter_chips.vue'
import ClientColumnSetting from './client_column_setting.vue'

const props = defineProps({
  category: { type: String, default: '' },
  categoryLabel: { type: String, default: '全品类硬件参数图谱' },
  modFilter: { type: String, default: '' },
  categories: { type: Array, default: () => [] },
  stats: { type: Object, default: () => ({}) },
  facets: {
    type: Object,
    default: () => createCatalogFacetState(),
  },
  filters: { type: Object, required: true },
  total: { type: Number, default: 0 },
  loading: { type: Boolean, default: false },
  viewMode: { type: String, default: 'list' },
  tableMode: { type: String, default: 'simple' },
  contentWidth: { type: String, default: 'full' },
  tableColumns: { type: Array, default: () => [] },
  visibleColumns: { type: Array, default: () => [] },
  showCategoryPills: { type: Boolean, default: false },
})

const emit = defineEmits([
  'update:filters',
  'update:viewMode',
  'update:tableMode',
  'update:visibleColumns',
  'search',
  'reset',
  'refresh',
  'select-category',
  'toggle-mod-only',
  'toggle-full-width',
])

const advancedOpen = ref(false)
const brandOpen = ref(false)
const archOpen = ref(false)
const yearOpen = ref(false)

const GROUP_LABELS = [
  { key: 'gpu', label: '显卡与算力' },
  { key: 'compute', label: '处理器与手机 SoC' },
  { key: 'platform', label: '核心平台配件' },
  { key: 'power_thermal', label: '机电散热' },
  { key: 'terminal', label: '显示与终端' },
]

const groupedCategories = computed(() => {
  const byGroup = new Map()
  for (const cat of props.categories || []) {
    const gk = cat.group || 'terminal'
    if (!byGroup.has(gk)) byGroup.set(gk, [])
    byGroup.get(gk).push(cat)
  }
  return GROUP_LABELS
    .map((m) => ({ ...m, items: byGroup.get(m.key) || [] }))
    .filter((g) => g.items.length > 0)
})

const categoryLabelByKey = computed(() => {
  const m = {}
  for (const g of CATEGORY_GROUP_SCOPES) m[g.key] = g.label
  for (const c of props.categories || []) m[c.key] = c.label
  return m
})

const facetCategoryCounts = computed(() => summarizeCatalogFacetCategories(props.facets))

function scopeCount(scopeKey) {
  return catalogScopeCount(facetCategoryCounts.value, scopeKey, CATEGORY_GROUP_SCOPE_MAP)
}

const searchHitTotal = computed(() => facetCategoryCounts.value?.total)

const searchHitPills = computed(() => {
  const hasKw = Boolean(String(props.filters?.keyword || '').trim())
  if (!hasKw || !facetCategoryCounts.value) return []
  const buckets = (props.facets?.categories || []).filter((b) => b.value && b.count > 0)
  if (!buckets.length) return []
  const byCat = facetCategoryCounts.value.byCat
  const out = []
  // 若某个聚合大类（显卡/处理器/SoC）命中多于 0 条，优先置顶一键大类筛选胶囊
  for (const grp of CATEGORY_GROUP_SCOPES) {
    const cnt = grp.members.reduce((acc, k) => acc + (Number(byCat[k]) || 0), 0)
    if (cnt > 0) {
      out.push({ key: grp.key, label: grp.label, count: cnt, isGroup: true })
    }
  }
  for (const b of buckets) {
    // 历史旧分类键（gpu/cpu/mobile_soc）已计入上方大类聚合胶囊，避免生成重复 key 胶囊
    if (CATEGORY_GROUP_SCOPE_MAP[b.value]) continue
    out.push({
      key: b.value,
      label: categoryLabelByKey.value[b.value] || b.value,
      count: Number(b.count) || 0,
      isGroup: false,
    })
  }
  return out
})

// 下拉框收起时只挂载当前选中项（0~1 个 DOM），展开后再挂载完整分面列表，切左栏 Tab 零卡顿
const renderedBrands = computed(() => {
  const all = props.facets?.brands || []
  if (brandOpen.value) return all
  const cur = props.filters?.brand
  return cur ? all.filter((b) => b.value === cur) : []
})
const renderedArchitectures = computed(() => {
  const all = props.facets?.architectures || []
  if (archOpen.value) return all
  const cur = props.filters?.architecture
  return cur ? all.filter((a) => a.value === cur) : []
})
const renderedYears = computed(() => {
  const all = props.facets?.releaseYears || []
  if (yearOpen.value) return all
  const preset = props.filters?.yearPreset || ''
  if (preset.startsWith('exact:')) {
    const yr = preset.slice(6)
    return all.filter((y) => String(y.value) === yr)
  }
  return []
})

const PRICE_PRESETS = [
  { label: '¥1,500 内', min: 0, max: 1500 },
  { label: '¥1,500~4,000', min: 1500, max: 4000 },
  { label: '¥4,000~10,000', min: 4000, max: 10000 },
  { label: '¥10,000+', min: 10000, max: 0 },
]

const TDP_PRESETS = [
  { label: '≤ 65W 低耗', min: 0, max: 65 },
  { label: '66~170W 主流', min: 66, max: 170 },
  { label: '171~350W 性能', min: 171, max: 350 },
  { label: '> 350W 旗舰', min: 351, max: 0 },
]

const kindOptions = computed(() => {
  const k = props.facets?.status === 'ready' ? props.facets.kinds : {}
  const counts = [k.base, k.variant, k.mod]
  const total = counts.every(Number.isFinite) ? counts.reduce((sum, count) => sum + count, 0) : null
  return [
    { value: '', label: '全部', count: total },
    { value: 'base', label: '原厂', count: k.base },
    { value: 'variant', label: '非公', count: k.variant },
    { value: 'mod', label: '魔改', count: k.mod },
  ]
})

const patchFilter = (partial) => {
  emit('update:filters', { ...props.filters, ...partial })
}

const patchAndSearch = (partial) => {
  emit('update:filters', { ...props.filters, ...partial })
  emit('search')
}

const selectKind = (val) => {
  if (props.filters.kind === val) return
  patchAndSearch({ kind: val })
}

const onYearPresetChange = (val) => {
  if (!val) {
    patchAndSearch({ yearPreset: '', yearMin: 0, yearMax: 0 })
    return
  }
  if (val.startsWith('exact:')) {
    const yr = Number(val.slice(6)) || 0
    patchAndSearch({ yearPreset: val, yearMin: yr, yearMax: yr })
    return
  }
  if (val.startsWith('range:')) {
    const [, minS, maxS] = val.split(':')
    patchAndSearch({ yearPreset: val, yearMin: Number(minS) || 0, yearMax: Number(maxS) || 0 })
  }
}

const isPricePreset = (pr) => props.filters.priceMin === pr.min && props.filters.priceMax === pr.max
const applyPricePreset = (pr) => {
  if (isPricePreset(pr)) {
    patchAndSearch({ priceMin: 0, priceMax: 0 })
  } else {
    patchAndSearch({ priceMin: pr.min, priceMax: pr.max, pricedOnly: true })
  }
}

const isTdpPreset = (tp) => props.filters.tdpMin === tp.min && props.filters.tdpMax === tp.max
const applyTdpPreset = (tp) => {
  if (isTdpPreset(tp)) {
    patchAndSearch({ tdpMin: 0, tdpMax: 0 })
  } else {
    patchAndSearch({ tdpMin: tp.min, tdpMax: tp.max })
  }
}

const applyAdvanced = () => {
  advancedOpen.value = false
  emit('search')
}

const clearAdvanced = () => {
  patchAndSearch({ priceMin: 0, priceMax: 0, pricedOnly: false, tdpMin: 0, tdpMax: 0, hasBenchmarks: false })
}

const advancedActiveCount = computed(() => {
  let n = 0
  if (props.filters.priceMin > 0 || props.filters.priceMax > 0) n++
  if (props.filters.pricedOnly) n++
  if (props.filters.tdpMin > 0 || props.filters.tdpMax > 0) n++
  if (props.filters.hasBenchmarks) n++
  return n
})

const KIND_LABELS = { base: '原厂基准', variant: '非公变体', mod: '魔改档案' }
const SORT_LABELS = {
  tier_asc: '天梯分 低→高',
  price_asc: '参考市价 低→高',
  price_desc: '参考市价 高→低',
  vram_desc: '显存容量 高→低',
  vram_asc: '显存容量 低→高',
  tdp_desc: '标称功耗 高→低',
  tdp_asc: '标称功耗 低→高',
  release_desc: '发布年份 新→旧',
  release_asc: '发布年份 旧→新',
  name_asc: '型号名称 A→Z',
  name_desc: '型号名称 Z→A',
}

// 接入 useActiveFilters：统一派生高亮态与 Chips
const af = useActiveFilters(() => [
  {
    key: 'keyword',
    label: '关键词',
    get: () => props.filters.keyword,
    reset: () => patchAndSearch({ keyword: '' }),
  },
  {
    key: 'kind',
    label: '形态',
    get: () => props.filters.kind,
    format: (v) => KIND_LABELS[v] || v,
    reset: () => patchAndSearch({ kind: '' }),
  },
  {
    key: 'brand',
    label: '品牌',
    get: () => props.filters.brand,
    reset: () => patchAndSearch({ brand: '' }),
  },
  {
    key: 'architecture',
    label: '架构',
    get: () => props.filters.architecture,
    reset: () => patchAndSearch({ architecture: '' }),
  },
  {
    key: 'yearPreset',
    label: '年份',
    get: () => props.filters.yearPreset,
    format: (v) => {
      if (!v) return ''
      if (v.startsWith('exact:')) return `${v.slice(6)}年`
      if (v.startsWith('range:')) {
        const [, a, b] = v.split(':')
        return `${a}~${b}年`
      }
      return v
    },
    reset: () => patchAndSearch({ yearPreset: '', yearMin: 0, yearMax: 0 }),
  },
  {
    key: 'priceRange',
    label: '市价',
    get: () => (props.filters.priceMin > 0 || props.filters.priceMax > 0 ? `${props.filters.priceMin || 0}~${props.filters.priceMax || '∞'}` : ''),
    format: () => {
      const a = props.filters.priceMin
      const b = props.filters.priceMax
      if (a > 0 && b > 0) return `¥${a.toLocaleString()}~¥${b.toLocaleString()}`
      if (a > 0) return `≥¥${a.toLocaleString()}`
      if (b > 0) return `≤¥${b.toLocaleString()}`
      return ''
    },
    reset: () => patchAndSearch({ priceMin: 0, priceMax: 0 }),
  },
  {
    key: 'pricedOnly',
    label: '报价',
    get: () => (props.filters.pricedOnly ? '仅看有报价' : ''),
    reset: () => patchAndSearch({ pricedOnly: false }),
  },
  {
    key: 'tdpRange',
    label: '功耗',
    get: () => (props.filters.tdpMin > 0 || props.filters.tdpMax > 0 ? `${props.filters.tdpMin || 0}~${props.filters.tdpMax || '∞'}` : ''),
    format: () => {
      const a = props.filters.tdpMin
      const b = props.filters.tdpMax
      if (a > 0 && b > 0) return `${a}W~${b}W`
      if (a > 0) return `≥${a}W`
      if (b > 0) return `≤${b}W`
      return ''
    },
    reset: () => patchAndSearch({ tdpMin: 0, tdpMax: 0 }),
  },
  {
    key: 'hasBenchmarks',
    label: '实测跑分',
    get: () => (props.filters.hasBenchmarks ? '仅看有实测' : ''),
    reset: () => patchAndSearch({ hasBenchmarks: false }),
  },
  {
    key: 'sortBy',
    label: '排序',
    defaultValue: 'tier_desc',
    get: () => props.filters.sortBy,
    format: (v) => SORT_LABELS[v] || v,
    reset: () => patchAndSearch({ sortBy: 'tier_desc' }),
  },
])

const activePillStyle = { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)', borderColor: 'var(--tx-accent-border)' }
const dangerPillStyle = { background: 'var(--tx-danger-soft)', color: 'var(--tx-danger)', borderColor: 'var(--tx-danger)' }
const idlePillStyle = { background: 'var(--tx-card)', color: 'var(--tx-text-secondary)', borderColor: 'var(--tx-border)' }
const activeOutlineStyle = { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)', borderColor: 'var(--tx-accent-border)' }
</script>
