<!-- ThrottledScroll.vue - 节流滚动组件 -->
<!-- 参考：lodash throttle 最佳实践 -->

<template>
  <div ref="scrollContainer" class="throttled-scroll-container">
    <slot />
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'

const props = defineProps({
  throttleMs: {
    type: Number,
    default: 100
  },
  direction: {
    type: String,
    default: 'vertical', // 'vertical' | 'horizontal'
  },
  threshold: {
    type: Number,
    default: 0
  }
})

const emit = defineEmits(['scroll', 'reachBottom', 'reachTop'])

const scrollContainer = ref(null)
let throttleTimer = null
let lastScrollTop = 0
let lastScrollLeft = 0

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

const throttledScrollHandler = throttle((e) => {
  const container = e.target
  const scrollTop = container.scrollTop
  const scrollLeft = container.scrollLeft

  // 触发 scroll 事件
  emit('scroll', {
    scrollTop,
    scrollLeft,
    isAtTop: scrollTop <= props.threshold,
    isAtBottom: scrollTop + container.clientHeight >= container.scrollHeight - props.threshold,
  })

  // 触底检测
  if (scrollTop - lastScrollTop > 0 && scrollTop + container.clientHeight >= container.scrollHeight - props.threshold) {
    emit('reachBottom')
  }

  // 触顶检测
  if (lastScrollTop - scrollTop > 0 && scrollTop <= props.threshold) {
    emit('reachTop')
  }

  lastScrollTop = scrollTop
  lastScrollLeft = scrollLeft
}, props.throttleMs)

onMounted(() => {
  if (scrollContainer.value) {
    scrollContainer.value.addEventListener('scroll', throttledScrollHandler, { passive: true })
  }
})

onUnmounted(() => {
  if (scrollContainer.value) {
    scrollContainer.value.removeEventListener('scroll', throttledScrollHandler)
  }
  if (throttleTimer) {
    clearTimeout(throttleTimer)
  }
})

defineExpose({
  scrollTo: (top, left) => {
    if (scrollContainer.value) {
      scrollContainer.value.scrollTo({ top, left, behavior: 'smooth' })
    }
  },
  getScrollPosition: () => {
    if (scrollContainer.value) {
      return {
        top: scrollContainer.value.scrollTop,
        left: scrollContainer.value.scrollLeft,
      }
    }
    return { top: 0, left: 0 }
  }
})
</script>

<style scoped>
.throttled-scroll-container {
  overflow: auto;
  -webkit-overflow-scrolling: touch;
}

.throttled-scroll-container.vertical {
  overflow-y: auto;
  overflow-x: hidden;
}

.throttled-scroll-container.horizontal {
  overflow-x: auto;
  overflow-y: hidden;
}
</style>
