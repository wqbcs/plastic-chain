/**
 * UX-6 无障碍组合式 API 测试。
 * 覆盖 useAnnouncer / useFocusTrap / useRouteAnnouncer / useId / prefersReducedMotion。
 */
import { describe, it, expect, afterEach, vi } from 'vitest'
import { defineComponent, h, ref, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import {
  useAnnouncer,
  useFocusTrap,
  useRouteAnnouncer,
  useId,
  prefersReducedMotion,
} from '@/composables/useA11y'
import { getAnnouncer, resetAnnouncer, __resetTrapStack } from '@/utils/a11y'

afterEach(() => {
  document.body.innerHTML = ''
  resetAnnouncer()
  __resetTrapStack()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

/* ------------------------------------------------------------------ */
describe('useAnnouncer', () => {
  it('暴露 announce / polite / assertive / subscribe', () => {
    const api = useAnnouncer()
    expect(typeof api.announce).toBe('function')
    expect(typeof api.polite).toBe('function')
    expect(typeof api.assertive).toBe('function')
    expect(typeof api.subscribe).toBe('function')
  })

  it('polite 与 assertive 写入各自的 aria-live 区域', () => {
    vi.useFakeTimers()
    const { polite, assertive } = useAnnouncer()
    polite('已保存')
    assertive('保存失败')
    vi.advanceTimersByTime(60)
    expect(document.querySelector('[data-a11y-announcer="polite"]').textContent).toBe('已保存')
    expect(document.querySelector('[data-a11y-announcer="assertive"]').textContent).toBe('保存失败')
  })

  it('subscribe 可被外部（如小程序 wx.showToast）挂接', () => {
    const seen = []
    const { subscribe, announce } = useAnnouncer()
    const off = subscribe((msg, politeness) => seen.push(`${politeness}:${msg}`))
    announce('提示一', { assertive: true })
    announce('提示二')
    off()
    announce('提示三')
    expect(seen).toEqual(['assertive:提示一', 'polite:提示二'])
  })
})

/* ------------------------------------------------------------------ */
describe('useFocusTrap', () => {
  const Dialog = defineComponent({
    props: { open: { type: Boolean, default: false } },
    setup(props) {
      const el = ref(null)
      const active = ref(props.open)
      const api = useFocusTrap(el, active)
      return { el, active, api }
    },
    render() {
      return h('div', { ref: 'el' }, [
        h('button', { id: 'd1' }, 'd1'),
        h('button', { id: 'd2' }, 'd2'),
      ])
    },
  })

  it('挂载时 isActive 为真则立即激活并聚焦首个元素', () => {
    const wrapper = mount(Dialog, { props: { open: true }, attachTo: document.body })
    expect(document.activeElement.id).toBe('d1')
    expect(wrapper.vm.api.trap.active).toBe(true)
    wrapper.unmount()
  })

  it('isActive 变化时自动 activate / deactivate', async () => {
    const wrapper = mount(Dialog, { props: { open: false }, attachTo: document.body })
    expect(wrapper.vm.api.trap).toBeNull()
    wrapper.vm.active = true
    await nextTick()
    expect(wrapper.vm.api.trap.active).toBe(true)
    wrapper.vm.active = false
    await nextTick()
    expect(wrapper.vm.api.trap.active).toBe(false)
    wrapper.unmount()
  })

  it('组件卸载时释放陷阱，避免焦点被永久囚禁', () => {
    const wrapper = mount(Dialog, { props: { open: true }, attachTo: document.body })
    const trap = wrapper.vm.api.trap
    expect(trap.active).toBe(true)
    wrapper.unmount()
    expect(trap.active).toBe(false)
  })

  it('手动 activate / deactivate 可用', () => {
    const Manual = defineComponent({
      setup() {
        const el = ref(null)
        const api = useFocusTrap(el, false)
        return { el, api }
      },
      render() {
        return h('div', { ref: 'el' }, [h('button', { id: 'm1' }, 'm1')])
      },
    })
    const wrapper = mount(Manual, { attachTo: document.body })
    wrapper.vm.api.activate()
    expect(document.activeElement.id).toBe('m1')
    wrapper.vm.api.deactivate()
    expect(wrapper.vm.api.trap.active).toBe(false)
    wrapper.unmount()
  })
})

/* ------------------------------------------------------------------ */
describe('useRouteAnnouncer', () => {
  function fakeRouter() {
    const hooks = []
    return {
      hooks,
      afterEach(fn) {
        hooks.push(fn)
        return () => {
          const i = hooks.indexOf(fn)
          if (i >= 0) hooks.splice(i, 1)
        }
      },
      go(to) {
        hooks.forEach((fn) => fn(to))
      },
    }
  }

  it('路由变更后播报标题并同步 document.title', () => {
    const router = fakeRouter()
    useRouteAnnouncer(router, { suffix: '塑链' })
    router.go({ meta: { title: '积分明细' }, path: '/points' })
    expect(document.title).toBe('积分明细 - 塑链')
    expect(getAnnouncer().last()).toEqual(
      expect.objectContaining({ message: '已进入 积分明细', politeness: 'polite' })
    )
  })

  it('无 meta.title 时依次回落到 name / path', () => {
    const router = fakeRouter()
    useRouteAnnouncer(router)
    router.go({ name: 'Home', path: '/' })
    expect(document.title).toBe('Home')
    router.go({ path: '/mall' })
    expect(document.title).toBe('/mall')
  })

  it('标题为空时不播报也不改 title', () => {
    const router = fakeRouter()
    document.title = '保持不变'
    useRouteAnnouncer(router)
    router.go({})
    expect(document.title).toBe('保持不变')
    expect(getAnnouncer().last()).toBeNull()
  })

  it('支持自定义 resolveTitle', () => {
    const router = fakeRouter()
    useRouteAnnouncer(router, { resolveTitle: (to) => `自定义-${to.path}` })
    router.go({ path: '/x' })
    expect(document.title).toBe('自定义-/x')
  })

  it('返回的取消函数可解绑', () => {
    const router = fakeRouter()
    const off = useRouteAnnouncer(router)
    off()
    router.go({ name: '不应播报' })
    expect(getAnnouncer().last()).toBeNull()
  })

  it('传入非法 router 返回 no-op，不抛异常', () => {
    expect(() => useRouteAnnouncer(null)()).not.toThrow()
    expect(() => useRouteAnnouncer({})()).not.toThrow()
  })
})

/* ------------------------------------------------------------------ */
describe('useId / prefersReducedMotion', () => {
  it('useId 生成不重复 ID', () => {
    const a = useId('lbl')
    const b = useId('lbl')
    expect(a).not.toBe(b)
    expect(a.startsWith('lbl-')).toBe(true)
  })

  it('matchMedia 命中时返回 true', () => {
    vi.stubGlobal('matchMedia', (q) => ({ matches: q.includes('reduce'), media: q }))
    window.matchMedia = (q) => ({ matches: q.includes('reduce'), media: q })
    expect(prefersReducedMotion()).toBe(true)
  })

  it('matchMedia 抛错或缺失时返回 false，绝不阻断', () => {
    window.matchMedia = () => {
      throw new Error('unsupported')
    }
    expect(prefersReducedMotion()).toBe(false)
    // 缺失时
    const original = window.matchMedia
    delete window.matchMedia
    expect(prefersReducedMotion()).toBe(false)
    window.matchMedia = original
  })
})
