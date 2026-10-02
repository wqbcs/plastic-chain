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
