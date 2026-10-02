/**
 * useResource.ts - 数据请求资源组合式（骨架屏 + 缓存兜底 + 错误边界）
 *
 * 落地 docs/OPEN_SOURCE_RESEARCH.md §1 的分阶段加载 + §3 异常降级：
 *   1. 冷启动：先以缓存数据即时渲染（fromCache=true），再后台刷新。
 *   2. 加载中：loading=true，由页面用 SkeletonLoader 展示骨架屏。
 *   3. 成功：写入缓存，fromCache 复位。
 *   4. 失败：捕获错误、保留缓存兜底数据、置 error，供 ErrorBoundary 重试。
 *
 * 本文件为 useResource.js 的类型化版本（R13 P0② T3）；行为完全一致，
 * 返回契约（data/loading/error/fromCache/load/retry）保持不变。
 *
 * @param cacheKey 缓存键（与 cache.ts 命名空间一致）
 * @param fetcher 返回 Promise 的取数函数
 * @param options.initialValue 初始值
 * @param options.ttl 缓存 TTL（毫秒），默认 5 分钟
 * @param options.onError 错误回调
 */
import { ref, Ref } from 'vue'
import { getCache, setCache } from '@/utils/cache'
import { captureError } from '@/utils/errorBoundary'

export interface UseResourceOptions<T> {
  initialValue?: T
  ttl?: number
  onError?: (err: unknown) => void
}

export interface UseResourceReturn<T> {
  data: Ref<T | null>
  loading: Ref<boolean>
  error: Ref<unknown>
  fromCache: Ref<boolean>
  load: () => Promise<T | null>
  retry: () => Promise<T | null>
}

export function useResource<T>(
  cacheKey: string,
  fetcher: () => Promise<T>,
  options: UseResourceOptions<T> = {}
): UseResourceReturn<T> {
  const initial: T | null =
    options.initialValue !== undefined ? options.initialValue : (getCache(cacheKey, null) as T | null)
  // Vue 的 ref<T> 实际返回 Ref<UnwrapRef<T>>，与声明的 Ref<T | null> 存在方差差异，
  // 故在赋值时断言回目标类型（深层响应式语义不变）。
  const data = ref(initial) as Ref<T | null>
  const loading = ref(false)
  const error = ref<unknown>(null)
  const fromCache = ref(
    initial != null && !(Array.isArray(initial) && (initial as unknown[]).length === 0)
  )
  const ttl = options.ttl || 5 * 60 * 1000
  const onError = typeof options.onError === 'function' ? options.onError : () => {}

  async function load(): Promise<T | null> {
    loading.value = true
    error.value = null
    try {
      const result = await fetcher()
      data.value = result
      setCache(cacheKey, result, { ttl })
      fromCache.value = false
      return result
    } catch (err) {
      error.value = err
      // 异常降级：保留缓存兜底数据，不白屏
      captureError(err, { cacheKey, phase: 'useResource.load' })
      onError(err)
      return data.value
    } finally {
      loading.value = false
    }
  }

  /** 重试：重新请求 */
  function retry(): Promise<T | null> {
    return load()
  }

  return { data, loading, error, fromCache, load, retry }
}

export default useResource
