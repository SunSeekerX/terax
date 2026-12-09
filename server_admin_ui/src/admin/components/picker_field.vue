<template>
  <div class="picker-field flex items-center gap-1 min-w-0 max-w-full">
    <button type="button" :class="[btn({ plain: true, disabled }), '!ml-0 !justify-start flex-1 min-w-0 w-0 max-w-full']" :disabled="disabled" :title="label || placeholder" :aria-label="label || placeholder" aria-haspopup="dialog" @click="emit('open')">
      <span class="picker-field-label !block min-w-0 flex-1 truncate text-left">{{ label || placeholder }}</span>
      <span class="i-lucide-chevron-down shrink-0 ml-1" aria-hidden="true" />
    </button>
    <button v-if="clearable && label" type="button" :class="[btn({ plain: true, disabled }), '!ml-0 shrink-0']" :disabled="disabled" @click="emit('clear')">清除</button>
  </div>
</template>

<script setup>
import { computed } from 'vue'

import { useAppStore } from '@/admin/store/index.js'
import { useTablePopper } from '@/admin/libs/table_popper.js'

defineProps({ label: { type: String, default: '' }, placeholder: { type: String, default: '请选择' }, clearable: Boolean, disabled: Boolean })
const emit = defineEmits(['open', 'clear'])
const appStore = useAppStore()
const { btn } = useTablePopper(computed(() => appStore.size))
</script>
