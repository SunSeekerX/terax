<template>
  <div :class="{ hidden: hidden }" class="pagination-container bg-[var(--admin-bg-surface)]">
    <el-pagination
      :background="background"
      v-model:current-page="currentPage"
      v-model:page-size="pageSize"
      :layout="effectiveLayout"
      :page-sizes="effectivePageSizes"
      :pager-count="effectivePagerCount"
      :total="total"
      :disabled="disabled"
      @size-change="handleSizeChange"
      @current-change="handleCurrentChange"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue'

import { useMobile } from '@/admin/libs/composables.js'
import * as pagePref from '@/admin/libs/page_pref.js'

const props = defineProps({
  total: {
    required: true,
    type: Number,
  },
  page: {
    type: Number,
    default: 1,
  },
  limit: {
    type: Number,
    default: 100,
  },
  // 不传则用系统配置的挡位列表(page_pref.pageSizes)
  pageSizes: {
    type: Array,
    default: null,
  },
  // 分页位置唯一 key,传了则切换挡位后按 key 记忆(页面初始化用 pagePref.initPageSize 取记忆值)
  storageKey: {
    type: String,
    default: null,
  },
  // 不传则随 appStore.device: 移动端 5, 桌面 7
  pagerCount: {
    type: Number,
    default: null,
  },
  layout: {
    type: String,
    default: 'total, sizes, prev, pager, next, jumper',
  },
  // 为 false 时从 layout 去掉 jumper(弹窗/紧凑列表)
  jumper: {
    type: Boolean,
    default: true,
  },
  background: {
    type: Boolean,
    default: true,
  },
  // 翻页后滚回页面顶部; 表格内部滚动的列表传 false
  autoScroll: {
    type: Boolean,
    default: true,
  },
  hidden: {
    type: Boolean,
    default: false,
  },
  disabled: {
    type: Boolean,
    default: false,
  },
})

// pagination 事件在页码或挡位变化后各触发一次, 挡位变化回第 1 页, 调用方只需在此处查询一次
const emit = defineEmits(['update:page', 'update:limit', 'pagination'])
const { isMobile } = useMobile()
const effectivePageSizes = computed(() => props.pageSizes ?? pagePref.pageSizes)
const effectivePagerCount = computed(() => props.pagerCount ?? (isMobile.value ? 5 : 7))
const effectiveLayout = computed(() =>
  props.jumper
    ? props.layout
    : props.layout
        .split(',')
        .map((part) => part.trim())
        .filter((part) => part && part !== 'jumper')
        .join(', '),
)
const currentPage = computed({
  get() {
    return props.page
  },
  set(val) {
    emit('update:page', val)
  },
})
const pageSize = computed({
  get() {
    return props.limit
  },
  set(val) {
    emit('update:limit', val)
  },
})
// 滚动元素随布局不同, documentElement 与 body 一并平滑回顶
const afterChange = () => {
  if (!props.autoScroll) return
  document.documentElement.scrollTo({ top: 0, behavior: 'smooth' })
  document.body.scrollTo({ top: 0, behavior: 'smooth' })
}
const handleSizeChange = (val) => {
  if (props.storageKey) pagePref.savePageSize(props.storageKey, val)
  // DEC_20260611_160039 切换挡位回第 1 页并只查询一次
  currentPage.value = 1
  emit('pagination', { page: 1, limit: val })
  afterChange()
}
const handleCurrentChange = (val) => {
  emit('pagination', { page: val, limit: pageSize.value })
  afterChange()
}
</script>
