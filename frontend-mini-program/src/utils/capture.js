/**
 * AI 拍照页的可测纯逻辑。
 *
 * 为什么单独抽出来：AI 识别服务不可用（权重缺失 / 上游 503 / 网络抖动）时，
 * 「拍照 → 提交」是 C 端第一入口，不能让用户站在回收点前无路可走。产品上的
 * 兜底是「手动选材质」——用户自己选、核验员现场复核。这里放两段可单测的逻辑：
 * 哪几类材质允许手动选、手动模式下限怎么显示。
 */
import { materialLabel } from '@/utils/material'

/**
 * 允许手动选择的材质编码。
 *
 * 只取后端 `model.knownMaterialCodes` 里「能拿来筛点位」的确定材质；OTHER /
 * MIXED 属于「说了等于没说」，用户选它们既帮不上派单，也说不清自己拿了什么，
 * 不如不给。顺序按生活中出现频率排（瓶 → 桶 → 膜 → 盒 → 泡沫 → 管材）。
 */
export const MANUAL_MATERIAL_CODES = ['PET', 'HDPE', 'LDPE', 'PP', 'PS', 'PVC']

/** 手动材质清单 → van-action-sheet 的 actions（name 用「PET 塑料瓶」这类人话）。 */
export function manualMaterialActions(t) {
  return MANUAL_MATERIAL_CODES.map((code) => ({ code, name: materialLabel(code, t, code) }))
}

/** 手动模式下没有 AI 置信度：拿 0% 上屏等于说「AI 认为这不像塑料」，是假信息。 */
export const MANUAL_CONFIDENCE = null

/** 识别结果是否来自手动选择（无置信度即手动）。 */
export function isManualResult(result) {
  return !!result && (result.confidence === null || result.confidence === undefined)
}

/**
 * 置信度百分比文案：无置信度返回空串，页面据此显示「—」，而不是伪造 0%。
 * 非法值（NaN / 负数 / >1）同样视为缺失。
 */
export function confidencePercentOf(confidence) {
  if (confidence === null || confidence === undefined) return ''
  const n = Number(confidence)
  if (!Number.isFinite(n) || n < 0 || n > 1) return ''
  return String(Math.round(n * 100))
}

/**
 * 派单结果里被指派的那个点位（按 id 去候选快照里找）。
 *
 * 只拿一个 id 是不够的：用户要走去的是一个具体地点。后端 dispatch 只回
 * assigned_point_id，名字在 candidates 快照里；没有定位时甚至连快照都没有，
 * 这时页面必须如实退化成「点位 #N」，而不是把一个数据库主键当地址印出来。
 */
export function findAssignedPoint(candidates, assignedPointId) {
  const id = Number(assignedPointId) || 0
  if (!id || !Array.isArray(candidates)) return null
  return candidates.find((c) => Number(c && c.point_id) === id) || null
}

/**
 * 「已指派回收点」这一行的取值：名字优先，其次「点位 #N」，都没有就说「待分配」。
 * t 由调用方注入，保持纯函数可测。
 */
export function assignedPointLabelOf(candidates, assignedPointId, t) {
  const id = Number(assignedPointId) || 0
  if (!id) return t('ai_capture.pending_assignment')
  const point = findAssignedPoint(candidates, id)
  if (point && point.name) return point.name
  return t('ai_capture.point_no', { id })
}

/**
 * 被指派的点位当前有没有可登录的核验员。
 *
 * false 表示「这一单到店后没人能当场核销」。必须在下单成功的那一刻就说，
 * 而不是让用户站在门口才发现积分拿不到。候选快照缺失时返回 false（不知道
 * 不等于没问题，页面不会因此多印一句警告）。
 */
export function assignedPointHasNoVerifier(candidates, assignedPointId) {
  const point = findAssignedPoint(candidates, assignedPointId)
  return !!point && point.verifier_ready === false
}
