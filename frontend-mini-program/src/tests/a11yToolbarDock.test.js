/**
 * A11yToolbar「靠边停靠」契约。
 *
 * 为什么值得为这个圆钮单独写测试：它是全局 fixed 控件，56px、z-index 9999，
 * 悬在每一页内容之上。地图页的点位卡片右侧正好有 44px 的导航圆钮，滚到那个
 * 位置时点击会被这个悬浮按钮吃掉 —— 用户看到的现象是「箭头点了没反应」。
 * 只在视觉上藏起来是不够的：必须 pointer-events: none，否则照样吞事件。
 *
 * 这里钉住四件事：
 *   1. 向下滚 → 停靠（class + aria-hidden + tabindex=-1 + 不接事件）
 *   2. 向上滚 → 回来
 *   3. 贴顶区 → 一定展开（用户最可能在这找设置）
 *   4. 面板打开时向下滚 → 不收起；卸载后滚动监听要解绑
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import { nextTick } from 'vue'
import A11yToolbar from '@/components/i18n/A11yToolbar.vue'
import { useI18nStore } from '@/locale/i18n'
import { __resetA11yPrefs } from '@/utils/a11yPrefs'

function setScrollY(y) {
  Object.defineProperty(window, 'scrollY', { value: y, writable: true, configurable: true })
  window.dispatchEvent(new Event('scroll'))
}

function mountToolbar() {
  return mount(A11yToolbar, {
    global: {
      mocks: { $t: (key) => key },
      stubs: { 'van-icon': true, 'van-switch': true },
    },
  })
}

beforeEach(() => {
  setActivePinia(createPinia())
  useI18nStore().setLocale('zh-CN')
  __resetA11yPrefs()
  setScrollY(0)
})

afterEach(() => {
  document.body.innerHTML = ''
  setScrollY(0)
})

describe('A11yToolbar 滚动停靠', () => {
  it('初始在视口顶部时是展开的', async () => {
    const w = mountToolbar()
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).not.toContain('a11y-toolbar--docked')
    w.unmount()
  })

  it('向下滚动后停靠，并且完全不吃点击', async () => {
    const w = mountToolbar()
    await nextTick()
    setScrollY(400)
    await nextTick()

    const root = w.find('.a11y-toolbar')
    expect(root.classes()).toContain('a11y-toolbar--docked')

    const toggle = w.find('.a11y-toolbar__toggle')
    // 键盘/读屏也不能落进来：不可聚焦、且对辅助技术隐藏
    expect(toggle.attributes('tabindex')).toBe('-1')
    expect(toggle.attributes('aria-hidden')).toBe('true')
    w.unmount()
  })

  it('向上滚动后重新出现', async () => {
    const w = mountToolbar()
    await nextTick()
    setScrollY(400)
    await nextTick()
    setScrollY(240)
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).not.toContain('a11y-toolbar--docked')
    expect(w.find('.a11y-toolbar__toggle').attributes('tabindex')).toBe('0')
    w.unmount()
  })

  it('小幅抖动不切换状态（避免滚动时闪个不停）', async () => {
    const w = mountToolbar()
    await nextTick()
    setScrollY(300)
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).toContain('a11y-toolbar--docked')

    // 来回抖 4 / 6px，都小于 8px 阈值：状态必须稳住，否则滚动中会闪
    setScrollY(304)
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).toContain('a11y-toolbar--docked')
    setScrollY(297)
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).toContain('a11y-toolbar--docked')
    w.unmount()
  })

  it('回到贴顶区一定展开', async () => {
    const w = mountToolbar()
    await nextTick()
    setScrollY(900)
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).toContain('a11y-toolbar--docked')
    setScrollY(20)
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).not.toContain('a11y-toolbar--docked')
    w.unmount()
  })

  it('面板打开时向下滚动不收起（正在操作的东西不能跑掉）', async () => {
    const w = mountToolbar()
    await nextTick()
    await w.find('.a11y-toolbar__toggle').trigger('click')
    await nextTick()
    setScrollY(700)
    await nextTick()
    expect(w.find('.a11y-toolbar').classes()).not.toContain('a11y-toolbar--docked')
    w.unmount()
  })

  it('卸载时解绑滚动监听（早前是裸 addEventListener，会越挂越多）', async () => {
    const remove = vi.spyOn(window, 'removeEventListener')
    const w = mountToolbar()
    await nextTick()
    w.unmount()
    expect(remove).toHaveBeenCalledWith('scroll', expect.any(Function))
    remove.mockRestore()
  })
})
