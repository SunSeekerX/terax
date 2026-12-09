<template>
  <div
    ref="scroller"
    class="client-virtual-table virtual-table-watermarked"
    :class="{ 'client-virtual-table-fill': fillHeight, 'client-virtual-table-mobile-fill': mobileFill }"
    :style="viewportStyle"
  >
    <slot />
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, onUpdated, provide, ref, watch } from 'vue'

import { useVirtualRows } from '@/shared/libs/use_virtual_rows.js'
import { measureTableAvailableHeight, tableViewportAncestors } from '@/shared/libs/table_viewport.js'
import { createTableMeasurementCache } from '@/shared/libs/table_measurement_cache.js'
import { useDisplayPrefs } from '@/client/displayPrefs.js'
import '@/shared/styles/virtual_table.css'

const props = defineProps({
  rows: { type: Array, required: true },
  rowKey: { type: [String, Function], default: 'id' },
  maxHeight: { type: String, default: null },
  fillHeight: { type: Boolean, default: false },
  mobileFill: { type: Boolean, default: false },
  minHeight: { type: Number, default: 280 },
  estimateSize: { type: Number, default: 56 },
})

const scroller = ref(null)
const { displayRevision } = useDisplayPrefs()
const headerHeight = ref(0)
const columnCount = ref(1)
const availableHeight = ref(null)
const rows = computed(() => props.rows)
const getRowKey = (row, index) =>
  typeof props.rowKey === 'function' ? props.rowKey(row, index) : (row?.[props.rowKey] ?? index)
const virtual = useVirtualRows({ rows, scroller, getRowKey, headerHeight, estimateSize: () => props.estimateSize })
provide('client.virtual.table', { ...virtual, rows, columnCount })

const resolvedAvailableHeight = computed(() => {
  if (availableHeight.value == null) return null
  const floor = Number(props.minHeight) > 0 ? Number(props.minHeight) : 0
  return Math.max(floor, availableHeight.value)
})

const viewportStyle = computed(() => {
  const avail = resolvedAvailableHeight.value
  const height =
    props.maxHeight && props.maxHeight !== 'none'
      ? props.maxHeight
      : props.fillHeight && avail != null
        ? `${avail}px`
        : '65dvh'
  const maxHeight =
    !props.fillHeight || avail == null ? height : `min(${height}, ${avail}px)`
  return { '--client-table-height': height, maxHeight, ...(props.fillHeight ? { height } : {}) }
})

let observer
let frame = 0
let cellFrame = 0
let header
let signature = ''
let widths = []
let skipNextUpdated = false
const originalMinWidths = new WeakMap()
const originalActionMinWidths = new WeakMap()
const cellMeasurements = createTableMeasurementCache((headerChanged) => {
  if (headerChanged) scheduleLayout()
  else scheduleCellsOnly()
})

// 仅增量测量新挂载行内操作组与列宽，严格先读后写避免交错强制重排；fixed-layout 模式由 colgroup 精确控宽，不锁死撑爆列宽
const measureCellAndColumnWidths = (table, cells) => {
  if (table.classList.contains('table-fixed')) return
  cellMeasurements.measure(() => {
    const groupReads = []
    for (const row of table.querySelectorAll(':scope > tbody[data-virtual-key]')) {
      if (cellMeasurements.has(row)) continue
      for (const group of row.querySelectorAll('td .flex, td .inline-flex')) {
        if (group.closest('table') !== table) continue
        const buttons = [...group.children]
          .map((child) => (child.matches('button') ? child : child.querySelector('button')))
          .filter(Boolean)
        if (!originalActionMinWidths.has(group)) originalActionMinWidths.set(group, group.style.minWidth)
        if (buttons.length < 3) {
          groupReads.push({ group, minWidth: originalActionMinWidths.get(group) })
          continue
        }
        const buttonWidths = buttons.map((button) => button.getBoundingClientRect().width).sort((a, b) => b - a)
        const gap = Number.parseFloat(getComputedStyle(group).columnGap) || 0
        groupReads.push({
          group,
          minWidth: `${Math.ceil(buttonWidths.slice(0, 3).reduce((sum, width) => sum + width, gap * 2))}px`,
        })
      }
      cellMeasurements.mark(row)
    }
    for (const item of groupReads) {
      if (item.group.style.minWidth !== item.minWidth) item.group.style.minWidth = item.minWidth
    }

    const headerReads = cells.map((cell, index) => {
      const width = Math.ceil(cell.getBoundingClientRect().width)
      const style = getComputedStyle(cell)
      const extra =
        style.boxSizing === 'border-box'
          ? 0
          : ['paddingLeft', 'paddingRight', 'borderLeftWidth', 'borderRightWidth'].reduce(
              (sum, property) => sum + (Number.parseFloat(style[property]) || 0),
              0,
            )
      return { cell, index, width, extra }
    })
    for (const { cell, index, width, extra } of headerReads) {
      widths[index] = Math.max(width, widths[index] ?? 0)
      const minWidth = `${Math.max(0, widths[index] - extra)}px`
      if (cell.style.minWidth !== minWidth) cell.style.minWidth = minWidth
    }
  })
}

const measureLayout = () => {
  frame = 0
  const table = scroller.value?.querySelector(':scope > table')
  if (!table || !table.getBoundingClientRect().width) return
  cellMeasurements.observe(table)
  const nextAvail = window.innerWidth < 640 ? null : measureTableAvailableHeight(scroller.value, 4)
  if (
    nextAvail !== availableHeight.value &&
    (nextAvail == null || availableHeight.value == null || Math.abs(nextAvail - availableHeight.value) > 1)
  ) {
    skipNextUpdated = true
    availableHeight.value = nextAvail
  }
  const nextHeader = table.tHead
  if (nextHeader !== header) {
    if (header) observer?.unobserve(header)
    header = nextHeader
    if (header) observer?.observe(header)
  }
  const nextHeaderH = header?.getBoundingClientRect().height ?? 0
  if (Math.abs(nextHeaderH - headerHeight.value) > 0.5) {
    skipNextUpdated = true
    headerHeight.value = nextHeaderH
  }
  const cells = [...(header?.rows[header.rows.length - 1]?.cells ?? [])]
  const nextColCount = cells.reduce((count, cell) => count + cell.colSpan, 0) || 1
  if (nextColCount !== columnCount.value) {
    skipNextUpdated = true
    columnCount.value = nextColCount
  }
  const nextSignature = cells
    .map((cell) => {
      if (!originalMinWidths.has(cell)) originalMinWidths.set(cell, cell.style.minWidth)
      const style = getComputedStyle(cell)
      return [cell.textContent, style.font, style.padding, style.letterSpacing].join(':')
    })
    .join('\u0000')
  if (nextSignature !== signature) {
    signature = nextSignature
    cellMeasurements.reset()
    widths = []
    cells.forEach((cell) => {
      cell.style.minWidth = originalMinWidths.get(cell)
    })
  }
  measureCellAndColumnWidths(table, cells)
}

const measureCellsOnly = () => {
  cellFrame = 0
  const table = scroller.value?.querySelector(':scope > table')
  if (!table) return
  const cells = [...(table.tHead?.rows[table.tHead.rows.length - 1]?.cells ?? [])]
  if (!cells.length) return
  measureCellAndColumnWidths(table, cells)
}

const scheduleLayout = () => {
  if (!frame) frame = requestAnimationFrame(measureLayout)
}
const scheduleCellsOnly = () => {
  if (frame || cellFrame) return
  cellFrame = requestAnimationFrame(measureCellsOnly)
}
const invalidateMeasurements = () => {
  cellMeasurements.reset()
  scheduleLayout()
  void nextTick(() => {
    requestAnimationFrame(() => {
      virtual.virtualizer.value?.measure()
    })
  })
}

watch(displayRevision, invalidateMeasurements, { flush: 'post' })
watch(
  () => props.rows,
  () => {
    void nextTick(scheduleLayout)
  },
  { flush: 'post' },
)
watch(
  virtual.virtualRows,
  () => {
    scheduleCellsOnly()
  },
  { flush: 'post' },
)

onMounted(() => {
  observer = new ResizeObserver(scheduleLayout)
  observer.observe(scroller.value)
  for (const ancestor of tableViewportAncestors(scroller.value)) {
    observer.observe(ancestor)
  }
  const directParent = scroller.value?.parentElement
  if (directParent) {
    for (const sibling of directParent.children) {
      if (sibling !== scroller.value) observer.observe(sibling)
    }
    const sectionParent = directParent.parentElement
    if (sectionParent) {
      for (const sibling of sectionParent.children) {
        if (sibling !== directParent) observer.observe(sibling)
      }
    }
  }
  window.addEventListener('resize', scheduleLayout)
  document.fonts?.addEventListener?.('loadingdone', invalidateMeasurements)
  scheduleLayout()
})

onUpdated(() => {
  if (skipNextUpdated) {
    skipNextUpdated = false
    return
  }
  scheduleCellsOnly()
})

onBeforeUnmount(() => {
  observer?.disconnect()
  cellMeasurements.disconnect()
  window.removeEventListener('resize', scheduleLayout)
  document.fonts?.removeEventListener?.('loadingdone', invalidateMeasurements)
  cancelAnimationFrame(frame)
  cancelAnimationFrame(cellFrame)
})

const scrollToTop = () => {
  virtual.scrollToOffset(0)
  if (scroller.value && scroller.value.scrollTop !== 0) scroller.value.scrollTop = 0
}

defineExpose({ scrollToIndex: virtual.scrollToIndex, scrollToOffset: virtual.scrollToOffset, scrollToTop })
</script>

<style scoped>
.client-virtual-table {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  min-height: 0;
  max-height: var(--client-table-height, 65dvh);
  overflow: auto;
  overflow-anchor: none;
}
.client-virtual-table-fill {
  height: var(--client-table-height, 65dvh);
}
.client-virtual-table :deep(> table) {
  min-width: 100%;
  width: max-content;
  max-width: none;
  table-layout: auto;
}
.client-virtual-table :deep(> table.table-fixed) {
  width: 100%;
  table-layout: fixed;
}
.client-virtual-table :deep(thead th) {
  position: sticky;
  top: 0;
  z-index: 1;
  white-space: nowrap;
  background: var(--tx-table-header-bg, var(--tx-surface-sub, var(--glass-bg-dialog, var(--glass-bg))));
}
@media (max-width: 639px) {
  .client-virtual-table {
    max-height: min(var(--client-table-height, 80dvh), 80dvh) !important;
  }
  .client-virtual-table-mobile-fill {
    height: 80dvh !important;
    max-height: 80dvh !important;
  }
}
</style>
