/**
 * 任务中心 - API（S44 游戏化激励系统升级）
 * 端点：GET /api/v1/tasks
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

/** 任务进度（backend gamification.TaskProgress）。 */
export interface TaskProgress {
  task: Task
  current: number
  completed: boolean
  claimed: boolean
  percent: number
  period_end: string
}

/** 任务列表响应。 */
export interface TaskListResult {
  tasks: Task[]
}

/** 任务进度响应。 */
export interface TaskProgressResult {
  progress: TaskProgress
}

/**
 * 获取任务列表 - GET /api/v1/tasks
 */
export async function getTasks(): Promise<Task[]> {
  const res = await api.request<TaskListResult>({ url: '/tasks' })
  return res.data.tasks || []
}

/**
 * 获取单个任务进度 - GET /api/v1/tasks/:id/progress
 */
export async function getTaskProgress(taskId: number | string): Promise<TaskProgress> {
  const res = await api.request<TaskProgressResult>({ url: `/tasks/${taskId}/progress` })
  return res.data.progress
}

/**
 * 更新任务进度 - POST /api/v1/tasks/:id/progress
 */
export async function updateTaskProgress(taskId: number | string, increment: number): Promise<TaskProgress> {
  const res = await api.request<TaskProgressResult>({
    url: `/tasks/${taskId}/progress`,
    method: 'POST',
    data: { increment }
  })
  return res.data.progress
}

/**
 * 领取任务奖励 - POST /api/v1/tasks/:id/claim
 */
export async function claimTaskReward(taskId: number | string): Promise<{ success: boolean; points: number }> {
  const res = await api.request<{ success: boolean; points: number }>({
    url: `/tasks/${taskId}/claim`,
    method: 'POST'
  })
  return res.data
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
