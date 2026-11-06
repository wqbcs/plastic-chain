/**
 * TaskCenter.test.js - 任务中心「去伪造」回归用例
 *
 * 背景：此前页面用 Math.random() 生成任务进度，并在后端领取接口空实现时展示
 * "已完成/可领取"。本用例守两条底线：
 *   1. 没有真实进度数据时，页面不得出现任何百分比/进度条；
 *   2. 规则信息（标题、目标、奖励）必须来自接口，加载失败要可读提示并支持重试。
 */
import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

vi.mock('vue-router', () => ({
  useRouter: () => ({ back: vi.fn() })
}))

vi.mock('@/api/task', () => ({
  getTasks: vi.fn(),
  getDailyTasks: vi.fn(),
  getWeeklyTasks: vi.fn(),
}))

import * as taskApi from '@/api/task'
import TaskCenter from '@/pages/TaskCenter/TaskCenter.vue'

const daily = [
  {
    id: 1,
    title: '每日一次回收',
    description: '完成 1 次塑料投递',
    task_type: 'DAILY',
    metric: 'orders',
    target: 1,
    reward_points: 10,
    is_active: true,
  },
]

const weekly = [
  {
    id: 2,
    title: '本周回收 3 次',
    description: '累计完成 3 次投递',
    task_type: 'WEEKLY',
    metric: 'orders',
    target: 3,
    reward_points: 50,
    is_active: true,
  },
]

function mockTasks(dailyTasks = daily, weeklyTasks = weekly, allTasks = [...daily, ...weekly]) {
  taskApi.getDailyTasks.mockResolvedValue(dailyTasks)
  taskApi.getWeeklyTasks.mockResolvedValue(weeklyTasks)
  taskApi.getTasks.mockResolvedValue(allTasks)
}

async function render() {
  const wrapper = mount(TaskCenter)
  await flushPromises()
  return wrapper
}

describe('TaskCenter · 禁止伪造进度', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockTasks()
  })

  it('渲染真实任务规则，且不出现伪造百分比/进度条', async () => {
    const wrapper = await render()

    expect(wrapper.text()).toContain('每日一次回收')
    expect(wrapper.text()).toContain('目标：1 次回收')
    expect(wrapper.text()).toContain('10 积分')
    expect(wrapper.text()).toContain('本周回收 3 次')
    expect(wrapper.text()).toContain('进度统计暂未开放')

    // 旧实现会渲染 "已完成 x%" / .task-progress，必须彻底消失
    expect(wrapper.text()).not.toMatch(/\d+%/)
    expect(wrapper.find('.task-progress').exists()).toBe(false)
  })

  it('接口失败时展示可读错误，并可重试成功', async () => {
    taskApi.getDailyTasks.mockRejectedValueOnce(new Error('network down'))
    taskApi.getWeeklyTasks.mockRejectedValueOnce(new Error('network down'))
    taskApi.getTasks.mockRejectedValueOnce(new Error('network down'))

    const wrapper = await render()
    expect(wrapper.find('.task-error').exists()).toBe(true)
    expect(wrapper.text()).toContain('任务加载失败')

    // 重试后恢复正常
    taskApi.getDailyTasks.mockResolvedValueOnce(daily)
    taskApi.getWeeklyTasks.mockResolvedValueOnce(weekly)
    taskApi.getTasks.mockResolvedValueOnce([...daily, ...weekly])
    await wrapper.find('.task-error van-button').trigger('click')
    await flushPromises()

    expect(wrapper.find('.task-error').exists()).toBe(false)
    expect(wrapper.text()).toContain('每日一次回收')
  })
})
