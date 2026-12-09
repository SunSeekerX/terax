<template>
  <span v-if="allowed" class="inline-flex shrink-0 mx-2 items-center leading-none">
    <el-button link :type="notifications.error.value ? 'warning' : 'primary'" :title="notifications.error.value || '管理员通知中心'" @click="open">
      <el-icon class="mr-1"><Bell /></el-icon>通知
      <el-badge class="!inline-flex items-center ml-1" :value="notifications.unread.value" :max="99" :hidden="notifications.unread.value === 0" />
    </el-button>
    <el-dialog v-model="visible" title="管理员通知中心" width="96%" class="dialog-tall" style="--dialog-tall-height: calc(100% - var(--dialog-tall-gap) * 2)" append-to-body destroy-on-close>
      <NotificationsPanel embedded @navigate="visible = false" />
      <template #footer><el-button @click="visible = false">关闭</el-button></template>
    </el-dialog>
  </span>
</template>

<script setup>
import { computed, defineAsyncComponent, onBeforeUnmount, ref, watch } from 'vue'

import { useUserStore } from '@/admin/store/index.js'
import { adminNotifications as notifications } from '@/admin/store/notifications.js'
import { getBaseApi } from '@/shared/libs/backend_config.js'

const user = useUserStore()
const NotificationsPanel = defineAsyncComponent(() => import('@/admin/views/monitor/notifications/index.vue'))
const visible = ref(false)
const allowed = computed(() => !!user.token && user.hasRole('admin') && user.hasPermission('monitor:notification:list'))
const open = () => { visible.value = true }
let timer
watch([allowed, () => user.token, () => getBaseApi()], () => {
  clearInterval(timer)
  notifications.reset()
  if (!allowed.value) { visible.value = false; return }
  void notifications.refresh()
  timer = setInterval(() => { if (document.visibilityState === 'visible') void notifications.refresh() }, 30000)
}, { immediate: true })
onBeforeUnmount(() => { clearInterval(timer); notifications.reset() })
</script>
