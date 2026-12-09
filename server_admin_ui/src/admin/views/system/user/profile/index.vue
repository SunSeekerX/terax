<template>
  <div class="app-container">
    <div class="flex flex-col lg:flex-row gap-4 items-start">
      <!-- 左侧：头像 + 账号信息 -->
      <el-card class="w-full lg:w-[360px] lg:shrink-0">
        <div class="flex flex-col items-center pb-2">
          <userAvatar />
          <div class="mt-2.5 text-lg font-medium text-[var(--el-text-color-primary)]">
            {{ state.user.nickName || state.user.userName }}
          </div>
        </div>

        <el-divider content-position="left">账号信息</el-divider>
        <ul class="m-0 list-none p-0">
          <li class="flex items-center justify-between gap-3 border-0 border-b border-solid border-[var(--el-border-color-lighter)] py-2.5 last:border-b-0">
            <span class="flex shrink-0 items-center gap-2 text-[var(--el-text-color-secondary)]">
              <Icon icon="lucide:user" />用户名称
            </span>
            <CopyText :value="state.user.userName" class="font-mono" />
          </li>
          <li class="flex items-center justify-between gap-3 border-0 border-b border-solid border-[var(--el-border-color-lighter)] py-2.5 last:border-b-0">
            <span class="flex shrink-0 items-center gap-2 text-[var(--el-text-color-secondary)]">
              <Icon icon="lucide:phone" />手机号码
            </span>
            <CopyText :value="state.user.phonenumber" placeholder="未填写" class="font-mono tabular-nums" />
          </li>
          <li class="flex items-center justify-between gap-3 border-0 border-b border-solid border-[var(--el-border-color-lighter)] py-2.5 last:border-b-0">
            <span class="flex shrink-0 items-center gap-2 text-[var(--el-text-color-secondary)]">
              <Icon icon="lucide:mail" />用户邮箱
            </span>
            <CopyText :value="state.user.email" placeholder="未填写" />
          </li>
          <li class="flex items-center justify-between gap-3 border-0 border-b border-solid border-[var(--el-border-color-lighter)] py-2.5 last:border-b-0">
            <span class="flex shrink-0 items-center gap-2 text-[var(--el-text-color-secondary)]">
              <Icon icon="lucide:network" />所属部门
            </span>
            <CopyText :value="deptPostDisplay" placeholder="未分配" />
          </li>
          <li class="flex items-center justify-between gap-3 border-0 border-b border-solid border-[var(--el-border-color-lighter)] py-2.5 last:border-b-0">
            <span class="flex shrink-0 items-center gap-2 text-[var(--el-text-color-secondary)]">
              <Icon icon="lucide:users" />所属角色
            </span>
            <CopyText :value="state.roleGroup" placeholder="未分配" />
          </li>
          <li class="flex items-center justify-between gap-3 border-0 border-b border-solid border-[var(--el-border-color-lighter)] py-2.5 last:border-b-0">
            <span class="flex shrink-0 items-center gap-2 text-[var(--el-text-color-secondary)]">
              <Icon icon="lucide:calendar" />创建日期
            </span>
            <CopyText :value="state.user.createTime ? libs.formatDateTime(state.user.createTime) : ''" class="font-mono tabular-nums" nowrap />
          </li>
        </ul>
      </el-card>

      <!-- 右侧：基本资料 + 修改密码 -->
      <el-card class="w-full lg:flex-1 min-w-0">
        <el-tabs v-model="activeTab">
          <el-tab-pane label="基本资料" name="userinfo">
            <userInfo :user="state.user" />
          </el-tab-pane>
          <el-tab-pane label="修改密码" name="resetPwd">
            <resetPwd />
          </el-tab-pane>
        </el-tabs>
      </el-card>
    </div>
  </div>
</template>

<script setup name="Profile">
import CopyText from '@/admin/components/copy_text/index.vue'
import * as libs from '@/admin/libs/index.js'
import { useRouteTab } from '@/admin/libs/route_tab.js'
import resetPwd from './reset_pwd.vue'
import userAvatar from './user_avatar.vue'
import userInfo from './user_info.vue'

const profileTab = useRouteTab({
  base: '/admin/user/profile',
  param: 'profileTab',
  names: ['userinfo', 'reset_password'],
  fallback: 'userinfo',
})
const activeTab = computed({
  get: () => (profileTab.value === 'reset_password' ? 'resetPwd' : 'userinfo'),
  set: (value) => { profileTab.value = value === 'resetPwd' ? 'reset_password' : 'userinfo' },
})

const state = reactive({
  user: {},
  roleGroup: '',
  postGroup: '',
})

const deptPostDisplay = computed(() => {
  const deptName = state.user.dept?.deptName || ''
  if (deptName && state.postGroup) return `${deptName} / ${state.postGroup}`
  return deptName || state.postGroup
})

const getUser = () => {
  libs.getUserProfile().then((response) => {
    if (!response) return
    state.user = response.data.data || {}
    state.roleGroup = response.data.roleGroup || ''
    state.postGroup = response.data.postGroup || ''
  })
}

getUser()
</script>
