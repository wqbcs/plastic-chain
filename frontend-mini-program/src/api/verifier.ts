/**
 * verifier.ts - 核验员端 API（FE-1，C 端「核验员模式」）
 * 后端契约：backend/internal/app/app.go 的 /m 路由组（MAdminAuth）
 *   POST /m/login          手机号+密码登录，返回 { token, m_admin_id, role }
 *   POST /m/verify-delivery 扫码核验（verification_code）
 *   POST /m/reject         拒绝（verification_code + reason）
 *   POST /m/stock          登记库存（recovery_point_id + weight_kg）
 *   POST /m/report-issue   异常上报（recovery_point_id + description）
 *
 * 所有端点返回服务端信封 { code, message, data }，这里统一解包为 data。
 */
import api from '@/api'
import { getVerifierToken } from '@/utils/verifierToken'

/**
 * M 端请求的鉴权头。
 *
 * 关键背景：`api.request` 只会自动带 **C 端** 的 access token，
 * M 端 token 存在 `store/verifier.js` 里，它完全看不见。
 * 早期这里漏了这一层，真实设备上每一次核销/拒绝/库存/上报都直接 401，
 * 而用 curl 直打接口的 e2e 却是全绿 —— 一个只有端到端点击才暴露的缺陷。
 * 因此每个 `/m/*` 请求都必须显式带上核验员令牌。
 */
function mAuthHeader(): Record<string, string> {
  const token = getVerifierToken()
  return token ? { Authorization: `Bearer ${token}` } : {}
}

/** M 端登录结果（backend AuthHandler.MLogin）。 */
export interface MLoginResult {
  token: string
  m_admin_id: number
  role: string
  /** 值班点位 ID：库存登记 / 异常上报直接用它，不再让回收员手填。 */
  recovery_point_id?: number
  /** 值班点位名称，仅用于页面展示。 */
  recovery_point_name?: string
}

/** 扫码核验结果（backend RecyclingHandler.VerifyDelivery）。 */
export interface VerifyResult {
  /** 核验后的订单状态，例如 VERIFIED。 */
  status: string
  /** 本次核验发放的积分。 */
  points: number
  order_id: number
  /**
   * 本次重量是否真的加进了某个点位的库存。
   * false 只出现在「这单从头到尾没有归属点位」时：用户下单没选点，而核销人
   * 又管着好几个点（服务端不许替他猜），料收下了、积分到账了，但库存里没有
   * 这一袋。M 端必须把这句话说出来，否则「核验成功」就是在替一次静默丢账背书。
   */
  stock_counted?: boolean
  /** 这单最终归属的点位 id，0 表示仍未归属。 */
  attributed_point_id?: number
}

/** 拒绝订单结果（backend RecyclingHandler.RejectOrder）。 */
export interface RejectResult {
  /** 固定为 REJECTED。 */
  status: string
}

/** 库存登记结果（backend RecyclingHandler.RegisterStock）。 */
export interface StockResult {
  message: string
  /** 本次登记的重量（kg）。 */
  kg: number
}

/** 异常上报结果（backend RecyclingHandler.ReportIssue）。 */
export interface ReportIssueResult {
  message: string
}

/** 待核验队列里的一条订单（backend RecyclingHandler.GetPendingOrders）。 */
export interface PendingOrder {
  id: number
  material_type: string
  weight_kg: number
  pending_points: number
  status: string
  /** 核销码尾号（3 位）。完整码不下发，避免凭证挂在公共屏上。 */
  verify_code_tail: string
  /** 同一页出现同尾号时为 true —— 尾号不足以唯一识别这一单。 */
  tail_ambiguous: boolean
  verify_code_expires_at: string
  /** 码已过期：现场需要请用户去 C 端「投递记录」重新生成。 */
  expired: boolean
  /** 材质是谁认定的："AI" 带识别证据，"CLAIMED" 是用户手动选择（无自动核对）。 */
  material_source?: 'AI' | 'CLAIMED'
  created_at: string
}

/** 待核验队列分页结果。 */
export interface PendingOrderPage {
  recovery_point_id: number
  page: number
  page_size: number
  total: number
  orders: PendingOrder[]
}

/** 核验员登录（M 端，独立于 C 端用户 token） */
export async function mLogin(phone: string, password: string): Promise<MLoginResult> {
  const res = await api.request<MLoginResult>({
    url: '/m/login',
    method: 'POST',
    data: { phone, password },
  })
  return res.data
}

/**
 * 扫码核验回收订单（verification_code）。
 *
 * pointId 只在「这个账号管着多个点位、而且这单没有归属」时才有意义：那种情况下
 * 服务端拿不出一袋料落在哪个点的结论，会如实留空并让库存空转。核销人当时就站在
 * 料旁边，他知道答案，所以由 M 端把点位交上来（后端会校验它确实属于本人）。
 */
export async function verifyDelivery(code: string, pointId?: number): Promise<VerifyResult> {
  const res = await api.request<VerifyResult>({
    url: '/m/verify-delivery',
    method: 'POST',
    header: mAuthHeader(),
    preserveAuthorization: true,
    data: pointId ? { verification_code: code, point_id: pointId } : { verification_code: code },
  })
  return res.data
}

/** 拒绝订单（附原因 + 结构化理由码，FE-10） */
export async function rejectOrder(code: string, reason: string, reasonCode: string): Promise<RejectResult> {
  const res = await api.request<RejectResult>({
    url: '/m/reject',
    method: 'POST',
    header: mAuthHeader(),
    preserveAuthorization: true,
    data: { verification_code: code, reason, reason_code: reasonCode },
  })
  return res.data
}

/** 本账号值班点位的现场状态（backend VerifierPointHandler.GetMyPoint）。 */
export interface MyPointInfo {
  id: number
  name: string
  status: string
  current_stock_kg: number
  capacity_per_day_kg: number
  last_cleared_at?: string | null
  cleared_days_ago?: number | null
}

/**
 * 读自己值班点位的库存 / 容量 / 上次清运。
 *
 * 走 /m/point 而不是 C 端 GET /recovery-points：后者只返回 REAL 数据源的点位，
 * 演示点会被过滤掉，而演示环境里核验员绑的恰好是演示点 —— 页面就会永远显示
 * 「库存数据暂不可用」。这条接口按令牌里的账号查它自己绑的点。
 */
export async function getMyPoint(pointId?: number): Promise<MyPointInfo> {
  const res = await api.request<{ point: MyPointInfo }>({
    url: '/m/point',
    method: 'GET',
    header: mAuthHeader(),
    preserveAuthorization: true,
    params: pointId ? { point_id: pointId } : undefined,
  })
  return res.data.point
}

/**
 * 读本账号绑定的**全部**点位。
 *
 * 管一个点的核验员不用它（后端按绑定推断）；管多个点的核销时必须让他选，
 * 因为服务端拒绝替他猜「这袋料进了哪个点」——猜错就是把料记到别人点位上。
 */
export async function listMyPoints(): Promise<MyPointInfo[]> {
  const res = await api.request<{ points: MyPointInfo[] }>({
    url: '/m/points',
    method: 'GET',
    header: mAuthHeader(),
    preserveAuthorization: true,
  })
  return Array.isArray(res.data.points) ? res.data.points : []
}

/** 登记库存（回收点 + 重量） */
export async function registerStock(
  recoveryPointId: number,
  weightKg: number
): Promise<StockResult> {
  const res = await api.request<StockResult>({
    url: '/m/stock',
    method: 'POST',
    header: mAuthHeader(),
    preserveAuthorization: true,
    data: {
      recovery_point_id: recoveryPointId,
      weight_kg: weightKg,
    },
  })
  return res.data
}

/** 异常上报 */
export async function reportIssue(
  recoveryPointId: number,
  description: string
): Promise<ReportIssueResult> {
  const res = await api.request<ReportIssueResult>({
    url: '/m/report-issue',
    method: 'POST',
    header: mAuthHeader(),
    preserveAuthorization: true,
    data: {
      recovery_point_id: recoveryPointId,
      description,
    },
  })
  return res.data
}

/**
 * 本点位待核验队列。
 *
 * 点位身份由服务端从令牌推出，前端不传点位 ID —— 传了就变成「任意核验员
 * 可读任意点位队列」。分页默认 20 条，服务端上限 50。
 */
export async function listPendingOrders(page = 1, pageSize = 20): Promise<PendingOrderPage> {
  const res = await api.request<PendingOrderPage>({
    url: '/m/pending-orders',
    method: 'GET',
    header: mAuthHeader(),
    preserveAuthorization: true,
    params: { page, page_size: pageSize },
  })
  return res.data
}

export default {
  mLogin,
  verifyDelivery,
  rejectOrder,
  registerStock,
  reportIssue,
  listPendingOrders,
  getMyPoint,
  listMyPoints,
}
