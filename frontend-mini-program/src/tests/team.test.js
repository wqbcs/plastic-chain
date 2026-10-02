/**
 * 团队排行榜接口测试 - Vitest
 * 复用 wx.request mock 方案加载真实 api 模块（与 leaderboard.test.js 一致）。
 */
import { describe, it, expect, beforeEach, beforeAll, vi, afterEach } from 'vitest'
import teamApi from '@/api/team'

// team.js 以 `import api from '@/api'` 取默认导出并复用其 request，
// 故本文件需用真实 @/api 模块覆盖 setup.js 的全局 mock（否则默认导出缺失）。
vi.mock('@/api', async () => {
  const actual = await vi.importActual('@/api')
  return { ...actual, default: actual.default }
})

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
  api.authToken.value = 'tok'
})

afterEach(() => {
  delete global.wx
})

describe('团队排行榜接口', () => {
  it('getTeamLeaderboard 默认返回总榜碳减排 entries', async () => {
    let calledUrl = ''
    setRequestResponder((opts) => {
      calledUrl = opts.url
      expect(opts.url).toContain('/leaderboard/team')
      return {
        statusCode: 200,
        data: OK_ENVELOPE({ scope: 'all', metric: 'carbon', entries: [{ rank: 1, team_id: 1, team_name: 'A队', tier: 'S', total_carbon_reduction_kg: 100, member_count: 5 }] }),
      }
    })
    const data = await teamApi.getTeamLeaderboard()
    expect(calledUrl).toContain('scope=all')
    expect(calledUrl).toContain('metric=carbon')
    expect(data.entries).toHaveLength(1)
    expect(data.entries[0].team_name).toBe('A队')
  })

  it('getTeamLeaderboard 支持 scope/metric/force 透传', async () => {
    let calledUrl = ''
    setRequestResponder((opts) => {
      calledUrl = opts.url
      return { statusCode: 200, data: OK_ENVELOPE({ scope: 'week', metric: 'points', entries: [] }) }
    })
    await teamApi.getTeamLeaderboard('week', 'points', 20, true)
    expect(calledUrl).toContain('scope=week')
    expect(calledUrl).toContain('metric=points')
    expect(calledUrl).toContain('limit=20')
    expect(calledUrl).toContain('force=1')
  })

  it('getMyTeam 返回我的团队信息', async () => {
    setRequestResponder((opts) => {
      expect(opts.url).toContain('/teams/mine')
      return { statusCode: 200, data: OK_ENVELOPE({ team_id: 1, role: 'member', captain_user_id: 2 }) }
    })
    const data = await teamApi.getMyTeam()
    expect(data.team_id).toBe(1)
    expect(data.role).toBe('member')
  })

  it('joinTeam 发送 invite_code', async () => {
    let body = null
    setRequestResponder((opts) => {
      body = opts.data
      expect(opts.url).toContain('/teams/join')
      return { statusCode: 200, data: OK_ENVELOPE({ team: { id: 1, name: 'A队' }, role: 'member' }) }
    })
    const data = await teamApi.joinTeam('ABC123')
    expect(body.invite_code).toBe('ABC123')
    expect(data.team.name).toBe('A队')
  })

  it('getTeamMembers 返回队内成员', async () => {
    setRequestResponder((opts) => {
      expect(opts.url).toContain('/teams/1/members')
      return { statusCode: 200, data: OK_ENVELOPE({ team_id: 1, members: [{ rank: 1, user_id: 9, nickname: 'X', carbon_reduction_kg: 10 }] }) }
    })
    const data = await teamApi.getTeamMembers(1)
    expect(data.team_id).toBe(1)
    expect(data.members[0].nickname).toBe('X')
  })
})
