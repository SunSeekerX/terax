<script setup>
import { computed, ref } from 'vue'

import { iconSetErrors, retryFailedIconSetsApi } from './icon_sets.js'

const failed = computed(() => iconSetErrors.size > 0)
const retrying = ref(false)
const retry = async () => {
  retrying.value = true
  try {
    await retryFailedIconSetsApi()
  } finally {
    retrying.value = false
  }
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="failed"
      role="status"
      class="fixed bottom-4 left-1/2 -translate-x-1/2 z-[2100] max-w-[calc(100%-2rem)] flex items-center gap-2 px-3 py-2 rounded-lg border border-[var(--t-border)] bg-t-surface text-t shadow-lg"
    >
      <span class="whitespace-nowrap">部分图标未加载</span>
      <el-button :loading="retrying" @click="retry">重新加载图标</el-button>
    </div>
  </Teleport>
</template>
