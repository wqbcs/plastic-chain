/**
 * 任务中心 - API
 * 端点：GET /api/v1/tasks
 *
 * 注意：任务进度/领取接口在后端尚未落库（GET/POST progress、POST claim 均返回
 * 501 CodeNotImplemented）。在 user_task_progress 表与发奖事务落地前，前端不提供
 * 进度与领取入口，避免把"未实现"渲染成"0 进度/已领取"。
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
