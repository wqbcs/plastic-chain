/**
 * v-debounce - 防抖指令
 *
 * 延迟执行函数，在指定时间内只执行最后一次
 * 参考：lodash debounce 实现
 */

function debounce(fn, delay) {
  let timer = null
  return function (...args) {
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => {
      fn.apply(this, args)
    }, delay)
  }
}

const directives = {}

directives.debounce = {
  mounted(el, binding) {
    const { value } = binding
    const delay = typeof value === 'number' ? value : 300
    const eventName = binding.arg || 'input'

    const debouncedFn = debounce((e) => {
      el.dispatchEvent(new CustomEvent(binding.expression || 'debounce', { detail: e }))
    }, delay)

    el.__debounceHandler = debouncedFn
    el.addEventListener(eventName, debouncedFn)
  },
  unmounted(el) {
    if (el.__debounceHandler) {
      el.removeEventListener(el.__debounceEvent || 'input', el.__debounceHandler)
      delete el.__debounceHandler
    }
  },
}

export default directives
