/**
 * 分享海报组件测试
 *
 * 覆盖 F7 海报 Painter 升级（variant 体化）：
 *  - personal 版式（默认）：标题 "我的减碳贡献" + 投放/积分统计行
 *  - team 版式：标题 "团队减碳贡献" + 成员/排名/徽章统计行
 *  - 缺失字段诚实省略（不编造 0）
 *  - toDataURL 安全（canvas 未初始化 / 导出抛错均降级，不崩溃分享流）
 *
 * 实现方式：mock uni.createSelectorQuery + 伪造 2d context 记录 fillText 调用，
 * 直接驱动组件真实的 renderPoster 路径（不复制逻辑），保证测试反映实际行为。
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SharePoster from '@/components/SharePoster/SharePoster.vue'
import { useI18nStore } from '@/locale/i18n'

// 伪造 2d context：记录所有 fillText 调用，供断言。
function makeFakeContext() {
  const texts = []
  const ctx = {
    createLinearGradient() {
      return { addColorStop() {} }
    },
    fillRect() {},
    scale() {},
    fillText(t) {
      texts.push(String(t))
    },
  }
  ctx.__texts = texts
  return ctx
}

// 伪造一个「已就绪」的 canvas：getContext 返回伪造 ctx。
function makeFakeCanvas() {
  const ctx = makeFakeContext()
  return {
    node: {
      width: 0,
      height: 0,
      getContext: () => ctx,
      toDataURL: () => ctx.__dataUrl || '',
    },
    __ctx: ctx,
  }
}

let fakeCanvas

// 让 uni 查询返回一个已就绪的 fake canvas（供组件 onMounted(draw) 驱动 renderPoster）。
function mockUniReady() {
  fakeCanvas = makeFakeCanvas()
  global.uni = {
    createSelectorQuery: () => ({
      select: () => ({
        fields: () => ({
          exec: (cb) => cb([{ node: fakeCanvas.node }]),
        }),
      }),
    }),
    getSystemInfoSync: () => ({ pixelRatio: 2 }),
  }
}

// 让 uni 查询返回空结果（组件 canvas 保持 null，用于 toDataURL 未初始化降级测试）。
function mockUniEmpty() {
  global.uni = {
    createSelectorQuery: () => ({
      select: () => ({
        fields: () => ({
          exec: (cb) => cb([]),
        }),
      }),
    }),
    getSystemInfoSync: () => ({ pixelRatio: 2 }),
  }
}

async function mountPoster(props) {
  mockUniReady()
  const wrapper = mount(SharePoster, props)
  // 等 onMounted(draw) 内的异步 exec 回调跑完
  await new Promise((r) => setTimeout(r, 0))
  await wrapper.vm.$nextTick()
  return wrapper
}

describe('SharePoster 组件测试', () => {
  beforeEach(() => {
    delete global.uni
    setActivePinia(createPinia())
    // 断言使用中文文案；jsdom 默认探测 en-US，这里固定 zh-CN
    useI18nStore().setLocale('zh-CN')
  })

  it('应该能够导入组件', () => {
    expect(SharePoster).toBeDefined()
  })

  describe('personal 版式（默认）', () => {
    it('标题为"我的减碳贡献"，并渲染投放/积分统计行', async () => {
      await mountPoster({
        props: { data: { nickname: '阿珍', carbon_kg: 12.34, recycles: 40, points: 120, date: '2026-10-06' } },
      })
      const texts = fakeCanvas.__ctx.__texts
      expect(texts).toContain('我的减碳贡献')
      expect(texts.some((t) => t.includes('阿珍'))).toBe(true)
      // 个人统计行：投放 + 积分
      expect(texts.some((t) => t.includes('累计投放 40 次'))).toBe(true)
      expect(texts.some((t) => t.includes('获得 120 积分'))).toBe(true)
      // 团队专属行不出现（个人卡不渲染团队徽章）
      expect(texts.some((t) => t.includes('团队徽章'))).toBe(false)
    })

    it('缺失 recycles/points 时省略统计行（不编造 0 次/0 积分）', async () => {
      await mountPoster({
        props: { data: { nickname: '阿珍', carbon_kg: 5, date: '2026-10-06' } },
      })
      const texts = fakeCanvas.__ctx.__texts
      // 未传 recycles/points → 不应渲染 "累计投放 0 次" / "获得 0 积分"
      expect(texts.some((t) => t.includes('累计投放 0 次'))).toBe(false)
      expect(texts.some((t) => t.includes('获得 0 积分'))).toBe(false)
    })
  })

  describe('team 版式（variant=team）', () => {
    it('标题为"团队减碳贡献"，并渲染成员/排名/徽章统计行', async () => {
      await mountPoster({
        props: {
          variant: 'team',
          data: {
            nickname: '环创 2 组',
            carbon_kg: 88.5,
            members: 24,
            rank: 3,
            tier: 'GOLD',
            date: '2026-10-06',
          },
        },
      })
      const texts = fakeCanvas.__ctx.__texts
      expect(texts).toContain('团队减碳贡献')
      expect(texts.some((t) => t.includes('环创 2 组'))).toBe(true)
      expect(texts.some((t) => t.includes('成员 24 人'))).toBe(true)
      expect(texts.some((t) => t.includes('当前排名 #3'))).toBe(true)
      expect(texts.some((t) => t.includes('团队徽章 GOLD'))).toBe(true)
      // 团队卡不渲染个人投放/积分行
      expect(texts.some((t) => t.includes('累计投放'))).toBe(false)
    })

    it('缺失 rank/tier/members 时各统计行诚实省略（不编造）', async () => {
      await mountPoster({
        props: { variant: 'team', data: { nickname: '环创 2 组', carbon_kg: 88.5, date: '2026-10-06' } },
      })
      const texts = fakeCanvas.__ctx.__texts
      expect(texts.some((t) => t.includes('当前排名'))).toBe(false)
      expect(texts.some((t) => t.includes('团队徽章'))).toBe(false)
      expect(texts.some((t) => t.includes('成员'))).toBe(false)
      // 团队名仍渲染（缺失昵称回落占位，非 0）
      expect(texts.some((t) => t.includes('环创 2 组'))).toBe(true)
    })

    it('缺失昵称时回落团队占位文案（不渲染空）', async () => {
      await mountPoster({
        props: { variant: 'team', data: { carbon_kg: 10, members: 5, date: '2026-10-06' } },
      })
      const texts = fakeCanvas.__ctx.__texts
      expect(texts.some((t) => t.includes('塑链团队'))).toBe(true)
    })
  })

  describe('toDataURL 安全', () => {
    it('canvas 未初始化时返回空串（不抛错，分享流降级）', async () => {
      mockUniEmpty()
      const wrapper = mount(SharePoster, { props: { data: { carbon_kg: 1 } } })
      await new Promise((r) => setTimeout(r, 0))
      const url = await wrapper.vm.toDataURL()
      expect(url).toBe('')
    })

    it('canvas.toDataURL 抛错时降级返回空串', async () => {
      mockUniReady()
      fakeCanvas.node.toDataURL = () => {
        throw new Error('export failed')
      }
      const wrapper = mount(SharePoster, { props: { data: { carbon_kg: 1 } } })
      await new Promise((r) => setTimeout(r, 0))
      const url = await wrapper.vm.toDataURL()
      expect(url).toBe('')
    })
  })

  // H5（无 uni 运行时）分支：canvas 画不出来，必须给一个可读的 HTML 海报，
  // 否则那块 375×667 的空白会把页面下方按钮挤到屏外（真实缺陷，已发生）。
  describe('H5 分支：HTML 海报', () => {
    it('无 uni 时渲染 HTML 海报，文案与 canvas 版一致', async () => {
      const wrapper = mount(SharePoster, {
        props: { data: { nickname: '阿珍', carbon_kg: 12.34, recycles: 40, date: '2026-10-06' } },
      })
      await wrapper.vm.$nextTick()
      const text = wrapper.text()
      expect(text).toContain('我的减碳贡献')
      expect(text).toContain('12.3')
      expect(text).toContain('阿珍')
      expect(text).toContain('累计投放 40 次')
      // 不再渲染原生 canvas（H5 里它只会是空白）
      expect(wrapper.find('canvas').exists()).toBe(false)
    })

    it('传入 qr 时渲染二维码图片；不传则不渲染（不留空方框）', async () => {
      const withQr = mount(SharePoster, {
        props: { data: { carbon_kg: 1, date: '2026-10-06' }, qr: 'https://api.example/open/qr/share-link?content=x' },
      })
      await withQr.vm.$nextTick()
      const img = withQr.find('.pf-qr')
      expect(img.exists()).toBe(true)
      expect(img.attributes('src')).toContain('/open/qr/share-link')

      const withoutQr = mount(SharePoster, { props: { data: { carbon_kg: 1, date: '2026-10-06' } } })
      await withoutQr.vm.$nextTick()
      expect(withoutQr.find('.pf-qr').exists()).toBe(false)
    })
  })
})
