/**
 * v-throttle - 节流指令
 *
 * 限制函数在指定时间内只执行一次
 * 参考：lodash throttle 实现
 */

function throttle(fn, delay) {
  let lastCall = 0
  return function (...args) {
    const now = Date.now()
    const remaining = delay - (now - lastCall)
    if (remaining <= 0) {
      lastCall = now
      fn.apply(this, args)
    }
  }
}

const directives = {}

directives.throttle = {
  mounted(el, binding) {
    const { value } = binding
    const delay = typeof value === 'number' ? value : 300
    const eventName = binding.arg || 'scroll'

    const throttledFn = throttle((e) => {
      el.dispatchEvent(new CustomEvent(binding.expression || 'throttle', { detail: e }))
    }, delay)

    el.__throttleHandler = throttledFn
    el.addEventListener(eventName, throttledFn)
  },
  unmounted(el) {
    if (el.__throttleHandler) {
      el.removeEventListener(el.__throttleEvent || 'scroll', el.__throttleHandler)
      delete el.__throttleHandler
    }
  },
}

export default directives
