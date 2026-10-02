<template>
  <van-nav-bar title="通知订阅" left-text="返回" left-arrow @click-left="onBack" safe-area-inset-top />

  <view class="settings-page">
    <van-cell-group inset title="选择接收的通知类型">
      <van-cell
        v-for="t in types"
        :key="t.event_type"
        :title="t.label"
        :border="false"
      >
        <template #right-icon>
          <van-switch
            :model-value="isOn(t.event_type)"
            size="20"
            @change="(v) => onToggle(t.event_type, v)"
          />
        </template>
      </van-cell>
    </van-cell-group>

    <van-cell-group inset title="说明" class="note">
      <van-cell title="订阅偏好保存于本机，换设备需重新设置（P2 将支持云端同步）。" />
    </van-cell-group>
  </view>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useNotificationStore } from '@/store/notification'

const router = useRouter()
const store = useNotificationStore()
const types = ref([])

onMounted(async () => {
  const settings = await store.loadSettings()
  types.value = (settings && settings.types) || defaultTypes()
})

function defaultTypes() {
  return [
    { event_type: 'deposit_success', label: '投递成功' },
    { event_type: 'points_credited', label: '积分到账' },
    { event_type: 'rank_changed', label: '排名变化' },
    { event_type: 'contest_start', label: '赛事开始' },
    { event_type: 'verify_pass', label: '核验通过' },
    { event_type: 'issue_reported', label: '异常上报' },
  ]
}

function isOn(type) {
  if (store.subscriptions && type in store.subscriptions) {
    return store.subscriptions[type]
  }
  return true // 默认开启
}

function onToggle(type, val) {
  store.toggleSubscription(type, val)
}

function onBack() {
  router.back()
}
</script>

<style scoped>
.settings-page {
  min-height: 100vh;
  background: #f7f8fa;
  padding-top: 20rpx;
}
.note {
  margin-top: 24rpx;
}
</style>
