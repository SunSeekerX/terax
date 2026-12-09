<template>
  <div @click="toggleClick">
    <i
      class="inline-block align-middle transition-transform"
      :style="{ width: 'var(--admin-navbar-hamburger-icon-size)', height: 'var(--admin-navbar-hamburger-icon-size)' }"
      :class="[isActive ? 'i-lucide-panel-left-close' : 'i-lucide-panel-left-open']"
    />
  </div>
</template>

<script setup>
defineProps({
  isActive: {
    type: Boolean,
    default: false,
  },
})

const emit = defineEmits()
const toggleClick = () => {
  emit('toggleClick')
}
</script>
