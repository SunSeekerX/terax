// biz config 值解析:按后端 type 把 DB 字符串解析成表单值;bool 三档不得归并
// DEC_20260727_000000 与 NestJS/Go parseBizConfigValue 三端同口径
// 布尔 type 收口:新增 bool 口径只改此处
const BOOL_TYPES = new Set(['boolDefaultOn', 'boolFailClosed', 'boolStrictTrue'])
export const isBizConfigBool = (def) => BOOL_TYPES.has(def?.type)

// 数值语法严格对齐 Go strconv.Atoi/ParseFloat:整串必须是数字.
// 禁用 parseInt 的前缀宽容(parseInt('56x')=56 而 Go 报错回落默认 -> 同一库值两端结论不同)
const INT_RE = /^[+-]?\d+$/
const FLOAT_RE = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/

// DEC_20260727_000000 按 min/minNonZero/max 归一区间,三端同口径
// min=严格下限;minNonZero=0 豁免仅约束非 0
// DEC_20260730_013839 int+float 共用区间判定
export const bizConfigNumInRange = (def, n) => {
  if (def.min == null && def.minNonZero == null && def.max == null) return true
  if (def.min != null && n < Number(def.min)) return false
  if (def.minNonZero != null && n !== 0 && n < Number(def.minNonZero)) return false
  if (def.max != null && n > Number(def.max)) return false
  return true
}

// 区间声明 -> 人话文案.与 bizConfigNumInRange 同源,避免文案与判定漂移.
// DEC_20260727_214000 与 NestJS describeBizConfigRange / Go describeBizConfigRange 逐字对齐
export const describeBizConfigRange = (def) => {
  const upper = def.max ?? '不限'
  if (def.minNonZero != null) return `0(禁用) 或 ${def.minNonZero}-${upper}`
  return `${def.min ?? '不限'}-${upper}`
}

// 区间声明 -> el-input-number :min/:max(未声明侧 undefined)
// DEC_20260730_013839 与 defaults 同源;minNonZero 控件放宽到 0,中段由 validate 拦
export const bizConfigControlRange = (def) => {
  if (!def) return { min: undefined, max: undefined }
  const lower = def.min ?? (def.minNonZero != null ? '0' : undefined)
  return {
    min: lower != null ? Number(lower) : undefined,
    max: def.max != null ? Number(def.max) : undefined,
  }
}

// 保存前写入校验:区间非法返错误文案,合法返 null
// DEC_20260727_214000 前端先拦中段非法(minNonZero),口径与后端同源
// DEC_20260730_013839 float 也进校验;语法按 type 分取
export const validateBizConfigValue = (def, key, value) => {
  if (!def || (def.type !== 'int' && def.type !== 'float')) return null
  if (def.min == null && def.minNonZero == null && def.max == null) return null
  const raw = String(value ?? '').trim()
  if (raw === '') return null // 空=未配置,与后端同口径放行
  const isInt = def.type === 'int'
  const syntaxOk = (isInt ? INT_RE : FLOAT_RE).test(raw)
  if (!syntaxOk || !bizConfigNumInRange(def, Number(raw)))
    return `${key} 须为 ${describeBizConfigRange(def)} 的${isInt ? '整数' : '数值'}`
  return null
}

// raw 为 null/undefined 表示 DB 无该行,一律回落 defaults 的 value 再解析(不是回落成 null)
export const parseBizConfigValue = (def, raw) => {
  if (!def) return raw ?? null
  const value = raw ?? def.value ?? ''
  switch (def.type) {
    case 'boolDefaultOn':
      return value !== 'false'
    case 'boolFailClosed':
      return value === 'true' || value === '1'
    case 'boolStrictTrue':
      return value === 'true'
    case 'int': {
      const t = String(value).trim()
      const n = INT_RE.test(t) ? Number(t) : NaN
      return Number.isFinite(n) && bizConfigNumInRange(def, n) ? n : Number(def.value)
    }
    // float 解析[不]做区间归一(与 int 有意不同,三端一致):float 的运行态消费点是各自直读库值再自行兜底
    // (如 Go marketPayoutMinAmount 判负数才回退),解析层若把越界值归一成默认,页面显示的就不是真实生效值--
    // 正是 int 那条决策要消灭的分叉,只是方向相反.float 的区间靠写入校验守住(validateBizConfigValue)
    case 'float': {
      const t = String(value).trim()
      return FLOAT_RE.test(t) ? Number(t) : Number(def.value)
    }
    case 'json': {
      try {
        return JSON.parse(value)
      } catch {
        try {
          return JSON.parse(def.value)
        } catch {
          return null
        }
      }
    }
    default:
      return value
  }
}

// 表单值 -> 落库字符串.与 parseBizConfigValue 互为逆运算,保证"读出来再存回去"不改变语义.
export const serializeBizConfigValue = (def, value) => {
  if (!def) return String(value ?? '')
  switch (def.type) {
    case 'json':
      return typeof value === 'string' ? value : JSON.stringify(value ?? null)
    // 布尔一律写 'true'/'false' 字面量:三种 bool 口径都认这两个值,不写 '1'/'0'
    //('1' 在 strictTrue 口径下等于关,写 '1' 会让"点开了却没生效"重演)
    default:
      return isBizConfigBool(def) ? (value ? 'true' : 'false') : String(value ?? '')
  }
}

// 按 defaults 全量生成表单初始值(DB 有行用库值,无行用默认值).
// 遍历 defaults 而非手写 key 清单,是本模块存在的核心目的:漏抄在结构上不再可能.
export const buildBizConfigForm = (defaults, configRows) => {
  const rawMap = new Map((configRows ?? []).map((c) => [c.configKey, c.configValue]))
  const form = {}
  for (const [key, def] of Object.entries(defaults ?? {})) {
    form[key] = parseBizConfigValue(def, rawMap.has(key) ? rawMap.get(key) : null)
  }
  return form
}
