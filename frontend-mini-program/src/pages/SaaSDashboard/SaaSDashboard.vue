<template>
  <van-nav-bar :title="t('saas.title')" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed />

  <view class="saas-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="8">
          <!-- 租户概览 -->
          <view class="overview-card">
            <view class="overview-title">{{ t('saas.overview_title') }}</view>
            <view class="overview-stats">
              <view class="stat-item">
                <view class="stat-num">{{ tenants.length }}</view>
                <view class="stat-label">{{ t('saas.total_tenants') }}</view>
              </view>
              <view class="stat-item">
                <view class="stat-num">{{ activeCount }}</view>
                <view class="stat-label">{{ t('saas.active') }}</view>
              </view>
              <view class="stat-item">
                <view class="stat-num">{{ suspendedCount }}</view>
                <view class="stat-label">{{ t('saas.suspended') }}</view>
              </view>
            </view>
          </view>

          <!-- 套餐分布 -->
          <view class="section-title">{{ t('saas.plan_distribution') }}</view>
          <view class="plan-grid">
            <view
              v-for="(count, plan) in planDistribution"
              :key="plan"
              class="plan-item"
              :class="`plan-${plan}`"
            >
              <view class="plan-name">{{ planNames[plan] || plan }}</view>
              <view class="plan-count">{{ count }}</view>
            </view>
          </view>

          <!-- 租户列表 -->
          <view class="section-title">{{ t('saas.tenant_list') }}</view>
          <view class="tenant-list">
            <view
              v-for="tenant in tenants"
              :key="tenant.id"
              class="tenant-item"
              :class="`status-${tenant.status}`"
              @click="goToTenant(tenant.id)"
            >
              <view class="tenant-header">
                <view class="tenant-name">{{ tenant.name }}</view>
                <view class="tenant-plan">{{ planNames[tenant.plan_code] }}</view>
              </view>
              <view class="tenant-meta">
                <span>{{ formatDate(tenant.created_at) }}</span>
                <span class="status-badge" :class="tenant.status">{{ statusText(tenant.status) }}</span>
              </view>
              <view class="tenant-features">
                <van-tag
                  v-for="feat in tenant.features.slice(0, 3)"
                  :key="feat"
                  size="small"
                  type="primary"
                  plain
                >
                  {{ feat }}
                </van-tag>
              </view>
            </view>
            <van-empty v-if="!tenants.length" :description="t('saas.no_tenants')" />
          </view>

          <!-- 使用统计 -->
          <view class="section-title">{{ t('saas.usage') }}</view>
          <view class="usage-card">
            <view class="usage-item">
              <view class="usage-label">{{ t('saas.api_usage') }}</view>
              <view class="usage-bar">
                <view class="usage-fill" :style="{ width: usagePct + '%' }"></view>
              </view>
              <view class="usage-value">{{ usagePct }}%</view>
            </view>
            <view class="usage-item">
              <view class="usage-label">{{ t('saas.passport_generation') }}</view>
              <view class="usage-bar">
                <view class="usage-fill" :style="{ width: passportPct + '%' }"></view>
              </view>
              <view class="usage-value">{{ passportPct }}%</view>
            </view>
          </view>

          <!-- 订阅管理入口 -->
          <view class="section-title">{{ t('saas.subscription') }}</view>
          <view class="subscription-cta" @click="router.push('/subscription')">
            <view class="cta-content">
              <view class="cta-title">{{ t('saas.manage_subscription') }}</view>
              <view class="cta-desc">{{ subscription ? subscription.plan_code : t('saas.free_plan') }}</view>
            </view>
            <van-icon name="arrow" size="20" color="#999" />
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { useI18nStore } from '@/locale/i18n'
import { useSaaSSubscriptionStore } from '@/store/saas'
import { listTenants } from '@/api/saas'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const { t } = useI18nStore()
const saasStore = useSaaSSubscriptionStore()

const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const tenants = ref([])

const planNames = {
  free: '免费版',
  starter: '入门版',
  professional: '专业版',
  enterprise: '企业版',
}

const activeCount = computed(() => tenants.value.filter(t => t.status === 'active').length)
const suspendedCount = computed(() => tenants.value.filter(t => t.status === 'suspended').length)

const planDistribution = computed(() => {
  const dist = {}
  tenants.value.forEach(t => {
    dist[t.plan_code] = (dist[t.plan_code] || 0) + 1
  })
  return dist
})

const usagePct = computed(() => {
  const q = saasStore.quotaStatus?.api_calls
  return q ? Math.min(100, Math.round(q.percentage)) : 25
})
const passportPct = computed(() => {
  const q = saasStore.quotaStatus?.passports
  return q ? Math.min(100, Math.round(q.percentage)) : 45
})

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString('zh-CN')
}

function statusText(status) {
  const map = { active: 'status_active', suspended: 'status_suspended', expired: 'status_expired' }
  return t(`saas.${map[status]}`) || status
}

function goToTenant(id) {
  router.push(`/saas/tenant/${id}`)
}

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  try {
    await Promise.all([
      listTenants({ limit: 50 }).then(r => { tenants.value = r.tenants || [] }),
      saasStore.loadSubscription(),
    ])
  } catch (e) {
    error.value = e?.message || t('saas.load_failed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.saas-page {
  padding-bottom: 24px;
}
.overview-card {
  background: linear-gradient(135deg, #6366f1, #4f46e5);
  color: #fff;
  margin: 16px;
  padding: 20px;
  border-radius: 16px;
  box-shadow: 0 4px 12px rgba(99, 102, 241, 0.3);
}
.overview-title {
  font-size: 14px;
  opacity: 0.9;
  margin-bottom: 12px;
}
.overview-stats {
  display: flex;
  gap: 24px;
}
.stat-item {
  text-align: center;
}
.stat-num {
  font-size: 24px;
  font-weight: 700;
  line-height: 1.2;
}
.stat-label {
  font-size: 12px;
  opacity: 0.8;
  margin-top: 4px;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.plan-grid {
  display: flex;
  gap: 12px;
  padding: 0 16px;
  margin-bottom: 16px;
}
.plan-item {
  flex: 1;
  padding: 16px;
  border-radius: 12px;
  text-align: center;
  color: #fff;
}
.plan-item.plan-free { background: #6b7280; }
.plan-item.plan-starter { background: #3b82f6; }
.plan-item.plan-professional { background: #8b5cf6; }
.plan-item.plan-enterprise { background: #f59e0b; }
.plan-name {
  font-size: 13px;
  opacity: 0.9;
}
.plan-count {
  font-size: 24px;
  font-weight: 700;
  margin-top: 4px;
}
.tenant-list {
  padding: 0 16px;
}
.tenant-item {
  background: #fff;
  padding: 16px;
  border-radius: 12px;
  margin-bottom: 12px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
}
.tenant-item.status-active { border-left: 4px solid #10b981; }
.tenant-item.status-suspended { border-left: 4px solid #f59e0b; }
.tenant-item.status-expired { border-left: 4px solid #ef4444; }
.tenant-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}
.tenant-name {
  font-size: 15px;
  font-weight: 600;
  color: #333;
}
.tenant-plan {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 12px;
  background: #e0e7ff;
  color: #4f46e5;
}
.tenant-meta {
  font-size: 12px;
  color: #666;
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
}
.status-badge {
  padding: 2px 8px;
  border-radius: 10px;
  font-size: 11px;
}
.status-badge.active { background: #d1fae5; color: #065f46; }
.status-badge.suspended { background: #fef3c7; color: #92400e; }
.status-badge.expired { background: #fee2e2; color: #991b1b; }
.tenant-features {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.usage-card {
  margin: 0 16px 16px;
  background: #fff;
  padding: 16px;
  border-radius: 12px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
}
.usage-item {
  margin-bottom: 12px;
}
.usage-item:last-child { margin-bottom: 0; }
.usage-label {
  font-size: 13px;
  color: #666;
  margin-bottom: 6px;
}
.usage-bar {
  height: 8px;
  background: #e5e7eb;
  border-radius: 4px;
  overflow: hidden;
  position: relative;
}
.usage-fill {
  height: 100%;
  background: linear-gradient(90deg, #10b981, #059669);
  border-radius: 4px;
  transition: width 0.3s;
}
.usage-value {
  font-size: 12px;
  color: #666;
  margin-top: 4px;
  text-align: right;
}
</style>
