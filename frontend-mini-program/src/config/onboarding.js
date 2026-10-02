/**
 * onboarding.js - 新手引导配置（UX-1 引导文案，可读配置）
 *
 * 设计依据：docs/R12-first-wave-PRD.md P0-2 (UX-1) 验收 ①
 *   - 新用户首次进入走 3 步引导，步骤文案可读配置（不硬编码在组件里）。
 *   - 前端默认文案作为兜底；后端 SysConfig（key = ONBOARDING_CONFIG_KEY）
 *     可由运营在后台覆盖（T11 后台配置能力），前端拉取后覆盖默认值。
 *
 * 三个步骤与 PRD 描述一致：AI 拍照识别 → 投递回收点 → 兑换积分好物。
 */

/** 后端 SysConfig 中存放引导文案的 key（admin 可配置覆盖） */
export const ONBOARDING_CONFIG_KEY = 'onboarding.guide'

/** 默认 3 步引导（运营未配置时使用） */
export const DEFAULT_ONBOARDING_STEPS = [
  {
    key: 'capture',
    title: 'AI 拍照识别',
    desc: '对准塑料包装拍张照，AI 自动识别材质与可回收品类，秒级出结果。',
    icon: 'photograph-o',
  },
  {
    key: 'deliver',
    title: '投递到回收点',
    desc: '前往最近的智能回收点，扫码投递完成一次回收，即时获得积分。',
    icon: 'logistics',
  },
  {
    key: 'redeem',
    title: '兑换积分好物',
    desc: '累积的积分可在积分商城兑换环保好物，让每一次回收都有回报。',
    icon: 'gift-o',
  },
]

/** 便捷别名：前端默认引导步骤（与 ONBOARDING_CONFIG_KEY 对应，可被后台覆盖） */
export const ONBOARDING_STEPS = DEFAULT_ONBOARDING_STEPS

/**
 * 将后端 SysConfig 的引导文案 JSON 规整为前端步骤数组；
 * 缺字段或解析失败时回退默认文案（保证引导永远可用）。
 * @param {*} raw 后端返回的引导文案（字符串 JSON 或数组）
 * @returns {Array<{key:string,title:string,desc:string,icon:string}>}
 */
export function normalizeOnboardingSteps(raw) {
  let arr = null
  if (typeof raw === 'string') {
    try {
      arr = JSON.parse(raw)
    } catch (e) {
      arr = null
    }
  } else if (Array.isArray(raw)) {
    arr = raw
  }
  if (!Array.isArray(arr) || arr.length === 0) return DEFAULT_ONBOARDING_STEPS.slice()
  return arr
    .map((s, i) => ({
      key: s && s.key ? String(s.key) : DEFAULT_ONBOARDING_STEPS[i]?.key || `step-${i}`,
      title: s && s.title ? String(s.title) : DEFAULT_ONBOARDING_STEPS[i]?.title || `步骤 ${i + 1}`,
      desc: s && s.desc ? String(s.desc) : DEFAULT_ONBOARDING_STEPS[i]?.desc || '',
      icon: s && s.icon ? String(s.icon) : DEFAULT_ONBOARDING_STEPS[i]?.icon || 'question-o',
    }))
    .slice(0, Math.max(DEFAULT_ONBOARDING_STEPS.length, arr.length))
}
