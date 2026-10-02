/**
 * useResource.test.js - 数据资源组合式测试
 *   - 分阶段加载（loading 切换 + 写缓存）
 *   - 冷启动渲染缓存
 *   - 失败缓存兜底 + 不抛出
 *   - retry 重新请求
 */
import { describe, it, expect, vi } from 'vitest'
import { useResource } from '@/composables/useResource'
import { clearCache } from '@/utils/cache'

describe('useResource.js - 分阶段加载 + 缓存兜底 + 错误边界', () => {
  beforeEach(() => clearCache())

  it('✓ 首次加载：loading true->false，写入缓存', async () => {
    const fetcher = vi.fn(async () => ({ items: [1, 2] }))
    const r = useResource('test.list', fetcher)
    expect(r.loading.value).toBe(false)
    const p = r.load()
    expect(r.loading.value).toBe(true)
    const res = await p
    expect(r.loading.value).toBe(false)
    expect(res).toEqual({ items: [1, 2] })
    expect(r.data.value).toEqual({ items: [1, 2] })
    expect(r.fromCache.value).toBe(false)
    expect(fetcher).toHaveBeenCalledTimes(1)
  })

  it('✓ 冷启动：存在缓存时 data 初始即为缓存值', async () => {
    const r0 = useResource('test.cold', async () => 'fresh')
    await r0.load()
    const r1 = useResource('test.cold', async () => 'never')
    expect(r1.data.value).toEqual('fresh')
    expect(r1.fromCache.value).toBe(true)
  })

  it('✓ 失败：捕获错误、保留缓存兜底、不抛出', async () => {
    const r = useResource('test.err', async () => {
      throw new Error('net')
    })
    const fallback = await r.load()
    expect(r.error.value).toBeInstanceOf(Error)
    expect(r.loading.value).toBe(false)
    expect(fallback).toBeNull()
  })

  it('✓ retry 重新请求并清除错误', async () => {
    let calls = 0
    const fetcher = vi.fn(async () => {
      calls++
      if (calls === 1) throw new Error('x')
      return 'ok'
    })
    const r = useResource('test.retry', fetcher)
    await r.load()
    expect(r.error.value).toBeTruthy()
    const res = await r.retry()
    expect(res).toBe('ok')
    expect(r.error.value).toBeNull()
    expect(calls).toBe(2)
  })
})
