// 视频能力矩阵解析(前端表单用,与后端 resolveVideoCapability 同口径)

// 模型名匹配:精确优先,其次尾部通配
const matchModelPattern = (pattern, model) => {
  if (pattern === model) return true
  if (pattern.endsWith('*')) return model.startsWith(pattern.slice(0, -1))
  return false
}

// 默认值必须落在可选清单内: 不在则取清单首项(留一个选不中的默认值会让表单初值就是非法组合)
const alignDefault = (def, options) => {
  if (!options?.length) return def
  if (def === undefined || def === null || def === '') return options[0]
  return options.includes(def) ? def : options[0]
}

// 解析某平台某模型的有效能力: 模型级声明覆盖平台级 defaults, 逐字段回落.
// 找不到平台 -> null(表示"无声明 = 不限制",调用方不得据此禁用控件)
export const resolveVideoCapability = (matrix, platform, model) => {
  const platformEntry = (matrix?.platforms ?? []).find((item) => item.platform === platform)
  if (!platformEntry) return null
  // 精确匹配优先于通配,否则 'veo-3*' 会抢在精确条目 'veo-3-fast' 之前
  const modelEntry =
    platformEntry.models?.find((item) => item.model === model) ??
    platformEntry.models?.find((item) => matchModelPattern(item.model, model)) ??
    null
  const defaults = platformEntry.defaults ?? {}
  if (!modelEntry) return { model, ...defaults }
  // 逐字段回落: 模型级 undefined/null/空数组时取平台级.
  // 注意 false 是有效值("显式不支持"),不能被 ?? 之外的假值判断吞掉
  const pickList = (key) => (modelEntry[key]?.length ? modelEntry[key] : defaults[key])
  const pickFlag = (key) =>
    modelEntry[key] === undefined || modelEntry[key] === null ? defaults[key] : modelEntry[key]
  const durations = pickList('durations')
  const aspectRatios = pickList('aspectRatios')
  const resolutions = pickList('resolutions')
  return {
    model,
    durations,
    aspectRatios,
    resolutions,
    fps: pickList('fps'),
    supportsFirstFrame: pickFlag('supportsFirstFrame'),
    supportsLastFrame: pickFlag('supportsLastFrame'),
    supportsNegativePrompt: pickFlag('supportsNegativePrompt'),
    maxPromptChars: pickFlag('maxPromptChars'),
    defaultDuration: alignDefault(pickFlag('defaultDuration'), durations),
    defaultAspectRatio: alignDefault(pickFlag('defaultAspectRatio'), aspectRatios),
    defaultResolution: alignDefault(pickFlag('defaultResolution'), resolutions),
    note: pickFlag('note'),
  }
}
