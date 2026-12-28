import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { useI18nStore } from '@/locale/i18n'

// 分享落地页是「任何拿到链接的人都能读」的一页，测试要守住三件事：
//   1. 令牌从路径取、请求打到 /share/carbon/<token>（不带 Authorization 也能通）；
//   2. 404/401 是「链接失效」，不是「网络错误」，不能给用户一个重试按钮；
//   3. 页面只呈现碳数字与范围声明，不能泄漏昵称/手机号这类身份信息。
const getSharedCarbon = vi.fn()
vi.mock('@/api/carbon', () => ({
  getSharedCarbon: (...args) => getSharedCarbon(...args),
}))

const route = { params: { token: '' }, path: '/share/carbon/x' }
const push = vi.fn()
const back = vi.fn()
vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push, back, options: { history: { state: {} } } }),
}))

vi.mock('@/utils/errorBoundary', () => ({ captureError: vi.fn() }))

// 组件库与壳组件在 jsdom 下按桩件渲染，避免为一张只读页拉起整套 vant
const stubs = {
  'van-nav-bar': { template: '<div class="nav-stub" />' },
  'van-icon': { template: '<i />' },
  // 桩件必须把 click 冒泡给父组件，否则「点 CTA 去哪」这类路由断言测不出来
  'van-button': { template: '<button class="btn-stub" @click="$emit(\'click\')"><slot /></button>' },
}

async function mountPage(token) {
  route.params.token = token
  const Page = (await import('@/pages/SharedCarbon.vue')).default
  const wrapper = mount(Page, {
    global: {
      stubs: {
        ...stubs,
        SkeletonLoader: { template: '<div><slot /></div>' },
        ErrorBoundary: { template: '<div><slot /></div>' },
      },
    },
  })
  await flushPromises()
  return wrapper
}

describe('SharedCarbon 分享落地页', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    // 断言中文文案；jsdom 默认探测 en-US，这里钉死 zh-CN
    useI18nStore().setLocale('zh-CN')
    getSharedCarbon.mockReset()
    push.mockReset()
    back.mockReset()
    route.params.token = ''
  })

  it('把路径里的令牌原样交给 /share/carbon/<token>', async () => {
    getSharedCarbon.mockResolvedValue({
      carbon_kg: 3.4,
      scope: 'carbon:read',
      expires_at: '2026-12-30T10:00:00Z',
      share_path: '/share/carbon/abc123',
    })
    const wrapper = await mountPage('abc123')
    expect(getSharedCarbon).toHaveBeenCalledWith('abc123')
    expect(wrapper.text()).toContain('3.4')
  })

  it('只暴露碳数字与范围声明，不出现昵称与手机号', async () => {
    getSharedCarbon.mockResolvedValue({
      carbon_kg: 12.5,
      scope: 'carbon:read',
      expires_at: '2026-12-30T10:00:00Z',
      share_path: '/share/carbon/abc123',
      nickname: '张三',
      phone: '13900000001',
    })
    const wrapper = await mountPage('abc123')
    const text = wrapper.text()
    expect(text).toContain('12.5')
    expect(text).not.toContain('张三')
    expect(text).not.toContain('13900000001')
  })

  it('404 判为链接失效，而不是网络错误', async () => {
    getSharedCarbon.mockRejectedValue({ status: 404 })
    const wrapper = await mountPage('gone')
    const text = wrapper.text()
    expect(text).toMatch(/失效|no longer valid|無効|유효하지/)
    // 失效页不该出现「重试」这种把用户引向死路的按钮
    expect(text).not.toMatch(/重试|retry|再試行|다시 시도/)
  })

  it('401 同样判为失效（令牌被撤回）', async () => {
    getSharedCarbon.mockRejectedValue({ status: 401 })
    const wrapper = await mountPage('revoked')
    expect(wrapper.text()).toMatch(/失效|no longer valid|無効|유효하지/)
    expect(getSharedCarbon).toHaveBeenCalledTimes(1)
  })

  it('空令牌不发请求，直接判失效', async () => {
    const wrapper = await mountPage('')
    expect(getSharedCarbon).not.toHaveBeenCalled()
    expect(wrapper.text()).toMatch(/失效|no longer valid|無効|유효하지/)
  })

  it('有效期到期时间上屏（分钟精度）', async () => {
    getSharedCarbon.mockResolvedValue({
      carbon_kg: 1.2,
      scope: 'carbon:read',
      expires_at: '2026-12-30T10:05:00',
      share_path: '/share/carbon/abc',
    })
    const wrapper = await mountPage('abc')
    expect(wrapper.text()).toContain('2026-12-30')
  })

  // 转化落点：看分享的人不是老用户，CTA 必须直奔「附近回收点」而不是回首页再找入口
  it('有效链接的 CTA 直达 /map-nearby', async () => {
    getSharedCarbon.mockResolvedValue({
      carbon_kg: 3.4,
      scope: 'carbon:read',
      expires_at: '2026-12-30T10:00:00Z',
      share_path: '/share/carbon/abc',
    })
    const wrapper = await mountPage('abc')
    await wrapper.find('.sc-cta').trigger('click')
    expect(push).toHaveBeenCalledWith('/map-nearby')
  })

  it('失效页的 CTA 指向自己的碳账本 /my-impact', async () => {
    getSharedCarbon.mockRejectedValue({ status: 404 })
    const wrapper = await mountPage('gone')
    await wrapper.find('.sc-cta').trigger('click')
    expect(push).toHaveBeenCalledWith('/my-impact')
  })
})
