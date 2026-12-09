import { useUserStore } from '@/admin/store/index.js'

// 校验原语在 user store(hasPermission/hasRole),这里只做转发壳
const authPermission = (permission) => useUserStore().hasPermission(permission)

const authRole = (role) => useUserStore().hasRole(role)

export const hasPermi = (permission) => authPermission(permission)
export const hasPermiAnd = (permissions) => permissions.every(authPermission)
export const hasRole = (role) => authRole(role)
