<template>
  <el-dialog v-model="visible" :title="title" width="min(960px, 96vw)" class="dialog-tall" append-to-body destroy-on-close>
    <div v-filter-scope class="admin-filter-surface flex flex-wrap items-center gap-2 mb-2">
      <el-input v-model="keyword" :placeholder="searchPlaceholder" :aria-label="searchPlaceholder" clearable class="!field-w-64 max-w-full" @input="scheduleSearch" @keyup.enter="search" @clear="search" />
      <slot name="filters" :search="search" :loading="loading" />
      <el-button type="primary" :loading="loading" @click="search">搜索</el-button>
      <el-button :disabled="loading" @click="reset">重置</el-button>
    </div>
    <el-alert v-if="error" :title="error" type="error" :closable="false" class="mb-2" />
    <div class="flex flex-wrap items-center gap-2 my-1">
      <Pagination v-model:page="page" v-model:limit="pageSize" :total="total" :storage-key="storageKey" :jumper="false" :auto-scroll="false" @pagination="refresh()" />
      <span class="text-sm text-t-muted">点击一行直接选择</span>
    </div>
    <VirtualTable :data="rows" row-key="id" :fit="false" height="100%" border highlight-current-row class="cursor-pointer" v-loading="loading" :row-attrs="rowAttrs" @row-click="clickRow" @row-keydown="keyRow" @sort-change="sortChanged">
      <slot />
      <VirtualTableColumn label="操作" width="90" align="left" class-name="table-action-cell">
        <template #default="{ row }"><div class="table-action-row"><button type="button" :class="btn({ type: 'primary', plain: true, disabled: loading })" :disabled="loading" @click.stop="select(row)">选择</button></div></template>
      </VirtualTableColumn>
    </VirtualTable>
    <template #footer><el-button @click="visible = false">关闭</el-button></template>
  </el-dialog>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'

import Pagination from '@/admin/components/pagination/index.vue'
import VirtualTable from '@/admin/components/virtual_table.vue'
import VirtualTableColumn from '@/admin/components/virtual_table_column.vue'
import { useAppStore } from '@/admin/store/index.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'
import * as pagePref from '@/admin/libs/page_pref.js'

const props = defineProps({
  modelValue: Boolean,
  title: { type: String, required: true },
  loadOptions: { type: Function, required: true },
  storageKey: { type: String, required: true },
  searchPlaceholder: { type: String, default: '搜索名称' },
  resetOnOpen: { type: Boolean, default: true },
})
const emit = defineEmits(['update:modelValue', 'select', 'reset'])
const visible = computed({ get: () => props.modelValue, set: value => emit('update:modelValue', value) })
const appStore = useAppStore()
const { btn } = useTablePopper(computed(() => appStore.size))
const rows = ref([]), loading = ref(false), error = ref(''), keyword = ref('')
const page = ref(1), pageSize = ref(pagePref.initPageSize(props.storageKey, 100)), total = ref(0)
const sort = ref({})
let generation = 0, timer = null, selected = false, scheduled = null
const cancelSearch = () => { clearTimeout(timer); timer = null }
const load = async () => {
  if (!visible.value) return
  cancelSearch()
  const current = ++generation
  loading.value = true; error.value = ''
  try {
    const result = await props.loadOptions({ keyword: keyword.value.trim(), pageNum: page.value, pageSize: pageSize.value, ...sort.value })
    if (current !== generation || !visible.value) return
    rows.value = result.rows; total.value = result.total
  } catch (caught) {
    console.error('[单选列表]', props.title, caught)
    if (current !== generation || !visible.value) return
    rows.value = []; total.value = 0; error.value = caught.message || '读取失败，请重试搜索'
  } finally {
    if (current === generation) loading.value = false
  }
}
const refresh = () => {
  if (!scheduled) scheduled = nextTick().then(() => { scheduled = null; return load() })
  return scheduled
}
const search = () => { page.value = 1; return refresh() }
const scheduleSearch = () => {
  cancelSearch(); ++generation; loading.value = true
  timer = setTimeout(search, 200)
}
const reset = () => { keyword.value = ''; emit('reset'); return search() }
const sortChanged = ({ prop, order }) => { sort.value = order ? { orderByColumn: prop, isAsc: order === 'ascending' ? 'asc' : 'desc' } : {}; return search() }
const select = row => {
  if (loading.value || selected || !visible.value) return
  selected = true
  emit('select', row)
  visible.value = false
}
const clickRow = (row, _column, event) => {
  if (window.getSelection()?.toString() || event.target.closest('button, a, input, textarea, [role="button"]')) return
  select(row)
}
const rowAttrs = () => ({ tabindex: 0 })
const keyRow = (row, event) => {
  if (event.target !== event.currentTarget || !['Enter', ' '].includes(event.key)) return
  event.preventDefault(); select(row)
}
watch(visible, open => {
  cancelSearch(); ++generation; loading.value = false
  if (!open) return
  selected = false
  if (props.resetOnOpen) { keyword.value = ''; page.value = 1; sort.value = {}; rows.value = []; total.value = 0; emit('reset') }
  void refresh()
}, { immediate: true })
onBeforeUnmount(() => { cancelSearch(); ++generation })
</script>
