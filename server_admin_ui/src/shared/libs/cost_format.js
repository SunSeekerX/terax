// 金额展示格式化单一实现.
// admin 表格固定两位;client 按档位自动精度;禁止两边再各写一份同名 formatCost.

import { toDec } from './number_format.js'

// 管理后台表格/仪表盘:固定 2 位,空值 0.00
export const formatCostFixed2 = (cost) => {
  if (cost == null) return '0.00'
  return toDec(cost).toFixed(2)
}

// 用户端:按金额档位 2/3/4 位,空/0 返 '0'
export const formatCostAuto = (c) => {
  if (!c) return '0'
  const d = toDec(c)
  return d.gte(1) ? d.toFixed(2) : d.gte(0.01) ? d.toFixed(3) : d.toFixed(4)
}
