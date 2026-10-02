/**
 * dpp.test.js —— R17 DPP 扫码验证接口编排（真实模块测试，非伪造）
 *
 * 模式对齐 apiModules.test.js：只 mock 传输层 global.wx.request，
 * 用真实的 @/api/dpp（经由 @/utils/request 的 requestWithRetry）发出请求，
 * 断言实际 url 与信封解包结果。
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { getDPP, verifyDPP, resolveGS1DPP } from '@/api/dpp'

// 加载真实 @/api（覆盖 tests/setup.js 的全局 mock），使 requestWithRetry
// 能够调用真实的 api.request → global.wx.request 路径。
vi.mock('@/api', async () => {
  const actual = await vi.importActual('@/api')
  return { ...actual, default: actual.default }
})

let lastRequest = null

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
  global.wx = { request: vi.fn() }
})

afterEach(() => {
  delete global.wx
})

describe('@/api/dpp —— R17 DPP 扫码验证接口编排', () => {
  it('getDPP 命中 /open/cert/chain/dpp/:batch_no 并解包 dpp', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ dpp: { batch_no: 'BATCH-1', product_name: '再生聚酯瓶片' } }),
    }))
    const dpp = await getDPP('BATCH-1')
    expect(lastRequest.method).toBe('GET')
    expect(lastRequest.url).toContain('/open/cert/chain/dpp/BATCH-1')
    expect(dpp.batch_no).toBe('BATCH-1')
    expect(dpp.product_name).toBe('再生聚酯瓶片')
  })

  it('verifyDPP 命中 /verify 子路径并返回三态', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ seal_valid: true, eidas_valid: true, content_valid: true, seal_algo: 'HMAC-SHA256+eIDAS' }),
    }))
    const v = await verifyDPP('BATCH-1')
    expect(lastRequest.url).toContain('/open/cert/chain/dpp/BATCH-1/verify')
    expect(v.seal_valid).toBe(true)
    expect(v.eidas_valid).toBe(true)
    expect(v.content_valid).toBe(true)
  })

  it('resolveGS1DPP 走通用解析器路径参数端点（URI 编码传输）', async () => {
    const uri = 'https://id.example.eu/01/09506000134352/10/BATCH-1'
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ dpp: { batch_no: 'BATCH-1' }, gtin: '09506000134352', batch_no: 'BATCH-1' }),
    }))
    const r = await resolveGS1DPP(uri)
    expect(lastRequest.method).toBe('GET')
    expect(lastRequest.url).toContain('/open/cert/chain/dpp/resolve/')
    expect(lastRequest.url).toContain(encodeURIComponent(uri))
    expect(r.batch_no).toBe('BATCH-1')
    expect(r.gtin).toBe('09506000134352')
  })
})
