/**
 * 排行榜 / 挑战 / 徽章 接口测试 - Vitest
 * 复用 api.test.js 的 wx.request mock 方案加载真实 api 模块。
 */
import { describe, it, expect, beforeEach, beforeAll, vi, afterEach } from 'vitest'
import { hasDemoEntries } from '../utils/leaderboard'

let api
beforeAll(async () => {
  api = (await vi.importActual('@/api')).default
})

function setRequestResponder(responder) {
  global.wx.request = vi.fn((opts) => {
    const r = responder(opts)
    opts.success({ statusCode: r.statusCode, data: r.data })
  })
}

const OK_ENVELOPE = (data) => ({ code: 0, message: 'ok', data })

beforeEach(() => {
  global.wx = {
    canIUse: vi.fn(() => true),
    setStorageSync: vi.fn(),
    getStorageSync: vi.fn(() => null),
    removeStorageSync: vi.fn(),
    reLaunch: vi.fn(),
    request: vi.fn(),
  }
  api._resetAuthState()
})

afterEach(() => {
  delete global.wx
})

describe('排行榜接口', () => {
  it('getLeaderboard 默认返回积分榜 entries', async () => {
    setRequestResponder((opts) => {
      expect(opts.url).toContain('/leaderboard')
      expect(opts.url).toContain('metric=points')
      return {
        statusCode: 200,
        data: OK_ENVELOPE({ metric: 'points', entries: [{ rank: 1, user_id: 1, nickname: 'A', score: 100 }] }),
      }
    })
    api.authToken.value = 'tok'
    const data = await api.getLeaderboard()
    expect(data.metric).toBe('points')
    expect(data.entries).toHaveLength(1)
    expect(data.entries[0].nickname).toBe('A')
    expect(data.entries[0].score).toBe(100)
  })

  it('getLeaderboard 可指定 carbon 指标与 limit', async () => {
    let calledUrl = ''
    setRequestResponder((opts) => {
      calledUrl = opts.url
      return { statusCode: 200, data: OK_ENVELOPE({ metric: 'carbon', entries: [] }) }
    })
    api.authToken.value = 'tok'
    await api.getLeaderboard('carbon', 20)
    expect(calledUrl).toContain('metric=carbon')
    expect(calledUrl).toContain('limit=20')
  })
})

describe('挑战与徽章接口', () => {
  it('getChallenges 返回 challenges 数组', async () => {
    setRequestResponder((opts) => {
      expect(opts.url).toContain('/challenges')
      return { statusCode: 200, data: OK_ENVELOPE({ challenges: [{ id: 1, title: 'T' }] }) }
    })
    api.authToken.value = 'tok'
    const data = await api.getChallenges()
    expect(Array.isArray(data.challenges)).toBe(true)
    expect(data.challenges[0].title).toBe('T')
  })

  it('getChallengeProgress 返回 progress', async () => {
    setRequestResponder((opts) => {
      expect(opts.url).toContain('/challenges/1/progress')
      return {
        statusCode: 200,
        data: OK_ENVELOPE({ progress: { challenge: { id: 1 }, current: 40, target: 100, percent: 40, completed: false } }),
      }
    })
    api.authToken.value = 'tok'
    const data = await api.getChallengeProgress(1)
    expect(data.progress.current).toBe(40)
    expect(data.progress.target).toBe(100)
    expect(data.progress.percent).toBe(40)
  })

  it('getBadges 返回 badges 数组', async () => {
    setRequestResponder((opts) => {
      expect(opts.url).toContain('/profile/badges')
      return {
        statusCode: 200,
        data: OK_ENVELOPE({ badges: [{ key: 'first_recycle', name: '首次回收', earned: true }] }),
      }
    })
    api.authToken.value = 'tok'
    const data = await api.getBadges()
    expect(data.badges[0].earned).toBe(true)
  })
})

describe('hasDemoEntries - 榜单诚实口径', () => {
  it('有 DEMO 行就算有演示数据（页脚要说明这句）', () => {
    expect(hasDemoEntries([{ data_source: 'REAL' }, { data_source: 'DEMO' }])).toBe(true)
  })

  it('全是 REAL → 不加说明（真实环境不该挂着无关的一句话）', () => {
    expect(hasDemoEntries([{ data_source: 'REAL' }, { data_source: '' }])).toBe(false)
  })

  it('空榜 / 非数组 / 脏行都不抛错', () => {
    expect(hasDemoEntries([])).toBe(false)
    expect(hasDemoEntries(null)).toBe(false)
    expect(hasDemoEntries([null, undefined, {}])).toBe(false)
  })
})
