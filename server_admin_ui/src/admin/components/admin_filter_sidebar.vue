<template>
  <div
    role="region"
    aria-label="分类筛选"
    class="admin-filter-sidebar shrink-0 min-w-0 min-h-0 flex flex-col rounded-lg bg-t-surface-alt text-xs"
    :class="isMobile ? 'w-full' : 'w-56'"
    :style="!isMobile && maxHeight ? { height: `${maxHeight}px`, maxHeight: `${maxHeight}px` } : undefined"
  >
    <div class="min-h-0 overflow-y-auto overscroll-contain p-2 space-y-3" :class="isMobile ? 'max-h-64' : 'flex-1'">
      <section v-for="section in visibleSections" :key="section.key" class="space-y-1.5" :aria-label="section.label">
        <div class="px-1 font-semibold text-t-secondary">{{ section.label }}</div>
        <el-input
          v-if="section.searchable"
          v-model="keywords[section.key]"
          clearable
          :placeholder="`搜索${section.label}`"
          :aria-label="`搜索${section.label}`"
          class="!w-full"
        />
        <div class="flex gap-1" :class="isMobile ? 'flex-wrap' : 'flex-col'">
          <button
            v-for="option in section.options"
            :key="String(option.value ?? '')"
            type="button"
            class="flex items-center gap-2 text-left px-2 py-1.5 rounded border-0 cursor-pointer leading-normal focus-visible:outline-2 focus-visible:outline-[var(--t-color-primary)]"
            :class="isSelected(section.value, option.value)
              ? 'bg-[var(--el-color-primary-light-9)] text-[var(--el-color-primary)] font-semibold'
              : 'bg-transparent text-t-secondary hover:bg-t-surface'"
            :aria-pressed="isSelected(section.value, option.value)"
            @click="selectOption(section, option)"
          >
            <span class="min-w-0 break-words [overflow-wrap:anywhere]">{{ option.label }}</span>
            <span v-if="option.count != null" class="ml-auto shrink-0 font-mono tabular-nums table-value-count">{{ option.count }}</span>
          </button>
        </div>
      </section>
      <slot />
    </div>
  </div>
</template>

<script setup>
import { computed, reactive } from 'vue'

const props = defineProps({
  sections: { type: Array, required: true },
  isMobile: { type: Boolean, default: false },
  maxHeight: { type: Number, default: 0 },
})
const emit = defineEmits(['change'])
const keywords = reactive({})
const visibleSections = computed(() => props.sections.map((section) => {
  const keyword = (keywords[section.key] || '').trim().toLowerCase()
  return {
    ...section,
    options: keyword
      ? section.options.filter((option, index) => index === 0 || option.label.toLowerCase().includes(keyword))
      : section.options,
  }
}))
const isSelected = (value, option) => String(value ?? '') === String(option ?? '')
const selectOption = (section, option) => {
  if (!isSelected(section.value, option.value)) emit('change', section.key, option.value)
}
</script>
