/**
 * cache.ts - 轻量本地缓存工具（小程序 / Web 通用）
 *
 * 设计目标（来自 docs/OPEN_SOURCE_RESEARCH.md §1 本地缓存兜底）：
 *   - 冷启动先渲染缓存，再后台刷新，保证离线可用与首屏体感。
 *   - 优先使用小程序 `wx.setStorageSync / wx.getStorageSync`；
 *     在非小程序环境（Vitest / 浏览器）回退到 localStorage；
 *     极端情况下回退到内存 Map，保证 API 永不抛错。
 *   - 支持 TTL 过期与按前缀批量清理。
 *
 * 所有方法均为同步，便于在 onLoad / setup 中直接读取。
 */

const NS = 'plastic_chain_cache:'

/** 存储后端抽象（wx / localStorage / 内存三选一）；get 返回 unknown 以兼容各端异构值。 */
interface CacheBackend {
  set: (k: string, v: string) => void
  get: (k: string) => unknown
  remove: (k: string) => void
  keys: () => string[]
}

/** 选择可用的存储后端，按优先级：wx -> localStorage -> 内存 */
function getBackend(): CacheBackend {
  // 1) 微信小程序原生存储
  if (typeof wx !== 'undefined' && wx && typeof wx.setStorageSync === 'function') {
    return {
      set: (k, v) => {
        try {
          wx.setStorageSync(k, v)
        } catch (e) {
          // 忽略写入异常（如超出存储配额），不阻断主流程
        }
      },
      get: (k) => {
        try {
          return wx.getStorageSync(k)
        } catch (e) {
          return ''
        }
      },
      remove: (k) => {
        try {
          wx.removeStorageSync(k)
        } catch (e) {
          /* noop */
        }
      },
      keys: () => {
        try {
          return (wx.getStorageInfoSync && wx.getStorageInfoSync().keys) || []
        } catch (e) {
          return []
        }
      }
    }
  }

  // 2) 浏览器 / jsdom 的 localStorage
  if (typeof localStorage !== 'undefined') {
    return {
      set: (k, v) => {
        try {
          localStorage.setItem(k, v)
        } catch (e) {
          /* noop */
        }
      },
      get: (k) => {
        try {
          return localStorage.getItem(k)
        } catch (e) {
          return null
        }
      },
      remove: (k) => {
        try {
          localStorage.removeItem(k)
        } catch (e) {
          /* noop */
        }
      },
      keys: () => {
        try {
          return Object.keys(localStorage)
        } catch (e) {
          return []
        }
      }
    }
  }

  // 3) 兜底内存存储（理论上不会走到，保证可用性）
  const mem = new Map<string, unknown>()
  return {
    set: (k, v) => void mem.set(k, v),
    get: (k) => (mem.has(k) ? mem.get(k) : null),
    remove: (k) => void mem.delete(k),
    keys: () => Array.from(mem.keys())
  }
}

function serialize(value: unknown, ttl: number): string {
  return JSON.stringify({ v: value, t: Date.now(), ttl: ttl || 0 })
}

/** 过期特殊标记：让调用方在读取时清理对应键。 */
const EXPIRED = '__expired__'

/**
 * 反序列化；过期或解析失败返回 fallback；过期用特殊标记让调用方清理。
 */
function deserialize(raw: unknown, fallback: unknown): unknown {
  if (raw == null || raw === '') return fallback
  try {
    const payload = JSON.parse(raw as string)
    if (payload.ttl && Date.now() - payload.t > payload.ttl) {
      return EXPIRED
    }
    return payload.v
  } catch (e) {
    return fallback
  }
}

/** setCache 选项：ttl 毫秒，0 表示不过期。 */
export interface SetCacheOptions {
  ttl?: number
}

/**
 * 写入缓存
 * @param key 缓存键（内部自动加命名空间前缀）
 * @param value 任意可 JSON 序列化的值
 * @param options ttl 毫秒，0 表示不过期
 */
export function setCache(key: string, value: unknown, options: SetCacheOptions = {}): void {
  const ttl = options.ttl || 0
  getBackend().set(NS + key, serialize(value, ttl))
}

/**
 * 读取缓存
 * @param key 缓存键
 * @param defaultValue 缺失或过期时返回
 * @returns 缓存值（unknown，调用方按需收窄）
 */
export function getCache(key: string, defaultValue: unknown = null): unknown {
  const backend = getBackend()
  const raw = backend.get(NS + key)
  const result = deserialize(raw, defaultValue)
  if (result === EXPIRED) {
    backend.remove(NS + key)
    return defaultValue
  }
  return result
}

/** 删除指定缓存 */
export function removeCache(key: string): void {
  getBackend().remove(NS + key)
}

/** 按前缀批量清理（prefix 为空则清空全部 PlasticChain 缓存） */
export function clearCache(prefix = ''): void {
  const full = NS + prefix
  const backend = getBackend()
  backend
    .keys()
    .filter((k) => typeof k === 'string' && k.startsWith(full))
    .forEach((k) => backend.remove(k))
}

export default { setCache, getCache, removeCache, clearCache }
