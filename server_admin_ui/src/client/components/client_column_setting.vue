<!-- 用户端列显隐设置面板（适配 TeraX 主题与品类记忆） -->
<template>
  <div ref="containerRef" class="tx-col-setting">
    <button
      type="button"
      class="tx-btn-ghost !py-1 !px-2.5 text-xs"
      :class="{ 'is-customized': isCustomized }"
      title="自定义表格显示列"
      @click="toggle"
    >
      <Icon icon="lucide:columns-3" class="w-3.5 h-3.5 shrink-0" />
      <span>列设置</span>
      <span v-if="hiddenCount > 0" class="tx-mono text-[10.5px]" style="color: var(--tx-accent)">
        {{ visibleCount }}/{{ columns.length }}
      </span>
    </button>
    <Teleport to="body">
      <div v-if="isOpen" ref="panelRef" class="tx-col-setting-panel" :style="panelStyle">
        <div class="tx-col-setting-head">
          <span class="text-xs font-bold" style="color: var(--tx-text)">显示列 ({{ visibleCount }}/{{ columns.length }})</span>
          <div class="flex items-center gap-2">
            <button type="button" class="tx-col-setting-link" @click="showAll">全显</button>
            <button type="button" class="tx-col-setting-link" @click="reset">默认</button>
          </div>
        </div>
        <div class="tx-col-setting-options">
          <label
            v-for="col in columns"
            :key="col.key"
            class="tx-col-setting-option"
            :class="{ 'is-disabled': col.fixed }"
          >
            <input
              type="checkbox"
              :checked="isVisible(col.key)"
              :disabled="col.fixed"
              @change="toggleCol(col.key, $event.target.checked)"
            />
            <span class="truncate">{{ col.label }}</span>
            <span v-if="col.fixed" class="ml-auto text-[10px]" style="color: var(--tx-text-muted)">固定</span>
          </label>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Icon } from '@iconify/vue'

const props = defineProps({
  columns: { type: Array, required: true },
  storageKey: { type: String, default: '' },
})
const model = defineModel({ type: Array, default: () => [] })

const STORAGE_PREFIX = 'terax_client_cols:'
const allKeys = computed(() => props.columns.map((c) => c.key))
const defaultKeys = computed(() => props.columns.filter((c) => c.defaultVisible !== false).map((c) => c.key))
const visibleCount = computed(() => model.value.length)
const hiddenCount = computed(() => Math.max(0, props.columns.length - model.value.length))
const isCustomized = computed(() => {
  if (model.value.length !== defaultKeys.value.length) return true
  return defaultKeys.value.some((k, idx) => model.value[idx] !== k)
})

const isVisible = (key) => model.value.includes(key)

const commit = (keys) => {
  const set = new Set(keys)
  for (const col of props.columns) {
    if (col.fixed) set.add(col.key)
  }
  const ordered = allKeys.value.filter((k) => set.has(k))
  model.value = ordered
  if (props.storageKey) {
    try {
      localStorage.setItem(STORAGE_PREFIX + props.storageKey, JSON.stringify(ordered))
    } catch { /* ignore storage errors */ }
  }
}

const restoreFromStorage = () => {
  if (props.storageKey) {
    try {
      const raw = localStorage.getItem(STORAGE_PREFIX + props.storageKey)
      if (raw) {
        const saved = JSON.parse(raw)
        if (Array.isArray(saved) && saved.length) {
          const valid = new Set(allKeys.value)
          const set = new Set(saved.filter((k) => valid.has(k)))
          for (const col of props.columns) {
            if (col.fixed) set.add(col.key)
          }
          model.value = allKeys.value.filter((k) => set.has(k))
          return
        }
      }
    } catch { /* fallback default */ }
  }
  model.value = [...defaultKeys.value]
}

const toggleCol = (key, checked) => {
  const set = new Set(model.value)
  if (checked) set.add(key)
  else set.delete(key)
  commit([...set])
}

const showAll = () => commit([...allKeys.value])
const reset = () => commit([...defaultKeys.value])

const isOpen = ref(false)
const containerRef = ref(null)
const panelRef = ref(null)
const panelStyle = ref({})

const updatePanelPosition = () => {
  const rect = containerRef.value?.getBoundingClientRect()
  if (!rect) return
  const spaceBelow = Math.max(0, window.innerHeight - rect.bottom - 14)
  const spaceAbove = Math.max(0, rect.top - 14)
  const up = spaceBelow < 240 && spaceAbove > spaceBelow
  panelStyle.value = {
    position: 'fixed',
    right: `${Math.max(10, Math.min(window.innerWidth - 220, window.innerWidth - rect.right))}px`,
    maxWidth: 'calc(100vw - 20px)',
    maxHeight: `${up ? spaceAbove : spaceBelow}px`,
    ...(up
      ? { bottom: `${window.innerHeight - rect.top + 6}px`, top: 'auto' }
      : { top: `${rect.bottom + 6}px`, bottom: 'auto' }),
  }
}

const toggle = () => {
  if (isOpen.value) {
    isOpen.value = false
    return
  }
  updatePanelPosition()
  isOpen.value = true
}

const onPointerDownOutside = (e) => {
  if (!isOpen.value) return
  if (!containerRef.value?.contains(e.target) && !panelRef.value?.contains(e.target)) {
    isOpen.value = false
  }
}

watch(
  () => [props.storageKey, props.columns.map((c) => c.key).join(',')],
  () => restoreFromStorage(),
  { immediate: true },
)

onMounted(() => {
  document.addEventListener('pointerdown', onPointerDownOutside)
  window.addEventListener('resize', updatePanelPosition)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', onPointerDownOutside)
  window.removeEventListener('resize', updatePanelPosition)
})
</script>

<style scoped>
.tx-col-setting {
  position: relative;
  display: inline-flex;
}
.tx-col-setting .is-customized {
  border-color: var(--tx-accent-border);
  background: var(--tx-accent-soft);
  color: var(--tx-accent);
}
</style>

<style>
.tx-col-setting-panel {
  z-index: 9999;
  min-width: 210px;
  overflow: auto;
  padding: 10px;
  border-radius: 12px;
  background: var(--tx-card-solid, var(--tx-card));
  border: 1px solid var(--tx-border-strong);
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.28);
}
.tx-col-setting-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 0 4px 8px;
  margin-bottom: 6px;
  border-bottom: 1px solid var(--tx-divider);
}
.tx-col-setting-link {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: max(10.5px, calc(12px + var(--client-font-offset, 0px)));
  font-weight: 600;
  color: var(--tx-accent);
  cursor: pointer;
}
.tx-col-setting-link:hover {
  text-decoration: underline;
}
.tx-col-setting-options {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.tx-col-setting-option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 8px;
  font-size: max(10.5px, calc(12.5px + var(--client-font-offset, 0px)));
  color: var(--tx-text);
  cursor: pointer;
}
.tx-col-setting-option:hover:not(.is-disabled) {
  background: var(--tx-surface-sub);
}
.tx-col-setting-option.is-disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
.tx-col-setting-option input {
  accent-color: var(--tx-accent);
  cursor: inherit;
}
</style>
