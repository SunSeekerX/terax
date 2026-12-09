import { formatNumber, formatDecimal } from '@/shared/libs/number_format.js'

// 运行时缺失值或 -1 表示无法测量,不能显示成真实的 0.
export const formatRuntimeMetric = (value, digits) => Number.isFinite(value) && value >= 0
  ? (digits == null ? formatNumber(value) : formatDecimal(value, digits)) : '未提供'

export const sumRuntimeMetric = (sum, value) => sum < 0 || !Number.isFinite(value) || value < 0 ? -1 : sum + value
