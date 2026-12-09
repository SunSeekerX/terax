import request from '@/admin/libs/request.js'

const base = '/monitor/frontend'
export const getFrontendConfigApi = () => request({ url: `${base}/config`, method: 'GET' })
export const saveFrontendConfigApi = (data) => request({ url: `${base}/config`, method: 'PUT', data })
export const getFrontendSummaryApi = (params) => request({ url: `${base}/summary`, method: 'GET', params })
export const getFrontendEventsApi = (params) => request({ url: `${base}/events`, method: 'GET', params })
