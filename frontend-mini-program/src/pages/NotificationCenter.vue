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
      <van-empty
        v-if="!store.loading && loadFailed"
        :description="t('notify.load_failed')"
      />
      <van-button
        v-if="!store.loading && loadFailed"
        size="small"
        plain
        type="primary"
        class="retry-btn"
        @click="load"
      >
        {{ t('common.retry') }}
      </van-button>
      <van-empty
        v-else-if="!store.loading && store.list.length === 0"
        :description="t('notify.empty')"
      />

      <van-cell-group v-else inset>
        <van-cell
          v-for="item in store.list"
          :key="item.id"
          :title="item.title"
          :border="false"
          :class="{ unread: !item.is_read }"
          clickable
          @click="onOpen(item)"
        >
          <template #icon>
            <view v-if="!item.is_read" class="dot" />
          </template>
          <template #right-icon>
            <!--
              实拍发现的缺陷：van-cell 的右侧容器默认 align-items: stretch，
              Tag 被拉成整行高的竖条，中文「回收单过期」还被挤成两行。
              Tag 必须自身不伸缩、单行显示、顶对齐。
            -->
            <van-tag class="event-tag" :type="tagType(item.event_type)" plain>
              {{ eventLabel(item.event_type) }}
            </van-tag>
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
import { eventLabelKey, eventTagType } from '@/utils/notificationLabel'

const router = useRouter()
const store = useNotificationStore()
const { t } = useI18nStore()
const refreshing = ref(false)
const loadFailed = ref(false)

async function load() {
  try {
    await store.loadList()
    loadFailed.value = false
  } catch (e) {
    // 仅在手里还没有数据时才切失败态；已有列表时刷新失败保留旧数据，只弹提示。
    if (!store.list.length) loadFailed.value = true
    showToast(t('notify.load_failed'))
  }
  store.refreshStats()
}

onMounted(load)

function onBack() {
  // 深链直开时历史栈可能为空，router.back() 无出口；沿用全局先例兜底回首页。
  if (router.options.history.state && router.options.history.state.back) {
    router.back()
  } else {
    router.push('/')
  }
}

async function onRefresh() {
  try {
    await store.loadList()
    await store.refreshStats()
    loadFailed.value = false
  } catch (e) {
    if (!store.list.length) loadFailed.value = true
    showToast(t('notify.load_failed'))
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
      /* 静默：本地先标记为已读，列表整体替换语义下下次刷新会以后端为准纠正 */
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

// 文案键与配色都在纯函数里（utils/notificationLabel），未知码一律回落「通知」，
// 不再把 RECYCLING_ORDER_EXPIRED 这类内部事件码原样丢给用户。
function eventLabel(type) {
  return t(eventLabelKey(type))
}
function tagType(type) {
  return eventTagType(type)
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
/* 通知行按「顶部对齐」排：标题一行、正文两行、时间一行，右侧 Tag 贴在首行右端。 */
.notify-page :deep(.van-cell) {
  align-items: flex-start;
}
.notify-page :deep(.van-cell__title) {
  align-self: flex-start;
}
.event-tag {
  flex: 0 0 auto;
  white-space: nowrap;
  margin-top: 2px;
  margin-left: 8px;
  font-size: 11px;
  line-height: 1.5;
  padding: 1px 6px;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--su-danger);
  margin-top: 7px;
  margin-right: 6px;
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

.retry-btn {
  margin: 0 auto;
  display: block;
}
</style>
