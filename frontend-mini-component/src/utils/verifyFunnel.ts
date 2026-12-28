// 核验漏斗：把「提交上来的塑料有多少真的进了碳账本」算成可读的结构。
//
// 为什么要有这个而不是原来那张「运营概览」柱图：那张图把用户数(61)、商品数(9)、
// 订单数(1) 画在同一条 y 轴上，除第一根柱子外全贴着零线，图本身说明不了任何事。
// 而看这张屏的人真正要判断的是「核验这道闸门漏了多少」——
// 一条提交上来的塑料，只有 VERIFIED 才计入碳账本，其余都被挡在门外。

import { RECYCLING_STATUS_LABELS } from './orderStatus'

export interface FunnelRow {
  status: string
  label: string
  count: number
  /** 占提交总量的百分比（保留一位小数）。用于画占比条和写百分比。 */
  pct: number
  /** 这一段是否算「真的进了碳账本」，视图据此决定用品牌色还是灰/红。 */
  credited: boolean
}

export interface VerifyFunnel {
  total: number
  passRate: number
  rows: FunnelRow[]
  /** 未进入碳账本的订单数（待核验 + 超时 + 驳回）。 */
  leaked: number
}

// 展示顺序按「漏斗从上往下」：先看通过，再看还卡在手上，最后看漏掉的。
const ORDER = ['VERIFIED', 'PENDING_VERIFY', 'EXPIRED', 'REJECTED']

/**
 * @param counts 后端 recycling_orders 的状态分布；null 表示这项没取到
 * @returns null 表示「没取到」，视图要明说而不是画四个 0
 */
export function buildVerifyFunnel(counts: Record<string, number> | null | undefined): VerifyFunnel | null {
  if (!counts || typeof counts !== 'object') return null

  // 已知的四种状态一律占一行，库里没有就当 0。
  // 「待核验 0」这一行必须留着：它正是核验员每天要确认的那句话（队列清空了）。
  // 未知状态码则不进分母——把它算进来却不出现在任何一段里，占比加起来会不等于 100%，
  // 看图的人只会以为图算错了。
  const known = [...ORDER]
  const total = known.reduce((sum, s) => sum + Number(counts[s] || 0), 0)
  const verified = Number(counts.VERIFIED || 0)

  const rows: FunnelRow[] = known.map((status) => {
    const count = Number(counts[status] || 0)
    return {
      status,
      label: RECYCLING_STATUS_LABELS[status] || status,
      count,
      pct: total > 0 ? Math.round((count / total) * 1000) / 10 : 0,
      credited: status === 'VERIFIED',
    }
  })

  return {
    total,
    passRate: total > 0 ? Math.round((verified / total) * 1000) / 10 : 0,
    rows,
    leaked: total - verified,
  }
}
