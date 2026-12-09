<template>
  <div class="app-container flex flex-col gap-2 md:h-full md:min-h-0" style="height: calc(100dvh - var(--admin-header-height))">
    <div class="shrink-0 flex items-center justify-between rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-2">
      <el-button type="primary" :loading="loading" @click="fetchList">刷新游戏基准</el-button>
      <span class="text-xs tabular-nums">共 <b class="text-blue-600">{{ rows.length }}</b> 款游戏预设</span>
    </div>
    <div class="flex-1 min-h-0">
      <VirtualTable v-loading="loading" :data="rows" row-key="slug" border height="100%">
        <VirtualTableColumn label="游戏" prop="name" min-width="220" sortable />
        <VirtualTableColumn label="平台" prop="platform" width="96" sortable />
        <VirtualTableColumn label="类型" prop="genre" width="126" sortable />
        <VirtualTableColumn label="1080P/2K/4K 显存(GB)" width="180" semantic="duration">
          <template #default="{ row }">
            <span class="font-mono">{{ row.vram1080pGb }} / {{ row.vram1440pGb }} / {{ row.vram2160pGb }}</span>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="说明" prop="notes" min-width="260" />
      </VirtualTable>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { listGamesApi } from './api.js'

const loading = ref(false)
const rows = ref([])
async function fetchList() {
  loading.value = true
  try {
    const res = await listGamesApi()
    rows.value = res.data?.list || []
  } finally {
    loading.value = false
  }
}
onMounted(fetchList)
</script>
