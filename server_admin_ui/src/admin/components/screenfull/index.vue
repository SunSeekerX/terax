<template>
  <div>
    <Icon :icon="isFullscreen ? 'lucide:minimize' : 'lucide:maximize'" @click="toggle" />
  </div>
</template>

<script setup>
import { useFullscreen } from '@vueuse/core'

const { isFullscreen, toggle } = useFullscreen()
</script>
