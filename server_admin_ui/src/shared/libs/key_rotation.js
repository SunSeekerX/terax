// 明确拒绝后结束旧请求;网络故障、超时和 5xx 保留 requestId 以恢复同一次更换结果.
export const isKeyRotationRejected = (response) => [400, 401, 403, 404, 409].includes(response?.code)
