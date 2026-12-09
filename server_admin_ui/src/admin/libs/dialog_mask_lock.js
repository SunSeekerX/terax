// DEC_20260908_151602 点遮罩不关: 遮罩文案 + 晃动
// el-dialog / ElMessageBox 点遮罩不关时,给 overlay 加 dialog-mask-lock,注入文案并在点击时晃对话框

export const DIALOG_MASK_LOCK_HINT = '点空白处不会关闭，请点对话框内按钮'
const SHAKE_MS = 400
const LOCK_CLASS = 'dialog-mask-lock'
const HINT_CLASS = 'dialog-mask-lock-hint'

const isLockedClick = (opts, defaultLocked) => {
  if (!opts) return defaultLocked
  if (opts.closeOnClickModal === true) return false
  if (opts.closeOnClickModal === false) return true
  return defaultLocked
}

const withLockClass = (opts, defaultLocked) => {
  const next = { ...(opts || {}) }
  if (!isLockedClick(next, defaultLocked)) return next
  const prev = next.modalClass
  if (typeof prev === 'string' && prev.includes(LOCK_CLASS)) return next
  next.modalClass = prev ? `${prev} ${LOCK_CLASS}` : LOCK_CLASS
  return next
}

// EP 重载: fn(msg, title, opts) 或 fn(msg, opts)
const wrapBoxFn = (fn, defaultLocked) => {
  return (message, title, options) => {
    if (title && typeof title === 'object' && options === undefined) {
      return fn(message, withLockClass(title, defaultLocked))
    }
    return fn(message, title, withLockClass(options, defaultLocked))
  }
}

const bindOverlay = (overlay) => {
  if (!(overlay instanceof HTMLElement)) return
  if (!overlay.classList.contains(LOCK_CLASS) && !overlay.classList.contains('channel-dialog-modal')) return
  if (overlay.dataset.maskLockBound === '1') return
  overlay.dataset.maskLockBound = '1'
  overlay.classList.add(LOCK_CLASS)

  let hint = overlay.querySelector(`:scope > .${HINT_CLASS}`)
  if (!hint) {
    hint = document.createElement('p')
    hint.className = HINT_CLASS
    hint.textContent = DIALOG_MASK_LOCK_HINT
    overlay.appendChild(hint)
  }

  let timer = null
  overlay.addEventListener('click', (e) => {
    if (e.target.closest('.el-dialog, .el-message-box, .dialog-mask-lock-panel')) return
    if (overlay.classList.contains('dialog-shaking')) return
    overlay.classList.add('dialog-shaking')
    hint.classList.add('is-active')
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => {
      overlay.classList.remove('dialog-shaking')
      hint.classList.remove('is-active')
      timer = null
    }, SHAKE_MS)
  })
}

const scan = () => {
  document.querySelectorAll('.dialog-mask-lock, .channel-dialog-modal').forEach(bindOverlay)
}

export const installDialogMaskLock = (ElMessageBox) => {
  if (ElMessageBox) {
    // alert 默认 closeOnClickModal=false; confirm/prompt 默认 true,仅显式 false 才锁
    ElMessageBox.alert = wrapBoxFn(ElMessageBox.alert.bind(ElMessageBox), true)
    ElMessageBox.confirm = wrapBoxFn(ElMessageBox.confirm.bind(ElMessageBox), false)
    ElMessageBox.prompt = wrapBoxFn(ElMessageBox.prompt.bind(ElMessageBox), false)
  }
  scan()
  const mo = new MutationObserver(scan)
  mo.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['class'] })
}
