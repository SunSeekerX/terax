<template>
  <CopyText :value="display" :copy-value="value" :title="exact" class="monitor-number" :class="tableValueClass(kind === 'bytes' ? 'count' : kind, value)" nowrap />
</template>

<script setup>
import { computed } from 'vue'

import * as numbers from '@/shared/libs/number_format.js'
import { tableValueClass } from '@/shared/libs/table_value.js'
import CopyText from '@/admin/components/copy_text/index.vue'
import '@/shared/styles/table_value.css'

const props = defineProps({ value: { type: [String, Number], default: null }, kind: { type: String, default: 'count' } })
const formatters = { count: numbers.formatCount, bytes: numbers.formatBytes, duration: numbers.formatDuration }
const display = computed(() => props.value == null ? '' : formatters[props.kind](props.value))
const exact = computed(() => props.value == null ? '' : numbers.formatThousands(props.value) + ({ count: '', bytes: ' B', duration: ' ms' })[props.kind] + ', 点击复制原值')
</script>
