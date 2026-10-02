// 响应信封工具：统一判断后端 { code, message, data } 结构
// 约定：code === 0 表示业务成功；非 0 抛错（含 message）
//
// 后台契约核心：
//   request<T>() 已在拦截器内 unwrap，res 即 data —— 业务侧直接消费 T，
//   严禁写 res.data.x（T 上无 .data 信封字段）。unwrap 在此完成信封解包。

/** 后端统一响应信封结构。 */
export interface Envelope<T = unknown> {
  code: number
  message?: string
  data: T
}

/** 解包失败时抛出的业务错误，携带后端 code 与原始 data。 */
export class ApiError extends Error {
  code: number
  data: unknown

  constructor(code: number, message?: string, data?: unknown) {
    super(message || '请求失败')
    this.name = 'ApiError'
    this.code = code
    this.data = data
  }
}

/**
 * 解包信封：成功返回 data；失败抛 ApiError。
 * @param envelope 后端原始响应（应含 code / data）
 */
export function unwrap<T = unknown>(envelope: unknown): T {
  if (!envelope || typeof envelope !== 'object') {
    throw new ApiError(-1, '响应格式异常')
  }
  const env = envelope as Envelope<T>
  if (env.code === 0) {
    return env.data
  }
  throw new ApiError(env.code, env.message, env.data)
}

/**
 * 是否为分页响应（含 items 数组 + pagination 对象）。
 * @param data 待判断的数据
 */
export function isPaginated(data: unknown): data is { items: unknown[]; pagination: unknown } {
  if (!data || typeof data !== 'object') return false
  const d = data as { items?: unknown; pagination?: unknown }
  return Array.isArray(d.items) && Boolean(d.pagination)
}
