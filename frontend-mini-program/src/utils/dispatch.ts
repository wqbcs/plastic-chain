// R12 FE-4 智能派单：C 端纯函数工具（无 Vue / DOM 依赖，可单测）。
// 与 backend DispatchService.Recommend 返回的候选结构保持一致：
// { point_id, name, distance_m, remaining_kg, lat, lng }
//
// 类型契约：C 端 request() 返回内层 data（即 Envelope<T> 已被解包），
// 故业务函数直接返回 T；orderResponse.dispatch.candidates 形态即 RecoveryCandidate[]。
// 注意：不要在此套信封（Envelope），信封解包由 api 层完成。
//
// RecoveryCandidate 类型现统一收敛到 @/types/contract（单一事实来源），本文件仅再导出以保持兼容。

import type { RecoveryCandidate } from '@/types/contract'
export type { RecoveryCandidate }

/**
 * 取 Top-N 候选（默认 3）。空 / 非数组安全降级为 []。
 * @param list 候选数组
 * @param n 取前 n 个，非法值时回退为 3
 */
export function pickTopCandidates(list: RecoveryCandidate[] = [], n: number = 3): RecoveryCandidate[] {
  if (!Array.isArray(list)) return []
  const k = Number.isFinite(n) && n > 0 ? n : 3
  return list.slice(0, k)
}

/**
 * 距离格式化：<1000m 显示米，否则显示 km（保留 1 位）。
 * @param m 距离（米），非数值安全降级为 0
 */
export function formatDistanceMeters(m: number = 0): string {
  const v = Number(m) || 0
  if (v < 1000) return `${Math.round(v)} m`
  return `${(v / 1000).toFixed(1)} km`
}

/**
 * 剩余容量格式化（kg，保留 1 位）。
 * @param kg 剩余容量（kg），非数值安全降级为 0
 */
export function formatRemainingKg(kg: number = 0): string {
  const v = Number(kg) || 0
  return `${v.toFixed(1)} kg`
}

/**
 * 是否还有可用候选（用于 C 端「附近暂无可接收点」判断）。
 * @param list 候选数组
 */
export function hasAvailableCandidates(list: unknown[] = []): boolean {
  return Array.isArray(list) && list.length > 0
}

/** pickNearestAvailable 需要的最小点位字段（RecoveryPointWithDist 满足此结构）。 */
export interface UsablePoint {
  status: string
  current_stock_kg: number
  capacity_per_day_kg: number
  distance_m?: number | null
}

/**
 * 「最近的可用投放点」：入口提示与「去投放」预置共用同一口径。
 *
 * 口径必须与 backend DispatchService.recommendAll 对齐——只认 ACTIVE 且当日容量未满，
 * 否则会把用户指向一个到了却投不进去的点。距离缺失（null）排到最后而不是当 0 米，
 * 那会变成「就在你脚下」的假信息。返回 null 表示确实没有可用点，由调用方如实降级。
 */
export function pickNearestAvailable<T extends UsablePoint>(list: T[] = []): T | null {
  if (!Array.isArray(list)) return null
  const usable = list.filter(
    (p) => p && p.status === 'ACTIVE' && Number(p.current_stock_kg) < Number(p.capacity_per_day_kg)
  )
  if (!usable.length) return null
  const dist = (p: UsablePoint) =>
    typeof p.distance_m === 'number' && Number.isFinite(p.distance_m) ? p.distance_m : Number.POSITIVE_INFINITY
  const spare = (p: UsablePoint) => Number(p.capacity_per_day_kg) - Number(p.current_stock_kg)
  return usable.slice().sort((a, b) => {
    if (dist(a) !== dist(b)) return dist(a) - dist(b)
    return spare(b) - spare(a)
  })[0]
}
