<!-- EmptyState.vue - Empty state component per U3 optimization -->
<!-- Reference: Vant Empty component https://vant-contrib.gitee.io/vant/#/zh-CN/v4/empty -->
<!-- OP-2 增强：新增重试入口（showRetry / #retry 插槽）与离线态提示，复用而非重建。 -->
<template>
  <div class="empty-state">
    <van-notice-bar
      v-if="offline"
      left-icon="warning-o"
      :text="t('emptyState.offline')"
      color="#e6770a"
      background="#fff7e6"
    />
    <van-empty v-show="show" :image="image" :description="description || t('emptyState.no_data')">
      <slot name="retry">
        <van-button
          v-if="showRetry"
          size="small"
          type="primary"
          round
          @click="$emit('retry')"
        >
          {{ retryText || t('emptyState.retry') }}
        </van-button>
      </slot>
    </van-empty>
  </div>
</template>

<script setup>
import { watch } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  show: { type: Boolean, default: true },
  image: { type: String, default: '' },
  description: { type: String, default: '' },
  showRetry: { type: Boolean, default: false },
  retryText: { type: String, default: '' },
  offline: { type: Boolean, default: false },
})

const emit = defineEmits(['click', 'retry'])

watch(
  () => props.show,
  (newVal) => {
    if (!newVal) emit('click')
  }
)
</script>

<style scoped>
.empty-state {
  padding: 40px 20px;
}
</style>
