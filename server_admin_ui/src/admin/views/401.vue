<template>
  <div class="errPage-wrapper">
    <div class="theme-toggle" @click="toggleDark()">
      <el-icon v-if="isDark"><Sunny /></el-icon>
      <el-icon v-else><Moon /></el-icon>
    </div>
    <div class="errPage-container">
      <el-button icon="arrow-left" class="pan-back-btn" @click="back">返回</el-button>
      <el-row>
        <el-col :span="12">
          <h1 class="text-jumbo text-ginormous">401错误!</h1>
          <h2>您没有访问权限!</h2>
          <h6>对不起,您没有访问权限,请不要进行非法操作!您可以返回主页面</h6>
          <ul class="list-unstyled">
            <li>
              <router-link to="/">回首页</router-link>
            </li>
          </ul>
        </el-col>
        <el-col :span="12">
          <img :src="errGif" width="313" height="428" alt="Girl has dropped her ice cream." />
        </el-col>
      </el-row>
    </div>
  </div>
</template>

<script setup>
import { Sunny, Moon } from '@element-plus/icons-vue'

import errImage from '@/admin/assets/401_images/401.gif'
import { isDark, toggleDark } from '@/admin/libs/dark_mode.js'

const route = useRoute()
const router = useRouter()

const errGif = ref(errImage + '?' + +new Date())

function back() {
  if (route.query.noGoBack) {
    router.push({ path: '/' })
  } else {
    router.go(-1)
  }
}
</script>

<style lang="scss" scoped>
.errPage-wrapper {
  min-height: 100vh;
  background: var(--admin-bg-page);
  transition: background 0.3s;
}

.errPage-container {
  width: 800px;
  max-width: 100%;
  margin: 0 auto;
  padding-top: 100px;

  h2 {
    color: var(--admin-text-primary);
  }

  h6 {
    color: var(--admin-text-secondary);
  }

  .pan-back-btn {
    border: none !important;
    background: #008489;
    color: #fff;
  }

  .pan-gif {
    display: block;
    margin: 0 auto;
  }

  .pan-img {
    display: block;
    width: 100%;
    margin: 0 auto;
  }

  .text-jumbo {
    color: var(--admin-text-primary);
    font-size: calc(var(--admin-font-reference, 14px) + 46px);
    font-weight: 700;
  }

  .list-unstyled {
    font-size: var(--admin-font-reference, 14px);

    li {
      padding-bottom: 5px;
    }

    a {
      color: #008489;
      text-decoration: none;

      &:hover {
        text-decoration: underline;
      }
    }
  }
}

.theme-toggle {
  position: fixed;
  top: 16px;
  right: 16px;
  z-index: 50;
  width: 36px;
  height: 36px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  cursor: pointer;
  background: var(--admin-bg-surface);
  color: var(--admin-text-secondary);
  box-shadow: var(--admin-shadow);
  transition: all 0.3s;

  &:hover {
    background: var(--admin-bg-surface-alt);
    color: var(--admin-text-primary);
  }
}
</style>
