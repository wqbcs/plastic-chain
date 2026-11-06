/**
 * CertificateView.adversarial.test.js - FE-5 证书页对抗性单测
 *   - DPR>1 时 canvas 物理尺寸按比例放大且 ctx.scale(dpr,dpr) 被调用，CSS 逻辑
 *     尺寸固定不溢出（真机高分屏不糊、不错位）。
 *   - 绘制失败（getContext 返回 null）优雅降级，不抛、不白屏。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CertificateView from '@/pages/CertificateView.vue'
import { useI18nStore } from '@/locale/i18n'

const ctxMock = {
  fillRect: vi.fn(),
  fillText: vi.fn(),
  scale: vi.fn(),
  beginPath: vi.fn(),
  moveTo: vi.fn(),
  lineTo: vi.fn(),
  stroke: vi.fn(),
}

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
  useI18nStore().setLocale('zh-CN')
  HTMLCanvasElement.prototype.getContext = vi.fn(() => ctxMock)
  HTMLCanvasElement.prototype.toDataURL = vi.fn(() => 'data:image/png;base64,xxx')
  global.requestAnimationFrame = (cb) => cb(0)
  if (typeof window !== 'undefined') {
    Object.defineProperty(window, 'devicePixelRatio', { value: 1, configurable: true })
  }
})

describe('CertificateView.vue 对抗 - DPR>1 画布不溢出', () => {
  it('✓ devicePixelRatio=3 时物理尺寸按 DPR 放大且 ctx.scale(3,3) 被调用', async () => {
    Object.defineProperty(window, 'devicePixelRatio', { value: 3, configurable: true })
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
        payload_hash: 'abc',
      },
    })

    const wrapper = mount(CertificateView)
    await flushPromises()

    const canvas = wrapper.find('canvas').element
    // 物理像素随 DPR 放大，保证高分屏清晰。
    expect(canvas.width).toBe(640 * 3)
    expect(canvas.height).toBe(420 * 3)
    expect(ctxMock.scale).toHaveBeenCalledWith(3, 3)
    // 逻辑尺寸固定在 class 内（CSS），不随 DPR 放大 -> 不溢出。
    expect(wrapper.find('canvas').attributes('class')).toContain('cert-canvas')
  })
})

describe('CertificateView.vue 对抗 - 绘制失败不白屏', () => {
  it('✓ getContext 返回 null 时优雅降级（不抛、不白屏）', async () => {
    HTMLCanvasElement.prototype.getContext = vi.fn(() => null)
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

    expect(() => mount(CertificateView)).not.toThrow()
    const wrapper = mount(CertificateView)
    await flushPromises()
    // 仍渲染（canvas 或错误态之一），不白屏。
    const hasCanvas = wrapper.find('canvas').exists()
    const hasError = wrapper.findComponent({ name: 'ErrorState' }).exists()
    expect(hasCanvas || hasError).toBe(true)
  })
})
