// 扫描结果只活在当前页面,不存 Redis/localStorage.按原始字节 id 去重,不按显示文本去重.
export const SCAN_KEY_LIMIT = 250000
export const SCAN_MEMORY_LIMIT = 128 * 1024 * 1024
export const MUTATION_LIMIT = 200

export const createMemorySnapshot = () => ({ entries: new Map(), metadataBytes: 0, totalBytes: 0 })

const entryCost = (entry) => 192 + (entry.id.length + entry.key.length + entry.type.length + entry.sampledAt.length) * 2

export const putMemoryEntry = (snapshot, entry) => {
  const previous = snapshot.entries.get(entry.id)
  const cost = entryCost(entry) - (previous ? entryCost(previous) : 0)
  if ((!previous && snapshot.entries.size >= SCAN_KEY_LIMIT) || snapshot.metadataBytes + cost > SCAN_MEMORY_LIMIT)
    return false
  snapshot.entries.set(entry.id, entry)
  snapshot.metadataBytes += cost
  snapshot.totalBytes += entry.bytes - (previous?.bytes ?? 0)
  return true
}

export const removeMemoryEntry = (snapshot, id) => {
  const entry = snapshot.entries.get(id)
  if (!entry) return
  snapshot.entries.delete(id)
  snapshot.metadataBytes -= entryCost(entry)
  snapshot.totalBytes -= entry.bytes
}

export const memoryBreadcrumbs = (root, scope) => {
  const breadcrumbs = [{ label: root === '' ? '当前数据库' : root, prefix: root }]
  let position = root.length
  while (position < scope.length) {
    const separator = scope.indexOf(':', position)
    const end = separator < 0 ? scope.length : separator + 1
    breadcrumbs.push({ label: scope.slice(position, end), prefix: scope.slice(0, end) })
    position = end
  }
  return breadcrumbs
}

// 只构造当前层,高基数的 ID 末段不会一次变成几十万个树节点.
const aggregateMemory = (source, prefix, { keyword = '', type = '', ttl = '' } = {}) => {
  const groups = new Map()
  const entries = []
  let bytes = 0
  let persistentBytes = 0
  let persistentCount = 0
  const search = keyword.toLowerCase()
  for (const entry of source) {
    if (!entry.key.startsWith(prefix) || (search && !entry.key.toLowerCase().includes(search))) continue
    if (type && entry.type !== type) continue
    if (ttl === 'persistent' && entry.ttl !== -1) continue
    if (ttl === 'expiring' && entry.ttl < 0) continue
    entries.push(entry)
    bytes += entry.bytes
    if (entry.ttl === -1) {
      persistentCount++
      persistentBytes += entry.bytes
    }
    const separator = entry.binary ? -1 : entry.key.indexOf(':', prefix.length)
    const folder = separator >= 0
    const path = folder ? entry.key.slice(0, separator + 1) : entry.key
    const id = folder ? `prefix:${path}` : `key:${entry.id}`
    let group = groups.get(id)
    if (!group) {
      group = {
        id,
        prefix: path,
        name: path.slice(prefix.length),
        folder,
        entry: folder ? null : entry,
        bytes: 0,
        count: 0,
        persistentCount: 0,
      }
      groups.set(id, group)
    }
    group.bytes += entry.bytes
    group.count++
    if (entry.ttl === -1) group.persistentCount++
  }
  const compare = (left, right) => right.bytes - left.bytes || left.id.localeCompare(right.id)
  entries.sort(compare)
  return { groups: [...groups.values()].sort(compare), entries, bytes, persistentBytes, persistentCount }
}

export const memoryScope = (snapshot, prefix, filters = {}) =>
  aggregateMemory(snapshot.entries.values(), prefix, filters)

// 只铺开已展开的分支,每层独立分页;父目录保持可见,避免把大目录的全部叶子塞进 DOM.
export const memoryTreeRows = (rootView, root, expanded, childPages, rootPage, pageSize) => {
  const rows = []
  let truncated = false
  const visit = (view, prefix, depth, requestedPage) => {
    const pageCount = Math.max(1, Math.ceil(view.groups.length / pageSize))
    const page = Math.max(1, Math.min(requestedPage, pageCount))
    const visible = view.groups.slice((page - 1) * pageSize, page * pageSize)
    for (const group of visible) {
      if (rows.length >= 2000) {
        truncated = true
        return
      }
      const open = group.folder && expanded.has(group.prefix)
      rows.push({ ...group, depth, expanded: open, parentBytes: view.bytes })
      if (open) {
        const child = aggregateMemory(view.entries, group.prefix)
        visit(child, group.prefix, depth + 1, childPages.get(group.prefix) ?? 1)
      }
    }
    if (depth > 0 && pageCount > 1 && rows.length < 2000)
      rows.push({
        id: `page:${prefix}`,
        prefix,
        depth,
        pager: true,
        page,
        pageCount,
        total: view.groups.length,
      })
  }
  visit(rootView, root, 0, rootPage)
  return { rows, truncated }
}

// 有界绘图;长尾聚合后面积仍守恒,完整明细继续在分页列表显示.
export const memoryTreemap = (groups) => {
  const visible = groups
    .slice(0, 60)
    .map((group) => ({ name: group.name || '(空名称)', value: group.bytes, id: group.id, group }))
  if (groups.length > 60)
    visible.push({
      name: `其余 ${groups.length - 60} 项`,
      id: 'remaining',
      value: groups.slice(60).reduce((total, group) => total + group.bytes, 0),
    })
  return visible
}

export const sortMemoryEntries = (entries, { prop, order }) => {
  const field = ['key', 'bytes', 'type', 'ttl'].includes(prop) && order ? prop : 'bytes'
  const direction = order === 'ascending' ? 1 : -1
  return [...entries].sort((a, b) => {
    const value = typeof a[field] === 'number' ? a[field] - b[field] : a[field].localeCompare(b[field])
    return value * direction || a.key.localeCompare(b.key) || a.id.localeCompare(b.id)
  })
}

export const evictionPolicyLabel = (policy) => ({
  noeviction: '不自动淘汰',
  'allkeys-lru': '所有 Key 按最近使用淘汰',
  'volatile-lru': '有过期时间的 Key 按最近使用淘汰',
  'allkeys-lfu': '所有 Key 按使用频率淘汰',
  'volatile-lfu': '有过期时间的 Key 按使用频率淘汰',
  'allkeys-random': '所有 Key 随机淘汰',
  'volatile-random': '有过期时间的 Key 随机淘汰',
  'volatile-ttl': '优先淘汰即将过期的 Key',
})[policy] ?? policy ?? '-'

export const keyTypeLabel = (type) => ({
  string: '字符串', hash: '哈希表', list: '列表', set: '集合', zset: '有序集合', stream: '消息流', none: '已不存在',
})[type] ?? type ?? '-'
