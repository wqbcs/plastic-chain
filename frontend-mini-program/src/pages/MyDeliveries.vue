<template>
  <div class="page-container">
    <van-nav-bar
      :title="t('deliveries.title')"
      :left-text="t('common.back')"
      left-arrow
      :border="false"
      fixed
      @click-left="goBack"
    />

    <!-- 顶部一句话说清现状：待核验几笔、已核验多少 kg。
         投递之后的「真空期」正是用户最想知道「我的货到哪一步了」的时刻。
         第一格只数「码还有效」的单：把过期单也算进「待核验」，读起来像 8 单都在
         流程里，实际每一张码都作废了——和 M 端待核验队列「只数有效单」同一把尺子。
         过期单在下面单独说一句，不塞进第一格。 -->
    <view class="summary">
      <view class="summary-cell">
        <view class="summary-val" :class="{ 'is-warn': summary.pendingActiveCount > 0 }">
          {{ summary.pendingActiveCount }}
        </view>
        <view class="summary-label">{{ t('deliveries.pending_count') }}</view>
      </view>
      <view class="summary-cell">
        <view class="summary-val">{{ summary.verifiedCount }}</view>
        <view class="summary-label">{{ t('deliveries.verified_count') }}</view>
      </view>
      <view class="summary-cell">
        <view class="summary-val">{{ toFixed(summary.verifiedKg, 1) }}</view>
        <view class="summary-label">{{ t('deliveries.verified_kg') }}</view>
      </view>
    </view>
    <view v-if="summary.pendingCodeExpiredCount > 0" class="summary-note">
      {{ t('deliveries.pending_expired_note').replace('{n}', summary.pendingCodeExpiredCount) }}
    </view>

    <ErrorBoundary :error="error" @retry="load(true)">
      <van-pull-refresh v-model="refreshing" @refresh="onRefresh">
        <SkeletonLoader :loading="loading && !items.length" :row="5">
          <van-empty v-if="!loading && !items.length && !error" :description="t('deliveries.empty')">
            <div class="empty-action" @click="goCapture">
              <van-icon name="photograph" />
              {{ t('deliveries.empty_action') }}
            </div>
          </van-empty>

          <view v-else class="delivery-list">
            <view v-for="o in items" :key="o.id" class="delivery-card" :class="'tone-' + meta(o.status).tone">
              <view class="card-head">
                <view class="card-title">
                  {{ materialLabel(o.material_type, t, t('deliveries.material_unknown')) }}
                  <text class="card-weight">{{ toFixed(o.weight_kg, 2) }} kg</text>
                </view>
                <van-tag v-if="meta(o.status).tagType" :type="meta(o.status).tagType">
                  {{ statusLabel(o.status) }}
                </van-tag>
                <van-tag v-else plain>{{ statusLabel(o.status) }}</van-tag>
              </view>

              <view class="card-meta">
                <text>{{ formatDateTime(o.created_at) }}</text>
                <text v-if="pointName(o.recovery_point_id)" class="card-point">· {{ pointName(o.recovery_point_id) }}</text>
              </view>

              <!-- 待核验：核销码是用户当下唯一能用的东西，必须显眼；过期如实说明。 -->
              <view v-if="meta(o.status).state === 'pending'" class="card-pending">
                <view v-if="o.verify_code" class="code-row">
                  <text class="code-label">{{ t('deliveries.verify_code') }}</text>
                  <text class="code-value">{{ formatVerifyCode(o.verify_code) }}</text>
                </view>
                <view class="pending-hint">
                  {{ codeExpired(o) ? t('deliveries.code_expired') : t('deliveries.pending_hint') }}
                </view>
                <!-- 救回这单之后到底能拿到什么，卡上要有一句：学生救单的动力是这个数，
                     而不是「重新生成」这个动作本身。后端给了 pending_points 就照实说。 -->
                <view v-if="Number(o.pending_points) > 0" class="pending-earn">
                  {{ t('deliveries.pending_earn').replace('{n}', toFixed(Number(o.pending_points), 0)) }}
                </view>
                <!-- 10 分钟窗口常常短于「走到回收点」的路程。码过期后不能只让用户干看着：
                     这里换发一张新码（后端会作废旧码），把卡住的订单重新变成可核销。 -->
                <view
                  v-if="o.verify_code && codeExpired(o)"
                  class="renew-btn"
                  :class="{ 'is-busy': renewingId === o.id }"
                  role="button"
                  tabindex="0"
                  @click.stop="renewCode(o)"
                >
                  {{ renewingId === o.id ? t('common.loading') : t('deliveries.renew_code') }}
                </view>
                <!-- 下单时没带定位的订单没有归属点位，而核销按「实际去的点位」记账，
                     所以这里不说「去哪家」，只给可执行的下一步：找最近的回收点。
                     码已过期时「就近任一回收点都能核销」是假承诺——过期的码在点位上
                     扫不了，学生照着走会白跑一趟，这句必须跟着状态改口。 -->
                <view class="pending-nearby" @click="goNearby">
                  <text>{{ codeExpired(o) ? t('deliveries.nearby_hint_expired') : t('deliveries.nearby_hint') }}</text>
                  <text class="nearby-arrow">›</text>
                </view>
              </view>

              <view v-if="meta(o.status).state === 'verified'" class="card-foot">
                <text class="foot-label">{{ t('deliveries.awarded') }}</text>
                <text class="foot-points">{{ fmtSigned(o.influence_points) }}</text>
                <text class="foot-label">{{ t('deliveries.points_unit') }}</text>
              </view>

              <view v-if="meta(o.status).state === 'rejected'" class="card-foot">
                <text class="foot-label is-bad">{{ t('deliveries.rejected_reason') }}</text>
                <text class="foot-note">{{ rejectReasonText(o) }}</text>
                <!-- 被拒之后最常见的困惑是「那我这袋料怎么办」。不给下一步，用户就只是被拒绝了。 -->
                <view class="pending-nearby" @click.stop="goNearby">
                  <text>{{ t('deliveries.rejected_next') }}</text>
                  <text class="nearby-arrow">›</text>
                </view>
                <!-- FE-10：对驳回结果有异议时，可提交申诉由运营复核。 -->
                <view class="pending-nearby" @click.stop="goAppeal(o.id)">
                  <text>{{ t('appeals.rejected_entry') }}</text>
                  <text class="nearby-arrow">›</text>
                </view>
              </view>

              <view v-if="meta(o.status).state === 'expired'" class="card-foot">
                <text class="foot-label">{{ t('deliveries.expired_hint') }}</text>
                <view class="pending-nearby" @click.stop="goNearby">
                  <text>{{ t('deliveries.expired_next') }}</text>
                  <text class="nearby-arrow">›</text>
                </view>
              </view>
            </view>

            <view v-if="items.length && !finished" class="load-more" @click="load(false)">
              {{ loading ? t('common.loading') : t('deliveries.load_more') }}
            </view>
            <view v-if="items.length && finished" class="load-end">{{ t('deliveries.no_more') }}</view>
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import { useI18nStore } from '@/locale/i18n'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import { toFixed, fmtSigned } from '@/utils/number'
import { materialLabel } from '@/utils/material'
import {
  applyRenewedCode,
  deliveryStatusMeta,
  formatVerifyCode,
  isVerifyCodeExpired,
  summarizeDeliveries,
  sortByCreatedDesc,
  rejectReasonKey,
} from '@/utils/delivery'

const { t } = useI18nStore()
const router = useRouter()

const items = ref([])
const loading = ref(false)
const refreshing = ref(false)
const error = ref(null)
const page = ref(1)
const pageSize = 20
const finished = ref(false)
// 点位 id → 名称：订单只回 recovery_point_id，编号本身对用户没有意义。
const pointMap = ref({})

const summary = computed(() => summarizeDeliveries(items.value))

function meta(status) {
  return deliveryStatusMeta(status)
}

function statusLabel(status) {
  const m = meta(status)
  return m.labelKey ? t(m.labelKey) : m.raw
}

function pointName(id) {
  const n = Number(id)
  if (!n) return ''
  return pointMap.value[n] || `#${n}`
}

function codeExpired(order) {
  return isVerifyCodeExpired(order && order.verify_code_expires_at)
}

function goNearby() {
  router.push('/map-nearby')
}

// 驳回理由：优先结构化理由码按本地语言映射；历史单无码时回退自由文本 notes。
function rejectReasonText(o) {
  if (o && o.reject_reason_code) {
    return t(`appeals.reason_${rejectReasonKey(o.reject_reason_code)}`)
  }
  return (o && o.notes) || t('deliveries.rejected_no_reason')
}

function goAppeal(orderId) {
  router.push({ path: '/appeals', query: { order_id: orderId } })
}

// 正在换码的订单 id：只锁这一张卡，避免连点时把同一单换两张码（前一张立刻作废）。
const renewingId = ref(0)

async function renewCode(order) {
  if (renewingId.value || !order || !order.id) return
  renewingId.value = order.id
  try {
    const data = await api.renewVerifyCode(order.id)
    // 就地更新，不整页刷新：用户正在看的这张卡必须立刻显示新码，
    // 否则他会以为按钮没生效而重复点（每多点一次就多作废一张码）。
    const target = items.value.find((o) => o.id === order.id)
    if (target) applyRenewedCode(target, data)
    showToast(t('deliveries.renew_code_ok'))
  } catch (e) {
    showToast(t('deliveries.renew_code_failed'))
  } finally {
    renewingId.value = 0
  }
}

function formatDateTime(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const p = (v) => String(v).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

async function loadPoints() {
  try {
    const data = await api.getRecoveryPoints()
    const list = (data && (data.items || data.recovery_points || data.points)) || []
    const map = {}
    for (const p of list) {
      if (p && p.id) map[Number(p.id)] = p.name || ''
    }
    pointMap.value = map
  } catch (e) {
    // 点位名拿不到不影响主信息（状态/重量/积分都是订单自带的），静默降级为 #id
  }
}

async function load(reset = false) {
  if (loading.value) return
  if (reset) {
    page.value = 1
    finished.value = false
    error.value = null
  }
  loading.value = true
  try {
    const data = await api.listRecyclingOrders({ page: page.value, page_size: pageSize })
    const batch = (data && (data.items || data.orders)) || []
    const merged = reset ? batch : [...items.value, ...batch]
    items.value = sortByCreatedDesc(merged)
    const total = Number(data && data.pagination && data.pagination.total)
    finished.value = Number.isFinite(total) ? items.value.length >= total : batch.length < pageSize
    if (!finished.value) page.value += 1
  } catch (e) {
    error.value = e
  } finally {
    loading.value = false
  }
}

async function onRefresh() {
  refreshing.value = true
  try {
    await load(true)
  } finally {
    refreshing.value = false
  }
}

function goCapture() {
  router.push('/ai')
}

function goBack() {
  router.back()
}

onMounted(async () => {
  await Promise.all([load(true), loadPoints()])
})
</script>

<style scoped>
.page-container {
  padding-top: 48px;
  padding-bottom: 24px;
  background: var(--su-ground);
  min-height: 100vh;
}

.summary {
  display: flex;
  margin: 12px 12px 4px;
  padding: 14px 0;
  border-radius: 14px;
  background: #fff;
  box-shadow: 0 1px 6px rgba(31, 77, 51, 0.06);
}

.summary-cell {
  flex: 1;
  text-align: center;
}

.summary-val {
  font-size: 20px;
  font-weight: 700;
  color: var(--su-primary, #1f4d33);
}

.summary-val.is-warn {
  color: #d97706;
}

.summary-label {
  margin-top: 2px;
  font-size: 12px;
  color: var(--su-text-muted, #6b7280);
}

/* 过期单不塞进第一格，而是单独一行小字：它要的是「换码」这个动作，
   不是一个更大的数字。颜色沿用琥珀，与卡内过期提示同族。 */
.summary-note {
  margin: 0 12px 4px;
  padding: 8px 12px;
  border-radius: 10px;
  background: #fffbeb;
  font-size: 12px;
  line-height: 1.5;
  color: #b45309;
}

.delivery-list {
  padding: 8px 12px;
}

.delivery-card {
  margin-bottom: 10px;
  padding: 12px;
  border-radius: 14px;
  background: #fff;
  box-shadow: 0 1px 6px rgba(31, 77, 51, 0.06);
  border-left: 3px solid transparent;
}

.delivery-card.tone-warn {
  border-left-color: #d97706;
}

.delivery-card.tone-ok {
  border-left-color: #1f4d33;
}

.delivery-card.tone-bad {
  border-left-color: #dc2626;
}

.card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.card-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text, #111827);
}

.card-weight {
  margin-left: 6px;
  font-size: 13px;
  font-weight: 500;
  color: var(--su-text-muted, #6b7280);
}

.card-meta {
  margin-top: 6px;
  font-size: 12px;
  color: var(--su-text-muted, #6b7280);
}

.card-point {
  margin-left: 4px;
}

.card-pending {
  margin-top: 10px;
  padding: 10px;
  border-radius: 10px;
  background: #fffbeb;
}

.code-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}

.code-label {
  font-size: 12px;
  color: #92400e;
}

.code-value {
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 1px;
  color: #92400e;
  font-family: 'SFMono-Regular', Consolas, monospace;
}

.pending-hint {
  margin-top: 4px;
  font-size: 12px;
  color: #b45309;
  line-height: 1.5;
}

/* 核销码上方是「凭这个核销」，这行是「去哪儿核销」——两件事分开说，别挤成一句。 */
.pending-nearby {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed #fcd34d;
  font-size: 12px;
  color: #92400e;
}

/* 到账预期：比「去哪儿核销」更轻一档——它是背景信息，不是动作。
   用中性灰而不是琥珀，避免和上面那条「已过期 / 去核销」抢注意力。 */
.pending-earn {
  margin-top: 6px;
  font-size: 12px;
  color: var(--su-text-muted, #6b7280);
}

/* 换码是「把卡住的订单救回来」的动作，做成按钮而不是又一行灰字：
   用户此刻正站在回收点，需要的是一个立刻能点的东西。 */
.renew-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 132px;
  margin-top: 8px;
  padding: 6px 14px;
  border-radius: 999px;
  background: #92400e;
  color: #fff;
  font-size: 13px;
  font-weight: 600;
}

.renew-btn.is-busy {
  opacity: 0.6;
}

.nearby-arrow {
  font-size: 16px;
  line-height: 1;
  color: #b45309;
}

.card-foot {
  margin-top: 10px;
  font-size: 13px;
}

.foot-label {
  color: var(--su-text-muted, #6b7280);
}

.foot-label.is-bad {
  color: #dc2626;
}

.foot-points {
  margin: 0 2px;
  font-weight: 700;
  color: var(--su-primary, #1f4d33);
}

.foot-note {
  margin-left: 6px;
  color: var(--su-text, #111827);
}

.empty-action {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 8px 18px;
  border-radius: 20px;
  background: var(--su-primary, #1f4d33);
  color: #fff;
  font-size: 14px;
}

.load-more,
.load-end {
  padding: 14px 0;
  text-align: center;
  font-size: 13px;
  color: var(--su-text-muted, #6b7280);
}
</style>
