/**
 * DPPScan.vue — R17 AC-7 契约测试（真实挂载组件，非伪造测试）
 *
 * 验证链路：手动/扫码输入 → resolveGS1DPP(URL) / verifyDPP + getDPP(批次号)
 *   → 三态验证徽章（seal_valid / eidas_valid / content_valid）正确渲染。
 *
 * 遵循 vitest 配置：@ -> src；van-* 视为自定义元素（isCustomElement）；
 * jsdom 环境。vant 仅以 Toast 桩替换，避免无头环境副作用。
 */

import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import { setActivePinia, createPinia } from 'pinia'
import DPPScan from '@/pages/DPPScan.vue'

// DPPScan.vue setup 调用 useI18nStore()（模板直接使用 t），无 active pinia 挂载即抛错。
beforeEach(() => {
  setActivePinia(createPinia())
})

// —— 真实 mock：vue-router（必须包含 createRouter/createMemoryHistory）——
const mockRoute = vi.fn(() => ({ query: {}, params: { batch: undefined } }))

vi.mock('vue-router', async () => {
  const actual = await vi.importActual('vue-router')
  return {
    __esModule: true,
    ...(actual || {}),
    useRouter: vi.fn(),
    useRoute: () => mockRoute(),
  }
})

// —— 桩：vant Toast（无头环境避免 DOM 副作用）——
vi.mock('vant', () => ({
  Toast: vi.fn(),
  showToast: vi.fn(),
  showSuccessToast: vi.fn(),
  showFailToast: vi.fn(),
  showLoadingToast: vi.fn(),
  closeToast: vi.fn(),
}))

// —— 真实 mock：DPP 验证 API（R17 端点契约）——
const mockVerify = vi.fn()
const mockGet = vi.fn()
const mockResolve = vi.fn()

vi.mock('@/api/dpp', () => ({
  verifyDPP: (...args) => mockVerify(...args),
  getDPP: (...args) => mockGet(...args),
  resolveGS1DPP: (...args) => mockResolve(...args),
}))

// —— 桩：本机验签（WebCrypto 依赖，jsdom 下不真跑）——
const mockFetchJwks = vi.fn()
const mockVerifyLocal = vi.fn()

vi.mock('@/utils/dppVerifyClient', () => ({
  fetchJwks: (...args) => mockFetchJwks(...args),
  verifySignatureLocal: (...args) => mockVerifyLocal(...args),
  // 页面要展示「能直接打开」的公钥地址，走的是真实实现（纯字符串拼接，无副作用）。
  resolveJwksUrl: (base) => `${String(base).replace(/\/+$/, '')}/open/.well-known/dpp-keys.json`,
}))

function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div/>' } },
      { path: '/dpp-scan', component: DPPScan },
    ],
  })
}

const SAMPLE_DPP = {
  product_name: '再生聚酯瓶片',
  material_type: 'rPET',
  recycled_content_pct: 100,
  carbon_footprint_kg: 1.24,
  batch_no: 'BATCH-2026-001',
  certified: true,
  cert_type: 'GRS',
  cert_no: 'GRS-8848',
}

const SAMPLE_VERIFY = {
  seal_valid: true,
  eidas_valid: true,
  content_valid: true,
  seal_algo: 'HMAC-SHA256+eIDAS',
}

describe('DPPScan.vue - R17 AC-7 三态验证契约', () => {
  beforeEach(() => {
    mockVerify.mockReset()
    mockGet.mockReset()
    mockResolve.mockReset()
    mockRoute.mockClear()
    mockRoute.mockReturnValue({ query: {}, params: { batch: undefined } })
    mockVerify.mockResolvedValue({ ...SAMPLE_VERIFY })
    mockGet.mockResolvedValue({ ...SAMPLE_DPP })
    mockResolve.mockResolvedValue({ dpp: { ...SAMPLE_DPP }, batch_no: 'BATCH-2026-001' })
  })

  it('✓ 链接带 ?batch= → 挂载即自动查询（演示要能一条链接直达护照）', async () => {
    mockRoute.mockReturnValue({ query: { batch: 'BATCH-2026-001' }, params: {} })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    await flushPromises()
    await wrapper.vm.$nextTick()

    expect(mockVerify).toHaveBeenCalledWith('BATCH-2026-001')
    expect(wrapper.vm.manualInput).toBe('BATCH-2026-001')
  })

  it('✓ 路径参数 /dpp-scan/:batch 同样自动查询', async () => {
    mockRoute.mockReturnValue({ query: {}, params: { batch: 'SL2026PET001' } })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    await flushPromises()
    await wrapper.vm.$nextTick()

    expect(mockVerify).toHaveBeenCalledWith('SL2026PET001')
  })

  it('✓ 无批次参数 → 只渲染入口，不发起查询（负空间）', async () => {
    mount(DPPScan, { global: { plugins: [makeRouter()] } })
    await flushPromises()

    expect(mockVerify).not.toHaveBeenCalled()
    expect(mockGet).not.toHaveBeenCalled()
  })

  it('✓ 手动输入批次号 → 调用 verifyDPP + getDPP 并渲染产品信息与三态徽章', async () => {
    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })

    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    // R17 契约：verifyDPP 与 getDPP 均以批次号为入参被调用
    expect(mockVerify).toHaveBeenCalledWith('BATCH-2026-001')
    expect(mockGet).toHaveBeenCalledWith('BATCH-2026-001')

    const text = wrapper.text()
    // 产品信息渲染（van-cell 是自定义元素，value 在属性中而非文本节点）
    const cells = wrapper.findAll('van-cell')
    const productCell = cells.find((c) => c.attributes('title') === '产品名称')
    expect(productCell).toBeDefined()
    expect(productCell.attributes('value')).toBe('再生聚酯瓶片')
    const materialCell = cells.find((c) => c.attributes('title') === '物料类型')
    expect(materialCell).toBeDefined()
    expect(materialCell.attributes('value')).toBe('rPET')
    const recycledCell = cells.find((c) => c.attributes('title') === '再生产料占比')
    expect(recycledCell).toBeDefined()
    expect(recycledCell.attributes('value')).toBe('100%')
    // 三态验证徽章（seal/eidas/content 均有效 → "有效"）
    const sealCell = cells.find((c) => c.attributes('title') === '防篡改印章 (HMAC)')
    expect(sealCell).toBeDefined()
    expect(sealCell.attributes('value')).toBe('有效')
    const eidasCell = cells.find((c) => c.attributes('title') === 'eIDAS 电子签章')
    expect(eidasCell).toBeDefined()
    expect(eidasCell.attributes('value')).toBe('有效')
    const contentCell = cells.find((c) => c.attributes('title') === '内容完整性')
    expect(contentCell).toBeDefined()
    expect(contentCell.attributes('value')).toBe('有效')
  })

  it('✓ GS1 Digital Link URL → 先 resolveGS1DPP，再以返回批次号 verify（不再调 getDPP）', async () => {
    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })

    const url = 'https://dpp.example.com/01/09012345/21/BATCH-2026-001'
    wrapper.vm.manualInput = url
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    expect(mockResolve).toHaveBeenCalledWith(url)
    expect(mockVerify).toHaveBeenCalledWith('BATCH-2026-001')
    // resolve 已返回 dpp，不应再单独 getDPP
    expect(mockGet).not.toHaveBeenCalled()
    // 产品信息（同第一用例，检查 van-cell 属性）
    const cells2 = wrapper.findAll('van-cell')
    const productCell2 = cells2.find((c) => c.attributes('title') === '产品名称')
    expect(productCell2).toBeDefined()
    expect(productCell2.attributes('value')).toBe('再生聚酯瓶片')
  })

  it('✓ eidas_status=absent → 显示「未应用」而不是「无效」（演示环境不签发 eIDAS）', async () => {
    mockVerify.mockResolvedValue({
      seal_valid: true,
      eidas_valid: false,
      eidas_status: 'absent',
      content_valid: true,
      seal_algo: 'HMAC-SHA256-CHAIN-V1',
    })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })

    wrapper.vm.manualInput = 'SL2026PET001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    const cells3 = wrapper.findAll('van-cell')
    const hmac = cells3.find((c) => c.attributes('title') === '防篡改印章 (HMAC)')
    expect(hmac.attributes('value')).toBe('有效')
    const eidas = cells3.find((c) => c.attributes('title') === 'eIDAS 电子签章')
    // 关键：未被应用到 ≠ 被别人改过。旧文案把两者合并成「未配置/无效」，会误导读护照的人。
    expect(eidas.attributes('value')).toBe('未应用')
    expect(eidas.attributes('value')).not.toContain('无效')
  })

  it('✓ 字段被篡改（seal_valid=false）→ 印章与内容完整性同时判无效', async () => {
    mockVerify.mockResolvedValue({
      seal_valid: false,
      eidas_valid: false,
      eidas_status: 'absent',
      content_valid: false,
      seal_algo: 'HMAC-SHA256-CHAIN-V1',
    })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })

    wrapper.vm.manualInput = 'SL2026PET001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    const cells4 = wrapper.findAll('van-cell')
    expect(cells4.find((c) => c.attributes('title') === '防篡改印章 (HMAC)').attributes('value')).toBe('无效')
    expect(cells4.find((c) => c.attributes('title') === '内容完整性').attributes('value')).toBe('无效')
  })

  it('✓ verifyDPP 失败时展示错误态，且不渲染护照', async () => {
    mockVerify.mockRejectedValue(new Error('网络异常，请重试'))

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })

    wrapper.vm.manualInput = 'BATCH-ERR'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    expect(mockVerify).toHaveBeenCalledWith('BATCH-ERR')
    // ErrorState 的 description 在 van-empty 属性上
    const emptyEl = wrapper.find('van-empty')
    expect(emptyEl.exists()).toBe(true)
    expect(emptyEl.attributes('description')).toBe('网络异常，请重试')
    // 不应渲染护照内容
    expect(wrapper.findAll('van-cell').length).toBe(0)
  })

  it('✓ 携带对外签名 → 展示算法与「任何人可离线核验」，并给出公钥地址', async () => {
    mockVerify.mockResolvedValue({
      ...SAMPLE_VERIFY,
      dpp: { ...SAMPLE_DPP },
      signatures: [
        {
          algo: 'ED25519-JCS-V1',
          kid: 'demo-2026-12',
          signed_at: '2026-12-27T00:00:00Z',
          sig: 'sig',
          public_key_url: '/open/.well-known/dpp-keys.json',
        },
      ],
    })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    // 只陈述事实：算法、kid、公钥地址；不下「已验证」的结论。
    const cells = wrapper.findAll('van-cell')
    const values = cells.map((c) => `${c.attributes('title')}=${c.attributes('value')}`).join(' | ')
    expect(values).toContain('ED25519-JCS-V1')
    expect(values).toContain('demo-2026-12')

    // 公钥地址必须是**能直接打开**的绝对地址。原来给的是 core 里的相对路径常量，
    // 真后端把这份公钥挂在 /api/v1 下，照页面上的路径去打开会 404 ——
    // 而第三方恰恰是照着这行字去取公钥的。
    expect(wrapper.html()).toMatch(/https?:\/\/[^"'\s]+\/api\/v1\/open\/\.well-known\/dpp-keys\.json/)
  })

  it('✓ 没有对外签名（历史记录）→ 如实说「仅平台可验」，不冒充可离线验证', async () => {
    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    const html = wrapper.html()
    // 没有签名时不该出现「任何人可离线核验」，而要如实说「仅平台可验」
    expect(html).not.toContain('任何人可离线核验')
    expect(html).toContain('仅平台可验')
  })
  it('✓ 后端说签名层未启用 → 说是部署没配密钥，不说成「历史记录」', async () => {
    // 平台没配签名密钥是**部署缺口**，不是这份护照签在双签上线前。
    // 两句合成一句，等于替部署缺口打掩护 —— 出事时没人会去查配置。
    mockVerify.mockResolvedValue({
      ...SAMPLE_VERIFY,
      dpp: { ...SAMPLE_DPP },
      signature_state: 'not_configured',
      signatures: [],
    })
    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    // 只看单元格实际渲染出的文案：dev 构建会保留模板注释，
    // 注释里本来就写着「仅平台可验（历史记录）」，拿整页 html 判断会被自己的注释绊倒。
    const cellsText = wrapper.findAll('van-cell')
      .map((c) => `${c.attributes('title')}=${c.attributes('value')}`)
      .join(' | ')
    expect(cellsText).toContain('本平台未启用对外签名')
    expect(wrapper.html()).toContain('问题在部署，不在这份护照')
    expect(cellsText).not.toContain('仅平台可验')
    expect(cellsText).not.toContain('任何人可离线核验')
  })

  it('✓ 后端说 kid 不认识 → 说材料缺，不说成「历史记录」', async () => {
    mockVerify.mockResolvedValue({
      ...SAMPLE_VERIFY,
      dpp: { ...SAMPLE_DPP },
      signature_state: 'unknown_kid',
      signatures: [],
    })
    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    const cellsText = wrapper.findAll('van-cell')
      .map((c) => `${c.attributes('title')}=${c.attributes('value')}`)
      .join(' | ')
    expect(cellsText).toContain('签名所用密钥本平台不认识')
    expect(wrapper.html()).toContain('先别据此判断真伪')
    expect(cellsText).not.toContain('仅平台可验')
  })

  it('✓ 点「本机验一遍」→ 用公钥在自己设备上算，结论由本机给（不向平台要）', async () => {
    mockVerify.mockResolvedValue({
      ...SAMPLE_VERIFY,
      dpp: { ...SAMPLE_DPP },
      signatures: [
        { algo: 'ED25519-JCS-V1', kid: 'demo-2026-12', signed_at: '2026-12-27T00:00:00Z', sig: 'sig', public_key_url: '/k' },
      ],
    })
    mockFetchJwks.mockResolvedValue({ keys: [{ kid: 'demo-2026-12', x: 'pub' }] })
    mockVerifyLocal.mockResolvedValue({ status: 'valid', detail: 'ok' })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()

    await wrapper.vm.runLocalVerify()
    await flushPromises()

    expect(mockFetchJwks).toHaveBeenCalled()
    // 验的必须是**页面当前持有的字段**，不是服务器另外给的一份「干净副本」
    expect(mockVerifyLocal.mock.calls[0][0]).toEqual({ ...SAMPLE_DPP })
    expect(wrapper.html()).toContain('本机验证通过')
  })

  it('✓ 设备不支持 Ed25519 → 说「这台设备验不了」，绝口不提「通过」', async () => {
    mockVerify.mockResolvedValue({
      ...SAMPLE_VERIFY,
      dpp: { ...SAMPLE_DPP },
      signatures: [
        { algo: 'ED25519-JCS-V1', kid: 'demo-2026-12', signed_at: '2026-12-27T00:00:00Z', sig: 'sig', public_key_url: '/k' },
      ],
    })
    mockFetchJwks.mockResolvedValue({ keys: [{ kid: 'demo-2026-12', x: 'pub' }] })
    mockVerifyLocal.mockResolvedValue({ status: 'unsupported_env', detail: '' })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()

    await wrapper.vm.runLocalVerify()
    await flushPromises()

    const html = wrapper.html()
    expect(html).toContain('这台设备不支持验签')
    expect(html).not.toContain('本机验证通过')
  })

  it('✓ 公钥取不到 → 说「缺材料」，不暗示护照有问题', async () => {
    mockVerify.mockResolvedValue({
      ...SAMPLE_VERIFY,
      dpp: { ...SAMPLE_DPP },
      signatures: [
        { algo: 'ED25519-JCS-V1', kid: 'demo-2026-12', signed_at: '2026-12-27T00:00:00Z', sig: 'sig', public_key_url: '/k' },
      ],
    })
    mockFetchJwks.mockRejectedValue(new Error('公钥集取不到（HTTP 503）'))

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'BATCH-2026-001'
    await wrapper.vm.onManual()
    await flushPromises()

    await wrapper.vm.runLocalVerify()
    await flushPromises()

    const html = wrapper.html()
    expect(html).toContain('取不到公钥')
    expect(html).not.toContain('本机验证不通过')
  })

  it('✓ 空输入 → 不发起任何 API 调用（对抗性负空间）', async () => {    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })

    wrapper.vm.manualInput = '   '
    await wrapper.vm.onManual()
    await flushPromises()

    expect(mockVerify).not.toHaveBeenCalled()
    expect(mockGet).not.toHaveBeenCalled()
    expect(mockResolve).not.toHaveBeenCalled()
  })
  it('✓ 后端签名状态与本机验签结论打架 → 明确提示「结论不一致」而不是让人以为护照被改', async () => {
    // 真实场景：前端打包产物里的签名口径没跟着 shared core 重建 ——
    // 本机验不过、后端说 valid。用户只会以为护照有问题，必须把矛盾摆出来。
    mockVerify.mockResolvedValue({
      seal_valid: true,
      eidas_valid: false,
      eidas_status: 'absent',
      content_valid: true,
      seal_algo: 'HMAC-SHA256-CHAIN-V1',
      signature_state: 'valid',
    })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'SL2026PET001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    wrapper.vm.localVerify = { status: 'invalid', detail: '' }
    await wrapper.vm.$nextTick()

    expect(wrapper.vm.signatureConflict).toBe(true)
    const cells = wrapper.findAll('van-cell')
    expect(cells.find((c) => c.attributes('title') === '校验结论不一致')).toBeDefined()
  })

  it('✓ 两边一致（都 valid）→ 不出现不一致提示', async () => {
    mockVerify.mockResolvedValue({
      seal_valid: true,
      eidas_valid: false,
      eidas_status: 'absent',
      content_valid: true,
      signature_state: 'valid',
    })

    const wrapper = mount(DPPScan, { global: { plugins: [makeRouter()] } })
    wrapper.vm.manualInput = 'SL2026PET001'
    await wrapper.vm.onManual()
    await flushPromises()
    await wrapper.vm.$nextTick()

    wrapper.vm.localVerify = { status: 'valid', detail: '' }
    await wrapper.vm.$nextTick()

    expect(wrapper.vm.signatureConflict).toBe(false)
  })
})
