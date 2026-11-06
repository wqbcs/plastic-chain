/**
 * 任务中心 - API
 * 端点：GET /api/v1/tasks、GET /api/v1/tasks/progress、POST /api/v1/tasks/:id/claim
 *
 * 进度与领取均来自后端真实实现（R18）：
 *   - 进度由服务端从核销/邀请事件派生，客户端不能上报进度；
 *   - 领取与积分流水同事务，重复领取返回 409。
 * metric_supported=false 的任务（如早期 share）没有权威数据源，页面必须显示
 * 「暂未开放」，不得用 0 冒充「没做」。R19 起分享已接入 task_shares 事实表：
 * 客户端在真实分享后调用 recordShare，服务端按自然日去重。
 */
import api from '@/api'

/** 任务数据（backend gamification.Task）。 */
export interface Task {
  id: number
  title: string
  description: string
  task_type: 'DAILY' | 'WEEKLY' | 'MONTHLY' | 'ONCE'
  metric: string
  target: number
  reward_points: number
  is_active: boolean
}

/** 任务列表响应。 */
export interface TaskListResult {
  tasks: Task[]
}

/** 单个任务在某周期内的真实进度（backend gamification.TaskProgress）。 */
export interface TaskProgress {
  task: Task
  current: number
  completed: boolean
  claimed: boolean
  percent: number
  metric_supported: boolean
  period_key: string
  period_end: string
}

/** 批量进度响应。 */
export interface TaskProgressResult {
  tasks: TaskProgress[]
}

/** 领取回执（backend gamification.TaskClaimResult）。 */
export interface TaskClaimResult {
  task_id: number
  period_key: string
  reward_points: number
  balance_after: number
  claimed: boolean
}

/**
 * 获取任务列表 - GET /api/v1/tasks
 */
export async function getTasks(): Promise<Task[]> {
  const res = await api.request<TaskListResult>({ url: '/tasks' })
  return res.data.tasks || []
}

/**
 * 获取每日任务
 */
export async function getDailyTasks(): Promise<Task[]> {
  const res = await api.request<TaskListResult>({ url: '/tasks/daily' })
  return res.data.tasks || []
}

/**
 * 获取每周任务
 */
export async function getWeeklyTasks(): Promise<Task[]> {
  const res = await api.request<TaskListResult>({ url: '/tasks/weekly' })
  return res.data.tasks || []
}

/**
 * 获取全部任务的当前周期进度 - GET /api/v1/tasks/progress
 *
 * 批量接口：一次请求拿到 14 个任务的进度，避免逐任务 14 次往返。
 */
export async function getTaskProgress(): Promise<TaskProgress[]> {
  const res = await api.request<TaskProgressResult>({ url: '/tasks/progress' })
  return res.data.tasks || []
}

/**
 * 领取任务奖励 - POST /api/v1/tasks/:id/claim
 *
 * 后端在一个事务内完成「校验进度 → 写领取事实 → 记积分流水」。
 * 409=已领取、412=未完成、422=该口径暂未开放。
 */
export async function claimTask(taskId: number): Promise<TaskClaimResult> {
  const res = await api.request<TaskClaimResult>({
    url: `/tasks/${taskId}/claim`,
    method: 'POST',
  })
  return res.data
}

/** 分享渠道白名单，与后端 validShareChannel 保持一致。 */
export type ShareChannel = 'wechat' | 'moments' | 'qzone' | 'link'

/** 分享上报回执。recorded=false 表示当天已记录过，不是失败。 */
export interface TaskShareResult {
  recorded: boolean
  period_key: string
  channel: ShareChannel
}

/**
 * 上报一次真实分享 - POST /api/v1/tasks/share
 *
 * 只能在分享动作真实发生（或链接真实复制）后调用；服务端按自然日去重，
 * 同一天重复上报不会增加进度。下载海报不属于分享，不得上报。
 */
export async function recordShare(channel: ShareChannel): Promise<TaskShareResult> {
  const res = await api.request<TaskShareResult>({
    url: '/tasks/share',
    method: 'POST',
    data: { channel },
  })
  return res.data
}
