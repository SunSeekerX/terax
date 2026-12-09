<template>
  <div class="app-container flex flex-col gap-2 md:h-full md:min-h-0" style="height: calc(100dvh - var(--admin-header-height))">
    <div class="shrink-0 flex flex-wrap items-center gap-2 rounded-lg border border-solid border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-blank)] px-3 py-2">
      <el-input v-model="notes" placeholder="发版备注 (如: 新增 RTX 5090 / 4090 48G 魔改档案)" class="!w-[340px]" />
      <el-button type="primary" :loading="building" @click="handleBuild">构建新版离线包 (.json.zst)</el-button>
      <el-button :loading="loading" @click="fetchList">刷新</el-button>
      <el-tag v-if="dirty" type="warning" class="ml-auto">检测到硬件库有新变更，建议构建新版快照</el-tag>
    </div>
    <div class="flex-1 min-h-0">
      <VirtualTable v-loading="loading" :data="rows" row-key="version" border height="100%">
        <VirtualTableColumn label="版本号" prop="version" width="180" sortable>
          <template #default="{ row }"><CopyText :value="row.version" class="font-mono" /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="文件名" prop="fileName" min-width="240" sortable />
        <VirtualTableColumn label="硬件条目数" prop="itemCount" width="116" align="right" sortable semantic="count" />
        <VirtualTableColumn label="压缩体积" prop="sizeBytes" width="116" align="right" sortable semantic="duration">
          <template #default="{ row }"><span class="font-mono">{{ (row.sizeBytes / 1024).toFixed(1) }} KB</span></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="SHA-256" prop="sha256" min-width="200">
          <template #default="{ row }"><CopyText :value="row.sha256" class="font-mono text-xs" /></template>
        </VirtualTableColumn>
        <VirtualTableColumn label="备注" prop="notes" min-width="180" />
      </VirtualTable>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import CopyText from '@/admin/components/copy_text/index.vue'
import { listSnapshotsApi, buildSnapshotApi } from './api.js'

const loading = ref(false)
const building = ref(false)
const dirty = ref(false)
const notes = ref('')
const rows = ref([])

async function fetchList() {
  loading.value = true
  try {
    const res = await listSnapshotsApi()
    rows.value = res.data?.list || []
    dirty.value = Boolean(res.data?.dirty)
  } finally {
    loading.value = false
  }
}

async function handleBuild() {
  building.value = true
  try {
    await buildSnapshotApi(notes.value || '管理后台手动发布')
    ElMessage.success('离线快照包构建成功')
    notes.value = ''
    await fetchList()
  } finally {
    building.value = false
  }
}
onMounted(fetchList)
</script>
