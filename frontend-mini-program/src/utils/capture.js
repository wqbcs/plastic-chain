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
