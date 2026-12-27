import { describe, it, expect } from 'vitest'
import { failureKind, isUserFacingMessage, userFacingError } from '@/utils/apiFailure'

// 四语里只验中文口径，翻译函数用最小桩：把键原样回显，便于断言「选了哪个键」。
const t = (k) => `[${k}]`

describe('utils/apiFailure - 失败归因', () => {
  it('本机断网优先于一切（api 层已打标记）', () => {
    expect(failureKind({ offline: true, status: 500 })).toBe('offline')
  })

  it('status 0 = 请求没走通', () => {
    expect(failureKind({ status: 0 })).toBe('unreachable')
    expect(failureKind({ response: { status: 0 } })).toBe('unreachable')
  })

  it('404 = 查无此条，5xx = 服务不可用，其它 4xx = 业务失败', () => {
    expect(failureKind({ response: { status: 404 } })).toBe('notFound')
    expect(failureKind({ status: 404 })).toBe('notFound')
    expect(failureKind({ response: { status: 500 } })).toBe('unavailable')
    expect(failureKind({ response: { status: 503 } })).toBe('unavailable')
    expect(failureKind({ response: { status: 422 } })).toBe('failed')
    expect(failureKind({ response: { status: 200 } })).toBe('failed')
  })

  it('axios 的「请求没出去」：带 request 无 response，或 ERR_NETWORK', () => {
    expect(failureKind({ request: {}, code: 'ERR_NETWORK' })).toBe('unreachable')
    expect(failureKind({ code: 'ERR_NETWORK' })).toBe('unreachable')
    expect(failureKind({ response: { status: 404 }, request: {} })).toBe('notFound')
  })

  it('fetch 抛的 TypeError 也是「连不上」——实测线上就栽在这里', () => {
    // API_BASE 指到一个不存在的域名时，fetch 抛 TypeError('Failed to fetch')，
    // 既没有 response 也没有 code；不认它就会退到页面兜底文案「查询失败，请确认批次号」，
    // 把「服务没通」说成「你输错了」。
    expect(failureKind(new TypeError('Failed to fetch'))).toBe('unreachable')
    expect(failureKind(Object.assign(new Error('Load failed'), { name: 'TypeError' }))).toBe('unreachable')
    expect(failureKind(new Error('Network Error'))).toBe('unreachable')
  })

  it('不按 TypeError 通判：代码 bug 不能被说成「连不上网络」', () => {
    expect(failureKind(new TypeError('x.y is not a function'))).toBe('failed')
    expect(failureKind(new TypeError('Cannot read properties of null'))).toBe('failed')
  })

  it('裸 Error 不是「连不上」——否则会把中文业务提示误判成网络问题', () => {
    expect(failureKind(new Error('批次号格式不对'))).toBe('failed')
    expect(failureKind(new Error('request failed'))).toBe('failed')
    expect(failureKind(undefined)).toBe('failed')
    expect(failureKind(null)).toBe('failed')
  })
})

describe('utils/apiFailure - 挡英文原文', () => {
  it('只认含中文的消息当用户文案', () => {
    expect(isUserFacingMessage('批次号格式不对')).toBe(true)
    expect(isUserFacingMessage('request failed')).toBe(false)
    expect(isUserFacingMessage('Network Error')).toBe(false)
    expect(isUserFacingMessage('')).toBe(false)
    expect(isUserFacingMessage(undefined)).toBe(false)
    expect(isUserFacingMessage(500)).toBe(false)
  })

  it('失败态文案：四类各自落到固定键，裸英文走页面兜底键', () => {
    expect(userFacingError({ offline: true }, t, 'page.fail')).toBe('[common.network_offline]')
    expect(userFacingError({ status: 0 }, t, 'page.fail')).toBe('[common.unreachable]')
    expect(userFacingError({ response: { status: 404 } }, t, 'page.fail')).toBe('[common.not_found]')
    expect(userFacingError({ response: { status: 500 } }, t, 'page.fail')).toBe('[common.unavailable]')
    expect(userFacingError(new Error('request failed'), t, 'page.fail')).toBe('[page.fail]')
    // 'Network Error' 属于网络层字眼，落到连不上而不是页面兜底
    expect(userFacingError(new Error('Network Error'), t, 'page.fail')).toBe('[common.unreachable]')
  })

  it('页面可覆盖措辞（护照页 404 想说「未找到护照数据」）', () => {
    expect(
      userFacingError({ response: { status: 404 } }, t, 'dpp.query_failed', { notFound: 'dpp.no_dpp_data' }),
    ).toBe('[dpp.no_dpp_data]')
    expect(
      userFacingError({ response: { status: 502 } }, t, 'dpp.query_failed', { unavailable: 'dpp.service_down' }),
    ).toBe('[dpp.service_down]')
  })

  it('后端给的业务中文消息原样保留，不被兜底文案盖掉', () => {
    expect(userFacingError(new Error('批次号格式不对'), t, 'dpp.query_failed')).toBe('批次号格式不对')
    expect(userFacingError({ response: { status: 422, data: { message: '批次号格式不对' } }, message: '批次号格式不对' }, t, 'x')).toBe(
      '批次号格式不对',
    )
  })
})
