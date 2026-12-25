import axios from 'axios'
import type { AxiosRequestConfig, AxiosResponse } from 'axios'
import { ElMessage } from 'element-plus'
import { unwrap, ApiError } from '@/utils/envelope'
import { localizeMessage } from '@/utils/messages'

// ===== 基础配置 =====
const API_BASE = import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080/api/v1'
const STORAGE_KEY = 'admin_console_auth'

// ===== 令牌存储（localStorage 明文；管理后台内网场景，后续可升级加密）=====
function persistTokens(payload: Record<string, unknown>): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(payload))
  } catch (e) {
    /* 忽略存储失败 */
  }
}

export interface StoredTokens {
  access_token: string
  /**
   * Split-Token：refresh_token 由后端写进 HttpOnly Cookie（pc_rt），JS 读不到也不落 LS。
   * 该字段仅为兼容历史残留类型保留，运行期不再写入。
   */
  refresh_token?: string
  admin?: { admin_id: number; role: string } | null
  updated_at?: number
}

function getStoredTokens(): StoredTokens | null {
  try {
    const s = localStorage.getItem(STORAGE_KEY)
    return s ? JSON.parse(s) : null
  } catch (e) {
    return null
  }
}

function clearTokens(): void {
  try {
    localStorage.removeItem(STORAGE_KEY)
  } catch (e) {
    /* 忽略 */
  }
}

// 内存态 access/refresh（响应式由 store 负责；此处仅请求层使用）
function getAccessToken(): string {
  const t = getStoredTokens()
  return t ? t.access_token : ''
}

// ===== 401 单飞刷新 + 请求队列（复用 C 端已验证模式）=====
let isRefreshing = false
let subscribers: Array<{ resolve: (token: string) => void; reject: (err: Error) => void }> = []

function notifySubscribers(token: string | null): void {
  const subs = subscribers
  subscribers = []
  subs.forEach((s) => (token ? s.resolve(token) : s.reject(new Error('refresh failed'))))
}

async function doRefresh(): Promise<string> {
  // Split-Token：刷新令牌在 HttpOnly Cookie（pc_rt）里，浏览器自动附带；请求体保持空，后端只认 Cookie。
  const prev = getStoredTokens()
  // 刷新请求绕过拦截器自身的 401 处理，避免递归
  const resp = await axios.post(
    `${API_BASE}/auth/refresh`,
    {},
    { headers: { 'Content-Type': 'application/json' }, withCredentials: true },
  )
  const env = resp.data
  if (!env || env.code !== 0 || !env.data || !env.data.access_token) {
    throw new Error('refresh failed')
  }
  const newTokens = {
    access_token: env.data.access_token,
    admin: prev?.admin || null,
    updated_at: Date.now(),
  }
  persistTokens(newTokens)
  return newTokens.access_token
}

function handleUnauthorized(): Promise<string> {
  if (isRefreshing) {
    return new Promise((resolve, reject) => subscribers.push({ resolve, reject }))
  }
  isRefreshing = true
  return doRefresh()
    .then((token) => {
      notifySubscribers(token)
      return token
    })
    .catch((err) => {
      notifySubscribers(null)
      clearTokens()
      redirectToLogin()
      throw err
    })
    .finally(() => {
      isRefreshing = false
    })
}

function redirectToLogin(): void {
  if (typeof window !== 'undefined') {
    const path = window.location.pathname
    if (path !== '/login') {
      window.location.href = '/login'
    }
  }
}

// ===== Axios 实例 =====
const http = axios.create({
  baseURL: API_BASE,
  timeout: 15000,
  withCredentials: true, // 携带 HttpOnly 刷新 Cookie（pc_rt），跨源dev也能维持会话
  headers: { 'Content-Type': 'application/json' },
})

// 请求拦截：自动带 access token
http.interceptors.request.use((config) => {
  const token = getAccessToken()
  if (token) {
    ;(config.headers as Record<string, string>) = config.headers || {}
    ;(config.headers as Record<string, string>).Authorization = `Bearer ${token}`
  }
  return config
})

// 响应拦截：解包信封 + 统一错误 + 401 单飞刷新重放
http.interceptors.response.use(
  (response: AxiosResponse) => {
    const envelope = response.data
    try {
      return unwrap(envelope) // 返回 data 部分
    } catch (err) {
      if (err instanceof ApiError) {
        ElMessage.error(localizeMessage(err.message) || '请求失败')
      }
      return Promise.reject(err)
    }
  },
  async (error: unknown) => {
    const axiosError = error as { response?: { status: number; data: { message?: string } }; config?: AxiosRequestConfig & { _retry?: boolean }; message?: string }
    const status = axiosError.response ? axiosError.response.status : 0
    const config = axiosError.config || {}

    if (status === 401 && !config._retry) {
      try {
        const token = await handleUnauthorized()
        config._retry = true
        config.headers = config.headers || {}
        config.headers.Authorization = `Bearer ${token}`
        return http(config as AxiosRequestConfig)
      } catch (e) {
        // 刷新失败已跳登录
        return Promise.reject(e)
      }
    }

    // 非 401 或重放仍失败：统一提示
    const env = axiosError.response ? axiosError.response.data : null
    const msg = localizeMessage((env && env.message) || axiosError.message)
    ElMessage.error(msg)
    return Promise.reject(error)
  },
)

// ===== 统一请求入口 =====
async function request<T = unknown>(method: string, url: string, { params, data }: { params?: Record<string, unknown>; data?: unknown } = {}): Promise<T> {
  const resp = await http.request<T>({ method, url, params, data })
  // 响应拦截器已解包信封，此处直接返回内层业务数据，不要再取 .data
  return resp as T
}

export default {
  get: <T = unknown>(url: string, opts?: { params?: Record<string, unknown> }): Promise<T> => request<T>('GET', url, opts),
  post: <T = unknown>(url: string, data?: unknown, opts?: Record<string, unknown>): Promise<T> => request<T>('POST', url, { data, ...opts }),
  put: <T = unknown>(url: string, data?: unknown, opts?: Record<string, unknown>): Promise<T> => request<T>('PUT', url, { data, ...opts }),
  delete: <T = unknown>(url: string, opts?: { params?: Record<string, unknown> }): Promise<T> => request<T>('DELETE', url, opts),
  // 暴露底层实例（少数场景需要原始响应时用）
  instance: http,
  persistTokens,
  getStoredTokens,
  clearTokens,
}
