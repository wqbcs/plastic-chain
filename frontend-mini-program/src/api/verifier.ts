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

/** M 端登录结果（backend AuthHandler.MLogin）。 */
export interface MLoginResult {
  token: string
  m_admin_id: number
  role: string
}

/** 扫码核验结果（backend RecyclingHandler.VerifyDelivery）。 */
export interface VerifyResult {
  /** 核验后的订单状态，例如 VERIFIED。 */
  status: string
  /** 本次核验发放的积分。 */
  points: number
  order_id: number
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

/** 核验员登录（M 端，独立于 C 端用户 token） */
export async function mLogin(phone: string, password: string): Promise<MLoginResult> {
  const res = await api.request<MLoginResult>({
    url: '/m/login',
    method: 'POST',
    data: { phone, password },
  })
  return res.data
}

/** 扫码核验回收订单（verification_code） */
export async function verifyDelivery(code: string): Promise<VerifyResult> {
  const res = await api.request<VerifyResult>({
    url: '/m/verify-delivery',
    method: 'POST',
    data: { verification_code: code },
  })
  return res.data
}

/** 拒绝订单（附原因） */
export async function rejectOrder(code: string, reason: string): Promise<RejectResult> {
  const res = await api.request<RejectResult>({
    url: '/m/reject',
    method: 'POST',
    data: { verification_code: code, reason },
  })
  return res.data
}

/** 登记库存（回收点 + 重量） */
export async function registerStock(
  recoveryPointId: number,
  weightKg: number
): Promise<StockResult> {
  const res = await api.request<StockResult>({
    url: '/m/stock',
    method: 'POST',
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
    data: {
      recovery_point_id: recoveryPointId,
      description,
    },
  })
  return res.data
}

export default {
  mLogin,
  verifyDelivery,
  rejectOrder,
  registerStock,
  reportIssue,
}
