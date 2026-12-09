<template>
  <div class="app-container flex flex-col gap-2 md:h-full md:min-h-0" style="height: calc(100dvh - var(--admin-header-height))">
    <div class="shrink-0 flex items-center justify-between rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-2">
      <div class="flex items-center gap-2">
        <el-select v-model="taskType" placeholder="全部任务" clearable class="!w-[150px]" @change="fetchList">
          <el-option label="LLM 大语言模型" value="llm" />
          <el-option label="AI 生图" value="image" />
          <el-option label="AI 视频生成" value="video" />
        </el-select>
        <el-button type="primary" :loading="loading" @click="fetchList">刷新</el-button>
      </div>
      <span class="text-xs tabular-nums">共 <b class="text-blue-600">{{ rows.length }}</b> 个预设模型</span>
    </div>
    <div class="flex-1 min-h-0">
      <VirtualTable v-loading="loading" :data="rows" row-key="slug" border height="100%">
        <VirtualTableColumn label="模型名" prop="name" min-width="220" sortable />
        <VirtualTableColumn label="任务" prop="taskType" width="96" sortable />
        <VirtualTableColumn label="总参(B)" prop="paramsBillions" width="102" align="right" sortable semantic="count" />
        <VirtualTableColumn label="激活参(B)" prop="activeBillions" width="106" align="right" sortable semantic="count" />
        <VirtualTableColumn label="最低显存(GB)" prop="minVramGb" width="128" align="right" sortable semantic="duration" />
        <VirtualTableColumn label="参考说明" prop="referenceNotes" min-width="260" />
      </VirtualTable>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { listAIModelsApi } from './api.js'

const loading = ref(false)
const taskType = ref('')
const rows = ref([])

async function fetchList() {
  loading.value = true
  try {
    const res = await listAIModelsApi({ taskType: taskType.value })
    rows.value = res.data?.list || []
  } finally {
    loading.value = false
  }
}
onMounted(fetchList)
</script>
