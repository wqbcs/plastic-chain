/**
 * TaskCenter.test.js - 任务中心「真实进度 / 禁止伪造」回归用例
 *
 * 背景：页面曾经用 Math.random() 生成进度，后端进度接口返回 501。本轮后端
 * 已落地真实派生进度（GET /tasks/progress）与同事务领取（POST /tasks/:id/claim）。
 * 本用例守三条底线：
 *   1. 有权威口径的任务渲染服务端 current/target，不自己算、不编造；
 *   2. metric_supported=false 的任务只显示「暂未开放」，不渲染 0% 进度条；
 *   3. 领取只在 completed && !claimed 时出现，成功后同步为已领取。
 */
import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia } from 'pinia'

vi.mock('vue-router', () => ({
  useRouter: () => ({ back: vi.fn() })
}))

vi.mock('@/api/task', () => ({
  getTasks: vi.fn(),
  getDailyTasks: vi.fn(),
  getWeeklyTasks: vi.fn(),
  getTaskProgress: vi.fn(),
  claimTask: vi.fn(),
}))

import * as taskApi from '@/api/task'
import TaskCenter from '@/pages/TaskCenter/TaskCenter.vue'

const dailyTask = {
  id: 1,
  title: '每日一次回收',
  description: '完成 1 次塑料投递',
  task_type: 'DAILY',
  metric: 'orders',
  target: 1,
  reward_points: 10,
  is_active: true,
}

const weeklyTask = {
  id: 2,
  title: '本周回收 3 次',
  description: '累计完成 3 次投递',
  task_type: 'WEEKLY',
  metric: 'orders',
  target: 3,
  reward_points: 50,
  is_active: true,
}

const shareTask = {
  id: 5,
  title: '分享给好友',
  description: '分享你的减碳成果给好友',
  task_type: 'DAILY',
  metric: 'share',
  target: 1,
  reward_points: 20,
  is_active: true,
}

function progressOf(task, overrides = {}) {
  return {
    task,
    current: 0,
    completed: false,
    claimed: false,
    percent: 0,
    metric_supported: true,
    period_key: '2026-11-06',
    period_end: '2026-11-06',
    ...overrides,
  }
}

function mockProgress(items) {
  taskApi.getTaskProgress.mockResolvedValue(items)
}

async function render() {
  // 页面通过 useI18nStore() 取文案，需要 active Pinia；默认语言 zh-CN，断言保持中文。
  const wrapper = mount(TaskCenter, { global: { plugins: [createPinia()] } })
  await flushPromises()
  return wrapper
}

describe('TaskCenter · 真实进度', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('渲染服务端下发的 current/target，不出现伪造进度', async () => {
    mockProgress([
      progressOf(dailyTask, { current: 1, completed: true, percent: 100 }),
      progressOf(weeklyTask, { current: 1, percent: 33.3 }),
    ])
    const wrapper = await render()

    expect(wrapper.text()).toContain('每日一次回收')
    expect(wrapper.text()).toContain('本周回收 3 次')
    expect(wrapper.text()).toContain('1 / 1')
    expect(wrapper.text()).toContain('1 / 3')
    expect(wrapper.findAll('.task-row__progress')).toHaveLength(2)
  })

  it('超额完成时进度封顶、超额量单独标出，不写「2 / 1」', async () => {
    mockProgress([
      progressOf(dailyTask, { current: 2, completed: true, percent: 100 }),
      progressOf(weeklyTask, { current: 3.1, completed: true, percent: 100 }),
    ])
    const wrapper = await render()

    const text = wrapper.text()
    // 进度条封顶 100%，文字也不能出现「2 / 1」这种自相矛盾的写法。
    expect(text).not.toContain('2 / 1')
    expect(text).toContain('1 / 1')
    expect(text).toContain('超额 +1')

    expect(text).toContain('3 / 3')
    expect(text).toContain('超额 +0.1')
  })

  it('无权威口径的任务（share）只显示暂未开放，不渲染 0%', async () => {
    mockProgress([
      progressOf(dailyTask, { current: 1, completed: true, percent: 100 }),
      progressOf(shareTask, { metric_supported: false }),
    ])
    const wrapper = await render()

    expect(wrapper.text()).toContain('进度统计暂未开放')
    // 只有 daily 有进度块；share 不得出现进度条/百分比文本。
    expect(wrapper.findAll('.task-row__progress')).toHaveLength(1)
    expect(wrapper.findAll('.task-row__progress-text')).toHaveLength(1)
  })

  it('已完成且未领取才展示领取按钮，领取成功后同步状态', async () => {
    mockProgress([progressOf(dailyTask, { current: 1, completed: true, percent: 100 })])
    taskApi.claimTask.mockResolvedValue({
      task_id: 1,
      period_key: '2026-11-06',
      reward_points: 10,
      balance_after: 110,
      claimed: true,
    })

    const wrapper = await render()
    const claimBtn = wrapper.find('.task-row__action van-button')
    expect(claimBtn.exists()).toBe(true)

    await claimBtn.trigger('click')
    await flushPromises()

    expect(taskApi.claimTask).toHaveBeenCalledWith(1)
    expect(wrapper.text()).toContain('已领取')
    expect(wrapper.text()).toContain('当前余额 110')
  })

  it('未完成的任务不展示领取按钮', async () => {
    mockProgress([progressOf(weeklyTask, { current: 1, percent: 33.3 })])
    const wrapper = await render()

    expect(wrapper.find('.task-row__action van-button').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('已领取')
  })

  it('接口失败时展示可读错误，并可重试成功', async () => {
    taskApi.getTaskProgress.mockRejectedValueOnce(new Error('network down'))

    const wrapper = await render()
    expect(wrapper.find('.task-error').exists()).toBe(true)
    expect(wrapper.text()).toContain('任务加载失败')

    mockProgress([progressOf(dailyTask, { current: 1, completed: true, percent: 100 })])
    await wrapper.find('.task-error van-button').trigger('click')
    await flushPromises()

    expect(wrapper.find('.task-error').exists()).toBe(false)
    expect(wrapper.text()).toContain('每日一次回收')
  })
})
