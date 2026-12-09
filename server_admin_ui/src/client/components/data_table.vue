<template>
  <VirtualTable
    ref="virtualRef"
    class="data-table-wrap"
    :style="wrapStyle"
    :rows="rows"
    :row-key="getRowKey"
    :max-height="maxHeight"
    :fill-height="fillHeight"
    :mobile-fill="mobileFill"
    :min-height="minHeight"
    :estimate-size="estimateSize"
  >
    <table
      class="data-table tx-tabular"
      :class="{ 'table-fixed': isFixedLayout, 'is-compact': compact }"
      :style="{ minWidth: tableMinWidth }"
    >
      <colgroup v-if="isFixedLayout">
        <col
          v-for="(col, idx) in shownColumns"
          :key="`col_${col.key}`"
          :style="{ width: colWidths[idx] }"
        />
      </colgroup>
      <thead>
        <tr>
          <th
            v-for="col in shownColumns"
            :key="col.key"
            :style="{
              textAlign: col.align || 'left',
              minWidth: isFixedLayout ? undefined : col.minWidth,
              width: isFixedLayout ? undefined : (col.width ?? (contentWidth ? col.minWidth : undefined)),
            }"
            :class="[col.headerClass, { sortable: col.sortable, 'is-sort-active': col.sortable && sort.orderBy === col.key }]"
            :aria-sort="col.sortable ? (sort.orderBy === col.key ? (sort.isAsc ? 'ascending' : 'descending') : 'none') : undefined"
            @click="col.sortable && onSort(col.key)"
          >
            <slot :name="`header-${col.key}`" :column="col">
              <span class="dt-th">
                <span>{{ col.label }}</span>
                <Icon
                  v-if="col.sortable"
                  :icon="sortIcon(col.key)"
                  class="dt-sort-icon"
                  :class="{ active: sort.orderBy === col.key }"
                />
              </span>
            </slot>
          </th>
        </tr>
      </thead>
      <VirtualTableRows v-slot="{ row, index }">
        <tr
          :class="[{ clickable: rowClickable, 'is-stripe': index % 2 === 1 }, rowClass ? rowClass(row, index) : '']"
          @click="(event) => onRowClick(event, row)"
        >
          <td
            v-for="col in shownColumns"
            :key="col.key"
            :class="[
              col.cellClass,
              { truncate: contentWidth && col.ellipsis },
              col.semantic ? tableValueClass(col.semantic, row[col.key]) : '',
            ]"
            :title="contentWidth && col.ellipsis ? row[col.key] : undefined"
            :style="{
              textAlign: col.align || 'left',
              minWidth: isFixedLayout ? undefined : col.minWidth,
              width: isFixedLayout ? undefined : (col.width ?? (contentWidth ? col.minWidth : undefined)),
            }"
          >
            <slot :name="`cell-${col.key}`" :row="row" :value="row[col.key]" :index="index">
              <span v-if="col.semantic">{{ tableValueDisplay(col.semantic, row[col.key]) }}</span>
              <span v-else-if="contentWidth" class="block truncate" :title="row[col.key]">{{ row[col.key] ?? '--' }}</span>
              <template v-else>{{ row[col.key] ?? '--' }}</template>
            </slot>
          </td>
        </tr>
      </VirtualTableRows>
    </table>
    <div v-if="!rows.length && !loading" class="dt-empty">{{ emptyText }}</div>
    <div v-if="loading" class="dt-loading">
      <span class="dt-spinner" :style="{ borderColor: 'var(--tx-accent)', borderTopColor: 'transparent' }"></span>
    </div>
  </VirtualTable>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Icon } from '@iconify/vue'

import { hasTextSelection } from '@/shared/libs/display_preferences.js'
import { tableValueClass, tableValueDisplay } from '@/shared/libs/table_value.js'
import { beginTableRender } from '@/shared/libs/frontend_observability.js'
import VirtualTable from './virtual_table.vue'
import VirtualTableRows from './virtual_table_rows.vue'

// 用户端通用全量虚拟表格（共享动态行高虚拟核心）
const props = defineProps({
  columns: { type: Array, required: true },
  rows: { type: Array, required: true },
  rowKey: { type: [String, Function], default: null },
  loading: { type: Boolean, default: false },
  sort: { type: Object, default: () => ({ orderBy: '', isAsc: false }) },
  visibleKeys: { type: Array, default: null },
  rowClickable: { type: Boolean, default: false },
  rowClass: { type: Function, default: null },
  maxHeight: { type: String, default: null },
  contentWidth: { type: Number, default: null },
  fixedLayout: { type: Boolean, default: false },
  fillHeight: { type: Boolean, default: false },
  mobileFill: { type: Boolean, default: true },
  minHeight: { type: Number, default: 280 },
  estimateSize: { type: Number, default: 56 },
  compact: { type: Boolean, default: false },
  emptyText: { type: String, default: '暂无匹配记录' },
})

const emit = defineEmits(['sort', 'row-click'])
const virtualRef = ref(null)

const getRowKey = (row, index) =>
  typeof props.rowKey === 'function'
    ? props.rowKey(row, index)
    : props.rowKey
      ? row?.[props.rowKey]
      : (row?.slug ?? row?.id ?? row?._id ?? row?.rowKey ?? row?.key ?? row?.codec ?? row?.name ?? index)

let renderMeasurement
watch(
  () => props.rows,
  (rows) => {
    renderMeasurement?.cancel()
    renderMeasurement = beginTableRender(rows.length)
    void renderMeasurement.end()
  },
  { flush: 'pre', immediate: true },
)
onBeforeUnmount(() => renderMeasurement?.cancel())

const onRowClick = (event, row) => {
  if (!props.rowClickable) return
  if (event.detail > 1 || hasTextSelection(event.currentTarget)) return
  emit('row-click', row)
}

const shownColumns = computed(() =>
  props.visibleKeys ? props.columns.filter((c) => props.visibleKeys.includes(c.key)) : props.columns,
)

const isFixedLayout = computed(() => Boolean(props.fixedLayout || props.contentWidth))

const colWidths = computed(() => {
  const cols = shownColumns.value
  if (!isFixedLayout.value) return cols.map((c) => c.width ?? undefined)
  if (props.contentWidth) {
    return cols.map((c) => c.width ?? c.minWidth ?? undefined)
  }
  let fixedPx = 0
  let totalWeight = 0
  for (const col of cols) {
    if (col.width) fixedPx += Number.parseFloat(col.width) || 0
    else totalWeight += Number(col.weight) > 0 ? Number(col.weight) : 1
  }
  return cols.map((col) => {
    if (col.width) {
      const px = Number.parseFloat(col.width) || 0
      return px > 0 ? `calc(${px}px * var(--tx-col-scale, 1))` : col.width
    }
    const w = Number(col.weight) > 0 ? Number(col.weight) : 1
    const ratio = totalWeight > 0 ? w / totalWeight : 1 / Math.max(cols.length, 1)
    if (fixedPx > 0) {
      return `calc((100% - ${fixedPx}px * var(--tx-col-scale, 1)) * ${ratio.toFixed(6)})`
    }
    return `${(ratio * 100).toFixed(4)}%`
  })
})

const tableMinWidth = computed(() => {
  if (props.contentWidth) {
    return `${shownColumns.value.reduce((width, col) => width + Number.parseFloat(col.width ?? col.minWidth ?? 140), 0)}px`
  }
  if (props.fixedLayout) {
    const sum = shownColumns.value.reduce(
      (width, col) => width + Number.parseFloat(col.minWidth ?? col.width ?? 120),
      0,
    )
    return sum > 0 ? `calc(${Math.round(sum)}px * var(--tx-col-scale, 1))` : undefined
  }
  return undefined
})

const wrapStyle = computed(() =>
  props.contentWidth ? { width: `${props.contentWidth}px`, maxWidth: '100%' } : undefined,
)

const sortIcon = (key) => {
  if (props.sort.orderBy !== key) return 'lucide:chevrons-up-down'
  return props.sort.isAsc ? 'lucide:chevron-up' : 'lucide:chevron-down'
}

const onSort = (key) => {
  if (props.sort.orderBy !== key) emit('sort', key, false)
  else if (!props.sort.isAsc) emit('sort', key, true)
  else emit('sort', '', false)
}

defineExpose({
  scrollToIndex: (index, options) => virtualRef.value?.scrollToIndex(index, options),
  scrollToOffset: (offset, options) => virtualRef.value?.scrollToOffset(offset, options),
  scrollToTop: () => virtualRef.value?.scrollToTop(),
})
</script>

<style scoped>
.data-table-wrap {
  width: 100%;
  overflow-x: auto;
}
.data-table {
  width: 100%;
  border-collapse: collapse;
  font-size: max(10.5px, calc(13px + var(--client-font-offset, 0px)));
}
.data-table thead th {
  position: sticky;
  top: 0;
  z-index: 2;
  padding: calc(9px * var(--client-spacing-scale, 1)) calc(12px * var(--client-spacing-scale, 1));
  font-size: max(10px, calc(12px + var(--client-font-offset, 0px)));
  font-weight: 700;
  letter-spacing: 0.01em;
  color: var(--tx-text, var(--text-primary));
  background: var(--tx-table-header-bg, var(--tx-surface-sub, var(--glass-bg)));
  border-bottom: 1px solid var(--tx-border-strong, var(--tx-border, var(--glass-border)));
  white-space: nowrap;
  vertical-align: middle;
}
.data-table thead th:not(:last-child) {
  border-right: 1px solid var(--tx-divider, var(--glass-border));
}
.data-table.is-compact thead th {
  padding: calc(7px * var(--client-spacing-scale, 1)) calc(8px * var(--client-spacing-scale, 1));
}
.data-table thead th.sortable {
  cursor: pointer;
  user-select: none;
}
.data-table thead th.sortable:hover {
  color: var(--tx-text, var(--text-primary));
}
.data-table thead th.sortable.is-sort-active {
  box-shadow: inset 0 -2px 0 var(--tx-accent, var(--accent));
}
.dt-th {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  margin: -2px -6px;
  border-radius: calc(6px * var(--client-radius-scale, 1));
  transition:
    background-color 0.16s ease,
    box-shadow 0.16s ease,
    color 0.16s ease;
}
.data-table thead th.sortable.is-sort-active .dt-th {
  background: var(--client-filter-active-bg, color-mix(in srgb, var(--tx-accent, var(--accent)) 10%, var(--tx-surface-sub, var(--btn-bg, transparent))));
  box-shadow: 0 0 0 1px var(--client-filter-active-border, color-mix(in srgb, var(--tx-accent, var(--accent)) 58%, transparent)) inset;
  color: var(--tx-text, var(--text-primary));
}
.dt-sort-icon {
  width: 14px;
  height: 14px;
  opacity: 0.45;
  flex-shrink: 0;
}
.dt-sort-icon.active {
  opacity: 1;
  color: var(--tx-accent, var(--accent));
}
.data-table tbody td {
  padding: calc(9px * var(--client-spacing-scale, 1)) calc(12px * var(--client-spacing-scale, 1));
  color: var(--tx-text, var(--text-secondary));
  border-bottom: 1px solid var(--tx-divider, var(--glass-border));
  vertical-align: middle;
}
.data-table tbody td:not(:last-child) {
  border-right: 1px solid color-mix(in srgb, var(--tx-divider, var(--glass-border)) 72%, transparent);
}
.data-table.is-compact tbody td {
  padding: calc(6.5px * var(--client-spacing-scale, 1)) calc(8px * var(--client-spacing-scale, 1));
}
.data-table.table-fixed tbody td {
  overflow-wrap: break-word;
  word-break: normal;
}
.data-table tbody tr {
  background: var(--tx-card, transparent);
  transition: background-color 120ms ease;
}
.data-table tbody tr.is-stripe td {
  background: var(--tx-table-stripe, var(--tx-card, transparent));
}
.data-table tbody tr.clickable {
  cursor: pointer;
}
.data-table tbody tr:hover td {
  background: var(--tx-card-hover, var(--btn-bg-hover));
}
.dt-empty {
  text-align: center;
  color: var(--tx-text-muted, var(--text-muted));
  padding: 28px 16px;
  font-size: max(10.5px, calc(13px + var(--client-font-offset, 0px)));
}
.dt-loading {
  text-align: center;
  padding: 24px 0;
}
.dt-spinner {
  display: inline-block;
  width: 20px;
  height: 20px;
  border: 2px solid;
  border-radius: 50%;
  animation: dt-spin 0.7s linear infinite;
}
@keyframes dt-spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
