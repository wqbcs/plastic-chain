/**
 * CertificateView.test.js - FE-5 证书详情页单测
 *   - 成功加载后在 canvas 上绘制证书（mock 2D Context，验证绘制调用 + DPR 缩放）
 *   - 离线 / 失败错误时渲染 ErrorState 错误态
 *   - 缺少证书编号时直接置错误态
 *   - 点击「保存图片」走 canvas.toDataURL 路径
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CertificateView from '@/pages/CertificateView.vue'
import ErrorState from '@/components/ErrorState.vue'
import { useI18nStore } from '@/locale/i18n'

// 可断言的 2D Context mock。
const ctxMock = {
  fillRect: vi.fn(),
  fillText: vi.fn(),
  scale: vi.fn(),
  beginPath: vi.fn(),
  moveTo: vi.fn(),
  lineTo: vi.fn(),
  stroke: vi.fn(),
}

// 用 vi.hoisted 持有可变路由参数，便于按用例切换（缺号场景）。
const hoisted = vi.hoisted(() => ({
  routeParams: { cert_no: 'CERT-20240101-000001', query: {} },
}))

vi.mock('@/utils/request', () => ({ requestWithRetry: vi.fn() }))
vi.mock('@/api/certificate', () => ({ getCertificate: vi.fn() }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ params: hoisted.routeParams, query: {} }),
  useRouter: vi.fn(() => ({ push: vi.fn() })),
}))

import { requestWithRetry } from '@/utils/request'

beforeEach(() => {
  vi.clearAllMocks()
  setActivePinia(createPinia())
  // 断言使用中文文案；jsdom 默认探测 en-US，这里固定 zh-CN
  useI18nStore().setLocale('zh-CN')
  HTMLCanvasElement.prototype.getContext = vi.fn(() => ctxMock)
  HTMLCanvasElement.prototype.toDataURL = vi.fn(() => 'data:image/png;base64,xxx')
  global.requestAnimationFrame = (cb) => cb(0)
})

describe('CertificateView.vue - 成功绘制', () => {
  it('✓ 加载成功后向 canvas 绘制证书并应用 DPR 缩放', async () => {
    requestWithRetry.mockResolvedValue({
      code: 0,
      message: 'ok',
      data: {
        cert_no: 'CERT-20240101-000001',
        subject_type: 'USER',
        subject_name: '张三',
        carbon_kg: 12.5,
        level: 'SILVER',
        issued_at: '2024-01-01T00:00:00Z',
        payload_hash: 'abcdef123456',
      },
    })

    const wrapper = mount(CertificateView)
    await flushPromises()

    // 请求携带正确的证书编号路径。
    expect(requestWithRetry).toHaveBeenCalledWith(
      expect.objectContaining({ url: '/certificates/CERT-20240101-000001' }),
      expect.anything()
    )
    // canvas 存在且绘制被调用。
    expect(wrapper.find('canvas').exists()).toBe(true)
    expect(ctxMock.fillText).toHaveBeenCalledWith(
      expect.stringContaining('塑链 · 碳减排证书'),
      expect.any(Number),
      expect.any(Number)
    )
    expect(ctxMock.scale).toHaveBeenCalled()
  })
})

describe('CertificateView.vue - 错误态', () => {
  it('✓ 离线 / 失败错误时渲染 ErrorState', async () => {
    const off = Object.assign(new Error('offline'), { offline: true })
    requestWithRetry.mockRejectedValue(off)

    const wrapper = mount(CertificateView)
    await flushPromises()

    expect(wrapper.findComponent(ErrorState).exists()).toBe(true)
  })

  it('✓ 缺少证书编号时直接置错误态（不发起请求）', async () => {
    hoisted.routeParams.cert_no = ''
    requestWithRetry.mockResolvedValue({ code: 0, data: {} })

    const wrapper = mount(CertificateView)
    await flushPromises()

    expect(requestWithRetry).not.toHaveBeenCalled()
    expect(wrapper.findComponent(ErrorState).exists()).toBe(true)

    // 还原，避免影响其它用例。
    hoisted.routeParams.cert_no = 'CERT-20240101-000001'
  })
})

describe('CertificateView.vue - 保存图片', () => {
  it('✓ 点击保存按钮走 canvas.toDataURL 路径', async () => {
    requestWithRetry.mockResolvedValue({
      code: 0,
      message: 'ok',
      data: {
        cert_no: 'CERT-20240101-000001',
        subject_type: 'USER',
        carbon_kg: 1,
        payload_hash: 'abc',
      },
    })

    const wrapper = mount(CertificateView)
    await flushPromises()

    const saveBtn = wrapper.find('.cert-save')
    expect(saveBtn.exists()).toBe(true)
    await saveBtn.trigger('click')
    expect(HTMLCanvasElement.prototype.toDataURL).toHaveBeenCalled()
  })
})
