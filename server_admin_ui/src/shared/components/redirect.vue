<template>
  <div></div>
</template>

<script setup>
import { useRoute, useRouter } from 'vue-router'

const route = useRoute()
const router = useRouter()
const { params, query } = route
const rawPath = Array.isArray(params.path) ? params.path.join('/') : String(params.path ?? '')
const normalized = ('/' + rawPath.replace(/^\/+/, '')).replace(/\\+/g, '/')
const hasControlChars = (str) => {
  for (let i = 0; i < str.length; i++) {
    const code = str.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) return true
  }
  return false
}
const safePath =
  !normalized.startsWith('//') &&
  !hasControlChars(normalized) &&
  !/^\/(?:https?:|javascript:|data:)/i.test(normalized)
    ? normalized
    : '/'

router.replace({ path: safePath, query })
</script>
