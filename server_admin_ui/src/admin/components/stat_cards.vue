<!-- 统计卡片: 传 cards 时渲染 [{ label, value, color?, title? }] 卡片行; 不传 cards 时用默认 slot 放手写 admin-stat-card 的紧凑自适应网格 -->
<template>
  <div v-if="cards" class="grid grid-cols-2 gap-3 mb-4" :class="mdCols">
    <div v-for="card in cards" :key="card.label" class="admin-stat-card">
      <div class="text-xs text-t-muted mb-1" :title="card.title">{{ card.label }}</div>
      <div class="text-lg font-bold" :class="card.color">{{ card.value }}</div>
    </div>
  </div>
  <div v-else class="admin-stat-summary"><slot /></div>
</template>

<script setup>
defineProps({
  cards: { type: Array, default: null },
  mdCols: { type: String, default: 'md:grid-cols-4' },
})
</script>

<style scoped>
.admin-stat-summary { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 11rem), 1fr)); gap: 4px; align-items: stretch; }
.admin-stat-summary :deep(.admin-stat-card) { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; min-width: 0; padding: 6px 8px; text-align: left; }
.admin-stat-summary :deep(.admin-stat-label) { min-width: 0; max-width: 100%; overflow-wrap: anywhere; }
.admin-stat-summary :deep(.admin-stat-value) { min-width: 0; max-width: 100%; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
.admin-stat-summary :deep(.admin-stat-detail) { flex-basis: 100%; min-width: 0; overflow-wrap: anywhere; }
</style>
