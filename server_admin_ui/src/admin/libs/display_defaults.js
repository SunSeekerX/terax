import { DISPLAY_DEFAULTS } from '@/shared/libs/display_preferences.js'

export const ADMIN_LAYOUT_DEFAULTS = Object.freeze({
  baseFontSize: 16,
  size: 'small',
  colorMode: 'light',
})

export const ADMIN_DISPLAY_DEFAULTS = Object.freeze({
  ...DISPLAY_DEFAULTS,
  fontFamily: 'theme',
  fontWeight: '500',
  tableStyle: 'striped',
})
