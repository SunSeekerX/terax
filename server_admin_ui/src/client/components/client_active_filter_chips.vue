<!-- 紧凑已选筛选 Chips 条（无生效筛选时占 0 高度） -->
<template>
  <div
    v-if="items.length"
    class="tx-active-filter-chips flex flex-wrap items-center gap-1.5"
    role="region"
    :aria-label="`已生效 ${items.length} 项筛选`"
  >
    <span class="inline-flex items-center gap-1 text-xs shrink-0 select-none" style="color: var(--tx-text-muted)">
      <Icon icon="lucide:filter" class="w-3.5 h-3.5" />
      <span>已筛选 {{ items.length }} 项</span>
    </span>
    <span
      v-for="item in items"
      :key="item.key"
      class="tx-filter-chip inline-flex items-center gap-1 rounded-lg px-2 py-0.5 text-xs max-w-full"
      :class="item.pending ? 'tx-filter-chip--pending' : 'tx-filter-chip--active'"
    >
      <span class="shrink-0" style="color: var(--tx-text-secondary)">{{ item.label }}:</span>
      <span class="font-semibold truncate max-w-[200px]" :title="item.valueText">{{ item.valueText }}</span>
      <span v-if="item.pending" class="shrink-0 text-[11px]" style="color: var(--tx-warning)">(待搜索)</span>
      <button
        v-if="item.removable !== false"
        type="button"
        class="tx-filter-chip__close inline-flex items-center justify-center rounded-full border-0 bg-transparent p-0 cursor-pointer shrink-0"
        :aria-label="`移除 ${item.label} 筛选`"
        @click="onRemove(item)"
      >
        <Icon icon="lucide:x" class="w-3 h-3" />
      </button>
    </span>
    <button
      v-if="showClear && items.length > 0"
      type="button"
      class="tx-btn-ghost !py-0.5 !px-2 text-xs shrink-0"
      @click="emit('clear')"
    >
      清空全部
    </button>
  </div>
</template>

<script setup>
import { Icon } from '@iconify/vue'

defineProps({
  items: { type: Array, default: () => [] },
  showClear: { type: Boolean, default: true },
})

const emit = defineEmits(['remove', 'clear'])

const onRemove = (item) => {
  if (typeof item.remove === 'function') item.remove()
  emit('remove', item)
}
</script>

<style scoped>
.tx-filter-chip {
  line-height: 1.4;
  border: 1px solid var(--tx-accent-border);
  background: var(--tx-accent-soft);
  color: var(--tx-text);
}
.tx-filter-chip--pending {
  border-style: dashed;
  border-color: var(--tx-warning);
  background: var(--tx-warning-soft);
}
.tx-filter-chip__close {
  width: 18px;
  height: 18px;
  color: var(--tx-text-secondary);
  transition: color 140ms ease, background-color 140ms ease;
}
.tx-filter-chip__close:hover {
  color: var(--tx-text);
  background: var(--tx-surface-sub);
}
</style>
