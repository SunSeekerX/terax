<template>
  <div v-if="rows.length" class="mb-2 flex min-w-0 flex-wrap items-center gap-1" role="status" aria-live="polite">
    <span class="text-t-secondary">{{ title }}</span>
    <el-progress v-if="running" :percentage="progress" :show-text="false" class="w-24 max-w-full" />
    <span class="tabular-nums" :class="counts.error || counts.unknown ? 'text-[var(--el-color-warning)]' : 'text-t-muted'">{{ summary }}</span>
    <el-button plain @click="openDetails">查看结果</el-button>
  </div>
  <el-dialog v-model="detailsVisible" :title="title" width="min(920px, 96vw)" class="dialog-tall" append-to-body :before-close="close">
    <div class="dialog-fill">
      <el-progress :percentage="progress" :status="running ? undefined : rows.some((row) => row.status === 'error' || row.status === 'unknown') ? 'warning' : 'success'" class="mb-3" />
      <div class="flex flex-wrap items-center gap-3 mb-3">
        <span>总数 {{ rows.length }}</span>
        <span v-for="(label, status) in labels" :key="status">{{ label }} {{ rows.filter((row) => row.status === status).length }}</span>
        <el-select v-model="statusFilter" filterable clearable value-on-clear="" placeholder="全部结果" class="!field-w-36">
          <el-option v-for="(label, status) in labels" :key="status" :value="status" :label="label" />
        </el-select>
      </div>
      <VirtualTable :data="visibleRows" row-key="id" height="100%" border class="flex-1 min-h-0">
        <VirtualTableColumn label="ID" width="100"><template #default="{ row }"><CopyText :value="row.id" /></template></VirtualTableColumn>
        <VirtualTableColumn label="名称" min-width="180"><template #default="{ row }"><CopyText :value="row.name" placeholder="未命名" /></template></VirtualTableColumn>
        <VirtualTableColumn label="结果" width="100"><template #default="{ row }"><span :class="row.status === 'error' ? 'text-red-500' : row.status === 'success' ? 'text-green-600' : 'text-t-muted'">{{ labels[row.status] }}</span></template></VirtualTableColumn>
        <VirtualTableColumn label="详情" min-width="360"><template #default="{ row }"><CopyText :value="row.message" /></template></VirtualTableColumn>
      </VirtualTable>
    </div>
    <template #footer>
      <el-button @click="copyResults">复制结果</el-button>
      <el-button type="primary" :loading="running" :disabled="running || !rows.some((row) => row.status === 'error')" @click="emit('retry')">仅重试失败项</el-button>
      <el-button @click="close">关闭</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue'

import { ElMessage } from 'element-plus'

import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { copyTextToClipboard, getClipboardFailureMessage } from '@/shared/libs/clipboard.js'
import CopyText from '@/admin/components/copy_text/index.vue'

const props = defineProps({ title: String, rows: { type: Array, default: () => [] }, running: Boolean })
const visible = defineModel('visible', { type: Boolean })
const emit = defineEmits(['retry'])
const detailsVisible = ref(false)
const statusFilter = ref('')
const labels = { pending: '未提交', running: '执行中', success: '成功', error: '失败', skipped: '跳过', unknown: '结果未确认' }
const counts = computed(() => {
  const result = { pending: 0, running: 0, success: 0, error: 0, skipped: 0, unknown: 0 }
  for (const row of props.rows) result[row.status]++
  return result
})
const summary = computed(() => [
  props.running ? `执行中 ${props.rows.length - counts.value.pending - counts.value.running}/${props.rows.length}` : `共 ${props.rows.length} 项`,
  ...['success', 'error', 'unknown', 'skipped', 'pending'].filter((status) => counts.value[status]).map((status) => `${labels[status]} ${counts.value[status]}`),
].join(', '))
const progress = computed(() => props.rows.length ? Math.round(props.rows.filter((row) => !['pending', 'running'].includes(row.status)).length * 100 / props.rows.length) : 0)
const visibleRows = computed(() => props.rows.filter((row) => !statusFilter.value || row.status === statusFilter.value))
const openDetails = () => { detailsVisible.value = true }
defineExpose({ openDetails })
const close = () => { detailsVisible.value = false }
const copyResults = async () => {
  try {
    await copyTextToClipboard(JSON.stringify(props.rows.map(({ id, name, status, message }) => ({ id, name, status: labels[status], message })), null, 2))
    ElMessage.success('已复制')
  } catch (error) {
    console.error(error)
    ElMessage.error(getClipboardFailureMessage('复制失败', error))
  }
}
watch(() => props.rows, () => { detailsVisible.value = false; statusFilter.value = '' })
watch(detailsVisible, (open) => { if (open) statusFilter.value = '' })
watch(visible, (open) => { if (!open) detailsVisible.value = false })
watch(() => props.running, (running, wasRunning) => {
  if (running || !wasRunning || !props.rows.length) return
  const warning = counts.value.error || counts.value.unknown || counts.value.pending
  ElMessage({ type: warning ? 'warning' : 'success', message: `${props.title}: ${summary.value}${warning ? ',可点查看结果核对明细' : ''}`, duration: warning ? 8000 : 3000, showClose: true })
}, { flush: 'sync' })
</script>
