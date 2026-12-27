<template>
  <div class="error-boundary" :class="{ 'is-error': !!currentError }">
    <slot v-if="!currentError" />
    <!-- UX-6: role="alert" 隐含 aria-live="assertive"，错误会立刻打断读屏当前播报 -->
    <div v-else class="error-panel" role="alert" aria-role="alert" aria-atomic="true">
      <!-- 装饰性图标对辅助技术隐藏，避免读出无意义的字形名 -->
      <van-icon
        v-if="showIcon"
        name="warning-o"
        class="error-icon"
        aria-hidden="true"
      />
      <p class="error-message">{{ displayMessage }}</p>
      <button
        type="button"
        class="error-retry"
        :aria-label="`${displayRetry}：${displayMessage}`"
        aria-role="button"
        @click="handleRetry"
      >
        {{ displayRetry }}
      </button>
    </div>
  </div>
</template>

<script setup>
/**
 * ErrorBoundary - 轻量错误边界组件（无白屏兜底）
 * 两种用法：
 *   1. 受控：父组件通过 :error 传入错误对象，出错时显示错误面板。
 *   2. 自动捕获：通过 onErrorCaptured 捕获子组件渲染/生命周期异常。
 * 点击「重试」触发 retry 事件，并清空内部捕获的错误。
 */
import { ref, computed, onErrorCaptured } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  // 受控用法：页面既可能传 Error 对象（真的抛了异常），也可能传已经翻好的**字符串**
  // （`error.value = userFacingError(...)`）。两种都要认，见 displayMessage。
  error: {
    type: [Object, String],
    default: null
  },
  message: {
    type: String,
    default: ''
  },
  retryText: {
    type: String,
    default: ''
  },
  showIcon: {
    type: Boolean,
    default: true
  }
})

/**
 * 面板上那句话。
 *
 * 历史坑：早前这里只读 `message` prop，把 `:error="error"` 里的字符串当成单纯的
 * 「出错了」开关 —— 于是 16 个页面辛苦翻译好的失败原因（「服务暂时不可用」「连不上网络」）
 * 被默默丢掉，用户永远只看到一句「出错了，请点击重试」。
 * 现在：message > error 字符串 > 兜底文案。传 Error 对象时仍走兜底（异常原文不该给用户看）。
 */
const displayMessage = computed(() => {
  if (props.message) return props.message
  if (typeof props.error === 'string' && props.error.trim()) return props.error.trim()
  return t('errorState.boundary_message')
})
const displayRetry = computed(() => props.retryText || t('errorState.retry'))

const emit = defineEmits(['retry'])

const internalError = ref(null)

onErrorCaptured((err) => {
  internalError.value = err
  // 阻止错误继续向上冒泡，避免整页崩溃
  return false
})

const currentError = computed(() => props.error || internalError.value)

function handleRetry() {
  internalError.value = null
  emit('retry')
}
</script>

<style scoped>
.error-boundary {
  width: 100%;
}
.error-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 32px 20px;
  text-align: center;
  background: #fff;
  border-radius: 12px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}
.error-icon {
  font-size: 40px;
  /* UX-6: #f44336 on #fff 仅 3.68:1，提升至 #c62828 = 5.62:1（WCAG 1.4.3） */
  color: #c62828;
  margin-bottom: 12px;
}
.error-message {
  font-size: 14px;
  /* UX-6: #757575 在浅底上 4.23:1 不达标，提升至 #616161 = 6.19:1（白底） */
  color: #616161;
  margin: 0 0 16px;
  line-height: 1.5;
}
.error-retry {
  border: none;
  border-radius: 22px;
  /* UX-6: 触控目标 ≥ 44×44px（国标基本级 / WCAG 2.5.5） */
  min-height: 44px;
  min-width: 88px;
  padding: 10px 28px;
  font-size: 14px;
  color: #fff;
  /* UX-6: 白字 on #4caf50 仅 2.78:1，提升至 #2e7d32 = 5.13:1 */
  background: #2e7d32;
  cursor: pointer;
}
.error-retry:active {
  opacity: 0.85;
}
.error-retry:focus-visible {
  outline: 3px solid #ffb300;
  outline-offset: 2px;
}
</style>
