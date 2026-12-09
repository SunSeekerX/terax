// Storage Schema Registry: server_admin_ui 全部浏览器 storage key 集中登记
// 落盘 key = terax: + name; 描述符: name/area(默认 local)/ttl/version/encrypt/migrate

// ========== 系统 / 后台布局 ==========

export const SysKeys = {
  // JSON: 后台布局设置(store/index.js)
  layoutSetting: { name: 'sys:layout_setting' },
  // JSON[]: 侧栏展开的菜单(sidebar)
  sidebarOpened: { name: 'sys:sidebar_opened' },
  // JSON {x,y}: 构建信息浮标位置(build_info.vue)
  buildInfoPosition: { name: 'sys:build_info_position' },
  // string: admin 后端选择(backend_config.js)
  backendChoice: { name: 'sys:backend_choice', version: 1 },
  // string: admin 开发期自定义后端 URL(生产禁用)
  backendCustomUrl: { name: 'sys:backend_custom_url' },
  // string: client 后端选择(backend_config.js)
  clientBackendChoice: { name: 'sys:client_backend_choice', version: 1 },
  // string: client 开发期自定义后端 URL(生产禁用)
  clientBackendCustomUrl: { name: 'sys:client_backend_custom_url' },
  // boolean: 侧栏折叠状态(true=展开, store/index.js app)
  sidebarStatus: { name: 'sys:sidebar_status' },
  // string: 组件尺寸 large/default/small
  componentSize: { name: 'sys:component_size', version: 1 },
  // number: 后台基准字号(px), 与组件尺寸独立保存
  baseFontSize: { name: 'sys:base_font_size', version: 1 },
  // JSON: 后台显示与阅读偏好
  displayPreferences: { name: 'sys:display_preferences', version: 1 },
}

// ========== 后台认证偏好（JWT 仅存后端 HttpOnly Cookie，不落 localStorage） ==========

export const AuthKeys = {
  // 历史遗留清理键名（仅用于 remove() 清除旧版本浏览器残留，永不写入）
  adminToken: { name: 'auth:admin_token' },
  // JSON {username, rememberMe}: 仅记住用户名，永不存储密码
  loginRemember: { name: 'auth:login_remember' },
}

// ========== 门户客户端通用偏好 ==========

export const ClientKeys = {
  // number/string: 客户端显示偏好, 与后台字号/尺寸独立保存
  baseFontSize: { name: 'rc:base_font_size', version: 1 },
  displayDensity: { name: 'rc:display_density', version: 1 },
  // JSON: 客户端显示与阅读偏好
  displayPreferences: { name: 'rc:display_preferences', version: 1 },
  // string: auto/light/dark; 未设置时沿用原有明暗选择
  colorMode: { name: 'rc:color_mode', version: 1 },
  // session . number: 上次因旧 chunk 失效自动强刷的时间戳(防刷新循环)
  chunkReloadAt: { name: 'rc:chunk_reload_at', area: 'session' },
}
