<template>
  <span
    class="tx-brand-badge inline-flex items-center shrink-0 align-middle"
    :class="[
      variant === 'pill' ? 'tx-brand-pill' : 'tx-brand-plain',
      sizeClass,
    ]"
    :style="badgeVars"
    :title="meta.name"
  >
    <Icon
      v-if="meta.icon"
      :icon="meta.icon"
      class="tx-brand-icon shrink-0"
      :class="iconClass"
    />
    <span
      v-else
      class="tx-brand-mono shrink-0 inline-flex items-center justify-center font-extrabold leading-none"
      :class="monoClass"
    >
      {{ meta.short }}
    </span>
    <span v-if="!iconOnly" class="tx-brand-label truncate">{{ meta.name }}</span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { Icon } from '@iconify/vue'
import { resolveBrandMeta } from '../brandRegistry.js'

const props = defineProps({
  brand: { type: String, default: '' },
  variant: { type: String, default: 'pill' }, // 'pill' | 'plain'
  size: { type: String, default: 'sm' }, // 'xs' | 'sm' | 'md'
  iconOnly: { type: Boolean, default: false },
})

const meta = computed(() => resolveBrandMeta(props.brand))

const badgeVars = computed(() => ({
  '--brand-c-light': meta.value.color,
  '--brand-c-dark': meta.value.darkColor,
}))

const sizeClass = computed(() => {
  if (props.size === 'xs') return 'gap-1 text-[10.5px]'
  if (props.size === 'md') return 'gap-1.5 text-[12px]'
  return 'gap-1 text-[11px]'
})

const iconClass = computed(() => {
  if (props.size === 'xs') return 'w-3 h-3'
  if (props.size === 'md') return 'w-3.5 h-3.5'
  return 'w-3 h-3'
})

const monoClass = computed(() => {
  if (props.size === 'xs') return 'min-w-[14px] h-[14px] px-0.5 rounded-[3px] text-[8px]'
  if (props.size === 'md') return 'min-w-[18px] h-[18px] px-1 rounded-[4px] text-[9px]'
  return 'min-w-[16px] h-[16px] px-0.5 rounded-[3.5px] text-[8.5px]'
})
</script>

<style scoped>
.tx-brand-badge {
  --brand-c: var(--brand-c-light);
  color: var(--brand-c);
  font-weight: 600;
  line-height: 1.25;
}

:global(html[data-terax-theme='dark']) .tx-brand-badge {
  --brand-c: var(--brand-c-dark);
}

.tx-brand-pill {
  padding: 1.5px 6px 1.5px 5px;
  border-radius: 6px;
  background: color-mix(in srgb, var(--brand-c) 14%, transparent);
  border: 1px solid color-mix(in srgb, var(--brand-c) 34%, transparent);
}

.tx-brand-plain {
  padding: 0;
}

.tx-brand-mono {
  background: color-mix(in srgb, var(--brand-c) 22%, transparent);
  color: var(--brand-c);
  border: 1px solid color-mix(in srgb, var(--brand-c) 38%, transparent);
  letter-spacing: -0.02em;
}

.tx-brand-label {
  max-width: 120px;
}
</style>
