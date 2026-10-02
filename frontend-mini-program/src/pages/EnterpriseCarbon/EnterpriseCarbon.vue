<template>
  <van-nav-bar title="企业碳资产" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed>
    <template #right>
      <van-button size="small" type="primary" @click="showQuotaModal = true">分配配额</van-button>
    </template>
  </van-nav-bar>

  <view class="enterprise-carbon-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="10">
          <!-- 账户概览 -->
          <view class="account-card">
            <view class="account-header">
              <view class="account-name">{{ account?.org_name || '企业碳账户' }}</view>
              <view class="account-badge" :class="quotaStatus">
                {{ quotaStatusText }}
              </view>
            </view>
            <view class="account-stats">
              <view class="stat">
                <view class="stat-value">{{ quota?.allocated_kg?.toFixed(1) || 0 }}</view>
                <view class="stat-label">配额(kg)</view>
              </view>
              <view class="stat">
                <view class="stat-value">{{ quota?.used_kg?.toFixed(1) || 0 }}</view>
                <view class="stat-label">已用(kg)</view>
              </view>
              <view class="stat">
                <view class="stat-value">{{ quota?.remaining_kg?.toFixed(1) || 0 }}</view>
                <view class="stat-label">剩余(kg)</view>
              </view>
            </view>
            <van-progress
              :percentage="quota?.usage_percent || 0"
              :show-pivot="false"
              color="#10b981"
              track-color="#e8f5e9"
              stroke-width="8"
            />
          </view>

          <!-- 碳信用额度 -->
          <view class="section-title">碳信用额度</view>
          <view class="credits-list">
            <view
              v-for="credit in credits"
              :key="credit.id"
              class="credit-item"
            >
              <van-icon name="award" size="20" color="#10b981" />
              <view class="credit-info">
                <view class="credit-source">{{ credit.source }}</view>
                <view class="credit-cert">{{ credit.certificate_no }}</view>
              </view>
              <view class="credit-amount">{{ credit.quantity_kg.toFixed(1) }} kg</view>
            </view>
            <van-empty v-if="!credits.length" description="暂无碳信用" />
          </view>

          <!-- 碳配额历史 -->
          <view class="section-title">配额历史</view>
          <view class="quota-list">
            <view
              v-for="q in quotas"
              :key="q.period_start"
              class="quota-item"
              :class="`quota-${q.status?.toLowerCase()}`"
            >
              <view class="quota-period">{{ q.period_start }} ~ {{ q.period_end }}</view>
              <view class="quota-details">
                <span>配额 {{ q.allocated_kg.toFixed(1) }}kg</span>
                <span>已用 {{ q.used_kg.toFixed(1) }}kg</span>
                <span>剩余 {{ q.remaining_kg.toFixed(1) }}kg</span>
              </view>
              <view class="quota-percent">{{ q.usage_percent.toFixed(1) }}%</view>
            </view>
            <van-empty v-if="!quotas.length" description="暂无配额记录" />
          </view>

          <!-- 碳报告 -->
          <view class="section-title">碳报告</view>
          <view class="reports-list">
            <view
              v-for="report in reports"
              :key="report.id"
              class="report-item"
            >
              <view class="report-period">{{ report.period }}</view>
              <view class="report-stats">
                <span>排放 {{ report.total_emission_kg.toFixed(1) }}kg</span>
                <span>减排 {{ report.total_reduction_kg.toFixed(1) }}kg</span>
              </view>
            </view>
            <van-empty v-if="!reports.length" description="暂无碳报告" />
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>

    <!-- 分配配额弹窗 -->
    <van-popup v-model:show="showQuotaModal" position="bottom" round>
      <view class="quota-modal">
        <view class="modal-title">分配碳配额</view>
        <van-field v-model="quotaForm.orgId" label="企业ID" placeholder="请输入企业ID" />
        <van-field v-model="quotaForm.quantity" label="配额量(kg)" type="number" placeholder="请输入配额量" />
        <van-field v-model="quotaForm.periodStart" label="开始日期" placeholder="YYYY-MM-DD" />
        <van-field v-model="quotaForm.periodEnd" label="结束日期" placeholder="YYYY-MM-DD" />
        <van-field v-model="quotaForm.description" label="说明" placeholder="可选" />
        <view class="modal-actions">
          <van-button block @click="showQuotaModal = false">取消</van-button>
          <van-button block type="primary" @click="submitQuota">确认分配</van-button>
        </view>
      </view>
    </van-popup>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import {
  getCarbonAccount,
  getCarbonQuotas,
  getCarbonCredits,
  getCarbonReports,
  allocateQuota,
} from '@/api/carbon_asset'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const account = ref(null)
const quota = ref(null)
const quotas = ref([])
const credits = ref([])
const reports = ref([])
const showQuotaModal = ref(false)
const quotaForm = ref({
  orgId: '',
  quantity: '',
  periodStart: '',
  periodEnd: '',
  description: '',
})

const quotaStatus = computed(() => {
  if (!quota.value) return 'normal'
  switch (quota.value.status) {
    case 'WARNING': return 'warning'
    case 'EXCEEDED': return 'exceeded'
    default: return 'normal'
  }
})

const quotaStatusText = computed(() => {
  if (!quota.value) return '正常'
  switch (quota.value.status) {
    case 'WARNING': return '预警'
    case 'EXCEEDED': return '超限'
    default: return '正常'
  }
})

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  try {
    // Default to org ID 1 for demo
    const orgID = 1
    const [acc, qs, cs, rs] = await Promise.all([
      getCarbonAccount(orgID).catch(() => null),
      getCarbonQuotas(orgID).catch(() => []),
      getCarbonCredits(orgID).catch(() => []),
      getCarbonReports(orgID).catch(() => []),
    ])
    account.value = acc
    quota.value = qs[0] || null
    quotas.value = qs
    credits.value = cs
    reports.value = rs
  } catch (e) {
    error.value = e?.message || '加载失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function submitQuota() {
  try {
    await allocateQuota({
      org_id: Number(quotaForm.value.orgId),
      quantity_kg: Number(quotaForm.value.quantity),
      period_start: quotaForm.value.periodStart,
      period_end: quotaForm.value.periodEnd,
      description: quotaForm.value.description,
    })
    Toast.success('配额分配成功')
    showQuotaModal.value = false
    await load()
  } catch (e) {
    Toast.fail(e?.message || '分配失败')
  }
}

onMounted(load)
</script>

<style scoped>
.enterprise-carbon-page {
  padding-bottom: 24px;
}
.account-card {
  background: #fff;
  margin: 16px;
  padding: 20px;
  border-radius: 16px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.06);
}
.account-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}
.account-name {
  font-size: 18px;
  font-weight: 600;
  color: #333;
}
.account-badge {
  padding: 4px 12px;
  border-radius: 20px;
  font-size: 12px;
  font-weight: 500;
}
.account-badge.normal {
  background: #d1fae5;
  color: #065f46;
}
.account-badge.warning {
  background: #fef3c7;
  color: #92400e;
}
.account-badge.exceeded {
  background: #fee2e2;
  color: #991b1b;
}
.account-stats {
  display: flex;
  gap: 16px;
  margin-bottom: 16px;
}
.stat {
  flex: 1;
  text-align: center;
}
.stat-value {
  font-size: 20px;
  font-weight: 700;
  color: #059669;
}
.stat-label {
  font-size: 12px;
  color: #666;
  margin-top: 4px;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.credits-list, .quota-list, .reports-list {
  padding: 0 16px;
}
.credit-item {
  display: flex;
  align-items: center;
  gap: 10px;
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 10px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.credit-info {
  flex: 1;
}
.credit-source {
  font-size: 14px;
  font-weight: 500;
  color: #333;
}
.credit-cert {
  font-size: 12px;
  color: #999;
  margin-top: 2px;
  font-family: monospace;
}
.credit-amount {
  font-size: 14px;
  font-weight: 600;
  color: #059669;
}
.quota-item {
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 10px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.quota-item.quota-warning {
  border-left: 4px solid #f59e0b;
}
.quota-item.quota-exceeded {
  border-left: 4px solid #ef4444;
}
.quota-item.quota-normal {
  border-left: 4px solid #10b981;
}
.quota-period {
  font-size: 14px;
  font-weight: 600;
  color: #333;
}
.quota-details {
  font-size: 12px;
  color: #666;
  margin-top: 6px;
  display: flex;
  gap: 12px;
}
.quota-percent {
  font-size: 13px;
  font-weight: 600;
  color: #059669;
  margin-top: 4px;
}
.report-item {
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 10px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.report-period {
  font-size: 14px;
  font-weight: 600;
  color: #333;
}
.report-stats {
  font-size: 12px;
  color: #666;
  margin-top: 6px;
  display: flex;
  gap: 16px;
}
.quota-modal {
  padding: 20px;
}
.modal-title {
  font-size: 18px;
  font-weight: 600;
  color: #333;
  margin-bottom: 16px;
  text-align: center;
}
.modal-actions {
  margin-top: 20px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
</style>
