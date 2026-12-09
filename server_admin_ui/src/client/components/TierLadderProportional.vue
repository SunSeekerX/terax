<template>
  <div
    ref="rootRef"
    class="tx-card overflow-hidden select-none flex flex-col"
    :class="isWebFullscreen || isNativeFullscreen ? 'fixed inset-0 z-[2000] !m-0 !rounded-none !border-0 shadow-2xl' : 'flex-1 min-h-0'"
    :style="isWebFullscreen || isNativeFullscreen ? { background: 'var(--tx-card)' } : {}"
    data-testid="tier-proportional-ladder"
  >
    <!-- 顶栏控制区：标题 + 刻度模式 + 基准卡 + 搜索 + 展示数量 -->
    <div
      class="px-4 py-2.5 border-b space-y-2 text-xs shrink-0"
      style="background: var(--tx-surface-sub); border-color: var(--tx-divider);"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-bold flex items-center gap-1.5" style="color: var(--tx-text)">
            <Icon icon="lucide:move" class="w-4 h-4" style="color: var(--tx-accent)" />
            <span>交互式多列天梯画布</span>
          </span>
          <span class="tx-pill tx-pill-neutral hidden md:inline-flex">左键拖拽平移 · 滚轮按光标缩放 · 右下角小地图瞬移</span>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <!-- 智能压缩刻度 vs 严格线性刻度 -->
          <div
            class="flex items-center p-0.5 rounded-lg border"
            style="background: var(--tx-input); border-color: var(--tx-border);"
          >
            <button
              type="button"
              data-testid="tier-canvas-scale-smart"
              class="px-2 py-0.5 rounded-md border-0 text-[11px] font-semibold cursor-pointer transition"
              :style="scaleMode === 'smart' ? activeToggleStyle : idleToggleStyle"
              title="智能分段压缩高分断层，首屏即可同时看清数据中心卡皇与消费级阵营"
              @click="setScaleMode('smart')"
            >
              智能刻度
            </button>
            <button
              type="button"
              data-testid="tier-canvas-scale-linear"
              class="px-2 py-0.5 rounded-md border-0 text-[11px] font-semibold cursor-pointer transition"
              :style="scaleMode === 'linear' ? activeToggleStyle : idleToggleStyle"
              title="严格按真实分值线性映射纵坐标"
              @click="setScaleMode('linear')"
            >
              线性刻度
            </button>
          </div>

          <span class="text-[11.5px]" style="color: var(--tx-text-muted)">
            100% 基准：
            <strong class="tx-mono" style="color: var(--tx-warning)">
              {{ baselineEntry ? `${baselineEntry.item.displayName} (${baselineEntry.metricValue})` : '-' }}
            </strong>
          </span>
          <button
            v-if="baselineSlug && rankList[0] && baselineSlug !== rankList[0].item.slug"
            type="button"
            class="px-2 py-0.5 rounded-md border text-[11px] cursor-pointer"
            style="background: var(--tx-card); border-color: var(--tx-border); color: var(--tx-text-secondary);"
            @click="baselineSlug = ''"
          >
            重置为 #1
          </button>
        </div>
      </div>

      <!-- 第二行：搜索定位 + 范围切换 + 一键导出/全屏 -->
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div
          class="flex items-center gap-1.5 flex-1 min-w-[220px] max-w-[400px] px-2.5 py-1 rounded-lg border transition-colors"
          style="background: var(--tx-input); border-color: var(--tx-border);"
        >
          <Icon icon="lucide:search" class="w-3.5 h-3.5 shrink-0" style="color: var(--tx-text-muted)" />
          <input
            v-model="filterKeyword"
            type="text"
            data-testid="tier-proportional-search"
            placeholder="搜索天梯型号并自动聚焦，如 5090 / 4070 / 9070 / 9800X3D..."
            class="w-full bg-transparent border-0 outline-none text-xs select-text"
            style="color: var(--tx-text);"
          />
          <button
            v-if="filterKeyword"
            type="button"
            class="border-0 bg-transparent p-0 cursor-pointer flex items-center"
            style="color: var(--tx-text-muted)"
            title="清空筛选"
            @click="filterKeyword = ''"
          >
            <Icon icon="lucide:x" class="w-3.5 h-3.5" />
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <div
            v-if="scoredRankList.length > 80"
            class="tx-seg-track !p-[2px]"
            data-testid="tier-proportional-limit-toggle"
          >
            <button
              type="button"
              data-testid="tier-proportional-top80"
              class="tx-seg-item !py-[2px] !px-2 !text-[11px]"
              :class="{ 'is-active': limitCount === 80 && !normalizedKeyword }"
              @click="limitCount = 80; filterKeyword = ''"
            >
              主流 Top 80
            </button>
            <button
              v-if="scoredRankList.length > 200"
              type="button"
              data-testid="tier-proportional-top200"
              class="tx-seg-item !py-[2px] !px-2 !text-[11px]"
              :class="{ 'is-active': limitCount === 200 && !normalizedKeyword }"
              @click="limitCount = 200; filterKeyword = ''"
            >
              Top 200
            </button>
            <button
              type="button"
              data-testid="tier-proportional-all"
              class="tx-seg-item !py-[2px] !px-2 !text-[11px]"
              :class="{ 'is-active': limitCount === 0 && !normalizedKeyword }"
              @click="limitCount = 0; filterKeyword = ''"
            >
              全部 ({{ scoredRankList.length }})
            </button>
          </div>

          <button
            type="button"
            data-testid="tier-canvas-export-png"
            class="px-2.5 py-1 rounded-lg border text-[11px] font-semibold cursor-pointer flex items-center gap-1 transition"
            style="background: var(--tx-card); border-color: var(--tx-border); color: var(--tx-text-secondary);"
            :disabled="exportingPng"
            @click="exportHDPoster"
          >
            <Icon icon="lucide:download" class="w-3.5 h-3.5" style="color: var(--tx-cyan)" />
            <span>{{ exportingPng ? '渲染中...' : '导出高清长图' }}</span>
          </button>

          <button
            type="button"
            data-testid="tier-canvas-web-fullscreen"
            class="px-2.5 py-1 rounded-lg border text-[11px] font-semibold cursor-pointer flex items-center gap-1 transition"
            :style="isWebFullscreen ? activeToggleStyle : { background: 'var(--tx-card)', borderColor: 'var(--tx-border)', color: 'var(--tx-text-secondary)' }"
            :title="isWebFullscreen ? '退出网页全屏 (Esc)' : '铺满当前浏览器窗口（网页全屏）'"
            @click="toggleWebFullscreen"
          >
            <Icon :icon="isWebFullscreen ? 'lucide:minimize-2' : 'lucide:expand'" class="w-3.5 h-3.5" />
            <span>{{ isWebFullscreen ? '退出网页全屏' : '网页全屏' }}</span>
          </button>

          <button
            type="button"
            data-testid="tier-canvas-fullscreen"
            class="px-2.5 py-1 rounded-lg border text-[11px] font-semibold cursor-pointer flex items-center gap-1 transition"
            :style="isNativeFullscreen ? activeToggleStyle : { background: 'var(--tx-card)', borderColor: 'var(--tx-border)', color: 'var(--tx-text-secondary)' }"
            :title="isNativeFullscreen ? '退出系统全屏 (Esc)' : '进入浏览器真全屏铺满整个显示器'"
            @click="toggleNativeFullscreen"
          >
            <Icon :icon="isNativeFullscreen ? 'lucide:shrink' : 'lucide:maximize-2'" class="w-3.5 h-3.5" />
            <span>{{ isNativeFullscreen ? '退出全屏' : '全屏' }}</span>
          </button>

          <span class="tx-pill tx-pill-accent tx-mono" data-testid="tier-proportional-count">
            {{ normalizedKeyword ? `匹配 ${displayRankList.length} / ${scoredRankList.length}` : `${displayRankList.length} / ${scoredRankList.length} 款` }}
          </span>
        </div>
      </div>
    </div>

    <!-- ==================== 无限交互画布主视口（100% 占满剩余高度 + 2D 视口虚拟化 + GPU Transform） ==================== -->
    <div
      v-if="activeColumns.length && positionedNodes.length"
      ref="viewportRef"
      data-testid="tier-canvas-viewport"
      class="tx-ladder-viewport relative flex-1 min-h-0 overflow-hidden touch-none flex flex-col"
      :class="isPanning ? 'cursor-grabbing' : 'cursor-grab'"
      @pointerdown="onViewportPointerDown"
      @pointermove="onViewportPointerMove"
      @pointerup="onViewportPointerUp"
      @pointercancel="onViewportPointerUp"
      @wheel.prevent="onViewportWheel"
      @dblclick="onViewportDblClick"
    >
      <!-- 顶部吸顶列头（独立占位 48px，世界区紧贴其下，任意缩放绝不裁切首卡） -->
      <div
        class="relative z-40 shrink-0 border-b pointer-events-none overflow-hidden"
        style="background: var(--tx-surface-sub); border-color: var(--tx-divider); height: 48px;"
      >
        <div
          class="flex items-stretch h-full will-change-transform"
          :style="{
            width: `${Math.round(worldWidth * zoom)}px`,
            transform: `translate3d(${Math.round(panX)}px, 0, 0)`,
          }"
        >
          <div
            class="shrink-0 px-1.5 text-[11px] font-bold tx-mono text-center border-r flex flex-col items-center justify-center overflow-hidden"
            :style="{ width: `${Math.round(RULER_WIDTH * zoom)}px`, borderColor: 'var(--tx-divider)', color: 'var(--tx-text-muted)' }"
          >
            <span class="truncate">性能标尺</span>
            <span v-if="zoom >= 0.72" class="text-[9.5px] opacity-75 truncate">{{ scaleMode === 'smart' ? '智能压缩' : '线性比例' }}</span>
          </div>
          <div
            v-for="col in activeColumns"
            :key="`hdr_${col.key}`"
            class="shrink-0 px-2.5 flex items-center justify-between gap-1.5 border-r last:border-r-0 overflow-hidden"
            :style="{ width: `${Math.round(effectiveColWidth * zoom)}px`, borderColor: 'var(--tx-divider)' }"
          >
            <div class="flex items-center gap-1.5 min-w-0">
              <span class="w-2.5 h-2.5 rounded-sm shrink-0 shadow-sm" :style="{ background: col.color }" />
              <div class="min-w-0">
                <div class="font-bold text-[12px] truncate" style="color: var(--tx-text)">{{ col.label }}</div>
                <div v-if="col.sub && zoom >= 0.78" class="text-[10px] truncate" style="color: var(--tx-text-muted)">{{ col.sub }}</div>
              </div>
            </div>
            <span
              v-if="zoom >= 0.62"
              class="px-1.5 py-0.5 rounded-full text-[10px] font-bold tx-mono shrink-0"
              :style="{ background: `${col.color}22`, color: col.color }"
            >
              {{ col.visibleCount }}款
            </span>
          </div>
        </div>
      </div>

      <!-- GPU 合成世界舞台（纯 translate3d + scale，彻底杜绝 CSS zoom 全树同步重排） -->
      <div class="relative flex-1 min-h-0 overflow-hidden">
        <div
          class="absolute top-0 left-0 origin-top-left will-change-transform"
          :style="{
            width: `${worldWidth}px`,
            height: `${worldHeight}px`,
            transform: `translate3d(${panX}px, ${panY}px, 0) scale(${zoom})`,
          }"
        >
          <!-- 梯队背景分带与水平刻度辅助虚线 -->
          <div class="absolute inset-0 pointer-events-none z-0">
            <div
              v-for="(band, bi) in tierBands"
              :key="`band_${bi}`"
              class="absolute left-0 right-0"
              :style="{
                top: `${band.top}px`,
                height: `${band.height}px`,
                background: band.bg,
              }"
            />
            <div
              v-for="(tick, ti) in rulerTicks"
              :key="`grid_${ti}_${tick.label}`"
              class="absolute left-0 right-0 border-t border-dashed"
              :style="{ top: `${tick.y}px`, borderColor: 'var(--tx-divider)', opacity: 0.72 }"
            />
          </div>

          <!-- 列 0：左侧垂直性能标尺轴 -->
          <div
            class="absolute top-0 bottom-0 left-0 border-r z-10"
            :style="{
              width: `${RULER_WIDTH}px`,
              borderColor: 'var(--tx-divider)',
              background: 'color-mix(in srgb, var(--tx-surface-sub) 78%, transparent)',
            }"
          >
            <div
              class="absolute top-6 bottom-6 right-3 w-1 rounded-full"
              style="background: linear-gradient(180deg, #F59E0B 0%, #A855F7 32%, #06B6D4 66%, #10B981 100%);"
            />
            <div
              v-for="(tick, ti) in rulerTicks"
              :key="`tick_${ti}_${tick.label}`"
              class="absolute left-1 right-4 -translate-y-1/2 flex items-center justify-end gap-1.5 text-right"
              :style="{ top: `${tick.y}px` }"
            >
              <div>
                <div class="text-[11px] font-bold tx-mono leading-none" :style="{ color: tick.tierColor }">{{ tick.label }}</div>
                <div v-if="tick.tierCode" class="text-[9.5px] font-bold tx-mono mt-0.5" :style="{ color: tick.tierColor }">
                  {{ tick.tierCode }}
                </div>
              </div>
              <span class="w-2 h-2 rounded-full shrink-0" :style="{ background: tick.tierColor }" />
            </div>
          </div>

          <!-- 列 1..N：每个阵营/平台列（自适应满宽 + 视口虚拟化） -->
          <div
            v-for="(col, colIdx) in activeColumns"
            :key="col.key"
            class="absolute top-0 bottom-0 border-r last:border-r-0 z-10"
            :style="{
              left: `${RULER_WIDTH + colIdx * effectiveColWidth}px`,
              width: `${effectiveColWidth}px`,
              borderColor: 'var(--tx-divider)',
            }"
          >
            <!-- 列内垂直导轨 -->
            <div class="absolute top-4 bottom-4 left-4 w-0.5 opacity-20" :style="{ background: col.color }" />

            <div
              v-for="node in visibleNodesByColumn[col.key] || []"
              :key="node.slug"
              class="tx-ladder-node absolute left-2.5 right-2.5 -translate-y-1/2"
              :style="{ top: `${node.y}px`, '--card-accent': col.color }"
            >
              <div
                class="tx-ladder-card rounded-xl border px-2.5 py-1.5 cursor-pointer flex items-center gap-2"
                :class="{ 'is-baseline': baselineSlugResolved === node.slug }"
                :style="{ borderLeftWidth: '4px', borderLeftColor: col.color }"
                @click="onNodeClick(node.entry.item)"
              >
                <!-- 缩略图 / 品牌芯片徽章 -->
                <div
                  class="w-[52px] h-[38px] rounded-md overflow-hidden shrink-0 border flex items-center justify-center"
                  style="background: var(--tx-media-bg); border-color: var(--tx-divider);"
                >
                  <img
                    v-if="node.imageUrl"
                    :src="node.imageUrl"
                    :alt="node.displayName"
                    loading="lazy"
                    decoding="async"
                    draggable="false"
                    class="w-full h-full object-contain p-0.5 pointer-events-none"
                  />
                  <Icon v-else icon="lucide:cpu" class="w-4 h-4" :style="{ color: col.color }" />
                </div>

                <!-- 名称 + 预计算语义指标胶囊 -->
                <div class="flex-1 min-w-0">
                  <div class="flex items-center gap-1">
                    <span class="font-bold text-[11.5px] truncate" style="color: var(--tx-text)">
                      {{ node.displayName }}
                    </span>
                    <span v-if="node.isModded" class="tx-pill tx-pill-purple !px-1 !py-0 !text-[9px] shrink-0">魔改</span>
                  </div>
                  <div class="flex items-center gap-1 mt-0.5 tx-mono text-[9.5px] overflow-hidden whitespace-nowrap">
                    <span
                      v-for="(chip, ci) in node.chips"
                      :key="ci"
                      class="px-1 py-0 rounded shrink-0"
                      :style="chipStyle(chip.tone)"
                    >
                      {{ chip.text }}
                    </span>
                    <span
                      v-if="node.priceText"
                      class="px-1 py-0 rounded font-semibold shrink-0"
                      style="background: var(--tx-success-soft); color: var(--tx-success);"
                    >
                      {{ node.priceText }}
                    </span>
                  </div>
                </div>

                <!-- 评分 + 相对百分比 + 定标/对比 -->
                <div class="text-right shrink-0 flex flex-col items-end gap-0.5 tx-tabular">
                  <div class="text-[12.5px] font-extrabold tx-mono leading-none" :style="{ color: col.color }">
                    {{ node.metricValue }}
                  </div>
                  <div class="text-[9.5px] font-bold tx-mono leading-none" :style="relativeDeltaStyle(node.metricValue)">
                    {{ relativePctText(node.metricValue) }}
                  </div>
                  <div class="flex items-center gap-1 mt-0.5">
                    <button
                      type="button"
                      class="px-1.5 py-0 rounded text-[9px] border cursor-pointer"
                      :style="baselineSlugResolved === node.slug ? baselineActiveStyle : miniBtnStyle"
                      title="设为 100% 对比基准"
                      @pointerdown.stop
                      @click.stop="baselineSlug = node.slug"
                    >
                      {{ baselineSlugResolved === node.slug ? '基准' : '定标' }}
                    </button>
                    <button
                      type="button"
                      class="px-1.5 py-0 rounded text-[9px] border cursor-pointer"
                      :style="compareSlugSet.has(node.slug) ? compareActiveStyle : miniBtnStyle"
                      @pointerdown.stop
                      @click.stop="$emit('toggle-compare', node.entry.item)"
                    >
                      {{ compareSlugSet.has(node.slug) ? '已选' : '+比' }}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 左下角悬浮画布缩放/复位控制条 HUD -->
      <div
        class="absolute bottom-3 left-3 z-50 flex items-center gap-1 px-2 py-1.5 rounded-xl border shadow-lg text-[11px]"
        style="background: var(--tx-card-solid, var(--tx-card)); border-color: var(--tx-border);"
        @pointerdown.stop
        @wheel.stop
      >
        <button
          type="button"
          class="w-6 h-6 rounded-md border-0 cursor-pointer flex items-center justify-center transition hover:opacity-80"
          style="background: var(--tx-surface-sub); color: var(--tx-text);"
          title="缩小"
          @click="zoomBy(1 / 1.2)"
        >
          <Icon icon="lucide:minus" class="w-3.5 h-3.5" />
        </button>
        <span class="px-1.5 tx-mono font-bold tx-tabular min-w-[44px] text-center" style="color: var(--tx-accent)">
          {{ Math.round(zoom * 100) }}%
        </span>
        <button
          type="button"
          class="w-6 h-6 rounded-md border-0 cursor-pointer flex items-center justify-center transition hover:opacity-80"
          style="background: var(--tx-surface-sub); color: var(--tx-text);"
          title="放大"
          @click="zoomBy(1.2)"
        >
          <Icon icon="lucide:plus" class="w-3.5 h-3.5" />
        </button>
        <span class="w-px h-4 mx-0.5" style="background: var(--tx-divider);" />
        <button
          type="button"
          data-testid="tier-canvas-zoom-fit"
          class="px-2 py-1 rounded-md border-0 cursor-pointer font-semibold transition"
          style="background: var(--tx-surface-sub); color: var(--tx-text-secondary);"
          title="缩放适应全部梯队一览"
          @click="fitAllInViewport"
        >
          鸟瞰全览
        </button>
        <button
          type="button"
          data-testid="tier-canvas-zoom-reset"
          class="px-2 py-1 rounded-md border-0 cursor-pointer font-semibold transition"
          style="background: var(--tx-accent-soft); color: var(--tx-accent);"
          title="回到顶部清晰阅读比例"
          @click="fitWidthTop"
        >
          顶栏复位
        </button>
      </div>

      <!-- 右下角 Canvas 驱动小地图 Minimap（0.2ms 绘制全部节点，单层 DOM 视口框丝滑跟随） -->
      <div
        ref="minimapRef"
        data-testid="tier-canvas-minimap"
        class="hidden sm:flex flex-col absolute bottom-3 right-3 z-50 rounded-xl border shadow-xl overflow-hidden cursor-crosshair"
        style="width: 152px; height: 210px; background: var(--tx-card-solid, var(--tx-card)); border-color: var(--tx-border);"
        @pointerdown.stop="onMinimapPointerDown"
        @pointermove.stop="onMinimapPointerMove"
        @pointerup.stop="onMinimapPointerUp"
        @pointercancel.stop="onMinimapPointerUp"
        @wheel.stop
      >
        <div
          class="px-2 py-1 border-b flex items-center justify-between text-[10px] font-semibold shrink-0"
          style="background: var(--tx-surface-sub); border-color: var(--tx-divider); color: var(--tx-text-muted);"
        >
          <span>画布导航</span>
          <span class="tx-mono">{{ activeColumns.length }}列·{{ positionedNodes.length }}卡</span>
        </div>
        <div ref="minimapPlotRef" class="relative flex-1 min-h-0 m-1.5 overflow-hidden rounded">
          <canvas ref="minimapCanvasRef" class="w-full h-full block" />
          <div
            class="absolute pointer-events-none rounded-[2px]"
            :style="minimapViewportStyle"
          />
        </div>
      </div>
    </div>

    <div v-else class="p-10 text-center text-sm space-y-2" style="color: var(--tx-text-muted)">
      <div v-if="normalizedKeyword">未在当前天梯画布中找到匹配「{{ filterKeyword.trim() }}」的型号。</div>
      <div v-else>当前品类暂无可排序数据。</div>
      <button
        v-if="normalizedKeyword"
        type="button"
        class="tx-btn-ghost !py-1 text-xs"
        @click="filterKeyword = ''"
      >
        清空筛选
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { buildBriefSpecChips } from '../specLabels.js'

const props = defineProps({
  rankList: { type: Array, default: () => [] },
  columns: { type: Array, default: () => [] },
  resolveColumn: { type: Function, required: true },
  compareSlugs: { type: Array, default: () => [] },
})

const emit = defineEmits(['select-item', 'toggle-compare'])

const RULER_WIDTH = 92
const MIN_COL_WIDTH = 296
const HEADER_HEIGHT = 48
const PAD_TOP = 36
const PAD_BOTTOM = 52
const CARD_STEP = 68
const BAND_PAD = 12
const MIN_ZOOM = 0.25
const MAX_ZOOM = 1.85
const OVERSCAN_WORLD_Y = 360

const rootRef = ref(null)
const viewportRef = ref(null)
const minimapRef = ref(null)
const minimapPlotRef = ref(null)
const minimapCanvasRef = ref(null)
const vpWidth = ref(1160)
const vpHeight = ref(680)

const baselineSlug = ref('')
const filterKeyword = ref('')
const limitCount = ref(80)
const scaleMode = ref('smart')
const isWebFullscreen = ref(false)
const isNativeFullscreen = ref(false)
const exportingPng = ref(false)

// 画布相机状态 + RAF 合帧调度（防止高频 pointermove/wheel 阻塞主线程）
const zoom = ref(1)
const panX = ref(0)
const panY = ref(0)
const isPanning = ref(false)
let pendingCamera = null
let cameraRafId = 0

function scheduleCamera(nx, ny, nz = zoom.value) {
  pendingCamera = { x: nx, y: ny, z: nz }
  if (cameraRafId) return
  cameraRafId = requestAnimationFrame(() => {
    cameraRafId = 0
    if (!pendingCamera) return
    const { x, y, z } = pendingCamera
    pendingCamera = null
    if (zoom.value !== z) zoom.value = z
    if (panX.value !== x) panX.value = x
    if (panY.value !== y) panY.value = y
  })
}

function setCameraImmediate(nx, ny, nz = zoom.value) {
  pendingCamera = null
  if (cameraRafId) {
    cancelAnimationFrame(cameraRafId)
    cameraRafId = 0
  }
  zoom.value = nz
  panX.value = nx
  panY.value = ny
}

let dragPointerId = null
let dragStartX = 0
let dragStartY = 0
let dragOriginPanX = 0
let dragOriginPanY = 0
let dragMoved = false
let pointerDownActive = false
let minimapDragging = false

let lastCategory = ''
watch(
  () => props.rankList,
  (list) => {
    if (!list.length) return
    if (!baselineSlug.value || !list.some((r) => r.item.slug === baselineSlug.value)) {
      baselineSlug.value = list[0].item.slug
    }
    const cat = list[0]?.item?.category || ''
    if (cat !== lastCategory) {
      lastCategory = cat
      filterKeyword.value = ''
      limitCount.value = 80
      nextTick(() => fitWidthTop())
    }
  },
  { immediate: true },
)

const normalizedKeyword = computed(() => filterKeyword.value.trim().toLowerCase())

// 自动剔除 0 分未标定历史杂项（若全类均为 0 分则保留全部），杜绝底部数万像素空白断层
const scoredRankList = computed(() => {
  const scored = props.rankList.filter((r) => (Number(r.metricValue) || 0) > 0)
  return scored.length > 0 ? scored : props.rankList
})

const matchedRankList = computed(() => {
  const kw = normalizedKeyword.value
  if (!kw) return scoredRankList.value
  const tokens = kw.split(/\s+/).filter(Boolean)
  return props.rankList.filter((r) => {
    const it = r.item || {}
    const hay = [
      it.displayName,
      it.modelName,
      it.variantName,
      it.brand,
      it.series,
      it.architecture,
      it.dieCode,
      it.slug,
      ...(it.tags || []),
    ]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
    return tokens.every((t) => hay.includes(t))
  })
})

const displayRankList = computed(() => {
  if (normalizedKeyword.value || !limitCount.value) return matchedRankList.value
  return matchedRankList.value.slice(0, limitCount.value)
})

const compareSlugSet = computed(() => new Set(props.compareSlugs))
const baselineEntry = computed(() => props.rankList.find((r) => r.item.slug === baselineSlug.value) || props.rankList[0] || null)
const baselineSlugResolved = computed(() => baselineEntry.value?.item?.slug || '')
const baselineMetricValue = computed(() => Number(baselineEntry.value?.metricValue) || 1)

// 单次分组：把 displayRankList 按列归桶，彻底消除多列循环重复正则匹配
const groupedByColumn = computed(() => {
  const buckets = new Map()
  for (const row of displayRankList.value) {
    const meta = props.resolveColumn(row.item)
    let arr = buckets.get(meta.key)
    if (!arr) {
      arr = []
      buckets.set(meta.key, arr)
    }
    arr.push(row)
  }
  const activeCols = props.columns
    .map((c) => ({ ...c, visibleCount: buckets.get(c.key)?.length || 0 }))
    .filter((c) => c.visibleCount > 0)
  return { buckets, activeCols }
})

const activeColumns = computed(() => groupedByColumn.value.activeCols)

const scoreRange = computed(() => {
  const list = displayRankList.value
  if (!list.length) return { max: 100, min: 0, span: 100, sortedDesc: [100] }
  const n = list.length
  const vals = new Array(n)
  let maxVal = -Infinity
  let minVal = Infinity
  for (let i = 0; i < n; i++) {
    const v = Number(list[i].metricValue) || 0
    vals[i] = v
    if (v > maxVal) maxVal = v
    if (v < minVal) minVal = v
  }
  if (maxVal < 1) maxVal = 1
  if (minVal > maxVal) minVal = maxVal
  if (maxVal === minVal) minVal = Math.max(0, Math.floor(maxVal * 0.8))
  vals.sort((a, b) => b - a)
  return { max: maxVal, min: minVal, span: Math.max(maxVal - minVal, 1), sortedDesc: vals }
})

// O(log N) 二分查找计算严格单调分位，彻底消除 O(N^2) 线性扫描
function scoreToNormalizedRatio(val, range = scoreRange.value) {
  const { max, span, sortedDesc } = range
  const linearRatio = Math.min(1, Math.max(0, (max - val) / span))
  if (scaleMode.value === 'linear' || sortedDesc.length <= 2) {
    return linearRatio
  }
  const n = sortedDesc.length
  let lo = 0
  let hi = n
  while (lo < hi) {
    const mid = (lo + hi) >>> 1
    if (sortedDesc[mid] > val) lo = mid + 1
    else hi = mid
  }
  const idx = lo
  let qRatio
  if (idx === 0) {
    qRatio = 0
  } else if (idx >= n) {
    qRatio = 1
  } else {
    const prev = sortedDesc[idx - 1]
    const curr = sortedDesc[idx]
    const frac = prev === curr ? 0 : (prev - val) / (prev - curr)
    qRatio = (idx - 1 + frac) / Math.max(n - 1, 1)
  }
  return Math.min(1, Math.max(0, qRatio * 0.88 + linearRatio * 0.12))
}

// 自适应满宽列宽：2~5 列自动撑满画布宽度，绝不在右侧留大片死黑空白
const effectiveColWidth = computed(() => {
  const cols = Math.max(activeColumns.value.length, 1)
  const avail = Math.max(vpWidth.value - RULER_WIDTH - 2, MIN_COL_WIDTH * cols)
  return Math.max(MIN_COL_WIDTH, Math.floor(avail / cols))
})

const worldWidth = computed(() => RULER_WIDTH + Math.max(activeColumns.value.length, 1) * effectiveColWidth.value)

function makeNodePayload(entry, colIdx, color, y) {
  const it = entry.item
  return {
    slug: it.slug,
    displayName: it.displayName,
    imageUrl: it.imageUrl || '',
    isModded: Boolean(it.isModded),
    metricValue: entry.metricValue,
    chips: buildBriefSpecChips(it).slice(0, 2),
    priceText: it.refStreetCny > 0 ? `¥${it.refStreetCny.toLocaleString()}` : '',
    entry,
    colIdx,
    color,
    y,
  }
}

// 紧凑分带对齐排版（智能模式零空带 + 跨列同分同梯队对齐；线性模式按真实比例映射）
const positionedResult = computed(() => {
  const range = scoreRange.value
  const { buckets, activeCols } = groupedByColumn.value
  const byCol = {}
  const allNodes = []
  const ticks = []
  for (const col of activeCols) byCol[col.key] = []

  if (!activeCols.length || !displayRankList.value.length) {
    return { byCol, allNodes, ticks, height: 520 }
  }

  // 模式 A：智能紧凑梯队分带（仅给有硬件存在的分数带分配高度，彻底消除中间大块空白断层）
  if (scaleMode.value === 'smart') {
    const colKeyOf = new Map()
    for (const col of activeCols) {
      for (const row of buckets.get(col.key) || []) colKeyOf.set(row.item.slug, col.key)
    }
    const sortedAll = displayRankList.value
      .slice()
      .sort((a, b) => (Number(b.metricValue) || 0) - (Number(a.metricValue) || 0))

    // 将分数按约 14% 相对阶跃或同列最多 4 张卡拆成紧密实心梯队带（绝不产生空带）
    const bands = []
    let curBand = null
    for (const row of sortedAll) {
      const val = Number(row.metricValue) || 0
      const colKey = colKeyOf.get(row.item.slug) || activeCols[0].key
      const needNewBand =
        !curBand ||
        (curBand.topVal > 0 && (curBand.topVal - val) / curBand.topVal > 0.145) ||
        (curBand.colCounts.get(colKey) || 0) >= 4
      if (needNewBand) {
        curBand = { topVal: val, minVal: val, byCol: new Map(), colCounts: new Map() }
        bands.push(curBand)
      }
      curBand.minVal = val
      let arr = curBand.byCol.get(colKey)
      if (!arr) {
        arr = []
        curBand.byCol.set(colKey, arr)
      }
      arr.push(row)
      curBand.colCounts.set(colKey, arr.length)
    }

    let cursorY = PAD_TOP
    const totalBands = bands.length
    for (let bi = 0; bi < totalBands; bi++) {
      const band = bands[bi]
      let maxRows = 1
      for (const cnt of band.colCounts.values()) {
        if (cnt > maxRows) maxRows = cnt
      }
      const bandH = maxRows * CARD_STEP + BAND_PAD

      for (let colIdx = 0; colIdx < activeCols.length; colIdx++) {
        const col = activeCols[colIdx]
        const rows = band.byCol.get(col.key) || []
        if (!rows.length) continue
        // 同带内卡片居中均匀排布，保证跨列同级水平对齐且视觉饱满紧凑
        const blockH = rows.length * CARD_STEP
        const startY = cursorY + (bandH - blockH) / 2 + CARD_STEP / 2
        for (let i = 0; i < rows.length; i++) {
          const node = makeNodePayload(rows[i], colIdx, col.color, Math.round(startY + i * CARD_STEP))
          byCol[col.key].push(node)
          allNodes.push(node)
        }
      }

      const tickY = Math.round(cursorY + bandH / 2)
      const pctTop = totalBands <= 1 ? 1 : 1 - bi / (totalBands - 1)
      const tierColor = pctTop >= 0.72 ? '#F59E0B' : pctTop >= 0.44 ? '#A855F7' : pctTop >= 0.2 ? '#06B6D4' : '#10B981'
      const tierCode =
        bi === 0 ? 'T0 旗舰' :
        bi === Math.floor(totalBands * 0.34) ? 'T1 次旗舰' :
        bi === Math.floor(totalBands * 0.66) ? 'T2 主流' :
        bi === totalBands - 1 ? 'T3 入门' : ''
      const prevTick = ticks[ticks.length - 1]
      if (!prevTick || tickY - prevTick.y >= 56 || bi === totalBands - 1) {
        ticks.push({
          y: tickY,
          val: band.topVal,
          label: Number.isInteger(band.topVal) ? String(band.topVal) : (range.span < 6 ? band.topVal.toFixed(1) : band.topVal.toFixed(0)),
          tierColor,
          tierCode,
        })
      }
      cursorY += bandH
    }

    return { byCol, allNodes, ticks, height: Math.round(Math.max(vpHeight.value, cursorY + PAD_BOTTOM)) }
  }

  // 模式 B：严格线性比例刻度
  let maxColCount = 1
  for (const c of activeCols) {
    if (c.visibleCount > maxColCount) maxColCount = c.visibleCount
  }
  const usableH = Math.max(normalizedKeyword.value ? 340 : 620, maxColCount * CARD_STEP + 60)
  let maxUsedY = PAD_TOP + usableH

  for (let colIdx = 0; colIdx < activeCols.length; colIdx++) {
    const col = activeCols[colIdx]
    const colRows = (buckets.get(col.key) || [])
      .slice()
      .sort((a, b) => (Number(b.metricValue) || 0) - (Number(a.metricValue) || 0))
    const nodes = new Array(colRows.length)
    for (let i = 0; i < colRows.length; i++) {
      const entry = colRows[i]
      const val = Number(entry.metricValue) || 0
      const ratio = scoreToNormalizedRatio(val, range)
      let y = PAD_TOP + ratio * usableH
      if (i > 0 && y - nodes[i - 1].y < CARD_STEP) {
        y = nodes[i - 1].y + CARD_STEP
      }
      nodes[i] = makeNodePayload(entry, colIdx, col.color, Math.round(y))
    }
    if (nodes.length) {
      maxUsedY = Math.max(maxUsedY, nodes[nodes.length - 1].y + PAD_BOTTOM)
    }
    byCol[col.key] = nodes
    for (let i = 0; i < nodes.length; i++) allNodes.push(nodes[i])
  }

  for (let i = 0; i <= 6; i++) {
    const t = i / 6
    const val = range.max - (range.max - range.min) * t
    const y = Math.round(PAD_TOP + t * usableH)
    const pctTop = 1 - t
    const tierColor = pctTop >= 0.72 ? '#F59E0B' : pctTop >= 0.45 ? '#A855F7' : pctTop >= 0.2 ? '#06B6D4' : '#10B981'
    const tierCode = i === 0 ? 'T0 旗舰' : i === 2 ? 'T1 次旗舰' : i === 4 ? 'T2 主流' : i === 6 ? 'T3 入门' : ''
    ticks.push({
      y,
      val,
      label: Number.isInteger(val) ? String(val) : (range.span < 6 ? val.toFixed(1) : val.toFixed(0)),
      tierColor,
      tierCode,
    })
  }

  return { byCol, allNodes, ticks, height: Math.round(maxUsedY) }
})

const nodesByColumn = computed(() => positionedResult.value.byCol)
const positionedNodes = computed(() => positionedResult.value.allNodes)
const rulerTicks = computed(() => positionedResult.value.ticks)
const worldHeight = computed(() => positionedResult.value.height)

// 二分查找单列可见 Y 窗口（单屏仅挂载 ~15-60 张卡片，无论总数据 100 还是 10,000 款都锁定 60 FPS）
function sliceVisibleNodes(nodes, minY, maxY) {
  const n = nodes.length
  if (!n) return nodes
  let lo = 0
  let hi = n
  while (lo < hi) {
    const mid = (lo + hi) >>> 1
    if (nodes[mid].y < minY) lo = mid + 1
    else hi = mid
  }
  const start = lo
  lo = start
  hi = n
  while (lo < hi) {
    const mid = (lo + hi) >>> 1
    if (nodes[mid].y <= maxY) lo = mid + 1
    else hi = mid
  }
  return nodes.slice(start, lo)
}

const visibleNodesByColumn = computed(() => {
  const z = Math.max(zoom.value, MIN_ZOOM)
  const minY = -panY.value / z - OVERSCAN_WORLD_Y
  const maxY = (-panY.value + vpHeight.value) / z + OVERSCAN_WORLD_Y
  const byCol = nodesByColumn.value
  const out = {}
  for (const col of activeColumns.value) {
    out[col.key] = sliceVisibleNodes(byCol[col.key] || [], minY, maxY)
  }
  return out
})

const tierBands = computed(() => {
  const usableH = worldHeight.value - PAD_TOP
  if (usableH <= 0) return []
  return [
    { top: PAD_TOP - 30, height: usableH * 0.26 + 30, bg: 'rgba(245, 158, 11, 0.035)' },
    { top: PAD_TOP + usableH * 0.26, height: usableH * 0.26, bg: 'rgba(168, 85, 247, 0.03)' },
    { top: PAD_TOP + usableH * 0.52, height: usableH * 0.26, bg: 'rgba(6, 182, 212, 0.028)' },
    { top: PAD_TOP + usableH * 0.78, height: usableH * 0.22 + PAD_BOTTOM, bg: 'rgba(16, 185, 129, 0.025)' },
  ]
})

// 轻量 Canvas 一次性绘制小地图（替代 1000 个 SVG DOM <rect>）
function drawMinimapCanvas() {
  const canvas = minimapCanvasRef.value
  const plot = minimapPlotRef.value
  if (!canvas || !plot) return
  const cw = Math.max(120, Math.round(plot.clientWidth || 140))
  const ch = Math.max(120, Math.round(plot.clientHeight || 170))
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  canvas.width = Math.round(cw * dpr)
  canvas.height = Math.round(ch * dpr)
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, cw, ch)

  const ww = Math.max(worldWidth.value, 1)
  const wh = Math.max(worldHeight.value, 1)
  const sx = cw / ww
  const sy = ch / wh

  // 左侧标尺带
  ctx.fillStyle = 'rgba(148, 163, 184, 0.14)'
  ctx.fillRect(0, 0, RULER_WIDTH * sx, ch)

  // 列分隔线
  const colW = effectiveColWidth.value
  ctx.strokeStyle = 'rgba(148, 163, 184, 0.22)'
  ctx.lineWidth = 1
  for (let ci = 0; ci < activeColumns.value.length; ci++) {
    const x = Math.round((RULER_WIDTH + ci * colW) * sx) + 0.5
    ctx.beginPath()
    ctx.moveTo(x, 0)
    ctx.lineTo(x, ch)
    ctx.stroke()
  }

  // 所有硬件色条
  const baseSlug = baselineSlugResolved.value
  const rectW = Math.max(4, (colW - 32) * sx)
  const rectH = Math.max(1.5, Math.min(4, 48 * sy))
  for (const n of positionedNodes.value) {
    const rx = (RULER_WIDTH + n.colIdx * colW + 16) * sx
    const ry = Math.max(0, (n.y - 24) * sy)
    ctx.globalAlpha = n.slug === baseSlug ? 1 : 0.72
    ctx.fillStyle = n.color
    ctx.fillRect(rx, ry, rectW, rectH)
  }
  ctx.globalAlpha = 1
}

const minimapViewportStyle = computed(() => {
  const ww = Math.max(worldWidth.value, 1)
  const wh = Math.max(worldHeight.value, 1)
  const z = Math.max(zoom.value, MIN_ZOOM)
  const vx = Math.max(0, Math.min(ww - 40, -panX.value / z))
  const vy = Math.max(0, Math.min(wh - 40, -panY.value / z))
  const vw = Math.max(40, Math.min(ww, vpWidth.value / z))
  const vh = Math.max(40, Math.min(wh, vpHeight.value / z))
  return {
    left: `${(vx / ww) * 100}%`,
    top: `${(vy / wh) * 100}%`,
    width: `${Math.min(100, (vw / ww) * 100)}%`,
    height: `${Math.max(4, Math.min(100, (vh / wh) * 100))}%`,
    background: 'rgba(59, 130, 246, 0.18)',
    border: '1.5px solid #3B82F6',
  }
})

watch([positionedNodes, activeColumns, baselineSlugResolved, effectiveColWidth], () => {
  nextTick(() => drawMinimapCanvas())
})

function clampPan(nx, ny, z = zoom.value) {
  const scaledW = worldWidth.value * z
  const scaledH = worldHeight.value * z
  const margin = 80
  const cx = scaledW <= vpWidth.value
    ? Math.round((vpWidth.value - scaledW) / 2)
    : Math.min(margin, Math.max(vpWidth.value - scaledW - margin, nx))
  const cy = scaledH <= vpHeight.value
    ? 0
    : Math.min(24, Math.max(vpHeight.value - scaledH - margin, ny))
  return { x: Math.round(cx), y: Math.round(cy) }
}

function measureViewport() {
  const el = viewportRef.value
  if (!el) return
  const r = el.getBoundingClientRect()
  if (r.width > 0) vpWidth.value = r.width
  if (r.height > HEADER_HEIGHT) vpHeight.value = r.height - HEADER_HEIGHT
}

function fitWidthTop() {
  measureViewport()
  const fitZ = Number(Math.min(1, Math.max(0.55, (vpWidth.value - 16) / Math.max(worldWidth.value, 1))).toFixed(3))
  const c = clampPan(8, 0, fitZ)
  setCameraImmediate(c.x, c.y, fitZ)
}

function fitAllInViewport() {
  measureViewport()
  const zx = (vpWidth.value - 24) / Math.max(worldWidth.value, 1)
  const zy = (vpHeight.value - 24) / Math.max(worldHeight.value, 1)
  const fitZ = Number(Math.min(1, Math.max(MIN_ZOOM, Math.min(zx, zy))).toFixed(3))
  const c = clampPan(Math.round((vpWidth.value - worldWidth.value * fitZ) / 2), 0, fitZ)
  setCameraImmediate(c.x, c.y, fitZ)
}

function zoomAt(nextZoom, anchorX, anchorY, immediate = false) {
  const curZ = pendingCamera ? pendingCamera.z : zoom.value
  const curX = pendingCamera ? pendingCamera.x : panX.value
  const curY = pendingCamera ? pendingCamera.y : panY.value
  const clampedZ = Number(Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, nextZoom)).toFixed(3))
  const worldX = (anchorX - curX) / curZ
  const worldY = (anchorY - curY) / curZ
  const c = clampPan(anchorX - worldX * clampedZ, anchorY - worldY * clampedZ, clampedZ)
  if (immediate) setCameraImmediate(c.x, c.y, clampedZ)
  else scheduleCamera(c.x, c.y, clampedZ)
}

function zoomBy(factor) {
  measureViewport()
  zoomAt(zoom.value * factor, vpWidth.value / 2, vpHeight.value / 2, true)
}

function setScaleMode(mode) {
  scaleMode.value = mode
  nextTick(() => fitWidthTop())
}

function toggleWebFullscreen() {
  if (isNativeFullscreen.value && document.fullscreenElement) {
    document.exitFullscreen?.().catch(() => {})
  }
  isWebFullscreen.value = !isWebFullscreen.value
  nextTick(() => {
    measureViewport()
    const c = clampPan(panX.value, panY.value, zoom.value)
    setCameraImmediate(c.x, c.y, zoom.value)
  })
}

async function toggleNativeFullscreen() {
  try {
    if (document.fullscreenElement) {
      await document.exitFullscreen()
    } else if (rootRef.value?.requestFullscreen) {
      isWebFullscreen.value = false
      await rootRef.value.requestFullscreen()
    } else {
      toggleWebFullscreen()
    }
  } catch {
    toggleWebFullscreen()
  }
}

function onFullscreenChange() {
  isNativeFullscreen.value = Boolean(document.fullscreenElement && document.fullscreenElement === rootRef.value)
  nextTick(() => {
    measureViewport()
    const c = clampPan(panX.value, panY.value, zoom.value)
    setCameraImmediate(c.x, c.y, zoom.value)
  })
}

function onViewportPointerDown(e) {
  if (e.button !== 0) return
  // 延迟到真实拖拽位移超过阈值后再 setPointerCapture，绝不劫持硬件卡片的点击查看事件
  dragPointerId = e.pointerId
  dragStartX = e.clientX
  dragStartY = e.clientY
  dragOriginPanX = pendingCamera ? pendingCamera.x : panX.value
  dragOriginPanY = pendingCamera ? pendingCamera.y : panY.value
  dragMoved = false
  pointerDownActive = true
}

function onViewportPointerMove(e) {
  if (!pointerDownActive || e.pointerId !== dragPointerId) return
  const dx = e.clientX - dragStartX
  const dy = e.clientY - dragStartY
  if (!dragMoved) {
    if (Math.abs(dx) <= 4 && Math.abs(dy) <= 4) return
    dragMoved = true
    isPanning.value = true
    viewportRef.value?.setPointerCapture?.(e.pointerId)
  }
  const z = pendingCamera ? pendingCamera.z : zoom.value
  const c = clampPan(dragOriginPanX + dx, dragOriginPanY + dy, z)
  scheduleCamera(c.x, c.y, z)
}

function onViewportPointerUp(e) {
  if (e.pointerId !== dragPointerId) return
  const wasDragging = dragMoved
  pointerDownActive = false
  isPanning.value = false
  dragPointerId = null
  if (wasDragging) {
    viewportRef.value?.releasePointerCapture?.(e.pointerId)
    setTimeout(() => {
      dragMoved = false
    }, 0)
  }
}

function onNodeClick(item) {
  if (dragMoved) return
  emit('select-item', item)
}

function onViewportWheel(e) {
  const el = viewportRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const mx = e.clientX - rect.left
  const my = Math.max(0, e.clientY - rect.top - HEADER_HEIGHT)
  const curZ = pendingCamera ? pendingCamera.z : zoom.value
  const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12
  zoomAt(curZ * factor, mx, my)
}

function onViewportDblClick(e) {
  const el = viewportRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const nextZ = zoom.value < 0.95 ? 1.05 : 0.65
  zoomAt(nextZ, e.clientX - rect.left, Math.max(0, e.clientY - rect.top - HEADER_HEIGHT), true)
}

function jumpFromMinimapEvent(e) {
  const plot = minimapPlotRef.value
  if (!plot) return
  const rect = plot.getBoundingClientRect()
  const rx = Math.min(1, Math.max(0, (e.clientX - rect.left) / Math.max(rect.width, 1)))
  const ry = Math.min(1, Math.max(0, (e.clientY - rect.top) / Math.max(rect.height, 1)))
  const targetWorldX = rx * worldWidth.value
  const targetWorldY = ry * worldHeight.value
  const z = pendingCamera ? pendingCamera.z : zoom.value
  const c = clampPan(vpWidth.value / 2 - targetWorldX * z, vpHeight.value / 2 - targetWorldY * z, z)
  scheduleCamera(c.x, c.y, z)
}

function onMinimapPointerDown(e) {
  minimapDragging = true
  minimapRef.value?.setPointerCapture?.(e.pointerId)
  jumpFromMinimapEvent(e)
}

function onMinimapPointerMove(e) {
  if (!minimapDragging) return
  jumpFromMinimapEvent(e)
}

function onMinimapPointerUp(e) {
  minimapDragging = false
  minimapRef.value?.releasePointerCapture?.(e.pointerId)
}

// 离屏高清 Canvas 2D 导出 PNG 长图
async function exportHDPoster() {
  if (exportingPng.value || !activeColumns.value.length) return
  exportingPng.value = true
  try {
    const scale = 2
    const W = worldWidth.value
    const H = Math.min(worldHeight.value + 40, 14000)
    const canvas = document.createElement('canvas')
    canvas.width = Math.round(W * scale)
    canvas.height = Math.round(H * scale)
    const ctx = canvas.getContext('2d')
    ctx.scale(scale, scale)

    const isDark = document.documentElement.classList.contains('dark')
    const bg = isDark ? '#0B1120' : '#F8FAFC'
    const surface = isDark ? '#111827' : '#FFFFFF'
    const divider = isDark ? 'rgba(148,163,184,0.2)' : 'rgba(15,23,42,0.12)'
    const textMain = isDark ? '#F1F5F9' : '#0F172A'
    const textMuted = isDark ? '#94A3B8' : '#64748B'

    ctx.fillStyle = bg
    ctx.fillRect(0, 0, W, H)

    ctx.fillStyle = surface
    ctx.fillRect(0, 0, W, HEADER_HEIGHT)
    ctx.strokeStyle = divider
    ctx.beginPath()
    ctx.moveTo(0, HEADER_HEIGHT)
    ctx.lineTo(W, HEADER_HEIGHT)
    ctx.stroke()

    ctx.fillStyle = textMuted
    ctx.font = 'bold 12px "JetBrains Mono", monospace'
    ctx.fillText('性能标尺', 16, 29)

    const colW = effectiveColWidth.value
    activeColumns.value.forEach((col, i) => {
      const cx = RULER_WIDTH + i * colW
      ctx.fillStyle = col.color
      ctx.fillRect(cx + 12, 16, 10, 14)
      ctx.fillStyle = textMain
      ctx.font = 'bold 13px sans-serif'
      ctx.fillText(`${col.label} (${col.visibleCount})`, cx + 28, 28)
      ctx.strokeStyle = divider
      ctx.beginPath()
      ctx.moveTo(cx, 0)
      ctx.lineTo(cx, H)
      ctx.stroke()
    })

    const grad = ctx.createLinearGradient(0, PAD_TOP, 0, H - 30)
    grad.addColorStop(0, '#F59E0B')
    grad.addColorStop(0.34, '#A855F7')
    grad.addColorStop(0.68, '#06B6D4')
    grad.addColorStop(1, '#10B981')
    ctx.fillStyle = grad
    ctx.fillRect(RULER_WIDTH - 14, PAD_TOP, 4, H - PAD_TOP - 30)

    for (const tick of rulerTicks.value) {
      if (tick.y > H - 20) continue
      ctx.save()
      ctx.strokeStyle = divider
      ctx.setLineDash([5, 5])
      ctx.beginPath()
      ctx.moveTo(RULER_WIDTH, tick.y)
      ctx.lineTo(W, tick.y)
      ctx.stroke()
      ctx.restore()
      ctx.fillStyle = tick.tierColor
      ctx.font = 'bold 11px "JetBrains Mono", monospace'
      ctx.textAlign = 'right'
      ctx.fillText(tick.label, RULER_WIDTH - 22, tick.y + 4)
      ctx.textAlign = 'left'
    }

    for (const node of positionedNodes.value) {
      if (node.y > H - 30) continue
      const x = RULER_WIDTH + node.colIdx * colW + 10
      const y = node.y - 26
      const cw = colW - 20
      const ch = 52
      ctx.fillStyle = surface
      ctx.strokeStyle = divider
      ctx.lineWidth = 1
      ctx.beginPath()
      ctx.roundRect(x, y, cw, ch, 10)
      ctx.fill()
      ctx.stroke()
      ctx.fillStyle = node.color
      ctx.fillRect(x, y + 4, 4, ch - 8)

      ctx.fillStyle = textMain
      ctx.font = 'bold 12px sans-serif'
      const title = node.displayName || ''
      ctx.fillText(title.length > 22 ? `${title.slice(0, 21)}…` : title, x + 12, y + 21)

      const chips = node.chips.map((c) => c.text).join(' · ')
      const price = node.priceText ? ` · ${node.priceText}` : ''
      ctx.fillStyle = textMuted
      ctx.font = '10.5px "JetBrains Mono", monospace'
      ctx.fillText((chips + price).slice(0, 32), x + 12, y + 40)

      ctx.fillStyle = node.color
      ctx.font = 'bold 13px "JetBrains Mono", monospace'
      ctx.textAlign = 'right'
      ctx.fillText(String(node.metricValue), x + cw - 10, y + 22)
      ctx.fillStyle = textMuted
      ctx.font = '10px "JetBrains Mono", monospace'
      ctx.fillText(relativePctText(node.metricValue).split(' ')[0], x + cw - 10, y + 39)
      ctx.textAlign = 'left'
    }

    ctx.fillStyle = textMuted
    ctx.font = '11px sans-serif'
    ctx.fillText(`TeraX 硬件天梯画布 · 共 ${positionedNodes.value.length} 款 · ${scaleMode.value === 'smart' ? '智能压缩刻度' : '线性刻度'}`, 16, H - 14)

    const link = document.createElement('a')
    link.download = `terax_tier_canvas_${props.rankList[0]?.item?.category || 'all'}.png`
    link.href = canvas.toDataURL('image/png')
    link.click()
  } finally {
    exportingPng.value = false
  }
}

watch([filterKeyword, limitCount, () => props.columns.length], () => {
  nextTick(() => {
    fitWidthTop()
    drawMinimapCanvas()
  })
})

function onWindowKeydown(e) {
  if (e.key === 'Escape' && isWebFullscreen.value) {
    isWebFullscreen.value = false
    nextTick(() => measureViewport())
  }
}

let ro = null
watch(
  viewportRef,
  (el) => {
    ro?.disconnect()
    ro = null
    if (!el) return
    measureViewport()
    fitWidthTop()
    nextTick(() => drawMinimapCanvas())
    if (typeof ResizeObserver !== 'undefined') {
      ro = new ResizeObserver(() => {
        measureViewport()
        const c = clampPan(panX.value, panY.value, zoom.value)
        setCameraImmediate(c.x, c.y, zoom.value)
        drawMinimapCanvas()
      })
      ro.observe(el)
    }
  },
  { flush: 'post' },
)

onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
  document.addEventListener('fullscreenchange', onFullscreenChange)
  if (viewportRef.value) {
    measureViewport()
    fitWidthTop()
    nextTick(() => drawMinimapCanvas())
  }
})

onBeforeUnmount(() => {
  if (cameraRafId) cancelAnimationFrame(cameraRafId)
  window.removeEventListener('keydown', onWindowKeydown)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  ro?.disconnect()
})

function relativePctText(val) {
  const pct = Math.round(((Number(val) || 0) / baselineMetricValue.value) * 100)
  if (pct === 100) return '100%'
  const diff = pct - 100
  return `${pct}% (${diff > 0 ? `+${diff}%` : `${diff}%`})`
}

function relativeDeltaStyle(val) {
  const diff = (Number(val) || 0) - baselineMetricValue.value
  if (Math.abs(diff) < 0.001) return { color: 'var(--tx-warning)' }
  return diff > 0 ? { color: 'var(--tx-success)' } : { color: 'var(--tx-text-muted)' }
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

const activeToggleStyle = { background: 'var(--tx-card)', color: 'var(--tx-accent)', boxShadow: 'var(--tx-shadow-card)' }
const idleToggleStyle = { background: 'transparent', color: 'var(--tx-text-muted)' }
const baselineActiveStyle = { background: 'var(--tx-warning-soft)', color: 'var(--tx-warning)', borderColor: 'var(--tx-warning)' }
const compareActiveStyle = { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)', borderColor: 'var(--tx-accent-border)' }
const miniBtnStyle = { background: 'var(--tx-surface-sub)', color: 'var(--tx-text-muted)', borderColor: 'var(--tx-border)' }
</script>

<style scoped>
.tx-ladder-viewport {
  background-color: var(--tx-bg);
  background-image: radial-gradient(circle, color-mix(in srgb, var(--tx-text-muted) 20%, transparent) 1px, transparent 1px);
  background-size: 24px 24px;
}

.tx-ladder-node {
  z-index: 15;
}

.tx-ladder-node:hover {
  z-index: 35;
}

.tx-ladder-card {
  background: var(--tx-card);
  border-color: var(--tx-border);
  box-shadow: var(--tx-shadow-card);
  transition: border-color 0.12s ease, box-shadow 0.12s ease;
}

.tx-ladder-card.is-baseline {
  background: var(--tx-card-selected);
  border-color: var(--card-accent);
}

.tx-ladder-card:hover {
  border-color: var(--card-accent);
  box-shadow: var(--tx-shadow-hover);
}
</style>
