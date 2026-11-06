/**
 * UX-7 组件层单测：
 *   - A11ySettings.vue  设置面板（原生 radio 语义 + 播报 + 落盘）
 *   - GameFx.vue        减弱动效下「去运动、留信息」的行为契约
 *
 * 这里刻意验证「语义」而不只是「渲染出来了」——
 * 适老化组件如果丢了 fieldset/legend/radio 语义，读屏用户就直接失能。
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import A11ySettings from '@/components/A11ySettings.vue'
import GameFx from '@/components/GameFx.vue'
import { useGamificationStore } from '@/store/gamification'
import {
  getA11yPrefs,
  setMotion,
  loadPersisted,
  __resetA11yPrefs,
  CSS_VARS,
} from '@/utils/a11yPrefs'
import { getAnnouncer, resetAnnouncer } from '@/utils/a11y'
import { clearCache } from '@/utils/cache'
import { useI18nStore } from '@/locale/i18n'

beforeEach(() => {
  setActivePinia(createPinia())
  // 断言使用中文文案；jsdom 默认探测 en-US，这里固定 zh-CN
  useI18nStore().setLocale('zh-CN')
  __resetA11yPrefs()
  resetAnnouncer()
  clearCache('a11y:')
  window.matchMedia = undefined
})

afterEach(() => {
  __resetA11yPrefs()
  resetAnnouncer()
  clearCache('a11y:')
  document.body.innerHTML = ''
  vi.useRealTimers()
})

/* ------------------------------------------------------------------ */
describe('A11ySettings.vue', () => {
  it('用原生 fieldset/legend/radio 承载单选组（键盘与读屏语义免费拿）', () => {
    const w = mount(A11ySettings)
    const fieldsets = w.findAll('fieldset')
    expect(fieldsets.length).toBe(2)
    expect(w.findAll('legend').map((l) => l.text())).toEqual(['字体大小', '动画效果'])

    const radios = w.findAll('input[type="radio"]')
    expect(radios.length).toBe(6) // 3 档字号 + 3 档动效
    expect(w.findAll('input[name="a11y-profile"]').length).toBe(3)
    expect(w.findAll('input[name="a11y-motion"]').length).toBe(3)
  })

  it('区块有可访问名（aria-labelledby 指向真实存在的标题）', () => {
    const w = mount(A11ySettings)
    const section = w.find('section')
    const id = section.attributes('aria-labelledby')
    expect(id).toBe('a11y-settings-title')
    expect(w.find(`#${id}`).exists()).toBe(true)
  })

  it('默认选中标准档', () => {
    const w = mount(A11ySettings)
    const checked = w.findAll('input[name="a11y-profile"]').filter((r) => r.element.checked)
    expect(checked.length).toBe(1)
    expect(checked[0].element.value).toBe('standard')
  })

  it('切换字号：状态生效 + CSS 变量下发 + 落盘 + 播报', async () => {
    const w = mount(A11ySettings)
    const elderly = w.findAll('input[name="a11y-profile"]')[2]
    await elderly.setValue()

    expect(getA11yPrefs().profile).toBe('elderly')
    expect(document.documentElement.style.getPropertyValue(CSS_VARS.font)).toBe('1.5')
    expect(loadPersisted().profile).toBe('elderly')

    const last = getAnnouncer().last()
    expect(last.message).toContain('特大')
    expect(last.politeness).toBe('polite')
  })

  it('切换动效：reduced 时 --motion-scale 归零并播报', async () => {
    const w = mount(A11ySettings)
    const reduced = w.findAll('input[name="a11y-motion"]')[2]
    await reduced.setValue()

    expect(getA11yPrefs().resolvedMotion).toBe('reduced')
    expect(document.documentElement.style.getPropertyValue(CSS_VARS.motion)).toBe('0')
    expect(getAnnouncer().last().message).toContain('减弱动效')
  })

  it('auto 档展示系统解析结果，选定档位后不再展示', async () => {
    const w = mount(A11ySettings)
    expect(w.text()).toContain('当前跟随系统')

    await w.findAll('input[name="a11y-motion"]')[1].setValue() // full
    expect(w.text()).not.toContain('当前跟随系统')
  })

  it('选中项打上 is-active 高亮（视觉与状态一致）', async () => {
    const w = mount(A11ySettings)
    await w.findAll('input[name="a11y-profile"]')[1].setValue()
    const actives = w.findAll('.a11y-settings__option.is-active')
    // 字号 large + 动效 auto
    expect(actives.length).toBe(2)
  })
})

/* ------------------------------------------------------------------ */
describe('GameFx.vue · UX-7 减弱动效契约', () => {
  const evt = { sub: 'POINTS_CREDITED', data: { amount: 120 } }

  it('完整动效：渲染扩散光点，500ms 后消费', async () => {
    vi.useFakeTimers()
    const w = mount(GameFx)
    const store = useGamificationStore()

    store.pushFx(evt)
    await w.vm.$nextTick()
    await w.vm.$nextTick()

    expect(w.findAll('.fx-spark').length).toBe(4)
    expect(w.find('.game-fx-root').classes()).not.toContain('is-reduced')

    vi.advanceTimersByTime(499)
    expect(store.fxQueue.length).toBe(1)
    vi.advanceTimersByTime(1)
    expect(store.fxQueue.length).toBe(0)
  })

  it('减弱动效：不渲染运动元素，但金额文案必须还在（信息不丢）', async () => {
    setMotion('reduced')
    const w = mount(GameFx)
    const store = useGamificationStore()

    store.pushFx(evt)
    await w.vm.$nextTick()
    await w.vm.$nextTick()

    expect(w.find('.game-fx-root').classes()).toContain('is-reduced')
    expect(w.findAll('.fx-spark').length).toBe(0)
    expect(w.find('.fx-amount').text()).toContain('120')
  })

  it('减弱动效：静态停留延长到 1500ms，留出阅读时间', async () => {
    vi.useFakeTimers()
    setMotion('reduced')
    const w = mount(GameFx)
    const store = useGamificationStore()

    store.pushFx(evt)
    await w.vm.$nextTick()
    await w.vm.$nextTick()

    vi.advanceTimersByTime(500)
    expect(store.fxQueue.length).toBe(1) // 完整动效的 500ms 不足以结束
    vi.advanceTimersByTime(1000)
    expect(store.fxQueue.length).toBe(0)
  })

  it('无论动效开关，都会 polite 播报等价文案（读屏用户的唯一信息来源）', async () => {
    const w = mount(GameFx)
    const store = useGamificationStore()

    store.pushFx(evt)
    await w.vm.$nextTick()
    await w.vm.$nextTick()

    const last = getAnnouncer().last()
    expect(last.message).toBe('积分到账 120 分')
    expect(last.politeness).toBe('polite')
  })

  it('各子类型都有等价文案，不存在「只有动画没有文字」的黑洞', async () => {
    const cases = [
      [{ sub: 'DAILY_BONUS', data: {} }, '今日首投加倍'],
      [{ sub: 'STREAK', data: {} }, '连续投放达成'],
      [{ sub: 'MILESTONE', data: {} }, '里程碑达成'],
      [{ sub: 'LEVEL_UP', data: { level: 'L5' } }, '等级提升：L5'],
    ]
    for (const [payload, expected] of cases) {
      setActivePinia(createPinia())
      useI18nStore().setLocale('zh-CN')
      resetAnnouncer()
      const w = mount(GameFx)
      const store = useGamificationStore()
      store.pushFx(payload)
      await w.vm.$nextTick()
      await w.vm.$nextTick()
      expect(getAnnouncer().last().message).toBe(expected)
      w.unmount()
    }
  })
})
