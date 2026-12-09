<template>
  <el-popover placement="bottom-end" :width="220" trigger="click">
    <template #reference>
      <el-button :icon="Setting" circle title="列设置" />
    </template>
    <div class="flex flex-col gap-2">
      <div class="flex items-center justify-between">
        <span class="text-sm font-medium">列设置</span>
        <el-button link type="primary" @click="reset">重置</el-button>
      </div>
      <el-checkbox-group v-model="visibleKeys" class="flex flex-col gap-1">
        <el-checkbox v-for="col in columns" :key="col.key" :value="col.key" :disabled="col.fixed" class="!mr-0">
          {{ col.label }}
        </el-checkbox>
      </el-checkbox-group>
    </div>
  </el-popover>
</template>

<script setup>
import { Setting } from '@element-plus/icons-vue'
import { computed, onMounted } from 'vue'

// 通用列设置:v-model 绑可见列 key 数组;columns=[{key,label,fixed?}];storageKey 传则 localStorage 记忆
const props = defineProps({
  columns: { type: Array, required: true },
  storageKey: { type: String, default: null },
})

const model = defineModel({ type: Array, default: () => [] })

const STORAGE_PREFIX = 'admin_column_setting:'
const allKeys = computed(() => props.columns.map((c) => c.key))
const defaultKeys = computed(() => props.columns.filter((c) => c.defaultVisible !== false).map((c) => c.key))

const visibleKeys = computed({
  get: () => model.value,
  set: (val) => {
    // fixed 列强制保留,且按 columns 顺序归一
    const set = new Set(val)
    for (const col of props.columns) if (col.fixed) set.add(col.key)
    const ordered = allKeys.value.filter((k) => set.has(k))
    model.value = ordered
    if (props.storageKey) localStorage.setItem(STORAGE_PREFIX + props.storageKey, JSON.stringify(ordered))
  },
})

const reset = () => {
  visibleKeys.value = [...defaultKeys.value]
}

onMounted(() => {
  if (props.storageKey) {
    const raw = localStorage.getItem(STORAGE_PREFIX + props.storageKey)
    if (raw) {
      try {
        const saved = JSON.parse(raw)
        if (Array.isArray(saved) && saved.length) {
          // 只保留仍存在的列 + 补 fixed,防列定义变更后脏数据
          const valid = new Set(allKeys.value)
          const set = new Set(saved.filter((k) => valid.has(k)))
          for (const col of props.columns) if (col.fixed) set.add(col.key)
          model.value = allKeys.value.filter((k) => set.has(k))
          return
        }
      } catch {
        /* 坏数据回退默认 */
      }
    }
  }
  if (!model.value.length) model.value = [...defaultKeys.value]
})
</script>
