<template>
  <div
    class="app-container md:h-full md:min-h-0 flex flex-col"
    :style="isMobile ? undefined : { height: 'calc(100dvh - var(--admin-header-height))' }"
  >
    <UserRolesPanel :key="route.params.userId" :user-id="route.params.userId" :fill="!isMobile" class="flex-1 min-h-0" @cancel="close" @saved="close" />
  </div>
</template>

<script setup name="AuthRole">
import { useRoute } from 'vue-router'

import { useMobile } from '@/admin/libs/composables.js'
import * as tab from '@/admin/libs/tab.js'
import UserRolesPanel from './user_roles_panel.vue'

const route = useRoute()
const { isMobile } = useMobile()
const close = () => tab.closeOpenPage({ path: '/admin/system/user' })
</script>
