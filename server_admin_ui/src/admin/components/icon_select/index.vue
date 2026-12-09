<template>
  <el-dialog v-model="visible" title="选择图标" width="68%" class="dialog-tall" append-to-body destroy-on-close>
    <el-input v-model="keyword" placeholder="搜索图标名称(当前分类内)" clearable class="mb-3" />
    <el-tabs v-model="activeSet" class="mb-2">
      <el-tab-pane
        v-for="set in ICON_SETS"
        :key="set.prefix"
        :label="`${set.label} (${set.total})`"
        :name="set.prefix"
      />
    </el-tabs>
    <div v-loading="loading" ref="gridRef" class="flex-1 min-h-0 overflow-auto flex flex-wrap content-start">
      <div
        v-for="name in shownNames"
        :key="name"
        class="icon-cell flex flex-col items-center justify-center gap-1 w-[136px] h-[74px] p-1 rounded cursor-pointer overflow-hidden hover:bg-t-hover"
        :class="{ 'bg-t-active': activeIcon === iconValue(name) }"
        :title="name"
        @click="select(name)"
      >
        <Icon v-if="currentSet.type === 'iconify'" class="text-[22px]" :icon="`${activeSet}:${name}`" />
        <svg-icon v-else :icon-class="name" style="width: 22px; height: 22px" />
        <span class="w-full line-clamp-2 break-all text-center text-sm leading-tight">{{ name }}</span>
      </div>
      <div v-if="loadError" class="w-full flex items-center justify-center gap-2 py-6">
        <span class="text-t-danger">{{ loadError }}</span>
        <el-button @click="loadCurrentSet">重新加载</el-button>
      </div>
      <p v-else-if="!loading && !filteredNames.length" class="w-full text-center text-sm text-t-muted py-6">无匹配图标</p>
    </div>
    <!-- 图标网格专用挡位, 非业务列表分页, 不记忆; 切挡位由组件回第 1 页 -->
    <Pagination
      v-if="filteredNames.length"
      v-model:page="currentPage"
      v-model:limit="pageSize"
      :total="filteredNames.length"
      :page-sizes="[60, 120, 240, 480]"
      :auto-scroll="false"
      @pagination="scrollToTop"
    />
  </el-dialog>
</template>

<script setup>
import { Icon } from '@iconify/vue'

import Pagination from '@/admin/components/pagination/index.vue'
import { ICON_SETS, loadIconSetApi } from './icon_sets.js'

defineProps({
  activeIcon: { type: String, default: '' },
})
const emit = defineEmits(['selected'])

const PAGE = 120

const visible = ref(false)
const keyword = ref('')
const activeSet = ref(ICON_SETS[0].prefix)
const currentPage = ref(1)
const pageSize = ref(PAGE)
const gridRef = ref(null)
const names = shallowRef([])
const loading = ref(false)
const loadError = ref('')

const currentSet = computed(() => ICON_SETS.find((set) => set.prefix === activeSet.value))
const filteredNames = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return kw ? names.value.filter((name) => name.includes(kw)) : names.value
})
const shownNames = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return filteredNames.value.slice(start, start + pageSize.value)
})

// 切分类或改搜索词时回到第一页并滚回顶部
watch([activeSet, keyword], () => {
  currentPage.value = 1
  scrollToTop()
})

const scrollToTop = () => {
  if (gridRef.value) {
    gridRef.value.scrollTop = 0
    gridRef.value.scrollLeft = 0
  }
}

const loadCurrentSet = async () => {
  const set = currentSet.value
  names.value = []
  loadError.value = ''
  loading.value = set.type === 'iconify'
  if (set.type === 'svg') {
    names.value = set.names
    return
  }
  try {
    const json = await loadIconSetApi(set.prefix)
    if (currentSet.value === set) names.value = Object.keys(json.icons)
  } catch (error) {
    if (currentSet.value === set) loadError.value = error.message
  } finally {
    if (currentSet.value === set) loading.value = false
  }
}

watch([visible, activeSet], () => {
  if (visible.value) loadCurrentSet()
})

// iconify 集合存 prefix:name; 本地 svg 存 svg:name 专用前缀, 防止纯名被 menu_icon 的 ICON_MAP 劫持成 lucide
const iconValue = (name) => (currentSet.value.type === 'svg' ? `svg:${name}` : `${activeSet.value}:${name}`)
const select = (name) => {
  emit('selected', iconValue(name))
  visible.value = false
}
const open = () => {
  keyword.value = ''
  activeSet.value = ICON_SETS[0].prefix
  currentPage.value = 1
  visible.value = true
}

defineExpose({ open })
</script>

<style scoped>
.icon-cell {
  content-visibility: auto;
  contain-intrinsic-size: 136px 74px;
}
</style>
