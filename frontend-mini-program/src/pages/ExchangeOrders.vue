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
    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="5">
        <view class="orders-list">
          <view v-for="order in orders" :key="order.id" class="order-card">
            <view class="order-head">
              <view class="order-name">{{ itemName(order) }}</view>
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
            <view class="order-row">
              <span class="row-label">{{ t('mall.orders.created_at', { date: formatTime(order.created_at) }) }}</span>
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

          <view v-if="!loading && orders.length === 0" class="orders-empty">
            {{ t('mall.orders.empty') }}
          </view>
        </view>
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
/**
 * 我的兑换订单（C 端）。
 *
 * 消费两个既有后端接口，不新增契约：
 *  - GET  /exchange-orders                 订单列表（分页信封 items/pagination）
 *  - POST /exchange-orders/:id/cancel      PENDING → CANCELLED，同事务回补积分与库存
 *
 * 后端列表返回的是 ExchangeOrder 原始字段（item_id / total_points / self_pickup_code /
 * created_at 等），**没有 item_name / points_spent / pickup_point_name**（api_spec §6.4
 * 的示例字段与实现不一致，已记录在本轮回复）。商品名用既有 GET /exchange-items/:id
 * 逐条解析，解析失败时退化为「商品 #id」，不臆造字段。
 */
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast, showConfirmDialog } from 'vant'
import api from '@/api'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()

const loading = ref(false)
const error = ref(null)
const orders = ref([])
const itemNames = ref({})
const cancellingId = ref(null)
const cancelError = ref(null)

async function load() {
  loading.value = true
  error.value = null
  try {
    const res = await api.listExchangeOrders({ page: 1, page_size: 50 })
    const list = Array.isArray(res && res.items) ? res.items : []
    orders.value = list
    await resolveItemNames(list)
  } catch (e) {
    error.value = e
    captureError(e, { page: 'ExchangeOrders', phase: 'list' })
  } finally {
    loading.value = false
  }
}

// 列表接口没有商品名：用详情接口按 item_id 解析，失败静默（页面仍可用）。
async function resolveItemNames(list) {
  const ids = [...new Set(list.map((o) => o.item_id).filter(Boolean))]
  const pairs = await Promise.all(
    ids.map(async (id) => {
      try {
        const data = await api.getExchangeItem(id)
        return [id, (data && data.item && data.item.name) || '']
      } catch (e) {
        return [id, '']
      }
    })
  )
  const map = {}
  pairs.forEach(([id, name]) => {
    if (name) map[id] = name
  })
  itemNames.value = map
}

function itemName(order) {
  return itemNames.value[order.item_id] || t('mall.orders.item_unknown', { id: order.item_id })
}

function statusLabel(status) {
  const map = {
    PENDING: t('mall.orders.status_pending'),
    COMPLETED: t('mall.orders.status_completed'),
    CANCELLED: t('mall.orders.status_cancelled'),
  }
  return map[status] || status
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
    Toast(t('mall.orders.cancel_success', { points }))
    await load()
  } catch (e) {
    const status = e && e.response && e.response.status
    let message = t('mall.orders.cancel_failed')
    if (status === 409) message = t('mall.orders.cancel_conflict')
    else if (status === 404) message = t('mall.orders.cancel_not_found')
    cancelError.value = { orderId: order.id, message }
    Toast(message)
    captureError(e, { page: 'ExchangeOrders', phase: 'cancel', status })
  } finally {
    cancellingId.value = null
  }
}

function goBack() {
  router.back()
}

onMounted(load)
</script>

<style scoped>
.page-container {
  min-height: 100vh;
  padding: 56px 12px 24px;
  background: #f5f5f5;
}
.orders-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.order-card {
  background: #fff;
  border-radius: 12px;
  padding: 14px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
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
  color: #212121;
}
.order-status {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
  white-space: nowrap;
}
.order-status.is-pending {
  color: #ff8f00;
  background: #fff8e1;
}
.order-status.is-completed {
  color: #2e7d32;
  background: #e8f5e9;
}
.order-status.is-cancelled {
  color: #9e9e9e;
  background: #f5f5f5;
}
.order-row {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  font-size: 12px;
  color: #757575;
  margin-top: 4px;
}
.row-value {
  color: #424242;
}
.pickup-box {
  margin-top: 12px;
  padding: 12px;
  border-radius: 10px;
  background: #f1f8e9;
  text-align: center;
}
.pickup-code {
  font-family: monospace;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 2px;
  color: #2e7d32;
}
.pickup-guide {
  margin-top: 6px;
  font-size: 12px;
  color: #558b2f;
}
.order-note {
  margin-top: 10px;
  font-size: 12px;
  color: #9e9e9e;
}
.order-error {
  margin-top: 10px;
  padding: 8px 10px;
  border-radius: 8px;
  background: #ffebee;
  font-size: 12px;
  color: #c62828;
}
.cancel-btn {
  margin-top: 12px;
}
.orders-empty {
  padding: 64px 16px;
  text-align: center;
  font-size: 14px;
  color: #9e9e9e;
}
</style>
