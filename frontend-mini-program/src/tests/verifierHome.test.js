/**
 * verifierHome.test.js - 核验员工作台的队列徽标与入口层级
 *
 * 守三件事（这三点都是「看起来只是样式」的地方，但错了就是现场白跑一趟）：
 *   1. 待核验队列数字只在 total > 0 时出现 —— 挂个「0」等于每天提醒他一次「没事」；
 *   2. 拉不到队列数时静默当 0，绝不因为一个辅助数字把整屏卡住或弹错；
 *   3. 四入口改成纵向行后，扫码核验仍然是第一行且底部有固定主按钮 —— 手在拇指区。
 */
import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

const pendingMock = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}))

vi.mock('vant', () => ({
  showToast: vi.fn(),
}))

vi.mock('@/locale/i18n', () => ({
  useI18nStore: () => ({ t: (key) => key }),
}))

vi.mock('@/store/verifier', () => ({
  useVerifierStore: () => ({
    isLoggedIn: () => true,
    role: 'manager',
    recoveryPointStatus: 'ACTIVE',
    lastResult: null,
    loading: false,
    login: vi.fn(),
    logout: vi.fn(),
  }),
}))

vi.mock('@/api/verifier', () => ({
  listPendingOrders: (...args) => pendingMock(...args),
}))

vi.mock('@/api', () => ({ default: {} }))
vi.mock('@/api/dpp', () => ({ verifyDPP: vi.fn() }))
vi.mock('@/utils/dppProbe', () => ({
  normalizeBatch: (v) => v,
  probeVerdict: () => '',
  probeDetail: () => ({}),
  classifyScanInput: () => 'batch',
  batchFromTrace: () => '',
  signatureState: () => ({ present: false, state: 'absent' }),
}))
vi.mock('@/utils/dppVerifyClient', () => ({
  fetchJwks: vi.fn(),
  verifySignatureLocal: vi.fn(),
}))

import VerifierHome from '@/pages/VerifierHome.vue'

const stubs = {
  'van-icon': true,
  'van-button': true,
  'van-field': true,
}

function mountHome() {
  return mount(VerifierHome, { global: { stubs } })
}

describe('VerifierHome · 队列徽标', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('有待核验单时显示数字，且只取 total 不拉整页', async () => {
    pendingMock.mockResolvedValue({ total: 3, orders: [] })
    const w = mountHome()
    await flushPromises()
    expect(pendingMock).toHaveBeenCalledWith(1, 1)
    expect(w.find('.pending-badge').text()).toBe('3')
  })

  it('队列为空时不挂 0，整行不加噪', async () => {
    pendingMock.mockResolvedValue({ total: 0, orders: [] })
    const w = mountHome()
    await flushPromises()
    expect(w.find('.pending-badge').exists()).toBe(false)
  })

  it('三位数收成 99+，不让徽标把自己的标题挤走', async () => {
    pendingMock.mockResolvedValue({ total: 128, orders: [] })
    const w = mountHome()
    await flushPromises()
    expect(w.find('.pending-badge').text()).toBe('99+')
  })

  it('拉队列失败静默当 0，不抛错也不弹提示', async () => {
    pendingMock.mockRejectedValue(new Error('network down'))
    const w = mountHome()
    await flushPromises()
    expect(w.find('.pending-badge').exists()).toBe(false)
    expect(w.findAll('.action-row').length).toBe(4)
  })
})

describe('VerifierHome · 入口层级', () => {
  beforeEach(() => {
    pendingMock.mockResolvedValue({ total: 0, orders: [] })
  })

  it('扫码核验是第一行，且底部有固定主按钮', async () => {
    const w = mountHome()
    await flushPromises()
    const rows = w.findAll('.action-row')
    expect(rows.length).toBe(4)
    expect(rows[0].classes()).toContain('scan')
    expect(w.find('.v-scan-bar .v-scan-btn').exists()).toBe(true)
  })

  it('异常上报不再占暖色：行内不挂 warn/强调类', async () => {
    const w = mountHome()
    await flushPromises()
    const reportRow = w.findAll('.action-row')[3]
    expect(reportRow.classes()).not.toContain('warn')
  })
})
