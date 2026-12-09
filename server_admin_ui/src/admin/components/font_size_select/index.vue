<template>
  <div class="inline-flex items-center">
    <el-dropdown trigger="click" placement="bottom-end" @command="handleSetFontSize">
      <button
        type="button"
        class="inline-flex items-center gap-1 border-0 bg-transparent p-0 text-sm text-t-secondary cursor-pointer whitespace-nowrap"
        :aria-label="`基准字号 ${appStore.baseFontSize}px`"
      >
        <span v-if="!compact">字号</span>
        <span class="font-mono">{{ appStore.baseFontSize }}px</span>
        <el-icon :size="12"><ArrowDown /></el-icon>
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            v-for="fontSize in ADMIN_BASE_FONT_SIZES"
            :key="fontSize"
            :command="fontSize"
            :disabled="appStore.baseFontSize === fontSize"
          >
            {{ fontSize }}px{{ fontSize === DEFAULT_ADMIN_BASE_FONT_SIZE ? ' (默认)' : '' }}
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>
  </div>
</template>

<script setup>
import { useAppStore, ADMIN_BASE_FONT_SIZES, DEFAULT_ADMIN_BASE_FONT_SIZE } from '@/admin/store/index.js'

defineProps({ compact: Boolean })

const appStore = useAppStore()
const handleSetFontSize = (size) => appStore.setBaseFontSize(size)
</script>
