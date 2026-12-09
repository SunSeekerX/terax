// AdminTabPage "tab 即子路由" 外壳的通用状态: 当前 tab 取自路径, 切换走 router.push, 记忆写 storage(裸路径 redirect 会读).
// 调用方: const { activeTab, switchTab } = useTabPage({ base: tabRoutes.XXX_BASE, allTabNames: tabRoutes.allTabNames, storageKey: XxxKeys.activeTab })
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { storage } from '@/shared/libs/storage/index.js'
import { activeTabFromPath } from '@/admin/libs/composables.js'

export const useTabPage = ({ base, allTabNames, storageKey }) => {
  const route = useRoute()
  const router = useRouter()
  const activeTab = computed(() => activeTabFromPath(route.path, base))
  const switchTab = (name) => router.push(`${base}/${name}`)
  // immediate 让深链进来时也记住
  watch(
    activeTab,
    (name) => {
      if (name && allTabNames.has(name)) storage.set(storageKey, name)
    },
    { immediate: true },
  )
  return { activeTab, switchTab }
}
