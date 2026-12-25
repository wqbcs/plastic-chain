<template>
  <van-nav-bar :title="t('points_ledger.title')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="page-container">
    <!-- 余额卡片 -->
    <view class="balance-card">
      <view class="balance-label">{{ t('points_ledger.balance_label') }}</view>
      <view class="balance-value">{{ toFixed(balance, 0) }}</view>
    </view>

    <!-- 筛选器 -->
    <view class="filter-bar">
      <picker mode="selector" :range="typeOptions" range-key="label" :value="typeIndex" @change="onTypeChange">
        <view class="picker-btn">
          {{ typeOptions[typeIndex].label }}
          <van-icon name="arrow-down" />
        </view>
      </picker>
    </view>

    <!-- 流水列表 -->
    <van-pull-refresh v-model="refreshing" @refresh="onRefresh">
      <view class="ledger-list">
        <view
          v-for="group in groupedTransactions"
          :key="group.label"
          class="time-group"
        >
          <view class="group-label">{{ group.label }}</view>
          <view
            v-for="item in group.items"
            :key="item.id"
            class="ledger-item"
            @click="onItemClick(item)"
          >
            <view class="item-icon" :class="getItemIconClass(item.source_type)">
              <van-icon :name="getItemIconName(item.source_type)" />
            </view>
            <view class="item-content">
              <view class="item-header">
                <text class="item-type">{{ getItemTypeLabel(item.source_type) }}</text>
                <text class="item-amount" :class="getAmountClass(item.amount)">{{ formatAmount(item.amount) }}</text>
              </view>
              <view class="item-desc">{{ getItemDescription(item) }}</view>
              <view class="item-footer">
                <text class="item-balance">{{ t('points_ledger.balance_after', { balance: toFixed(item.balance_after, 0) }) }}</text>
                <text class="item-time">{{ formatTime(item.created_at) }}</text>
              </view>
            </view>
            <!-- 碳流水详情 -->
            <view v-if="item.source_type === 'RECYCLE'" class="item-detail">
              <view class="detail-row">
                <text class="detail-label">{{ t('points_ledger.weight') }}</text>
                <text class="detail-value">{{ toFixed(item.weight_kg, 2) }} kg</text>
              </view>
              <view class="detail-row">
                <text class="detail-label">{{ t('points_ledger.factor') }}</text>
                <text class="detail-value">{{ toFixed(item.factor_value, 2) }} {{ item.factor_unit }}</text>
              </view>
              <view class="detail-row">
                <text class="detail-label">{{ t('points_ledger.version') }}</text>
                <text class="detail-value">{{ item.factor_version }}</text>
              </view>
              <view class="formula-text">{{ item.formula_text }}</view>
            </view>
          </view>
        </view>

        <van-empty v-if="!loading && transactions.length === 0" :description="t('points_ledger.empty')" />
        <van-loading v-if="loading" />
      </view>

      <!-- 分页加载 -->
      <van-list
        v-model:loading="listLoading"
        :finished="finished"
        :finished-text="t('points_ledger.no_more')"
        @load="onLoadMore"
      >
        <view />
      </van-list>
    </van-pull-refresh>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()

// 状态
const balance = ref(0)
const transactions = ref([])
const loading = ref(false)
const refreshing = ref(false)
const listLoading = ref(false)
const finished = ref(false)
const currentPage = ref(1)
const pageSize = ref(20)
const total = ref(0)

// 筛选
// 筛选值必须与后端真实写入的 source_type 完全一致（后端按精确匹配过滤）。
// 历史选项 RECYCLE / VERIFY / ADMIN / INVITE / CHALLENGE 后端从未写入，
// 选中后会永远显示空列表；这里改为实际来源，并配结构测试防止再次漂移。
const typeOptions = computed(() => [
  { label: t('common.all'), value: '' },
  { label: t('points_ledger.filter_recycle_verify'), value: 'RECYCLE_VERIFY' },
  { label: t('points_ledger.filter_daily_bonus'), value: 'DAILY_BONUS' },
  { label: t('points_ledger.filter_task_reward'), value: 'TASK_REWARD' },
  { label: t('points_ledger.filter_planet_unlock'), value: 'PLANET_UNLOCK' },
  { label: t('points_ledger.filter_invite_reward'), value: 'INVITE_REWARD' },
  { label: t('points_ledger.filter_exchange'), value: 'EXCHANGE' },
  { label: t('points_ledger.filter_admin_adjust'), value: 'ADMIN_ADJUST' },
  { label: t('points_ledger.filter_registration_bonus'), value: 'REGISTRATION_BONUS' },
  { label: t('points_ledger.filter_wechat_login_bonus'), value: 'WECHAT_LOGIN_BONUS' },
])
const typeIndex = ref(0)
const currentType = ref('')

// 加载用户信息（含余额）
async function loadUserProfile() {
  try {
    const data = await api.getUserMe()
    // GET /users/me 返回 { user }；余额字段是 user.points_balance。
    const user = data && data.user
    if (user && user.points_balance != null) {
      balance.value = Number(user.points_balance)
    }
  } catch (e) {
    console.error('[PointsLedger] load user profile failed:', e)
  }
}

// 加载流水列表
async function loadTransactions(reset = false) {
  if (reset) {
    currentPage.value = 1
    transactions.value = []
    finished.value = false
  }

  loading.value = true
  try {
    const params = {
      page: currentPage.value,
      size: pageSize.value,
    }
    if (currentType.value) {
      params.type = currentType.value
    }
    const data = await api.listPointsTransactions(params)
    const list = data?.list || []
    total.value = data?.total || 0

    if (reset) {
      transactions.value = list
    } else {
      transactions.value = [...transactions.value, ...list]
    }

    // 判断是否还有更多
    if (transactions.value.length >= total.value) {
      finished.value = true
    }
  } catch (e) {
    console.error('[PointsLedger] load transactions failed:', e)
    showToast(t('points_ledger.load_failed'))
  } finally {
    loading.value = false
    listLoading.value = false
    refreshing.value = false
  }
}

// 下拉刷新
async function onRefresh() {
  await loadTransactions(true)
  await loadUserProfile()
}

// 加载更多
async function onLoadMore() {
  if (finished.value) return
  currentPage.value++
  await loadTransactions(false)
}

// 类型筛选
function onTypeChange(e) {
  typeIndex.value = e.detail.value
  currentType.value = typeOptions.value[typeIndex.value].value
  loadTransactions(true)
}

// 分组：今天/昨天/更早
const groupedTransactions = computed(() => {
  const groups = {
    today: { label: t('time.today'), items: [] },
    yesterday: { label: t('time.yesterday'), items: [] },
    earlier: { label: t('time.earlier'), items: [] },
  }

  const now = new Date()
  const today = now.toDateString()
  const yesterday = new Date(now.getTime() - 24 * 60 * 60 * 1000).toDateString()

  for (const item of transactions.value) {
    const itemDate = new Date(item.created_at).toDateString()
    if (itemDate === today) {
      groups.today.items.push(item)
    } else if (itemDate === yesterday) {
      groups.yesterday.items.push(item)
    } else {
      groups.earlier.items.push(item)
    }
  }

  return Object.values(groups).filter((g) => g.items.length > 0)
})

// 格式化金额
function formatAmount(amount) {
  const num = Number(amount)
  if (num >= 0) return `+${num}`
  return `${num}`
}

function getAmountClass(amount) {
  return Number(amount) >= 0 ? 'amount-positive' : 'amount-negative'
}

// 获取图标
function getItemIconName(sourceType) {
  const map = {
    RECYCLE: 'recycle',
    VERIFY: 'check',
    EXCHANGE: 'gift',
    ADMIN: 'setting-o',
    INVITE: 'friends-o',
    CHALLENGE: 'medal-o',
  }
  return map[sourceType] || 'balance-o'
}

function getItemIconClass(sourceType) {
  return `icon-${sourceType.toLowerCase()}`
}

// 获取类型标签
function getItemTypeLabel(sourceType) {
  const map = {
    RECYCLE: t('points_ledger.type_recycle'),
    VERIFY: t('points_ledger.type_verify'),
    EXCHANGE: t('points_ledger.type_exchange'),
    ADMIN: t('points_ledger.type_admin'),
    INVITE: t('points_ledger.type_invite'),
    CHALLENGE: t('points_ledger.type_challenge'),
  }
  return map[sourceType] || sourceType
}

// 获取描述
function getItemDescription(item) {
  if (item.source_type === 'RECYCLE') {
    return t('points_ledger.description_recycle', { weight: item.weight_kg })
  }
  if (item.ref_id) {
    return t('points_ledger.description_order', { order: item.ref_id })
  }
  return ''
}

// 格式化时间
function formatTime(timestamp) {
  const date = new Date(timestamp)
  const hours = date.getHours().toString().padStart(2, '0')
  const minutes = date.getMinutes().toString().padStart(2, '0')
  return `${hours}:${minutes}`
}

// 格式化小数
function toFixed(num, digits = 2) {
  const n = Number(num)
  if (Number.isNaN(n)) return '0'
  return n.toFixed(digits)
}

// 点击流水项
function onItemClick(item) {
  if (item.source_type === 'RECYCLE' && item.ref_id) {
    // 订单详情页与 GET /recycling-orders/:id 都不存在，旧代码跳 /recycling-order
    // 会命中兜底路由，把用户静默弹回首页（看起来像"点了没反应"）。
    // 能力没落地就如实告知，不做假跳转。
    showToast(t('points_ledger.detail_unavailable'))
  }
}

function goBack() {
  router.back()
}

onMounted(async () => {
  await Promise.all([loadUserProfile(), loadTransactions(true)])
})
</script>

<style scoped>
.page-container {
  padding-top: 48px;
  padding-bottom: 20px;
  background: var(--su-ground);
  min-height: 100vh;
}

/* 余额卡片 */
.balance-card {
  background: linear-gradient(135deg, var(--su-primary-deep) 0%, var(--su-primary) 100%);
  margin: 12px;
  padding: 24px;
  border-radius: var(--su-radius-card);
  text-align: center;
  color: #fff;
  box-shadow: var(--su-shadow);
}

.balance-label {
  font-size: 14px;
  opacity: 0.9;
  margin-bottom: 8px;
}

.balance-value {
  font-size: 36px;
  font-weight: 700;
}

/* 筛选器 */
.filter-bar {
  padding: 0 12px;
  margin-bottom: 12px;
}

.picker-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 8px 16px;
  background: var(--su-surface);
  border-radius: 20px;
  font-size: 14px;
  color: var(--su-text-1);
  box-shadow: var(--su-shadow);
}

/* 流水列表 */
.ledger-list {
  padding: 0 12px;
}

.time-group {
  margin-bottom: 16px;
}

.group-label {
  font-size: 13px;
  color: var(--su-text-3);
  margin-bottom: 8px;
  padding-left: 4px;
}

.ledger-item {
  display: flex;
  align-items: flex-start;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 12px;
  margin-bottom: 8px;
  box-shadow: var(--su-shadow);
}

.item-icon {
  width: 40px;
  height: 40px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  margin-right: 12px;
  flex-shrink: 0;
}

.icon-recycle { background: var(--su-primary-tint); color: var(--su-primary); }
.icon-verify { background: #e3f2fd; color: #2196f3; }
.icon-exchange { background: #fff3e0; color: var(--su-accent); }
.icon-admin { background: #f3e5f5; color: #9c27b0; }
.icon-invite { background: #fce4ec; color: #e91e63; }
.icon-challenge { background: #fff8e1; color: var(--su-accent); }

.item-content {
  flex: 1;
  min-width: 0;
}

.item-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 4px;
}

.item-type {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}

.item-amount {
  font-size: 16px;
  font-weight: 700;
}

.amount-positive { color: var(--su-primary); }
.amount-negative { color: var(--su-danger); }

.item-desc {
  font-size: 13px;
  color: var(--su-text-2);
  margin-bottom: 6px;
}

.item-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 12px;
  color: var(--su-text-3);
}

.item-balance { color: var(--su-text-2); }

/* 碳流水详情 */
.item-detail {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px dashed var(--su-line);
}

.detail-row {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  margin-bottom: 4px;
}

.detail-label { color: var(--su-text-3); }
.detail-value { color: var(--su-text-2); }

.formula-text {
  font-size: 11px;
  color: var(--su-primary);
  background: var(--su-primary-tint);
  padding: 6px 8px;
  border-radius: 6px;
  margin-top: 6px;
  word-break: break-all;
}
</style>
