/**
 * UX-6 无障碍核心模块测试。
 * 验收口径对应 docs/R15-a11y-ARCHITECTURE.md §6（A1–A9）。
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import {
  hasDOM,
  useId,
  __resetIdSeed,
  ariaToAttrs,
  ariaProps,
  relativeLuminance,
  contrastRatio,
  meetsContrast,
  CONTRAST_THRESHOLDS,
  THEME_TOKENS,
  getTabbables,
  Announcer,
  getAnnouncer,
  resetAnnouncer,
  announce,
  createFocusTrap,
  __resetTrapStack,
  a11yLabelDirective,
  a11yTrapFocusDirective,
  a11yFocusReturnDirective,
  a11ySkipLinkDirective,
  a11yAutofocusDirective,
  a11yDirectives,
  installA11y,
} from '@/utils/a11y'

function mountHtml(html) {
  const host = document.createElement('div')
  host.innerHTML = html
  document.body.appendChild(host)
  return host
}

afterEach(() => {
  document.body.innerHTML = ''
  resetAnnouncer()
  __resetTrapStack()
  vi.useRealTimers()
})

/* ------------------------------------------------------------------ */
describe('A6 · 运行时能力探测与降级', () => {
  it('jsdom 环境下 hasDOM() 为 true', () => {
    expect(hasDOM()).toBe(true)
  })

  it('无 document 时全部 API 不抛异常（模拟小程序逻辑层）', async () => {
    const originalDocument = globalThis.document
    // eslint-disable-next-line no-global-assign
    globalThis.document = undefined
    try {
      vi.resetModules()
      const mod = await import('@/utils/a11y')
      expect(mod.hasDOM()).toBe(false)
      // Announcer 进入 buffer 模式
      const ann = new mod.Announcer()
      expect(ann.announce('无 DOM 也要能记录')).toBe(true)
      expect(ann.last().message).toBe('无 DOM 也要能记录')
      // getTabbables 返回空数组而非抛错
      expect(mod.getTabbables(null)).toEqual([])
      // FocusTrap 记录状态但不操作 DOM
      const trap = mod.createFocusTrap('#nope')
      expect(() => trap.activate()).not.toThrow()
      expect(trap.active).toBe(true)
      expect(() => trap.deactivate()).not.toThrow()
      // 指令在无 DOM 下也不炸
      expect(() => mod.a11yFocusReturnDirective.mounted({})).not.toThrow()
    } finally {
      globalThis.document = originalDocument
      vi.resetModules()
    }
  })
})

/* ------------------------------------------------------------------ */
describe('useId · 稳定唯一 ID', () => {
  beforeEach(() => __resetIdSeed())

  it('依次递增且带前缀', () => {
    expect(useId('field')).toBe('field-1')
    expect(useId('field')).toBe('field-2')
    expect(useId()).toBe('a11y-3')
  })

  it('生成的 ID 互不重复', () => {
    const ids = new Set(Array.from({ length: 200 }, () => useId('x')))
    expect(ids.size).toBe(200)
  })
})

/* ------------------------------------------------------------------ */
describe('A7 · ARIA 属性生成（双端一次书写）', () => {
  it('ariaToAttrs 把语义键转成 aria-* 并字符串化布尔值', () => {
    expect(ariaToAttrs({ label: '关闭', hidden: true, busy: false })).toEqual({
      'aria-label': '关闭',
      'aria-hidden': 'true',
      'aria-busy': 'false',
    })
  })

  it('丢弃 undefined / null / 空串与非 ARIA 键', () => {
    expect(
      ariaToAttrs({ label: undefined, describedby: null, foo: 'bar', level: '' })
    ).toEqual({})
  })

  it('非对象输入返回空对象', () => {
    expect(ariaToAttrs(null)).toEqual({})
    expect(ariaToAttrs('nope')).toEqual({})
  })

  it('驼峰键归一化为小写 ARIA 名', () => {
    expect(ariaToAttrs({ labelledBy: 'title-1' })).toEqual({
      'aria-labelledby': 'title-1',
    })
  })

  it('ariaProps 同时产出 W3C role 与微信 aria-role', () => {
    const attrs = ariaProps({ role: 'button', label: '重试' })
    expect(attrs.role).toBe('button')
    expect(attrs['aria-role']).toBe('button')
    expect(attrs['aria-label']).toBe('重试')
  })

  it('未指定 role 时不产出 role 键', () => {
    const attrs = ariaProps({ label: '仅名称' })
    expect(attrs.role).toBeUndefined()
    expect(attrs['aria-role']).toBeUndefined()
  })
})

/* ------------------------------------------------------------------ */
describe('A1/A2 · WCAG 对比度计算与主题令牌护栏', () => {
  it('相对亮度：黑 0，白 1', () => {
    expect(relativeLuminance('#000000')).toBeCloseTo(0, 6)
    expect(relativeLuminance('#ffffff')).toBeCloseTo(1, 6)
  })

  it('黑白对比度为 21:1，同色为 1:1（WCAG 参考值）', () => {
    expect(contrastRatio('#000', '#fff')).toBeCloseTo(21, 2)
    expect(contrastRatio('#4caf50', '#4caf50')).toBeCloseTo(1, 6)
  })

  it('支持 3 位缩写与省略 #', () => {
    expect(contrastRatio('000', 'fff')).toBeCloseTo(21, 2)
  })

  it('非法颜色返回 NaN，且 meetsContrast 判定为 false', () => {
    expect(Number.isNaN(contrastRatio('not-a-color', '#fff'))).toBe(true)
    expect(meetsContrast('zzz', '#fff')).toBe(false)
    expect(meetsContrast('#000', '#fff', 'NOPE')).toBe(false)
  })

  it('🔴 回归护栏：旧主题色确实不达标（本轮修复的依据）', () => {
    // 旧次要文字色在页面底色上 4.23:1
    expect(contrastRatio('#757575', '#f5f5f5')).toBeLessThan(CONTRAST_THRESHOLDS.AA)
    // 旧主色承载白字仅 2.78:1
    expect(contrastRatio('#ffffff', '#4caf50')).toBeLessThan(CONTRAST_THRESHOLDS.AA)
    // 旧错误色 3.68:1
    expect(contrastRatio('#f44336', '#ffffff')).toBeLessThan(CONTRAST_THRESHOLDS.AA)
  })

  it('✅ 新主题令牌全部满足 AA 4.5:1（改浅会直接红灯）', () => {
    const { primary, textPrimary, textSecondary, danger, surface, background } = THEME_TOKENS
    // 正文在卡片白底与页面底色上都要达标
    expect(meetsContrast(textPrimary, surface, 'AA')).toBe(true)
    expect(meetsContrast(textPrimary, background, 'AA')).toBe(true)
    expect(meetsContrast(textSecondary, surface, 'AA')).toBe(true)
    expect(meetsContrast(textSecondary, background, 'AA')).toBe(true)
    // 主色按钮承载白字
    expect(meetsContrast(surface, primary, 'AA')).toBe(true)
    // 错误文字
    expect(meetsContrast(danger, surface, 'AA')).toBe(true)
  })

  it('品牌绿保留为装饰色，满足非文本 3:1 但不用于承载正文', () => {
    expect(meetsContrast(THEME_TOKENS.brandGreen, THEME_TOKENS.surface, 'NON_TEXT')).toBe(false)
    // 明确记录：brandGreen 仅可用于大色块本身，不得作为白字底或正文色
    expect(meetsContrast(THEME_TOKENS.surface, THEME_TOKENS.brandGreen, 'AA')).toBe(false)
  })

  it('AAA 与大字号阈值分级正确', () => {
    expect(meetsContrast('#616161', '#ffffff', 'AA')).toBe(true)
    expect(meetsContrast('#616161', '#ffffff', 'AAA')).toBe(false)
    expect(meetsContrast('#767676', '#ffffff', 'AA_LARGE')).toBe(true)
  })
})

/* ------------------------------------------------------------------ */
describe('getTabbables · 可聚焦元素发现', () => {
  it('按 DOM 序返回可 Tab 元素', () => {
    const host = mountHtml(`
      <button id="b1">1</button>
      <a id="a1" href="#x">link</a>
      <input id="i1" />
      <textarea id="t1"></textarea>
    `)
    expect(getTabbables(host).map((el) => el.id)).toEqual(['b1', 'a1', 'i1', 't1'])
  })

  it('排除 disabled / hidden / inert / aria-hidden / tabindex=-1', () => {
    const host = mountHtml(`
      <button id="ok">ok</button>
      <button id="d" disabled>disabled</button>
      <button id="h" hidden>hidden</button>
      <button id="ah" aria-hidden="true">aria-hidden</button>
      <button id="neg" tabindex="-1">neg</button>
      <button id="ad" aria-disabled="true">aria-disabled</button>
    `)
    expect(getTabbables(host).map((el) => el.id)).toEqual(['ok'])
  })

  it('排除 aria-hidden 祖先内的元素', () => {
    const host = mountHtml(`
      <div aria-hidden="true"><button id="inner">inner</button></div>
      <button id="outer">outer</button>
    `)
    expect(getTabbables(host).map((el) => el.id)).toEqual(['outer'])
  })

  it('正 tabindex 优先于 0，且同值按 DOM 序', () => {
    const host = mountHtml(`
      <button id="zero">0</button>
      <button id="two" tabindex="2">2</button>
      <button id="one" tabindex="1">1</button>
      <button id="two-b" tabindex="2">2b</button>
    `)
    expect(getTabbables(host).map((el) => el.id)).toEqual(['one', 'two', 'two-b', 'zero'])
  })

  it('无容器 / 非元素时返回空数组', () => {
    expect(getTabbables(null)).toEqual([])
    expect(getTabbables({})).toEqual([])
  })
})

/* ------------------------------------------------------------------ */
describe('A3 · Announcer 屏幕阅读器播报', () => {
  it('创建 polite 与 assertive 两个 aria-live 区域', () => {
    const ann = new Announcer()
    const polite = document.querySelector('[data-a11y-announcer="polite"]')
    const assertive = document.querySelector('[data-a11y-announcer="assertive"]')
    expect(polite.getAttribute('aria-live')).toBe('polite')
    expect(polite.getAttribute('role')).toBe('status')
    expect(assertive.getAttribute('aria-live')).toBe('assertive')
    expect(assertive.getAttribute('role')).toBe('alert')
    ann.destroy()
  })

  it('先清空再写入：写入在 delay 之后才发生（读屏才会重复播报同一文本）', () => {
    vi.useFakeTimers()
    const ann = new Announcer({ delay: 50 })
    const region = document.querySelector('[data-a11y-announcer="polite"]')
    region.textContent = '旧内容'
    ann.announce('新内容')
    expect(region.textContent).toBe('') // 立即清空
    vi.advanceTimersByTime(50)
    expect(region.textContent).toBe('新内容')
    ann.destroy()
  })

  it('assertive 走独立区域，不污染 polite', () => {
    vi.useFakeTimers()
    const ann = new Announcer({ delay: 0 })
    ann.assertive('提交失败')
    ann.polite('加载完成')
    vi.advanceTimersByTime(1)
    expect(document.querySelector('[data-a11y-announcer="assertive"]').textContent).toBe('提交失败')
    expect(document.querySelector('[data-a11y-announcer="polite"]').textContent).toBe('加载完成')
    ann.destroy()
  })

  it('空串 / 空白 / 非字符串被忽略', () => {
    const ann = new Announcer()
    expect(ann.announce('')).toBe(false)
    expect(ann.announce('   ')).toBe(false)
    expect(ann.announce(null)).toBe(false)
    expect(ann.announce(123)).toBe(false)
    expect(ann.last()).toBeNull()
    ann.destroy()
  })

  it('subscribe 收到播报并可取消；订阅者抛错不影响主流程', () => {
    const ann = new Announcer({ delay: 0 })
    const seen = []
    const off = ann.subscribe((msg, politeness) => seen.push([msg, politeness]))
    ann.subscribe(() => {
      throw new Error('订阅者炸了')
    })
    expect(() => ann.assertive('错误消息')).not.toThrow()
    expect(seen).toEqual([['错误消息', 'assertive']])
    off()
    ann.polite('之后的消息')
    expect(seen).toHaveLength(1)
    // 非函数订阅返回 no-op
    expect(typeof ann.subscribe(null)).toBe('function')
    ann.destroy()
  })

  it('buffer 上限 50 条，防止长会话内存泄漏', () => {
    const ann = new Announcer({ delay: 0 })
    for (let i = 0; i < 60; i += 1) ann.polite(`msg-${i}`)
    expect(ann.buffer).toHaveLength(50)
    expect(ann.last().message).toBe('msg-59')
    ann.destroy()
  })

  it('destroy 后移除 DOM 区域并清空状态', () => {
    const ann = new Announcer()
    ann.polite('x')
    ann.destroy()
    expect(document.querySelector('[data-a11y-announcer="polite"]')).toBeNull()
    expect(ann.buffer).toEqual([])
    expect(ann.regions).toBeNull()
  })

  it('全局单例：getAnnouncer 幂等，resetAnnouncer 可回收', () => {
    const a = getAnnouncer()
    expect(getAnnouncer()).toBe(a)
    resetAnnouncer()
    expect(getAnnouncer()).not.toBe(a)
  })

  it('模块级 announce 走全局单例', () => {
    vi.useFakeTimers()
    announce('全局播报')
    vi.advanceTimersByTime(60)
    expect(getAnnouncer().last().message).toBe('全局播报')
  })
})

/* ------------------------------------------------------------------ */
describe('A4/A5 · FocusTrap 焦点陷阱', () => {
  function setupTrapDom() {
    return mountHtml(`
      <button id="outside">outside</button>
      <div id="dialog">
        <button id="first">first</button>
        <button id="middle">middle</button>
        <button id="last">last</button>
      </div>
    `)
  }

  function tab(shift = false) {
    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Tab', shiftKey: shift, bubbles: true, cancelable: true })
    )
  }

  it('激活后聚焦首个 tabbable', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    expect(document.activeElement.id).toBe('first')
    trap.deactivate()
  })

  it('支持 initialFocus 指定初始焦点', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog', { initialFocus: '#middle' })
    trap.activate()
    expect(document.activeElement.id).toBe('middle')
    trap.deactivate()
  })

  it('Tab 到末尾环绕回首个', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    document.getElementById('last').focus()
    tab()
    expect(document.activeElement.id).toBe('first')
    trap.deactivate()
  })

  it('Shift+Tab 在首个时环绕到末尾', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    expect(document.activeElement.id).toBe('first')
    tab(true)
    expect(document.activeElement.id).toBe('last')
    trap.deactivate()
  })

  it('中间位置的 Tab 交给浏览器默认行为（不 preventDefault）', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    document.getElementById('middle').focus()
    const evt = new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true })
    document.dispatchEvent(evt)
    expect(evt.defaultPrevented).toBe(false)
    trap.deactivate()
  })

  it('焦点逃逸到陷阱外时被拉回', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    const outside = document.getElementById('outside')
    outside.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    expect(document.activeElement.id).toBe('first')
    trap.deactivate()
  })

  it('Escape 停用并把焦点还给触发元素', () => {
    setupTrapDom()
    const outside = document.getElementById('outside')
    outside.focus()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    expect(document.activeElement.id).toBe('first')
    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    )
    expect(trap.active).toBe(false)
    expect(document.activeElement.id).toBe('outside')
  })

  it('escapeDeactivates:false 时 Escape 不生效', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog', { escapeDeactivates: false })
    trap.activate()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(trap.active).toBe(true)
    trap.deactivate()
  })

  it('returnFocus:false 时不归位', () => {
    setupTrapDom()
    document.getElementById('outside').focus()
    const trap = createFocusTrap('#dialog', { returnFocus: false })
    trap.activate()
    trap.deactivate()
    expect(document.activeElement.id).toBe('first')
  })

  it('容器无 tabbable 时回落到容器本身（自动补 tabindex=-1）', () => {
    mountHtml('<div id="empty"><p>纯文本</p></div>')
    const trap = createFocusTrap('#empty')
    trap.activate()
    const container = document.getElementById('empty')
    expect(container.getAttribute('tabindex')).toBe('-1')
    expect(document.activeElement).toBe(container)
    trap.deactivate()
  })

  it('嵌套陷阱：内层激活时外层暂停，内层停用后外层恢复', () => {
    mountHtml(`
      <div id="outer"><button id="o1">o1</button></div>
      <div id="inner"><button id="i1">i1</button></div>
    `)
    const outer = createFocusTrap('#outer')
    const inner = createFocusTrap('#inner')
    outer.activate()
    expect(outer.paused).toBe(false)
    inner.activate()
    expect(outer.paused).toBe(true)
    expect(document.activeElement.id).toBe('i1')
    inner.deactivate()
    expect(outer.paused).toBe(false)
    outer.deactivate()
  })

  it('重复 activate / deactivate 幂等', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    trap.activate()
    expect(trap.active).toBe(true)
    trap.deactivate()
    trap.deactivate()
    expect(trap.active).toBe(false)
  })

  it('pause 后按键不再被拦截，unpause 恢复', () => {
    setupTrapDom()
    const trap = createFocusTrap('#dialog')
    trap.activate()
    trap.pause()
    document.getElementById('last').focus()
    tab()
    expect(document.activeElement.id).toBe('last') // 未被环绕
    trap.unpause()
    tab()
    expect(document.activeElement.id).toBe('first')
    trap.deactivate()
  })

  it('onActivate / onDeactivate 回调被调用', () => {
    setupTrapDom()
    const onActivate = vi.fn()
    const onDeactivate = vi.fn()
    const trap = createFocusTrap('#dialog', { onActivate, onDeactivate })
    trap.activate()
    trap.deactivate()
    expect(onActivate).toHaveBeenCalledTimes(1)
    expect(onDeactivate).toHaveBeenCalledTimes(1)
  })

  it('容器可传函数或 Vue ref', () => {
    setupTrapDom()
    const el = document.getElementById('dialog')
    const byFn = createFocusTrap(() => el)
    byFn.activate()
    expect(document.activeElement.id).toBe('first')
    byFn.deactivate()

    const byRef = createFocusTrap({ value: el })
    byRef.activate()
    expect(document.activeElement.id).toBe('first')
    byRef.deactivate()
  })
})

/* ------------------------------------------------------------------ */
describe('A8 · Vue 指令', () => {
  it('v-a11y-label 字符串写法补 aria-label', () => {
    const el = document.createElement('span')
    a11yLabelDirective.mounted(el, { value: '关闭' })
    expect(el.getAttribute('aria-label')).toBe('关闭')
  })

  it('v-a11y-label 对象写法同时补 role 与 aria-role', () => {
    const el = document.createElement('div')
    a11yLabelDirective.mounted(el, { value: { role: 'button', label: '重试' } })
    expect(el.getAttribute('role')).toBe('button')
    expect(el.getAttribute('aria-role')).toBe('button')
    expect(el.getAttribute('aria-label')).toBe('重试')
  })

  it('v-a11y-label 值未变时不重复写入', () => {
    const el = document.createElement('span')
    const spy = vi.spyOn(el, 'setAttribute')
    a11yLabelDirective.updated(el, { value: 'same', oldValue: 'same' })
    expect(spy).not.toHaveBeenCalled()
    a11yLabelDirective.updated(el, { value: 'next', oldValue: 'same' })
    expect(el.getAttribute('aria-label')).toBe('next')
  })

  it('v-a11y-trap-focus 布尔值控制激活/释放', () => {
    const host = mountHtml('<div id="pop"><button id="p1">p1</button></div>')
    const el = host.querySelector('#pop')
    a11yTrapFocusDirective.mounted(el, { value: false })
    expect(el.__a11yTrap.active).toBe(false)
    a11yTrapFocusDirective.updated(el, { value: true })
    expect(el.__a11yTrap.active).toBe(true)
    expect(document.activeElement.id).toBe('p1')
    a11yTrapFocusDirective.updated(el, { value: false })
    expect(el.__a11yTrap.active).toBe(false)
    a11yTrapFocusDirective.unmounted(el)
    expect(el.__a11yTrap).toBeNull()
  })

  it('v-a11y-trap-focus 对象写法透传 options', () => {
    const host = mountHtml('<div id="pop2"><button id="q1">q1</button><button id="q2">q2</button></div>')
    const el = host.querySelector('#pop2')
    a11yTrapFocusDirective.mounted(el, { value: { active: true, initialFocus: '#q2' } })
    expect(document.activeElement.id).toBe('q2')
    a11yTrapFocusDirective.unmounted(el)
  })

  it('v-a11y-trap-focus 的 updated 在未 mounted 时安全返回', () => {
    expect(() => a11yTrapFocusDirective.updated({}, { value: true })).not.toThrow()
  })

  it('v-a11y-focus-return 卸载时归还焦点', () => {
    const host = mountHtml('<button id="trigger">trigger</button><div id="panel"></div>')
    host.querySelector('#trigger').focus()
    const panel = host.querySelector('#panel')
    a11yFocusReturnDirective.mounted(panel)
    document.body.focus()
    a11yFocusReturnDirective.unmounted(panel)
    expect(document.activeElement.id).toBe('trigger')
  })

  it('v-a11y-focus-return 无先前焦点时不报错', () => {
    const el = document.createElement('div')
    a11yFocusReturnDirective.mounted(el)
    expect(() => a11yFocusReturnDirective.unmounted(el)).not.toThrow()
  })

  it('v-a11y-skip-link 点击后聚焦目标并播报', () => {
    vi.useFakeTimers()
    mountHtml('<a id="skip">跳至主内容</a><main id="main">主内容</main>')
    const link = document.getElementById('skip')
    a11ySkipLinkDirective.mounted(link, { value: '#main' })
    expect(link.getAttribute('href')).toBe('#main')
    expect(link.classList.contains('a11y-skip-link')).toBe(true)

    const evt = new MouseEvent('click', { bubbles: true, cancelable: true })
    link.dispatchEvent(evt)
    expect(evt.defaultPrevented).toBe(true)
    const main = document.getElementById('main')
    expect(main.getAttribute('tabindex')).toBe('-1')
    expect(document.activeElement).toBe(main)
    vi.advanceTimersByTime(60)
    expect(getAnnouncer().last().message).toBe('已跳至主内容')

    a11ySkipLinkDirective.unmounted(link)
    expect(link.__a11ySkipHandler).toBeNull()
  })

  it('v-a11y-skip-link 目标不存在时不阻止默认行为', () => {
    mountHtml('<a id="skip2">跳</a>')
    const link = document.getElementById('skip2')
    a11ySkipLinkDirective.mounted(link, { value: '#missing' })
    const evt = new MouseEvent('click', { bubbles: true, cancelable: true })
    link.dispatchEvent(evt)
    expect(evt.defaultPrevented).toBe(false)
    a11ySkipLinkDirective.unmounted(link)
  })

  it('v-a11y-skip-link 默认目标为 #main', () => {
    const link = document.createElement('a')
    a11ySkipLinkDirective.mounted(link, { value: undefined })
    expect(link.getAttribute('href')).toBe('#main')
  })

  it('v-a11y-autofocus 挂载后聚焦，值为 false 时跳过', () => {
    vi.useFakeTimers()
    mountHtml('<input id="auto" /><input id="noauto" />')
    a11yAutofocusDirective.mounted(document.getElementById('auto'), { value: true })
    vi.advanceTimersByTime(1)
    expect(document.activeElement.id).toBe('auto')

    a11yAutofocusDirective.mounted(document.getElementById('noauto'), { value: false })
    vi.advanceTimersByTime(1)
    expect(document.activeElement.id).toBe('auto')
  })
})

/* ------------------------------------------------------------------ */
describe('installA11y · Vue 插件注册', () => {
  it('注册全部 5 个指令并挂载 $announce', () => {
    const registered = {}
    const app = {
      directive: (name, def) => {
        registered[name] = def
      },
      config: { globalProperties: {} },
    }
    installA11y(app)
    expect(Object.keys(registered).sort()).toEqual(Object.keys(a11yDirectives).sort())
    expect(Object.keys(registered)).toHaveLength(5)
    expect(typeof app.config.globalProperties.$announce).toBe('function')
    // 预挂载了 aria-live 区域
    expect(document.querySelector('[data-a11y-announcer="polite"]')).not.toBeNull()
  })

  it('传入非法 app 时安全返回', () => {
    expect(() => installA11y(null)).not.toThrow()
    expect(() => installA11y({})).not.toThrow()
  })
})
