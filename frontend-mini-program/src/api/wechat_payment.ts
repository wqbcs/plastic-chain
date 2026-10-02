/**
 * 微信支付 - API（S57/S61 微信生态集成）
 * 端点：
 * - POST /api/v1/wechat/payment/orders
 * - GET /api/v1/wechat/payment/orders/:order_no
 * - POST /api/v1/wechat/payment/orders/:order_no/status
 * - GET /api/v1/wechat/carbon-points
 * - POST /api/v1/wechat/carbon-points/redeem
 */
import api from '@/api'

/** 微信支付订单状态。 */
export type PaymentStatus = 'pending' | 'paid' | 'failed' | 'refunded'

/** 微信支付订单。 */
export interface WechatPaymentOrder {
  id: number
  order_no: string
  wechat_prepay_id: string
  amount: number
  currency: string
  description: string
  open_id: string
  status: PaymentStatus
  paid_at?: string
  notify_url: string
  created_at: string
  updated_at: string
}

/** 碳积分。 */
export interface CarbonPoint {
  id: number
  user_id: number
  open_id: string
  points: number
  description: string
  status: 'pending' | 'redeemed' | 'expired'
  redeemed_at?: string
  expires_at: string
  created_at: string
}

/**
 * 创建微信支付订单 - POST /api/v1/wechat/payment/orders
 */
export async function createPaymentOrder(params: {
  tenant_id: number
  amount: number
  description: string
  open_id: string
  notify_url?: string
}): Promise<WechatPaymentOrder> {
  const res = await api.request<WechatPaymentOrder>({
    url: '/wechat/payment/orders',
    method: 'POST',
    data: params,
  })
  return res.data
}

/**
 * 获取支付订单 - GET /api/v1/wechat/payment/orders/:order_no
 */
export async function getPaymentOrder(orderNo: string): Promise<WechatPaymentOrder> {
  const res = await api.request<WechatPaymentOrder>({ url: `/wechat/payment/orders/${orderNo}` })
  return res.data
}

/**
 * 更新支付状态 - POST /api/v1/wechat/payment/orders/:order_no/status
 */
export async function updatePaymentStatus(orderNo: string, status: PaymentStatus, prepayId?: string): Promise<{ success: boolean }> {
  const res = await api.request<{ success: boolean }>({
    url: `/wechat/payment/orders/${orderNo}/status`,
    method: 'POST',
    data: { status, wechat_prepay_id: prepayId },
  })
  return res.data
}

/**
 * 获取碳积分列表 - GET /api/v1/wechat/carbon-points
 */
export async function getCarbonPoints(userID: number): Promise<CarbonPoint[]> {
  const res = await api.request<{ points: CarbonPoint[] }>({ url: `/wechat/carbon-points?user_id=${userID}` })
  return res.data.points || []
}

/**
 * 兑换碳积分 - POST /api/v1/wechat/carbon-points/redeem
 */
export async function redeemCarbonPoints(params: {
  user_id: number
  open_id: string
  points: number
  description: string
}): Promise<{ success: boolean; remaining_points: number }> {
  const res = await api.request<{ success: boolean; remaining_points: number }>({
    url: '/wechat/carbon-points/redeem',
    method: 'POST',
    data: params,
  })
  return res.data
}

/**
 * 生成微信支付签名
 */
export function generateWXPaysign(
  appId: string,
  nonceStr: string,
  packageStr: string,
  signType: string,
  timeStamp: string,
  key: string
): string {
  const str = `appId=${appId}&nonceStr=${nonceStr}&package=${packageStr}&signType=${signType}&timeStamp=${timeStamp}&key=${key}`
  // Simplified - in production, use proper HMAC-SHA256
  return str // placeholder for demo
}

/**
 * 计算积分价值（100积分 = 1元）
 */
export function calculatePointValue(points: number): number {
  return points / 100
}

/**
 * 计算兑换后可用积分
 */
export function calculateRemainingPoints(totalPoints: number, redeemPoints: number): number {
  return Math.max(0, totalPoints - redeemPoints)
}
