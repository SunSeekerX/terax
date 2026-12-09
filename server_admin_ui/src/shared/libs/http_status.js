// 529 = 后端活着但本次失败可重试；整站故障判定有意不含 529
export const CLIENT_RETRYABLE_STATUS = 529

// 表示"这台后端不可用"的状态码集合
// 它们才是整站故障蒙层的触发条件
export const BACKEND_UNAVAILABLE_STATUSES = [502, 503, 504]

// 恒不被掩码的确定性失败码
export const CLOAK_EXEMPT_STATUSES = [404, 422, 424]
