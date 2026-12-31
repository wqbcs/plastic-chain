<template>
  <van-nav-bar
    :title="t('verifyPending.title')"
    :left-text="t('common.back')"
    left-arrow
    safe-area-inset-top
    @click-left="onBack"
  />
  <view class="pending-page">
    <!-- 点位与「我这儿还有几单要核」。「在等」是工作承诺：只数有效单。
         过期单全落在下方琥珀对账桶里，不能混进这句，否则核验员会站在点位上
         等几个永远不会来核销的人。 -->
    <view class="p-head">
      <view class="p-point">{{ pointLabel || t('verifyPending.point_unknown') }}</view>
      <view v-if="validOrders.length" class="p-total">
        {{ t('verifyPending.total', { n: validOrders.length }) }}
      </view>
      <view v-else-if="expiredOrders.length" class="p-total is-muted">
        {{ t('verifyPending.total_all_expired', { n: expiredOrders.length }) }}
      </view>
    </view>

    <van-pull-refresh v-model="refreshing" @refresh="onRefresh">
      <ErrorBoundary
        :error="loadFailed ? t('verifyPending.load_failed') : null"
        @retry="reload"
      >
        <view v-if="!orders.length && !loading && !loadFailed" class="p-empty">
          <van-icon name="passed" size="34" />
          <view class="p-empty-title">{{ t('verifyPending.empty_title') }}</view>
          <view class="p-empty-desc">{{ t('verifyPending.empty_desc') }}</view>
        </view>

      <view v-for="o in validOrders" :key="o.id" class="p-card">
        <view class="p-row">
          <!-- 材质与「自报」标记绑成一个左组：p-row 是 space-between，
               三个裸子元素会把徽标甩到正中间，位置看着像另一列数据。 -->
          <view class="p-mat-group">
            <text class="p-material">{{ materialLabel(o.material_type, t, t('verifyPending.material_unknown')) }}</text>
            <!-- 用户手动选的材质没有任何自动核对，现场要为此多看一眼这袋料；
                 识别成功（AI）是常态，不额外打标避免噪音。 -->
            <text v-if="o.material_source === 'CLAIMED'" class="p-claimed">
              {{ t('verifyPending.source_claimed') }}
            </text>
          </view>
          <text class="p-weight">{{ fmtKg(o.weight_kg) }} kg</text>
        </view>
        <view class="p-row p-row-code">
          <text class="p-tail">{{ t('verifyPending.tail', { tail: o.verify_code_tail }) }}</text>
          <text v-if="o.tail_ambiguous" class="p-ambiguous">
            {{ t('verifyPending.tail_ambiguous') }}
          </text>
          <text v-else class="p-created">{{ createdText(o) }}</text>
        </view>
        <view class="p-row p-row-foot">
          <text class="p-remain">{{ remainText(o) }}</text>
          <text class="p-points">{{ t('verifyPending.points', { n: o.pending_points }) }}</text>
        </view>
        <!-- 用户提交时没选点位：这张单还没归属任何人，谁真的收到这袋料就记在谁的点位上。
             不说清楚这一句，回收员会把它当成「别人点位的单」而拒收。 -->
        <view v-if="o.unassigned" class="p-unassigned">
          {{ t('verifyPending.unassigned') }}
        </view>
      </view>

      <!-- 过期单默认收起：码已经失效，用户不在场时看它没有意义，
           但删掉又会丢掉「这单还没了结」的事实，所以给一个可展开的账。 -->
      <view v-if="expiredOrders.length" class="p-expired-group">
        <view class="p-expired-toggle" @click="showExpired = !showExpired">
          <text>{{ t('verifyPending.expired_group', { n: expiredOrders.length }) }}</text>
          <text class="p-expired-arrow">{{ showExpired ? t('verifyPending.collapse') : t('verifyPending.expand') }}</text>
        </view>
        <view v-for="o in showExpired ? expiredOrders : []" :key="o.id" class="p-card is-expired">
          <view class="p-row">
            <text class="p-material">{{ materialLabel(o.material_type, t, t('verifyPending.material_unknown')) }}</text>
            <text class="p-weight">{{ fmtKg(o.weight_kg) }} kg</text>
          </view>
          <view class="p-row p-row-code">
            <text class="p-tail">{{ t('verifyPending.tail', { tail: o.verify_code_tail }) }}</text>
            <text class="p-created">{{ createdText(o) }}</text>
          </view>
          <view class="p-row p-row-foot">
            <text class="p-expired">{{ t('verifyPending.expired') }}</text>
            <text class="p-points">{{ t('verifyPending.points', { n: o.pending_points }) }}</text>
          </view>
        </view>
      </view>

      <van-list
        v-if="orders.length"
        v-model:loading="loading"
        v-model:error="loadMoreFailed"
        :finished="finished"
        :finished-text="finishedText"
        :error-text="t('verifyPending.load_failed')"
        class="p-list-tail"
        @load="onLoadMore"
      />
      </ErrorBoundary>
    </van-pull-refresh>

    <view class="p-hint">{{ t('verifyPending.hint') }}</view>
    <van-button type="primary" block round class="p-action" @click="goScan">
      {{ t('verifyPending.go_scan') }}
    </van-button>
  </view>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { listPendingOrders } from '@/api/verifier'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { fmtKg } from '@/utils/number'
import { materialLabel } from '@/utils/material'
import { useI18nStore } from '@/locale/i18n'
import { useVerifierStore } from '@/store/verifier'

const PAGE_SIZE = 20

const router = useRouter()
const { t } = useI18nStore()
const store = useVerifierStore()

const orders = ref([])
const total = ref(0)
const page = ref(0)
const loading = ref(false)
const finished = ref(false)
const refreshing = ref(false)
const now = ref(Date.now())
const showExpired = ref(false)
// 首载失败（区别于真无单）：常驻错误面板可重试，不让网络故障被读成「今天没人投递」。
const loadFailed = ref(false)
// 翻页失败：不谎报「没有更多」，收尾文案提示可下拉重试。
const loadMoreFailed = ref(false)
// 在途请求单调序号：迟到的旧响应直接丢弃，避免下拉刷新与加载更多并发时重复单/错位。
let reqSeq = 0
let timer = null

/** 有效码优先：回收员面前的人才是当下要处理的；过期单只用于对账。 */
const validOrders = computed(() => orders.value.filter((o) => !o.expired))
const expiredOrders = computed(() => orders.value.filter((o) => o.expired))

const pointLabel = computed(() => {
  if (store.recoveryPointName) return store.recoveryPointName
  return store.recoveryPointId ? `#${store.recoveryPointId}` : ''
})

/** 列表收尾文案只服务「有效单」：列表从没展开过时，说「没有更多了」等于自相矛盾。 */
const finishedText = computed(() => (validOrders.value.length > 0 ? t('verifyPending.no_more') : ''))

function expiresAt(o) {
  const ms = Date.parse(o.verify_code_expires_at)
  return Number.isFinite(ms) ? ms : 0
}

/** 剩余有效窗口，分钟取整向下；已过期由服务端 expired 标记，不在前端二次判断。 */
function remainText(o) {
  // 缺/非法有效期不冒充「即将过期」：退回中性的已等时长，双空再给占位符。
  if (!expiresAt(o)) return createdText(o) || '—'
  const ms = expiresAt(o) - now.value
  if (ms <= 0) return t('verifyPending.expiring')
  const mins = Math.floor(ms / 60000)
  return mins >= 1
    ? t('verifyPending.remain_min', { n: mins })
    : t('verifyPending.remain_sec', { n: Math.max(1, Math.floor(ms / 1000)) })
}

function createdText(o) {
  const ms = Date.parse(o.created_at)
  if (!Number.isFinite(ms)) return ''
  const mins = Math.max(0, Math.floor((now.value - ms) / 60000))
  return mins < 1 ? t('verifyPending.just_now') : t('verifyPending.wait_min', { n: mins })
}

async function fetchPage(next) {
  const seq = ++reqSeq
  const res = await listPendingOrders(next, PAGE_SIZE)
  // 旧于最新一次的在途响应丢弃：刷新/翻页并发时不把过期快照 concat 上去。
  if (seq !== reqSeq) return
  total.value = Number(res.total) || 0
  const rows = Array.isArray(res.orders) ? res.orders : []
  orders.value = next === 1 ? rows : orders.value.concat(rows)
  page.value = next
  loadMoreFailed.value = false
  finished.value = orders.value.length >= total.value || rows.length < PAGE_SIZE
}

async function reload() {
  loading.value = true
  finished.value = false
  loadFailed.value = false
  loadMoreFailed.value = false
  try {
    await fetchPage(1)
  } catch (e) {
    showToast(t('verifyPending.load_failed'))
    // 只有首载（手里还没有单）才切错误面板；刷新失败保留已加载列表，只弹 toast。
    if (!orders.value.length) loadFailed.value = true
    finished.value = true
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function onRefresh() {
  finished.value = false
  await reload()
}

async function onLoadMore() {
  if (finished.value) {
    loading.value = false
    return
  }
  // 下拉刷新在途时翻页让道：迟到的翻页响应若复位 loading，会被 List watcher 当成可再发。
  if (refreshing.value) {
    loading.value = false
    return
  }
  loading.value = true
  try {
    await fetchPage(page.value + 1)
  } catch (e) {
    showToast(t('verifyPending.load_failed'))
    // 交给 van-list 内建 error 态停止自动重触发，点错误文案才重试，避免请求循环。
    loadMoreFailed.value = true
  } finally {
    loading.value = false
  }
}

function goScan() {
  router.push('/verify-scan')
}

function onBack() {
  router.back()
}

onMounted(() => {
  reload()
  // 有效期是分钟级窗口，秒级刷新足够；离开页面即停，不白白耗电。
  timer = setInterval(() => {
    now.value = Date.now()
  }, 15000)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
})
</script>

<style scoped>
.pending-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 10px 0 24px;
}
.p-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  /* 点位名可能很长（演示点位带后缀、真实点位带校区），和总量挤在一行会把总量压成碎字。
     允许换行后总量自己退到第二行右对齐，两件事都读得清。 */
  flex-wrap: wrap;
  gap: 2px 12px;
  padding: 4px 16px 10px;
}
.p-point {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
  min-width: 0;
}
.p-total {
  font-size: 13px;
  color: var(--su-text-2);
  white-space: nowrap;
  margin-left: auto;
}
/* 全是过期单时这句只是在交代账目，不构成「有人在等你」，语气随之降温。 */
.p-total.is-muted {
  color: var(--su-text-3);
  font-weight: 400;
}
.p-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 56px 24px;
  color: var(--su-text-2);
}
.p-empty-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
.p-empty-desc {
  font-size: 13px;
  line-height: 1.5;
  text-align: center;
}
.p-card {
  margin: 0 16px 10px;
  padding: 12px 14px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface, #fff);
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.04);
}
.p-card.is-expired {
  border-left: 3px solid var(--su-accent, #d68828);
}
.p-expired-group {
  margin-top: 2px;
}
.p-expired-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 0 16px 10px;
  padding: 10px 12px;
  border-radius: var(--su-radius-card);
  background: var(--su-accent-soft, rgba(214, 136, 40, 0.12));
  font-size: 13px;
  color: var(--su-text-2);
}
.p-expired-arrow {
  font-weight: 600;
  color: var(--su-accent, #d68828);
}
.p-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}
.p-row-code {
  margin-top: 6px;
}
.p-row-foot {
  margin-top: 8px;
}
.p-mat-group {
  display: flex;
  align-items: baseline;
}
.p-material {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
/* 自报材质标记：横向挤在材质与重量之间，用暖色小徽标，和「已过期」的灰不同，
   目的是提醒而不是报警，所以不上红。 */
.p-claimed {
  flex: none;
  margin-left: 6px;
  padding: 1px 6px;
  border-radius: 9px;
  font-size: 11px;
  line-height: 16px;
  color: #b45309;
  background: #fffbeb;
  border: 0.5px solid #fcd34d;
}
.p-weight {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-primary);
}
.p-tail {
  font-size: 13px;
  color: var(--su-text-1);
  letter-spacing: 0.5px;
}
.p-ambiguous {
  font-size: 12px;
  color: var(--su-accent, #d68828);
}
.p-created,
.p-remain {
  font-size: 12px;
  color: var(--su-text-2);
}
.p-expired {
  font-size: 12px;
  color: var(--su-accent, #d68828);
}
.p-unassigned {
  margin-top: 8px;
  padding: 6px 8px;
  border-radius: 8px;
  background: var(--su-accent-soft, rgba(214, 136, 40, 0.12));
  font-size: 12px;
  line-height: 1.5;
  color: var(--su-text-2);
}
.p-points {
  font-size: 12px;
  color: var(--su-text-2);
}
.p-hint {
  margin: 8px 16px 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--su-text-3);
}
.p-action {
  margin: 12px 16px 0;
  width: calc(100% - 32px);
}
</style>
