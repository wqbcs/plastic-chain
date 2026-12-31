/**
 * AICapture 契约回归：识别/投递都按后端真实字段走。
 * - 识别：POST /ai/recognize 只收 JSON { image_base64 }（裸 base64，无 data URL 前缀）
 * - 投递：POST /recycling-orders/submit 只收 material_type + est_weight_kg
 * - 不再使用假的回收点 {id:1}，也不再发 session_id / manual_material_type
 */

import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { useRoute } from 'vue-router'
import { installI18n, useI18nStore } from '@/locale/i18n'
import api from '@/api'
import { getNearby } from '@/api/map'
import AICapture from '@/pages/AICapture.vue'

// 入口提示条要按 id 回查 nearby 的材质/清运，所以这里必须能控制它。
vi.mock('@/api/map', () => ({ getNearby: vi.fn(), openNavigation: vi.fn() }))

function setupState(wrapper) {
  return wrapper.vm.$ && wrapper.vm.$.setupState ? wrapper.vm.$.setupState : wrapper.vm
}

async function mountPage() {
  // installI18n 会按 navigator.language 自动切语言（jsdom 为 en-US），装完再固定中文。
  const pinia = createPinia()
  const wrapper = mount(AICapture, { global: { plugins: [pinia, installI18n] } })
  useI18nStore(pinia).setLocale('zh-CN')
  await flushPromises()
  return wrapper
}

const IMAGE_DATA_URL = 'data:image/png;base64,AAAA'

describe('AICapture · 识别与投递契约', () => {
  beforeEach(() => {
    api.recognizeImage.mockReset()
    api.previewRecyclingOrder.mockReset()
    api.submitRecyclingOrder.mockReset()
    getNearby.mockReset()
    // 默认：取不到点位 → 入口提示不显示（与真实降级一致）
    getNearby.mockResolvedValue({ origin: null, points: [], count: 0 })
  })

  it('识别按 JSON { image_base64 } 发送，且只发送裸 base64', async () => {
    const wrapper = await mountPage()
    const state = setupState(wrapper)

    const file = new File(['x'], 'sample.png', { type: 'image/png' })
    await state.handleSelectedFile(file, IMAGE_DATA_URL)
    await flushPromises()

    api.recognizeImage.mockResolvedValue({ material_type: 'PET', confidence: 0.92 })
    await state.performRecognition()
    await flushPromises()

    expect(api.recognizeImage).toHaveBeenCalledTimes(1)
    expect(api.recognizeImage).toHaveBeenCalledWith({ image_base64: 'AAAA' })
    // 结果区渲染的是后端真实字段
    expect(wrapper.html()).toContain('PET')
    expect(wrapper.html()).toContain('92%')
    wrapper.unmount()
  })

  it('识别失败时展示可读错误，而不是空白', async () => {
    const wrapper = await mountPage()
    const state = setupState(wrapper)

    const file = new File(['x'], 'sample.png', { type: 'image/png' })
    await state.handleSelectedFile(file, IMAGE_DATA_URL)
    await flushPromises()

    api.recognizeImage.mockRejectedValue({
      response: { status: 503, data: { code: 5001, message: 'recognition failed: upstream' } },
    })
    await state.performRecognition()
    await flushPromises()

    const errorArea = wrapper.find('.error-area')
    expect(errorArea.exists()).toBe(true)
    expect(errorArea.text()).toContain('AI 识别服务暂不可用')
    wrapper.unmount()
  })

  it('识别 400 回传英文绑定文案时，按本地通用词兜底，不把英文原文上屏', async () => {
    const wrapper = await mountPage()
    const state = setupState(wrapper)

    const file = new File(['x'], 'sample.png', { type: 'image/png' })
    await state.handleSelectedFile(file, IMAGE_DATA_URL)
    await flushPromises()

    api.recognizeImage.mockRejectedValue({
      response: { status: 400, data: { code: 4001, message: 'missing image' } },
    })
    await state.performRecognition()
    await flushPromises()

    const errorArea = wrapper.find('.error-area')
    expect(errorArea.exists()).toBe(true)
    expect(errorArea.text()).toContain('图片数据无效，请重新拍摄')
    expect(errorArea.text()).not.toContain('missing image')
    wrapper.unmount()
  })

  it('提交 400 回传英文参数文案时，按本地通用词兜底，不把英文原文上屏', async () => {
    const wrapper = await mountPage()
    const state = setupState(wrapper)

    const file = new File(['x'], 'sample.png', { type: 'image/png' })
    await state.handleSelectedFile(file, IMAGE_DATA_URL)
    await flushPromises()
    api.recognizeImage.mockResolvedValue({ material_type: 'PET', confidence: 0.9 })
    await state.performRecognition()
    await flushPromises()

    await wrapper.find('.weight-input').setValue('1.25')
    api.submitRecyclingOrder.mockRejectedValue({
      response: { status: 400, data: { code: 4001, message: 'invalid weight or material' } },
    })
    await state.submitOrder()
    await flushPromises()

    const errorArea = wrapper.find('.error-area')
    expect(errorArea.exists()).toBe(true)
    expect(errorArea.text()).toContain('提交失败，请重试')
    expect(errorArea.text()).not.toContain('invalid weight')
    wrapper.unmount()
  })

  it('投递只发 material_type + est_weight_kg，绝不携带假回收点', async () => {
    const wrapper = await mountPage()
    const state = setupState(wrapper)

    const file = new File(['x'], 'sample.png', { type: 'image/png' })
    await state.handleSelectedFile(file, IMAGE_DATA_URL)
    await flushPromises()

    api.recognizeImage.mockResolvedValue({ material_type: 'HDPE', confidence: 0.9 })
    await state.performRecognition()
    await flushPromises()

    await wrapper.find('.weight-input').setValue('1.25')
    api.submitRecyclingOrder.mockResolvedValue({
      order_id: 7,
      verification_code: 'VC123',
      status: 'PENDING',
      dispatch: { assigned_point_id: 0, candidates: [] },
    })

    await state.submitOrder()
    await flushPromises()

    expect(api.submitRecyclingOrder).toHaveBeenCalledTimes(1)
    const payload = api.submitRecyclingOrder.mock.calls[0][0]
    expect(payload).toMatchObject({ material_type: 'HDPE', est_weight_kg: 1.25 })
    expect(payload).not.toHaveProperty('recovery_point_id')
    expect(payload).not.toHaveProperty('session_id')
    expect(payload).not.toHaveProperty('manual_material_type')
    wrapper.unmount()
  })

  it('未填写重量时不发请求，并给出可读校验', async () => {
    const wrapper = await mountPage()
    const state = setupState(wrapper)

    const file = new File(['x'], 'sample.png', { type: 'image/png' })
    await state.handleSelectedFile(file, IMAGE_DATA_URL)
    await flushPromises()

    api.recognizeImage.mockResolvedValue({ material_type: 'PP', confidence: 0.9 })
    await state.performRecognition()
    await flushPromises()

    await state.submitOrder()
    await flushPromises()

    expect(api.submitRecyclingOrder).not.toHaveBeenCalled()
    expect(wrapper.find('.weight-error').text()).toContain('重量')
    wrapper.unmount()
  })

  it('大小/类型白名单：非图片直接拒绝，不进入识别', async () => {
    const wrapper = await mountPage()
    const state = setupState(wrapper)

    const bad = new File(['x'], 'note.txt', { type: 'text/plain' })
    await state.handleSelectedFile(bad)
    await flushPromises()

    expect(api.recognizeImage).not.toHaveBeenCalled()
    expect(wrapper.find('.error-area').text()).toContain('仅支持 JPG/PNG/WebP')
    wrapper.unmount()
  })
})

describe('AICapture · 去哪投（CO-1 / UX-2）', () => {
  const POINT_QUERY = {
    point: '3',
    lat: '36.054778',
    lng: '103.777496',
    name: '兰工坪校区东门回收点',
  }

  beforeEach(() => {
    getNearby.mockReset()
    getNearby.mockResolvedValue({ origin: null, points: [], count: 0 })
  })

  async function fillOrder(state) {
    const file = new File(['x'], 'sample.png', { type: 'image/png' })
    await state.handleSelectedFile(file, IMAGE_DATA_URL)
    await flushPromises()
    api.recognizeImage.mockResolvedValue({ material_type: 'PET', confidence: 0.9 })
    await state.performRecognition()
    await flushPromises()
  }

  it('从地图「去投放」进来时，既带该点坐标作 origin，也带 recovery_point_id 让后端尊重选择', async () => {
    useRoute.mockReturnValue({ params: {}, query: POINT_QUERY })
    const wrapper = await mountPage()
    const state = setupState(wrapper)
    await fillOrder(state)
    await wrapper.find('.weight-input').setValue('2')

    api.submitRecyclingOrder.mockResolvedValue({
      order_id: 9,
      dispatch: { assigned_point_id: 3, candidates: [] },
    })
    await state.submitOrder()
    await flushPromises()

    const payload = api.submitRecyclingOrder.mock.calls[0][0]
    expect(payload.origin_lat).toBe(36.054778)
    expect(payload.origin_lng).toBe(103.777496)
    // 用户在地图上选定过点位：id 必须随单提交。只带坐标会被一次纯坐标排序
    // 挪到别的点，人到了 A 点门口、单子挂在 B 点，A 点队列里看不到这单。
    expect(payload.recovery_point_id).toBe(Number(POINT_QUERY.point))
    // 提交完成后，点名只留一处：进凭条标题（「去X投放」），提示条不再复述。
    // 这里没有 nearby 明细，提示条就整条不显示，而不是拿别的点冒充。
    expect(wrapper.find('.dispatch-head').text()).toContain('兰工坪校区东门回收点')
    expect(wrapper.find('.dropoff-hint').exists()).toBe(false)
    wrapper.unmount()
  })

  it('入口提示带上该点「收什么材质 / 几天没清运」（R14 FE-9）', async () => {
    useRoute.mockReturnValue({ params: {}, query: POINT_QUERY })
    getNearby.mockResolvedValue({
      origin: null,
      points: [
        {
          id: 3,
          name: '兰工坪校区东门回收点',
          status: 'ACTIVE',
          current_stock_kg: 12,
          capacity_per_day_kg: 120,
          distance_m: null,
          accepted_materials: 'PET,PP',
          cleared_days_ago: 6,
        },
      ],
      count: 1,
    })
    const wrapper = await mountPage()
    await flushPromises()

    const hint = wrapper.find('.dropoff-hint').text()
    expect(hint).toContain('收 PET · PP')
    expect(hint).toContain('6 天未清运')
    wrapper.unmount()
  })

  it('nearby 回查不到该点时只说点位，不编材质与清运', async () => {
    useRoute.mockReturnValue({ params: {}, query: POINT_QUERY })
    const wrapper = await mountPage()
    await flushPromises()

    const hint = wrapper.find('.dropoff-hint').text()
    expect(hint).toContain('兰工坪校区东门回收点')
    expect(hint).not.toContain('清运')
    expect(hint).not.toContain('收 ')
    wrapper.unmount()
  })

  it('派单改派到别的点时如实说明，不假装还是用户带来的那个点', async () => {
    useRoute.mockReturnValue({ params: {}, query: POINT_QUERY })
    const wrapper = await mountPage()
    const state = setupState(wrapper)
    await fillOrder(state)
    await wrapper.find('.weight-input').setValue('2')

    api.submitRecyclingOrder.mockResolvedValue({
      order_id: 9,
      dispatch: {
        assigned_point_id: 2,
        candidates: [{ point_id: 2, name: '兰州西站回收点', distance_m: 2100, remaining_kg: 16 }],
      },
    })
    await state.submitOrder()
    await flushPromises()

    expect(wrapper.find('.dispatch-note.is-warn').text()).toContain('兰州西站回收点')
    wrapper.unmount()
  })

  it('既无点位也无定位时不带 origin，如实进入「凭码投放」那支', async () => {
    useRoute.mockReturnValue({ params: {}, query: {} })
    const wrapper = await mountPage()
    const state = setupState(wrapper)
    await fillOrder(state)
    await wrapper.find('.weight-input').setValue('1')

    api.submitRecyclingOrder.mockResolvedValue({
      order_id: 10,
      verification_code: '480231',
      dispatch: { assigned_point_id: 0, candidates: [] },
    })
    await state.submitOrder()
    await flushPromises()

    const payload = api.submitRecyclingOrder.mock.calls[0][0]
    // jsdom 没有地理定位：宁可不派单，也不能塞 (0,0)
    expect(payload).not.toHaveProperty('origin_lat')
    expect(payload).not.toHaveProperty('origin_lng')
    // 「待分配」是系统状态词，不该上屏（外部审美：这屏是投放凭条，不是系统状态单）。
    // 未派单分支的卡标题必须是行动指令，且回执行要在——没有回执，碳数字就没有落点。
    expect(wrapper.text()).not.toContain('待分配')
    expect(wrapper.find('.dispatch-head').text()).toContain('凭核验码投放')
    expect(wrapper.find('.receipt-line').exists()).toBe(true)
    expect(wrapper.find('.code-block').text()).toContain('480231')
    expect(wrapper.find('.next-steps').exists()).toBe(true)
    wrapper.unmount()
  })
})
