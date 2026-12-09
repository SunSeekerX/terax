// CSV 导出:转义 / 触发下载全局只留这一份(admin + client 共用).

const FORMULA_TRIGGER_RE = /^[\t\r\n ]*[=+\-@]/

// 单元格转义: null/undefined 落空串, 默认开启电子表格公式注入防护（spreadsheetSafe = true）
const escapeCell = (v, spreadsheetSafe = true) => {
  const s = v == null ? '' : String(v)
  if (spreadsheetSafe && s !== '' && FORMULA_TRIGGER_RE.test(s)) {
    return `"'${s.replace(/"/g, '""')}"`
  }
  return /[",\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
}

// 后端已直出 CSV(流式附件)时只负责落盘: blob 里已含 BOM 与表头, 前端不再拼串
export const downloadBlobAsCsv = (blob, filename) => {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

// 前端行数组 -> CSV 下载; UTF-8 BOM 让 Excel 直接打开时正确识别中文编码.
// columns = [{ key, label, fmt? }], fmt(value, row) 自定义单元格渲染
export const downloadCsv = (filename, columns, rows, { spreadsheetSafe = true } = {}) => {
  const header = columns.map((c) => escapeCell(c.label, spreadsheetSafe)).join(',')
  const lines = rows.map((row) =>
    columns.map((c) => escapeCell(c.fmt ? c.fmt(row[c.key], row) : row[c.key], spreadsheetSafe)).join(','),
  )
  const csv = '\uFEFF' + [header, ...lines].join('\n')
  downloadBlobAsCsv(new Blob([csv], { type: 'text/csv;charset=utf-8' }), filename)
}
