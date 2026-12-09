// Cloudflare Turnstile 脚本单例按需懒加载器（admin 与 client 共用，避免重复注入/重复轮询）

const SCRIPT_SRC = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
const READY_TIMEOUT_MS = 10000
const POLL_INTERVAL_MS = 100

let loadingPromise = null
let scriptInjected = false

const injectScript = (bust) => {
  scriptInjected = true
  const script = document.createElement('script')
  script.src = bust ? `${SCRIPT_SRC}&_r=${bust}` : SCRIPT_SRC
  script.async = true
  script.defer = true
  document.head.appendChild(script)
}

const pollReady = () =>
  new Promise((resolve, reject) => {
    const started = Date.now()
    const tick = () => {
      if (window.turnstile) {
        resolve(window.turnstile)
        return
      }
      if (Date.now() - started > READY_TIMEOUT_MS) {
        reject(new Error('turnstile_load_timeout'))
        return
      }
      setTimeout(tick, POLL_INTERVAL_MS)
    }
    tick()
  })

export const loadTurnstileScript = () => {
  if (loadingPromise) return loadingPromise
  if (!window.turnstile && !scriptInjected) injectScript()
  loadingPromise = pollReady().catch((e) => {
    loadingPromise = null
    throw e
  })
  return loadingPromise
}

export const reloadTurnstileScript = () => {
  loadingPromise = null
  if (!window.turnstile) injectScript(Date.now())
  return loadTurnstileScript()
}
