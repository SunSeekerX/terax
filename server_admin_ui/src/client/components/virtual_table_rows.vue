<template>
  <template v-for="item in virtualRows" :key="item.domKey">
    <tbody v-if="item.gap > 0" aria-hidden="true" class="virtual-table-gap">
      <tr><td :colspan="columnCount" :style="{ height: `${item.gap}px` }"></td></tr>
    </tbody>
    <tbody v-bind="{ ...$attrs, ...rowAttrs(item) }" :ref="measureElement">
      <slot :row="rows[item.index]" :index="item.index" />
    </tbody>
  </template>
  <tbody v-if="endGap > 0" aria-hidden="true" class="virtual-table-gap">
    <tr><td :colspan="columnCount" :style="{ height: `${endGap}px` }"></td></tr>
  </tbody>
</template>

<script setup>
import { inject } from 'vue'

defineOptions({ inheritAttrs: false })
const { virtualRows, endGap, rowAttrs, measureElement, rows, columnCount } = inject('client.virtual.table')
</script>

<style scoped>
.virtual-table-gap,
.virtual-table-gap tr,
.virtual-table-gap td {
  padding: 0 !important;
  border: 0 !important;
  line-height: 0 !important;
  font-size: 0 !important;
  background: transparent !important;
}
</style>
