<template>
  <van-nav-bar title="通知中心" left-text="返回" left-arrow @click-left="onBack" safe-area-inset-top>
    <template #right>
      <van-button v-if="store.unreadCount > 0" size="small" type="primary" plain @click="onReadAll">
        全部已读
      </van-button>
    </template>
  </van-nav-bar>

  <view class="notify-page">
    <van-pull-refresh v-model="refreshing" @refresh="onRefresh">
      <van-empty v-if="!store.loading && store.list.length === 0" description="暂无通知" />

      <van-cell-group v-else inset>
        <van-cell
          v-for="item in store.list"
          :key="item.id"
          :title="item.title"
          :label="formatBody(item)"
          :border="false"
          :class="{ unread: !item.is_read }"
          clickable
          @click="onOpen(item)"
        >
          <template #icon>
            <view v-if="!item.is_read" class="dot" />
          </template>
          <template #right-icon>
            <van-tag :type="tagType(item.event_type)" plain>{{ eventLabel(item.event_type) }}</van-tag>
          </template>
          <template #label>
            <view class="cell-label">
              <text class="body">{{ formatBody(item) }}</text>
              <text class="time">{{ formatTime(item.created_at) }}</text>
            </view>
          </template>
        </van-cell>
      </van-cell-group>

      <van-loading v-if="store.loading" class="center-loading" />
    </van-pull-refresh>

    <van-button class="sub-entry" size="small" plain type="default" @click="goSettings">
      通知订阅设置
    </van-button>
  </view>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { useNotificationStore } from '@/store/notification'
import { markNotificationRead, markAllNotificationsRead } from '@/api/notification'

const router = useRouter()
const store = useNotificationStore()
const refreshing = ref(false)

const EVENT_LABELS = {
  deposit_success: '投递成功',
  points_credited: '积分到账',
  rank_changed: '排名变化',
  contest_start: '赛事开始',
  verify_pass: '核验通过',
  issue_reported: '异常上报',
}

onMounted(() => {
  store.loadList().catch(() => Toast('加载失败'))
  store.refreshStats()
})

function onBack() {
  router.back()
}

async function onRefresh() {
  try {
    await store.loadList()
    await store.refreshStats()
  } finally {
    refreshing.value = false
  }
}

async function onOpen(item) {
  if (!item.is_read) {
    try {
      await markNotificationRead(item.id)
      store.applyRead([item.id])
    } catch (e) {
      /* 静默：本地先标记为已读，后端失败下次刷新纠正 */
      store.applyRead([item.id])
    }
  }
  // 关联业务跳转（如回收订单详情），本波先 toast 摘要
  if (item.body) Toast(item.body)
}

async function onReadAll() {
  try {
    await markAllNotificationsRead()
    store.applyReadAll()
    Toast('已全部标为已读')
  } catch (e) {
    Toast('操作失败')
  }
}

function goSettings() {
  router.push('/notification-settings')
}

function eventLabel(type) {
  return EVENT_LABELS[type] || type || '通知'
}
function tagType(type) {
  if (type === 'contest_start' || type === 'rank_changed') return 'warning'
  if (type === 'verify_pass' || type === 'points_credited') return 'success'
  return 'primary'
}
function formatBody(item) {
  return item.body || ''
}
function formatTime(ts) {
  if (!ts) return ''
  const d = new Date(ts)
  if (isNaN(d.getTime())) return ''
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
</script>

<style scoped>
.notify-page {
  min-height: 100vh;
  background: #f7f8fa;
  padding-bottom: 80rpx;
}
.dot {
  width: 14rpx;
  height: 14rpx;
  border-radius: 50%;
  background: #ee0a24;
  margin-right: 12rpx;
  align-self: center;
}
.unread {
  background: #fff7f8;
}
.cell-label {
  display: flex;
  flex-direction: column;
}
.cell-label .body {
  font-size: 24rpx;
  color: #646566;
  margin-bottom: 6rpx;
}
.cell-label .time {
  font-size: 20rpx;
  color: #c8c9cc;
}
.center-loading {
  display: flex;
  justify-content: center;
  padding: 40rpx 0;
}
.sub-entry {
  margin: 32rpx auto;
  display: block;
  width: 60%;
}
</style>
