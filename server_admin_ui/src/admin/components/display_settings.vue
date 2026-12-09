<template>
  <section class="mb-4">
    <div v-for="group in groups" :key="group.key" class="mb-3">
      <h3 class="flex items-center gap-1.5 px-1 pb-1.5 text-sm font-semibold text-[var(--t-text-secondary)]">
        <Icon :icon="group.icon" class="w-4 h-4" />
        {{ group.label }}
      </h3>
      <div class="display-group-card">
        <div v-for="row in group.rows" :key="row.key" class="display-setting-row">
          <div class="display-setting-label" :title="row.hint">
            <span>{{ row.label }}</span>
            <span v-if="row.changed" class="display-changed-dot" title="已修改" />
            <Icon v-if="row.hint" icon="lucide:info" class="w-3.5 h-3.5 shrink-0 text-[var(--t-text-secondary)]" />
          </div>
          <el-segmented
            v-if="!row.select"
            :model-value="row.value"
            :options="row.options"
            block
            class="display-settings-segments"
            :aria-label="row.label"
            @update:model-value="row.set"
          />
          <el-select v-else :model-value="row.value" filterable :aria-label="row.label" @update:model-value="row.set">
            <el-option v-for="option in row.options" :key="option.value" :label="option.label" :value="option.value">
              <span :style="option.style">{{ option.label }}</span>
            </el-option>
          </el-select>
        </div>
      </div>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-2">
      <el-button plain :disabled="!changedCount" @click="resetDisplay">
        <Icon icon="lucide:rotate-ccw" class="w-4 h-4 mr-1" />
        恢复显示默认
        <span v-if="changedCount" class="display-reset-count">{{ changedCount }}</span>
      </el-button>
      <span class="text-sm text-[var(--t-text-secondary)]">自动保存在当前浏览器</span>
    </div>
  </section>
</template>

<script setup>
import { Icon } from '@iconify/vue'

import { useAdminDisplay } from '@/admin/libs/display.js'
import { ADMIN_DISPLAY_DEFAULTS, ADMIN_LAYOUT_DEFAULTS } from '@/admin/libs/display_defaults.js'
import { colorMode } from '@/admin/libs/dark_mode.js'
import { useAppStore, DEFAULT_ADMIN_BASE_FONT_SIZE } from '@/admin/store/index.js'
import * as displayCatalog from '@/shared/libs/display_preferences.js'

const { preferences, setPreference, resetPreferences } = useAdminDisplay()
const appStore = useAppStore()
const groupIcons = {
  layout: 'lucide:layout-panel-left',
  appearance: 'lucide:palette',
  text: 'lucide:type',
  interaction: 'lucide:mouse-pointer-click',
  reading: 'lucide:book-open',
}
const hints = {
  fontFamily: '界面、列表中的英文、数字、路径和 ID 都使用此字体。',
  codeFont: '只用于长代码块、代码输入框和编辑器。',
  contrast: '增强对比度会使用实色背景,关闭后恢复所选透明度。',
  interaction: '选择优先时可拖选或双击选词,使用文字旁的复制按钮复制完整值。',
}
const fontPreview = { fontFamily: displayCatalog.DISPLAY_FONT_FAMILIES, codeFont: displayCatalog.DISPLAY_CODE_FONTS }
const sizeOptions = [
  { value: 'small', label: '紧凑' },
  { value: 'default', label: '标准' },
  { value: 'large', label: '宽松' },
]
const makeRow = ({ key, label, value, defaultValue, options, set }) => ({
  key,
  label,
  value,
  set,
  changed: value !== defaultValue,
  // 选项不超过 3 个平铺点选, 其余用可搜索下拉
  select: options.length > 3,
  hint: hints[key],
  options: options.map((option) => ({
    ...option,
    style: fontPreview[key]?.[option.value] ? { fontFamily: fontPreview[key][option.value] } : undefined,
  })),
})
const groups = computed(() => [
  {
    key: 'layout',
    label: '布局',
    icon: groupIcons.layout,
    rows: [
      makeRow({
        key: 'size',
        label: '组件尺寸',
        value: appStore.size,
        defaultValue: ADMIN_LAYOUT_DEFAULTS.size,
        options: sizeOptions,
        set: appStore.setSize,
      }),
    ],
  },
  ...displayCatalog.DISPLAY_GROUPS.map((group) => ({
    key: group.key,
    label: group.label,
    icon: groupIcons[group.key],
    rows: [
      ...(group.key === 'appearance'
        ? [
            makeRow({
              key: 'colorMode',
              label: '明暗模式',
              value: colorMode.value,
              defaultValue: ADMIN_LAYOUT_DEFAULTS.colorMode,
              options: displayCatalog.COLOR_MODE_OPTIONS,
              set: (value) => {
                colorMode.value = value
              },
            }),
          ]
        : []),
      ...displayCatalog.DISPLAY_FIELDS.filter((field) => field.group === group.key).map((field) =>
        makeRow({
          key: field.key,
          label: field.label,
          value: preferences[field.key],
          defaultValue: ADMIN_DISPLAY_DEFAULTS[field.key],
          options: field.options,
          set: (value) => setPreference(field.key, value),
        }),
      ),
    ],
  })),
])
const changedCount = computed(() =>
  groups.value.reduce((count, group) => count + group.rows.filter((row) => row.changed).length, 0),
)
const resetDisplay = () => {
  resetPreferences()
  appStore.setBaseFontSize(DEFAULT_ADMIN_BASE_FONT_SIZE)
  appStore.setSize(ADMIN_LAYOUT_DEFAULTS.size)
  colorMode.value = ADMIN_LAYOUT_DEFAULTS.colorMode
}
</script>

<style scoped>
.display-group-card {
  border: 1px solid var(--t-border);
  border-radius: 10px;
  background: var(--el-fill-color-lighter);
}
.display-setting-row {
  display: grid;
  grid-template-columns: 92px minmax(0, 1fr);
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
}
.display-setting-row + .display-setting-row {
  border-top: 1px solid var(--t-border);
}
.display-setting-label {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  font-weight: 600;
  line-height: 1.3;
}
.display-changed-dot {
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--el-color-primary);
}
.display-reset-count {
  min-width: 20px;
  margin-left: 6px;
  padding: 0 6px;
  border-radius: 999px;
  background: var(--el-color-primary);
  color: #fff;
  font-size: calc(var(--admin-font-reference, 14px) - 2px);
  line-height: 20px;
}
.display-settings-segments :deep(.el-segmented__item) {
  min-width: 0;
  padding-inline: 5px;
}
.display-settings-segments :deep(.el-segmented__item-label) {
  white-space: normal;
  overflow-wrap: anywhere;
  line-height: 1.25;
}
@media (max-width: 420px) {
  .display-setting-row {
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
  }
}
</style>
