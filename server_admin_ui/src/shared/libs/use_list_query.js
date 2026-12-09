// 列表加载三件套收口: loading/rows/total/page/pageSize/query + 请求序号防乱序.
// api 为已保证不 reject 的 *Api 函数(admin/client 的 http 封装同契约), 失败返回体交给调用方消费, 这里不 try-catch.
// pagePref 由调用端传入所在端的 page_pref 模块({ initPageSize, savePageSize }), shared 不反向 import admin/client.
import { ref } from 'vue'

const defaultPick = (data) => ({ rows: data.list ?? data.rows, total: Number(data.total ?? 0) })

export const useListQuery = ({
  api,
  defaultQuery = () => ({}),
  pageSize = 20,
  storageKey = null,
  pagePref = null,
  pick = defaultPick,
  pageParam = 'pageNum',
  sizeParam = 'pageSize',
  onLoaded = null,
  // 仅对最新一次请求的失败体回调(旧响应已丢弃不回调), 供调用方提示或清空列表
  onError = null,
}) => {
  const loading = ref(false)
  const rows = ref([])
  const total = ref(0)
  const page = ref(1)
  const size = ref(storageKey && pagePref ? pagePref.initPageSize(storageKey, pageSize) : pageSize)
  const query = ref(defaultQuery())
  let sequence = 0

  // toPage 省略时按当前页; silent=true 不切 loading(静默刷新). 旧响应按序号丢弃, 返回值供调用方判断失败提示.
  const load = async (toPage = page.value, { silent = false } = {}) => {
    page.value = toPage
    const current = ++sequence
    if (!silent) loading.value = true
    const res = await api({ ...query.value, [pageParam]: toPage, [sizeParam]: size.value })
    if (current !== sequence) return res
    loading.value = false
    if (res?.code === 200 && res.data) {
      const picked = pick(res.data)
      rows.value = picked.rows
      total.value = picked.total
      if (onLoaded) onLoaded(picked, res.data)
    } else if (onError) onError(res)
    return res
  }
  const search = () => load(1)
  const reset = () => {
    query.value = defaultQuery()
    return load(1)
  }
  // 只更新挡位并记忆, 不查询: 随后由分页组件 change(1)/pagination 触发单次查询
  const setPageSize = (next) => {
    size.value = next
    if (storageKey && pagePref) pagePref.savePageSize(storageKey, next)
  }
  // 使当前在途响应作废(关闭弹窗/切换目标时调用), 不改 rows
  const invalidate = () => {
    ++sequence
    loading.value = false
  }
  return { loading, rows, total, page, pageSize: size, query, load, search, reset, setPageSize, invalidate }
}
