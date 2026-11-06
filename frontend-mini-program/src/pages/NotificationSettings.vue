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

    <van-empty v-if="loadError" description="订阅目录加载失败，请稍后重试" />
    <van-empty v-else-if="!types.length" description="暂无可订阅的通知类型" />

    <van-cell-group inset title="说明" class="note">
      <van-cell title="订阅偏好仅保存在本机；服务端按偏好过滤推送暂未开放。" />
      <van-cell title="换设备需重新设置。" />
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
const loadError = ref(false)

onMounted(async () => {
  const settings = await store.loadSettings()
  if (!settings || !Array.isArray(settings.types)) {
    // 不伪造默认目录：目录必须来自服务端，否则会展示「永远不会到达的通知」。
    loadError.value = true
    return
  }
  types.value = settings.types
})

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
