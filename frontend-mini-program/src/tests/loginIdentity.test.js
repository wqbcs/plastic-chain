/**
 * loginIdentity.test.js - 登录身份稳定性回归
 *
 * 旧实现用 `Date.now()` 生成 code，服务端又把 code 当 openid，导致同一设备
 * 每次登录都新建账号。这里锁住三条行为：
 *   1. H5 演示环境使用 localStorage 持久化 code，重复调用返回同一个值；
 *   2. 不同设备/清空存储会得到不同 code，但都带 guest_ 前缀；
 *   3. 小程序容器内优先使用 wx.login 返回的真实 code。
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { getOrCreateGuestCode, obtainLoginCode, hasWechatLogin } from '@/utils/loginIdentity'

describe('loginIdentity', () => {
  beforeEach(() => {
    localStorage.clear()
    delete globalThis.wx
    delete globalThis.__sulianGuestCode
  })

  afterEach(() => {
    delete globalThis.wx
    delete globalThis.__sulianGuestCode
  })

  it('H5 演示环境：同一存储重复取码保持稳定', () => {
    const first = getOrCreateGuestCode()
    const second = getOrCreateGuestCode()
    expect(first).toMatch(/^guest_[0-9a-f]{32}$/)
    expect(second).toBe(first)
    expect(localStorage.getItem('sulian_guest_code')).toBe(first)
  })

  it('清空存储后生成新身份，不会复用旧码', () => {
    const first = getOrCreateGuestCode()
    localStorage.clear()
    const second = getOrCreateGuestCode()
    expect(second).not.toBe(first)
    expect(second).toMatch(/^guest_/)
  })

  it('obtainLoginCode 在 H5 返回 demo=true 的稳定 guest code', async () => {
    const a = await obtainLoginCode()
    const b = await obtainLoginCode()
    expect(a.demo).toBe(true)
    expect(b.code).toBe(a.code)
  })

  it('小程序容器内使用 wx.login 的真实 code', async () => {
    globalThis.wx = {
      login: ({ success }) => success({ code: 'wx-real-code' })
    }

    expect(hasWechatLogin()).toBe(true)
    const result = await obtainLoginCode()
    expect(result).toEqual({ code: 'wx-real-code', demo: false })
  })

  it('wx.login 失败时向上抛错，不静默降级为 guest 身份', async () => {
    globalThis.wx = {
      login: ({ fail }) => fail({ errMsg: 'login:fail' })
    }

    await expect(obtainLoginCode()).rejects.toThrow(/login:fail/)
  })
})
