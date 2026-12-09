import { useDictStore } from '@/admin/store/index.js'
import { getDicts } from '@/admin/libs/index.js'

// 转换后端字典数据为前端格式
const mapDictResp = (resp) =>
  resp.data.map((p) => ({
    label: p.dictLabel,
    value: p.dictValue,
    elTagType: p.listClass,
    elTagClass: p.cssClass,
  }))

// 拉取单个字典并写入 store
const fetchDict = (dictType) => {
  getDicts(dictType).then((resp) => {
    if (!resp) return
    useDictStore().setDict(dictType, mapDictResp(resp))
  })
}

// 获取字典数据(返回 computed ref,store 变化时自动更新)
export const useDict = (...args) => {
  const store = useDictStore()
  const result = {}
  for (const dictType of args) {
    result[dictType] = computed(() => store.getDict(dictType) ?? [])
    if (!store.getDict(dictType)) fetchDict(dictType)
  }
  return result
}

// ========== 跨标签页字典同步 ==========

const dictChannel = typeof BroadcastChannel !== 'undefined' ? new BroadcastChannel('admin-dict-sync') : null

// 刷新字典(直接覆盖,不先清空,避免闪空白)
const refreshDict = (dictType) => {
  if (dictType === '*') {
    // 全量:对所有已跟踪的 type 逐个重拉覆盖
    const types = useDictStore().trackedTypes()
    for (const t of types) fetchDict(t)
    return
  }
  fetchDict(dictType)
}

// 发送失效通知(编辑字典后调用)
export const notifyDictInvalidate = (dictType) => {
  // 本标签页直接刷新(BroadcastChannel 不触发自己的 onmessage)
  refreshDict(dictType)
  // 通知其他标签页
  if (dictChannel) dictChannel.postMessage({ dictType })
  // storage 事件兜底
  try {
    localStorage.setItem('admin:dict-invalidate', JSON.stringify({ dictType, t: Date.now() }))
  } catch {}
}

// 监听其他标签页的失效通知
if (dictChannel) {
  dictChannel.onmessage = (e) => {
    if (e.data?.dictType) refreshDict(e.data.dictType)
  }
}
if (typeof window !== 'undefined') {
  window.addEventListener('storage', (e) => {
    if (e.key === 'admin:dict-invalidate' && e.newValue) {
      try {
        const { dictType } = JSON.parse(e.newValue)
        if (dictType) refreshDict(dictType)
      } catch {}
    }
  })
}
