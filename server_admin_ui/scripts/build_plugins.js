// 在调用社区插件前过滤无关模块,保留原插件及其 this 上下文.
const normalizeHook = (hook) => typeof hook === 'function' ? { handler: hook } : hook

export const filterBuildPlugins = (plugin) => {
  if (Array.isArray(plugin)) return plugin.map(filterBuildPlugins)
  if (plugin.name === 'unplugin-vue-setup-extend-plus') {
    plugin.transform = {
      ...normalizeHook(plugin.transform),
      filter: {
        id: /\.vue$/,
        code: /<script\b[^>]*\b(?:name|inheritAttrs)\s*=/,
      },
    }
  }
  if (plugin.name === 'vite:svg-icons') {
    plugin.load = {
      ...normalizeHook(plugin.load),
      filter: { id: /virtual:svg-icons-(?:register|names)$/ },
    }
  }
  if (plugin.name === 'unocss:global:build:generate') {
    const hook = normalizeHook(plugin.renderChunk)
    plugin.renderChunk = {
      ...hook,
      handler(code, chunk, options) {
        // UnoCSS 的虚拟入口以 .css 结尾,无 CSS 模块的 chunk 无需进入异步生成回调.
        if (!Object.keys(chunk.modules).some((id) => id.endsWith('.css'))) return null
        return hook.handler.call(this, code, chunk, options)
      },
    }
  }
  return plugin
}
