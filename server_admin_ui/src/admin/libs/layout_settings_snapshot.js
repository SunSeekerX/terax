import { DISPLAY_FIELDS } from '../../shared/libs/display_preferences.js'

// 生成后台「布局设置」完整快照(主题预设 + 显示/阅读偏好 + 全部布局开关), 供一键复制给开发/同步默认配置
export const buildAdminLayoutSettingsSnapshot = ({ settings, app, colorMode, preferences }) => {
  const dataTheme = settings.dataTheme
  const menuExpandAll = Boolean(settings.menuExpandAll)
  const displayPreferences = Object.fromEntries(DISPLAY_FIELDS.map((field) => [field.key, preferences[field.key]]))

  return {
    dataTheme,
    colorMode,
    baseFontSize: app.baseFontSize,
    size: app.size,
    ...displayPreferences,
    menuItemHeight: settings.menuItemHeight,
    topNav: Boolean(settings.topNav),
    bottomDock: dataTheme === 'liquid_glass' ? Boolean(settings.bottomDock) : false,
    tagsViewMode: settings.tagsViewMode,
    fixedHeader: Boolean(settings.fixedHeader),
    sidebarLogo: Boolean(settings.sidebarLogo),
    dynamicTitle: Boolean(settings.dynamicTitle),
    menuUniqueOpened: menuExpandAll ? false : Boolean(settings.menuUniqueOpened),
    menuExpandAll,
  }
}

export const formatAdminLayoutSettingsSnapshot = (params) =>
  JSON.stringify(buildAdminLayoutSettingsSnapshot(params), null, 2)
