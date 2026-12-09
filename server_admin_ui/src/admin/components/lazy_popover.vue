<template>
  <div ref="reference" class="min-w-0" data-table-popover-trigger role="button" :tabindex="disabled ? -1 : 0" :aria-expanded="visible" :aria-disabled="disabled" aria-haspopup="dialog" :aria-controls="popupId" @click="toggle" @keydown.enter.prevent="toggle" @keydown.space.prevent="toggle">
    <slot name="reference" />
  </div>
  <el-popover v-if="mounted" v-bind="attrs" :virtual-ref="virtualReference" virtual-triggering :visible="visible" :persistent="false" :disabled="disabled" @after-leave="unmount">
    <div :id="popupId" ref="content" role="dialog"><slot /></div>
  </el-popover>
</template>

<script setup>
import { computed, ref, useAttrs, useId, watch } from 'vue'

defineOptions({ inheritAttrs: false })
const props = defineProps({ disabled: Boolean })
const attrs = useAttrs()
const reference = ref(null)
const content = ref(null)
const popupId = useId()
const mounted = ref(false)
const visible = ref(false)
// Controlled virtual positioning leaves the trigger's keyboard and ARIA state with this component.
const virtualReference = computed(() => ({ contextElement: reference.value, getBoundingClientRect: () => reference.value.getBoundingClientRect() }))
const toggle = () => { if (!props.disabled) { mounted.value = true; visible.value = !visible.value } }
const unmount = () => { if (!visible.value) mounted.value = false }
watch(visible, (value, _previous, cleanup) => {
  if (!value) return
  const outside = event => { if (!reference.value.contains(event.target) && !content.value?.contains(event.target)) visible.value = false }
  const escape = event => {
    if (event.key !== 'Escape') return
    visible.value = false
    reference.value.focus()
    event.stopPropagation()
  }
  document.addEventListener('pointerdown', outside)
  document.addEventListener('keydown', escape)
  cleanup(() => { document.removeEventListener('pointerdown', outside); document.removeEventListener('keydown', escape) })
}, { flush: 'sync' })
</script>
