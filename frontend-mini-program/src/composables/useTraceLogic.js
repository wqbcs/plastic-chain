/**
 * useTraceLogic - 溯源页面的纯业务逻辑 composable
 *
 * 提取自 Trace.vue，便于独立测试（不依赖 Vue 组件挂载）。
 * 核心职责：
 *   - 时间轴标签映射（stage → 中文）
 *   - 徽章等级映射（level → 中文名）
 *   - 审计动作映射（action → 中文）
 *   - 媒体 URL 校验（isValidMediaURL）
 *   - 日期格式化（formatDateTime / formatDate）
 */
import { ref } from 'vue'

// 溯源阶段中文标签映射
const STAGE_LABEL_MAP = {
  RECYCLING: '🗑️ 回收投放',
  PRODUCTION: '♻️ 再生生产',
  EXCHANGE: '🎁 兑换领取',
}

// 徽章等级中文映射
const BADGE_LEVEL_MAP = {
  BRONZE: '青铜守护者',
  SILVER: '银质环保者',
  GOLD: '黄金循环家',
}

// 审计动作中文映射
const AUDIT_ACTION_MAP = {
  MARK: '标记认证',
  REVOKE: '撤销认证',
  UPDATE: '更新认证',
}

/**
 * isValidMediaURL：仅放行 http/https，用于视频/徽标 URL 静默降级（非法则隐藏）。
 */
export function isValidMediaURL(url) {
  if (!url || typeof url !== 'string') return false
  return /^https?:\/\//i.test(url.trim())
}

/**
 * getStageLabel：溯源阶段 → 中文标签
 */
export function getStageLabel(stage) {
  return STAGE_LABEL_MAP[stage] || stage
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
 * getBadgeLevelName：徽章等级 → 中文名称
 */
export function getBadgeLevelName(level) {
  return BADGE_LEVEL_MAP[level] || level
}

/**
 * auditActionLabel：审计动作 → 中文
 */
export function auditActionLabel(action) {
  return AUDIT_ACTION_MAP[action] || action
}

/**
 * formatDateTime：完整日期时间格式化（ISO → 本地字符串）
 */
export function formatDateTime(dateString) {
  if (!dateString) return ''
  return new Date(dateString).toLocaleString('zh-CN')
}

/**
 * formatDate：认证有效期展示（空 → 长期有效，无效日期 → 长期有效）
 */
export function formatDate(dateString) {
  if (!dateString) return '长期有效'
  const d = new Date(dateString)
  if (isNaN(d.getTime())) return '长期有效'
  return d.toLocaleDateString('zh-CN')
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
