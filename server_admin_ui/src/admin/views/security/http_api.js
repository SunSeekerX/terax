import request from '@/admin/libs/request.js'

// ========== 整站风控管理系统 (/sec-risk/*) ==========

export const getSecDashboardSummaryApi = () =>
  request({ url: '/sec-risk/dashboard/summary', method: 'GET' })

export const listSecIpApi = (params) =>
  request({ url: '/sec-risk/ip-list', method: 'GET', params })

export const saveSecIpApi = (data) =>
  request({ url: '/sec-risk/ip-list', method: 'POST', data })

export const deleteSecIpApi = (id) =>
  request({ url: `/sec-risk/ip-list/${id}`, method: 'DELETE' })

export const inspectSecIpApi = (ip) =>
  request({ url: '/sec-risk/ip-inspect', method: 'GET', params: { ip } })

export const unbanSecIpGlobalApi = (data) =>
  request({ url: '/sec-risk/ip-inspect/unban', method: 'POST', data })

export const listSecRulesApi = () =>
  request({ url: '/sec-risk/rules', method: 'GET' })

export const updateSecRuleApi = (id, data) =>
  request({ url: `/sec-risk/rules/${id}`, method: 'PUT', data })

export const resetSecCircuitBreakerApi = () =>
  request({ url: '/sec-risk/circuit-breaker/reset', method: 'POST' })

export const listSecHoneypotsApi = (params) =>
  request({ url: '/sec-risk/honeypots', method: 'GET', params })

export const createSecHoneypotApi = (data) =>
  request({ url: '/sec-risk/honeypots', method: 'POST', data })

export const updateSecHoneypotApi = (id, data) =>
  request({ url: `/sec-risk/honeypots/${id}`, method: 'PUT', data })

export const deleteSecHoneypotApi = (id) =>
  request({ url: `/sec-risk/honeypots/${id}`, method: 'DELETE' })

export const generateSecCanaryKeyApi = (data) =>
  request({ url: '/sec-risk/honeypots/canary/generate', method: 'POST', data })

export const listSecEventsApi = (params) =>
  request({ url: '/sec-risk/events', method: 'GET', params })

export const listSecIncidentsApi = (params) =>
  request({ url: '/sec-risk/incidents', method: 'GET', params })

export const handleSecIncidentApi = (id, data) =>
  request({ url: `/sec-risk/incidents/${id}/handle`, method: 'POST', data })

export const unlockSecAdminLedgerApi = (adminId) =>
  request({ url: `/sec-risk/ledger-lock/${adminId}/unlock`, method: 'POST' })

export const listSecurityAuditLogsApi = (params) =>
  request({ url: '/monitor/security-audit/logs', method: 'GET', params })

export const listSecAuditCheckpointsApi = (params) =>
  request({ url: '/sec-risk/audit/checkpoints', method: 'GET', params })

export const verifySecAuditChainApi = (data) =>
  request({ url: '/sec-risk/audit/verify-chain', method: 'POST', data })

export const triggerSecAuditArchiveApi = () =>
  request({ url: '/sec-risk/audit/archive-now', method: 'POST' })

export const testSecRustfsApi = (data) =>
  request({ url: '/sec-risk/audit/test-rustfs', method: 'POST', data })

export const getSecConfigsApi = () =>
  request({ url: '/sec-risk/configs', method: 'GET' })

export const saveSecConfigApi = (key, data) =>
  request({ url: `/sec-risk/configs/${key}`, method: 'PUT', data })

export const testSecCfApi = (data) =>
  request({ url: '/sec-risk/cf/test', method: 'POST', data })

export const reconcileSecCfApi = () =>
  request({ url: '/sec-risk/cf/reconcile', method: 'POST' })

export const getSecCfWafTemplatesApi = () =>
  request({ url: '/sec-risk/cf/waf-templates', method: 'GET' })
