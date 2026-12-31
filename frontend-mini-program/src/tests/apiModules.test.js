/**
 * apiModules.test.js —— API 层集成测试（R13/T7 回归防线）
 *
 * 背景：`src/api/index` 的默认导出只暴露 `request`，从未提供 `get` / `post` / `put` / `del`。
 * notification / verifier 两个模块曾误用 `api.get` / `api.post`，运行期必然抛出
 * `TypeError: api.get is not a function`，导致 FE-3（消息通知中心）与 FE-1（M 端核验）
 * 完全不可用；而既有 store 层测试全部绕过 API 层，未能拦截。
 *
 * 本文件按 team.test.js 的范式补齐 API 层集成测试：
 *   - 用 vi.importActual 加载「真实」的 @/api（覆盖 tests/setup.js 的全局 mock）；
 *   - 只 mock 传输层 global.wx.request；
 *   - 断言真实发出的 url / method / params / body / Authorization，以及信封解包结果。
 * 因此任何「调用了默认导出上不存在的方法」的回归都会在这里立即失败。
 */
import { describe, it, expect, beforeEach, beforeAll, afterEach, vi } from 'vitest'
import notificationApi from '@/api/notification'
import verifierApi from '@/api/verifier'
import { getMyCertificates, issueCertificate, getCertificate } from '@/api/certificate'

// notification.js / verifier.js 均以 `import api from '@/api'` 取默认导出，
// 故需用真实 @/api 覆盖 setup.js 的全局 mock（否则默认导出缺失）。
vi.mock('@/api', async () => {
  const actual = await vi.importActual('@/api')
  return { ...actual, default: actual.default }
})

let api
beforeAll(async () => {
  api = (await vi.importActual('@/api')).default
})

/** 记录最近一次 wx.request 的入参，供断言使用。 */
let lastRequest = null

/**
 * 安装传输层 mock：responder 返回 { statusCode, data }。
 * @param {(opts: object) => {statusCode: number, data: object}} responder
 */
function setRequestResponder(responder) {
  lastRequest = null
  global.wx.request = vi.fn((opts) => {
    lastRequest = opts
    const r = responder(opts)
    opts.success({ statusCode: r.statusCode, data: r.data })
  })
}

const OK_ENVELOPE = (data) => ({ code: 0, message: 'success', data })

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

describe('@/api 默认导出契约（根因守卫）', () => {
  it('只暴露 request 作为底层请求入口，不提供 get/post/put/del 简写', () => {
    expect(typeof api.request).toBe('function')
    // 这四个键从未存在；任何业务模块使用它们都会在运行期抛 TypeError。
    expect(api.get).toBeUndefined()
    expect(api.post).toBeUndefined()
    expect(api.put).toBeUndefined()
    expect(api.del).toBeUndefined()
  })

  it('request 返回完整信封 { code, message, data } 而非内层 data', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ hello: 'world' }) }))
    const env = await api.request({ url: '/notifications/stats' })
    expect(env.code).toBe(0)
    expect(env.message).toBe('success')
    expect(env.data).toEqual({ hello: 'world' })
  })
})

describe('通知中心 API（FE-3 / notification.js）', () => {
  it('getNotifications 默认拉取第 1 页 20 条并解包分页数据', async () => {
    const paginated = {
      items: [
        {
          id: 1,
          user_id: 9,
          event_type: 'deposit_success',
          title: '投递成功',
          body: '已回收 2.5kg',
          ref_type: 'recycling_order',
          ref_id: 100,
          is_read: false,
          read_at: null,
          created_at: '2026-08-01T10:00:00Z',
          updated_at: '2026-08-01T10:00:00Z',
        },
      ],
      pagination: { page: 1, page_size: 20, total: 1, total_pages: 1 },
    }
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE(paginated) }))

    const data = await notificationApi.getNotifications()

    expect(lastRequest.method).toBe('GET')
    expect(lastRequest.url).toContain('/notifications')
    expect(lastRequest.url).toContain('page=1')
    expect(lastRequest.url).toContain('page_size=20')
    expect(lastRequest.header.Authorization).toBe('Bearer tok')
    expect(data).toEqual(paginated)
    expect(data.items[0].title).toBe('投递成功')
  })

  it('getNotifications 透传自定义 page / page_size', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ items: [], pagination: { page: 3, page_size: 5, total: 0, total_pages: 0 } }),
    }))

    const data = await notificationApi.getNotifications(3, 5)

    expect(lastRequest.url).toContain('page=3')
    expect(lastRequest.url).toContain('page_size=5')
    expect(data.pagination.page).toBe(3)
  })

  it('getNotificationStats 命中 /notifications/stats 并返回红点计数', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ unread: 3, total: 12 }) }))

    const data = await notificationApi.getNotificationStats()

    expect(lastRequest.method).toBe('GET')
    expect(lastRequest.url).toContain('/notifications/stats')
    expect(data).toEqual({ unread: 3, total: 12 })
  })

  it('getNotificationSettings 返回可订阅事件类型目录', async () => {
    const settings = {
      types: [
        { event_type: 'deposit_success', label: '投递成功' },
        { event_type: 'points_credited', label: '积分到账' },
      ],
      default_on: true,
    }
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE(settings) }))

    const data = await notificationApi.getNotificationSettings()

    expect(lastRequest.method).toBe('GET')
    expect(lastRequest.url).toContain('/notifications/settings')
    expect(data.types).toHaveLength(2)
    expect(data.default_on).toBe(true)
  })

  it('markNotificationRead 以 POST 命中 /notifications/:id/read', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ ok: true }) }))

    const data = await notificationApi.markNotificationRead(42)

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/notifications/42/read')
    expect(data).toEqual({ ok: true })
  })

  it('markAllNotificationsRead 以 POST 命中 /notifications/read-all 并返回受影响条数', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ count: 7 }) }))

    const data = await notificationApi.markAllNotificationsRead()

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/notifications/read-all')
    expect(data.count).toBe(7)
  })
})

describe('核验员 API（FE-1 / verifier.js）', () => {
  it('mLogin 以 POST 提交 phone/password 并返回 M 端令牌', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ token: 'm-token', m_admin_id: 8, role: 'manager' }),
    }))

    const data = await verifierApi.mLogin('13800138000', 'pwd123')

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/m/login')
    expect(lastRequest.data).toEqual({ phone: '13800138000', password: 'pwd123' })
    expect(data).toEqual({ token: 'm-token', m_admin_id: 8, role: 'manager' })
  })

  it('verifyDelivery 以 POST 提交 verification_code 并返回核验结果', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ status: 'VERIFIED', points: 25, order_id: 1001 }),
    }))

    const data = await verifierApi.verifyDelivery('VC-ABC-123')

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/m/verify-delivery')
    expect(lastRequest.data).toEqual({ verification_code: 'VC-ABC-123' })
    expect(data.status).toBe('VERIFIED')
    expect(data.points).toBe(25)
    expect(data.order_id).toBe(1001)
  })

  it('rejectOrder 以 POST 提交 verification_code + reason + reason_code', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ status: 'REJECTED' }) }))

    const data = await verifierApi.rejectOrder('VC-ABC-123', '物料污染', 'MATERIAL_MISMATCH')

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/m/reject')
    expect(lastRequest.data).toEqual({
      verification_code: 'VC-ABC-123',
      reason: '物料污染',
      reason_code: 'MATERIAL_MISMATCH',
    })
    expect(data.status).toBe('REJECTED')
  })

  it('registerStock 以 POST 提交 recovery_point_id + weight_kg', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ message: 'stock registered', kg: 12.5 }),
    }))

    const data = await verifierApi.registerStock(3, 12.5)

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/m/stock')
    expect(lastRequest.data).toEqual({ recovery_point_id: 3, weight_kg: 12.5 })
    expect(data.kg).toBe(12.5)
  })

  it('reportIssue 以 POST 提交 recovery_point_id + description', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ message: 'issue reported' }) }))

    const data = await verifierApi.reportIssue(5, '箱体满溢')

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/m/report-issue')
    expect(lastRequest.data).toEqual({ recovery_point_id: 5, description: '箱体满溢' })
    expect(data.message).toBe('issue reported')
  })
})

/**
 * 证书 API 走 @/utils/request（OP-2 重试层），其默认导出是
 * { requestWithRetry, getOfflineState } 对象而非函数。历史上本模块误用默认导入
 * 并直接调用，运行期必抛 `TypeError: default is not a function`——
 * 与 api.get 同类事故，且被 CertificateView.test.js 的整模块 mock 掩盖。
 */
describe('链上存证 API（FE-5 / certificate.ts）', () => {
  const CERT = {
    id: 1,
    cert_no: 'CERT-20260803-A1B2C3',
    subject_type: 'USER',
    subject_id: 9,
    subject_name: '张三',
    carbon_kg: 12.34,
    source_ref: 'order:1001',
    payload_hash: '0xabc',
    verify_url: 'https://example.com/verify/CERT-20260803-A1B2C3',
    issued_by: 0,
    issued_at: '2026-08-03T10:00:00Z',
    created_at: '2026-08-03T10:00:00Z',
    updated_at: '2026-08-03T10:00:00Z',
  }

  it('getMyCertificates 命中 /certificates/me 并解包证书列表', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ certificates: [CERT] }) }))

    const data = await getMyCertificates()

    expect(lastRequest.method).toBe('GET')
    expect(lastRequest.url).toContain('/certificates/me')
    expect(data.certificates).toHaveLength(1)
    expect(data.certificates[0].cert_no).toBe(CERT.cert_no)
  })

  it('issueCertificate 以 POST 提交 subject_type / subject_id', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE(CERT) }))

    const data = await issueCertificate({ subject_type: 'TEAM', subject_id: 7 })

    expect(lastRequest.method).toBe('POST')
    expect(lastRequest.url).toContain('/certificates/issue')
    expect(lastRequest.data).toEqual({ subject_type: 'TEAM', subject_id: 7 })
    expect(data.cert_no).toBe(CERT.cert_no)
  })

  it('getCertificate 按 cert_no 查询并解包证书', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE(CERT) }))

    const data = await getCertificate('CERT-20260803-A1B2C3')

    expect(lastRequest.method).toBe('GET')
    expect(lastRequest.url).toContain('/certificates/CERT-20260803-A1B2C3')
    expect(data.carbon_kg).toBe(12.34)
  })
})
