<!-- RetryButton.vue - OP-2 通用重试按钮（带 loading 态） -->
<template>
  <van-button
    class="retry-button"
    :type="type"
    :size="size"
    :loading="loading"
    :disabled="disabled"
    :round="round"
    :aria-label="computedLabel"
    aria-role="button"
    :aria-busy="loading ? 'true' : 'false'"
    :aria-disabled="disabled ? 'true' : 'false'"
    @click="$emit('click')"
  >
    <slot>{{ text || t('errorState.retry') }}</slot>
  </van-button>
</template>

<script setup>
/**
 * OP-2 通用重试按钮。
 * UX-6 无障碍加固：
 *  - loading 时用 aria-busy 告知读屏「处理中」，否则用户只看到不变的按钮；
 *  - 允许通过 label 传入更具语境的无障碍名称（如「重试：加载积分明细」），
 *    避免整页出现一堆同名的「重试」按钮；
 *  - 触控目标 ≥ 44×44px（国标基本级 / WCAG 2.5.5）。
 */
import { computed } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  loading: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  text: { type: String, default: '' },
  type: { type: String, default: 'primary' },
  size: { type: String, default: 'small' },
  round: { type: Boolean, default: true },
  /** 无障碍名称；不传则回落到 text，loading 时自动加「，加载中」 */
  label: { type: String, default: '' },
})

defineEmits(['click'])

const computedLabel = computed(() => {
  const base = props.label || props.text || t('errorState.retry')
  return props.loading ? `${base}${t('errorState.loading_suffix')}` : base
})
</script>

<style scoped>
/* UX-6: 触控目标 ≥ 44×44px。Vant small 尺寸默认 32px 高度不达标。 */
.retry-button {
  min-height: 44px;
  min-width: 44px;
}
.retry-button:focus-visible {
  outline: 3px solid #ffb300;
  outline-offset: 2px;
}
</style>
