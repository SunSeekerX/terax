import { ref } from 'vue'

import { getNotificationSummaryApi } from '@/admin/libs/http_api.js'

const unread = ref(0)
const error = ref('')
let generation = 0
let inflight

const reset = () => { generation++; inflight = undefined; unread.value = 0; error.value = '' }
const refresh = () => {
  if (inflight) return inflight
  const current = generation
  const work = getNotificationSummaryApi().then(result => {
    if (current !== generation) return
    if (result?.code !== 200 || !result.data) { error.value = result?.msg || '读取通知失败'; return }
    unread.value = result.data.unread
    error.value = ''
  }).finally(() => { if (inflight === work) inflight = undefined })
  inflight = work
  return work
}

export const adminNotifications = { unread, error, refresh, reset }
