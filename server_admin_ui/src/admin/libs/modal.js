import { ElMessage, ElMessageBox, ElNotification, ElLoading } from 'element-plus'

import { copyTextToClipboard, getClipboardFailureMessage } from '@/shared/libs/clipboard.js'

let loadingInstance

export const msg = (content) => ElMessage.info(content)
export const msgError = (content) => ElMessage.error(content)
export const msgSuccess = (content) => ElMessage.success(content)
export const alert = (content, options = {}) => ElMessageBox.alert(content, '系统提示', options)
export const alertWarning = (content, options = {}) => ElMessageBox.alert(content, '系统提示', { type: 'warning', ...options })
export const notify = (content) => ElNotification.info(content)
export const confirm = (content) =>
  ElMessageBox.confirm(content, '系统提示', { confirmButtonText: '确定', cancelButtonText: '取消', type: 'warning' })
// 二次确认:返回 Promise<boolean>,确认 true,取消/关闭/ESC false.
// 用法:if (!(await confirmBool('确定删除?', { title: '确认删除' }))) return
export const confirmBool = (message, options = {}) => {
  const { title = '提示', type = 'warning', ...rest } = options
  return ElMessageBox.confirm(message, title, { type, ...rest })
    .then(() => true)
    .catch((e) => {
      // 用户取消/关闭/ESC: ElMessageBox reject 'cancel'/'close',属正常流程,静默返回 false
      if (e === 'cancel' || e === 'close') return false
      // 其余是真实错误(渲染失败/组件已卸载/参数异常等):打印完整堆栈,仍按未确认处理避免误执行危险操作
      console.error(e)
      return false
    })
}
// 放弃未保存修改确认(统一文案: 放弃修改/继续编辑): 返回 Promise<boolean>
export const confirmDiscard = (message = '放弃尚未保存的修改?', options = {}) =>
  confirmBool(message, { title: '关闭确认', confirmButtonText: '放弃修改', cancelButtonText: '继续编辑', ...options })
// 单行文本输入: 返回去空白后的字符串, 取消/关闭返回 null; 空白不可提交
export const promptText = async (message, title = '请输入', options = {}) => {
  try {
    const { value } = await ElMessageBox.prompt(message, title, {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      inputValidator: (input) => (input && input.trim() ? true : '不能为空'),
      ...options,
    })
    return value.trim()
  } catch (e) {
    if (e === 'cancel' || e === 'close') return null
    console.error(e)
    return null
  }
}
export const prompt = (content, options = {}) =>
  ElMessageBox.prompt(content, '系统提示', { confirmButtonText: '确定', cancelButtonText: '取消', type: 'warning', ...options })
export const loading = (content) => {
  loadingInstance = ElLoading.service({ lock: true, text: content, background: 'rgba(0, 0, 0, 0.7)' })
}
export const closeLoading = () => loadingInstance.close()

// 复制:真值 shared/libs/clipboard(含 execCommand 兜底),禁止再走 vueuse 单路径
// 失败合同:默认吞失败只弹错误(兼容 fire-and-forget 调用,无 unhandled rejection);
// throwOnError:true 时 rethrow,供 await+catch 做"请手动复制"二次提示
// skipEmpty:true 时 null/空串直接忽略,避免把界面占位符复制成 "undefined"/"null"
// successText/failText 覆盖默认成功/失败文案(失败仍经 getClipboardFailureMessage 给出内嵌页权限提示)
export const copyToClipboard = async (text, { silent, throwOnError, skipEmpty, successText, failText = '复制失败' } = {}) => {
  if (skipEmpty && (text == null || text === '')) return
  try {
    await copyTextToClipboard(text == null ? '' : String(text))
    ElMessage.success(successText ?? (silent ? '已复制' : '已复制: ' + text))
  } catch (error) {
    console.error(error)
    ElMessage.error(getClipboardFailureMessage(failText, error))
    if (throwOnError) throw error
  }
}
// 点击复制常用形态:提示"已复制"不带内容,空值忽略
export const copy = (value) => copyToClipboard(value, { silent: true, skipEmpty: true })
