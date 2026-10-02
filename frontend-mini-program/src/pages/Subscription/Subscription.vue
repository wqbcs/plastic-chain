<template>
  <van-nav-bar :title="t('saas.subscription')" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed />

  <view class="subscription-page">
    <ErrorBoundary :error="error" @retry="loadData">
      <van-pull-refresh v-model="refreshing" @refresh="loadData">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 当前订阅状态 -->
          <view class="plan-card" :class="subscription ? `plan-${subscription.plan_code}` : 'plan-free'">
            <view class="plan-header">
              <view class="plan-badge">{{ subscription ? planNames[subscription.plan_code] || subscription.plan_code : t('saas.free_plan') }}</view>
              <view class="plan-status">{{ subscription ? t(`saas.status_${subscription.status}`) : t('saas.no_subscription') }}</view>
            </view>
            <view class="plan-price" v-if="subscription">
              <text class="price-main">¥{{ currentPlan?.base_price || 0 }}</text>
              <text class="price-period">/{{ subscription.billing_cycle === 'annually' ? t('saas.year') : t('saas.month') }}</text>
            </view>
            <view class="plan-validity" v-if="subscription">
              <text>{{ subscription.status === 'active' ? t('saas.active_until') : t('saas.expires') }}: {{ formatDate(subscription.current_period_end) }}</text>
            </view>
          </view>

          <!-- 配额使用情况 -->
          <view class="section-title">{{ t('saas.usage') }}</view>
          <view class="quota-card">
            <view class="quota-item">
              <view class="quota-header">
                <text class="quota-label">{{ t('saas.api_usage') }}</text>
                <text class="quota-value">{{ quotaStatus.api_calls?.used || 0 }} / {{ quotaStatus.api_calls?.limit || 10000 }}</text>
              </view>
              <view class="quota-bar">
                <view class="quota-fill" :class="saasStore.getQuotaWarning('api_calls')" :style="{ width: usagePct + '%' }"></view>
              </view>
              <view class="quota-footer">
                <text class="quota-percent">{{ usagePct }}%</text>
                <text v-if="quotaStatus.api_calls?.percentage >= 80" class="quota-warning">{{ t('saas.warning') }}</text>
              </view>
            </view>
            <view class="quota-item">
              <view class="quota-header">
                <text class="quota-label">{{ t('saas.passport_generation') }}</text>
                <text class="quota-value">{{ quotaStatus.passports?.used || 0 }} / {{ quotaStatus.passports?.limit || 1000 }}</text>
              </view>
              <view class="quota-bar">
                <view class="quota-fill" :class="saasStore.getQuotaWarning('passports')" :style="{ width: passportPct + '%' }"></view>
              </view>
              <view class="quota-footer">
                <text class="quota-percent">{{ passportPct }}%</text>
                <text v-if="quotaStatus.passports?.percentage >= 80" class="quota-warning">{{ t('saas.warning') }}</text>
              </view>
            </view>
          </view>

          <!-- 可选套餐 -->
          <view class="section-title">{{ t('saas.available_plans') }}</view>
          <view class="plans-grid">
            <view
              v-for="plan in availablePlans"
              :key="plan.code"
              class="plan-item"
              :class="{ 'plan-current': subscription?.plan_code === plan.code }"
              @click="selectPlan(plan)"
            >
              <view class="plan-name">{{ plan.name }}</view>
              <view class="plan-price">¥{{ plan.base_price }}/{{ plan.billing_cycle === 'annually' ? t('saas.year') : t('saas.month') }}</view>
              <view class="plan-features">
                <text v-for="feature in plan.features?.slice(0, 3)" :key="feature" class="feature-tag">{{ feature }}</text>
              </view>
              <van-button v-if="subscription?.plan_code !== plan.code" size="small" type="primary" plain block>
                {{ t('saas.upgrade') }}
              </van-button>
              <van-tag v-else type="primary" size="small" block>{{ t('saas.current') }}</van-tag>
            </view>
          </view>

          <!-- 操作按钮 -->
          <view class="action-buttons" v-if="subscription">
            <van-button v-if="subscription.status === 'active'" block type="danger" plain @click="handleCancel">
              {{ t('saas.cancel_subscription') }}
            </van-button>
            <van-button block type="primary" @click="handleUpgrade">
              {{ t('saas.upgrade_plan') }}
            </van-button>
          </view>

          <!-- 账单历史 -->
          <view class="section-title" v-if="billingSnapshots.length">{{ t('saas.billing_history') }}</view>
          <view class="billing-list" v-if="billingSnapshots.length">
            <view v-for="snapshot in billingSnapshots" :key="snapshot.id" class="billing-item">
              <view class="billing-header">
                <text class="billing-period">{{ snapshot.period }}</text>
                <text class="billing-amount">¥{{ snapshot.total_amount }}</text>
              </view>
              <view class="billing-details">
                <text class="billing-status" :class="snapshot.status">{{ snapshot.status }}</text>
                <text class="billing-date">{{ formatDate(snapshot.created_at) }}</text>
              </view>
            </view>
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast, showDialog } from 'vant'
import { useI18nStore } from '@/locale/i18n'
import { useSaaSSubscriptionStore } from '@/store/saas'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const { t } = useI18nStore()
const saasStore = useSaaSSubscriptionStore()

const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const selectedPlan = ref(null)

const planNames = {
  free: '免费版',
  starter: '入门版',
  professional: '专业版',
  enterprise: '企业版',
}

const subscription = computed(() => saasStore.subscription)
const quotaStatus = computed(() => saasStore.quotaStatus)
const plans = computed(() => saasStore.plans)
const billingSnapshots = computed(() => saasStore.billingSnapshots)

const currentPlan = computed(() => {
  if (!subscription.value?.plan_code) return null
  return plans.value.find(p => p.code === subscription.value.plan_code)
})

const availablePlans = computed(() => {
  return plans.value.filter(p => p.status === 'active' && p.code !== 'free')
})

const usagePct = computed(() => {
  const q = quotaStatus.value?.api_calls
  return q ? Math.min(100, Math.round(q.percentage)) : 0
})

const passportPct = computed(() => {
  const q = quotaStatus.value?.passports
  return q ? Math.min(100, Math.round(q.percentage)) : 0
})

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString('zh-CN')
}

async function loadData() {
  loading.value = true
  refreshing.value = false
  error.value = null
  try {
    await Promise.all([
      saasStore.loadPlans(),
      saasStore.loadSubscription(),
      saasStore.loadBillingSnapshots(),
    ])
  } catch (e) {
    error.value = e?.message || t('saas.load_failed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

function selectPlan(plan) {
  selectedPlan.value = plan
  showDialog({
    title: t('saas.confirm_upgrade'),
    message: `${t('saas.upgrade_to')} ${plan.name} (¥${plan.base_price}/${plan.billing_cycle === 'annually' ? t('saas.year') : t('saas.month')})`,
    showCancelButton: true,
  }).then(() => {
    handleUpgrade(plan)
  }).catch(() => {
    selectedPlan.value = null
  })
}

async function handleUpgrade(plan) {
  try {
    const targetPlan = plan || selectedPlan.value
    if (!targetPlan) {
      Toast(t('saas.select_plan_first'))
      return
    }
    await saasStore.upgrade(targetPlan.code)
    Toast.success(t('saas.upgrade_success'))
    selectedPlan.value = null
  } catch (e) {
    Toast.fail(e?.message || t('saas.upgrade_failed'))
  }
}

async function handleCancel() {
  try {
    await showDialog({
      title: t('saas.confirm_cancel'),
      message: t('saas.cancel_warning'),
      showCancelButton: true,
    })
    await saasStore.cancel()
    Toast.success(t('saas.cancel_success'))
  } catch (e) {
    if (e !== 'cancel') {
      Toast.fail(e?.message || t('saas.cancel_failed'))
    }
  }
}

onMounted(loadData)
</script>

<style scoped>
.subscription-page {
  padding-bottom: 32px;
}
.plan-card {
  margin: 16px;
  padding: 24px;
  border-radius: 16px;
  color: #fff;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
}
.plan-card.plan-starter { background: linear-gradient(135deg, #3b82f6, #2563eb); }
.plan-card.plan-professional { background: linear-gradient(135deg, #8b5cf6, #7c3aed); }
.plan-card.plan-enterprise { background: linear-gradient(135deg, #f59e0b, #d97706); }
.plan-card.plan-free { background: linear-gradient(135deg, #6b7280, #4b5563); }
.plan-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}
.plan-badge {
  font-size: 18px;
  font-weight: 700;
}
.plan-status {
  font-size: 12px;
  opacity: 0.9;
  padding: 4px 12px;
  background: rgba(255, 255, 255, 0.2);
  border-radius: 12px;
}
.plan-price {
  display: flex;
  align-items: baseline;
  gap: 4px;
  margin-bottom: 8px;
}
.price-main {
  font-size: 32px;
  font-weight: 700;
}
.price-period {
  font-size: 14px;
  opacity: 0.8;
}
.plan-validity {
  font-size: 13px;
  opacity: 0.9;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.quota-card {
  margin: 0 16px 16px;
  background: #fff;
  padding: 16px;
  border-radius: 12px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
}
.quota-item {
  margin-bottom: 16px;
}
.quota-item:last-child { margin-bottom: 0; }
.quota-header {
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
}
.quota-label {
  font-size: 14px;
  color: #333;
  font-weight: 500;
}
.quota-value {
  font-size: 13px;
  color: #666;
}
.quota-bar {
  height: 8px;
  background: #e5e7eb;
  border-radius: 4px;
  overflow: hidden;
}
.quota-fill {
  height: 100%;
  border-radius: 4px;
  transition: width 0.3s;
}
.quota-fill.quota-normal { background: linear-gradient(90deg, #10b981, #059669); }
.quota-fill.quota-warning { background: linear-gradient(90deg, #f59e0b, #d97706); }
.quota-fill.quota-exceeded { background: linear-gradient(90deg, #ef4444, #dc2626); }
.quota-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 4px;
}
.quota-percent {
  font-size: 12px;
  color: #666;
}
.quota-warning {
  font-size: 12px;
  color: #f59e0b;
  font-weight: 500;
}
.plans-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 0 16px;
  margin-bottom: 16px;
}
.plan-item {
  background: #fff;
  padding: 16px;
  border-radius: 12px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
  border: 2px solid transparent;
}
.plan-item.plan-current {
  border-color: #6366f1;
  background: #f5f3ff;
}
.plan-name {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  margin-bottom: 4px;
}
.plan-price {
  font-size: 14px;
  color: #6366f1;
  font-weight: 500;
  margin-bottom: 8px;
}
.plan-features {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 12px;
}
.feature-tag {
  font-size: 11px;
  padding: 2px 8px;
  background: #f3f4f6;
  border-radius: 10px;
  color: #666;
}
.action-buttons {
  padding: 0 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 16px;
}
.billing-list {
  padding: 0 16px;
}
.billing-item {
  background: #fff;
  padding: 12px 16px;
  border-radius: 10px;
  margin-bottom: 8px;
  box-shadow: 0 2px 4px rgba(0, 0, 0, 0.05);
}
.billing-header {
  display: flex;
  justify-content: space-between;
  margin-bottom: 6px;
}
.billing-period {
  font-size: 14px;
  font-weight: 500;
  color: #333;
}
.billing-amount {
  font-size: 16px;
  font-weight: 600;
  color: #6366f1;
}
.billing-details {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.billing-status {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
}
.billing-status.paid { background: #d1fae5; color: #065f46; }
.billing-status.pending { background: #fef3c7; color: #92400e; }
.billing-status.overdue { background: #fee2e2; color: #991b1b; }
.billing-date {
  font-size: 12px;
  color: #999;
}
</style>
