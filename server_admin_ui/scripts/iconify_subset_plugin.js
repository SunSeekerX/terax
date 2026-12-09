import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)

const CLIENT_VIRTUAL_ID = 'virtual:client-lucide-icons'
const RESOLVED_CLIENT_VIRTUAL_ID = '\0' + CLIENT_VIRTUAL_ID
const CLIENT_BRAND_VIRTUAL_ID = 'virtual:client-brand-icons'
const RESOLVED_CLIENT_BRAND_VIRTUAL_ID = '\0' + CLIENT_BRAND_VIRTUAL_ID
const ADMIN_VIRTUAL_ID = 'virtual:admin-preloaded-icons'
const RESOLVED_ADMIN_VIRTUAL_ID = '\0' + ADMIN_VIRTUAL_ID

const ADMIN_PREFIXES = ['lucide', 'tabler', 'logos', 'simple-icons']
const SCAN_EXTENSIONS = new Set(['.vue', '.js', '.ts', '.jsx', '.tsx', '.mjs', '.sql'])
const ICON_RE = /\b(lucide|tabler|logos|simple-icons):([a-z0-9-]+)\b/g

const walkFiles = (dirs) => {
  const files = []
  const visit = (dir) => {
    if (!fs.existsSync(dir)) return
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      if (entry.name.startsWith('.') || entry.name === 'node_modules' || entry.name === 'dist') continue
      const fullPath = path.join(dir, entry.name)
      if (entry.isDirectory()) visit(fullPath)
      else if (SCAN_EXTENSIONS.has(path.extname(entry.name))) files.push(fullPath)
    }
  }
  for (const dir of dirs) visit(dir)
  return files
}

const scanIconNames = (dirs, allowedPrefixes) => {
  const allowed = new Set(allowedPrefixes)
  const found = Object.fromEntries(allowedPrefixes.map((prefix) => [prefix, new Set()]))
  for (const file of walkFiles(dirs)) {
    const content = fs.readFileSync(file, 'utf-8')
    let match
    ICON_RE.lastIndex = 0
    while ((match = ICON_RE.exec(content)) !== null) {
      const prefix = match[1]
      const name = match[2]
      if (allowed.has(prefix)) found[prefix].add(name)
    }
  }
  return found
}

const buildSubsetCollection = (prefix, names) => {
  const full = JSON.parse(fs.readFileSync(require.resolve(`@iconify-json/${prefix}/icons.json`), 'utf-8'))
  const icons = {}
  const aliases = {}
  const fullIcons = full.icons || {}
  const fullAliases = full.aliases || {}

  const includeName = (name) => {
    if (icons[name] || aliases[name]) return
    if (fullIcons[name]) {
      icons[name] = fullIcons[name]
      return
    }
    if (fullAliases[name]) {
      aliases[name] = fullAliases[name]
      if (fullAliases[name].parent) includeName(fullAliases[name].parent)
    }
  }

  for (const name of names) includeName(name)

  const collection = {
    prefix: full.prefix || prefix,
    icons,
  }
  if (full.width != null) collection.width = full.width
  if (full.height != null) collection.height = full.height
  if (Object.keys(aliases).length > 0) collection.aliases = aliases
  return collection
}

// 构建期静态扫描代码引用的 Iconify 图标并抽取精简子集:
// 1. client 入口仅打入实际使用的 ~15-30KB lucide 子集(替代 681KB 全量 icons.json),未命中动态图标再懒拉本地全集;
// 2. admin 入口启动预注册静态引用及菜单图标子集,首屏渲染零 2.2MB-8.4MB 全量下载,仅 IconSelect 选择器或未命中动态图标再按需拉全集.
export const iconifySubsetPlugin = ({ rootDir = process.cwd() } = {}) => ({
  name: 'iconify-subset-plugin',
  resolveId(id) {
    if (id === CLIENT_VIRTUAL_ID) return RESOLVED_CLIENT_VIRTUAL_ID
    if (id === CLIENT_BRAND_VIRTUAL_ID) return RESOLVED_CLIENT_BRAND_VIRTUAL_ID
    if (id === ADMIN_VIRTUAL_ID) return RESOLVED_ADMIN_VIRTUAL_ID
    return null
  },
  load(id) {
    if (id === RESOLVED_CLIENT_VIRTUAL_ID) {
      const found = scanIconNames([path.resolve(rootDir, 'src/client'), path.resolve(rootDir, 'src/shared')], ['lucide'])
      const subset = buildSubsetCollection('lucide', found.lucide)
      return `export default ${JSON.stringify(subset)}`
    }
    if (id === RESOLVED_CLIENT_BRAND_VIRTUAL_ID) {
      const found = scanIconNames([path.resolve(rootDir, 'src/client')], ['simple-icons'])
      const subset = buildSubsetCollection('simple-icons', found['simple-icons'])
      return `export default ${JSON.stringify(subset)}`
    }
    if (id === RESOLVED_ADMIN_VIRTUAL_ID) {
      const dirs = [
        path.resolve(rootDir, 'src/admin'),
        path.resolve(rootDir, 'src/shared'),
        path.resolve(rootDir, '../server_go/migrations/mysql'),
      ]
      const found = scanIconNames(dirs, ADMIN_PREFIXES)
      const collections = ADMIN_PREFIXES
        .map((prefix) => buildSubsetCollection(prefix, found[prefix]))
        .filter((col) => Object.keys(col.icons).length > 0)
      return `export default ${JSON.stringify(collections)}`
    }
    return null
  },
})
