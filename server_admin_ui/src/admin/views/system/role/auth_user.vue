<template>
  <div
    class="app-container md:h-full md:min-h-0 flex flex-col"
    :style="isMobile ? undefined : { height: 'calc(100dvh - var(--admin-header-height))' }"
  >
    <RoleUsersPanel :key="route.params.roleId" :role-id="route.params.roleId" :fill="!isMobile" class="flex-1 min-h-0" @close="close" />
  </div>
</template>

<script setup name="AuthUser">
import { useRoute } from 'vue-router'

import { useMobile } from '@/admin/libs/composables.js'
import * as tab from '@/admin/libs/tab.js'
import RoleUsersPanel from './role_users_panel.vue'

const route = useRoute()
const { isMobile } = useMobile()
const close = () => tab.closeOpenPage({ path: '/admin/system/role' })
</script>
