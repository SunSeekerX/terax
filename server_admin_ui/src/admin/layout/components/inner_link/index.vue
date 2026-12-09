<template>
  <div :style="'height:' + height">
    <iframe
      v-if="resolvedTarget.src"
      :id="iframeId"
      style="width: 100%; height: 100%"
      :src="resolvedTarget.src"
      :sandbox="resolvedTarget.sandbox"
      referrerpolicy="no-referrer"
      frameborder="no"
    ></iframe>
    <div v-else class="flex h-full items-center justify-center text-sm text-[var(--el-text-color-secondary)]">
      当前链接协议不受支持，已阻止内嵌加载
    </div>
  </div>
</template>

<script setup>
import { env } from '@/shared/libs/env.js'

const props = defineProps({
  src: {
    type: String,
    default: '/',
  },
  iframeId: {
    type: String,
  },
})

function hasControlChars(str) {
  for (let i = 0; i < str.length; i++) {
    const code = str.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) return true
  }
  return false
}

const resolvedTarget = computed(() => {
  const raw = String(props.src ?? '').trim()
  if (!raw || raw.startsWith('//') || raw.includes('\\') || hasControlChars(raw)) {
    return { src: '', sandbox: '' }
  }
  const currentOrigin = typeof location !== 'undefined' ? location.origin : 'https://terax.invalid'
  try {
    const parsed = raw.startsWith('/') ? new URL(raw, currentOrigin) : new URL(raw)
    if (raw.startsWith('/') && parsed.origin !== currentOrigin) {
      return { src: '', sandbox: '' }
    }
    const isSameOrigin = parsed.origin === currentOrigin
    if (!isSameOrigin) {
      if (parsed.protocol !== 'https:' && !(env.isDev && parsed.protocol === 'http:')) {
        return { src: '', sandbox: '' }
      }
      return {
        src: parsed.href,
        sandbox: 'allow-scripts allow-same-origin allow-forms allow-popups',
      }
    }
    // 同源 iframe 严禁同时授予 allow-scripts 与 allow-same-origin，防止沙箱逃逸访问父管理台 DOM
    return {
      src: parsed.pathname + parsed.search + parsed.hash,
      sandbox: 'allow-scripts allow-forms allow-popups',
    }
  } catch {
    return { src: '', sandbox: '' }
  }
})

const height = ref(document.documentElement.clientHeight - 94.5 + 'px')
</script>
