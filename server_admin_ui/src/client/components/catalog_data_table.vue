<!-- TeraX 硬件图谱虚拟表格（默认「精简一览」一眼认清设备，可一键切至「完整参数」；纯懒计算 WeakMap 缓存零切换卡顿） -->
<template>
  <div class="tx-card tx-merged-table flex-1 min-h-0 flex flex-col overflow-hidden" data-testid="catalog-virtual-table">
    <DataTable
      ref="tableRef"
      :key="simpleMode ? 'simple' : 'full'"
      :columns="columns"
      :visible-keys="effectiveVisibleKeys"
      :rows="rows"
      row-key="slug"
      :loading="loading"
      fill-height
      fixed-layout
      compact
      :estimate-size="simpleMode ? 84 : 168"
      empty-text="未找到匹配的硬件档案，试试清空筛选条件或更换关键词。"
    >
      <!-- 列 1 表头：型号 / 年份 双指标独立排序 -->
      <template #header-identity>
        <div class="inline-flex items-center gap-0.5">
          <button
            type="button"
            class="tx-th-sort-btn !px-1"
            :class="{ 'is-active': sortBy === 'name_asc' || sortBy === 'name_desc' }"
            title="按型号名称排序"
            @click.stop="toggleHeaderSort('name_asc', 'name_desc')"
          >
            <span>{{ simpleMode ? '硬件型号' : '型号 / 芯片' }}</span>
            <Icon :icon="multiSortIcon('name_asc', 'name_desc')" class="w-3 h-3" />
          </button>
          <span style="color: var(--tx-text-muted)">/</span>
          <button
            type="button"
            class="tx-th-sort-btn !px-1"
            :class="{ 'is-active': sortBy === 'release_desc' || sortBy === 'release_asc' }"
            title="按发布年份排序"
            @click.stop="toggleHeaderSort('release_desc', 'release_asc')"
          >
            <span>年份</span>
            <Icon :icon="multiSortIcon('release_asc', 'release_desc')" class="w-3 h-3" />
          </button>
        </div>
      </template>

      <!-- 精简模式列头：天梯分 / 功耗 / 市价 独立可排序列 -->
      <template #header-tierScore>
        <button
          type="button"
          class="tx-th-sort-btn !px-1"
          :class="{ 'is-active': sortBy === 'tier_desc' || sortBy === 'tier_asc' }"
          title="按综合天梯分排序"
          @click.stop="toggleHeaderSort('tier_desc', 'tier_asc')"
        >
          <span>天梯分</span>
          <Icon :icon="multiSortIcon('tier_asc', 'tier_desc')" class="w-3 h-3" />
        </button>
      </template>

      <template #header-tdpWatts>
        <button
          type="button"
          class="tx-th-sort-btn !px-1"
          :class="{ 'is-active': sortBy === 'tdp_desc' || sortBy === 'tdp_asc' }"
          :title="`按${powerColumnLabel}排序`"
          @click.stop="toggleHeaderSort('tdp_desc', 'tdp_asc')"
        >
          <span>{{ powerColumnLabel }}</span>
          <Icon :icon="multiSortIcon('tdp_asc', 'tdp_desc')" class="w-3 h-3" />
        </button>
      </template>

      <template #header-refStreetCny>
        <button
          type="button"
          class="tx-th-sort-btn !px-1"
          :class="{ 'is-active': sortBy === 'price_asc' || sortBy === 'price_desc' }"
          title="按参考市价排序"
          @click.stop="toggleHeaderSort('price_asc', 'price_desc')"
        >
          <span>参考市价</span>
          <Icon :icon="multiSortIcon('price_asc', 'price_desc')" class="w-3 h-3" />
        </button>
      </template>

      <!-- 完整模式列 3 表头：GPU/设备支持按显存容量独立排序 -->
      <template #header-memory="{ column }">
        <div v-if="!category || isGpuCategory(category) || category === 'device'" class="inline-flex items-center gap-0.5">
          <button
            type="button"
            class="tx-th-sort-btn !px-1"
            :class="{ 'is-active': sortBy === 'vram_desc' || sortBy === 'vram_asc' }"
            title="按显存容量排序"
            @click.stop="toggleHeaderSort('vram_desc', 'vram_asc')"
          >
            <span>显存</span>
            <Icon :icon="multiSortIcon('vram_asc', 'vram_desc')" class="w-3 h-3" />
          </button>
          <span style="color: var(--tx-text-muted)">/ 位宽 / 带宽</span>
        </div>
        <span v-else>{{ column.label }}</span>
      </template>

      <!-- 完整模式列 6 表头：天梯 / 功耗 / 市价 三指标独立排序 -->
      <template #header-metrics>
        <div class="inline-flex items-center gap-0.5 flex-wrap">
          <button
            type="button"
            class="tx-th-sort-btn !px-1"
            :class="{ 'is-active': sortBy === 'tier_desc' || sortBy === 'tier_asc' }"
            title="按综合天梯分排序"
            @click.stop="toggleHeaderSort('tier_desc', 'tier_asc')"
          >
            <span>天梯</span>
            <Icon :icon="multiSortIcon('tier_asc', 'tier_desc')" class="w-3 h-3" />
          </button>
          <span style="color: var(--tx-text-muted)">·</span>
          <button
            type="button"
            class="tx-th-sort-btn !px-1"
            :class="{ 'is-active': sortBy === 'tdp_desc' || sortBy === 'tdp_asc' }"
            title="按标称功耗排序"
            @click.stop="toggleHeaderSort('tdp_desc', 'tdp_asc')"
          >
            <span>功耗</span>
            <Icon :icon="multiSortIcon('tdp_asc', 'tdp_desc')" class="w-3 h-3" />
          </button>
          <span style="color: var(--tx-text-muted)">·</span>
          <button
            type="button"
            class="tx-th-sort-btn !px-1"
            :class="{ 'is-active': sortBy === 'price_asc' || sortBy === 'price_desc' }"
            title="按参考市价排序"
            @click.stop="toggleHeaderSort('price_asc', 'price_desc')"
          >
            <span>市价</span>
            <Icon :icon="multiSortIcon('price_asc', 'price_desc')" class="w-3 h-3" />
          </button>
        </div>
      </template>

      <!-- 列 1：精简模式左图右文（宽裕不挤压，一眼认出设备）；完整模式大图置顶 -->
      <template #cell-identity="{ row }">
        <div v-if="simpleMode" class="flex items-center gap-3 min-w-0">
          <button
            type="button"
            class="tx-thumb-box group relative w-[86px] h-[60px] rounded-lg overflow-hidden border shrink-0 flex items-center justify-center p-0 transition-colors"
            :class="row.imageUrl && !failedImages[row.slug] ? 'cursor-zoom-in' : 'cursor-pointer'"
            style="background: var(--tx-media-bg); border-color: var(--tx-border);"
            :title="row.imageUrl && !failedImages[row.slug] ? `点击查看大图：${row.displayName}` : row.displayName"
            @click.stop="onThumbClick(row)"
          >
            <img
              v-if="row.imageUrl && !failedImages[row.slug]"
              :src="row.imageUrl"
              :alt="row.displayName"
              loading="lazy"
              decoding="async"
              class="w-full h-full object-contain p-1 transition-transform duration-200 group-hover:scale-[1.06]"
              @error="failedImages[row.slug] = true"
            />
            <Icon v-else :icon="categoryIcon(row.category)" class="w-6 h-6 opacity-85" :style="{ color: brandAccentColor(row) }" />
            <span
              v-if="row.imageUrl && !failedImages[row.slug]"
              class="pointer-events-none absolute right-1 bottom-1 w-4 h-4 rounded flex items-center justify-center opacity-0 group-hover:opacity-100 transition-opacity"
              style="background: rgba(15, 23, 42, 0.78); color: #f8fafc;"
            >
              <Icon icon="lucide:zoom-in" class="w-2.5 h-2.5" />
            </span>
          </button>

          <div class="min-w-0 flex-1 space-y-1">
            <div class="flex flex-wrap items-center gap-1.5 leading-snug">
              <span
                class="tx-copy-item font-bold text-[13.5px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:name` }"
                style="color: var(--tx-text)"
                :title="`点击复制型号：${row.displayName}`"
                @click.stop="copyItemText(row.displayName, `${row.slug}:name`, '型号')"
              >
                {{ row.displayName }}
              </span>
              <span
                v-if="row.isModded"
                class="tx-pill tx-pill-danger tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:mod` }"
                title="点击复制魔改状态"
                @click.stop="copyItemText(row.modRiskLevel && row.modRiskLevel !== 'none' ? `魔改·${row.modRiskLevel}` : '魔改', `${row.slug}:mod`, '标签')"
              >
                魔改{{ row.modRiskLevel && row.modRiskLevel !== 'none' ? `·${row.modRiskLevel}` : '' }}
              </span>
              <span
                v-else-if="row.modRiskLevel && row.modRiskLevel !== 'none'"
                class="tx-pill tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="[row.modRiskLevel === 'high' ? 'tx-pill-danger' : 'tx-pill-warning', { 'is-copied': copiedKey === `${row.slug}:risk` }]"
                :title="`避坑风险提示（点击复制）：${row.driverNotes || row.modRiskLevel}`"
                @click.stop="copyItemText(`风险·${row.modRiskLevel}`, `${row.slug}:risk`, '风险提示')"
              >
                避坑·{{ row.modRiskLevel }}
              </span>
              <span
                v-else-if="row.kind === 'variant'"
                class="tx-pill tx-pill-accent tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:kind` }"
                title="点击复制变体形态"
                @click.stop="copyItemText('非公', `${row.slug}:kind`, '形态')"
              >
                非公
              </span>
              <span
                v-if="!category"
                class="tx-pill tx-pill-neutral tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:cat` }"
                :title="`点击复制品类：${categoryLabelOf(row.category)}`"
                @click.stop="copyItemText(categoryLabelOf(row.category), `${row.slug}:cat`, '品类')"
              >
                {{ categoryLabelOf(row.category) }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[11px] tx-mono">
              <span
                class="tx-copy-item inline-flex items-center"
                :class="{ 'is-copied': copiedKey === `${row.slug}:brand` }"
                :title="`点击复制品牌：${row.brand}`"
                @click.stop="copyItemText(row.brand, `${row.slug}:brand`, '品牌')"
              >
                <BrandBadge :brand="row.brand" size="sm" />
              </span>
              <span
                v-if="row.dieCode"
                class="tx-copy-item font-semibold"
                :class="{ 'is-copied': copiedKey === `${row.slug}:die` }"
                style="color: var(--tx-cyan)"
                :title="`点击复制芯片代号：${row.dieCode}`"
                @click.stop="copyItemText(row.dieCode, `${row.slug}:die`, '芯片代号')"
              >
                {{ row.dieCode }}
              </span>
              <span
                v-if="row.architecture"
                class="tx-copy-item"
                :class="{ 'is-copied': copiedKey === `${row.slug}:arch` }"
                style="color: var(--tx-text-secondary)"
                :title="`点击复制架构：${row.architecture}`"
                @click.stop="copyItemText(row.architecture, `${row.slug}:arch`, '架构')"
              >
                {{ row.architecture }}
              </span>
              <span
                v-else-if="row.series"
                class="tx-copy-item"
                :class="{ 'is-copied': copiedKey === `${row.slug}:series` }"
                style="color: var(--tx-text-muted)"
                :title="`点击复制系列：${row.series}`"
                @click.stop="copyItemText(row.series, `${row.slug}:series`, '系列')"
              >
                {{ row.series }}
              </span>
              <span
                v-if="row.releaseYear"
                class="tx-copy-item"
                :class="{ 'is-copied': copiedKey === `${row.slug}:year` }"
                style="color: var(--tx-text-muted)"
                :title="`点击复制年份：${row.releaseYear}`"
                @click.stop="copyItemText(String(row.releaseYear), `${row.slug}:year`, '年份')"
              >
                · {{ row.releaseYear }}
              </span>
            </div>
          </div>
        </div>

        <!-- 完整参数模式：高清宽幅封面置顶 + 全宽文字 -->
        <div v-else class="flex flex-col gap-1.5 min-w-0">
          <button
            type="button"
            class="tx-thumb-box group relative w-full max-w-[168px] h-[84px] rounded-lg overflow-hidden border flex items-center justify-center p-0 transition-colors"
            :class="row.imageUrl && !failedImages[row.slug] ? 'cursor-zoom-in' : 'cursor-pointer'"
            style="background: var(--tx-media-bg); border-color: var(--tx-border);"
            :title="row.imageUrl && !failedImages[row.slug] ? `点击查看大图：${row.displayName}` : row.displayName"
            @click.stop="onThumbClick(row)"
          >
            <img
              v-if="row.imageUrl && !failedImages[row.slug]"
              :src="row.imageUrl"
              :alt="row.displayName"
              loading="lazy"
              decoding="async"
              class="w-full h-full object-contain p-1 transition-transform duration-200 group-hover:scale-[1.05]"
              @error="failedImages[row.slug] = true"
            />
            <Icon v-else :icon="categoryIcon(row.category)" class="w-7 h-7 opacity-85" :style="{ color: brandAccentColor(row) }" />
            <span
              v-if="row.imageUrl && !failedImages[row.slug]"
              class="pointer-events-none absolute right-1.5 bottom-1.5 w-5 h-5 rounded-md flex items-center justify-center opacity-0 group-hover:opacity-100 transition-opacity"
              style="background: rgba(15, 23, 42, 0.78); color: #f8fafc;"
            >
              <Icon icon="lucide:zoom-in" class="w-3 h-3" />
            </span>
          </button>

          <div class="min-w-0 space-y-0.5">
            <div class="flex flex-wrap items-center gap-1 leading-snug">
              <span
                class="tx-copy-item font-bold text-[13px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:name` }"
                style="color: var(--tx-text)"
                :title="`点击复制型号：${row.displayName}`"
                @click.stop="copyItemText(row.displayName, `${row.slug}:name`, '型号')"
              >
                {{ row.displayName }}
              </span>
              <span
                v-if="row.isModded"
                class="tx-pill tx-pill-danger tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:mod` }"
                title="点击复制魔改状态"
                @click.stop="copyItemText(row.modRiskLevel && row.modRiskLevel !== 'none' ? `魔改·${row.modRiskLevel}` : '魔改', `${row.slug}:mod`, '标签')"
              >
                魔改{{ row.modRiskLevel && row.modRiskLevel !== 'none' ? `·${row.modRiskLevel}` : '' }}
              </span>
              <span
                v-else-if="row.modRiskLevel && row.modRiskLevel !== 'none'"
                class="tx-pill tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="[row.modRiskLevel === 'high' ? 'tx-pill-danger' : 'tx-pill-warning', { 'is-copied': copiedKey === `${row.slug}:risk` }]"
                :title="`避坑风险提示（点击复制）：${row.driverNotes || row.modRiskLevel}`"
                @click.stop="copyItemText(`风险·${row.modRiskLevel}`, `${row.slug}:risk`, '风险提示')"
              >
                避坑·{{ row.modRiskLevel }}
              </span>
              <span
                v-else-if="row.kind === 'variant'"
                class="tx-pill tx-pill-accent tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:kind` }"
                title="点击复制变体形态"
                @click.stop="copyItemText('非公', `${row.slug}:kind`, '形态')"
              >
                非公
              </span>
              <span
                v-if="!category"
                class="tx-pill tx-pill-neutral tx-copy-item !py-0 !px-1.5 !text-[10px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:cat` }"
                :title="`点击复制品类：${categoryLabelOf(row.category)}`"
                @click.stop="copyItemText(categoryLabelOf(row.category), `${row.slug}:cat`, '品类')"
              >
                {{ categoryLabelOf(row.category) }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-[11px] tx-mono">
              <span
                class="tx-copy-item inline-flex items-center"
                :class="{ 'is-copied': copiedKey === `${row.slug}:brand` }"
                :title="`点击复制品牌：${row.brand}`"
                @click.stop="copyItemText(row.brand, `${row.slug}:brand`, '品牌')"
              >
                <BrandBadge :brand="row.brand" size="sm" />
              </span>
              <span
                v-if="row.dieCode"
                class="tx-copy-item"
                :class="{ 'is-copied': copiedKey === `${row.slug}:die` }"
                style="color: var(--tx-cyan)"
                :title="`点击复制芯片代号：${row.dieCode}`"
                @click.stop="copyItemText(row.dieCode, `${row.slug}:die`, '芯片代号')"
              >
                {{ row.dieCode }}
              </span>
              <span
                v-if="row.architecture"
                class="tx-copy-item"
                :class="{ 'is-copied': copiedKey === `${row.slug}:arch` }"
                style="color: var(--tx-text-secondary)"
                :title="`点击复制架构：${row.architecture}`"
                @click.stop="copyItemText(row.architecture, `${row.slug}:arch`, '架构')"
              >
                {{ row.architecture }}
              </span>
              <span
                v-else-if="row.series"
                class="tx-copy-item"
                :class="{ 'is-copied': copiedKey === `${row.slug}:series` }"
                style="color: var(--tx-text-muted)"
                :title="`点击复制系列：${row.series}`"
                @click.stop="copyItemText(row.series, `${row.slug}:series`, '系列')"
              >
                {{ row.series }}
              </span>
              <span
                v-if="row.releaseYear"
                class="tx-copy-item"
                :class="{ 'is-copied': copiedKey === `${row.slug}:year` }"
                style="color: var(--tx-text-muted)"
                :title="`点击复制年份：${row.releaseYear}`"
                @click.stop="copyItemText(String(row.releaseYear), `${row.slug}:year`, '年份')"
              >
                · {{ row.releaseYear }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-1 pt-0.5">
              <button
                type="button"
                class="tx-copy-item border-0 bg-transparent p-0 text-[10px] tx-mono hover:underline truncate max-w-[140px]"
                :class="{ 'is-copied': copiedKey === `${row.slug}:slug` }"
                style="color: var(--tx-text-muted)"
                :title="copiedKey === `${row.slug}:slug` ? '已复制 Slug' : `点击复制 ${row.slug}`"
                @click.stop="copyItemText(row.slug, `${row.slug}:slug`, 'Slug')"
              >
                {{ copiedKey === `${row.slug}:slug` ? '✓ 已复制' : row.slug }}
              </button>
              <span
                v-for="t in (row.tags || []).slice(0, 2)"
                :key="t"
                class="tx-copy-item px-1.5 py-0 rounded text-[10px] border whitespace-nowrap"
                :class="{ 'is-copied': copiedKey === `${row.slug}:tag:${t}` }"
                style="background: var(--tx-surface-sub); border-color: var(--tx-divider); color: var(--tx-text-secondary)"
                :title="`点击复制标签：${t}`"
                @click.stop="copyItemText(t, `${row.slug}:tag:${t}`, '标签')"
              >
                {{ t }}
              </span>
            </div>
          </div>
        </div>
      </template>

      <!-- 精简模式列 2：一眼核心亮点（2 行聚焦参数 + 关键特性微标签，点击任意字段即复制） -->
      <template #cell-summary="{ row }">
        <div class="space-y-1 min-w-0">
          <div v-if="summaryOf(row).primary.length" class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12.5px] tx-mono">
            <span
              v-for="kv in summaryOf(row).primary"
              :key="kv.key"
              class="tx-copy-item inline-flex items-baseline gap-1 px-0.5"
              :class="{ 'is-copied': copiedKey === `${row.slug}:sp:${kv.key}` }"
              :title="`点击复制 ${kv.fullLabel}：${kv.value}`"
              @click.stop="copyItemText(kv.value, `${row.slug}:sp:${kv.key}`, kv.fullLabel)"
            >
              <span class="text-[11px]" style="color: var(--tx-text-muted)">{{ kv.label }}</span>
              <span class="font-bold" :style="{ color: kv.color }">{{ kv.value }}</span>
              <span
                v-if="kv.isEstimated"
                class="text-[9px] px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参数为结构规律估算值，装机请以实测规格核实"
              >≈估算</span>
            </span>
          </div>

          <div
            v-if="summaryOf(row).secondary.length || summaryOf(row).badges.length || summaryOf(row).topBenchmark"
            class="flex flex-wrap items-center gap-x-2 gap-y-1 text-[11.5px] tx-mono"
          >
            <span
              v-for="kv in summaryOf(row).secondary"
              :key="kv.key"
              class="tx-copy-item inline-flex items-baseline gap-1 px-0.5"
              :class="{ 'is-copied': copiedKey === `${row.slug}:ss:${kv.key}` }"
              :title="`点击复制 ${kv.fullLabel}：${kv.value}`"
              @click.stop="copyItemText(kv.value, `${row.slug}:ss:${kv.key}`, kv.fullLabel)"
            >
              <span class="text-[10.5px]" style="color: var(--tx-text-muted)">{{ kv.label }}</span>
              <span class="font-medium" :style="{ color: kv.color }">{{ kv.value }}</span>
              <span
                v-if="kv.isEstimated"
                class="text-[9px] px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参数为结构规律估算值，装机请以实测规格核实"
              >≈估算</span>
            </span>
            <span
              v-if="summaryOf(row).topBenchmark"
              class="tx-copy-item px-1.5 py-0 rounded text-[10.5px] font-semibold"
              :class="{ 'is-copied': copiedKey === `${row.slug}:sbm` }"
              style="background: var(--tx-purple-soft); color: var(--tx-purple);"
              :title="`点击复制跑分：${summaryOf(row).topBenchmark.label} ${summaryOf(row).topBenchmark.text} (${summaryOf(row).topBenchmark.source?.trim() || '来源未标注'})`"
              @click.stop="copyItemText(`${summaryOf(row).topBenchmark.label} ${summaryOf(row).topBenchmark.text}`, `${row.slug}:sbm`, '实测跑分')"
            >
              {{ summaryOf(row).topBenchmark.label }} {{ summaryOf(row).topBenchmark.text }}
            </span>
            <span
              v-for="b in summaryOf(row).badges"
              :key="b.key"
              class="tx-copy-item px-1.5 py-0 rounded text-[10px] font-semibold whitespace-nowrap"
              :class="{ 'is-copied': copiedKey === `${row.slug}:sb:${b.key}` }"
              :style="{ background: b.bg, color: b.color }"
              :title="`点击复制：${b.fullLabel}`"
              @click.stop="copyItemText(b.text, `${row.slug}:sb:${b.key}`, b.fullLabel)"
            >
              {{ b.text }}
            </span>
          </div>
        </div>
      </template>

      <!-- 精简模式列 3/4/5：天梯分 / 功耗 / 市价（单值对齐，点击即复制） -->
      <template #cell-tierScore="{ row }">
        <span
          class="tx-mono text-[14px] font-extrabold tx-tabular"
          :class="row.tierScore > 0 ? ['tx-copy-item px-1', { 'is-copied': copiedKey === `${row.slug}:tier` }] : ''"
          :style="{ color: row.tierScore > 0 ? 'var(--tx-accent)' : 'var(--tx-text-muted)' }"
          :title="row.tierScore > 0 ? `点击复制天梯分：${row.tierScore}` : undefined"
          @click.stop="row.tierScore > 0 && copyItemText(String(row.tierScore), `${row.slug}:tier`, '天梯分')"
        >
          {{ row.tierScore > 0 ? row.tierScore : '--' }}
        </span>
      </template>

      <template #cell-tdpWatts="{ row }">
        <span
          class="tx-mono text-[13px] font-semibold tx-tabular inline-flex items-center justify-end gap-1"
          :class="effectivePowerWatts(row) > 0 ? ['tx-copy-item px-1', { 'is-copied': copiedKey === `${row.slug}:tdp` }] : ''"
          :style="{ color: effectivePowerWatts(row) > 0 ? 'var(--tx-orange)' : 'var(--tx-text-muted)' }"
          :title="effectivePowerWatts(row) > 0 ? `点击复制${powerLabelOf(row.category)}：${effectivePowerWatts(row)}W` : undefined"
          @click.stop="effectivePowerWatts(row) > 0 && copyItemText(`${effectivePowerWatts(row)}W`, `${row.slug}:tdp`, powerLabelOf(row.category))"
        >
          <span>{{ effectivePowerWatts(row) > 0 ? `${effectivePowerWatts(row)}W` : '--' }}</span>
          <span
            v-if="effectivePowerWatts(row) > 0 && isPowerEstimated(row)"
            class="text-[9px] px-1 rounded font-semibold"
            style="background: var(--tx-warning-soft); color: var(--tx-warning)"
            title="解热功耗为结构规律估算值，装机压测请以实测为准"
          >≈估算</span>
        </span>
      </template>

      <template #cell-refStreetCny="{ row }">
        <div class="tx-tabular">
          <div class="inline-flex items-center justify-end gap-1">
            <span
              class="tx-mono text-[13.5px] font-bold inline-block"
              :class="row.refStreetCny > 0 ? ['tx-copy-item px-1', { 'is-copied': copiedKey === `${row.slug}:price` }] : ''"
              :style="{ color: row.refStreetCny > 0 ? 'var(--tx-success)' : 'var(--tx-text-muted)' }"
              :title="row.refStreetCny > 0 ? `点击复制参考市价：¥${row.refStreetCny.toLocaleString('en-US')}` : undefined"
              @click.stop="row.refStreetCny > 0 && copyItemText(`¥${row.refStreetCny}`, `${row.slug}:price`, '参考市价')"
            >
              {{ row.refStreetCny > 0 ? `¥${row.refStreetCny.toLocaleString('en-US')}` : '--' }}
            </span>
            <span
              v-if="row.refStreetCny > 0 && isStreetPriceEstimated(row)"
              class="text-[9px] px-1 rounded font-semibold"
              style="background: var(--tx-warning-soft); color: var(--tx-warning)"
              title="该参考市价基于容量/规格梯队估算，实际售价请以渠道为准"
            >≈估算</span>
          </div>
          <div
            v-if="row.msrpCny > 0 && row.msrpCny !== row.refStreetCny"
            class="tx-mono text-[10.5px] inline-flex items-center justify-end gap-1"
            style="color: var(--tx-text-muted)"
          >
            <span
              class="tx-copy-item px-0.5"
              :class="{ 'is-copied': copiedKey === `${row.slug}:msrp` }"
              :title="`点击复制${isMsrpFxConverted(row) ? '美元汇率折算价' : '首发价'}：¥${row.msrpCny.toLocaleString('en-US')}`"
              @click.stop="copyItemText(`¥${row.msrpCny}`, `${row.slug}:msrp`, '首发价')"
            >
              {{ isMsrpFxConverted(row) ? '≈折算' : '首发' }} ¥{{ row.msrpCny.toLocaleString('en-US') }}
            </span>
          </div>
        </div>
      </template>

      <!-- 完整模式列 2：核心规模 / 频率 / 架构 -->
      <template #cell-core="{ row }">
        <div v-if="mergedOf(row).coreRows.length || mergedOf(row).coreBadges.length" class="tx-kv-stack">
          <div
            v-for="kv in mergedOf(row).coreRows"
            :key="kv.key"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:core:${kv.key}` }"
            :title="`点击复制 ${kv.fullLabel}：${kv.value}`"
            @click.stop="copyItemText(kv.value, `${row.slug}:core:${kv.key}`, kv.fullLabel)"
          >
            <span class="tx-kv-label min-w-[2.8em]">{{ kv.label }}</span>
            <span class="tx-kv-val tx-mono font-semibold" :style="{ color: kv.color }">
              {{ kv.value }}
              <span v-if="kv.isDelta" class="text-[9.5px] ml-0.5" title="相对原厂规格的改动项">Δ</span>
              <span
                v-if="kv.isEstimated"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参数为结构规律估算值，装机请以实测规格核实"
              >≈估算</span>
            </span>
          </div>
          <div v-if="mergedOf(row).coreBadges.length" class="flex flex-wrap gap-1 pt-0.5">
            <span
              v-for="b in mergedOf(row).coreBadges"
              :key="b.key"
              class="tx-copy-item px-1.5 py-0 rounded text-[10px] font-semibold whitespace-nowrap"
              :class="{ 'is-copied': copiedKey === `${row.slug}:cb:${b.key}` }"
              :style="{ background: b.bg, color: b.color }"
              :title="`点击复制：${b.fullLabel}`"
              @click.stop="copyItemText(b.text, `${row.slug}:cb:${b.key}`, b.fullLabel)"
            >
              {{ b.isNegative ? '' : '✓ ' }}{{ b.text }}
            </span>
          </div>
        </div>
        <span v-else class="text-xs" style="color: var(--tx-text-muted)">--</span>
      </template>

      <!-- 完整模式列 3：显存 / 位宽 / 带宽 -->
      <template #cell-memory="{ row }">
        <div v-if="mergedOf(row).memoryRows.length || mergedOf(row).memoryBadges.length" class="tx-kv-stack">
          <div
            v-for="kv in mergedOf(row).memoryRows"
            :key="kv.key"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:mem:${kv.key}` }"
            :title="`点击复制 ${kv.fullLabel}：${kv.value}`"
            @click.stop="copyItemText(kv.value, `${row.slug}:mem:${kv.key}`, kv.fullLabel)"
          >
            <span class="tx-kv-label min-w-[2.6em]">{{ kv.label }}</span>
            <span class="tx-kv-val tx-mono font-semibold" :style="{ color: kv.color }">
              {{ kv.value }}
              <span v-if="kv.isDelta" class="text-[9.5px] ml-0.5" title="相对原厂规格的改动项">Δ</span>
              <span
                v-if="kv.isEstimated"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参数为结构规律估算值，装机请以实测规格核实"
              >≈估算</span>
            </span>
          </div>
          <div v-if="mergedOf(row).memoryBadges.length" class="flex flex-wrap gap-1 pt-0.5">
            <span
              v-for="b in mergedOf(row).memoryBadges"
              :key="b.key"
              class="tx-copy-item px-1.5 py-0 rounded text-[10px] font-semibold whitespace-nowrap"
              :class="{ 'is-copied': copiedKey === `${row.slug}:mb:${b.key}` }"
              :style="{ background: b.bg, color: b.color }"
              :title="`点击复制：${b.fullLabel}`"
              @click.stop="copyItemText(b.text, `${row.slug}:mb:${b.key}`, b.fullLabel)"
            >
              {{ b.isNegative ? '' : '✓ ' }}{{ b.text }}
            </span>
          </div>
        </div>
        <span v-else class="text-xs" style="color: var(--tx-text-muted)">--</span>
      </template>

      <!-- 完整模式列 4：AI 算力 / 视频硬编解码 -->
      <template #cell-accel="{ row }">
        <div v-if="mergedOf(row).accelRows.length || mergedOf(row).accelBadges.length" class="tx-kv-stack">
          <div
            v-for="kv in mergedOf(row).accelRows"
            :key="kv.key"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:acc:${kv.key}` }"
            :title="`点击复制 ${kv.fullLabel}：${kv.value}`"
            @click.stop="copyItemText(kv.value, `${row.slug}:acc:${kv.key}`, kv.fullLabel)"
          >
            <span class="tx-kv-label min-w-[3.2em]">{{ kv.label }}</span>
            <span
              v-if="kv.pill"
              class="px-1.5 py-0 rounded text-[10.5px] font-semibold"
              :style="{ background: kv.bg, color: kv.color }"
            >
              {{ kv.value }}
            </span>
            <span v-else class="tx-kv-val tx-mono font-semibold" :style="{ color: kv.color }">
              {{ kv.value }}
              <span v-if="kv.isDelta" class="text-[9.5px] ml-0.5" title="相对原厂规格的改动项">Δ</span>
              <span
                v-if="kv.isEstimated"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参数为结构规律估算值，装机请以实测规格核实"
              >≈估算</span>
            </span>
          </div>
          <div v-if="mergedOf(row).accelBadges.length" class="flex flex-wrap gap-1 pt-0.5">
            <span
              v-for="b in mergedOf(row).accelBadges"
              :key="b.key"
              class="tx-copy-item px-1.5 py-0 rounded text-[10px] font-semibold whitespace-nowrap"
              :class="{ 'is-copied': copiedKey === `${row.slug}:ab:${b.key}` }"
              :style="{ background: b.bg, color: b.color }"
              :title="`点击复制：${b.fullLabel}`"
              @click.stop="copyItemText(b.text, `${row.slug}:ab:${b.key}`, b.fullLabel)"
            >
              {{ b.isNegative ? '' : '✓ ' }}{{ b.text }}
            </span>
          </div>
        </div>
        <span v-else class="text-xs" style="color: var(--tx-text-muted)">--</span>
      </template>

      <!-- 完整模式列 5：接口 / 供电 / 物理工程 -->
      <template #cell-io="{ row }">
        <div class="tx-kv-stack">
          <div
            v-for="kv in mergedOf(row).ioRows"
            :key="kv.key"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:io:${kv.key}` }"
            :title="`点击复制 ${kv.fullLabel}：${kv.value}`"
            @click.stop="copyItemText(kv.value, `${row.slug}:io:${kv.key}`, kv.fullLabel)"
          >
            <span class="tx-kv-label min-w-[2.6em]">{{ kv.label }}</span>
            <span class="tx-kv-val tx-mono" :style="{ color: kv.color }">
              {{ kv.value }}
              <span v-if="kv.isDelta" class="text-[9.5px] ml-0.5" title="相对原厂规格的改动项">Δ</span>
              <span
                v-if="kv.isEstimated"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参数为结构规律估算值，装机请以实测规格核实"
              >≈估算</span>
            </span>
          </div>
          <div v-if="mergedOf(row).ioBadges.length || row.thermalPads?.length" class="flex flex-wrap gap-1 pt-0.5">
            <span
              v-for="b in mergedOf(row).ioBadges"
              :key="b.key"
              class="tx-copy-item px-1.5 py-0 rounded text-[10px] font-semibold whitespace-nowrap"
              :class="{ 'is-copied': copiedKey === `${row.slug}:ib:${b.key}` }"
              :style="{ background: b.bg, color: b.color }"
              :title="`点击复制：${b.fullLabel}`"
              @click.stop="copyItemText(b.text, `${row.slug}:ib:${b.key}`, b.fullLabel)"
            >
              {{ b.isNegative ? '' : '✓ ' }}{{ b.text }}
            </span>
            <span
              v-if="row.thermalPads?.length"
              class="tx-copy-item px-1.5 py-0 rounded text-[10px] tx-mono whitespace-nowrap"
              :class="{ 'is-copied': copiedKey === `${row.slug}:pads` }"
              style="background: var(--tx-warning-soft); color: var(--tx-warning)"
              title="点击复制导热垫摘要"
              @click.stop="copyItemText(row.thermalPads.map((p) => `${p.zone} ${p.thicknessMm}mm`).join(' / '), `${row.slug}:pads`, '导热垫规格')"
            >
              导热垫 {{ row.thermalPads.length }}项
            </span>
          </div>
          <div
            v-if="(row.isModded || (row.modRiskLevel && row.modRiskLevel !== 'none')) && row.driverNotes"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:driver` }"
            title="点击复制避坑 / 驱动说明"
            @click.stop="copyItemText(row.driverNotes, `${row.slug}:driver`, row.isModded ? '魔改说明' : '避坑说明')"
          >
            <span class="tx-kv-label min-w-[2.6em]" style="color: var(--tx-danger)">{{ row.isModded ? '魔改' : '避坑' }}</span>
            <span class="tx-kv-val text-[11px]" style="color: var(--tx-warning)">{{ row.driverNotes }}</span>
          </div>
          <span
            v-if="!mergedOf(row).ioRows.length && !mergedOf(row).ioBadges.length && !row.thermalPads?.length && !((row.isModded || (row.modRiskLevel && row.modRiskLevel !== 'none')) && row.driverNotes)"
            class="text-xs"
            style="color: var(--tx-text-muted)"
          >
            --
          </span>
        </div>
      </template>

      <!-- 完整模式列 6：天梯 / 功耗 / 市价 / 实测跑分 -->
      <template #cell-metrics="{ row }">
        <div class="tx-kv-stack tx-tabular">
          <div
            class="tx-kv-row px-0.5"
            :class="row.tierScore > 0 ? ['tx-copy-item', { 'is-copied': copiedKey === `${row.slug}:tier` }] : ''"
            :title="row.tierScore > 0 ? `点击复制天梯分：${row.tierScore}` : undefined"
            @click.stop="row.tierScore > 0 && copyItemText(String(row.tierScore), `${row.slug}:tier`, '天梯分')"
          >
            <span class="tx-kv-label min-w-[2.5em]">天梯</span>
            <span class="tx-kv-val tx-mono font-bold" :style="{ color: row.tierScore > 0 ? 'var(--tx-accent)' : 'var(--tx-text-muted)' }">
              {{ row.tierScore > 0 ? row.tierScore : '--' }}
            </span>
          </div>
          <div
            class="tx-kv-row px-0.5"
            :class="effectivePowerWatts(row) > 0 ? ['tx-copy-item', { 'is-copied': copiedKey === `${row.slug}:tdp` }] : ''"
            :title="effectivePowerWatts(row) > 0 ? `点击复制${powerLabelOf(row.category)}：${effectivePowerWatts(row)}W` : undefined"
            @click.stop="effectivePowerWatts(row) > 0 && copyItemText(`${effectivePowerWatts(row)}W`, `${row.slug}:tdp`, powerLabelOf(row.category))"
          >
            <span class="tx-kv-label min-w-[2.5em]">{{ powerShortLabelOf(row.category) }}</span>
            <span class="tx-kv-val tx-mono font-semibold" :style="{ color: effectivePowerWatts(row) > 0 ? 'var(--tx-orange)' : 'var(--tx-text-muted)' }">
              {{ effectivePowerWatts(row) > 0 ? `${effectivePowerWatts(row)}W` : '--' }}
              <span
                v-if="effectivePowerWatts(row) > 0 && isPowerEstimated(row)"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="解热功耗为结构规律估算值"
              >≈估算</span>
            </span>
          </div>
          <div
            class="tx-kv-row px-0.5"
            :class="row.refStreetCny > 0 ? ['tx-copy-item', { 'is-copied': copiedKey === `${row.slug}:price` }] : ''"
            :title="row.refStreetCny > 0 ? `点击复制参考市价：¥${row.refStreetCny.toLocaleString('en-US')}` : undefined"
            @click.stop="row.refStreetCny > 0 && copyItemText(`¥${row.refStreetCny}`, `${row.slug}:price`, '参考市价')"
          >
            <span class="tx-kv-label min-w-[2.5em]">市价</span>
            <span class="tx-kv-val tx-mono font-bold" :style="{ color: row.refStreetCny > 0 ? 'var(--tx-success)' : 'var(--tx-text-muted)' }">
              {{ row.refStreetCny > 0 ? `¥${row.refStreetCny.toLocaleString('en-US')}` : '--' }}
              <span
                v-if="row.refStreetCny > 0 && isStreetPriceEstimated(row)"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参考市价基于容量/规格梯队估算"
              >≈估算</span>
            </span>
          </div>
          <div
            v-if="row.msrpCny > 0 && row.msrpCny !== row.refStreetCny"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:msrp` }"
            :title="`点击复制${isMsrpFxConverted(row) ? '美元汇率折算价' : '首发价'}：¥${row.msrpCny.toLocaleString('en-US')}`"
            @click.stop="copyItemText(`¥${row.msrpCny}`, `${row.slug}:msrp`, '首发价')"
          >
            <span class="tx-kv-label min-w-[2.5em]">{{ isMsrpFxConverted(row) ? '折算' : '首发' }}</span>
            <span class="tx-kv-val tx-mono text-[11px]" style="color: var(--tx-text-muted)">
              ¥{{ row.msrpCny.toLocaleString('en-US') }}
              <span
                v-if="isMsrpFxConverted(row)"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="由海外美元 MSRP 按汇率折算，非国行官方定价"
              >≈汇率</span>
            </span>
          </div>
          <div
            v-for="bm in mergedOf(row).topBenchmarks"
            :key="bm.suite"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:bm:${bm.suite}` }"
            :title="`点击复制跑分：${bm.label} ${bm.text} (${bm.source?.trim() || '来源未标注'})`"
            @click.stop="copyItemText(`${bm.label} ${bm.text}`, `${row.slug}:bm:${bm.suite}`, bm.label)"
          >
            <span class="tx-kv-label min-w-[3.4em] truncate">{{ bm.label }}</span>
            <span class="tx-kv-val tx-mono text-[11px] font-semibold" style="color: var(--tx-purple)">
              {{ bm.text }}
            </span>
          </div>
          <div v-if="row.benchmarks?.length > 2" class="pt-0.5">
            <span class="px-1.5 py-0 rounded text-[10px] tx-mono" style="background: var(--tx-purple-soft); color: var(--tx-purple)">
              共 {{ row.benchmarks.length }}项跑分
            </span>
          </div>
        </div>
      </template>

      <!-- 完整模式列 7：其余全量参数 -->
      <template #cell-extra="{ row }">
        <div class="tx-kv-stack">
          <div
            v-for="kv in mergedOf(row).extraRows"
            :key="kv.key"
            class="tx-kv-row tx-copy-item px-0.5"
            :class="{ 'is-copied': copiedKey === `${row.slug}:ext:${kv.key}` }"
            :title="`点击复制 ${kv.fullLabel}：${kv.value}`"
            @click.stop="copyItemText(kv.value, `${row.slug}:ext:${kv.key}`, kv.fullLabel)"
          >
            <span class="tx-kv-label min-w-[3.2em] max-w-[5.2em] truncate">{{ kv.label }}</span>
            <span class="tx-kv-val tx-mono" :style="{ color: kv.color }">
              {{ kv.value }}
              <span v-if="kv.isDelta" class="text-[9.5px] ml-0.5" title="相对原厂规格的改动项">Δ</span>
              <span
                v-if="kv.isEstimated"
                class="text-[9px] ml-1 px-1 rounded font-semibold"
                style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                title="该参数为结构规律估算值，装机请以实测规格核实"
              >≈估算</span>
            </span>
          </div>
          <span v-if="!mergedOf(row).extraRows.length" class="text-[11px]" style="color: var(--tx-text-muted)">
            --
          </span>
        </div>
      </template>

      <!-- 操作列：精简模式水平一排，完整模式紧凑纵排 -->
      <template #cell-actions="{ row }">
        <div :class="simpleMode ? 'flex items-center gap-1' : 'flex flex-col gap-1.5'">
          <button
            type="button"
            class="tx-btn-row"
            :class="simpleMode ? '' : 'w-full'"
            @click.stop="emit('open-detail', row)"
          >
            <Icon icon="lucide:file-search" class="w-3.5 h-3.5 shrink-0" />
            <span>详情</span>
          </button>
          <button
            type="button"
            class="tx-btn-row"
            :class="[{ 'is-active': isCompared(row.slug) }, simpleMode ? '' : 'w-full']"
            @click.stop="emit('toggle-compare', row)"
          >
            <Icon :icon="isCompared(row.slug) ? 'lucide:check' : 'lucide:git-compare-arrows'" class="w-3.5 h-3.5 shrink-0" />
            <span>{{ isCompared(row.slug) ? '已比' : '对比' }}</span>
          </button>
          <button
            v-if="isGpuCategory(row.category) || row.category === 'device'"
            type="button"
            class="tx-btn-row"
            :class="simpleMode ? '' : 'w-full'"
            title="测 AI 大模型算力"
            @click.stop="emit('send-ai', row)"
          >
            <Icon icon="lucide:sparkles" class="w-3.5 h-3.5 shrink-0" />
            <span>{{ simpleMode ? 'AI' : 'AI算力' }}</span>
          </button>
        </div>
      </template>
    </DataTable>

    <!-- 封面大图轻量预览浮层 -->
    <Teleport to="body">
      <div
        v-if="previewRow"
        class="fixed inset-0 z-[2600] flex items-center justify-center p-4 sm:p-8"
        style="background: rgba(2, 6, 23, 0.78); backdrop-filter: blur(6px);"
        @click="previewRow = null"
      >
        <div
          class="relative w-full max-w-[680px] rounded-2xl border overflow-hidden shadow-2xl"
          style="background: var(--tx-card-solid, var(--tx-card)); border-color: var(--tx-border);"
          @click.stop
        >
          <div
            class="px-4 py-3 border-b flex items-center justify-between gap-3"
            style="background: var(--tx-surface-sub); border-color: var(--tx-divider);"
          >
            <div class="min-w-0">
              <div class="font-bold text-sm truncate" style="color: var(--tx-text)">{{ previewRow.displayName }}</div>
              <div class="text-xs tx-mono flex flex-wrap items-center gap-1.5 mt-1" style="color: var(--tx-text-muted)">
                <BrandBadge :brand="previewRow.brand" size="sm" />
                <template v-if="previewRow.dieCode"><span>· {{ previewRow.dieCode }}</span></template>
                <template v-if="previewRow.architecture"><span>· {{ previewRow.architecture }}</span></template>
                <template v-if="previewRow.refStreetCny > 0"><span>· ¥{{ previewRow.refStreetCny.toLocaleString('en-US') }}</span></template>
              </div>
            </div>
            <div class="flex items-center gap-1.5 shrink-0">
              <button
                type="button"
                class="tx-btn-ghost !px-2.5 !py-1 text-xs"
                @click="openDetailFromPreview"
              >
                <Icon icon="lucide:file-search" class="w-3.5 h-3.5" />
                <span>完整规格</span>
              </button>
              <button
                type="button"
                class="w-7 h-7 rounded-lg border flex items-center justify-center cursor-pointer"
                style="background: var(--tx-input); border-color: var(--tx-border); color: var(--tx-text);"
                title="关闭 (Esc)"
                @click="previewRow = null"
              >
                <Icon icon="lucide:x" class="w-4 h-4" />
              </button>
            </div>
          </div>
          <div
            class="flex items-center justify-center p-5"
            style="background: var(--tx-media-bg); min-height: 320px; max-height: 70vh;"
          >
            <img
              :src="previewRow.imageUrl"
              :alt="previewRow.displayName"
              class="max-w-full max-h-[62vh] object-contain"
            />
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { Icon } from '@iconify/vue'
import { ElMessage } from 'element-plus'

import { hasTextSelection } from '@/shared/libs/display_preferences.js'
import BrandBadge from './BrandBadge.vue'
import DataTable from './data_table.vue'
import { buildGlanceSummary, buildMergedRowData, isGpuCategory } from '../catalog_columns.js'
import { isMsrpFxConverted, isSpecEstimated, isStreetPriceEstimated } from '../specLabels.js'

const props = defineProps({
  category: { type: String, default: '' },
  simpleMode: { type: Boolean, default: true },
  columns: { type: Array, required: true },
  visibleKeys: { type: Array, default: null },
  rows: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  sortBy: { type: String, default: 'tier_desc' },
  compareSlugs: { type: Array, default: () => [] },
  categoryLabelOf: { type: Function, required: true },
  categoryIcon: { type: Function, required: true },
  brandAccentColor: { type: Function, required: true },
})

const emit = defineEmits(['open-detail', 'toggle-compare', 'send-ai', 'change-sort'])

const tableRef = ref(null)
const failedImages = reactive({})
const copiedKey = ref('')
const previewRow = ref(null)
let copiedTimer = null

// 按可见行惰性计算并 WeakMap 缓存（切换 500 条分页时仅计算可见 ~8 行，彻底消除 500 行同步转换卡顿）
const mergedCache = new WeakMap()
const summaryCache = new WeakMap()

const mergedOf = (row) => {
  let cached = mergedCache.get(row)
  if (!cached) {
    cached = buildMergedRowData(row)
    mergedCache.set(row, cached)
  }
  return cached
}

const summaryOf = (row) => {
  let cached = summaryCache.get(row)
  if (!cached) {
    cached = buildGlanceSummary(row)
    summaryCache.set(row, cached)
  }
  return cached
}

const onThumbClick = (row) => {
  if (row?.imageUrl && !failedImages[row.slug]) {
    previewRow.value = row
  } else {
    emit('open-detail', row)
  }
}

const openDetailFromPreview = () => {
  const target = previewRow.value
  previewRow.value = null
  if (target) emit('open-detail', target)
}

const onKeydown = (e) => {
  if (e.key === 'Escape' && previewRow.value) {
    previewRow.value = null
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  clearTimeout(copiedTimer)
})

// 完整模式下：检查本页全部行是否存在扩展规格（WeakMap 缓存开销微秒级，不再漏判第 21+ 行）
const hasAnyExtraSpec = computed(() => {
  if (props.simpleMode) return false
  return props.rows.some((r) => mergedOf(r).extraRows.length > 0)
})

const effectiveVisibleKeys = computed(() => {
  const base = props.visibleKeys && props.visibleKeys.length
    ? props.visibleKeys
    : props.columns.map((c) => c.key)
  if (!props.simpleMode && !hasAnyExtraSpec.value) {
    return base.filter((k) => k !== 'extra')
  }
  return base
})

const compareSlugSet = computed(() => new Set(props.compareSlugs))
const isCompared = (slug) => compareSlugSet.value.has(slug)

const powerLabelOf = (cat) => (cat === 'psu' ? '额定功率' : cat === 'cooler' ? '解热上限' : '功耗')
const powerShortLabelOf = (cat) => (cat === 'psu' ? '额定' : cat === 'cooler' ? '解热' : '功耗')
const powerColumnLabel = computed(() => powerLabelOf(props.category))
const effectivePowerWatts = (row) => {
  if (!row || !(row.tdpWatts > 0)) return 0
  if (row.category === 'pc_case' && row.tdpWatts <= 10) return 0
  return row.tdpWatts
}
const isPowerEstimated = (row) => Boolean(row?.category === 'cooler' && isSpecEstimated(row?.specs, 'max_tdp_watts'))

const toggleHeaderSort = (primary, secondary) => {
  if (props.sortBy === primary) emit('change-sort', secondary)
  else if (props.sortBy === secondary) emit('change-sort', 'tier_desc')
  else emit('change-sort', primary)
}

const multiSortIcon = (ascKey, descKey) => {
  if (props.sortBy === ascKey) return 'lucide:chevron-up'
  if (props.sortBy === descKey) return 'lucide:chevron-down'
  return 'lucide:chevrons-up-down'
}

async function writeClipboard(text) {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch { /* fallback to execCommand */ }
  }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    ta.style.pointerEvents = 'none'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}

const copyItemText = async (rawValue, keyId, label = '') => {
  if (hasTextSelection()) return
  const text = String(rawValue ?? '').trim()
  if (!text || text === '--' || text === '-') return
  const ok = await writeClipboard(text)
  if (!ok) return
  copiedKey.value = keyId
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => {
    if (copiedKey.value === keyId) copiedKey.value = ''
  }, 950)
  const preview = text.length > 42 ? `${text.slice(0, 42)}…` : text
  ElMessage.success({
    message: label ? `已复制 ${label}：${preview}` : `已复制：${preview}`,
    duration: 1300,
    grouping: true,
  })
}

defineExpose({
  scrollToTop: () => tableRef.value?.scrollToTop(),
})
</script>

<style scoped>
.tx-merged-table :deep(.data-table tbody td) {
  vertical-align: middle;
  padding-top: 7px;
  padding-bottom: 7px;
}

.tx-thumb-box {
  box-shadow: inset 0 1px 0 var(--tx-inner-glow), 0 1px 3px rgba(0, 0, 0, 0.2);
}

.tx-thumb-box:hover {
  border-color: var(--tx-accent-border) !important;
}

.tx-copy-item {
  cursor: copy;
  border-radius: 4px;
  transition: background-color 120ms ease, color 120ms ease, box-shadow 120ms ease;
}

.tx-copy-item:hover {
  background: var(--tx-accent-soft);
  box-shadow: 0 0 0 2px var(--tx-accent-soft);
}

.tx-copy-item.is-copied {
  background: var(--tx-success-soft) !important;
  color: var(--tx-success) !important;
  box-shadow: 0 0 0 2px var(--tx-success-soft) !important;
}
</style>
