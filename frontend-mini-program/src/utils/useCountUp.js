/**
 * useCountUp —— 数字「走」到新值。
 *
 * 判断依据（来自灵光对塑链动效的裁定）：这个产品的动效语言是「盖章感」——
 * 稳、短、不飘不弹。它点名只该动三处，其中一处就是「进度类数字的变化」：
 * 「这个产品的数字都可复算，让数字从旧值走到新值，是把『可复算』变成可感知。
 * 只动数字本身，不动卡片。」
 *
 * 三条自我约束：
 *   1. 首次渲染直接给终值，不滚。进来就滚数字，读起来像仪表盘自检，不是盖章。
 *      只有「值真的变了」才滚——领奖后余额、刷新后的进度。
 *   2. 只改文本，不碰布局属性；400ms 内约 24 帧，低端机成本可忽略。
 *   3. 拿不到 matchMedia / rAF（jsdom、老 WebView）或用户要求减少动效时，
 *      直接设终值 —— 降级路径必须和正常路径同一个结果，只是少了过程。
 */
import { ref, watch, onUnmounted } from 'vue'

const DEFAULT_DURATION = 400

/** 缓动：快出缓停，没有回弹。与全站 motion token 的 cubic-bezier(0.2,0,0.2,1) 一致。 */
function easeOutQuart(t) {
  return 1 - Math.pow(1 - t, 3)
}

export function canAnimate() {
  if (typeof window === 'undefined') return false
  if (typeof window.requestAnimationFrame !== 'function') return false
  if (typeof window.matchMedia !== 'function') return false
  try {
    return !window.matchMedia('(prefers-reduced-motion: reduce)').matches
  } catch {
    return false
  }
}

/**
 * @param {import('vue').Ref<number>|import('vue').ComputedRef<number>} source 目标值
 * @param {{duration?: number}} [options]
 * @returns {{shown: import('vue').Ref<number>}}
 */
export function useCountUp(source, options = {}) {
  const duration = Number(options.duration) > 0 ? Number(options.duration) : DEFAULT_DURATION
  const shown = ref(Number(source.value) || 0)
  let raf = 0
  let from = shown.value
  let to = shown.value
  let startedAt = null

  function step(now) {
    if (startedAt === null) startedAt = now
    const p = Math.min(1, (now - startedAt) / duration)
    const eased = easeOutQuart(p)
    // 保留三位：进度行按一位小数显示，三位足够避免中间帧出现 4.5999999
    shown.value = Math.round((from + (to - from) * eased) * 1000) / 1000
    if (p < 1) {
      raf = window.requestAnimationFrame(step)
    } else {
      shown.value = to
      raf = 0
    }
  }

  watch(source, (next) => {
    const target = Number(next) || 0
    if (target === to) return
    if (!canAnimate()) {
      shown.value = target
      to = target
      return
    }
    from = Number(shown.value) || 0
    to = target
    startedAt = null
    if (raf) window.cancelAnimationFrame(raf)
    raf = window.requestAnimationFrame(step)
  })

  onUnmounted(() => {
    if (raf && typeof window !== 'undefined') window.cancelAnimationFrame(raf)
    raf = 0
  })

  return { shown }
}
