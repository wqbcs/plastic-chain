/**
 * useCountUp.test.js
 *
 * 守三件事——都是「数字滚动」最容易做错、又最不容易被肉眼抓到的地方：
 *   1) 首次渲染直接给终值（进来就滚像仪表盘自检，不是盖章）；
 *   2) 值真的变了才滚，滚的过程中每个中间帧都还是「从旧值到新值之间」；
 *   3) 没有 matchMedia / rAF 或用户要求减少动效时，降级成「直接终值」，
 *      结果与正常路径完全一致——只是少了过程。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { ref, nextTick, defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { useCountUp, canAnimate } from '@/utils/useCountUp'

// 一个最小的宿主组件：useCountUp 必须在组件上下文里跑（要 onUnmounted）
function hostFor(source, options) {
  const Host = defineComponent({
    setup() {
      const { shown } = useCountUp(source, options)
      return () => h('span', String(shown.value))
    }
  })
  return mount(Host)
}

describe('useCountUp', () => {
  let frames
  let rafQueue

  beforeEach(() => {
    frames = []
    rafQueue = new Map()
    let id = 1
    // 手摇 rAF：测试里必须能精确推进时间，否则断言全靠 sleep
    vi.stubGlobal('window', Object.assign(globalThis.window || {}, {
      requestAnimationFrame: (cb) => {
        const key = id++
        rafQueue.set(key, cb)
        return key
      },
      cancelAnimationFrame: (key) => rafQueue.delete(key),
      matchMedia: () => ({ matches: false })
    }))
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  function tick(ts) {
    const pending = Array.from(rafQueue.entries())
    rafQueue.clear()
    for (const [, cb] of pending) cb(ts)
  }

  it('首次渲染直接给终值，不滚', async () => {
    const source = ref(7.65)
    const wrapper = hostFor(source)
    await nextTick()
    expect(wrapper.text()).toBe('7.65')
    // 没有排任何一帧：说明首次没有启动动画
    expect(rafQueue.size).toBe(0)
  })

  it('值变化时滚过去，中间帧落在旧值与新值之间，末帧精确等于新值', async () => {
    const source = ref(2)
    const wrapper = hostFor(source, { duration: 400 })
    await nextTick()

    source.value = 10
    await nextTick()

    // 第 0 帧：起点附近，还没到 10
    tick(0)
    await nextTick()
    const first = Number(wrapper.text())
    expect(first).toBeGreaterThanOrEqual(2)
    expect(first).toBeLessThan(10)

    // 中段：严格夹在中间
    tick(200)
    await nextTick()
    const mid = Number(wrapper.text())
    expect(mid).toBeGreaterThan(first)
    expect(mid).toBeLessThan(10)

    // 收尾：精确落定，不留 9.9999
    tick(400)
    await nextTick()
    expect(Number(wrapper.text())).toBe(10)
    expect(rafQueue.size).toBe(0)
  })

  it('目标值没变就不重启动画（同一值重复下发不能抖一下）', async () => {
    const source = ref(5)
    const wrapper = hostFor(source)
    await nextTick()

    source.value = 5
    await nextTick()
    expect(rafQueue.size).toBe(0)
    expect(wrapper.text()).toBe('5')
  })

  it('没有 matchMedia 时降级为直接终值，结果与正常路径一致', async () => {
    vi.stubGlobal('window', { requestAnimationFrame: () => 1, cancelAnimationFrame: () => {} })
    expect(canAnimate()).toBe(false)

    const source = ref(1)
    const wrapper = hostFor(source)
    await nextTick()

    source.value = 9
    await nextTick()
    expect(wrapper.text()).toBe('9')
  })

  it('prefers-reduced-motion 为 reduce 时不播动画', async () => {
    vi.stubGlobal('window', Object.assign(globalThis.window, {
      matchMedia: () => ({ matches: true })
    }))
    expect(canAnimate()).toBe(false)

    const source = ref(0)
    const wrapper = hostFor(source)
    await nextTick()
    source.value = 50
    await nextTick()
    expect(wrapper.text()).toBe('50')
  })
})
