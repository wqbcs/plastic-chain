/**
 * invite.test.js - 邀请裂变（分享 + 绑定 + 统计）测试
 *   - utils/share.js：分享落地路径构建、邀请人参数解析（纯函数，直接覆盖）
 *   - 真实 api 层：bindInvite 以 POST 提交 invite_code；getInviteStats 返回统计
 *
 * 接口测试用 vi.importActual 加载真实 @/api，并 mock 全局 wx.request。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

import { buildSharePath, parseInviter } from '@/utils/share'

describe('utils/share.js - 分享落地路径', () => {
  it('buildSharePath 携带 inviter=<userId>', () => {
    expect(buildSharePath(42)).toBe('/pages/Home/Home?inviter=42')
    expect(buildSharePath('42')).toBe('/pages/Home/Home?inviter=42')
  })

  it('userId 为空时返回不带参数的落地页根路径', () => {
    expect(buildSharePath(null)).toBe('/pages/Home/Home')
    expect(buildSharePath('')).toBe('/pages/Home/Home')
    expect(buildSharePath(undefined)).toBe('/pages/Home/Home')
  })

  it('parseInviter 优先取 inviter，兼容 inviterId', () => {
    expect(parseInviter({ inviter: '7' })).toBe('7')
    expect(parseInviter({ inviterId: '7' })).toBe('7')
    expect(parseInviter({})).toBe('')
    expect(parseInviter(null)).toBe('')
    expect(parseInviter({ inviter: '' })).toBe('')
  })
})

describe('api 邀请 - 真实请求层', () => {
  let api
  beforeEach(async () => {
    api = (await vi.importActual('@/api')).default
    global.wx = {
      canIUse: vi.fn(() => true),
      setStorageSync: vi.fn(),
      getStorageSync: vi.fn(() => null),
      request: vi.fn((opts) => {
        opts.success({ statusCode: 200, data: { code: 0, message: 'ok', data: { ok: true } } })
      })
    }
    api._resetAuthState()
  })
  afterEach(() => {
    delete global.wx
  })

  it('bindInvite 以 POST 提交 invite_code', async () => {
    const data = await api.bindInvite('ABC123')
    const call = global.wx.request.mock.calls[0][0]
    expect(call.url).toContain('/invite/bind')
    expect(call.method).toBe('POST')
    expect(call.data).toEqual({ invite_code: 'ABC123' })
    expect(data).toEqual({ ok: true })
  })

  it('getInviteStats 返回邀请统计（已邀请/已奖励/已得积分）', async () => {
    global.wx.request = vi.fn((opts) => {
      opts.success({
        statusCode: 200,
        data: {
          code: 0,
          message: 'ok',
          data: { invited_total: 3, rewarded_count: 2, earned_points: 100 }
        }
      })
    })
    const data = await api.getInviteStats()
    const call = global.wx.request.mock.calls[0][0]
    expect(call.url).toContain('/invite/stats')
    expect(data.invited_total).toBe(3)
    expect(data.rewarded_count).toBe(2)
    expect(data.earned_points).toBe(100)
  })
})
