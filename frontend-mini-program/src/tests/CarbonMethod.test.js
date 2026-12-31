/**
 * CarbonMethod.test.js - CO-5 碳核算口径页
 *
 * 这些用例守的不是「页面能渲染」，而是这一页的可信度底线：
 *   1. 因子数字、来源、边界、不确定度必须来自后端，页面不得自己编；
 *   2. 后端没给 factor 的材质不渲染（0 值不能当成真实来源展示）；
 *   3. source_url 只放行 http(s)，运营填错不能变成可点脚本；
 *   4. 接口挂掉显示错误态并可重试，不是空白页；
 *   5. 请求走免密钥消费者组 /open/carbon/methodology（口径不能锁在 API Key 后）。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CarbonMethod from '@/pages/CarbonMethod.vue'
import { useI18nStore } from '@/locale/i18n'
import { requestWithRetry } from '@/utils/request'

vi.mock('@/utils/request', () => ({ requestWithRetry: vi.fn() }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ params: {}, query: {} }),
  useRouter: vi.fn(() => ({ push: vi.fn(), back: vi.fn(), options: { history: { state: {} } } })),
}))

const envelope = (data) => ({ code: 0, message: 'ok', data })

function mountPage() {
  return mount(CarbonMethod, { global: { stubs: { 'van-icon': true } } })
}

beforeEach(() => {
  vi.clearAllMocks()
  setActivePinia(createPinia())
  // 断言中文文案；jsdom 默认探测 en-US，这里钉死 zh-CN
  useI18nStore().setLocale('zh-CN')
})

describe('CarbonMethod - 披露内容', () => {
  it('✓ 按后端返回值渲染方法名、免责声明与逐条溯源', async () => {
    requestWithRetry.mockResolvedValue(
      envelope({
        methodology: '简化排放因子法',
        disclaimer: '本平台采用简化排放因子法，非完整生命周期评价（LCA）',
        coefficients: [
          {
            material_type: 'PET',
            recycle_reduction_factor: 2.5234,
            factor_unit: 'kgCO₂e/kg',
            source_name: 'IPCC 2006 指南',
            standard_version: 'v2025',
            source_url: 'https://www.ipcc.ch/report/2006-ipcc-guidelines/',
            boundary: '从回收到再生切片，不含上游树脂合成',
            uncertainty_note: '±15%',
            effective_from: '2025-01-01',
            effective_to: null,
          },
          {
            material_type: 'HDPE',
            recycle_reduction_factor: 1.8,
            source_name: '平台自建',
          },
        ],
      })
    )

    const wrapper = mountPage()
    await flushPromises()

    // 端点：免密钥消费者组，不是带 API Key 的 /carbon/methodology
    expect(requestWithRetry).toHaveBeenCalledTimes(1)
    expect(requestWithRetry.mock.calls[0][0].url).toBe('/open/carbon/methodology')

    const html = wrapper.html()
    expect(html).toContain('简化排放因子法')
    expect(html).toContain('非完整生命周期评价')
    // 材质名走本地化词表，而不是裸码
    expect(html).toContain('PET 塑料瓶')
    expect(html).toContain('HDPE 塑料桶')
    // 因子两位小数（四位小数在移动端挤成一坨）
    expect(html).toContain('2.52')
    // 溯源四要素都在
    expect(html).toContain('IPCC 2006 指南 · v2025')
    expect(html).toContain('从回收到再生切片，不含上游树脂合成')
    expect(html).toContain('±15%')
    expect(html).toContain('自 2025-01-01 起')
    // 外链可点且带 noopener
    const link = wrapper.find('.cm-fact__link')
    expect(link.exists()).toBe(true)
    expect(link.attributes('href')).toBe('https://www.ipcc.ch/report/2006-ipcc-guidelines/')
    expect(link.attributes('rel')).toContain('noopener')
  })

  it('✓ 因子缺失或 ≤0 的材质不渲染（不把 0 当成真实来源）', async () => {
    requestWithRetry.mockResolvedValue(
      envelope({
        methodology: '简化排放因子法',
        disclaimer: 'x',
        coefficients: [
          { material_type: 'PET', recycle_reduction_factor: 2.52 },
          { material_type: 'PS', recycle_reduction_factor: 0 },
          { material_type: 'PVC', recycle_reduction_factor: -1 },
          null,
        ],
      })
    )

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('.cm-item')).toHaveLength(1)
    expect(wrapper.html()).toContain('PET 塑料瓶')
    expect(wrapper.html()).not.toContain('PS 泡沫')
    expect(wrapper.html()).not.toContain('PVC 制品')
    // 计数跟着过滤后的条数走
    expect(wrapper.html()).toContain('共 1 类')
  })

  it('✓ 同源时边界/不确定度只讲一次，卡片不重复刷屏', async () => {
    const common = {
      boundary: 'cradle-to-gate：回收 → 再生粒子',
      uncertainty_note: '未量化：简化法',
      source_name: '内置表',
      standard_version: 'v1',
      source_url: 'https://example.org/method',
    }
    requestWithRetry.mockResolvedValue(
      envelope({
        methodology: '简化排放因子法',
        disclaimer: 'd',
        coefficients: [
          { material_type: 'PET', recycle_reduction_factor: 3.06, ...common },
          { material_type: 'HDPE', recycle_reduction_factor: 2.67, ...common },
        ],
      })
    )

    const wrapper = mountPage()
    await flushPromises()

    // 统一口径块存在，且边界说明在整页只出现一次
    expect(wrapper.findAll('.cm-common')).toHaveLength(1)
    expect((wrapper.html().match(/cradle-to-gate：回收 → 再生粒子/g) || [])).toHaveLength(1)
    // 卡片只留材质与因子，不各自重复同一段边界
    const cards = wrapper.findAll('.cm-item')
    expect(cards).toHaveLength(2)
    cards.forEach((c) => expect(c.html()).not.toContain('cradle-to-gate'))
    expect(cards[0].html()).toContain('3.06')
    // 同源外链集中在统一口径块里，不再每张卡一条
    expect(wrapper.findAll('.cm-fact__link')).toHaveLength(1)
  })

  it('✓ 存在差异行时各自带上下文，不被顶部口径掩盖', async () => {
    requestWithRetry.mockResolvedValue(
      envelope({
        methodology: 'm',
        disclaimer: 'd',
        coefficients: [
          {
            material_type: 'PET',
            recycle_reduction_factor: 3.06,
            boundary: '内置口径 A',
            uncertainty_note: '不确定 u1',
            source_name: '内置表',
          },
          {
            material_type: 'PP',
            recycle_reduction_factor: 1.5,
            boundary: '运营单独口径 B',
            uncertainty_note: '不确定 u2',
            source_name: '天工',
          },
        ],
      })
    )

    const wrapper = mountPage()
    await flushPromises()

    // 两行取值不一致 → 不生成统一口径块
    expect(wrapper.find('.cm-common').exists()).toBe(false)
    const cards = wrapper.findAll('.cm-item')
    expect(cards).toHaveLength(2)
    expect(cards[0].html()).toContain('内置口径 A')
    expect(cards[0].html()).toContain('不确定 u1')
    expect(cards[1].html()).toContain('运营单独口径 B')
    expect(cards[1].html()).toContain('不确定 u2')
  })

  it('✓ 任一行缺失该字段时，不把它当成「全体一致」上提统一口径', async () => {
    requestWithRetry.mockResolvedValue(
      envelope({
        methodology: 'm',
        disclaimer: 'd',
        coefficients: [
          {
            material_type: 'PET',
            recycle_reduction_factor: 3.06,
            source_name: '内置表',
            boundary: '内置口径 A',
          },
          {
            material_type: 'HDPE',
            recycle_reduction_factor: 2.67,
            source_name: '内置表',
            // boundary 缺失：不能因另一行有值就把 A 当成全体边界
          },
        ],
      })
    )

    const wrapper = mountPage()
    await flushPromises()

    // 缺失行不背书：统一口径块里不出现边界 A，A 只在 PET 卡片里出现一次
    expect(wrapper.html().match(/内置口径 A/g) || []).toHaveLength(1)
    const common = wrapper.find('.cm-common')
    expect(common.exists()).toBe(true)
    expect(common.html()).not.toContain('内置口径 A')
  })

  it('✓ 仅有生效截止日时按「截至 {date}」展示，不甩裸日期', async () => {
    requestWithRetry.mockResolvedValue(
      envelope({
        methodology: 'm',
        disclaimer: 'd',
        coefficients: [
          {
            material_type: 'PP',
            recycle_reduction_factor: 1.5,
            effective_from: null,
            effective_to: '2026-12-31',
          },
        ],
      })
    )

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.html()).toContain('截至 2026-12-31')
  })

  it('✓ 非 http(s) 的来源链接不渲染为可点链接', async () => {    requestWithRetry.mockResolvedValue(
      envelope({
        methodology: 'm',
        disclaimer: 'd',
        coefficients: [
          {
            material_type: 'PP',
            recycle_reduction_factor: 1.5,
            source_url: 'javascript:alert(1)',
            source_name: '可疑来源',
          },
        ],
      })
    )

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('.cm-fact__link').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('javascript:')
  })

  it('✓ 口径为空时如实说明「还没配置」，不渲染假表', async () => {
    requestWithRetry.mockResolvedValue(envelope({ methodology: '', disclaimer: '', coefficients: [] }))

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.html()).toContain('暂时没有可披露的核算因子')
    expect(wrapper.find('.cm-item').exists()).toBe(false)
    expect(wrapper.find('.cm-hero').exists()).toBe(false)
  })

  it('✓ 接口失败时进入错误面板并保留重试入口', async () => {
    requestWithRetry.mockRejectedValue(new Error('network down'))

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('.error-panel').exists()).toBe(true)
    expect(wrapper.find('.error-retry').exists()).toBe(true)
  })
})
