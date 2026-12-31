/**
 * useTraceLogic - 溯源页面的纯业务逻辑 composable
 *
 * 提取自 Trace.vue，便于独立测试（不依赖 Vue 组件挂载）。
 * 核心职责：
 *   - 时间轴标签映射（stage → 当前语言）
 *   - 徽章等级映射（level → 当前语言名）
 *   - 审计动作映射（action → 当前语言）
 *   - 媒体 URL 校验（isValidMediaURL）
 *   - 日期格式化（formatDateTime / formatDate）
 */
import { ref } from 'vue'
import { translate, getCurrentLocale } from '@/locale/i18n'

// 溯源阶段标签：emoji 保持视觉识别，文字随当前语言。
const STAGE_EMOJI = {
  RECYCLING: '🗑️',
  PRODUCTION: '♻️',
  EXCHANGE: '🎁',
}
const STAGE_KEY_MAP = {
  RECYCLING: 'trace.stage_recycling',
  PRODUCTION: 'trace.stage_production',
  EXCHANGE: 'trace.stage_exchange',
}

// 徽章等级
const BADGE_LEVEL_MAP = {
  BRONZE: 'trace.badge_bronze',
  SILVER: 'trace.badge_silver',
  GOLD: 'trace.badge_gold',
  DIAMOND: 'trace.badge_diamond',
}

// 审计动作
const AUDIT_ACTION_MAP = {
  MARK: 'trace.audit_mark',
  REVOKE: 'trace.audit_revoke',
  UPDATE: 'trace.audit_update',
}

/**
 * isValidMediaURL：仅放行 http/https，用于视频/徽标 URL 静默降级（非法则隐藏）。
 */
export function isValidMediaURL(url) {
  if (!url || typeof url !== 'string') return false
  return /^https?:\/\//i.test(url.trim())
}

/**
 * getStageLabel：溯源阶段 → 当前语言标签
 */
export function getStageLabel(stage) {
  const key = STAGE_KEY_MAP[stage]
  if (!key) return stage
  return `${STAGE_EMOJI[stage]} ${translate(key)}`
}

/**
 * getStageDescription：生成时间轴子描述
 */
export function getStageDescription(stage) {
  if (stage.stage === 'RECYCLING') return `${stage.source_station || ''} | ${stage.material_type || ''}`
  if (stage.stage === 'PRODUCTION') return `${stage.merchant_name || ''} | ${stage.batch_code || ''}`
  return `${stage.pickup_point || ''}`
}

/**
 * getBadgeLevelName：徽章等级 → 当前语言名称
 */
export function getBadgeLevelName(level) {
  return BADGE_LEVEL_MAP[level] ? translate(BADGE_LEVEL_MAP[level]) : level
}

/**
 * auditActionLabel：审计动作 → 当前语言
 */
export function auditActionLabel(action) {
  return AUDIT_ACTION_MAP[action] ? translate(AUDIT_ACTION_MAP[action]) : action
}

/**
 * formatDateTime：完整日期时间格式化（ISO → 当前语言本地字符串）
 */
export function formatDateTime(dateString) {
  if (!dateString) return ''
  return new Date(dateString).toLocaleString(getCurrentLocale())
}

/**
 * formatDate：认证有效期展示（空 → 长期有效，无效日期 → 长期有效）
 */
export function formatDate(dateString) {
  if (!dateString) return translate('trace.valid_permanent')
  const d = new Date(dateString)
  if (isNaN(d.getTime())) return translate('trace.valid_permanent')
  return d.toLocaleDateString(getCurrentLocale())
}

/**
 * createTraceState：创建溯源状态管理（含 lastCode 缓存、loading、error）
 * 用于 Trace.vue 的 setup 阶段初始化，也可用于测试。
 */
export function createTraceState() {
  const traceLoading = ref(false)
  const traceError = ref(null)
  const lastCode = ref('')
  const showCertDetail = ref(false)

  return {
    traceLoading,
    traceError,
    lastCode,
    showCertDetail,
  }
}
