/**
 * 登录身份获取。
 *
 * 为什么需要这一层：
 * - 微信 `wx.login()` 返回的 code 是一次性临时凭证，服务端交换后才得到稳定
 *   openid。旧代码用 `Date.now()` 伪造 code，导致同一设备每次登录都是新用户。
 * - H5 演示环境没有微信容器，必须使用**本机持久化**的 guest code，保证同一
 *   设备重复登录映射到同一账号；界面同时明确标注"演示登录"。
 */

import { translate } from '@/locale/i18n'

const GUEST_CODE_KEY = 'sulian_guest_code'
const GUEST_PREFIX = 'guest_'

/** 当前是否运行在可调用 wx.login 的小程序容器内。 */
export function hasWechatLogin() {
  return typeof wx !== 'undefined' && typeof wx.login === 'function'
}

function randomHex(length = 32) {
  const bytes = new Uint8Array(length / 2)
  if (typeof crypto !== 'undefined' && crypto.getRandomValues) {
    crypto.getRandomValues(bytes)
  } else {
    for (let i = 0; i < bytes.length; i++) {
      bytes[i] = Math.floor(Math.random() * 256)
    }
  }
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

/**
 * 取本机持久化的 guest code；不存在则生成并写回。
 * @param {Storage} [storage] 可注入以便测试
 */
export function getOrCreateGuestCode(storage) {
  const store = storage || (typeof localStorage !== 'undefined' ? localStorage : null)
  if (!store) {
    // 极端情况（无 storage）：至少保证本次会话内稳定，不退化为时间戳。
    if (!globalThis.__sulianGuestCode) {
      globalThis.__sulianGuestCode = GUEST_PREFIX + randomHex()
    }
    return globalThis.__sulianGuestCode
  }
  const existing = store.getItem(GUEST_CODE_KEY)
  if (existing) return existing
  const code = GUEST_PREFIX + randomHex()
  store.setItem(GUEST_CODE_KEY, code)
  return code
}

/**
 * 获取登录 code。
 * @returns {Promise<{code: string, demo: boolean}>}
 */
export async function obtainLoginCode() {
  if (hasWechatLogin()) {
    return new Promise((resolve, reject) => {
      wx.login({
        success: (res) => {
          if (res && res.code) {
            resolve({ code: res.code, demo: false })
          } else {
            reject(new Error(translate('login.error_no_code')))
          }
        },
        fail: (err) => reject(new Error(err && err.errMsg ? err.errMsg : translate('login.error_failed')))
      })
    })
  }
  return { code: getOrCreateGuestCode(), demo: true }
}
