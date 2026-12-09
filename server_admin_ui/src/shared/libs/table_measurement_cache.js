// 按实际挂载的行缓存测量结果,内容变化只使对应行失效;测量自身的样式写入不触发反馈循环.
export const createTableMeasurementCache = (onChange) => {
  let table, observer, measured = new WeakSet()
  const collect = (records, notify = true) => {
    let changed = false, headerChanged = false
    for (const record of records) {
      const element = record.target.nodeType === 1 ? record.target : record.target.parentElement
      if (element?.closest('table') !== table) continue
      const row = element.closest('tbody[data-virtual-key]')
      if (row) measured.delete(row)
      else if (element.closest('thead')) headerChanged = true
      changed = true
    }
    if (changed && notify) onChange(headerChanged)
  }
  const connect = () => {
    if (table) observer.observe(table, {
      subtree: true, childList: true, characterData: true,
      attributes: true, attributeFilter: ['class', 'style', 'hidden'],
    })
  }
  return {
    observe: (element) => {
      if (table === element) return
      observer?.disconnect()
      table = element
      measured = new WeakSet()
      observer = new MutationObserver(records => collect(records))
      connect()
    },
    has: element => measured.has(element),
    mark: element => measured.add(element),
    reset: () => { measured = new WeakSet() },
    measure: (readAndWrite) => {
      if (observer) {
        collect(observer.takeRecords(), false)
        observer.disconnect()
      }
      try { return readAndWrite() }
      finally { if (observer) connect() }
    },
    disconnect: () => { observer?.disconnect(); table = undefined; measured = new WeakSet() },
  }
}
