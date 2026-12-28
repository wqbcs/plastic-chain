/**
 * Challenges.test.js - src/pages/Challenges.vue 渲染测试
 *
 * 守几件在实拍里真的出过问题的事：
 *   1) 推荐卡显示「0 / 0」——进度占位的 target(0) 覆盖了挑战自己的目标；
 *   2) 同一挑战出现两遍——推荐卡 + 列表各渲染一次；
 *   3) 进页面全是 0/x——必须手点「查看我的进度」才拉数据；
 *   4) 进度行是裸数字「90 / 500」，看不出 500 是积分还是次数；
 *   5) 奖励行渲染成「积分 · 100 积分」——同一个词连着说两遍；
 *   6) 按钮看着像行动入口，点下去只是重拉已预拉的进度（假按钮）。
 *
 * 组件依赖 api / getCenter / router / i18n，这里全部用最小 stub 包住，
 * 只验证「渲染出来的东西对不对」，不验证网络层。
 */
import { mount, flushPromises } from '@vue/test-utils'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { getCenter } from '@/api/gamification'

const apiMock = vi.hoisted(() => ({
  getChallenges: vi.fn(),
  getChallengeProgress: vi.fn()
}))

// 按钮点了要真跳转：spy 提到模块作用域，才能断言「跳去哪儿」，
// 否则每次 useRouter() 都返回新对象，点了什么也验不出来。
const pushSpy = vi.hoisted(() => vi.fn())

vi.mock('@/api', () => ({ default: apiMock }))
vi.mock('@/api/gamification', () => ({
  getCenter: vi.fn().mockResolvedValue({
    user_id: 1,
    level: 'L1',
    badge_level: 'BRONZE',
    level_progress_kg: 4.6,
    next_level_kg: 10,
    streak_days: 1,
    today_doubled: false,
    badges: [],
    milestones: []
  })
}))
vi.mock('vue-router', () => ({ useRouter: () => ({ back: vi.fn(), push: pushSpy }) }))

import Challenges from '@/pages/Challenges.vue'

const CHALLENGES = {
  challenges: [
    {
      id: 1,
      title: '首月碳减排挑战',
      description: '挑战期间累计碳减排达到 50kg，即可获得 200 积分奖励。',
      metric: 'carbon',
      target: 50,
      reward_points: 200
    },
    {
      id: 2,
      title: '积分冲刺挑战',
      description: '挑战期间累计获得 500 积分，即可获得 100 积分奖励。',
      metric: 'points',
      target: 500,
      reward_points: 100
    }
  ]
}

const PROGRESS = {
  1: { progress: { current: 4.6, target: 50, percent: 9, completed: false } },
  2: { progress: { current: 80, target: 500, percent: 16, completed: false } }
}

/** 游戏化中心：推荐卡依赖它。必须在 beforeEach 里重设实现 ——
 * tests/setup.js 的 afterEach 是 vi.resetAllMocks()，模块级 mockResolvedValue 会被清掉，
 * 第二个测试起 getCenter() 返回 undefined，组件里 `getCenter().catch(...)` 直接抛。 */
const CENTER = {
  user_id: 1,
  level: 'L1',
  badge_level: 'BRONZE',
  level_progress_kg: 4.6,
  next_level_kg: 10,
  streak_days: 1,
  today_doubled: false,
  badges: [],
  milestones: []
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  getCenter.mockResolvedValue(CENTER)
  apiMock.getChallenges.mockResolvedValue(CHALLENGES)
  apiMock.getChallengeProgress.mockImplementation((id) =>
    Promise.resolve(PROGRESS[id] || { progress: { current: 0, target: 0, percent: 0, completed: false } })
  )
})

describe('Challenges.vue - 推荐卡与列表', () => {
  it('推荐卡的进度目标不是 0（占位 target 不能覆盖挑战自身目标）', async () => {
    const wrapper = mount(Challenges, { global: { stubs: { SkeletonLoader: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const recCard = wrapper.find('.recommend-card')
    expect(recCard.exists()).toBe(true)
    const text = recCard.text()
    // 「0 / 0」是这次要修的 bug：目标必须是挑战自己的 50 或 500
    expect(text).not.toMatch(/\/\s*0(\D|$)/)
    expect(text).toMatch(/\/\s*(50|500)/)
    wrapper.unmount()
  })

  it('同一挑战不会在推荐卡和列表里各出现一次', async () => {
    const wrapper = mount(Challenges, { global: { stubs: { SkeletonLoader: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const titles = wrapper.findAll('.challenge-title').map((n) => n.text())
    // 两条挑战 + 一张推荐卡 = 恰好 2 个标题，且互不相同
    expect(titles.length).toBe(2)
    expect(new Set(titles).size).toBe(titles.length)
    wrapper.unmount()
  })

  it('进页面自动拉进度，不需要用户先点按钮', async () => {
    const wrapper = mount(Challenges, { global: { stubs: { SkeletonLoader: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    // 两条挑战都应被预拉，且展示的是真实进度（4.6 / 50），不是占位 0
    expect(apiMock.getChallengeProgress).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('4.6')
    wrapper.unmount()
  })

  it('进度行带单位，不再是裸数字', async () => {
    const wrapper = mount(Challenges, { global: { stubs: { SkeletonLoader: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const text = wrapper.text()
    // carbon 挑战按 kg CO₂e、points 挑战按积分，两个口径都要带出来
    expect(text).toMatch(/4\.6 \/ 50 kg CO₂e/)
    expect(text).toMatch(/80 \/ 500 积分/)
    wrapper.unmount()
  })

  it('奖励行不重复说同一个词（不是「积分 · 100 积分」）', async () => {
    const wrapper = mount(Challenges, { global: { stubs: { SkeletonLoader: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const text = wrapper.text()
    expect(text).toContain('奖励 100 积分')
    expect(text).toContain('奖励 200 积分')
    expect(text).not.toMatch(/积分 · \d+ 积分/)
    wrapper.unmount()
  })

  it('两张卡的按钮真的导航到回收入口，而不是重置进度', async () => {
    const wrapper = mount(Challenges, { global: { stubs: { SkeletonLoader: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const callsBefore = apiMock.getChallengeProgress.mock.calls.length
    // 测试环境没注册 Vant，van-button 按未知标签渲染、@click 落在 DOM 元素上，
    // 所以按标签名取（而不是 .challenge-action button）。
    const buttons = wrapper.findAll('van-button')
    // 推荐卡 + 列表卡各一个，文案统一
    expect(buttons.length).toBe(2)
    expect(buttons[0].text()).toBe(buttons[1].text())

    await buttons[0].trigger('click')
    await buttons[1].trigger('click')

    expect(pushSpy).toHaveBeenCalledTimes(2)
    expect(pushSpy).toHaveBeenNthCalledWith(1, '/ai')
    expect(pushSpy).toHaveBeenNthCalledWith(2, '/ai')
    // 点按钮不应再有「重拉进度」这种看不见效果的动作
    expect(apiMock.getChallengeProgress.mock.calls.length).toBe(callsBefore)
    wrapper.unmount()
  })
})
