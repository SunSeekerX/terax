import request from '@/admin/libs/request.js'

export const getCategoriesApi = () => request({ url: '/terax/categories', method: 'GET' })
export const getStatsApi = () => request({ url: '/terax/stats', method: 'GET' })
export const listItemsApi = (params) => request({ url: '/terax/admin/items', method: 'GET', params })
export const upsertProductApi = (data) => request({ url: '/terax/admin/products', method: 'POST', data })
export const deleteProductApi = (id) => request({ url: `/terax/admin/products/${id}`, method: 'DELETE' })
export const upsertVariantApi = (data) => request({ url: '/terax/admin/variants', method: 'POST', data })
export const deleteVariantApi = (id) => request({ url: `/terax/admin/variants/${id}`, method: 'DELETE' })
export const listAIModelsApi = (params) => request({ url: '/terax/admin/ai-models', method: 'GET', params })
export const listGamesApi = (params) => request({ url: '/terax/admin/games', method: 'GET', params })
export const listSNRulesApi = (params) => request({ url: '/terax/admin/sn-rules', method: 'GET', params })
export const listSnapshotsApi = () => request({ url: '/terax/admin/sync/list', method: 'GET' })
export const buildSnapshotApi = (notes) => request({ url: '/terax/admin/sync/build', method: 'POST', data: { notes } })
export const uploadMediaApi = (file, slug = '', kind = '') => {
  const form = new FormData()
  form.append('file', file)
  if (slug) form.append('slug', slug)
  if (kind) form.append('kind', kind)
  return request({
    url: '/terax/admin/media/upload',
    method: 'POST',
    data: form,
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 60000,
  })
}
