import * as numbers from '@/shared/libs/number_format.js'
import { CLIENT_RETRYABLE_STATUS } from '@/shared/libs/http_status.js'
import { tableValueClass } from '@/shared/libs/table_value.js'

export const storageBytes = (row) => numbers.sumBig([row.dataLength, row.indexLength], value => value)
export const sortTables = (rows, sort) => {
  const [field, direction] = sort.split(':')
  const factor = direction === 'desc' ? -1 : 1
  return [...rows].sort((left, right) => {
    const value = field === 'storageBytes' ? numbers.cmpBig(storageBytes(left), storageBytes(right)) : ['tableName', 'engine', 'metadataModificationTime'].includes(field) ? String(left[field] ?? '').localeCompare(String(right[field] ?? '')) : numbers.cmpBig(left[field], right[field])
    return value === 0 ? left.tableName.localeCompare(right.tableName) : value * factor
  })
}
export const runtimeLabel = (value) => ({ browser: '浏览器', go: 'Go' })[value] ?? value
// 颜色走共享 http-status 语义; 529 是可重试失败(DEC_20260727_131337), 保持警告色而非 5xx 危险色
export const httpStatusClass = (value) => value === CLIENT_RETRYABLE_STATUS ? 'table-value-warning' : tableValueClass('http-status', value)
export const httpStatusLabel = (value) => value > 0 ? `HTTP ${value}` : '未记录 HTTP'
