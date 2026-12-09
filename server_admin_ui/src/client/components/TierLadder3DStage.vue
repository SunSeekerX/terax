<template>
  <div
    ref="stageWrapRef"
    class="tx-card relative flex-1 min-h-[420px] overflow-hidden select-none"
    data-testid="tier-3d-stage"
  >
    <!-- WebGL 3D 画布挂载点 -->
    <div
      ref="canvasMountRef"
      class="absolute inset-0 cursor-grab active:cursor-grabbing"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointerleave="onPointerLeave"
      @wheel.prevent="onWheel"
    />

    <!-- 顶部悬浮控制 HUD -->
    <div class="absolute top-3 left-3 right-3 z-20 flex flex-wrap items-center justify-between gap-2 pointer-events-none">
      <div class="flex flex-wrap items-center gap-1.5 pointer-events-auto">
        <span
          class="px-2.5 py-1 rounded-lg text-[11.5px] font-bold flex items-center gap-1.5 border backdrop-blur-md"
          style="background: var(--tx-card); border-color: var(--tx-accent-border); color: var(--tx-accent);"
        >
          <Icon icon="lucide:box" class="w-3.5 h-3.5" />
          <span>3D WebGL 算力峰阵</span>
          <span class="tx-mono text-[10.5px] opacity-85">{{ visibleRankList.length }}/{{ rankList.length }}</span>
        </span>

        <div
          class="flex items-center p-0.5 rounded-lg border backdrop-blur-md"
          style="background: var(--tx-card); border-color: var(--tx-border);"
        >
          <button
            v-for="preset in cameraPresets"
            :key="preset.id"
            type="button"
            class="px-2 py-1 rounded-md border-0 text-[11px] font-semibold cursor-pointer transition"
            :style="activeCameraPreset === preset.id ? activeBtnStyle : idleBtnStyle"
            @click="applyCameraPreset(preset.id)"
          >
            {{ preset.label }}
          </button>
        </div>

        <!-- 显示数量上限切换（避免海量型号拥挤 3D 舞台） -->
        <div
          class="flex items-center p-0.5 rounded-lg border backdrop-blur-md"
          style="background: var(--tx-card); border-color: var(--tx-border);"
          data-testid="tier-3d-limit-toggle"
        >
          <button
            v-for="opt in limitOptions"
            :key="opt.value"
            type="button"
            :data-testid="`tier-3d-limit-${opt.value || 'all'}`"
            class="px-2 py-1 rounded-md border-0 text-[11px] font-semibold cursor-pointer transition"
            :style="maxCount === opt.value ? activeBtnStyle : idleBtnStyle"
            @click="maxCount = opt.value"
          >
            {{ opt.value === 0 ? `全部(${rankList.length})` : opt.label }}
          </button>
        </div>
      </div>

      <div class="flex items-center gap-1.5 pointer-events-auto">
        <!-- 3D 柱峰着色维度切换：梯队热力 / 阵营区分 / 显存规模 -->
        <div
          class="flex items-center p-0.5 rounded-lg border backdrop-blur-md"
          style="background: var(--tx-card); border-color: var(--tx-border);"
        >
          <button
            v-for="cm in colorModes"
            :key="cm.id"
            type="button"
            :data-testid="`tier-3d-color-${cm.id}`"
            class="px-2 py-1 rounded-md border-0 text-[11px] font-semibold cursor-pointer transition"
            :style="colorMode === cm.id ? activeBtnStyle : idleBtnStyle"
            @click="colorMode = cm.id"
          >
            {{ cm.label }}
          </button>
        </div>

        <button
          type="button"
          class="px-2.5 py-1 rounded-lg border text-[11px] font-semibold cursor-pointer flex items-center gap-1 backdrop-blur-md transition"
          :style="autoOrbit ? activeChipStyle : idleChipStyle"
          @click="autoOrbit = !autoOrbit"
        >
          <Icon :icon="autoOrbit ? 'lucide:pause' : 'lucide:orbit'" class="w-3.5 h-3.5" />
          <span>{{ autoOrbit ? '停止巡航' : '自动巡航' }}</span>
        </button>
        <button
          type="button"
          class="px-2.5 py-1 rounded-lg border text-[11px] font-semibold cursor-pointer flex items-center gap-1 backdrop-blur-md transition"
          :style="showLabels ? activeChipStyle : idleChipStyle"
          @click="showLabels = !showLabels"
        >
          <Icon icon="lucide:tag" class="w-3.5 h-3.5" />
          <span>柱顶标签</span>
        </button>
      </div>
    </div>

    <!-- 动态色标图例（左下角：随着色模式自动切换） -->
    <div
      class="absolute bottom-3 left-3 z-20 flex flex-wrap items-center gap-2.5 px-3 py-1.5 rounded-xl border backdrop-blur-md pointer-events-none"
      style="background: var(--tx-card); border-color: var(--tx-border);"
    >
      <div v-for="leg in activeLegend" :key="leg.key" class="flex items-center gap-1.5 text-[11px] font-semibold">
        <span class="w-2.5 h-2.5 rounded-sm shrink-0" :style="{ background: leg.color }" />
        <span style="color: var(--tx-text)">{{ leg.label }}</span>
        <span v-if="leg.sub" class="tx-mono opacity-65" style="color: var(--tx-text-muted)">{{ leg.sub }}</span>
      </div>
    </div>

    <!-- 操作提示（右下角） -->
    <div
      class="absolute bottom-3 right-3 z-20 hidden sm:flex items-center gap-2 px-2.5 py-1 rounded-lg border text-[11px] tx-mono backdrop-blur-md pointer-events-none"
      style="background: var(--tx-card); border-color: var(--tx-border); color: var(--tx-text-muted);"
    >
      <span>左键拖拽 360° 旋转</span>
      <span>·</span>
      <span>滚轮缩放</span>
      <span>·</span>
      <span>点击柱峰看规格</span>
    </div>

    <!-- 3D 柱顶投影高清 2D 标签层 -->
    <div v-if="showLabels && !webglError" class="absolute inset-0 z-10 pointer-events-none overflow-hidden">
      <button
        v-for="lbl in projectedLabels"
        :key="lbl.slug"
        type="button"
        class="absolute -translate-x-1/2 -translate-y-full px-2 py-0.5 rounded-md border text-[11px] leading-tight whitespace-nowrap cursor-pointer pointer-events-auto transition-transform flex items-center gap-1.5 shadow-sm"
        :style="{
          left: `${lbl.x}px`,
          top: `${lbl.y}px`,
          zIndex: lbl.zIndex,
          background: hoveredSlug === lbl.slug ? 'var(--tx-accent)' : 'var(--tx-card-solid, var(--tx-card))',
          borderColor: hoveredSlug === lbl.slug ? 'var(--tx-accent)' : lbl.color,
          color: hoveredSlug === lbl.slug ? 'var(--tx-accent-text)' : 'var(--tx-text)',
          transform: hoveredSlug === lbl.slug ? 'translate(-50%, -115%) scale(1.06)' : 'translate(-50%, -100%)',
          opacity: lbl.opacity,
        }"
        @mouseenter="hoveredSlug = lbl.slug"
        @mouseleave="hoveredSlug = ''"
        @click.stop="$emit('select-item', lbl.entry.item)"
      >
        <span class="w-1.5 h-1.5 rounded-full shrink-0" :style="{ background: hoveredSlug === lbl.slug ? '#fff' : lbl.color }" />
        <span class="font-semibold max-w-[140px] truncate">{{ shortName(lbl.entry.item.displayName) }}</span>
        <span class="tx-mono font-extrabold">{{ lbl.entry.metricValue }}</span>
      </button>
    </div>

    <!-- 悬停硬件高亮浮卡 -->
    <div
      v-if="hoveredEntry"
      class="absolute top-14 right-3 z-30 w-[268px] rounded-xl border p-3 shadow-xl backdrop-blur-md pointer-events-none space-y-2"
      style="background: var(--tx-card-solid, var(--tx-card)); border-color: var(--tx-accent-border);"
    >
      <div class="flex items-center gap-2.5">
        <div
          class="w-14 h-10 rounded-lg overflow-hidden border shrink-0 flex items-center justify-center"
          style="background: var(--tx-media-bg); border-color: var(--tx-divider);"
        >
          <img
            v-if="hoveredEntry.item.imageUrl"
            :src="hoveredEntry.item.imageUrl"
            :alt="hoveredEntry.item.displayName"
            class="w-full h-full object-contain p-0.5"
          />
          <Icon v-else icon="lucide:cpu" class="w-5 h-5 text-slate-400" />
        </div>
        <div class="min-w-0 flex-1">
          <div class="font-bold text-xs truncate" style="color: var(--tx-text)">{{ hoveredEntry.item.displayName }}</div>
          <div class="text-[11px] flex items-center gap-1.5 mt-0.5">
            <span class="tx-mono font-bold" style="color: var(--tx-warning)">#{{ hoveredEntry.rank }}</span>
            <span v-if="hoveredEntry.item.isModded" class="tx-pill tx-pill-danger !py-0 !px-1.5 !text-[10px]">魔改</span>
            <span v-else class="truncate" style="color: var(--tx-text-muted)">{{ hoveredEntry.item.architecture || hoveredEntry.item.brand }}</span>
          </div>
        </div>
      </div>

      <div class="grid grid-cols-3 gap-1.5 pt-2 border-t text-center tx-tabular" style="border-color: var(--tx-divider);">
        <div>
          <div class="text-[10px]" style="color: var(--tx-text-muted)">当前指标</div>
          <div class="text-xs font-extrabold tx-mono" style="color: var(--tx-accent)">{{ hoveredEntry.metricValue }}</div>
        </div>
        <div>
          <div class="text-[10px]" style="color: var(--tx-text-muted)">功耗</div>
          <div class="text-xs font-bold tx-mono" style="color: var(--tx-orange)">{{ hoveredEntry.item.tdpWatts ? `${hoveredEntry.item.tdpWatts}W` : '-' }}</div>
        </div>
        <div>
          <div class="text-[10px]" style="color: var(--tx-text-muted)">参考市价</div>
          <div class="text-xs font-bold tx-mono" style="color: var(--tx-success)">
            {{ hoveredEntry.item.refStreetCny > 0 ? `¥${hoveredEntry.item.refStreetCny.toLocaleString()}` : '-' }}
          </div>
        </div>
      </div>
      <div class="text-[10.5px] text-center" style="color: var(--tx-text-muted)">点击柱峰打开完整接口 / 带宽 / 血统抽屉</div>
    </div>

    <!-- WebGL 不可用降级提示 -->
    <div v-if="webglError" class="absolute inset-0 flex flex-col items-center justify-center gap-2 p-6 text-center">
      <Icon icon="lucide:alert-circle" class="w-8 h-8" style="color: var(--tx-warning)" />
      <div class="text-sm font-semibold">当前环境未启用 WebGL 硬件加速</div>
      <div class="text-xs" style="color: var(--tx-text-muted)">可切换上方「性价比前沿图」或「多列阵营天梯」查看完整交互视图。</div>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as THREE from 'three'

const props = defineProps({
  rankList: { type: Array, default: () => [] },
  columns: { type: Array, default: () => [] },
  resolveColumn: { type: Function, required: true },
})

const emit = defineEmits(['select-item'])

const stageWrapRef = ref(null)
const canvasMountRef = ref(null)
const webglError = ref(false)
const autoOrbit = ref(true)
const showLabels = ref(true)
const hoveredSlug = ref('')
const activeCameraPreset = ref('iso')
const colorMode = ref('tier')
const maxCount = ref(24)
const projectedLabels = ref([])

const limitOptions = [
  { value: 24, label: 'Top 24' },
  { value: 48, label: 'Top 48' },
  { value: 96, label: 'Top 96' },
]

const visibleRankList = computed(() => {
  if (!maxCount.value || maxCount.value <= 0) return props.rankList
  return props.rankList.slice(0, maxCount.value)
})

const visibleColumns = computed(() => {
  const counts = new Map()
  for (const row of visibleRankList.value) {
    const meta = props.resolveColumn(row.item)
    counts.set(meta.key, (counts.get(meta.key) || 0) + 1)
  }
  const active = props.columns
    .map((c) => ({ ...c, count: counts.get(c.key) || 0 }))
    .filter((c) => c.count > 0)
  return active.length ? active : props.columns
})

const colorModes = [
  { id: 'tier', label: '梯队热力' },
  { id: 'camp', label: '阵营配色' },
  { id: 'vram', label: '显存/规模' },
]

const TIER_LEGEND = [
  { key: 't0', label: 'T0 旗舰金', color: '#F59E0B' },
  { key: 't1', label: 'T1 次旗舰紫', color: '#A855F7' },
  { key: 't2', label: 'T2 甜品青', color: '#06B6D4' },
  { key: 't3', label: 'T3 入门绿', color: '#10B981' },
]
const VRAM_LEGEND = [
  { key: 'v32', label: '≥32GB 怪兽', color: '#EC4899' },
  { key: 'v20', label: '20~24GB 炼丹', color: '#A855F7' },
  { key: 'v16', label: '16GB 主流', color: '#06B6D4' },
  { key: 'v12', label: '12GB 甜品', color: '#3B82F6' },
  { key: 'v8', label: '≤11GB / 其他', color: '#10B981' },
]

const activeLegend = computed(() => {
  if (colorMode.value === 'tier') return TIER_LEGEND
  if (colorMode.value === 'vram') return VRAM_LEGEND
  return visibleColumns.value.map((c) => ({ key: c.key, label: c.label, color: c.color, sub: `(${c.count})` }))
})

function resolvePillarColorHex(row, colColorHex, ratio) {
  if (colorMode.value === 'tier') {
    if (ratio >= 0.72) return '#F59E0B'
    if (ratio >= 0.46) return '#A855F7'
    if (ratio >= 0.22) return '#06B6D4'
    return '#10B981'
  }
  if (colorMode.value === 'vram') {
    const v = Number(row.item?.specs?.vram_gb || row.item?.specs?.unified_memory_gb || row.item?.specs?.cores || 0)
    if (v >= 32) return '#EC4899'
    if (v >= 20) return '#A855F7'
    if (v >= 16) return '#06B6D4'
    if (v >= 12) return '#3B82F6'
    return '#10B981'
  }
  return colColorHex || '#3B82F6'
}

const cameraPresets = [
  { id: 'iso', label: '立体等轴', theta: 0.52, phi: 0.46, radius: 22.0 },
  { id: 'hero', label: '低角峰阵', theta: 0.36, phi: 0.28, radius: 19.8 },
  { id: 'top', label: '俯瞰矩阵', theta: 0.02, phi: 1.12, radius: 23.0 },
]

const activeBtnStyle = { background: 'var(--tx-accent)', color: 'var(--tx-accent-text)' }
const idleBtnStyle = { background: 'transparent', color: 'var(--tx-text-secondary)' }
const activeChipStyle = { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)', borderColor: 'var(--tx-accent-border)' }
const idleChipStyle = { background: 'var(--tx-card)', color: 'var(--tx-text-secondary)', borderColor: 'var(--tx-border)' }

const hoveredEntry = computed(() => visibleRankList.value.find((r) => r.item.slug === hoveredSlug.value) || null)

function shortName(name) {
  return String(name || '')
    .replace(/^NVIDIA\s+/i, '')
    .replace(/^AMD\s+/i, '')
    .replace(/^Intel\s+/i, '')
    .replace(/^Qualcomm\s+/i, '')
    .replace(/^MediaTek\s+/i, '')
    .replace(/^Apple\s+/i, '')
}

// Three.js 场景句柄
let renderer = null
let scene = null
let camera = null
let barGroup = null
let floorGroup = null
let rafId = 0
let resizeObserver = null
let themeObserver = null
const raycaster = new THREE.Raycaster()
const pointerNdc = new THREE.Vector2(-9, -9)

// 丝滑阻尼球面相机状态
const camTarget = { theta: 0.52, phi: 0.46, radius: 22.0 }
const camCurrent = { theta: 0.52, phi: 0.46, radius: 22.0 }
const lookCenter = new THREE.Vector3(0, 2.5, 0)

let isDragging = false
let pointerMoved = false
let lastPointer = { x: 0, y: 0 }
let pillarRecords = [] // { slug, entry, color, mesh, topCap, edgeLines, ring, targetH, currentH, baseX, baseZ }
let pillarMeshes = []
let hoverRafId = 0
let pendingHoverCoords = null
let lastLabelState = ''
let stageRadius = 12.5
let maxZoomRadius = 28

function applyCameraPreset(id) {
  const p = cameraPresets.find((c) => c.id === id)
  if (!p) return
  activeCameraPreset.value = id
  camTarget.theta = p.theta
  camTarget.phi = p.phi
  camTarget.radius = p.radius
}

function readThemePalette() {
  const style = getComputedStyle(document.documentElement)
  const isDark = document.documentElement.getAttribute('data-terax-theme') !== 'light'
  const canvasHex = style.getPropertyValue('--tx-canvas').trim() || (isDark ? '#0e121a' : '#eceff4')
  const accentHex = style.getPropertyValue('--tx-accent').trim() || '#3b82f6'
  return { isDark, canvasHex, accentHex }
}

function disposeGroup(group) {
  if (!group) return
  while (group.children.length > 0) {
    const child = group.children[0]
    group.remove(child)
    child.traverse((obj) => {
      if (obj.geometry) obj.geometry.dispose()
      if (obj.material) {
        if (Array.isArray(obj.material)) obj.material.forEach((m) => m.dispose())
        else obj.material.dispose()
      }
    })
  }
}

function rebuildFloor() {
  if (!scene || !floorGroup) return
  disposeGroup(floorGroup)
  const { isDark, canvasHex, accentHex } = readThemePalette()
  const bgColor = new THREE.Color(canvasHex)
  scene.background = bgColor
  const fogDensity = stageRadius > 14 ? (isDark ? 0.011 : 0.008) : (isDark ? 0.019 : 0.014)
  scene.fog = new THREE.FogExp2(bgColor, fogDensity)

  // 舞台圆形底座（随显示规模自适应扩展）
  const baseGeo = new THREE.CylinderGeometry(stageRadius, stageRadius + 0.7, 0.28, 64)
  const baseMat = new THREE.MeshStandardMaterial({
    color: isDark ? 0x101828 : 0xdce4ef,
    metalness: 0.35,
    roughness: 0.65,
  })
  const baseMesh = new THREE.Mesh(baseGeo, baseMat)
  baseMesh.position.y = -0.15
  floorGroup.add(baseMesh)

  // 透视发光网格
  const gridSize = Math.max(22, Math.round(stageRadius * 1.76))
  const gridDivisions = Math.min(44, Math.max(22, Math.round(gridSize)))
  const grid = new THREE.GridHelper(
    gridSize,
    gridDivisions,
    new THREE.Color(accentHex),
    new THREE.Color(isDark ? '#1e2c44' : '#b8c6da'),
  )
  grid.position.y = 0.005
  grid.material.opacity = isDark ? 0.42 : 0.5
  grid.material.transparent = true
  floorGroup.add(grid)

  // 雷达外圈光环
  const outerRingGeo = new THREE.RingGeometry(stageRadius - 0.9, stageRadius - 0.72, 80)
  const outerRingMat = new THREE.MeshBasicMaterial({
    color: new THREE.Color(accentHex),
    side: THREE.DoubleSide,
    transparent: true,
    opacity: isDark ? 0.4 : 0.3,
  })
  const outerRing = new THREE.Mesh(outerRingGeo, outerRingMat)
  outerRing.rotation.x = -Math.PI / 2
  outerRing.position.y = 0.015
  floorGroup.add(outerRing)
}

function rebuildPillars() {
  if (!barGroup) return
  disposeGroup(barGroup)
  pillarRecords = []
  pillarMeshes = []
  lastLabelState = ''

  const list = visibleRankList.value
  if (!list.length) {
    stageRadius = 12.5
    maxZoomRadius = 28
    projectedLabels.value = []
    return
  }

  // 按列分组，每列内部按分数降序（最高放后排，前低后高剧场阶梯排布，绝不遮挡！）
  const colList = visibleColumns.value.length ? visibleColumns.value : [{ key: 'all', color: '#3b82f6' }]
  const buckets = new Map(colList.map((c) => [c.key, []]))
  for (const row of list) {
    const colMeta = props.resolveColumn(row.item)
    if (!buckets.has(colMeta.key)) buckets.set(colMeta.key, [])
    buckets.get(colMeta.key).push({ row, color: colMeta.color })
  }

  const maxVal = Math.max(...list.map((r) => Number(r.metricValue) || 0), 1)
  const colCount = colList.length
  const maxColItems = Math.max(...colList.map((c) => (buckets.get(c.key) || []).length), 1)
  const colSpacing = colCount <= 2 ? 4.4 : colCount === 3 ? 3.8 : 3.1
  const rowSpacing = maxColItems <= 10 ? 1.95 : Math.max(1.16, Math.min(1.95, 20.5 / maxColItems))
  const boxW = maxColItems <= 10 ? 1.16 : Math.max(0.76, Math.min(1.16, rowSpacing * 0.64))
  const capW = boxW + 0.06
  const maxBarH = 6.2
  const minBarH = 0.72
  const maxTrackLen = Math.max(maxColItems * rowSpacing + 1.2, 4)
  stageRadius = Math.max(12.5, Math.min(28, maxTrackLen * 0.56))
  maxZoomRadius = Math.max(28, Math.round(stageRadius * 2.15))

  // 共享几何体（避免 N 根柱峰重复分配 4*N 份 GPU Buffer）
  const sharedBoxGeo = new THREE.BoxGeometry(boxW, 1, boxW)
  sharedBoxGeo.translate(0, 0.5, 0)
  const sharedEdgeGeo = new THREE.EdgesGeometry(sharedBoxGeo)
  const sharedCapGeo = new THREE.BoxGeometry(capW, 0.09, capW)
  const sharedRingGeo = new THREE.RingGeometry(boxW * 0.65, boxW * 0.75, 24)
  const sharedModRingGeo = new THREE.RingGeometry(boxW * 0.65, boxW * 0.82, 24)

  colList.forEach((col, colIdx) => {
    const items = (buckets.get(col.key) || []).slice().sort((a, b) => (Number(b.row.metricValue) || 0) - (Number(a.row.metricValue) || 0))
    const baseX = (colIdx - (colCount - 1) / 2) * colSpacing
    const colColor = new THREE.Color(col.color || '#3B82F6')

    const trackLen = Math.max(items.length * rowSpacing + 1.2, 4)
    const trackGeo = new THREE.PlaneGeometry(Math.max(1.25, boxW + 0.58), trackLen)
    const trackMat = new THREE.MeshBasicMaterial({
      color: colColor,
      transparent: true,
      opacity: 0.11,
      side: THREE.DoubleSide,
    })
    const track = new THREE.Mesh(trackGeo, trackMat)
    track.rotation.x = -Math.PI / 2
    track.position.set(baseX, 0.012, 0)
    barGroup.add(track)

    items.forEach((entryObj, rowIdx) => {
      const { row } = entryObj
      const ratio = Math.max(0.05, (Number(row.metricValue) || 0) / maxVal)
      const targetH = minBarH + Math.pow(ratio, 0.88) * (maxBarH - minBarH)
      const pillarHex = resolvePillarColorHex(row, col.color, ratio)
      const pillarColor = new THREE.Color(pillarHex)
      const baseZ = (rowIdx - (items.length - 1) / 2) * rowSpacing

      const pivot = new THREE.Group()
      pivot.position.set(baseX, 0, baseZ)
      barGroup.add(pivot)

      const boxMat = new THREE.MeshStandardMaterial({
        color: pillarColor,
        emissive: pillarColor,
        emissiveIntensity: row.rank <= 3 ? 0.3 : 0.15,
        metalness: 0.28,
        roughness: 0.22,
        transparent: true,
        opacity: 0.88,
      })
      const mesh = new THREE.Mesh(sharedBoxGeo, boxMat)
      mesh.scale.y = 0.05
      mesh.userData = { slug: row.item.slug }
      pivot.add(mesh)
      pillarMeshes.push(mesh)

      const edgeMat = new THREE.LineBasicMaterial({
        color: pillarColor.clone().lerp(new THREE.Color('#ffffff'), 0.45),
        transparent: true,
        opacity: 0.78,
      })
      const edgeLines = new THREE.LineSegments(sharedEdgeGeo, edgeMat)
      edgeLines.scale.y = 0.05
      pivot.add(edgeLines)

      const capMat = new THREE.MeshBasicMaterial({
        color: pillarColor.clone().lerp(new THREE.Color('#ffffff'), 0.52),
      })
      const topCap = new THREE.Mesh(sharedCapGeo, capMat)
      topCap.position.y = 0.08
      pivot.add(topCap)

      const ringMat = new THREE.MeshBasicMaterial({
        color: row.item.isModded ? new THREE.Color('#ec4899') : pillarColor,
        side: THREE.DoubleSide,
        transparent: true,
        opacity: row.item.isModded ? 0.88 : 0.48,
      })
      const ring = new THREE.Mesh(row.item.isModded ? sharedModRingGeo : sharedRingGeo, ringMat)
      ring.rotation.x = -Math.PI / 2
      ring.position.y = 0.02
      pivot.add(ring)

      pillarRecords.push({
        slug: row.item.slug,
        entry: row,
        color: pillarHex,
        baseColor: pillarColor,
        mesh,
        edgeLines,
        topCap,
        ring,
        targetH,
        currentH: 0.05,
        baseX,
        baseZ,
      })
    })
  })
}

function updateProjectedLabels() {
  if (!camera || !canvasMountRef.value || !showLabels.value) return
  const w = canvasMountRef.value.clientWidth
  const h = canvasMountRef.value.clientHeight
  if (!w || !h) return

  const candidates = []
  const v = new THREE.Vector3()
  for (const rec of pillarRecords) {
    v.set(rec.baseX, rec.currentH + 0.34, rec.baseZ)
    v.project(camera)
    if (v.z > 1) continue
    const sx = (v.x * 0.5 + 0.5) * w
    const sy = (-v.y * 0.5 + 0.5) * h
    if (sx < 40 || sx > w - 40 || sy < 48 || sy > h - 36) continue
    const zIndex = Math.max(1, Math.min(99, Math.round((1 - v.z) * 100)))
    const isTopOrHover = rec.entry.rank <= 6 || hoveredSlug.value === rec.slug || pillarRecords.length <= 12
    candidates.push({
      slug: rec.slug,
      entry: rec.entry,
      color: rec.color,
      x: Math.round(sx),
      y: Math.round(sy),
      zIndex: hoveredSlug.value === rec.slug ? 120 : zIndex,
      opacity: isTopOrHover ? 0.96 : 0.78,
    })
  }

  if (pillarRecords.length <= 30) {
    projectedLabels.value = candidates
    return
  }

  // 当展开 Top 48 / 全部时做轻度屏幕防重叠抽稀（悬停与高排名优先保留）
  candidates.sort((a, b) => {
    const ah = a.slug === hoveredSlug.value ? -1 : 0
    const bh = b.slug === hoveredSlug.value ? -1 : 0
    if (ah !== bh) return ah - bh
    return a.entry.rank - b.entry.rank
  })
  const placed = []
  for (const cand of candidates) {
    if (cand.slug === hoveredSlug.value) {
      placed.push(cand)
      continue
    }
    const overlaps = placed.some((p) => Math.abs(p.x - cand.x) < 92 && Math.abs(p.y - cand.y) < 22)
    if (!overlaps) placed.push(cand)
  }
  projectedLabels.value = placed
}

function initThree() {
  const mount = canvasMountRef.value
  if (!mount) return
  try {
    const w = mount.clientWidth || 960
    const h = mount.clientHeight || 580

    renderer = new THREE.WebGLRenderer({ antialias: true, alpha: false, powerPreference: 'high-performance' })
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))
    renderer.setSize(w, h)
    mount.innerHTML = ''
    mount.appendChild(renderer.domElement)

    scene = new THREE.Scene()
    camera = new THREE.PerspectiveCamera(42, w / h, 0.1, 180)

    // 专业三点打光
    const hemi = new THREE.HemisphereLight(0xdbeafe, 0x0f172a, 1.05)
    scene.add(hemi)
    const dirKey = new THREE.DirectionalLight(0xffffff, 1.15)
    dirKey.position.set(12, 22, 14)
    scene.add(dirKey)
    const dirRim = new THREE.DirectionalLight(0x38bdf8, 0.75)
    dirRim.position.set(-14, 10, -12)
    scene.add(dirRim)

    floorGroup = new THREE.Group()
    barGroup = new THREE.Group()
    scene.add(floorGroup)
    scene.add(barGroup)

    rebuildPillars()
    rebuildFloor()

    resizeObserver = new ResizeObserver(() => {
      if (!renderer || !camera || !canvasMountRef.value) return
      const nw = canvasMountRef.value.clientWidth
      const nh = canvasMountRef.value.clientHeight
      if (nw > 0 && nh > 0) {
        camera.aspect = nw / nh
        camera.updateProjectionMatrix()
        renderer.setSize(nw, nh)
      }
    })
    resizeObserver.observe(mount)

    themeObserver = new MutationObserver(() => {
      rebuildFloor()
    })
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['data-terax-theme', 'data-terax-preset', 'style'],
    })

    let tick = 0
    const animate = () => {
      rafId = requestAnimationFrame(animate)
      tick += 0.016

      if (autoOrbit.value && !isDragging && !hoveredSlug.value) {
        camTarget.theta += 0.0024
      }

      // 阻尼插值相机位置
      camCurrent.theta += (camTarget.theta - camCurrent.theta) * 0.09
      camCurrent.phi += (camTarget.phi - camCurrent.phi) * 0.09
      camCurrent.radius += (camTarget.radius - camCurrent.radius) * 0.1

      const sinPhi = Math.sin(camCurrent.phi)
      const cosPhi = Math.cos(camCurrent.phi)
      camera.position.set(
        lookCenter.x + camCurrent.radius * cosPhi * Math.sin(camCurrent.theta),
        lookCenter.y + camCurrent.radius * sinPhi,
        lookCenter.z + camCurrent.radius * cosPhi * Math.cos(camCurrent.theta),
      )
      camera.lookAt(lookCenter)

      // 柱体弹性拔高 + 悬停高亮光效
      let heightsMoving = false
      for (const rec of pillarRecords) {
        const diff = rec.targetH - rec.currentH
        if (Math.abs(diff) > 0.004) {
          rec.currentH += diff * 0.12
          heightsMoving = true
        } else {
          rec.currentH = rec.targetH
        }
        const isHover = hoveredSlug.value === rec.slug
        rec.mesh.scale.y = rec.currentH
        rec.edgeLines.scale.y = rec.currentH
        rec.topCap.position.y = rec.currentH + 0.045
        rec.mesh.material.emissiveIntensity = isHover ? 0.65 : rec.entry.rank <= 3 ? 0.28 : 0.14
        rec.mesh.material.opacity = isHover ? 0.98 : 0.86
        if (rec.entry.item.isModded) {
          const pulse = 1 + Math.sin(tick * 3.2) * 0.07
          rec.ring.scale.set(pulse, pulse, 1)
        }
      }

      renderer.render(scene, camera)
      const labelKey = `${camCurrent.theta.toFixed(3)}|${camCurrent.phi.toFixed(3)}|${camCurrent.radius.toFixed(2)}|${hoveredSlug.value}|${heightsMoving ? Math.round(tick * 30) : 's'}|${showLabels.value}`
      if (labelKey !== lastLabelState) {
        lastLabelState = labelKey
        updateProjectedLabels()
      }
    }
    animate()
  } catch {
    webglError.value = true
  }
}

function hitTestPillar(clientX, clientY) {
  if (!camera || !canvasMountRef.value || !pillarMeshes.length) return ''
  const rect = canvasMountRef.value.getBoundingClientRect()
  pointerNdc.x = ((clientX - rect.left) / rect.width) * 2 - 1
  pointerNdc.y = -((clientY - rect.top) / rect.height) * 2 + 1
  raycaster.setFromCamera(pointerNdc, camera)
  const hits = raycaster.intersectObjects(pillarMeshes, false)
  return hits[0]?.object?.userData?.slug || ''
}

function onPointerDown(e) {
  isDragging = true
  pointerMoved = false
  lastPointer = { x: e.clientX, y: e.clientY }
}

function onPointerMove(e) {
  if (isDragging) {
    const dx = e.clientX - lastPointer.x
    const dy = e.clientY - lastPointer.y
    if (Math.abs(dx) + Math.abs(dy) > 3) pointerMoved = true
    camTarget.theta -= dx * 0.008
    camTarget.phi = Math.max(0.22, Math.min(1.32, camTarget.phi + dy * 0.006))
    lastPointer = { x: e.clientX, y: e.clientY }
    return
  }
  pendingHoverCoords = { x: e.clientX, y: e.clientY }
  if (!hoverRafId) {
    hoverRafId = requestAnimationFrame(() => {
      hoverRafId = 0
      if (!pendingHoverCoords || isDragging) return
      const { x, y } = pendingHoverCoords
      pendingHoverCoords = null
      hoveredSlug.value = hitTestPillar(x, y)
    })
  }
}

function onPointerUp(e) {
  if (isDragging && !pointerMoved) {
    const slug = hitTestPillar(e.clientX, e.clientY)
    if (slug) {
      const found = visibleRankList.value.find((r) => r.item.slug === slug)
      if (found) emit('select-item', found.item)
    }
  }
  isDragging = false
}

function onPointerLeave() {
  isDragging = false
  hoveredSlug.value = ''
}

function onWheel(e) {
  camTarget.radius = Math.max(9.5, Math.min(maxZoomRadius, camTarget.radius + e.deltaY * 0.012))
}

watch(
  () => [props.rankList, props.columns, colorMode.value, maxCount.value],
  () => {
    hoveredSlug.value = ''
    rebuildPillars()
    rebuildFloor()
  },
  { deep: false },
)

onMounted(() => {
  initThree()
})

onBeforeUnmount(() => {
  if (rafId) cancelAnimationFrame(rafId)
  if (hoverRafId) cancelAnimationFrame(hoverRafId)
  if (resizeObserver) resizeObserver.disconnect()
  if (themeObserver) themeObserver.disconnect()
  disposeGroup(barGroup)
  disposeGroup(floorGroup)
  if (renderer) {
    renderer.dispose()
    renderer.domElement?.remove()
    renderer = null
  }
})
</script>
