<template>
  <div class="login">
    <div class="login-top-bar">
      <div class="theme-toggle" @click="toggleDark()">
        <el-icon v-if="isDark"><Sunny /></el-icon>
        <el-icon v-else><Moon /></el-icon>
      </div>
    </div>
    <el-form ref="loginRef" :model="loginForm" :rules="loginRules" class="login-form">
      <h3 class="title">TeraX 管理后台</h3>
      <el-form-item prop="username">
        <el-input v-model="loginForm.username" type="text" size="large" autocomplete="username" placeholder="账号">
          <template #prefix><Icon icon="lucide:user" class="el-input__icon input-icon" /></template>
        </el-input>
      </el-form-item>
      <el-form-item prop="password">
        <el-input
          v-model="loginForm.password"
          type="password"
          show-password
          size="large"
          autocomplete="current-password"
          placeholder="密码"
          @keyup.enter="handleLogin"
        >
          <template #prefix><Icon icon="lucide:lock" class="el-input__icon input-icon" /></template>
        </el-input>
      </el-form-item>
      <el-form-item prop="code" v-if="captchaEnabled">
        <el-input
          v-model="loginForm.code"
          size="large"
          autocomplete="off"
          placeholder="验证码"
          style="width: 63%"
          @keyup.enter="handleLogin"
        >
          <template #prefix><Icon icon="lucide:shield" class="el-input__icon input-icon" /></template>
        </el-input>
        <img
          v-if="safeCodeUrl"
          :src="safeCodeUrl"
          alt="图形验证码"
          class="w-1/3 h-10 float-right cursor-pointer object-contain rounded"
          @click="getCode"
        />
      </el-form-item>
      <el-form-item v-if="turnstileRequired && turnstileSiteKey" prop="turnstileToken">
        <AdminTurnstileWidget
          ref="turnstileRef"
          :site-key="turnstileSiteKey"
          action="admin_login"
          v-model="loginForm.turnstileToken"
        />
      </el-form-item>
      <el-checkbox v-model="loginForm.rememberMe" style="margin: 0 0 25px">记住账号</el-checkbox>
      <el-form-item style="width: 100%">
        <el-button :loading="loading" size="large" type="primary" style="width: 100%" @click.prevent="handleLogin">
          <span v-if="!loading">登 录</span>
          <span v-else>登 录 中...</span>
        </el-button>
      </el-form-item>
      <el-form-item v-if="oidcEnabled" style="width: 100%">
        <el-button :loading="oidcLoading" size="large" style="width: 100%" @click.prevent="handleSsoLogin">
          <Icon icon="lucide:key-round" class="mr-1 el-input__icon" />
          SSO 登录
        </el-button>
      </el-form-item>
    </el-form>
  </div>
</template>

<script setup>
import { Sunny, Moon } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'

import { getCodeImg, checkCaptchaRequired, oidcStatus, oidcStart, oidcCallback } from '@/admin/libs/index.js'
import { sanitizeAdminRedirect } from '@/admin/libs/auth.js'
import { storage, AuthKeys } from '@/shared/libs/storage/index.js'
import { env } from '@/shared/libs/env.js'
import { useUserStore } from '@/admin/store/index.js'
import AdminTurnstileWidget from '@/admin/components/turnstile_widget.vue'
import { isDark, toggleDark } from '@/admin/libs/dark_mode.js'

const DATA_IMAGE_RE = /^data:image\/(?:png|jpeg|webp);base64,[A-Za-z0-9+/=]+$/

const isSafeOidcAuthorizeUrl = (raw) => {
  try {
    const parsed = new URL(String(raw ?? '').trim())
    if (parsed.protocol === 'https:') return true
    return env.isDev && parsed.protocol === 'http:'
  } catch {
    return false
  }
}

const userStore = useUserStore()
const route = useRoute()
const router = useRouter()
const loginRef = ref(null)

const loginForm = ref({
  username: '',
  password: '',
  rememberMe: false,
  code: '',
  uuid: '',
  turnstileToken: '',
})

const loginRules = {
  username: [{ required: true, trigger: 'blur', message: '请输入您的账号' }],
  password: [{ required: true, trigger: 'blur', message: '请输入您的密码' }],
  code: [{ required: true, trigger: 'change', message: '请输入验证码' }],
}

const codeUrl = ref('')
const safeCodeUrl = computed(() => (DATA_IMAGE_RE.test(codeUrl.value) ? codeUrl.value : ''))
const loading = ref(false)
// 验证码开关
const captchaEnabled = ref(false)
// Cloudflare Turnstile 全局人机验证开关（由后端 /check-captcha-required 驱动）
const turnstileRequired = ref(false)
const turnstileSiteKey = ref('')
const turnstileRef = ref(null)
// OIDC/SSO 开关(后端探测是否启用)
const oidcEnabled = ref(false)
const oidcLoading = ref(false)
const redirect = ref(undefined)

watch(
  route,
  (newRoute) => {
    const raw = Array.isArray(newRoute.query?.redirect) ? newRoute.query.redirect[0] : newRoute.query?.redirect
    redirect.value = raw ? sanitizeAdminRedirect(raw) : undefined
  },
  { immediate: true },
)

function handleLogin() {
  loginRef.value.validate((valid) => {
    if (valid) {
      if (turnstileRequired.value && turnstileSiteKey.value && !loginForm.value.turnstileToken) {
        ElMessage.warning('请先完成人机验证')
        return
      }
      loading.value = true
      // 仅记住账号，永不将密码写入 localStorage（密码记忆由浏览器原生密码管理器处理）
      if (loginForm.value.rememberMe) {
        storage.set(AuthKeys.loginRemember, {
          username: loginForm.value.username.trim(),
          rememberMe: true,
        })
      } else {
        storage.remove(AuthKeys.loginRemember)
      }
      // 调用action的登录方法
      userStore
        .login(loginForm.value)
        .then(() => {
          router.push(sanitizeAdminRedirect(redirect.value))
        })
        .catch(() => {
          loading.value = false
          loginForm.value.turnstileToken = ''
          turnstileRef.value?.reset()
          // 登录失败后检查是否需要图片验证码或 Turnstile
          checkNeedCaptcha()
        })
    }
  })
}

function getCode() {
  getCodeImg().then((res) => {
    if (!res) return
    const img = String(res.data?.img ?? '').trim()
    codeUrl.value = DATA_IMAGE_RE.test(img) ? img : ''
    loginForm.value.uuid = res.data?.uuid || ''
  })
}

function checkNeedCaptcha() {
  checkCaptchaRequired().then((res) => {
    if (!res) return
    captchaEnabled.value = Boolean(res.data?.captchaRequired)
    turnstileRequired.value = Boolean(res.data?.turnstileRequired)
    turnstileSiteKey.value = res.data?.turnstileSiteKey || ''
    if (captchaEnabled.value) {
      getCode()
    }
  })
}

function loadRemembered() {
  const saved = storage.get(AuthKeys.loginRemember, null)
  if (!saved || typeof saved !== 'object') return
  const username = typeof saved.username === 'string' ? saved.username : ''
  // 自动清理历史版本曾误存的 password 字段
  if ('password' in saved) {
    if (username && saved.rememberMe) {
      storage.set(AuthKeys.loginRemember, { username, rememberMe: true })
    } else {
      storage.remove(AuthKeys.loginRemember)
    }
  }
  loginForm.value = {
    ...loginForm.value,
    username,
    password: '',
    rememberMe: Boolean(saved.rememberMe && username),
  }
}

function probeOidc() {
  oidcStatus().then((res) => {
    if (res) oidcEnabled.value = !!res.data?.enabled
  })
}

function handleSsoLogin() {
  oidcLoading.value = true
  const safeTarget = redirect.value ? sanitizeAdminRedirect(redirect.value, '') : ''
  if (safeTarget) sessionStorage.setItem('oidc_redirect', safeTarget)
  else sessionStorage.removeItem('oidc_redirect')
  oidcStart()
    .then((res) => {
      const authorizeUrl = res?.data?.url
      if (authorizeUrl && isSafeOidcAuthorizeUrl(authorizeUrl)) {
        window.location.href = authorizeUrl
      } else {
        if (authorizeUrl) ElMessage.error('SSO 授权地址协议不安全，已阻止跳转')
        oidcLoading.value = false
      }
    })
    .catch(() => {
      oidcLoading.value = false
    })
}

// OIDC 回调:IdP 把浏览器重定向回登录页并带 code/state(redirectUri 配成本登录页),换取与密码登录同源的 HttpOnly Cookie 会话
function handleOidcCallback(code, state) {
  loading.value = true
  oidcCallback(code, state)
    .then((res) => {
      if (!res) {
        recoverFromOidcFailure()
        return
      }
      userStore.loginByToken(res.data?.csrfToken || '')
      const savedRedirect = sessionStorage.getItem('oidc_redirect')
      sessionStorage.removeItem('oidc_redirect')
      router.push(sanitizeAdminRedirect(savedRedirect))
    })
    .catch(() => {
      recoverFromOidcFailure()
    })
}

function recoverFromOidcFailure() {
  loading.value = false
  oidcLoading.value = false
  oidcEnabled.value = false
  sessionStorage.removeItem('oidc_redirect')
  router.replace({ path: route.path, query: {} }).then(() => {
    probeOidc()
    checkNeedCaptcha()
    loadRemembered()
  })
}

if (route.query.code && route.query.state) {
  handleOidcCallback(route.query.code, route.query.state)
} else {
  probeOidc()
  checkNeedCaptcha()
  loadRemembered()
}
</script>

<style lang="scss" scoped>
.login {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  padding: 16px;
  background-color: var(--admin-bg-page);
  background-image: var(--admin-auth-gradient);
  transition:
    background-color 0.3s,
    background-image 0.3s;
}

.title {
  margin: 0 auto 30px;
  color: var(--admin-text-secondary);
  text-align: center;
}

.login-form {
  width: 100%;
  max-width: 400px;
  padding: 25px 25px 5px;
  border-radius: 6px;
  background: var(--admin-bg-surface);
  border: 1px solid var(--admin-border);
  box-shadow: var(--admin-shadow);
  transition:
    background 0.3s,
    border-color 0.3s,
    box-shadow 0.3s;

  .el-input {
    height: 40px;

    input {
      height: 40px;
    }
  }

  .input-icon {
    width: 14px;
    height: 39px;
    margin-left: 0;
  }
}

.login-top-bar {
  position: fixed;
  top: 16px;
  right: 16px;
  z-index: 50;
  display: flex;
  align-items: center;
  gap: 12px;
}

.theme-toggle {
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
