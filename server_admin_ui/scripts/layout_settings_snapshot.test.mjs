import assert from 'node:assert/strict'
import { test } from 'node:test'

import { DISPLAY_DEFAULTS, DISPLAY_FIELDS } from '../src/shared/libs/display_preferences.js'
import {
  buildAdminLayoutSettingsSnapshot,
  formatAdminLayoutSettingsSnapshot,
} from '../src/admin/libs/layout_settings_snapshot.js'

test('buildAdminLayoutSettingsSnapshot includes theme preset, display preferences, and all layout switches', () => {
  const preferences = {
    ...DISPLAY_DEFAULTS,
    fontFamily: 'theme',
    fontWeight: '500',
    tableStyle: 'striped',
    interaction: 'select',
  }
  const settings = {
    dataTheme: 'liquid_glass',
    menuItemHeight: 34,
    topNav: false,
    bottomDock: true,
    tagsViewMode: 'row',
    fixedHeader: true,
    sidebarLogo: false,
    dynamicTitle: true,
    menuUniqueOpened: true,
    menuExpandAll: false,
  }
  const app = { baseFontSize: 16, size: 'small' }

  const snapshot = buildAdminLayoutSettingsSnapshot({ settings, app, colorMode: 'dark', preferences })

  assert.equal(snapshot.dataTheme, 'liquid_glass')
  assert.equal(snapshot.colorMode, 'dark')
  assert.equal(snapshot.baseFontSize, 16)
  assert.equal(snapshot.size, 'small')
  for (const field of DISPLAY_FIELDS) {
    const expected = preferences[field.key]
    assert.equal(snapshot[field.key], expected, `missing or mismatched display field ${field.key}`)
  }
  assert.equal(snapshot.menuItemHeight, 34)
  assert.equal(snapshot.topNav, false)
  assert.equal(snapshot.bottomDock, true)
  assert.equal(snapshot.tagsViewMode, 'row')
  assert.equal(snapshot.fixedHeader, true)
  assert.equal(snapshot.sidebarLogo, false)
  assert.equal(snapshot.dynamicTitle, true)
  assert.equal(snapshot.menuUniqueOpened, true)
  assert.equal(snapshot.menuExpandAll, false)

  const json = formatAdminLayoutSettingsSnapshot({ settings, app, colorMode: 'dark', preferences })
  assert.deepEqual(JSON.parse(json), snapshot)
})

test('buildAdminLayoutSettingsSnapshot normalizes mutually exclusive menu toggles and liquid_glass-only bottomDock', () => {
  const snapshot = buildAdminLayoutSettingsSnapshot({
    settings: {
      dataTheme: 'slate',
      menuItemHeight: 38,
      topNav: true,
      bottomDock: true,
      tagsViewMode: 'inline',
      fixedHeader: false,
      sidebarLogo: true,
      dynamicTitle: false,
      menuUniqueOpened: true,
      menuExpandAll: true,
    },
    app: { baseFontSize: 16, size: 'small' },
    colorMode: 'light',
    preferences: DISPLAY_DEFAULTS,
  })

  assert.equal(snapshot.dataTheme, 'slate')
  assert.equal(snapshot.bottomDock, false)
  assert.equal(snapshot.menuExpandAll, true)
  assert.equal(snapshot.menuUniqueOpened, false)
})
