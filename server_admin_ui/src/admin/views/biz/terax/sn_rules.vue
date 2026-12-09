<template>
  <div class="app-container flex flex-col gap-2 md:h-full md:min-h-0" style="height: calc(100dvh - var(--admin-header-height))">
    <div class="shrink-0 flex items-center justify-between rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-2">
      <el-button type="primary" :loading="loading" @click="fetchList">刷新 SN 规则</el-button>
      <span class="text-xs tabular-nums">已收录 <b class="text-blue-600">{{ rows.length }}</b> 条大厂规则</span>
    </div>
    <div class="flex-1 min-h-0">
      <VirtualTable v-loading="loading" :data="rows" row-key="id" border height="100%">
        <VirtualTableColumn label="品牌" prop="brand" width="116" sortable />
        <VirtualTableColumn label="规则名称" prop="ruleName" min-width="190" sortable />
        <VirtualTableColumn label="示例 SN" prop="exampleSn" width="210">
          <template #default="{ row }"><CopyText :value="row.exampleSn" class="font-mono text-xs" /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="个人送保" prop="personalRma" width="104" sortable>
          <template #default="{ row }">
            <el-tag :type="row.personalRma ? 'success' : 'info'">{{ row.personalRma ? '支持' : '否' }}</el-tag>
          </template>
        </VirtualTableColumn>
        <VirtualTableColumn label="说明" prop="notes" min-width="280" />
      </VirtualTable>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import { listSNRulesApi } from './api.js'

const loading = ref(false)
const rows = ref([])
async function fetchList() {
  loading.value = true
  try {
    const res = await listSNRulesApi()
    rows.value = res.data?.list || []
  } finally {
    loading.value = false
  }
}
onMounted(fetchList)
</script>
