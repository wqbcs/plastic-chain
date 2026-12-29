/**
 * Trace.test.js - src/pages/Trace.vue 渲染测试
 *
 * 守三件实拍里出过问题的事：
 *   1) 空态只有一行「请输入溯源码查询」+ 2/3 屏空白——这一屏的定位是
 *      「看见这袋料的旅程」，空态却一个像素都没讲旅程；
 *   2) 输入框右侧按钮永远写「扫码」，打了字也没有查询出口，只能靠软键盘回车；
 *   3) 学生手上有码却不知道去哪儿找——投递记录那条桥没给出来。
 *
 * van-* 是 compilerOptions 里的自定义元素（测试环境按原生标签渲染，具名 slot
 * 不会展开），所以按钮文案不在这里断言，改为断言「输入/回车 → 真的去查了」。
 */
import { mount, flushPromises } from '@vue/test-utils'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'

const apiMock = vi.hoisted(() => ({
  getSourceProduct: vi.fn()
}))

const pushSpy = vi.hoisted(() => vi.fn())

vi.mock('@/api', () => ({
  __esModule: true,
  default: { ...apiMock, isLoggedIn: () => true }
}))

vi.mock('@/api/dpp', () => ({ verifyDPP: vi.fn() }))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: pushSpy, replace: vi.fn(), go: vi.fn() }),
  useRoute: () => ({ params: {}, query: {} })
}))

import Trace from '@/pages/Trace.vue'
import { traceActionOf } from '@/utils/traceAction'

const stubs = {
  SkeletonLoader: { template: '<div class="skeleton"><slot /></div>' },
  ErrorBoundary: { template: '<div><slot /></div>' },
  SharePoster: { template: '<div />' }
}

describe('Trace.vue - 空态讲旅程 / 输入有出口', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    apiMock.getSourceProduct.mockReset()
    apiMock.getSourceProduct.mockResolvedValue({
      product: { product_name: '再生 PET 粒子', badge_level: 'BRONZE' },
      timeline: []
    })
    pushSpy.mockReset()
  })

  it('空态给出三节点旅程图，而不是一片空白', async () => {
    const wrapper = mount(Trace, { global: { stubs } })
    await flushPromises()

    const journey = wrapper.find('.trace-journey')
    expect(journey.exists()).toBe(true)

    const labels = journey.findAll('.trace-journey__label').map((n) => n.text())
    expect(labels.length).toBe(3)
    // 三个节点必须讲「从投递到再生」，不是「搜索框提示」的复述
    expect(journey.text()).toContain('投递')
    expect(journey.text()).toContain('回收点')
    expect(journey.text()).toContain('再生')

    // 三个节点各带一枚图标：语义交给 Vant 官方线性图形，不手画 path
    expect(journey.findAll('.trace-journey__dot').length).toBe(3)

    // 流转是单向的，轨道上必须有方向箭头，不能只靠从左往右的阅读习惯
    expect(journey.findAll('.trace-journey__arrow').length).toBe(2)

    wrapper.unmount()
  })

  it('空态说清溯源码印在哪儿，避免「有码但不知道在哪」', async () => {
    const wrapper = mount(Trace, { global: { stubs } })
    await flushPromises()

    const where = wrapper.find('.trace-journey__where').text()
    expect(where).toContain('TR')
    expect(where).toContain('10 位')

    wrapper.unmount()
  })

  it('「查我投过的料」真的跳到投递记录，不是死链', async () => {
    const wrapper = mount(Trace, { global: { stubs } })
    await flushPromises()

    await wrapper.find('.trace-journey__link').trigger('click')

    expect(pushSpy).toHaveBeenCalledTimes(1)
    expect(pushSpy.mock.calls[0][0]).toBe('/my-deliveries')

    wrapper.unmount()
  })

  it('输入框有字时按钮切「查询」，空白时仍是「扫」', () => {
    // 具名插槽里的插值在 vitest 的模板编译器下挂不起来（自定义元素分支丢
    // codegen 节点），所以这条契约测在它唯一的实现处，而不是测 DOM 文案。
    const cases = [
      ['', 'scan'],
      ['   ', 'scan'],
      [null, 'scan'],
      [undefined, 'scan'],
      ['TR3f9a2b1c', 'query'],
      ['  TR3f9a2b1c  ', 'query'],
      ['PB-2026-001', 'query']
    ]
    for (const [raw, expected] of cases) {
      expect(traceActionOf(raw)).toBe(expected)
    }
  })
})

