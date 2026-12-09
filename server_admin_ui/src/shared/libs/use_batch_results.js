import { computed, onBeforeUnmount, reactive, ref } from 'vue'

export const batchSucceededIds = (rows) => rows.filter((row) => row.status === 'success').map((row) => row.id)

export const useBatchResults = () => {
  const visible = ref(false)
  const title = ref('批量操作结果')
  const rows = ref([])
  const running = ref(false)
  const failed = computed(() => rows.value.filter((row) => row.status === 'error'))
  let execute = null
  let disposed = false
  let batchOptions = null
  const processBatch = async (targets) => {
    running.value = true
    try {
      for (let offset = 0; offset < targets.length && !disposed; offset += batchOptions.batchSize) {
        if (batchOptions.shouldContinue && !batchOptions.shouldContinue()) break
        const chunk = targets.slice(offset, offset + batchOptions.batchSize).filter((item) => item.status === 'pending')
        if (!chunk.length) continue
        for (const item of chunk) { item.status = 'running'; item.message = '' }
        let response
        try {
          response = await execute(chunk.map((item) => item.id), chunk.map((item) => item.target))
        } catch (error) {
          console.error('[batch]', title.value, error)
        }
        const results = response?.code === 200 && Array.isArray(response.data?.results) ? response.data.results : []
        const byId = new Map(results.map((item) => [item.id, item]))
        let uncertain = false
        for (const item of chunk) {
          const result = byId.get(item.id)
          if (!result || !['success', 'error', 'skipped', 'unknown'].includes(result.status)) {
            item.status = 'unknown'
            item.message = response?.msg ?? batchOptions.unknownMessage ?? '执行结果未确认,请刷新列表核对后再操作'
            uncertain = true
          } else {
            item.status = result.status
            item.message = result.message ?? ''
            uncertain ||= result.status === 'unknown'
          }
        }
        if (results.length && !disposed && (!batchOptions.shouldContinue || batchOptions.shouldContinue())) {
          const affected = [...chunk]
          const confirmedIds = new Set(batchOptions.getSucceededIds?.(response) ?? [])
          for (const item of rows.value) if (confirmedIds.has(item.id)) {
            item.status = 'success'
            item.message = results.find((result) => result.id === item.id && result.status === 'success')?.message ?? batchOptions.successMessage ?? '已完成'
            if (!affected.includes(item)) affected.push(item)
          }
          await batchOptions.onResults?.(affected, response)
        }
        // 写入结果未知时不自动重发,也不继续派发后续分片.
        if (uncertain) break
      }
    } finally {
      running.value = false
      if (!disposed) await batchOptions.onSettled?.(rows.value)
    }
  }
  const process = async (targets) => {
    running.value = true
    let cursor = 0
    const worker = async () => {
      while (!disposed && cursor < targets.length) {
        const item = targets[cursor++]
        item.status = 'running'
        item.message = ''
        try {
          const result = await execute(item.target)
          item.status = result?.skipped ? 'skipped' : result?.code === 200 && result.data?.success !== false && result.data !== false ? 'success' : 'error'
          item.message = result?.skipped ?? (item.status === 'success' ? '已完成' : result?.data?.error ?? result?.msg ?? '请求失败,请检查网络或服务端日志')
        } catch (error) {
          console.error('[relay batch]', title.value, item.id, error)
          item.status = 'error'
          item.message = error?.message ?? String(error)
        }
      }
    }
    try { await Promise.all(Array.from({ length: Math.min(4, targets.length) }, worker)) } finally { running.value = false }
  }
  const run = async (label, targets, action) => {
    if (running.value || !targets.length) return
    execute = action
    batchOptions = null
    title.value = label
    rows.value = targets.map((target) => reactive({ id: target.id, name: target.name ?? target.email ?? '', status: 'pending', message: '', target: { ...target } }))
    visible.value = true
    await process(rows.value)
  }
  const runBatch = async (label, targets, action, options = {}) => {
    if (running.value || !targets.length || disposed) return
    execute = action
    batchOptions = { batchSize: 200, ...options }
    title.value = label
    rows.value = [...new Map(targets.map((target) => [target.id, target])).values()].map((target) => reactive({ id: target.id, name: target.name ?? target.email ?? '', status: 'pending', message: '', target: { ...target } }))
    visible.value = true
    await processBatch(rows.value)
  }
  const retry = async () => {
    if (running.value || !failed.value.length) return
    const targets = [...failed.value]
    for (const item of targets) item.status = 'pending'
    await (batchOptions ? processBatch(targets) : process(targets))
  }
  onBeforeUnmount(() => { disposed = true })
  const progress = computed(() => rows.value.length ? Math.round(rows.value.filter((row) => !['pending', 'running'].includes(row.status)).length * 100 / rows.value.length) : 0)
  return { visible, title, rows, running, progress, run, runBatch, retry }
}
