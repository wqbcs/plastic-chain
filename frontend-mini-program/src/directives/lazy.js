/**
 * v-lazy - 图片懒加载指令（Intersection Observer API）
 *
 * 参考：vue-lazyload 最佳实践
 * - 使用 Intersection Observer 实现高效懒加载
 * - 支持占位图、错误处理、滚动优化
 * - 兼容小程序和 Web 环境
 */

const directives = {}

/**
 * 创建 Intersection Observer
 */
function createObserver(options = {}) {
  const {
    root = null,
    rootMargin = '0px',
    threshold = 0.1,
  } = options

  if (typeof IntersectionObserver === 'undefined') {
    return null
  }

  return new IntersectionObserver((entries) => {
    entries.forEach((entry) => {
      if (entry.isIntersecting) {
        const el = entry.target
        const handler = el.__lazyLoadHandler
        if (handler) {
          handler()
          observer.unobserve(el)
        }
      }
    })
  }, { root, rootMargin, threshold })
}

/**
 * 加载图片
 */
function loadImage(src, el, placeholder) {
  const img = new Image()

  img.onload = () => {
    el.style.backgroundImage = `url(${src})`
    el.classList.add('lazy-loaded')
    el.removeAttribute('data-src')
    if (placeholder) {
      el.classList.remove('lazy-placeholder')
    }
  }

  img.onerror = () => {
    el.classList.add('lazy-error')
    el.removeAttribute('data-src')
  }

  img.src = src
}

/**
 * v-lazy 指令绑定
 */
function bind(el, binding, vnode) {
  const { value } = binding
  const src = value?.src || value
  const placeholder = value?.placeholder

  if (!src) return

  el.setAttribute('data-src', src)
  el.style.backgroundSize = 'cover'
  el.style.backgroundPosition = 'center'

  if (placeholder) {
    el.style.backgroundImage = `url(${placeholder})`
    el.classList.add('lazy-placeholder')
  } else {
    el.classList.add('lazy-placeholder')
  }

  const observer = createObserver()
  if (observer) {
    el.__lazyLoadHandler = () => loadImage(src, el, placeholder)
    observer.observe(el)
  } else {
    // 降级：直接加载
    loadImage(src, el, placeholder)
  }
}

/**
 * v-lazy 指令更新
 */
function update(el, binding) {
  const { value } = binding
  const src = value?.src || value
  const placeholder = value?.placeholder

  if (!src) return

  el.setAttribute('data-src', src)

  // 取消之前的 observer
  if (el.__lazyLoadObserver) {
    el.__lazyLoadObserver.unobserve(el)
  }

  const observer = createObserver()
  if (observer) {
    el.__lazyLoadHandler = () => loadImage(src, el, placeholder)
    el.__lazyLoadObserver = observer
    observer.observe(el)
  } else {
    loadImage(src, el, placeholder)
  }
}

/**
 * v-lazy 指令解绑
 */
function unbind(el) {
  if (el.__lazyLoadObserver) {
    el.__lazyLoadObserver.disconnect()
  }
  el.removeAttribute('data-src')
  el.classList.remove('lazy-loaded', 'lazy-error', 'lazy-placeholder')
  el.style.backgroundImage = ''
}

directives.lazy = {
  bind,
  update,
  unbind,
}

export default directives
