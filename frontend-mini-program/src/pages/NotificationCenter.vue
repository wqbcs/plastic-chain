<template>
  <van-nav-bar :title="t('notify.title')" :left-text="t('notify.back')" left-arrow @click-left="onBack" safe-area-inset-top>
    <template #right>
      <van-button v-if="store.unreadCount > 0" size="small" type="primary" plain @click="onReadAll">
        {{ t('notify.read_all') }}
      </van-button>
    </template>
  </van-nav-bar>

  <view class="notify-page">
    <van-pull-refresh v-model="refreshing" @refresh="onRefresh">
      <van-empty v-if="!store.loading && store.list.length === 0" :description="t('notify.empty')" />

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
      {{ t('notify.settings_entry') }}
    </van-button>
  </view>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useNotificationStore } from '@/store/notification'
import { markNotificationRead, markAllNotificationsRead } from '@/api/notification'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const store = useNotificationStore()
const { t } = useI18nStore()
const refreshing = ref(false)

// 与服务端 NotificationEventCatalog 对齐：真实会投递的用户事件只有这 3 类
const EVENT_LABELS = {
  verify_pass: 'notify.event_verify_pass',
  streak_unlock: 'notify.event_streak_unlock',
  planet_unlock: 'notify.event_planet_unlock',
}

onMounted(() => {
  store.loadList().catch(() => showToast(t('notify.load_failed')))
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
  if (item.body) showToast(item.body)
}

async function onReadAll() {
  try {
    await markAllNotificationsRead()
    store.applyReadAll()
    showToast(t('notify.all_read'))
  } catch (e) {
    showToast(t('notify.op_failed'))
  }
}

function goSettings() {
  router.push('/notification-settings')
}

function eventLabel(type) {
  return EVENT_LABELS[type] ? t(EVENT_LABELS[type]) : (type || t('notify.generic'))
}
function tagType(type) {
  if (type === 'streak_unlock') return 'warning'
  if (type === 'verify_pass') return 'success'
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
  background: var(--su-ground);
  padding-bottom: 40px;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--su-danger);
  margin-right: 6px;
  align-self: center;
}
.unread {
  background: rgba(198, 40, 40, 0.06);
}
.cell-label {
  display: flex;
  flex-direction: column;
}
.cell-label .body {
  font-size: 12px;
  color: var(--su-text-2);
  margin-bottom: 4px;
}
.cell-label .time {
  font-size: 11px;
  color: var(--su-text-3);
}
.center-loading {
  display: flex;
  justify-content: center;
  padding: 20px 0;
}
.sub-entry {
  margin: 16px auto;
  display: block;
  width: 60%;
}
</style>
