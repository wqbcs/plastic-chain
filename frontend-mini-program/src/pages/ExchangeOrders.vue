<template>
  <van-nav-bar
    :title="t('mall.orders.title')"
    :left-text="t('common.back')"
    left-arrow
    :border="false"
    fixed
    @click-left="goBack"
  />

  <view class="page-container">
    <ErrorBoundary :error="error" @retry="load()">
      <SkeletonLoader :loading="loading" :row="5">
        <view class="orders-list">
          <view v-for="order in orders" :key="order.id" class="order-card">
            <view class="order-body">
              <van-image
                v-if="order.item_image_url"
                :src="order.item_image_url"
                fit="cover"
                class="order-image"
              />
              <view v-else class="order-image order-image--empty">{{ t('mall.orders.no_image') }}</view>

              <view class="order-main">
                <view class="order-head">
                  <view class="order-name">{{ order.item_name }}</view>
                  <view :class="['order-status', statusClass(order.status)]">{{ statusLabel(order.status) }}</view>
                </view>

                <view class="order-row">
                  <span class="row-label">{{ t('mall.order_no') }}</span>
                  <span class="row-value">{{ order.order_no }}</span>
                </view>
                <view class="order-row">
                  <span class="row-value">{{ t('mall.orders.quantity', { n: order.quantity }) }}</span>
                </view>
                <view class="order-row">
                  <span class="row-label">{{ t('mall.required_points') }}</span>
                  <span class="row-value">{{ t('mall.orders.points_spent', { points: order.total_points }) }}</span>
                </view>
                <view v-if="order.pickup_point_name" class="order-row">
                  <span class="row-label">{{ t('mall.pickup_point') }}</span>
                  <span class="row-value">{{ order.pickup_point_name }}</span>
                </view>
                <view class="order-row">
                  <span class="row-label">{{ t('mall.orders.created_at', { date: formatTime(order.created_at) }) }}</span>
                </view>
              </view>
            </view>

            <!-- PENDING：自提码 + 自提指引 -->
            <view v-if="order.status === 'PENDING'" class="pickup-box">
              <view class="pickup-code">{{ order.self_pickup_code }}</view>
              <view v-if="order.pickup_expiry_at" class="pickup-guide">
                {{ t('mall.orders.pickup_guide', { date: formatTime(order.pickup_expiry_at) }) }}
              </view>
            </view>

            <!-- COMPLETED：完成时间；CANCELLED：已退回提示 -->
            <view v-else-if="order.status === 'COMPLETED'" class="order-note">
              {{ t('mall.orders.completed_hint', { date: formatTime(order.completed_at) }) }}
            </view>
            <view v-else-if="order.status === 'CANCELLED'" class="order-note">
              {{ t('mall.orders.cancelled_hint') }}
            </view>

            <!-- 失败提示：按后端语义区分 409 / 404，不写成「网络错误」 -->
            <view v-if="cancelError && cancelError.orderId === order.id" class="order-error">
              {{ cancelError.message }}
            </view>

            <van-button
              v-if="order.status === 'PENDING'"
              class="cancel-btn"
              size="small"
              plain
              round
              type="danger"
              :loading="cancellingId === order.id"
              @click="onCancel(order)"
            >
              {{ t('mall.orders.cancel') }}
            </van-button>
          </view>

          <van-empty
            v-if="!loading && orders.length === 0"
            class="orders-empty"
          >
            <div class="empty-desc">{{ t('mall.orders.empty') }}</div>
            <van-button round type="primary" size="small" class="empty-cta" @click="goMall">
              {{ t('mall.orders.go_mall') }}
            </van-button>
          </van-empty>

          <van-button
            v-if="hasMore"
            class="load-more"
            block
            round
            plain
            :loading="loadingMore"
            @click="loadMore"
          >
            {{ t('mall.orders.load_more') }}
          </van-button>
        </view>
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
/**
 * 我的兑换订单（C 端）。
 *
 * 直接消费后端列表返回的展示字段（item_name / item_image_url / pickup_point_name /
 * supply_type），不再逐单调用 GET /exchange-items/:id 解析名称，避免 N+1 与
 * 「商品 #id」退路。
 *
 * 分页契约：page 从 1 起，page_size 固定 20；响应 pagination.has_more 为真时
 * 展示「加载更多」，下一页追加而不是替换。积分沿用 total_points（后端不提供
 * points_spent，二者恒等）。
 */
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showConfirmDialog, showToast } from 'vant'
import api from '@/api'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const PAGE_SIZE = 20

const router = useRouter()
const { t } = useI18nStore()
const goMall = () => router.push('/mall')

const loading = ref(false)
const loadingMore = ref(false)
const error = ref(null)
const orders = ref([])
const page = ref(1)
const hasMore = ref(false)
const cancellingId = ref(null)
const cancelError = ref(null)

async function load(reset = true) {
  const targetPage = reset ? 1 : page.value + 1
  if (reset) {
    loading.value = true
    error.value = null
  } else {
    loadingMore.value = true
  }

  try {
    const res = await api.listExchangeOrders({ page: targetPage, page_size: PAGE_SIZE })
    const list = Array.isArray(res && res.items) ? res.items : []
    orders.value = reset ? list : [...orders.value, ...list]
    page.value = targetPage
    hasMore.value = Boolean(res && res.pagination && res.pagination.has_more)
  } catch (e) {
    // 仅在手里还没有数据时才切错误面板；已有列表刷新失败保留旧数据，只弹提示。
    if (reset && !orders.value.length) {
      error.value = e
    } else {
      showToast(t('mall.orders.load_failed'))
    }
    captureError(e, { page: 'ExchangeOrders', phase: reset ? 'list' : 'load-more' })
  } finally {
    loading.value = false
    loadingMore.value = false
  }
}

function loadMore() {
  if (loadingMore.value) return
  load(false)
}

function statusLabel(status) {
  const map = {
    PENDING: t('mall.orders.status_pending'),
    COMPLETED: t('mall.orders.status_completed'),
    CANCELLED: t('mall.orders.status_cancelled'),
  }
  return map[status] || t('mall.orders.status_unknown')
}

function statusClass(status) {
  return {
    PENDING: 'is-pending',
    COMPLETED: 'is-completed',
    CANCELLED: 'is-cancelled',
  }[status] || ''
}

function formatTime(value) {
  if (!value) return '-'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleString()
}

async function onCancel(order) {
  try {
    await showConfirmDialog({
      title: t('mall.orders.cancel_confirm_title'),
      message: t('mall.orders.cancel_confirm_message', { points: order.total_points }),
      confirmButtonText: t('mall.orders.cancel'),
      cancelButtonText: t('common.cancel'),
    })
  } catch (e) {
    return // 用户点了「取消」，不发起请求
  }

  cancellingId.value = order.id
  cancelError.value = null
  try {
    const res = await api.cancelExchangeOrder(order.id)
    const points = Number((res && res.points_refunded) || order.total_points)
    showToast(t('mall.orders.cancel_success', { points }))
    await load()
  } catch (e) {
    const status = e && e.response && e.response.status
    let message = t('mall.orders.cancel_failed')
    if (status === 409) message = t('mall.orders.cancel_conflict')
    else if (status === 404) message = t('mall.orders.cancel_not_found')
    cancelError.value = { orderId: order.id, message }
    showToast(message)
    captureError(e, { page: 'ExchangeOrders', phase: 'cancel', status })
  } finally {
    cancellingId.value = null
  }
}

function goBack() {
  // 深链直开时历史栈可能为空，router.back() 无出口；沿用全局先例兜底回首页。
  if (router.options.history.state && router.options.history.state.back) {
    router.back()
  } else {
    router.push('/')
  }
}

onMounted(() => load())
</script>

<style scoped>
.page-container {
  min-height: 100vh;
  padding: 56px 12px 24px;
  background: var(--su-ground);
}
.orders-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.order-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 16px;
  box-shadow: var(--su-shadow);
}
.order-body {
  display: flex;
  gap: 14px;
}
.order-image {
  width: 76px;
  height: 76px;
  flex: 0 0 76px;
  border-radius: var(--su-radius-icon);
  overflow: hidden;
}
.order-image--empty {
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--su-line);
  color: var(--su-text-3);
  font-size: 12px;
  text-align: center;
}
.order-main {
  flex: 1;
  min-width: 0;
}
.order-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}
.order-name {
  flex: 1;
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
.order-status {
  font-size: 12px;
  font-weight: 600;
  padding: 3px 10px;
  border-radius: 10px;
  white-space: nowrap;
}
.order-status.is-pending {
  color: var(--su-accent);
  background: rgba(224, 163, 60, 0.14);
}
.order-status.is-completed {
  color: var(--su-primary);
  background: var(--su-primary-tint);
}
.order-status.is-cancelled {
  color: var(--su-text-3);
  background: var(--su-ground);
}
.order-row {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  font-size: 12px;
  color: var(--su-text-2);
  margin-top: 4px;
}
.row-value {
  color: var(--su-text-1);
}
.pickup-box {
  margin-top: 12px;
  padding: 14px;
  border-radius: var(--su-radius-btn);
  background: var(--su-primary-tint);
  text-align: center;
}
.pickup-code {
  font-family: monospace;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 2px;
  color: var(--su-primary);
}
.pickup-guide {
  margin-top: 6px;
  font-size: 12px;
  color: var(--su-primary);
}
.order-note {
  margin-top: 10px;
  font-size: 12px;
  color: var(--su-text-3);
}
.order-error {
  margin-top: 10px;
  padding: 8px 10px;
  border-radius: var(--su-radius-btn);
  background: rgba(198, 40, 40, 0.1);
  font-size: 12px;
  color: var(--su-danger);
}
.cancel-btn {
  margin-top: 12px;
}
.load-more {
  margin-top: 4px;
}
.orders-empty {
  padding: 56px 16px 32px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 20px;
}
.empty-desc {
  color: var(--su-text-3);
  font-size: 14px;
}
.empty-cta {
  margin-top: 4px;
}
</style>
