import { createWebHistory, createRouter } from 'vue-router'

import { setTabRouter } from '@/admin/libs/tab.js'
import { notifyChunkUpdate } from '@/shared/libs/version_check.js'

// Layout - 动态导入避免循环依赖
const Layout = () => import('@/admin/layout/index.vue')

// 管理后台公共路由(admin 入口)
export const constantRoutes = [
  {
    path: '/admin/redirect',
    component: Layout,
    hidden: true,
    children: [
      {
        path: '/admin/redirect/:path(.*)',
        component: () => import('@/shared/components/redirect.vue'),
      },
    ],
  },
  {
    path: '/admin/login',
    component: () => import('@/admin/views/login.vue'),
    hidden: true,
  },
  {
    path: '/admin/401',
    component: () => import('@/admin/views/401.vue'),
    hidden: true,
  },
  {
    path: '/admin/backend_error',
    component: { render: () => null },
    hidden: true,
  },
  { path: '/', redirect: '/admin/dashboard', hidden: true },
  { path: '/index', redirect: '/admin/dashboard', hidden: true },
  // admin 入口裸路径 /admin,/admin/ 重定向到首页(strict:false 下单条覆盖带斜杠), 否则已登录用户直达 /admin 落 catch-all 404
  { path: '/admin', redirect: '/admin/dashboard', hidden: true },
  {
    path: '/admin/dashboard',
    component: Layout,
    children: [
      {
        path: '',
        component: () => import('@/admin/views/dashboard.vue'),
        name: 'Dashboard',
        meta: { title: '首页', icon: 'dashboard', affix: true },
      },
    ],
  },
  {
    path: '/admin/user',
    component: Layout,
    hidden: true,
    redirect: 'noredirect',
    children: [
      {
        path: 'profile/:profileTab(userinfo|reset_password)?',
        component: () => import('@/admin/views/system/user/profile/index.vue'),
        name: 'Profile',
        meta: { title: '个人中心', icon: 'user' },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    component: () => import('@/admin/views/404.vue'),
    hidden: true,
  },
]

// 动态路由, 基于用户权限动态加载
export const dynamicRoutes = [
  {
    path: '/admin/system/user_auth',
    component: Layout,
    hidden: true,
    permissions: ['system:user:edit'],
    children: [
      {
        path: 'role/:userId(\\d+)',
        component: () => import('@/admin/views/system/user/auth_role.vue'),
        name: 'AuthRole',
        meta: { title: '分配角色', activeMenu: '/admin/system/user' },
      },
    ],
  },
  {
    path: '/admin/system/role_auth',
    component: Layout,
    hidden: true,
    permissions: ['system:role:edit'],
    children: [
      {
        path: 'user/:roleId(\\d+)',
        component: () => import('@/admin/views/system/role/auth_user.vue'),
        name: 'AuthUser',
        meta: { title: '分配用户', activeMenu: '/admin/system/role' },
      },
    ],
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes: constantRoutes,
  scrollBehavior(to, from, savedPosition) {
    return savedPosition || { top: 0 }
  },
})

router.onError((error) => {
  notifyChunkUpdate(error).catch((cause) => console.error(cause))
})

setTabRouter(router)

export default router
