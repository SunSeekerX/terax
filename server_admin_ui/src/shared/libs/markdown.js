// shared/libs/markdown.js - 统一 Markdown 渲染工具
import { Marked } from 'marked'
import { markedHighlight } from 'marked-highlight'
import markedKatex from 'marked-katex-extension'
import DOMPurify from 'dompurify'
import hljs from 'highlight.js/lib/core'
import javascript from 'highlight.js/lib/languages/javascript'
import typescript from 'highlight.js/lib/languages/typescript'
import python from 'highlight.js/lib/languages/python'
import json from 'highlight.js/lib/languages/json'
import bash from 'highlight.js/lib/languages/bash'
import xml from 'highlight.js/lib/languages/xml'
import css from 'highlight.js/lib/languages/css'
import sql from 'highlight.js/lib/languages/sql'
import yaml from 'highlight.js/lib/languages/yaml'
import markdownLang from 'highlight.js/lib/languages/markdown'
import go from 'highlight.js/lib/languages/go'
import rust from 'highlight.js/lib/languages/rust'
import java from 'highlight.js/lib/languages/java'
import c from 'highlight.js/lib/languages/c'
import cpp from 'highlight.js/lib/languages/cpp'
import csharp from 'highlight.js/lib/languages/csharp'
import php from 'highlight.js/lib/languages/php'
import ruby from 'highlight.js/lib/languages/ruby'
import kotlin from 'highlight.js/lib/languages/kotlin'
import swift from 'highlight.js/lib/languages/swift'
import dockerfile from 'highlight.js/lib/languages/dockerfile'
import ini from 'highlight.js/lib/languages/ini'
import diff from 'highlight.js/lib/languages/diff'
import plaintext from 'highlight.js/lib/languages/plaintext'
import 'katex/dist/katex.min.css'

// 语言注册:id -> 库 + 常见别名,覆盖日常回复里绝大多数代码块
const LANGS = {
  javascript: [javascript, ['js', 'jsx', 'mjs', 'cjs']],
  typescript: [typescript, ['ts', 'tsx']],
  python: [python, ['py']],
  json: [json, ['jsonc']],
  bash: [bash, ['sh', 'shell', 'zsh']],
  xml: [xml, ['html', 'vue', 'svg', 'xhtml']],
  css: [css, ['scss', 'less']],
  sql: [sql, []],
  yaml: [yaml, ['yml']],
  markdown: [markdownLang, ['md']],
  go: [go, ['golang']],
  rust: [rust, ['rs']],
  java: [java, []],
  c: [c, ['h']],
  cpp: [cpp, ['c++', 'cc', 'hpp']],
  csharp: [csharp, ['cs']],
  php: [php, []],
  ruby: [ruby, ['rb']],
  kotlin: [kotlin, ['kt']],
  swift: [swift, []],
  dockerfile: [dockerfile, ['docker']],
  ini: [ini, ['toml']],
  diff: [diff, ['patch']],
  plaintext: [plaintext, ['text', 'txt']],
}
for (const [name, [lang, aliases]] of Object.entries(LANGS)) {
  hljs.registerLanguage(name, lang)
  for (const a of aliases) hljs.registerLanguage(a, lang)
}

// 供代码块组件用:给定 code+lang 返回高亮后的 HTML(未注册语言转义原样返回)
export const highlightCode = (code, lang) => {
  if (lang && hljs.getLanguage(lang)) {
    try {
      return hljs.highlight(code, { language: lang }).value
    } catch {
      /* fall through */
    }
  }
  return escapeHtml(code)
}

const escapeHtml = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

// GitHub Alert(提示块):> [!NOTE] / [!TIP] / [!IMPORTANT] / [!WARNING] / [!CAUTION]
// 五种类型 -> 图标 + 主题色类(样式在使用方 .md-body/.md-alert 下).类型标签走 data-attr,UI 文案由 CSS ::before 或渲染时插入
const ALERT_TYPES = {
  note: { cls: 'md-alert-note', icon: '' },
  tip: { cls: 'md-alert-tip', icon: '' },
  important: { cls: 'md-alert-important', icon: '' },
  warning: { cls: 'md-alert-warning', icon: '' },
  caution: { cls: 'md-alert-caution', icon: '' },
}
const ALERT_RE = /^\s*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*/i

// DEC_20260726_101505 marked 工厂:默认转义 HTML;allowHtml 经 DOMPurify.
const createMarked = (allowHtml) => {
  const m = new Marked(
    markedHighlight({
      langPrefix: 'hljs language-',
      emptyLangClass: 'hljs',
      highlight(code, lang) {
        if (lang && hljs.getLanguage(lang)) {
          try {
            return hljs.highlight(code, { language: lang }).value
          } catch {
            /* fall through */
          }
        }
        // 未注册的语言直接返回转义后的原始代码
        return escapeHtml(code)
      },
    }),
  )

  m.use({
    breaks: true,
    gfm: true,
    // 安全:walkTokens 钩子清洗 link/image href,不干扰内部 Markdown 解析
    walkTokens(token) {
      if (token.type === 'link' && !/^(https?:\/\/|mailto:|#)/i.test(token.href)) {
        token.href = '#'
      }
      if (token.type === 'image' && !/^(https?:\/\/|data:image\/)/i.test(token.href)) {
        token.href = ''
      }
    },
    // 安全:默认转义所有原始 HTML,阻断 <script>,<img onerror=...> 等注入;
    // allowHtml 模式保留原样,由下方 DOMPurify 统一清洗(与被收口的三处自造实现等价)
    renderer: {
      html({ text }) {
        return allowHtml ? text : escapeHtml(text)
      },
      // GitHub Alert:blockquote 首行是 [!TYPE] 时渲染成带图标的提示块;否则回退默认引用块
      blockquote({ tokens }) {
        const first = tokens?.[0]
        const lead = first?.type === 'paragraph' ? first.text || '' : ''
        const m = lead.match(ALERT_RE)
        if (m) {
          const type = m[1].toLowerCase()
          const meta = ALERT_TYPES[type]
          // 正常渲染内部,再从输出 HTML 去掉首个 [!TYPE] 标记(marked 从 inline token 再解析,改 raw 无效,故在输出层剥离)
          const inner = this.parser
            .parse(tokens)
            .replace(/(<p>)\s*\[![A-Za-z]+\]\s*\n?/i, '$1')
            .replace(/^<p><\/p>\n?/, '')
          return `<div class="md-alert ${meta.cls}"><div class="md-alert-title"><span class="md-alert-icon">${meta.icon}</span><span>${type.toUpperCase()}</span></div>${inner}</div>`
        }
        return `<blockquote>${this.parser.parse(tokens)}</blockquote>`
      },
    },
    // 链接加 target="_blank"(不覆盖 link renderer,保留内部 Markdown 解析)
    hooks: {
      postprocess(html) {
        return html.replace(/<a href=/g, '<a target="_blank" rel="noopener noreferrer" href=')
      },
    },
  })

  // 数学公式:$...$ 行内,$$...$$ 块级(katex 渲染);非法公式不抛错,标红显示
  m.use(markedKatex({ throwOnError: false, nonStandard: true }))
  return m
}

const markedEscaped = createMarked(false)
const markedAllowHtml = createMarked(true)

// renderMarkdown 渲染 Markdown.
// 默认转义全部原始 HTML(公告等不可信内容);opts.allowHtml=true 时保留 HTML 但过 DOMPurify--
// 后者等价于被收口的三处自造实现 DOMPurify.sanitize(marked.parse(md)),换过来零行为回归,
// DEC_20260726_101505 同时白拿 GitHub Alert / KaTeX / 代码高亮 / 链接安全这些只有统一件有的能力
// opts.headingIds=true:为 h1-h6 注入与 extractMarkdownToc 同序同 id 的锚点(TOC 跳转用)
// opts.tableScroll:默认 true,表格外包 .md-table-wrap 横向滚动(公告/通用 ann-markdown);
//   传 false 关闭.聊天 chat_markdown 会先拆 plain wrap 再挂工具条,避免双层滚动
export const renderMarkdown = (content, opts) => {
  if (!content) return ''
  let html = opts?.allowHtml ? DOMPurify.sanitize(markedAllowHtml.parse(content)) : markedEscaped.parse(content)
  if (opts?.headingIds) {
    const toc = extractMarkdownToc(content)
    let i = 0
    html = String(html).replace(/<h([1-6])(\s[^>]*)?>/gi, (match, level, attrs = '') => {
      if (i >= toc.length) return match
      if (/\sid\s*=/i.test(attrs || '')) {
        i++
        return match
      }
      const id = toc[i++].id
      return `<h${level}${attrs || ''} id="${escapeHtml(id)}">`
    })
    // allowHtml 路径再过一次净化;id 为自生成 slug,默认转义路径无需再 sanitize
    if (opts?.allowHtml) html = DOMPurify.sanitize(html)
  }
  // 默认包表格横滑容器;与 .ann-markdown overflow-x:hidden 配套,避免宽表撑开文档流
  if (opts?.tableScroll !== false) {
    html = String(html).replace(/<table\b[\s\S]*?<\/table>/gi, (table) => {
      if (table.includes('md-table-wrap')) return table
      return `<div class="md-table-wrap">${table}</div>`
    })
  }
  return html
}

// 标题 slug:保留字母数字与 CJK,空格变连字符,供 TOC 锚点
const slugifyHeading = (text) => {
  const s = String(text || '')
    .replace(/[*_`~\[\]()#!]/g, '')
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, '')
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
  return s || 'section'
}

// 从 Markdown 源提取目录(跳过围栏代码块;仅 ATX # 标题)
// 返回 [{ id, level, text }],id 与 renderMarkdown({ headingIds: true }) 注入顺序一致
export const extractMarkdownToc = (content) => {
  if (!content) return []
  const items = []
  const used = new Map()
  let inFence = false
  const fenceRe = /^\s*([`~]{3,})/
  for (const raw of String(content).split('\n')) {
    if (fenceRe.test(raw)) {
      inFence = !inFence
      continue
    }
    if (inFence) continue
    const m = raw.match(/^(#{1,6})\s+(.+?)\s*#*\s*$/)
    if (!m) continue
    const level = m[1].length
    const text = m[2].replace(/[*_`~]/g, '').trim()
    if (!text) continue
    const base = slugifyHeading(text)
    const n = (used.get(base) || 0) + 1
    used.set(base, n)
    items.push({ id: n === 1 ? base : `${base}-${n}`, level, text })
  }
  return items
}

// 切换 markdown 源里第 index 个任务清单项(- [ ] / - [x])的勾选态,返回新文本.
// index 从 0 计(按出现顺序),越界原样返回.用于任务清单可交互勾选回写.
export const toggleTaskItem = (content, index) => {
  if (!content) return content
  let seen = -1
  let inFence = false
  const lines = content.split('\n')
  const taskRe = /^([ \t]*(?:[-*+]|\d+[.)])\s+)\[([ xX])\]/
  const fenceRe = /^\s*([`~]{3,})/
  for (let i = 0; i < lines.length; i++) {
    // 跳过围栏代码块内的伪任务标记(避免与渲染出的复选框序号错位)
    if (fenceRe.test(lines[i])) {
      inFence = !inFence
      continue
    }
    if (inFence) continue
    const m = lines[i].match(taskRe)
    if (!m) continue
    seen++
    if (seen !== index) continue
    const checked = m[2].toLowerCase() === 'x'
    lines[i] = lines[i].replace(taskRe, `${m[1]}[${checked ? ' ' : 'x'}]`)
    break
  }
  return lines.join('\n')
}

// 把 markdown 拆成顶层块序列(code 独立组件 / 其余合并 html).
// 词法化用 markedEscaped;出错静默降级为单段 html.
export const splitBlocks = (content) => {
  if (!content) return []
  let tokens
  // 词法化固定用 markedEscaped 实例: 两个实例只在 html renderer 的转义策略上不同, 词法阶段(token 树)完全一致,
  // 且本函数只取 token 的 type/lang/text/raw, 不经 renderer.裸 marked.lexer 已不存在(实例化后无全局单例)
  try {
    tokens = markedEscaped.lexer(content)
  } catch {
    return [{ type: 'html', html: renderMarkdown(content) }]
  }
  const blocks = []
  let buffer = []
  const flush = () => {
    if (!buffer.length) return
    const raw = buffer.map((t) => t.raw).join('')
    blocks.push({ type: 'html', html: renderMarkdown(raw) })
    buffer = []
  }
  for (const tok of tokens) {
    if (tok.type === 'code') {
      flush()
      blocks.push({
        type: 'code',
        lang: (tok.lang || '').trim().split(/\s+/)[0].toLowerCase(),
        code: tok.text,
        raw: tok.raw,
      })
    } else {
      buffer.push(tok)
    }
  }
  flush()
  return blocks
}

// 非损耗替换第 index 个顶层围栏代码块的正文,其余原文逐字保留(基于 marked token 的 raw 拼接).
// 用于代码块内联编辑回写:只改被编辑那块,保留原围栏符号/语言/缩进与块间文本.
// index 越界或内容无法词法化时原样返回.
export const replaceCodeBlock = (content, index, newCode) => {
  if (!content) return content
  let tokens
  // 同 splitBlocks: 词法化用 markedEscaped 实例, 只读 token 的 type/raw/lang, 不经 renderer
  try {
    tokens = markedEscaped.lexer(content)
  } catch {
    return content
  }
  let seen = -1
  let out = ''
  for (const tok of tokens) {
    if (tok.type === 'code') {
      seen++
      if (seen === index) {
        // 从原 raw 解析围栏符号(``` 或 ~~~,含缩进与 info 串),仅替换中间正文
        const m = tok.raw.match(/^([ \t]*)([`~]{3,})([^\n]*)\n([\s\S]*?)(\n[ \t]*\2[ \t]*\n?)$/)
        if (m) {
          out += `${m[1]}${m[2]}${m[3]}\n${newCode}${m[5]}`
          continue
        }
        // 兜底:标准 ``` 重建(原 raw 非常规围栏,如无闭合)
        out += `\`\`\`${tok.lang || ''}\n${newCode}\n\`\`\`\n`
        continue
      }
    }
    out += tok.raw
  }
  return out
}
