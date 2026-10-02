<!-- OfflineTip.vue - OP-2 离线提示条（网络断开时显示） -->
<template>
  <van-notice-bar
    v-if="show"
    left-icon="warning-o"
    :text="message"
    color="#e6770a"
    background="#fff7e6"
    class="offline-tip"
  />
</template>

<script setup>
defineProps({
  show: { type: Boolean, default: false },
  message: { type: String, default: '网络已断开，正在尝试恢复连接…' },
})
</script>

<style scoped>
.offline-tip {
  margin-bottom: 8px;
}
</style>
