import { describe, expect, it } from 'vitest'
import { normalizeWsBase, deriveWsBase, buildWsUrl } from '@/utils/wsBase'

describe('normalizeWsBase · 去尾斜杠与 /api/v1 后缀', () => {
  it('空值返回空串', () => {
    expect(normalizeWsBase('')).toBe('')
    expect(normalizeWsBase(null)).toBe('')
    expect(normalizeWsBase(undefined)).toBe('')
  })

  it('去掉末尾斜杠与 /api/v1 后缀（大小写不敏感）', () => {
    expect(normalizeWsBase('http://a:8080/')).toBe('http://a:8080')
    expect(normalizeWsBase('http://a/api/v1/')).toBe('http://a')
    expect(normalizeWsBase('https://b/API/V1')).toBe('https://b')
    expect(normalizeWsBase('wss://host')).toBe('wss://host')
  })
})

describe('deriveWsBase · 协议换算与同源推导', () => {
  it('显式 VITE_WS_BASE_URL 优先级最高，压过 apiBase', () => {
    expect(deriveWsBase({ explicit: 'wss://x:9000', apiBase: 'http://a:8080/api/v1' }))
      .toBe('wss://x:9000')
  })

  it('http API 基址换 ws，https 换 wss，host 与端口照抄', () => {
    expect(deriveWsBase({ apiBase: 'http://api.example.com:8080/api/v1' }))
      .toBe('ws://api.example.com:8080')
    expect(deriveWsBase({ apiBase: 'https://api.example.com' }))
      .toBe('wss://api.example.com')
  })

  it('相对 API 基址跟随页面 origin：http→ws，https→wss', () => {
    expect(deriveWsBase({ apiBase: '/api/v1', origin: 'http://localhost:8099' }))
      .toBe('ws://localhost:8099')
    expect(deriveWsBase({ apiBase: '/api/v1', origin: 'https://chain.example.com' }))
      .toBe('wss://chain.example.com')
  })

  it('解析不了的绝对地址回退到同源 origin 分支', () => {
    expect(deriveWsBase({ apiBase: 'not-a-url', origin: 'http://localhost:8099' }))
      .toBe('ws://localhost:8099')
  })

  it('既无 apiBase 也无可用 origin 时退回兜底基址', () => {
    expect(deriveWsBase({ origin: '' })).toBe('ws://localhost:8080')
  })
})

describe('buildWsUrl · 基址与路径拼接', () => {
  it('绝对 API 基址换算后拼上 WS 路由', () => {
    expect(buildWsUrl('/ws/dashboard', { VITE_API_BASE_URL: 'http://a:8080/api/v1' }))
      .toBe('ws://a:8080/ws/dashboard')
  })

  it('路径缺前导斜杠时补齐', () => {
    expect(buildWsUrl('ws/notify', { VITE_API_BASE_URL: 'http://a:8080' }))
      .toBe('ws://a:8080/ws/notify')
  })
})
