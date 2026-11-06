<!-- OfflineTip.vue - OP-2 离线提示条（网络断开时显示） -->
<template>
  <van-notice-bar
    v-if="show"
    left-icon="warning-o"
    :text="message || t('errorState.offline_recovering')"
    color="#e6770a"
    background="#fff7e6"
    class="offline-tip"
  />
</template>

<script setup>
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

defineProps({
  show: { type: Boolean, default: false },
  message: { type: String, default: '' },
})
</script>

<style scoped>
.offline-tip {
  margin-bottom: 8px;
}
</style>
