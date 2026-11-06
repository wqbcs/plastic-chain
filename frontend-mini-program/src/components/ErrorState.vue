<!-- ErrorState.vue - OP-2 请求错误态（复用 Vant Empty + 重试入口） -->
<template>
  <van-empty v-show="show" :image="image" :description="description || t('errorState.state_message')" class="error-state">
    <slot name="retry">
      <van-button
        v-if="showRetry"
        size="small"
        type="primary"
        round
        :loading="loading"
        @click="$emit('retry')"
      >
        {{ retryText || t('errorState.retry') }}
      </van-button>
    </slot>
  </van-empty>
</template>

<script setup>
import { useSlots, watch } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  show: { type: Boolean, default: true },
  image: { type: String, default: 'network' },
  description: { type: String, default: '' },
  showRetry: { type: Boolean, default: true },
  retryText: { type: String, default: '' },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['click', 'retry'])
const slots = useSlots()

watch(
  () => props.show,
  (newVal) => {
    if (!newVal) emit('click')
  }
)
</script>

<style scoped>
.error-state {
  padding: 40px 20px;
}
</style>
