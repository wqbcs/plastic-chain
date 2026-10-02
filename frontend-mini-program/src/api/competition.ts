/**
 * 竞赛材料导出 - API
 */
import { requestWithRetry } from '@/utils/request'
import type { Envelope } from '@/types/contract'
import type { RequestOptions } from '@/api'

type EnvelopeRetryRequest = <T = unknown>(
  options: RequestOptions,
  opts?: { retries?: number; retryDelay?: number }
) => Promise<Envelope<T>>

const requestEnvelope = requestWithRetry as unknown as EnvelopeRetryRequest

/**
 * 导出证据包 - GET /api/v1/admin/competition/evidence-package
 * 返回ZIP下载链接
 */
export async function exportEvidencePackage(): Promise<{ download_url: string; filename: string }> {
  const env = await requestEnvelope<{ download_url: string; filename: string }>({
    url: '/competition/evidence-package',
  })
  return env.data
}

/**
 * 获取竞赛统计数据
 */
export async function getCompetitionStats(): Promise<{
  total_orders: number
  total_carbon: number
  total_users: number
  total_points: number
  active_teams: number
  certificates_issued: number
}> {
  const env = await requestEnvelope({ url: '/competition/stats' })
  return env.data
}

/**
 * 获取竞赛趋势数据
 */
export async function getCompetitionTrend(period: string = '7d'): Promise<Array<{ date: string; orders: number; carbon: number; users: number }>> {
  const env = await requestEnvelope({ url: `/competition/trend?period=${period}` })
  return env.data
}

/**
 * 获取团队排行榜（竞赛用）
 */
export async function getTeamLeaderboard(limit: number = 10): Promise<Array<{
  rank: number
  team_name: string
  carbon_kg: number
  orders: number
  members: number
}>> {
  const env = await requestEnvelope({ url: `/competition/team-leaderboard?limit=${limit}` })
  return env.data
}

/**
 * 获取个人排行榜（竞赛用）
 */
export async function getPersonalLeaderboard(limit: number = 10): Promise<Array<{
  rank: number
  nickname: string
  avatar_url: string
  carbon_kg: number
  orders: number
}>> {
  const env = await requestEnvelope({ url: `/competition/personal-leaderboard?limit=${limit}` })
  return env.data
}
