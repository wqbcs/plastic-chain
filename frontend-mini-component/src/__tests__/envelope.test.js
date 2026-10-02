// 响应信封工具单测：unwrap / ApiError / isPaginated
import { describe, it, expect } from 'vitest'
import { unwrap, ApiError, isPaginated } from '@/utils/envelope'

describe('unwrap', () => {
  it('code === 0 时返回 data 部分', () => {
    const data = { id: 1, name: '塑链' }
    expect(unwrap({ code: 0, message: 'ok', data })).toBe(data)
  })

  it('data 为 null / undefined 时不抛错，原样返回', () => {
    expect(unwrap({ code: 0, data: null })).toBeNull()
    expect(unwrap({ code: 0 })).toBeUndefined()
  })

  it('code !== 0 时抛出 ApiError', () => {
    expect(() => unwrap({ code: 4001, message: 'token 失效' })).toThrow(ApiError)
  })

  it('抛出 ApiError 时携带 code / message / data', () => {
    const env = { code: 4001, message: 'token 失效', data: { retry: false } }
    try {
      unwrap(env)
      throw new Error('应当抛错但未抛')
    } catch (e) {
      expect(e).toBeInstanceOf(ApiError)
      expect(e.name).toBe('ApiError')
      expect(e.code).toBe(4001)
      expect(e.message).toBe('token 失效')
      expect(e.data).toEqual({ retry: false })
    }
  })

  it('非对象 / 空值抛出 ApiError(-1)', () => {
    expect(() => unwrap(null)).toThrow(ApiError)
    expect(() => unwrap(undefined)).toThrow(ApiError)
    expect(() => unwrap('not an object')).toThrow(ApiError)
    try {
      unwrap(null)
    } catch (e) {
      expect(e.code).toBe(-1)
      expect(e.message).toBe('响应格式异常')
    }
  })
})

describe('ApiError', () => {
  it('缺省 message 时回退为“请求失败”', () => {
    const err = new ApiError(500)
    expect(err.message).toBe('请求失败')
    expect(err.code).toBe(500)
    expect(err.name).toBe('ApiError')
  })

  it('是 Error 的实例', () => {
    expect(new ApiError(1, 'x')).toBeInstanceOf(Error)
  })
})

describe('isPaginated', () => {
  it('同时含 items 数组与 pagination 对象时返回 true', () => {
    expect(isPaginated({ items: [], pagination: { total: 3 } })).toBe(true)
    expect(isPaginated({ items: [1, 2], pagination: { total: 0 } })).toBe(true)
  })

  it('缺少 pagination 时返回 false', () => {
    expect(isPaginated({ items: [] })).toBe(false)
  })

  it('items 不是数组时返回 false', () => {
    expect(isPaginated({ items: 'not-array', pagination: {} })).toBe(false)
    expect(isPaginated({ pagination: {} })).toBe(false)
  })

  it('后端配置列表（configs 数组，无 pagination）返回 false', () => {
    expect(isPaginated({ configs: [] })).toBe(false)
  })

  it('空 / 非对象输入返回 false', () => {
    expect(isPaginated(null)).toBe(false)
    expect(isPaginated(undefined)).toBe(false)
    expect(isPaginated([])).toBe(false)
  })
})
