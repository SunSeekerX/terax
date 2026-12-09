<!-- 弹窗/页签内左侧导航: 桌面纵向 admin-business-nav, 移动端 dialog-mobile-tabs 横滑 chip.
     与共享 side_tab_nav 的区别: 不带浮动按钮/抽屉/配置模式, 只做弹窗内分区切换.
     items: [{ key, label, icon?(组件), color?(圆点色), dirty?, children?: [{ key, label, color?, dirty? }] }]
     父项在自身或任一子项选中时高亮; 移动端把父子拍平成一行 chip. -->
<template>
  <nav v-if="isMobile && mobileTabs" :aria-label="ariaLabel" class="dialog-mobile-tabs flex gap-2 overflow-x-auto pb-1 shrink-0">
    <button
      v-for="item in flatItems"
      :key="item.key"
      type="button"
      class="border-0 shrink-0 whitespace-nowrap px-3 py-1.5 rounded-full text-sm cursor-pointer select-none transition-all duration-150 inline-flex items-center gap-1"
      :class="modelValue === item.key ? 'bg-[var(--t-color-primary)] text-white shadow-sm' : 'bg-t-surface-alt text-t-secondary hover:text-t'"
      :aria-current="modelValue === item.key ? 'page' : undefined"
      @click="select(item.key)"
    >
      <el-icon v-if="item.icon" :size="14"><component :is="item.icon" /></el-icon>
      <span v-else-if="item.color" class="w-1.5 h-1.5 rounded-full shrink-0" :style="{ backgroundColor: item.color }"></span>
      <slot name="label" :item="item">{{ item.label }}</slot>
      <span v-if="item.dirty" class="text-xs" :class="modelValue === item.key ? 'text-white/90' : 'text-orange-500'">{{ dirtyText }}</span>
    </button>
  </nav>
  <nav v-else-if="!isMobile" :aria-label="ariaLabel" class="admin-business-nav shrink-0 min-h-0 overflow-y-auto border-r border-[var(--t-border)] pr-2 mr-4 space-y-1">
    <template v-for="item in items" :key="item.key">
      <button
        type="button"
        class="w-full border-0 py-1.5 px-3 text-left text-sm cursor-pointer select-none transition-all duration-150 rounded-md flex items-center gap-1.5"
        :class="isParentActive(item) ? 'text-[var(--t-color-primary)] font-medium bg-t-surface shadow-[inset_3px_0_0_var(--t-color-primary)] -mr-2 pr-5' : 'bg-transparent text-t-secondary hover:text-t hover:bg-t-surface/60'"
        :aria-current="modelValue === item.key ? 'page' : undefined"
        @click="select(item.key)"
      >
        <el-icon v-if="item.icon" :size="15" class="shrink-0"><component :is="item.icon" /></el-icon>
        <span v-else-if="item.color" class="w-1.5 h-1.5 rounded-full shrink-0" :style="{ backgroundColor: item.color }"></span>
        <span class="min-w-0 flex-1 truncate" :title="item.label"><slot name="label" :item="item">{{ item.label }}</slot></span>
        <span v-if="item.dirty" class="text-xs text-orange-500 shrink-0">{{ dirtyText }}</span>
      </button>
      <div v-if="item.children?.length" class="ml-2 mb-1 space-y-0.5 border-l border-[var(--t-border)] pl-1">
        <button
          v-for="child in item.children"
          :key="child.key"
          type="button"
          class="w-full border-0 px-2 py-1.5 text-left text-sm cursor-pointer rounded transition-colors duration-100 flex items-center gap-1.5"
          :class="modelValue === child.key ? 'text-[var(--t-color-primary)] font-medium bg-t-surface shadow-[inset_2px_0_0_var(--t-color-primary)]' : 'bg-transparent text-t-secondary hover:text-t hover:bg-t-surface/60'"
          :aria-current="modelValue === child.key ? 'page' : undefined"
          @click="select(child.key)"
        >
          <span v-if="child.color" class="w-1.5 h-1.5 rounded-full shrink-0" :style="{ backgroundColor: child.color }"></span>
          <span class="min-w-0 flex-1 truncate" :title="child.label"><slot name="label" :item="child">{{ child.label }}</slot></span>
          <span v-if="child.dirty" class="text-xs text-orange-500 shrink-0">{{ dirtyText }}</span>
        </button>
      </div>
    </template>
  </nav>
</template>

<script setup>
import { computed } from 'vue'

import { useMobile } from '@/admin/libs/composables.js'

const props = defineProps({
  modelValue: { type: String, default: '' },
  items: { type: Array, required: true },
  // 移动端是否渲染横滑 chip; 传 false 时移动端不渲染导航, 由调用方自行安排
  mobileTabs: { type: Boolean, default: true },
  ariaLabel: { type: String, default: '分区导航' },
  dirtyText: { type: String, default: '未保存' },
})
const emit = defineEmits(['update:modelValue', 'select'])
const { isMobile } = useMobile()

const flatItems = computed(() => props.items.flatMap((item) => [item, ...(item.children ?? [])]))
const isParentActive = (item) => props.modelValue === item.key || (item.children ?? []).some((child) => child.key === props.modelValue)
const select = (key) => {
  emit('update:modelValue', key)
  emit('select', key)
}
</script>
