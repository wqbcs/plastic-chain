/**
 * 复制文本到剪贴板（跨端三路降级）。
 *
 * 为什么值得单独一层：同一件事在三个环境里是三种 API，散落在页面里就会各写一套
 * 且大多只处理第一种情况：
 *   1. 安全上下文（https / localhost）→ navigator.clipboard；
 *   2. 微信小程序 / 微信内置浏览器 → wx.setClipboardData；
 *   3. 局域网 http 等非安全上下文 → 临时 textarea + execCommand（已废弃但仍可用，
 *      没有它，用户在手机浏览器里点「复制地址」会静默失败）。
 *
 * 返回布尔值而不是抛异常：调用方只需要决定提示「已复制」还是「复制失败」。
 */
export async function copyText(text) {
  const value = typeof text === 'string' ? text.trim() : ''
  if (!value) return false

  if (typeof navigator !== 'undefined' && navigator.clipboard && navigator.clipboard.writeText) {
    try {
      await navigator.clipboard.writeText(value)
      return true
    } catch (e) {
      /* 权限被拒或非安全上下文：继续走后面两种 */
    }
  }

  if (typeof wx !== 'undefined' && wx.setClipboardData) {
    return new Promise((resolve) => {
      try {
        wx.setClipboardData({
          data: value,
          success: () => resolve(true),
          fail: () => resolve(false),
        })
      } catch (e) {
        resolve(false)
      }
    })
  }

  if (typeof document === 'undefined') return false
  try {
    const area = document.createElement('textarea')
    area.value = value
    // 固定定位 + 透明，避免复制时页面跳动或闪出一个可见框
    area.setAttribute('readonly', '')
    area.style.position = 'fixed'
    area.style.top = '-1000px'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    const ok = document.execCommand && document.execCommand('copy')
    document.body.removeChild(area)
    return !!ok
  } catch (e) {
    return false
  }
}
