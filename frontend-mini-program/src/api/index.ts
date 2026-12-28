/**
 * api/index.ts —— C 端统一请求层（R13/T7 类型收口）。
 *
 * 类型契约的第一原则：**类型必须与运行期行为严格对齐**。
 * 本模块的 `request()` 返回的是服务端「信封」`{ code, message, data }`，
 * 而不是解包后的内层 data；业务子模块负责 `return res.data`。
 *
 * 默认导出对象的类型由对象字面量精确推断，因此访问其上不存在的属性
 * （历史事故：`api.get` / `api.post`）会在 `vue-tsc` 阶段直接报 TS2339，
 * 而不是等到运行期才抛 `TypeError: api.get is not a function`。
 */
import { ref } from 'vue'
import type { Ref } from 'vue'
import type { Envelope } from '@/types/contract'

// 信封类型的单一事实来源在 @/types/contract；此处再导出，方便业务模块
// 直接 `import type { Envelope } from '@/api'`（isolatedModules 要求 export type）。
export type { Envelope }

// ==================== 公共类型 ====================

/** 允许的 HTTP 方法（transport 内部统一大写化）。 */
export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH'

/** query string 可承载的标量值。 */
export type QueryValue = string | number | boolean | null | undefined

/** query 参数表。 */
export type QueryParams = Record<string, QueryValue>

/** 请求头表。 */
export type HeaderMap = Record<string, string>

/**
 * 统一请求入参。
 * `_retry` 为内部字段：401 单飞刷新后重放请求时置位，防止无限重试。
 */
export interface RequestOptions {
  url: string
  method?: HttpMethod
  data?: unknown
  params?: QueryParams
  header?: HeaderMap
  /**
   * 内部字段：标记该请求已因 401 重放过一次。
   */
  _retry?: boolean
  /**
   * 保留调用方自己写进 header 的 Authorization，不让本模块用 C 端令牌覆盖或删除它。
   *
   * 为什么必须存在：M 端（核验员）与 C 端是两套登录态，`/m/*` 用的是
   * 「令牌交换台」里的核验员令牌。而 `request()` 默认会用 C 端 access token
   * 覆盖 Authorization，未登录时还会**删掉**它 —— 于是 M 端请求发出去时
   * 一个令牌都没有，线上表现为「核销永远 401」，接口级 e2e 却完全看不到。
   */
  preserveAuthorization?: boolean
  /**
   * 匿名公开请求：既不带 C 端令牌，401 也不触发刷新与跳登录。
   *
   * 为什么必须有这条通道：分享链接（/share/carbon/:token）与公开护照这类端点，
   * 访问者本来就不是本平台用户。若走默认通道，令牌失效时后端回 401，
   * 前端会去 refresh、失败后 clearTokens + redirectToLogin —— 一个拿着别人分享
   * 链接的路人被莫名踢到登录页，而正确语义是「这条链接失效了」。
   */
  anonymous?: boolean
}

/** 携带 HTTP 响应信息的错误（传输层抛出）。 */
export interface HttpError extends Error {
  response?: { status: number; data: unknown }
}

/**
 * @deprecated P0-4 起不再落地持久化双 Token。
 * 保留类型仅为兼容历史 import，运行期不再产生该结构。
 */
export interface AuthTokens {
  access_token: string
  refresh_token?: string
  updated_at?: number
}

/**
 * /auth/refresh 与 /auth/wechat-login 的内层 data。
 *
 * P0-4 后 refresh_token **不再出现在响应体**（改由 HttpOnly Cookie 下发），
 * 因此该字段标记为可选，且客户端代码一律不得读取它。
 */
export interface TokenPair {
  access_token: string
  refresh_token?: string
}

/** 登录类接口的内层 data（wechat-login / admin-login）。 */
export interface LoginResult extends TokenPair {
  user_id?: number
  role?: string
}

/** 尚未逐字段收口到后端契约的 JSON 载荷（后续按 handler 契约继续细化）。 */
export type JsonRecord = Record<string, unknown>

/** 排行榜单条记录 - GET /leaderboard。 */
export interface LeaderboardEntry {
  rank: number
  user_id: number
  nickname: string
  avatar_url: string
  score: number
}

/** 登录用户在榜单里的自证信息 - GET /leaderboard 的 me 字段。 */
export interface LeaderboardMe {
  rank: number
  score: number
  in_top: boolean
}

/** 排行榜响应 - GET /leaderboard。 */
export interface LeaderboardResult {
  metric: string
  entries: LeaderboardEntry[]
  /** 仅登录用户返回；未登录 / 取不到名次时没有这个字段。 */
  me?: LeaderboardMe
}

/** 成就徽章（backend service.Badge）。 */
export interface BadgeItem {
  key: string
  name: string
  description: string
  earned: boolean
}

/** 徽章列表响应 - GET /profile/badges。 */
export interface BadgeListResult {
  badges: BadgeItem[]
}

/** 挑战列表响应 - GET /challenges。 */
export interface ChallengeListResult {
  challenges: JsonRecord[]
}

/** 挑战进度响应 - GET /challenges/:id/progress。 */
export interface ChallengeProgressResult {
  progress: {
    challenge: JsonRecord
    current: number
    target: number
    percent: number
    completed: boolean
    /** 奖励是否已到账（后端按 challenge_claims 给出的事实，非前端推算）。 */
    awarded?: boolean
    /** 本次查询刚完成发放：用于只弹一次到账提示。 */
    just_awarded?: boolean
  }
}

/** 邀请明细（后端只返回脱敏投影：昵称/绑定时间/是否激活）。 */
export interface InviteeSummary {
  nickname: string
  created_at: string
  is_active: boolean
}

/** 邀请统计响应 - GET /invite/stats。 */
export interface InviteStats {
  invited_total: number
  rewarded_count: number
  earned_points: number
  invited_users: InviteeSummary[] | null
}

/** 新手引导标记响应 - POST /users/me/onboarded。 */
export interface OnboardedResult {
  onboarded: boolean
}

/** 401 刷新排队中的等待者。 */
interface RefreshSubscriber {
  resolve: (token: string) => void
  reject: (err: Error) => void
}

/** wx.request success 回调载荷（仅取用到的字段）。 */
interface WxRequestSuccess {
  statusCode: number
  data: unknown
}

/** wx.request fail 回调载荷。 */
interface WxRequestFail {
  errMsg?: string
}

import { API_BASE_URL } from './base'

// ==================== 基础配置 ====================

// 基础配置 - 根据 api_spec.md 定义
const API_BASE: string = API_BASE_URL

// P0-4 迁移前的历史存储 key —— 现在只用于**清理**残留明文令牌，绝不再写入。
const LEGACY_STORAGE_KEY = 'mini_program_auth'

/**
 * 内存中的 Access Token（响应式，便于页面绑定）。
 *
 * P0-4 Split-Token：access token **只在内存**，刷新页面即丢失，
 * 由 `bootstrap()` 用 HttpOnly Cookie 里的 refresh token 静默换发。
 * refresh token 全程不可被 JS 读取，因此本模块不再持有它。
 */
const authToken: Ref<string> = ref('')

// ===== 单飞刷新（single-flight）相关状态 =====
let isRefreshing = false
let subscribers: RefreshSubscriber[] = [] // 并发 401 请求在刷新期间排队，刷新完成后统一重放

// ===== 启动引导（bootstrap）状态 =====
// bootstrapped: 是否已完成一次「静默换发」尝试（无论成功失败），避免每次路由守卫都打网络。
let bootstrapped = false
// 并发 bootstrap 去重（多个守卫同时触发时只发一次 /auth/refresh）。
let bootstrapInflight: Promise<boolean> | null = null

// 未授权回调（页面可注入，用于跳登录页之外的处理）
let unauthorizedHandler: (() => void) | null = null

// ==================== 令牌状态（Split-Token，无客户端持久化） ====================

/**
 * 清除 P0-4 迁移前遗留在本地存储里的明文令牌。
 *
 * 老版本把 access+refresh 双写进 wx storage / localStorage。仅仅"新代码不再写入"
 * 并不能消除风险 —— 老用户设备上的旧 refresh token 仍然躺在 localStorage 里，
 * 任何 XSS 都能直接读走。所以启动时必须**主动擦除**一次。
 */
function purgeLegacyTokenStorage(): void {
  try {
    if (typeof wx !== 'undefined' && typeof wx.removeStorageSync === 'function') {
      try {
        wx.removeStorageSync({ key: LEGACY_STORAGE_KEY, encrypt: true })
      } catch (e) {
        wx.removeStorageSync(LEGACY_STORAGE_KEY)
      }
    }
  } catch (e) {
    /* 忽略 */
  }
  try {
    if (typeof localStorage !== 'undefined') localStorage.removeItem(LEGACY_STORAGE_KEY)
  } catch (e) {
    /* 忽略 */
  }
}

/**
 * 清空登录态：内存 access token 置空 + 顺手擦掉历史残留。
 *
 * refresh token 位于 HttpOnly Cookie，JS 无法删除 —— 需要服务端在
 * `POST /auth/logout` 里下发 `Max-Age=0` 的 Set-Cookie 才能真正失效。
 */
function clearTokens(): void {
  authToken.value = ''
  purgeLegacyTokenStorage()
}

// ==================== 传输层（wx.request 优先，fetch 降级） ====================

function buildURL(url: string, params?: QueryParams): string {
  if (!params) return url
  const qs = Object.keys(params)
    .filter((k) => params[k] !== undefined && params[k] !== null)
    .map((k) => `${encodeURIComponent(k)}=${encodeURIComponent(params[k])}`)
    .join('&')
  return qs ? `${url}?${qs}` : url
}

function wxRequest<T>(
  url: string,
  method: string,
  data: unknown,
  header: HeaderMap
): Promise<Envelope<T>> {
  return new Promise<Envelope<T>>((resolve, reject) => {
    wx.request({
      url: API_BASE + url,
      method,
      data,
      header,
      // H5/web-view 形态下让请求带上 HttpOnly refresh cookie（原生小程序会忽略该字段）。
      withCredentials: true,
      success(res: WxRequestSuccess) {
        if (res.statusCode >= 200 && res.statusCode < 300) {
          resolve(res.data as Envelope<T>) // 服务端响应信封 {code, message, data}
        } else {
          const err = new Error('request failed') as HttpError
          err.response = { status: res.statusCode, data: res.data }
          reject(err)
        }
      },
      fail(err: WxRequestFail) {
        const e = new Error((err && err.errMsg) || 'network error') as HttpError
        e.response = { status: 0, data: null }
        reject(e)
      },
    })
  })
}

async function fetchRequest<T>(
  url: string,
  method: string,
  data: unknown,
  header: HeaderMap
): Promise<Envelope<T>> {
  // credentials:'include' 是 Split-Token 的命门：不带它浏览器就不会把
  // HttpOnly refresh cookie 发给跨源的 API，/auth/refresh 会永远 401。
  const init: RequestInit = { method, headers: header, credentials: 'include' }
  if (data !== undefined) {
    init.body = typeof data === 'string' ? data : JSON.stringify(data)
  }
  const resp = await fetch(API_BASE + url, init)
  // 显式标注返回类型：strictNullChecks 关闭时 `() => null` 会被推断为 any（TS7011）。
  const body: unknown = await resp.json().catch((): unknown => null)
  if (resp.ok) return body as Envelope<T>
  const err = new Error('request failed') as HttpError
  err.response = { status: resp.status, data: body }
  throw err
}

function transport<T>(options: RequestOptions): Promise<Envelope<T>> {
  const url = buildURL(options.url, options.params)
  const method = (options.method || 'GET').toUpperCase()
  const header: HeaderMap = Object.assign(
    { 'Content-Type': 'application/json' },
    options.header || {}
  )
  if (typeof wx !== 'undefined' && typeof wx.request === 'function') {
    return wxRequest<T>(url, method, options.data, header)
  }
  return fetchRequest<T>(url, method, options.data, header)
}

// ==================== 401 单飞刷新 + 请求队列 ====================

function setAuthHeader(opts: RequestOptions, token?: string): void {
  // M 端请求自带核验员令牌：这里一旦插手，非登录状态下会把它删掉（401），
  // 登录状态下会拿 C 端 token 盖掉它（身份错乱）。所以整段跳过。
  if (opts.preserveAuthorization) return
  const t = token || authToken.value
  opts.header = opts.header || {}
  if (t) opts.header['Authorization'] = `Bearer ${t}`
  else delete opts.header['Authorization']
}

function is401(error: unknown): boolean {
  const e = error as HttpError
  return !!(e && e.response && e.response.status === 401)
}

function notifySubscribers(token: string | null): void {
  const subs = subscribers
  subscribers = []
  subs.forEach((s) => {
    if (token) s.resolve(token)
    else s.reject(new Error('refresh failed'))
  })
}

/**
 * 执行一次令牌换发。
 *
 * 请求体是**空的** —— refresh token 由浏览器自动附带的 HttpOnly Cookie 提供，
 * 前端既读不到也发不出。服务端校验通过后会：
 *   1) 在响应体返回新的 access token（只进内存）；
 *   2) 通过 Set-Cookie 轮换新的 refresh token（前端无感）。
 */
async function doRefresh(): Promise<string> {
  const env = await transport<TokenPair>({
    url: '/auth/refresh',
    method: 'POST',
    data: {},
  })
  if (!env) throw new Error('refresh failed')
  if (env.code !== 0 || !env.data || !env.data.access_token) {
    // HTTP 200 但业务码非 0 = 服务端**明确**判掉了这次换发（如 2004 刷新令牌无效、
    // 40101 匿名请求）。这类失败要归到「凭据不可用」，否则前端会把它当可重试错误，
    // 保留一个已经死掉的会话，每次整页加载都白打一枪。
    const err = new Error(env.message || 'refresh failed') as HttpError
    err.response = { status: 401, data: env }
    throw err
  }
  authToken.value = env.data.access_token
  return authToken.value
}

// 同一时刻只允许一个刷新在飞；其余 401 请求排队，刷新成功后统一拿到新 token 重放。
function handleUnauthorized(opts: RequestOptions): Promise<string> {
  if (isRefreshing) {
    return new Promise<string>((resolve, reject) => {
      subscribers.push({ resolve, reject })
    })
  }
  isRefreshing = true
  return doRefresh()
    .then((token) => {
      notifySubscribers(token)
      return token
    })
    .catch((err) => {
      notifySubscribers(null)
      // 429 / 5xx / 断网**不是**「登录已失效」：HttpOnly 里的刷新令牌还在，
      // 下一次请求再试一次就能恢复。老代码一律按「过期」处理 —— 清 token + 跳登录，
      // 结果被限流误伤的用户看到的就是「随机掉线、要重新登录」。
      if (!isCredentialInvalid(err)) throw err
      // 刷新真的被判无效（401/403）：令牌已不可信，清空本地并重定向到登录页。
      clearTokens()
      redirectToLogin()
      throw err
    })
    .finally(() => {
      isRefreshing = false
    })
}

/**
 * 换发失败是不是「凭据不可用」。
 *
 * 只有 401/403 说明刷新令牌被服务端否掉；429（限流）、5xx（服务抖动）、
 * status 0（网络断）都属于**可重试**，绝不能当成登录过期把用户踢出去。
 */
export function isCredentialInvalid(error: unknown): boolean {
  const e = error as HttpError
  const status = e && e.response ? e.response.status : 0
  return status === 401 || status === 403
}

function redirectToLogin(): void {
  try {
    if (typeof wx !== 'undefined' && typeof wx.reLaunch === 'function') {
      wx.reLaunch({ url: '/pages/Login/Login' })
    }
  } catch (e) {
    /* 忽略 */
  }
  if (typeof unauthorizedHandler === 'function') unauthorizedHandler()
}

/**
 * 统一请求入口：自动带 token；遇 401 触发单飞刷新并重放原始请求。
 *
 * 泛型 `T` 是**内层业务数据**的类型，返回值始终是完整信封 `Envelope<T>`。
 * 调用方必须自行 `return res.data` 解包 —— 不要假设本函数已解包。
 */
async function request<T = unknown>(options: RequestOptions): Promise<Envelope<T>> {
  const opts: RequestOptions = {
    url: options.url,
    method: options.method || 'GET',
    data: options.data,
    params: options.params,
    header: Object.assign({}, options.header),
    // 必须显式带上：这里是**重建**选项对象，漏掉的字段会静默丢失，
    // 而丢失 preserveAuthorization 就等于 M 端请求又被 C 端令牌覆盖/删除。
    preserveAuthorization: options.preserveAuthorization,
    anonymous: options.anonymous,
  }
  if (!opts.anonymous) setAuthHeader(opts)

  try {
    return await transport<T>(opts)
  } catch (error) {
    // M 端 401 是「核验员会话过期」，不是 C 端令牌问题：
    // 走 C 端 refresh 只会再失败一次，还会误跳 C 端登录页。
    // 匿名请求同理：它没有会话可刷新，401 就是「这次访问被拒」，原样抛给调用方判语义。
    if (is401(error) && !opts._retry && !opts.preserveAuthorization && !opts.anonymous) {
      const token = await handleUnauthorized(opts)
      opts._retry = true
      setAuthHeader(opts, token)
      return await transport<T>(opts)
    }
    throw error
  }
}

// ==================== 认证相关 ====================

/**
 * WeChat 登录 - /api/v1/auth/wechat-login
 *
 * 响应体只含 access token；refresh token 由服务端写进 HttpOnly Cookie。
 */
async function wechatLogin(code: string): Promise<LoginResult> {
  const res = await request<LoginResult>({
    url: '/auth/wechat-login',
    method: 'POST',
    data: { code },
  })
  if (res.code === 0) {
    authToken.value = res.data.access_token
    // 登录本身即完成了引导：后续路由守卫不必再打一次 /auth/refresh。
    bootstrapped = true
    return res.data
  }
  throw res
}

/**
 * 主动换发 Access Token - /api/v1/auth/refresh（凭 HttpOnly Cookie）
 */
async function refreshTokens(): Promise<{ access_token: string; token: string }> {
  const token = await doRefresh()
  return { access_token: authToken.value, token }
}

/**
 * 退出登录 - 先请服务端撤销 refresh 并清 Cookie，再清空内存态。
 *
 * 关键：Cookie 是 HttpOnly 的，前端删不掉，**必须**打这一枪，
 * 否则用户"登出"后 Cookie 仍在，刷新页面就会被静默换发重新登进去。
 */
async function logout(): Promise<void> {
  try {
    await transport({
      url: '/auth/logout',
      method: 'POST',
      header: authToken.value ? { Authorization: `Bearer ${authToken.value}` } : {},
      data: {},
    })
  } catch (e) {
    /* 尽力而为，忽略失败 */
  }
  clearTokens()
  // 已确知未登录，标记引导完成，避免守卫再发一次注定 401 的换发请求。
  bootstrapped = true
}

// ==================== 业务接口 ====================

async function getUserMe(): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/users/me' })
  return res.data
}

/**
 * AI 识别：后端 handler 只接受 JSON `{ "image_base64": "<raw base64>" }`
 * （backend/internal/handler/recycling_handler.go · Recognize）。
 * 不要传 FormData 或 data URL 前缀，否则后端会按 missing image 返回 400。
 */
async function recognizeImage(payload: { image_base64: string }): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/ai/recognize', method: 'POST', data: payload })
  return res.data
}

async function uploadImage(imageFile: unknown): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: '/ai/upload-image',
    method: 'POST',
    data: { image: imageFile },
  })
  return res.data
}

/**
 * 投放下单：后端 SubmitOrder 必填 `material_type` + `est_weight_kg`，
 * `origin_lat/lng` 可选（非零时触发智能派单）。不要再传 recovery_point_id
 * 之类的旧字段——它会让前端把订单挂到一个并不存在的点位上。
 */
async function submitRecyclingOrder(payload: {
  material_type: string
  est_weight_kg: number
  origin_lat?: number
  origin_lng?: number
}): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: '/recycling-orders/submit',
    method: 'POST',
    data: payload,
  })
  return res.data
}

async function listRecyclingOrders(params: QueryParams = {}): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/recycling-orders', params })
  return res.data
}

async function verifyRecyclingOrder(orderId: number | string, data: unknown): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/m/verify-delivery', method: 'POST', data })
  return res.data
}

/**
 * 为仍待核验的自有订单换发一张新核销码。
 *
 * 后端会作废旧码：续期是「换码」不是「续命」，因为原码可能已经被截图外传。
 */
async function renewVerifyCode(orderId: number | string): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: `/recycling-orders/${orderId}/renew-code`,
    method: 'POST',
  })
  return res.data
}

async function getSourceProduct(productCode: string): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: `/source/${productCode}` })
  return res.data
}

async function generateSharePoster(productId: number | string): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: `/source/${productId}/share-poster`,
    method: 'POST',
  })
  return res.data
}

async function listExchangeItems(params: QueryParams = {}): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/exchange-items', params })
  return res.data
}

async function getExchangeItem(itemId: number | string): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: `/exchange-items/${itemId}` })
  return res.data
}

async function createExchangeOrder(data: unknown): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/exchange-orders/create', method: 'POST', data })
  return res.data
}

async function listExchangeOrders(params: QueryParams = {}): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/exchange-orders', params })
  return res.data
}

async function confirmPickup(
  orderId: number | string,
  selfPickupCode: string
): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: `/exchange-orders/${orderId}/confirm-pickup`,
    method: 'POST',
    data: { self_pickup_code: selfPickupCode },
  })
  return res.data
}

/**
 * 取消兑换订单 - POST /exchange-orders/:id/cancel
 *
 * 无请求体；后端只允许订单归属者对 PENDING 订单调用，并在同一事务里
 * 回补积分与库存。失败语义由调用方按 HTTP 状态区分：409 已核销/已取消，
 * 404 不属于当前账号或不存在。
 */
async function cancelExchangeOrder(orderId: number | string): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: `/exchange-orders/${orderId}/cancel`,
    method: 'POST',
  })
  return res.data
}

async function getCarbonAccount(): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/carbon-accounts/me' })
  return res.data
}

// F5 个人影响面板：用户级可分享/可审计影响数据（等价物锚定 + 分享首数字）。
async function getPersonalImpact(): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/carbon-accounts/me/impact' })
  return res.data
}

async function previewRecyclingOrder(data: {
  input_kg: number
  material_type: string
}): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: '/recycling-orders/preview',
    method: 'POST',
    data,
  })
  return res.data
}

async function listPointsTransactions(params: QueryParams = {}): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/points/ledger', params })
  return res.data
}

// lat/lng 可选：不传时后端按名称分页列出 ACTIVE 点位。
// 传 (0, 0) 不是「没位置」而是几内亚湾的真实坐标，会被 max_distance 过滤成空列表，
// 所以调用方没有定位时必须省略参数，而不是拿 0 占位。
async function getRecoveryPoints(
  lat?: number,
  lng?: number,
  maxDistance?: number
): Promise<JsonRecord> {
  const params: QueryParams = { page: 1, page_size: 100 }
  if (typeof lat === 'number' && typeof lng === 'number') {
    params.lat = lat
    params.lng = lng
    params.max_distance = typeof maxDistance === 'number' ? maxDistance : 5000
  }
  const res = await request<JsonRecord>({
    url: '/recovery-points',
    params,
  })
  return res.data
}

async function getRecentFeed(): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/feed/recent' })
  return res.data
}

async function submitReturnOrder(data: unknown): Promise<JsonRecord> {
  const res = await request<JsonRecord>({ url: '/return-orders', method: 'POST', data })
  return res.data
}

// ==================== P2 社交传播 + 排行榜 + 挑战 + 徽章 ====================

/**
 * 排行榜 - GET /api/v1/leaderboard?metric=points|carbon&limit=
 * 返回 { metric, entries: [{ rank, user_id, nickname, avatar_url, score }] }
 */
async function getLeaderboard(
  metric: string = 'points',
  limit: number = 50
): Promise<LeaderboardResult> {
  const res = await request<LeaderboardResult>({ url: '/leaderboard', params: { metric, limit } })
  return res.data
}

/**
 * 进行中的挑战列表 - GET /api/v1/challenges
 * 返回 { challenges: [...] }
 */
async function getChallenges(): Promise<ChallengeListResult> {
  const res = await request<ChallengeListResult>({ url: '/challenges' })
  return res.data
}

/**
 * 某挑战的当前用户进度 - GET /api/v1/challenges/:id/progress
 * 返回 { progress: { challenge, current, target, percent, completed } }
 */
async function getChallengeProgress(
  challengeId: number | string
): Promise<ChallengeProgressResult> {
  const res = await request<ChallengeProgressResult>({
    url: `/challenges/${challengeId}/progress`,
  })
  return res.data
}

/**
 * 当前用户成就徽章 - GET /api/v1/profile/badges
 * 返回 { badges: [{ key, name, description, earned }] }
 */
async function getBadges(): Promise<BadgeListResult> {
  const res = await request<BadgeListResult>({ url: '/profile/badges' })
  return res.data
}

/**
 * 绑定邀请码（建立邀请关系）- POST /api/v1/invite/bind
 * data: { invite_code }
 */
async function bindInvite(inviteCode: string): Promise<JsonRecord> {
  const res = await request<JsonRecord>({
    url: '/invite/bind',
    method: 'POST',
    data: { invite_code: inviteCode },
  })
  return res.data
}

/**
 * 我的邀请统计 - GET /api/v1/invite/stats
 * 返回 { invited_total, rewarded_count, earned_points }
 */
async function getInviteStats(): Promise<InviteStats> {
  const res = await request<InviteStats>({ url: '/invite/stats' })
  return res.data
}

/**
 * 标记新手引导完成 - POST /api/v1/users/me/onboarded（UX-1 ② 后端标记）
 * 返回 { onboarded: true }
 */
async function markOnboarded(): Promise<OnboardedResult> {
  const res = await request<OnboardedResult>({ url: '/users/me/onboarded', method: 'POST' })
  return res.data
}

/**
 * 碳减排等价物换算 — GET /carbon/equivalents?carbon_kg=
 */
export interface CarbonEquivalence {
  name: string
  unit: string
  factor: number
  value: number
  source_name: string
  source_url: string
  version: string
}

async function getCarbonEquivalents(carbonKg: number): Promise<CarbonEquivalence[]> {
  const res = await request<JsonRecord>({
    url: "/carbon/equivalents",
    params: { carbon_kg: String(carbonKg) },
  })
  return (res.data as { equivalents: CarbonEquivalence[] })?.equivalents ?? []
}

// ==================== 工具函数 ====================

/**
 * 应用启动引导（Split-Token 的"恢复会话"环节）。
 *
 * access token 只活在内存里，刷一下页面就没了；但 HttpOnly Cookie 里的
 * refresh token 还在。所以启动时静默换发一次：
 *   - 换到了 → 用户仍处于登录态，内存补上新 access token；
 *   - 401/失败 → 确实没登录，安静返回 false，**不**弹错误、**不**跳转。
 *
 * 幂等 + 并发去重：多个路由守卫同时 await 也只会打一次网络。
 *
 * @param force 忽略缓存，强制重新换发一次。
 * @returns 是否处于登录态。
 */
async function bootstrap(force = false): Promise<boolean> {
  if (!force && bootstrapped) return !!authToken.value
  if (bootstrapInflight) return bootstrapInflight

  // 顺手清掉 P0-4 之前遗留在本地存储的明文令牌。
  purgeLegacyTokenStorage()

  const inflight = doRefresh()
    .then(() => true)
    .catch(() => {
      // 未登录是正常路径，不是异常：清干净内存态即可。
      authToken.value = ''
      return false
    })
    .finally(() => {
      bootstrapped = true
      bootstrapInflight = null
    })
  bootstrapInflight = inflight
  return inflight
}

/** 当前是否已登录（同步判断，仅看内存态；调用前应先 await bootstrap()）。 */
function isLoggedIn(): boolean {
  return !!authToken.value
}

/**
 * @deprecated 改用 `bootstrap()`。保留别名以兼容历史调用点。
 */
async function init(): Promise<boolean> {
  return bootstrap()
}

function setUnauthorizedHandler(fn: (() => void) | null): void {
  unauthorizedHandler = fn
}

// 供测试重置单飞与内存态
function _resetAuthState(): void {
  isRefreshing = false
  subscribers = []
  authToken.value = ''
  bootstrapped = false
  bootstrapInflight = null
}

/**
 * 默认导出的 API 客户端。
 *
 * 注意：这里**故意**不写显式的 interface 注解，而依赖对象字面量的精确推断 ——
 * 既避免签名重复定义导致契约漂移（反模式：契约分散），又能让
 * `api.get(...)` 这类不存在的属性访问在编译期报 TS2339。
 * 需要引用该类型时用下方导出的 `ApiClient`。
 */
const api = {
  wechatLogin,
  refreshTokens,
  getUserMe,
  recognizeImage,
  uploadImage,
  submitRecyclingOrder,
  listRecyclingOrders,
  verifyRecyclingOrder,
  renewVerifyCode,
  getSourceProduct,
  generateSharePoster,
  listExchangeItems,
  getExchangeItem,
  createExchangeOrder,
  listExchangeOrders,
  confirmPickup,
  cancelExchangeOrder,
  getCarbonAccount,
  getPersonalImpact,
  listPointsTransactions,
  previewRecyclingOrder,
  getRecoveryPoints,
  getRecentFeed,
  submitReturnOrder,
  getLeaderboard,
  getChallenges,
  getChallengeProgress,
  getBadges,
  bindInvite,
  getInviteStats,
  markOnboarded,
  logout,
  getCarbonEquivalents,
  // 暴露响应式引用（仅 access token；refresh token 在 HttpOnly Cookie 中，JS 不可见）
  authToken,
  // 工具方法
  bootstrap,
  isLoggedIn,
  // 换发失败的分流口径（限流/抖动 vs 凭据失效），单测与页面共用同一份判定
  isCredentialInvalid,
  init,
  setUnauthorizedHandler,
  _resetAuthState,
  // 暴露底层请求，供业务子模块（如 api/team.ts）复用鉴权与 401 刷新
  request,
}

/** 默认导出对象的类型（业务模块如需声明依赖可引用此类型）。 */
export type ApiClient = typeof api

export default api
