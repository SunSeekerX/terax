<template>
  <div class="navbar">
    <hamburger
      id="hamburger-container"
      :is-active="appStore.sidebar.opened"
      class="hamburger-container"
      @toggleClick="toggleSideBar"
    />
    <breadcrumb
      id="breadcrumb-container"
      class="breadcrumb-container"
      :class="{ 'with-tags': tagsInline }"
      v-if="!settingsStore.topNav"
    />
    <template v-if="tagsInline">
      <span class="navbar-divider shrink-0 w-px h-4 bg-[var(--t-border)]" />
      <tags-view inline />
    </template>
    <top-nav id="topmenu-container" class="topmenu-container" v-if="settingsStore.topNav" />

    <div class="right-menu">
      <AdminNotifications class="navbar-support-item" />
      <template v-if="appStore.device !== 'mobile'">
        <header-search id="header-search" class="right-menu-item" />

        <screenfull id="screenfull" class="right-menu-item hover-effect" />
      </template>


      <div class="right-menu-item hover-effect" @click="toggleDark()">
        <i v-if="isDark" class="navbar-icon i-lucide-sun" />
        <i v-else class="navbar-icon i-lucide-moon" />
      </div>

      <template v-if="appStore.device !== 'mobile'">
        <el-tooltip content="布局大小" effect="dark" placement="bottom">
          <size-select id="size-select" class="right-menu-item hover-effect" />
        </el-tooltip>
        <font-size-select class="right-menu-item hover-effect" />
      </template>
      <div class="avatar-container">
        <el-dropdown @command="handleCommand" class="right-menu-item hover-effect" trigger="click">
          <div class="avatar-wrapper flex items-center">
            <img :src="userStore.avatar" class="user-avatar" />
            <span
              v-if="appStore.device !== 'mobile'"
              class="avatar-name text-sm whitespace-nowrap text-[var(--el-text-color-primary)]"
            >
              {{ userStore.name }}
            </span>
            <el-icon><caret-bottom /></el-icon>
          </div>
          <template #dropdown>
            <el-dropdown-menu>
              <router-link to="/admin/user/profile">
                <el-dropdown-item>个人中心</el-dropdown-item>
              </router-link>
              <el-dropdown-item command="setLayout" v-if="settingsStore.showSettings">
                <span>布局设置</span>
              </el-dropdown-item>
              <el-dropdown-item divided command="logout">
                <span>退出登录</span>
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus'
import Breadcrumb from '@/admin/components/breadcrumb/index.vue'
import { confirmBool } from '@/admin/libs/modal.js'
import TopNav from '@/admin/components/top_nav/index.vue'
import Hamburger from '@/admin/components/hamburger/index.vue'
import Screenfull from '@/admin/components/screenfull/index.vue'
import SizeSelect from '@/admin/components/size_select/index.vue'
import FontSizeSelect from '@/admin/components/font_size_select/index.vue'
import HeaderSearch from '@/admin/components/header_search/index.vue'
import AdminNotifications from '@/admin/components/admin_notifications.vue'
import { isDark, toggleDark } from '@/admin/libs/dark_mode.js'
import { useAppStore, useUserStore, useSettingsStore } from '@/admin/store/index.js'
import TagsView from './tags_view/index.vue'

const appStore = useAppStore()
const userStore = useUserStore()
const settingsStore = useSettingsStore()
const tagsInline = computed(() => settingsStore.tagsViewPlacement === 'inline')


function toggleSideBar() {
  appStore.toggleSideBar()
}

function handleCommand(command) {
  switch (command) {
    case 'setLayout':
      setLayout()
      break
    case 'logout':
      logout()
      break
    default:
      break
  }
}

async function logout() {
  if (!(await confirmBool('确定注销并退出系统吗?', { title: '提示' }))) return
  try {
    await userStore.logOut()
    location.href = '/admin/login'
  } catch (err) {
    ElMessage.error(err?.message || '退出登录失败，服务端会话可能仍然有效，请重试')
  }
}

const emits = defineEmits(['setLayout'])
function setLayout() {
  emits('setLayout')
}
</script>

<style lang="scss" scoped>
.navbar {
  position: relative;
  display: flex;
  align-items: center;
  height: var(--t-navbar-height);
  overflow: hidden;
  background: var(--t-bg-surface);
  border-bottom: 1px solid var(--t-border);
  box-shadow: none;

  .hamburger-container {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    height: 100%;
    padding-inline: var(--admin-navbar-hamburger-padding);
    transition: background var(--t-transition-fast) ease;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;

    &:hover {
      background: var(--t-bg-hover);
    }
  }

  .navbar-divider,
  .navbar-support-item {
    margin-inline: var(--admin-navbar-item-padding);
  }

  .navbar-icon {
    width: var(--admin-navbar-icon-size);
    height: var(--admin-navbar-icon-size);
  }

  .breadcrumb-container {
    // flex 弹性占位 + 单行横向滚动:窄屏面包屑不换行不裁字,超长可左右滑动,且不挤掉右侧菜单
    flex: 1;
    min-width: 0;
    overflow-x: auto;
    overflow-y: hidden;
    white-space: nowrap;
    -webkit-overflow-scrolling: touch; // iOS 惯性滚动
    scrollbar-width: none;
    &::-webkit-scrollbar {
      display: none;
    }

    // el-breadcrumb 默认 inline-block,窄屏会换行;强制不换行让其横向溢出可滑动
    :deep(.el-breadcrumb) {
      white-space: nowrap;
    }
    :deep(.el-breadcrumb__item) {
      float: none;
      display: inline-flex;
      align-items: center;
    }

    // DEC_20260926_150303 标签栏在面包屑右侧时面包屑定宽 320px(窄屏不超 40%), 切页标签起点不动, 超长横滚到最深一级
    // 宽度只由 flex-basis 决定不看内容; 空间不足时与标签栏(同为 320px basis)等比收缩, 不挤掉右侧菜单
    // position: relative 让 breadcrumb-leave-active 的绝对定位项被本容器裁剪, 不在切页动画时盖住标签
    &.with-tags {
      position: relative;
      flex: 0 1 320px;
      max-width: 40%;
    }
  }

  .topmenu-container {
    flex: 1;
    min-width: 0;
  }

  .right-menu {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    height: 100%;
    margin-left: auto;
    line-height: var(--t-navbar-height);

    &:focus {
      outline: none;
    }

    .right-menu-item {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      height: 100%;
      padding: 0 var(--admin-navbar-item-padding);
      color: var(--t-text-secondary);
      font-size: var(--admin-navbar-icon-size);

      &.hover-effect {
        transition: background var(--t-transition-fast) ease;
        cursor: pointer;
        border-radius: var(--t-radius);

        &:hover {
          background: var(--t-bg-hover);
        }
      }
    }

    .avatar-container {
      margin-right: var(--admin-navbar-edge-gap);

      .avatar-wrapper {
        .user-avatar {
          width: var(--admin-navbar-avatar-size);
          height: var(--admin-navbar-avatar-size);
          border-radius: var(--t-radius);
          cursor: pointer;
        }

        .avatar-name {
          margin-left: var(--admin-navbar-item-padding);
        }

        i {
          margin-left: 4px;
          font-size: var(--admin-font-reference);
          cursor: pointer;
        }
      }
    }
  }
}
</style>
