// 扫描"引用了实际为 undefined 的名字"运行时缺陷(tsc/vite 放行,ESLint 对本项目不可靠)
// A=composable 漏 return / B=import 未导出 / C=template 非顶层 .value / D=Pinia 漏 return / E=子组件未 defineExpose
// 用法: npm run scan:refs;SELFTEST=1 注入假缺陷自测扫描器(改完必跑)
import fs from 'node:fs'
import path from 'node:path'

const ROOT = process.env.SCAN_ROOT || 'src'

const collectFiles = (root, filter) => {
  const out = []
  const walk = (d) => {
    for (const entry of fs.readdirSync(d, { withFileTypes: true })) {
      const p = path.join(d, entry.name)
      if (entry.isDirectory()) {
        if (entry.name === 'node_modules' || entry.name === 'dist') continue
        walk(p)
      } else if (filter(entry.name)) out.push(p)
    }
  }
  walk(root)
  return out
}

const lineOf = (src, index) => src.slice(0, index).split('\n').length

// 去注释: return 块里普遍有 // 分区 注释, 不去掉会让紧跟注释的那个键抓不到 -> 全是假阳性
const stripComments = (src) => src.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:])\/\/[^\n]*/g, '$1')

const matchBrace = (src, i) => {
  let depth = 0
  for (; i < src.length; i++) {
    const c = src[i]
    if (c === '{') depth++
    else if (c === '}') { depth--; if (depth === 0) return i }
  }
  return -1
}

const matchParen = (src, i) => {
  let depth = 0
  for (; i < src.length; i++) {
    const c = src[i]
    if (c === '(') depth++
    else if (c === ')') { depth--; if (depth === 0) return i }
  }
  return -1
}

// 顶层逗号切分对象字面量, 取顶层键
const topKeys = (rawBody) => {
  const body = stripComments(rawBody)
  const keys = new Set()
  let depth = 0
  let cur = ''
  const toks = []
  for (const c of body) {
    if (c === '{' || c === '(' || c === '[') depth++
    else if (c === '}' || c === ')' || c === ']') depth--
    if (c === ',' && depth === 0) { toks.push(cur); cur = '' } else cur += c
  }
  toks.push(cur)
  for (const tok of toks) {
    const m = tok.match(/^\s*([A-Za-z_$][\w$]*)\s*(?::|$)/)
    if (m) keys.add(m[1])
  }
  return keys
}

// 找"直属于本函数的"return(depth===1), 跳过嵌套函数里的 return.
// 支持 return { / return reactive({ / readonly({ / markRaw({ / shallowReactive({ / toRefs({
const findOwnReturnObject = (body) => {
  let depth = 0
  for (let i = 0; i < body.length; i++) {
    const c = body[i]
    if (c === '{') { depth++; continue }
    if (c === '}') { depth--; continue }
    if (depth !== 1) continue
    if (!/\breturn$/.test(body.slice(Math.max(0, i - 6), i + 1))) continue
    const m = body.slice(i + 1).match(/^\s*(?:(?:reactive|readonly|markRaw|shallowReactive|toRefs)\s*\(\s*)?\{/)
    if (!m) continue
    const bracePos = body.indexOf('{', i + 1 + m[0].length - 1)
    if (bracePos < 0) continue
    const end = matchBrace(body, bracePos)
    if (end < 0) continue
    return body.slice(bracePos + 1, end)
  }
  return null
}

const localNamesOf = (body) => {
  const locals = new Set()
  for (const m of body.matchAll(/\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)/g)) locals.add(m[1])
  for (const m of body.matchAll(/\bfunction\s+([A-Za-z_$][\w$]*)/g)) locals.add(m[1])
  return locals
}

// ========== A 类: 工厂 return 键集 vs 消费面属性访问 ==========
const scanFactories = (files) => {
  const factories = new Map()
  for (const f of files) {
    const src = fs.readFileSync(f, 'utf8')
    const pats = [
      /(?:export\s+)?const\s+([A-Za-z_$][\w$]*)\s*=\s*(?:async\s*)?\([^)]*\)\s*=>\s*\{/g,
      /(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)\s*\([^)]*\)\s*\{/g,
    ]
    for (const re of pats) {
      let m
      while ((m = re.exec(src))) {
        const name = m[1]
        if (!/^(use|create|make|build|define)[A-Z]/.test(name)) continue
        const bs = src.indexOf('{', m.index + m[0].length - 1)
        if (bs < 0) continue
        const be = matchBrace(src, bs)
        if (be < 0) continue
        const body = src.slice(bs, be + 1)
        const retBody = findOwnReturnObject(body)
        if (retBody === null) continue
        const prev = factories.get(name)
        if (prev && prev.file !== f) { prev.ambiguous = true; continue }
        factories.set(name, {
          file: f,
          keys: topKeys(retBody),
          locals: localNamesOf(body),
          // 有展开就无法静态判定键集, 一律跳过而不是猜
          spread: /\.\.\.[A-Za-z_$]/.test(retBody),
        })
      }
    }
  }

  const problems = []
  for (const f of files) {
    const src = fs.readFileSync(f, 'utf8')
    for (const m of src.matchAll(/\bconst\s+([A-Za-z_$][\w$]*)\s*=\s*([A-Za-z_$][\w$]*)\s*\(/g)) {
      const varName = m[1]
      const facName = m[2]
      const fac = factories.get(facName)
      if (!fac || fac.spread || fac.ambiguous) continue
      const seen = new Map()
      for (const use of src.matchAll(new RegExp('\\b' + varName + '\\.([A-Za-z_$][\\w$]*)', 'g'))) {
        if (!seen.has(use[1])) seen.set(use[1], lineOf(src, use.index))
      }
      for (const [prop, line] of seen) {
        if (fac.keys.has(prop)) continue
        // 只报"本地定义了却没导出"; 不报动态构造的对象(那类必然全是假阳性)
        if (!fac.locals.has(prop)) continue
        problems.push(`${f}:${line}  ${varName}.${prop}  <- ${facName}() @ ${fac.file}`)
      }
    }
    for (const m of src.matchAll(/\bconst\s*\{([^}]*)\}\s*=\s*([A-Za-z_$][\w$]*)\s*\(/g)) {
      const fac = factories.get(m[2])
      if (!fac || fac.spread || fac.ambiguous || fac.file === f) continue
      for (const raw of m[1].split(',')) {
        const nm = raw.split(':')[0].replace(/[^\w$]/g, '')
        if (!nm || fac.keys.has(nm) || !fac.locals.has(nm)) continue
        problems.push(`${f}:${lineOf(src, m.index)}  {解构}.${nm}  <- ${m[2]}() @ ${fac.file}`)
      }
    }
  }
  return { count: factories.size, problems }
}

// ========== B 类: 命名导入 vs 目标模块实际导出 ==========
// 别名从 jsconfig.json 的 paths 读, 不硬编码 '@' -> src:
// 硬编码会在别名改动后静默失配(所有 @/ 导入解析不到 -> 全部静默跳过 -> 假绿)
// 专给 jsonc 用的去注释: 必须跳过字符串内部.
// 不能复用上面那个 stripComments -- 它会把 "@/*" 里的 // 当行注释吃掉, 使 "@/*": ["src/*"]
// 变成 "@*.ts" 之类的残句, JSON.parse 直接抛 -> aliases 为空 -> 所有 @/ 导入被静默跳过 = 假绿.
// (这个坑正是本脚本 SELFTEST 抓出来的, 别再改回去)
const stripJsonComments = (src) => {
  let out = ''
  let inStr = false
  let esc = false
  for (let i = 0; i < src.length; i++) {
    const c = src[i]
    if (inStr) {
      out += c
      if (esc) esc = false
      else if (c === '\\') esc = true
      else if (c === '"') inStr = false
      continue
    }
    if (c === '"') { inStr = true; out += c; continue }
    if (c === '/' && src[i + 1] === '/') { while (i < src.length && src[i] !== '\n') i++; out += '\n'; continue }
    if (c === '/' && src[i + 1] === '*') { i += 2; while (i < src.length && !(src[i] === '*' && src[i + 1] === '/')) i++; i++; continue }
    out += c
  }
  return out
}

const readAliases = () => {
  const aliases = []
  try {
    const raw = fs.readFileSync(path.resolve(process.cwd(), 'jsconfig.json'), 'utf8')
    const conf = JSON.parse(stripJsonComments(raw))
    const paths = conf?.compilerOptions?.paths ?? {}
    const baseUrl = conf?.compilerOptions?.baseUrl ?? '.'
    for (const [pattern, targets] of Object.entries(paths)) {
      if (!pattern.endsWith('/*') || !Array.isArray(targets) || !targets.length) continue
      const target = targets[0]
      if (!target.endsWith('/*')) continue
      aliases.push({ prefix: pattern.slice(0, -1), replacement: path.join(baseUrl, target.slice(0, -1)) })
    }
  } catch { /* 无 jsconfig 或格式异常: 只解析相对路径 */ }
  return aliases
}

// 抹掉 JS 注释但保持字符串长度不变(注释内容换成等量空格/保留换行), 这样后续 matchAll 的
// index 仍可直接换算行号.跳过字符串字面量内部, 避免把 'http://x' 里的 // 当注释.
//
// 只可用于 JS 源码, 不能整份喂 .vue -- 见下面 blankJsComments 的判例.
const blankOutCommentsInJs = (src) => {
  let out = ''
  let quote = null
  let esc = false
  for (let i = 0; i < src.length; i++) {
    const c = src[i]
    if (quote) {
      out += c
      if (esc) esc = false
      else if (c === '\\') esc = true
      else if (c === quote) quote = null
      continue
    }
    if (c === '"' || c === "'" || c === '`') { quote = c; out += c; continue }
    if (c === '/' && src[i + 1] === '/') {
      while (i < src.length && src[i] !== '\n') { out += ' '; i++ }
      out += '\n'
      continue
    }
    if (c === '/' && src[i + 1] === '*') {
      while (i < src.length && !(src[i] === '*' && src[i + 1] === '/')) { out += src[i] === '\n' ? '\n' : ' '; i++ }
      out += '  '
      i++
      continue
    }
    out += c
  }
  return out
}

// 对 .vue 只在 <script> 块内抹注释,模板区原样保留(等长,行号不变).
const blankJsComments = (src, file) => {
  if (!file.endsWith('.vue')) return blankOutCommentsInJs(src)
  let out = src
  for (const m of src.matchAll(/(<script[^>]*>)([\s\S]*?)(<\/script>)/g)) {
    const bodyStart = m.index + m[1].length
    const cleaned = blankOutCommentsInJs(m[2])
    // 等长替换: 保证后续按 index 换算的行号仍与原文一致
    out = out.slice(0, bodyStart) + cleaned + out.slice(bodyStart + m[2].length)
  }
  return out
}

// 返回只剩 JS 的等长文本:.vue 把 <script> 外全部抹空白再抹 JS 注释;纯 js/ts 只抹注释.
const jsRegionsOf = (src, file) => {
  if (!file.endsWith('.vue')) return blankOutCommentsInJs(src)
  const blank = (s) => s.replace(/[^\n]/g, ' ') // 保留换行, 其余变空格 => 长度与行号不变
  let out = ''
  let cursor = 0
  for (const m of src.matchAll(/(<script[^>]*>)([\s\S]*?)(<\/script>)/g)) {
    const bodyStart = m.index + m[1].length
    out += blank(src.slice(cursor, bodyStart))
    out += blankOutCommentsInJs(m[2])
    cursor = bodyStart + m[2].length
  }
  out += blank(src.slice(cursor))
  return out
}

// 解析模块导出面:set=本模块声明可采信;starFrom=export * 需递归源模块;namedFrom=export {X} from 必须回源核对,防 barrel 声明陈旧漏守卫.
const exportedNamesOf = (src) => {
  const set = new Set()
  for (const m of src.matchAll(/export\s+(?:const|let|var|function|class|async\s+function)\s+([A-Za-z_$][\w$]*)/g)) set.add(m[1])
  for (const m of src.matchAll(/export\s+(?:type|interface|enum)\s+([A-Za-z_$][\w$]*)/g)) set.add(m[1])
  if (/export\s+default/.test(src)) set.add('default')

  // `export { a, b as c } from './y.js'`: 记下 [对外名, 源模块里的原名, 源路径]
  const namedFrom = []
  for (const m of src.matchAll(/export\s*\{([^}]*)\}\s*from\s*['"]([^'"]+)['"]/g)) {
    for (const raw of m[1].split(',')) {
      const parts = raw.split(/\s+as\s+/)
      const origin = parts[0].replace(/[^\w$]/g, '')
      const exposed = (parts[1] ?? parts[0]).replace(/[^\w$]/g, '')
      if (origin && exposed) namedFrom.push({ exposed, origin, from: m[2] })
    }
  }
  // 不带 from 的 `export { a, b }`(本地符号再导出): 实体就在本模块, 可直接采信
  const localSrc = src.replace(/export\s*\{[^}]*\}\s*from\s*['"][^'"]+['"]/g, '')
  for (const m of localSrc.matchAll(/export\s*\{([^}]*)\}/g)) {
    for (const raw of m[1].split(',')) {
      const parts = raw.split(/\s+as\s+/)
      const nm = (parts[1] ?? parts[0]).replace(/[^\w$]/g, '')
      if (nm) set.add(nm)
    }
  }

  const starFrom = [...src.matchAll(/export\s*\*\s*(?!as\s)from\s*['"]([^'"]+)['"]/g)].map((m) => m[1])
  // `export * as ns from '...'` 是具名的命名空间导出, 不往外摊平, 单独记名
  for (const m of src.matchAll(/export\s*\*\s*as\s+([A-Za-z_$][\w$]*)\s+from/g)) set.add(m[1])
  return { set, starFrom, namedFrom }
}

const scanNamedImports = (files, aliases = readAliases()) => {
  const rawCache = new Map()
  // 收集导出同样要先抹注释: 被注释掉的 `// export const foo` 不是真导出,
  // 算进去会让"导入了已删除的导出"这类缺陷检不出来(假绿方向, 比误报更危险)
  const rawExportsOf = (f) => {
    if (!rawCache.has(f)) rawCache.set(f, exportedNamesOf(blankJsComments(fs.readFileSync(f, 'utf8'), f)))
    return rawCache.get(f)
  }

  const resolveModule = (fromFile, spec) => {
    let base = null
    for (const { prefix, replacement } of aliases) {
      if (spec.startsWith(prefix)) { base = path.join(replacement, spec.slice(prefix.length)); break }
    }
    if (base === null) {
      if (!spec.startsWith('.')) return null // 第三方包不查
      base = path.join(path.dirname(fromFile), spec)
    }
    for (const cand of [base, base + '.js', base + '.ts', base + '.mjs', base + '.vue', path.join(base, 'index.js'), path.join(base, 'index.ts'), path.join(base, 'index.vue')]) {
      try { if (fs.statSync(cand).isFile()) return cand } catch { /* 试下一个 */ }
    }
    return null
  }

  // 递归解析"该模块对外真正可见的名字"全集, 两条再导出链都要走:
  //
  //  `export * from './x.js'` -- 必须展开源模块.barrel 在本项目是主干
  //    (src/admin/libs/index.js 一口气 export * 十个模块), 114 处具名导入从中进货,
  //    跳过 = 对一整批现网导入完全不校验却宣称已兜住 = 比没有更糟的假绿.
  //  `export { X } from './y.js'` -- 必须**回源核对** X 在 y.js 里还在不在.
  //    只信 barrel 的表面声明, 则 y.js 改名/删除后 barrel 声明照旧, 扫描器照旧报绿.
  //    本项目 theme/index.js(163 处消费),lib.js(118),storage(61),web3(5) 都走这条链.
  //
  // resolved: 整条链是否都解析成功.有一环指向第三方包/解析不到(如 lib.js 的
  // `export { DateTime } from 'luxon'`)就不能下"此名不存在"的结论, 否则把合法导入误报成缺失.
  const expandCache = new Map()
  const visibleExportsOf = (file, seen = new Set()) => {
    if (expandCache.has(file)) return expandCache.get(file)
    if (seen.has(file)) return { names: new Set(), resolved: true } // 循环再导出: 本环不再贡献
    seen.add(file)
    const raw = rawExportsOf(file)
    const names = new Set(raw.set)
    let resolved = true

    for (const spec of raw.starFrom) {
      const target = resolveModule(file, spec)
      if (!target || target.endsWith('.vue')) { resolved = false; continue }
      const sub = visibleExportsOf(target, seen)
      for (const nm of sub.names) names.add(nm)
      if (!sub.resolved) resolved = false
    }

    // 逐条核对具名再导出.
    // 注意"不可判定"必须按名字算而不是按模块算: 早先把源解析不到时整个模块置
    // resolved=false, 结果 lib.js 那种"一条 export { DateTime } from 'luxon' + 多条本地源
    // 再导出"的模块里, 一条第三方再导出就让同模块其余具名再导出全部失去校验(假绿).
    // 现在只对"确实无法核对的那个名字"采信声明, 其余照常回源核对.
    for (const { exposed, origin, from } of raw.namedFrom) {
      const target = resolveModule(file, from)
      // 源指向第三方包/解析不到/.vue(导出由编译器合成): 这个名字无法核对, 采信声明
      if (!target || target.endsWith('.vue')) { names.add(exposed); continue }
      const sub = visibleExportsOf(target, seen)
      // 源里有 -> 采信; 源自身不可完全判定 -> 也采信(避免误报);
      // 源可完全判定却查无此名 -> 不加入, 消费面于是如实报出缺失(正是本条要修的漏洞)
      if (sub.names.has(origin) || !sub.resolved) names.add(exposed)
    }

    const out = { names, resolved }
    // 只缓存无环路径的结果(seen 只在本次递归内有效, 环内节点的结果不具普适性)
    if (seen.size === 1 || (raw.starFrom.length === 0 && raw.namedFrom.length === 0)) expandCache.set(file, out)
    return out
  }

  // DEBUG_BARREL=<模块路径> 打印该模块 export * 展开后的可见导出, 用于核实
  // barrel 真被展开成可枚举名字集(而不是靠 undecidable 静默放过).
  // 核实必须走这个真实代码路径, 别另抄一份实现 -- 抄的副本跟不上修复会得出过期结论(本会话踩过)
  if (process.env.DEBUG_BARREL) {
    const target = process.env.DEBUG_BARREL
    const info = visibleExportsOf(target)
    console.log(`${target}\n  可枚举 ${info.resolved} / 展开后名字数 ${info.names.size}`)
    console.log(`  抽样: ${[...info.names].slice(0, 8).join(', ')}`)
    process.exit(info.resolved && info.names.size > 0 ? 0 : 1)
  }

  const problems = []
  let checked = 0
  let unresolved = 0
  let undecidable = 0
  for (const f of files) {
    // 只在"JS 代码真实存在的区域"里找 import, 两层过滤缺一不可:
    //  .vue 只取 <script> 块内容 -- 脚本外(模板散文 / HTML 注释)出现的 import 语法
    //    是文档示例不是代码.判例: dialog_host.vue 第 2 行的 HTML 注释里写了
    //    `import { dialog } from '@/client/utils/dialog.js'`, 早先"抹掉 script 内注释后扫全文"
    //    的写法会把它计入校验数, 且一旦哪天示例里的名字不存在就报一条假缺陷.
    //  再抹掉 JS 注释 -- 代码区的文档注释同样爱写示例导入(如 storage/index.js 头注释).
    const src = jsRegionsOf(fs.readFileSync(f, 'utf8'), f)
    // 具名部分前可以带"默认导入 + 逗号": `import store, { useAppStore } from './store/index.js'`.
    // 早先正则要求 import 后紧跟 {, 这类整条漏掉(现网 4 处, 其中 3 处目标是 .js 主干模块) --
    // 目标模块的具名导出一漂移就完全不报 = 假绿.
    // 也允许 `import type { X }`(TS): type 前缀不影响具名部分的存在性.
    for (const m of src.matchAll(/import\s*(?:type\s+)?(?:[A-Za-z_$][\w$]*\s*,\s*)?\{([^}]*)\}\s*from\s*['"]([^'"]+)['"]/g)) {
      const spec = m[2]
      if (!spec.startsWith('.') && !aliases.some((a) => spec.startsWith(a.prefix))) continue
      const target = resolveModule(f, spec)
      // .vue 目标的导出由 vue 编译器合成, 静态看不到, 跳过(与 ESLint 侧豁免 default 同因)
      if (!target) { unresolved++; continue }
      if (target.endsWith('.vue')) continue
      const info = visibleExportsOf(target)
      // 再导出链有一环枚举不了(指向第三方包等)就不下结论, 避免把合法导入误报成缺失
      if (!info.resolved) { undecidable++; continue }
      checked++
      for (const raw of m[1].split(',')) {
        const nm = raw.split(/\s+as\s+/)[0].replace(/[^\w$]/g, '')
        if (!nm || nm === 'type' || info.names.has(nm)) continue
        problems.push(`${f}:${lineOf(src, m.index)}  import { ${nm} } from '${spec}'  -> 该模块并未导出此名 @ ${target}`)
      }
    }
  }
  return { problems: [...new Set(problems)], checked, unresolved, undecidable }
}

// ========== D 类: Pinia defineStore setup 形式 ==========
const scanStores = (files) => {
  const stores = new Map()
  for (const f of files) {
    const src = fs.readFileSync(f, 'utf8')
    for (const m of src.matchAll(/(?:export\s+)?const\s+([A-Za-z_$][\w$]*)\s*=\s*defineStore\s*\(/g)) {
      const arrow = src.indexOf('=>', m.index)
      if (arrow < 0) continue
      const bs = src.indexOf('{', arrow)
      if (bs < 0) continue
      const be = matchBrace(src, bs)
      if (be < 0) continue
      const body = src.slice(bs, be + 1)
      const ret = findOwnReturnObject(body)
      if (ret === null) continue
      stores.set(m[1], { file: f, keys: topKeys(ret), locals: localNamesOf(body), spread: /\.\.\.[A-Za-z_$]/.test(ret) })
    }
  }

  const PINIA_BUILTIN = ['$patch', '$reset', '$state', '$subscribe', '$dispose', '$id']
  const problems = []
  for (const f of files) {
    const src = fs.readFileSync(f, 'utf8')
    for (const m of src.matchAll(/\bconst\s+([A-Za-z_$][\w$]*)\s*=\s*([A-Za-z_$][\w$]*Store)\s*\(/g)) {
      const st = stores.get(m[2])
      if (!st || st.spread) continue
      const seen = new Map()
      for (const use of src.matchAll(new RegExp('\\b' + m[1] + '\\.([A-Za-z_$][\\w$]*)', 'g'))) {
        if (!seen.has(use[1])) seen.set(use[1], lineOf(src, use.index))
      }
      for (const [prop, line] of seen) {
        if (st.keys.has(prop) || !st.locals.has(prop) || PINIA_BUILTIN.includes(prop)) continue
        problems.push(`${f}:${line}  ${m[1]}.${prop}  <- ${m[2]}() @ ${st.file}`)
      }
    }
  }
  return { count: stores.size, problems }
}

// ========== C 类: 模板对非 setup 绑定取 .value ==========
const TEMPLATE_GLOBALS = new Set(['$t', '$tm', '$te', '$d', '$n', '$slots', '$attrs', '$props', '$refs', '$el', '$route', '$router', '$store', 'Math', 'JSON', 'Object', 'Array', 'String', 'Number', 'Boolean', 'Date', 'console', 'window', 'document', 'undefined', 'null', 'true', 'false', 'item', 'row', 'index', 'scope', 'props', 'node', 'data'])

const setupBindingsOf = (script) => {
  const bind = new Set()
  for (const m of script.matchAll(/\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)/g)) bind.add(m[1])
  for (const m of script.matchAll(/\bfunction\s+([A-Za-z_$][\w$]*)/g)) bind.add(m[1])
  for (const m of script.matchAll(/\b(?:const|let|var)\s*\{([^}]*)\}\s*=/g)) {
    for (const raw of m[1].split(',')) { const nm = raw.split(':').pop().replace(/[^\w$]/g, ''); if (nm) bind.add(nm) }
  }
  for (const m of script.matchAll(/\b(?:const|let|var)\s*\[([^\]]*)\]\s*=/g)) {
    for (const raw of m[1].split(',')) { const nm = raw.replace(/[^\w$]/g, ''); if (nm) bind.add(nm) }
  }
  for (const m of script.matchAll(/import\s+([A-Za-z_$][\w$]*)\s*(?:,|from)/g)) bind.add(m[1])
  for (const m of script.matchAll(/import\s*\{([^}]*)\}/g)) {
    for (const raw of m[1].split(',')) { const nm = raw.split(/\s+as\s+/).pop().replace(/[^\w$]/g, ''); if (nm) bind.add(nm) }
  }
  for (const m of script.matchAll(/import\s*\*\s*as\s+([A-Za-z_$][\w$]*)/g)) bind.add(m[1])
  for (const m of script.matchAll(/defineProps\s*(?:<[^>]*>)?\s*\(\s*\{([\s\S]*?)\}\s*\)/g)) {
    for (const km of m[1].matchAll(/^\s*([A-Za-z_$][\w$]*)\s*:/gm)) bind.add(km[1])
  }
  for (const m of script.matchAll(/defineProps\s*\(\s*\[([^\]]*)\]/g)) {
    for (const raw of m[1].split(',')) { const nm = raw.replace(/[^\w$]/g, ''); if (nm) bind.add(nm) }
  }
  return bind
}

const scanTemplateValue = (files) => {
  const problems = []
  for (const f of files) {
    const src = fs.readFileSync(f, 'utf8')
    const sm = src.match(/<script\s+setup[^>]*>([\s\S]*?)<\/script>/)
    const tm = src.match(/<template>([\s\S]*)<\/template>/)
    if (!sm || !tm) continue
    const tpl = tm[1]
    const bind = setupBindingsOf(sm[1])

    // v-for / v-slot 引入的局部名要豁免
    const local = new Set()
    for (const m of tpl.matchAll(/v-for\s*=\s*["']\s*\(?([^)"']+?)\)?\s+(?:in|of)\s/g)) {
      for (const raw of m[1].split(',')) { const nm = raw.replace(/[^\w$]/g, ''); if (nm) local.add(nm) }
    }
    for (const m of tpl.matchAll(/(?:v-slot(?::[\w-]+)?|#[\w-]+)\s*=\s*["']\s*\{?([^}"']*)\}?\s*["']/g)) {
      for (const raw of m[1].split(',')) { const nm = raw.split(':').pop().replace(/[^\w$]/g, ''); if (nm) local.add(nm) }
    }

    // 只看绑定表达式(属性值与 {{ }}), 避开纯文本
    const exprs = []
    for (const m of tpl.matchAll(/(?::|v-[\w-]+(?::[\w-]+)?|@[\w.-]+)\s*=\s*"([^"]*)"/g)) exprs.push([m[1], m.index])
    for (const m of tpl.matchAll(/\{\{([\s\S]*?)\}\}/g)) exprs.push([m[1], m.index])

    const tplOffset = src.slice(0, src.indexOf(tm[0])).split('\n').length - 1
    for (const [expr, at] of exprs) {
      for (const m of expr.matchAll(/\b([A-Za-z_$][\w$]*)\s*\.\s*value\b/g)) {
        const nm = m[1]
        // 必须是链首: list.keyword.value / $event.target.value 里的 keyword/target 不是独立名字
        if (expr.slice(0, m.index).match(/[.?\w$]\s*$/)) continue
        if (bind.has(nm) || local.has(nm) || TEMPLATE_GLOBALS.has(nm)) continue
        problems.push(`${f}:~${tpl.slice(0, at).split('\n').length + tplOffset}  ${nm}.value  (模板取 .value 但 ${nm} 不是 setup 顶层绑定)`)
      }
    }
  }
  return { problems: [...new Set(problems)] }
}

// ========== E 类: 父组件调子组件未 defineExpose 的成员 ==========
// 原生 DOM ref 的常见成员: 父组件对普通元素 ref 取这些不算缺陷
const DOM_MEMBERS = new Set(['value', '$el', '$refs', 'focus', 'blur', 'scrollTop', 'scrollHeight', 'scrollIntoView', 'getBoundingClientRect', 'offsetWidth', 'offsetHeight', 'click', 'contains', 'querySelector', 'style', 'classList', 'addEventListener', 'removeEventListener'])
const ARRAY_MEMBERS = new Set(['length', ...Object.getOwnPropertyNames(Array.prototype)])

const kebab = (s) => s.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()

const scanExpose = (files) => {
  const comps = new Map()
  for (const f of files) {
    const src = fs.readFileSync(f, 'utf8')
    const sm = src.match(/<script\s+setup[^>]*>([\s\S]*?)<\/script>/)
    const info = { setup: !!sm, exposed: null, exposeSpread: false }
    if (sm) {
      const script = stripComments(sm[1])
      const em = script.match(/defineExpose\s*\(/)
      if (em) {
        const open = script.indexOf('(', em.index)
        const close = matchParen(script, open)
        const body = close > 0 ? script.slice(open + 1, close) : ''
        info.exposed = new Set()
        if (/\.\.\.[A-Za-z_$]/.test(body)) info.exposeSpread = true
        for (const m of body.matchAll(/(?:^|[,{\s])([A-Za-z_$][\w$]*)\s*(?:[,:}]|$)/g)) info.exposed.add(m[1])
      }
    }
    comps.set(path.resolve(f), info)
  }

  const resolveVue = (fromFile, spec) => {
    let base
    if (spec.startsWith('@/')) base = path.join(ROOT, spec.slice(2))
    else if (spec.startsWith('.')) base = path.join(path.dirname(fromFile), spec)
    else return null
    for (const cand of [base, base + '.vue', path.join(base, 'index.vue')]) {
      try { if (fs.statSync(cand).isFile()) return path.resolve(cand) } catch { /* 试下一个 */ }
    }
    return null
  }

  const problems = []
  for (const f of files) {
    const src = fs.readFileSync(f, 'utf8')
    const sm = src.match(/<script\s+setup[^>]*>([\s\S]*?)<\/script>/)
    if (!sm) continue
    const script = stripComments(sm[1])
    const tplMatch = src.match(/<template>([\s\S]*)<\/template>/)
    const tpl = tplMatch ? tplMatch[1] : ''
    const arrayRefs = new Set([...script.matchAll(/(?:\b(?:const|let)\s+|,\s*)([A-Za-z_$][\w$]*)\s*=\s*(?:ref|shallowRef)\s*\(\s*\[/g)].map((match) => match[1]))

    const children = new Map()
    // 组件默认导入后面可以再跟具名部分: `import Foo, { KEYS } from './foo.vue'`(现网有此写法).
    // 不容许这个尾巴会整条漏掉该组件, 将来给它挂 ref 就静默失守
    for (const m of script.matchAll(/import\s+([A-Z][\w$]*)\s*(?:,\s*\{[^}]*\})?\s*from\s*['"]([^'"]+\.vue)['"]/g)) {
      const target = resolveVue(f, m[2])
      if (target) children.set(m[1], target)
    }

    for (const [tag, target] of children) {
      const info = comps.get(target)
      if (!info || !info.setup || info.exposeSpread) continue
      const tagPat = new RegExp('<(?:' + tag + '|' + kebab(tag) + ')\\b[^>]*?\\bref\\s*=\\s*"([A-Za-z_$][\\w$]*)"', 'g')
      for (const tm of tpl.matchAll(tagPat)) {
        const refName = tm[1]
        const seen = new Map()
        for (const um of script.matchAll(new RegExp('\\b' + refName + '\\s*\\.\\s*value\\s*\\??\\.\\s*([A-Za-z_$][\\w$]*)', 'g'))) {
          if (arrayRefs.has(refName) && ARRAY_MEMBERS.has(um[1])) continue
          if (!seen.has(um[1])) seen.set(um[1], lineOf(sm[1], um.index))
        }
        if (arrayRefs.has(refName)) {
          for (const um of script.matchAll(new RegExp('\\b' + refName + '\\s*\\.\\s*value\\s*\\[[^\\]]+\\]\\s*\\??\\.\\s*([A-Za-z_$][\\w$]*)', 'g'))) {
            if (!seen.has(um[1])) seen.set(um[1], lineOf(sm[1], um.index))
          }
          // 数组方法属于集合,回调参数上的成员才属于子组件实例.
          const callbacks = new RegExp('\\b' + refName + '\\s*\\.\\s*value\\s*\\.\\s*(?:every|some|find|findIndex|filter|map|flatMap|forEach)\\s*\\(\\s*\\(?\\s*([A-Za-z_$][\\w$]*)\\s*(?:,\\s*[A-Za-z_$][\\w$]*\\s*)*\\)?\\s*=>', 'g')
          for (const callback of script.matchAll(callbacks)) {
            const open = script.indexOf('(', callback.index)
            const close = matchParen(script, open)
            if (close < 0) continue
            const body = script.slice(callback.index + callback[0].length, close)
            for (const member of body.matchAll(new RegExp('\\b' + callback[1] + '\\s*\\??\\.\\s*([A-Za-z_$][\\w$]*)', 'g'))) {
              if (!seen.has(member[1])) seen.set(member[1], lineOf(sm[1], callback.index))
            }
          }
        }
        for (const [prop] of seen) {
          if (DOM_MEMBERS.has(prop)) continue
          const rel = path.relative(process.cwd(), target)
          if (info.exposed === null) problems.push(`${f}  ${refName}.value.${prop}  -> <${tag}> 无 defineExpose(完全封闭) @ ${rel}`)
          else if (!info.exposed.has(prop)) problems.push(`${f}  ${refName}.value.${prop}  -> <${tag}> defineExpose 未含此名 @ ${rel}`)
        }
      }
    }
  }
  return { problems: [...new Set(problems)] }
}

// ========== 注入自测: 确认各类扫描器没有空转 ==========
const runSelfTest = () => {
  const probeName = '__scan_probe__'
  const probe = path.join(ROOT, probeName)
  fs.mkdirSync(probe, { recursive: true })
  const write = (name, body) => fs.writeFileSync(path.join(probe, name), body)

  write('factory.js', 'import { ref } from "vue"\nexport const useProbeThing = () => {\n  const shown = ref(1)\n  const ghostKey = ref(2)\n  return { shown }\n}\n')
  write('factory_use.js', 'import { useProbeThing } from "./factory.js"\nconst probe = useProbeThing()\nconsole.log(probe.ghostKey.value)\n')
  // B 类探针刻意走 @/ 别名: 只用相对路径试不出"别名解析失效"这一失败模式,
  // 而那正是 ESLint 方案翻车的地方(resolver 接不上 @/ -> 静默跳过 -> 假绿)
  write('exporter.js', 'export const realExport = () => 1\n')
  write('importer.js', `import { realExport, ghostExport } from '@/${probeName}/exporter.js'\nconsole.log(realExport, ghostExport)\n`)
  // barrel 探针: 经 export * 汇总模块进货时也必须校验.
  // 曾因 `if (star) continue` 把这类整批跳过(本项目 114 处具名导入走 barrel), 却对外宣称已兜住 = 假绿.
  // 两条断言: 穿过 barrel 的假名要报(ghostBarrel), 穿过 barrel 的真名不许报(realBarrel)
  write('barrel_src.js', 'export const realBarrel = () => 1\n')
  write('barrel.js', "export * from './barrel_src.js'\n")
  write('barrel_use.js', `import { realBarrel, ghostBarrel } from '@/${probeName}/barrel.js'\nconsole.log(realBarrel, ghostBarrel)\n`)
  // 具名再导出探针: `export { X } from './y.js'` 必须回源核对.
  // reSrc 里只有 keptName, 而 named.js 还声明再导出 driftedName(模拟底层改名后 barrel 未同步)
  // -> 消费 driftedName 必须报缺失; 消费 keptName 不许报;
  //   经第三方包再导出的 thirdPartyName 无法枚举, 也不许报(不可判定不下结论)
  write('re_src.js', 'export const keptName = () => 1\n')
  write('named.js', "export { keptName } from './re_src.js'\nexport { driftedName } from './re_src.js'\nexport { DateTime } from 'luxon'\n")
  write('named_use.js', `import { keptName, driftedName, DateTime } from '@/${probeName}/named.js'\nconsole.log(keptName, driftedName, DateTime)\n`)
  // 注释探针(两个方向都要验):
  //  注释里的示例导入不许被当真 -- commentOnlyName 只出现在注释里, 报了就是误报
  //    (判例: storage/index.js 头注释写了 import { RelayKeys }, 而 RelayKeys 并不存在)
  //  被注释掉的 export 不许算作真导出 -- ghostCommented 只在注释里 export, 必须报缺失
  write('commented.js', '// import { commentOnlyName } from "./exporter.js"\nexport const realLive = () => 1\n// export const ghostCommented = () => 2\n')
  write('commented_use.js', `import { realLive, ghostCommented } from '@/${probeName}/commented.js'\nconsole.log(realLive, ghostCommented)\n`)
  // 模板散文含 `/*` 的 .vue: 曾因整份文件去注释而把 <script> 连带真实 import 全吞掉,
  // 该文件于此完全不校验且不报错(假绿).探针的 ghostFromVue 必须仍被检出.
  write('tpl_slash.vue', `<template>\n  <div>通配符说明: 如 * -> z-ai/* 将 a 映射为 z-ai/a</div>\n</template>\n\n<script setup>\nimport { realExport, ghostFromVue } from '@/${probeName}/exporter.js'\nconsole.log(realExport, ghostFromVue)\n</script>\n`)
  // <script> 块外的 import 语法是文档示例不是代码, 不许计入,更不许报缺失.
  // 判例: dialog_host.vue 第 2 行 HTML 注释里就写着一条示例导入.
  // 探针在 HTML 注释与模板文本里各放一条查无此名的示例, 报了就是误报.
  write('outside.vue', `<!-- 用法: import { ghostInHtmlComment } from '@/${probeName}/exporter.js' -->\n<template>\n  <div>示例: import { ghostInTemplate } from '@/${probeName}/exporter.js'</div>\n</template>\n\n<script setup>\nimport { realExport } from '@/${probeName}/exporter.js'\nconsole.log(realExport)\n</script>\n`)
  // "默认导入 + 具名导入"混合写法: 早先正则要求 import 后紧跟 {, 这类整条漏掉(现网 4 处).
  // defExporter 有 default 与 realExport, 没有 ghostAfterDefault -> 必须报缺失
  write('def_exporter.js', 'export const realExport2 = () => 1\nexport default { a: 1 }\n')
  write('def_use.js', `import someDefault, { realExport2, ghostAfterDefault } from '@/${probeName}/def_exporter.js'\nconsole.log(someDefault, realExport2, ghostAfterDefault)\n`)
  // E 类同款: 组件默认导入后跟具名部分, 不容许这个尾巴会整条漏掉该组件
  write('mixed_child.vue', '<template><div>c</div></template>\n<script setup>\nconst realMethod2 = () => 1\nconst ghostMixed = () => 2\ndefineExpose({ realMethod2 })\n</script>\n<script>\nexport const SOME_KEYS = [1]\n</script>\n')
  write('mixed_parent.vue', "<template><MixedChild ref=\"mixedRef\" /></template>\n<script setup>\nimport { ref } from 'vue'\nimport MixedChild, { SOME_KEYS } from './mixed_child.vue'\nconst mixedRef = ref(null)\nconst go = () => mixedRef.value.ghostMixed(SOME_KEYS)\n</script>\n")
  write('store.js', 'import { defineStore } from "pinia"\nimport { ref } from "vue"\nexport const useProbeStore = defineStore("probe", () => {\n  const shown = ref(1)\n  const ghostRow = ref(2)\n  return {\n    // 分区注释\n    shown,\n  }\n})\n')
  write('store_use.js', 'import { useProbeStore } from "./store.js"\nconst store = useProbeStore()\nconsole.log(store.ghostRow)\n')
  write('tpl.vue', '<template>\n  <div v-if="ghostFlag.value">x</div>\n</template>\n\n<script setup>\nimport { ref } from "vue"\nconst realFlag = ref(1)\n</script>\n')
  write('child.vue', '<template><div>c</div></template>\n<script setup>\nconst realMethod = () => 1\nconst ghostMethod = () => 2\ndefineExpose({ realMethod })\n</script>\n')
  write('parent.vue', '<template><Child ref="childRef" /></template>\n<script setup>\nimport { ref } from "vue"\nimport Child from "./child.vue"\nconst childRef = ref(null)\nconst go = () => childRef.value.ghostMethod()\n</script>\n')
  write('array_parent.vue', '<template><Child v-for="id in [1, 2]" :key="id" ref="childRefs" /></template>\n<script setup>\nimport { ref } from "vue"\nimport Child from "./child.vue"\nconst childRefs = ref([])\nconst valid = () => childRefs.value.every((child) => child.realMethod())\nconst count = () => childRefs.value.length\nconst invalidCallback = () => childRefs.value.every((child) => child.ghostArrayCallback())\nconst invalidIndex = () => childRefs.value[0].ghostArrayIndex()\n</script>\n')
  write('scalar_array_method.vue', '<template><Child ref="childRef" /></template>\n<script setup>\nimport { ref } from "vue"\nimport Child from "./child.vue"\nconst childRef = ref(null)\nconst go = () => childRef.value.every()\n</script>\n')
  write('multi_array_parent.vue', '<template><Child v-for="id in [1, 2]" :key="id" ref="childRefs" /></template>\n<script setup>\nimport { ref } from "vue"\nimport Child from "./child.vue"\nconst scalar = ref(), childRefs = ref([])\nconst valid = () => childRefs.value.every((child) => child.realMethod())\nconst invalid = () => childRefs.value.some((child) => child.ghostMultiArray())\n</script>\n')

  const codeFiles = collectFiles(ROOT, (n) => /\.(js|ts|vue)$/.test(n))
  const vueFiles = collectFiles(ROOT, (n) => n.endsWith('.vue'))
  const probeAliases = readAliases().map((alias) => alias.prefix === '@/' ? { ...alias, replacement: path.resolve(ROOT) } : alias)
  const b = scanNamedImports(codeFiles, probeAliases)
  const e = scanExpose(vueFiles)
  const checks = [
    ['A', scanFactories(codeFiles).problems, 'ghostKey'],
    ['B', b.problems, 'ghostExport'],
    ['D', scanStores(codeFiles).problems, 'ghostRow'],
    ['C', scanTemplateValue(vueFiles).problems, 'ghostFlag'],
    ['E', e.problems, 'ghostMethod'],
    ['E-混合导入', e.problems, 'ghostMixed'],
    ['E-数组回调', e.problems, 'ghostArrayCallback'],
    ['E-数组下标', e.problems, 'ghostArrayIndex'],
    ['E-多变量数组声明', e.problems, 'ghostMultiArray'],
    ['E-单实例数组方法名', e.problems.filter((problem) => problem.includes('scalar_array_method.vue')), '.every'],
  ]
  // B 类额外断言: "误报为零"也要验 -- realExport / realBarrel 都是合法导入, 不许出现在结果里,
  // 否则就是把大批合法 @/ 导入刷成噪音的那种失败(ESLint 方案的翻车模式)
  const namedDriftHit = b.problems.some((p) => p.includes('driftedName'))
  const outsideFp = b.problems.some((p) => p.includes('ghostInHtmlComment') || p.includes('ghostInTemplate'))
  const afterDefaultHit = b.problems.some((p) => p.includes('ghostAfterDefault'))
  const falsePositive = b.problems.some((p) => p.includes('realExport') || p.includes('realBarrel') || p.includes('realLive') || p.includes('commentOnlyName') || p.includes('keptName') || p.includes('DateTime'))
  const barrelHit = b.problems.some((p) => p.includes('ghostBarrel'))
  const commentedHit = b.problems.some((p) => p.includes('ghostCommented'))
  const vueSlashHit = b.problems.some((p) => p.includes('ghostFromVue'))
  fs.rmSync(probe, { recursive: true, force: true })

  let ok = true
  const arrayFalsePositive = e.problems.some((problem) => problem.includes('array_parent.vue') && /\.value\.(?:every|length|realMethod)\s/.test(problem))
  if (arrayFalsePositive) ok = false
  console.log(`  E 类数组误报: ${arrayFalsePositive ? 'FAIL' : 'PASS (集合方法与已公开的子组件方法未被误报)'}`)
  for (const [label, problems, needle] of checks) {
    const hit = problems.some((p) => p.includes(needle))
    if (!hit) ok = false
    console.log(`  ${label} 类: ${hit ? 'PASS' : 'FAIL'} (注入 ${needle} ${hit ? '已检出' : '未检出'})`)
  }
  if (!barrelHit) ok = false
  console.log(`  B 类 barrel: ${barrelHit ? 'PASS' : 'FAIL'} (穿过 export * 的 ghostBarrel ${barrelHit ? '已检出' : '未检出'})`)
  if (!commentedHit) ok = false
  console.log(`  B 类注释: ${commentedHit ? 'PASS' : 'FAIL'} (被注释掉的 export 未被当成真导出)`)
  if (!namedDriftHit) ok = false
  console.log(`  B 类具名再导出: ${namedDriftHit ? 'PASS' : 'FAIL'} (export { X } from 的源漂移 ${namedDriftHit ? '已检出' : '未检出'})`)
  if (!vueSlashHit) ok = false
  console.log(`  B 类 vue模板: ${vueSlashHit ? 'PASS' : 'FAIL'} (模板散文含 /* 时 script 内导入仍被校验)`)
  if (!afterDefaultHit) ok = false
  console.log(`  B 类默认+具名: ${afterDefaultHit ? 'PASS' : 'FAIL'} (import X, { Y } 混合写法的具名部分 ${afterDefaultHit ? '已校验' : '被漏掉'})`)
  if (outsideFp) ok = false
  console.log(`  B 类脚本外: ${outsideFp ? 'FAIL (HTML注释/模板里的示例导入被当真)' : 'PASS (script 块外的示例导入未被计入)'}`)
  if (falsePositive) ok = false
  console.log(`  B 类误报: ${falsePositive ? 'FAIL (合法导入或注释里的示例被误报)' : 'PASS (合法导入未被误报)'}`)
  console.log(ok ? '\n自测通过: 五类扫描器均有效' : '\n自测失败: 上面标 FAIL 的那类已失效, 其"无问题"结论不可信')
  return ok
}

const main = () => {
  if (process.env.SELFTEST) {
    console.log('注入自测(临时写入假缺陷, 跑完即删):')
    process.exit(runSelfTest() ? 0 : 1)
  }

  const codeFiles = collectFiles(ROOT, (n) => /\.(js|ts|vue)$/.test(n))
  const vueFiles = collectFiles(ROOT, (n) => n.endsWith('.vue'))

  const a = scanFactories(codeFiles)
  const b = scanNamedImports(codeFiles)
  const d = scanStores(codeFiles)
  const c = scanTemplateValue(vueFiles)
  const e = scanExpose(vueFiles)

  console.log(`扫描 ${ROOT}/ : ${codeFiles.length} 个 js/ts/vue, ${vueFiles.length} 个 vue`)
  console.log(`工厂函数 ${a.count} 个, defineStore ${d.count} 个`)
  // 把"实际校验了多少条导入"打出来: B 类静默跳过解析不到的目标,
  // 若某次改动让别名失配, 这个数会断崖式下跌 -- 不打出来就只看到一片"无问题"
  console.log(`具名导入实际校验 ${b.checked} 条 (目标解析不到 ${b.unresolved} 条, 再导出链不可枚举 ${b.undecidable} 条)\n`)

  const sections = [
    ['A 类: 工厂/composable 内定义但漏在 return', a.problems],
    ['B 类: 具名导入但目标模块无此导出', b.problems],
    ['C 类: 模板对非 setup 绑定取 .value', c.problems],
    ['D 类: Pinia store 内定义但漏在 return', d.problems],
    ['E 类: 父组件调子组件未 defineExpose 的成员', e.problems],
  ]
  let total = 0
  for (const [title, problems] of sections) {
    total += problems.length
    console.log(`== ${title} (${problems.length}) ==`)
    console.log(problems.length ? problems.map((p) => '  ' + p).join('\n') : '  无')
    console.log('')
  }

  console.log(total ? `共 ${total} 处待处理` : '未发现同类问题')
  process.exit(total ? 1 : 0)
}

main()
