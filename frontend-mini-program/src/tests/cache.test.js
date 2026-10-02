/**
 * cache.test.js - 本地缓存工具单元测试（缓存往返 / TTL / 清理）
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { setCache, getCache, removeCache, clearCache } from '@/utils/cache'

describe('cache.js - 本地缓存工具', () => {
  beforeEach(() => {
    // jsdom 环境下清理 localStorage，保证用例隔离
    if (typeof localStorage !== 'undefined') localStorage.clear()
    clearCache()
  })

  it('✓ 基本 set/get 往返（字符串）', () => {
    setCache('name', '塑链')
    expect(getCache('name')).toBe('塑链')
  })

  it('✓ 对象 / 数组可正确序列化往返', () => {
    const obj = { id: 1, tags: ['a', 'b'] }
    setCache('obj', obj)
    expect(getCache('obj')).toEqual(obj)
  })

  it('✓ 数字与布尔值往返', () => {
    setCache('n', 42)
    setCache('b', false)
    expect(getCache('n')).toBe(42)
    expect(getCache('b')).toBe(false)
  })

  it('✓ 缺失键返回默认值', () => {
    expect(getCache('missing')).toBeNull()
    expect(getCache('missing', 'fallback')).toBe('fallback')
  })

  it('✓ TTL 过期后返回默认值并清理', () => {
    setCache('temp', 'v', { ttl: 10 })
    expect(getCache('temp')).toBe('v')
    // 模拟过期：直接覆写底层存储为旧时间戳
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(
        'plastic_chain_cache:temp',
        JSON.stringify({ v: 'v', t: Date.now() - 1000, ttl: 10 })
      )
    }
    expect(getCache('temp')).toBeNull()
  })

  it('✓ removeCache 删除指定键', () => {
    setCache('k', 1)
    expect(getCache('k')).toBe(1)
    removeCache('k')
    expect(getCache('k')).toBeNull()
  })

  it('✓ clearCache 按前缀批量清理', () => {
    setCache('feed.a', 1)
    setCache('feed.b', 2)
    setCache('user.c', 3)
    clearCache('feed')
    expect(getCache('feed.a')).toBeNull()
    expect(getCache('feed.b')).toBeNull()
    expect(getCache('user.c')).toBe(3)
  })

  it('✓ clearCache 无前缀清空全部', () => {
    setCache('x', 1)
    setCache('y', 2)
    clearCache()
    expect(getCache('x')).toBeNull()
    expect(getCache('y')).toBeNull()
  })
})
