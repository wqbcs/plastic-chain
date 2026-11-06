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
      <van-cell title="订阅偏好保存到账号，换设备自动同步。" />
      <van-cell title="关闭后，服务端不再投递该类通知。" />
    </van-cell-group>
  </view>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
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

async function onToggle(type, val) {
  try {
    await store.toggleSubscription(type, val)
  } catch (e) {
    // 保存失败时 store 已回滚本地值，这里只需如实提示。
    Toast('保存失败，请稍后重试')
  }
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
