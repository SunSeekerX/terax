// src/libs/http_api.js
import request, { safeRequest } from '@/admin/libs/request.js'
import { parseStrEmpty } from '@/admin/libs/utils.js'

// 登录相关
export const login = (username, password, code, uuid, turnstileToken = '') =>
  request({
    url: '/login',
    method: 'POST',
    headers: { isToken: false },
    data: { username, password, code, uuid, ...(turnstileToken ? { turnstileToken } : {}) },
  })
export const getInfo = () => request({ url: '/getInfo', method: 'GET', criticalBackend: true })
export const logout = () => request({ url: '/logout', method: 'POST', returnErrorBody: true })
export const getCodeImg = () =>
  request({ url: '/captchaImage', method: 'GET', headers: { isToken: false }, timeout: 20000 })
export const checkCaptchaRequired = () =>
  request({ url: '/check-captcha-required', method: 'GET', headers: { isToken: false } })
export const getRouters = () => request({ url: '/getRouters', method: 'GET', criticalBackend: true })

// OIDC/SSO 单点登录(后端 login.controller.ts oidc/status|start|callback)
export const oidcStatus = () => request({ url: '/oidc/status', method: 'GET', headers: { isToken: false } })
export const oidcStart = () => request({ url: '/oidc/start', method: 'GET', headers: { isToken: false } })
export const oidcCallback = (code, state) =>
  request({ url: '/oidc/callback', method: 'GET', headers: { isToken: false }, params: { code, state } })

// 监控-数据库浏览
export const getDbTablesApi = () => request({ url: '/monitor/database/tables', method: 'GET' })
export const getDbColumnsApi = (tableName) => request({ url: `/monitor/database/columns/${tableName}`, method: 'GET' })
export const getDbIndexesApi = (tableName) => request({ url: `/monitor/database/indexes/${tableName}`, method: 'GET' })
export const getDbDataApi = (tableName, params) =>
  request({ url: `/monitor/database/data/${tableName}`, method: 'GET', params })
export const getDbCreateSqlApi = (tableName) =>
  request({ url: `/monitor/database/create-sql/${tableName}`, method: 'GET' })

export const getMonTableSizeTrendApi = (tableName, days) =>
  request({ url: '/monitor/resource/table-sizes/trend', method: 'GET', params: { tableName, days } })
export const getMonRedisMemoryHistoryApi = (limit) =>
  request({ url: '/monitor/resource/redis-memory/history', method: 'GET', params: { limit } })
// Redis 内存分析(工具/监控)
export const getRedisMemoryOverviewApi = () =>
  request({ url: '/monitor/redis_memory/overview', method: 'GET', timeout: 15000, background: true })
export const scanRedisMemoryApi = (params, signal) =>
  request({ url: '/monitor/redis_memory/scan', method: 'GET', params, signal, timeout: 15000, background: true, silent: true, returnErrorBody: true })
export const getRedisMemoryKeyApi = (id) =>
  request({ url: '/monitor/redis_memory/key', method: 'GET', params: { id }, timeout: 15000, background: true })
export const unlinkRedisMemoryKeysApi = (ids) =>
  request({ url: '/monitor/redis_memory/unlink', method: 'POST', data: { ids }, timeout: 15000, background: true })
export const expireRedisMemoryKeysApi = (ids, seconds) =>
  request({ url: '/monitor/redis_memory/expire', method: 'PUT', data: { ids, seconds }, timeout: 15000, background: true })

// 应用级 Redis 内存护栏(工具/监控)
export const getRedisMemoryGuardConfigApi = () => request({ url: '/monitor/redis_memory_guard/config', method: 'GET' })
export const updateRedisMemoryGuardConfigApi = (data) =>
  request({ url: '/monitor/redis_memory_guard/config', method: 'PUT', data })
export const getRedisMemoryGuardSnapshotApi = () =>
  request({ url: '/monitor/redis_memory_guard/snapshot', method: 'GET' })

export const getMonWorkerMetricsApi = () => request({ url: '/monitor/worker/metrics', method: 'GET' })
export const getGoMemoryConfigApi = () => safeRequest({ url: '/monitor/go_memory/config', method: 'GET' })
export const saveGoMemoryConfigApi = (data) => safeRequest({ url: '/monitor/go_memory/config', method: 'PUT', data })
export const getMonTrendsApi = (workerId) =>
  request({ url: '/monitor/worker/trends', method: 'GET', params: workerId ? { workerId } : undefined })

// 监控-性能诊断
export const getApiAccessLogsApi = (params) => safeRequest({ url: '/monitor/api-access/logs', method: 'GET', params })
export const getSecurityAuditLogsApi = (params) => safeRequest({ url: '/monitor/security-audit/logs', method: 'GET', params })
export const deleteApiAccessLogsApi = (records) =>
  safeRequest({ url: '/monitor/api-access/logs/batch-delete', method: 'POST', data: { records }, timeout: 45000 })
export const clearApiAccessLogsApi = () => safeRequest({ url: '/monitor/api-access/logs', method: 'DELETE', timeout: 45000 })
export const getApiAccessConfigApi = () => safeRequest({ url: '/monitor/api-access/config', method: 'GET' })
export const updateApiAccessConfigApi = (data) => safeRequest({ url: '/monitor/api-access/config', method: 'PUT', data })

export const getObservabilityErrorsApi = (params) =>
  request({ url: '/monitor/observability-errors', method: 'GET', params })
export const deleteObservabilityErrorsApi = (records) =>
  safeRequest({ url: '/monitor/observability-errors/batch-delete', method: 'POST', data: { records }, timeout: 45000 })
export const clearObservabilityErrorsApi = () =>
  safeRequest({ url: '/monitor/observability-errors', method: 'DELETE', timeout: 45000 })
// 超时按 seconds 动态计算并留足余量:后端多/跨进程采样最晚 seconds*1000+10000 才返回,前端须更宽
export const runMonCpuProfileApi = (params) =>
  request({
    url: '/monitor/diagnostics/cpu-profile',
    method: 'GET',
    params,
    timeout: (Number(params?.seconds) || 10) * 1000 + 20000,
  })
export const getMonRealtimeStatsApi = () =>
  request({ url: '/monitor/diagnostics/realtime', method: 'GET', timeout: 10000 })
export const getMonDiagWorkersApi = () => request({ url: '/monitor/diagnostics/workers', method: 'GET' })
export const getMonDiagKeyApi = () => request({ url: '/monitor/diagnostics/diag-key', method: 'GET' })
export const regenerateMonDiagKeyApi = () =>
  request({ url: '/monitor/diagnostics/diag-key/regenerate', method: 'POST' })

// 监控-仪表盘
export const getDashboardApi = () => request({ url: '/monitor/dashboard', method: 'GET' })

// 监控-登录日志
export const listLogininfor = (params) => request({ url: '/monitor/logininfor/list', method: 'GET', params })
export const delLogininfor = (infoId) => request({ url: `/monitor/logininfor/${infoId}`, method: 'DELETE' })
export const unlockLogininfor = (userName) => request({ url: `/monitor/logininfor/unlock/${userName}`, method: 'GET' })
export const cleanLogininfor = () => request({ url: '/monitor/logininfor/clean', method: 'DELETE' })

// 监控-在线用户
export const listOnline = (params) => request({ url: '/monitor/online/list', method: 'GET', params })
export const forceLogout = (tokenId) => request({ url: `/monitor/online/${tokenId}`, method: 'DELETE' })

// 监控-操作日志
export const listOperlog = (params) => request({ url: '/monitor/operlog/list', method: 'GET', params })
export const delOperlog = (operId) => request({ url: `/monitor/operlog/${operId}`, method: 'DELETE' })
export const cleanOperlog = () => request({ url: '/monitor/operlog/clean', method: 'DELETE' })

// 监控-通知中心
export const getNotificationSummaryApi = () => request({ url: '/monitor/notifications/summary', method: 'GET', background: true, silent: true, returnErrorBody: true })
export const getNotificationsApi = (params) => request({ url: '/monitor/notifications', method: 'GET', params, silent: true, returnErrorBody: true })
export const readAllNotificationsApi = () => request({ url: '/monitor/notifications/read-all', method: 'POST', silent: true, returnErrorBody: true })
export const readNotificationApi = (id, revision) => request({ url: `/monitor/notifications/${id}/read`, method: 'POST', data: { revision }, silent: true, returnErrorBody: true })
export const handleNotificationApi = (id, revision) => request({ url: `/monitor/notifications/${id}/handle`, method: 'POST', data: { revision }, silent: true, returnErrorBody: true })
export const deleteNotificationApi = (id) => request({ url: `/monitor/notifications/${id}`, method: 'DELETE', silent: true, returnErrorBody: true })
export const clearNotificationsApi = () => request({ url: '/monitor/notifications', method: 'DELETE', silent: true, returnErrorBody: true })

// 业务-站点流量分析(realtime 走 Redis;其余读 ClickHouse;设置走模块自有端点)
// DEC_20260728_000000 五个读 CH 接口必须 returnErrorBody:true + silent,页面才能据 529 显示"统计暂不可用"且不弹全局错误.
const WA_CH_READ = { returnErrorBody: true, silent: true }

export const getWaSettingsApi = () => request({ url: '/analytics/admin/settings', method: 'GET' })
export const saveWaSettingsApi = (data) => request({ url: '/analytics/admin/settings', method: 'PUT', data })
export const getWaRealtimeApi = (params) => request({ url: '/analytics/admin/realtime', method: 'GET', params })
export const getWaTrendApi = (params) =>
  request({ url: '/analytics/admin/trend', method: 'GET', params, ...WA_CH_READ })
export const getWaBreakdownApi = (params) =>
  request({ url: '/analytics/admin/breakdown', method: 'GET', params, ...WA_CH_READ })
export const getWaTopPagesApi = (params) =>
  request({ url: '/analytics/admin/top-pages', method: 'GET', params, ...WA_CH_READ })
export const getWaEventStatApi = (params) =>
  request({ url: '/analytics/admin/event-stat', method: 'GET', params, ...WA_CH_READ })
export const getWaVisitorLogApi = (params) =>
  request({ url: '/analytics/admin/visitor-log', method: 'GET', params, ...WA_CH_READ })
export const getWaPageKeysApi = () => request({ url: '/analytics/admin/page-keys', method: 'GET' })
export const getWaGeoDbApi = () => request({ url: '/analytics/admin/geo-db', method: 'GET' })

// 系统-参数配置
export const listConfig = (params) => request({ url: '/system/config/list', method: 'GET', params })
export const getConfig = (configId) => request({ url: `/system/config/${configId}`, method: 'GET' })
export const addConfig = (data) => request({ url: '/system/config', method: 'POST', data })
export const updateConfig = (data) => request({ url: '/system/config', method: 'PUT', data })
export const delConfig = (configId) => request({ url: `/system/config/${configId}`, method: 'DELETE' })
export const refreshConfigCache = () => request({ url: '/system/config/refreshCache', method: 'DELETE' })

// 系统-个人分页偏好(挡位配置 + 各位置选择的 pageSize)
export const getPaginationPrefApi = () => request({ url: '/system/user/pref/pagination', method: 'GET' })
export const updatePaginationPrefApi = (data) => request({ url: '/system/user/pref/pagination', method: 'PUT', data })

// 系统-部门
export const listDept = (params) => request({ url: '/system/dept/list', method: 'GET', params })
export const listDeptExcludeChild = (deptId) => request({ url: `/system/dept/list/exclude/${deptId}`, method: 'GET' })
export const getDept = (deptId) => request({ url: `/system/dept/${deptId}`, method: 'GET' })
export const addDept = (data) => request({ url: '/system/dept', method: 'POST', data })
export const updateDept = (data) => request({ url: '/system/dept', method: 'PUT', data })
export const delDept = (deptId) => request({ url: `/system/dept/${deptId}`, method: 'DELETE' })

// 系统-字典数据
export const listDictData = (params) => request({ url: '/system/dict/data/list', method: 'GET', params })
export const getDictData = (dictCode) => request({ url: `/system/dict/data/${dictCode}`, method: 'GET' })
export const getDicts = (dictType) => request({ url: `/system/dict/data/type/${dictType}`, method: 'GET' })
export const addDictData = (data) => request({ url: '/system/dict/data', method: 'POST', data })
export const updateDictData = (data) => request({ url: '/system/dict/data', method: 'PUT', data })
export const delDictData = (dictCode) => request({ url: `/system/dict/data/${dictCode}`, method: 'DELETE' })

// 系统-字典类型
export const listDictType = (params) => request({ url: '/system/dict/type/list', method: 'GET', params })
export const getDictType = (dictId) => request({ url: `/system/dict/type/${dictId}`, method: 'GET' })
export const addDictType = (data) => request({ url: '/system/dict/type', method: 'POST', data })
export const updateDictType = (data) => request({ url: '/system/dict/type', method: 'PUT', data })
export const delDictType = (dictId) => request({ url: `/system/dict/type/${dictId}`, method: 'DELETE' })
export const refreshDictCache = () => request({ url: '/system/dict/type/refreshCache', method: 'DELETE' })

// 系统-菜单
export const listMenu = (params) => request({ url: '/system/menu/list', method: 'GET', params })
export const getMenu = (menuId) => request({ url: `/system/menu/${menuId}`, method: 'GET' })
export const menuTreeselect = () => request({ url: '/system/menu/treeselect', method: 'GET' })
export const roleMenuTreeselect = (roleId) =>
  request({ url: `/system/menu/roleMenuTreeselect/${roleId}`, method: 'GET' })
export const addMenu = (data) => request({ url: '/system/menu', method: 'POST', data })
export const updateMenu = (data) => request({ url: '/system/menu', method: 'PUT', data })
export const delMenu = (menuId) => request({ url: `/system/menu/${menuId}`, method: 'DELETE' })

// 系统-公告
export const listNotice = (params) => request({ url: '/system/notice/list', method: 'GET', params })
export const getNotice = (noticeId) => request({ url: `/system/notice/${noticeId}`, method: 'GET' })
export const addNotice = (data) => request({ url: '/system/notice', method: 'POST', data })
export const updateNotice = (data) => request({ url: '/system/notice', method: 'PUT', data })
export const delNotice = (noticeId) => request({ url: `/system/notice/${noticeId}`, method: 'DELETE' })

// 系统-岗位
export const listPost = (params) => request({ url: '/system/post/list', method: 'GET', params })
export const getPost = (postId) => request({ url: `/system/post/${postId}`, method: 'GET' })
export const addPost = (data) => request({ url: '/system/post', method: 'POST', data })
export const updatePost = (data) => request({ url: '/system/post', method: 'PUT', data })
export const delPost = (postId) => request({ url: `/system/post/${postId}`, method: 'DELETE' })

// 系统-角色
export const listRole = (params) => request({ url: '/system/role/list', method: 'GET', params })
export const getRole = (roleId) => request({ url: `/system/role/${roleId}`, method: 'GET' })
export const addRole = (data) => request({ url: '/system/role', method: 'POST', data })
export const updateRole = (data) => request({ url: '/system/role', method: 'PUT', data })
export const dataScope = (data) => request({ url: '/system/role/dataScope', method: 'PUT', data })
export const changeRoleStatus = (roleId, status) =>
  request({ url: '/system/role/changeStatus', method: 'PUT', data: { roleId, status } })
export const delRole = (roleId) => request({ url: `/system/role/${roleId}`, method: 'DELETE' })
export const allocatedUserList = (params) =>
  request({ url: '/system/role/authUser/allocatedList', method: 'GET', params })
export const unallocatedUserList = (params) =>
  request({ url: '/system/role/authUser/unallocatedList', method: 'GET', params })
export const authUserCancelAll = (data) =>
  request({ url: '/system/role/authUser/cancelAll', method: 'PUT', params: data })
export const authUserSelectAll = (data) =>
  request({ url: '/system/role/authUser/selectAll', method: 'PUT', params: data })
export const deptTreeSelect = (roleId) => request({ url: `/system/role/deptTree/${roleId}`, method: 'GET' })

// 系统-用户
export const listUser = (params) => request({ url: '/system/user/list', method: 'GET', params })
export const getUserOptionsApi = () => request({ url: '/system/user', method: 'GET' })
export const getUser = (userId, options = {}) => request({ url: `/system/user/${parseStrEmpty(userId)}`, method: 'GET', ...options })
export const addUser = (data) => request({ url: '/system/user', method: 'POST', data })
export const updateUser = (data, options = {}) => request({ url: '/system/user', method: 'PUT', data, ...options })
export const delUser = (userId) => request({ url: `/system/user/${userId}`, method: 'DELETE' })
export const resetUserPwd = (userId, password) =>
  request({ url: '/system/user/resetPwd', method: 'PUT', data: { userId, password } })
export const changeUserStatus = (userId, status) =>
  request({ url: '/system/user/changeStatus', method: 'PUT', data: { userId, status } })
export const getUserProfile = () => request({ url: '/system/user/profile', method: 'GET' })
export const updateUserProfile = (data) => request({ url: '/system/user/profile', method: 'PUT', data })
export const updateUserPwd = (oldPassword, newPassword) =>
  request({ url: '/system/user/profile/updatePwd', method: 'PUT', data: { oldPassword, newPassword } })
export const uploadAvatar = (data) => request({ url: '/system/user/profile/avatar', method: 'POST', data })
export const getAuthRole = (userId) => request({ url: `/system/user/authRole/${userId}`, method: 'GET' })
export const updateAuthRole = (data) => request({ url: '/system/user/authRole', method: 'PUT', params: data })
export const userDeptTreeSelect = () => request({ url: '/system/dept/treeselect', method: 'GET' })

// 随言
export const listIsayApi = (params) => request({ url: '/isay/list', method: 'GET', params })
export const getIsayApi = (id) => request({ url: `/isay/${id}`, method: 'GET' })
export const addIsayApi = (data) => request({ url: '/isay', method: 'POST', data })
export const updateIsayApi = (data) => request({ url: '/isay', method: 'PUT', data })
export const deleteIsayApi = (id) => request({ url: `/isay/${id}`, method: 'DELETE' })
