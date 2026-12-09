// 表格弹层/按钮收口合规扫描器(只读不改文件)
// 排除:type="expand"列内容 / #header槽 / 已显式 :persistent="false" 的 popover/dropdown 槽内容
import fs from 'fs'
import path from 'path'

const args = process.argv.slice(2)
const ROOT = args.find((a) => !a.startsWith('--')) || 'src'
const MIN = Number((args.find((a) => a.startsWith('--min=')) || '--min=1').slice(6))

const files = []
const walk = (dir) => {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      if (!/node_modules|dist|\.git/.test(entry.name)) walk(full)
    } else if (entry.name.endsWith('.vue')) files.push(full)
  }
}
walk(ROOT)

// 删掉一段区间内,指定标签的成对块(用栈配平,支持嵌套)
const dropBlock = (src, openRe, tagName) => {
  let out = src
  for (;;) {
    openRe.lastIndex = 0
    const open = openRe.exec(out)
    if (!open) return out
    let depth = 1
    const close = new RegExp('<(\\/?)' + tagName + '(?![-\\w])((?:"[^"]*"|\'[^\']*\'|[^>"\'])*?)(\\/?)>', 'g')
    close.lastIndex = open.index + open[0].length
    let m
    let end = out.length
    while ((m = close.exec(out))) {
      if (m[3]) continue
      if (!m[1]) depth++
      else {
        depth--
        if (depth === 0) { end = m.index + m[0].length; break }
      }
    }
    out = out.slice(0, open.index) + out.slice(end)
  }
}

// 删掉已显式 :persistent="false" 的 popover/dropdown 整块(惰性槽内容不随行数增长,不在标准范围)
const dropLazyPoppers = (src) => {
  let out = src
  for (const tag of ['el-popover', 'el-dropdown']) {
    for (;;) {
      // 开标签里带 :persistent="false"(属性顺序不限,故先匹配整个开标签再看内容)
      const openRe = new RegExp('<' + tag + '(?![-\\w])((?:"[^"]*"|\'[^\']*\'|[^>"\'])*?)>', 'g')
      let found = null
      let m
      while ((m = openRe.exec(out))) {
        if (/:persistent\s*=\s*"false"/.test(m[1])) { found = m; break }
      }
      if (!found) break
      // 自闭合的没有槽内容,直接删开标签本身即可
      if (/\/$/.test(found[1].trim())) {
        out = out.slice(0, found.index) + out.slice(found.index + found[0].length)
        continue
      }
      const close = new RegExp('<(\\/?)' + tag + '(?![-\\w])((?:"[^"]*"|\'[^\']*\'|[^>"\'])*?)(\\/?)>', 'g')
      close.lastIndex = found.index + found[0].length
      let depth = 1
      let end = out.length
      let c
      while ((c = close.exec(out))) {
        if (c[3]) continue
        if (!c[1]) depth++
        else if (--depth === 0) { end = c.index + c[0].length; break }
      }
      out = out.slice(0, found.index) + out.slice(end)
    }
  }
  return out
}

const TARGET = ['el-button', 'el-tag', 'el-tooltip', 'el-popconfirm']
const rows = []
let total = 0

for (const file of files) {
  const src = fs.readFileSync(file, 'utf8')
  const templateStart = src.indexOf('<template>')
  const scriptStart = src.indexOf('<script')
  if (templateStart < 0) continue
  const tpl = src
    .slice(templateStart, scriptStart > templateStart ? scriptStart : src.length)
    .replace(/<!--[\s\S]*?-->/g, '')

  // 顶层 el-table 区间(栈配平,嵌套表算在外层区间内)
  const tableRe = /<(\/?)el-table(?![-\w])((?:"[^"]*"|'[^']*'|[^>"'])*?)(\/?)>/g
  let m
  let depth = 0
  let start = -1
  const regions = []
  while ((m = tableRe.exec(tpl))) {
    if (m[3]) continue
    if (!m[1]) { if (depth === 0) start = m.index; depth++ }
    else { depth--; if (depth === 0 && start >= 0) { regions.push([start, m.index]); start = -1 } }
  }

  for (const [a, b] of regions) {
    const line = tpl.slice(0, a).split('\n').length
    // #header 槽每列只渲染一次,不随行数增长 -> 不在标准范围
    // 已显式 :persistent="false" 的 popover/dropdown 槽内容是打开时才建 -> 同理排除(见 dropLazyPoppers)
    const body = dropLazyPoppers(dropBlock(tpl.slice(a, b), /<template\s+#header\s*>/g, 'template'))
    const counts = {}
    let sum = 0
    for (const comp of TARGET) {
      const n = (body.match(new RegExp('<' + comp + '(?![-\\w])', 'g')) || []).length
      if (n) { counts[comp] = n; sum += n }
    }
    if (sum >= MIN) {
      total += sum
      rows.push({ file, line, sum, detail: Object.entries(counts).map(([k, v]) => `${k.replace('el-', '')}=${v}`).join(' ') })
    }
  }
}

rows.sort((x, y) => y.sum - x.sum)
for (const r of rows) console.log(`${String(r.sum).padStart(3)}  ${r.file}:${r.line}  ${r.detail}`)
console.log(`\n未合规表数: ${rows.length}   行内待转实例总数: ${total}`)
