<template>
  <div class="w-full">
    <div ref="hostRef" v-show="status === 'ready'" class="min-w-[300px] max-w-full min-h-[65px]" />

    <div
      v-if="status === 'loading'"
      class="flex items-center gap-2.5 rounded-md border border-dashed border-[var(--t-border)] bg-t-surface-alt px-3 h-[65px] text-xs text-t-secondary"
    >
      <span class="inline-block h-4 w-4 rounded-full border-2 border-current border-t-transparent animate-spin shrink-0" />
      <span>正在加载 Cloudflare Turnstile 人机验证…</span>
    </div>

    <div v-else-if="status === 'failed'" class="rounded-md border border-[var(--el-color-warning-light-5)] bg-[var(--el-color-warning-light-9)] p-2.5 text-xs space-y-2">
      <div class="text-[var(--el-color-warning-dark-2)]">人机验证组件加载失败，请检查网络后重新加载。</div>
      <el-button size="small" type="warning" plain @click="retry">重新加载验证</el-button>
    </div>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref, watch } from 'vue'

import { loadTurnstileScript, reloadTurnstileScript } from '@/shared/libs/turnstile_loader.js'

const props = defineProps({
  siteKey: { type: String, required: true },
  action: { type: String, default: '' },
})

const token = defineModel({ type: String, default: '' })

const status = ref('loading')
const hostRef = ref(null)
let widgetId = null
let destroyed = false

const render = (turnstile) => {
  if (destroyed || !hostRef.value) return
  if (widgetId != null) {
    token.value = ''
    turnstile.reset(widgetId)
    status.value = 'ready'
    return
  }
  const opts = {
    sitekey: props.siteKey,
    callback: (tk) => {
      token.value = tk
    },
    'expired-callback': () => {
      token.value = ''
    },
    'error-callback': () => {
      token.value = ''
      if (!destroyed) status.value = 'failed'
    },
  }
  if (props.action) opts.action = props.action
  widgetId = turnstile.render(hostRef.value, opts)
  status.value = 'ready'
}

const boot = (loader) => {
  status.value = 'loading'
  loader()
    .then((turnstile) => render(turnstile))
    .catch(() => {
      if (!destroyed) status.value = 'failed'
    })
}

const retry = () => boot(reloadTurnstileScript)

const reset = () => {
  if (widgetId != null && window.turnstile) {
    token.value = ''
    window.turnstile.reset(widgetId)
  }
}

defineExpose({ reset })

onMounted(() => {
  if (props.siteKey) boot(loadTurnstileScript)
})

watch(
  () => props.siteKey,
  (val, old) => {
    if (val && val !== old) boot(loadTurnstileScript)
  },
)

onUnmounted(() => {
  destroyed = true
  token.value = ''
  if (widgetId != null) window.turnstile?.remove(widgetId)
})
</script>
