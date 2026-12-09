import { useStorage, useToggle } from '@vueuse/core'
import { computed, watch } from 'vue'

import { useAdminDisplay } from '@/admin/libs/display.js'
import { ADMIN_LAYOUT_DEFAULTS } from '@/admin/libs/display_defaults.js'
import { beginThemeChange } from '@/shared/libs/theme_transition.js'

// 沿用 VueUse 原有 key 与 auto/light/dark 值,public 页面不添加 dark class.
export const colorMode = useStorage('admin-dark-mode', ADMIN_LAYOUT_DEFAULTS.colorMode)
if (!['auto', 'light', 'dark'].includes(colorMode.value)) colorMode.value = ADMIN_LAYOUT_DEFAULTS.colorMode
const { systemDark } = useAdminDisplay()
export const isDark = computed({
  get: () => (colorMode.value === 'auto' ? systemDark.value : colorMode.value === 'dark'),
  set: (value) => {
    colorMode.value = value ? 'dark' : 'light'
  },
})

watch(
  isDark,
  (dark) => {
    if (!document.documentElement.hasAttribute('data-admin-theme')) return
    beginThemeChange()
    document.documentElement.classList.toggle('dark', dark)
  },
  { immediate: true },
)

export const toggleDark = useToggle(isDark)
