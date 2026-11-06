<template>
  <van-nav-bar :title="$t('profile.title')" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed>
    <template #right>
      <LanguageToggle :compact="true" />
    </template>
  </van-nav-bar>

  <!-- 无障碍面板入口 -->
  <van-button
    type="default"
    size="small"
    icon="setting-o"
    class="a11y-toggle-btn"
    @click="showA11yPanel = true"
    :aria-label="$t('profile.a11y')"
  >
    {{ $t('profile.a11y') }}
  </van-button>

  <A11yPanel v-model:show="showA11yPanel" />

  <view class="profile-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="8">
          <!-- 用户头像区 -->
          <view class="profile-header">
            <view class="avatar" :style="{ backgroundImage: user.avatar ? `url(${user.avatar})` : '' }">
              <van-icon v-if="!user.avatar" name="user-o" size="40" color="#fff" />
            </view>
            <view class="user-info">
              <view class="nickname">{{ user.nickname || '塑链用户' }}</view>
              <view class="user-id">ID: {{ user.id || '-' }}</view>
              <view class="join-date">加入时间: {{ formatDate(user.created_at) }}</view>
            </view>
          </view>

          <!-- 成就徽章 -->
          <view class="section-title">{{ $t('profile.badges') }}</view>
          <view class="badge-grid">
            <view
              v-for="badge in badges"
              :key="badge.key"
              class="badge-item"
              :class="{ earned: badge.earned }"
            >
              <view class="badge-icon" :class="badgeColor(badge.type)">
                <van-icon :name="badge.icon" size="24" />
              </view>
              <view class="badge-name">{{ badge.name }}</view>
              <view v-if="badge.earned" class="badge-date">{{ formatDate(badge.earned_at) }}</view>
            </view>
          </view>

          <!-- 减碳里程碑 -->
          <view class="section-title">{{ $t('profile.milestones') }}</view>
          <view class="milestone-list">
            <view
              v-for="m in milestones"
              :key="m.carbon_kg"
              class="milestone-item"
              :class="{ reached: m.reached }"
            >
              <van-icon :name="m.reached ? 'success' : 'clock-o'" />
              <view class="milestone-label">{{ m.label }}</view>
              <view class="milestone-carbon">{{ m.carbon_kg }}kg</view>
            </view>
          </view>

          <!-- 数据统计 -->
          <view class="section-title">{{ $t('profile.stats') }}</view>
          <view class="stats-grid">
            <view class="stat-item">
              <view class="stat-value">{{ stats.total_recycled }}</view>
              <view class="stat-label">{{ $t('profile.total_recycled') }}</view>
            </view>
            <view class="stat-item">
              <view class="stat-value">{{ carbonStatText }}</view>
              <view class="stat-label">{{ $t('profile.carbon_kg') }}</view>
            </view>
            <view class="stat-item">
              <view class="stat-value">{{ stats.points }}</view>
              <view class="stat-label">{{ $t('profile.points') }}</view>
            </view>
            <view class="stat-item">
              <view class="stat-value">{{ certStatText }}</view>
              <view class="stat-label">{{ $t('profile.certificates') }}</view>
            </view>
          </view>

          <van-notice-bar
            v-if="carbonFailed || certsFailed"
            left-icon="info-o"
            text="部分数据加载失败，已用 -- 标记；徽章与里程碑保留上一次结果"
          />

          <!-- 操作入口 -->
          <view class="action-grid">
            <view class="action-item" @click="goTo('/certificate')">
              <van-icon name="award" size="24" color="#10b981" />
              <span>{{ $t('certificate.title') }}</span>
            </view>
            <view class="action-item" @click="goTo('/points-ledger')">
              <van-icon name="records" size="24" color="#3b82f6" />
              <span>{{ $t('payment.history') }}</span>
            </view>
            <view class="action-item" @click="goTo('/gamification')">
              <van-icon name="fire-o" size="24" color="#f59e0b" />
              <span>{{ $t('gamification.title') }}</span>
            </view>
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, onMounted, computed } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import api from '@/api'
import { getMyCertificates } from '@/api/certificate'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import LanguageToggle from '@/components/i18n/LanguageToggle.vue'
import A11yPanel from '@/components/i18n/A11yPanel.vue'
import { useI18nStore } from '@/locale/i18n'
import { getA11yPrefs, setProfile, isReducedMotion } from '@/utils/a11yPrefs'
import { evaluateBadges } from '@/utils/badgeRules'

const router = useRouter()
const store = useI18nStore()
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const carbonFailed = ref(false)
const certsFailed = ref(false)
const carbonStatText = computed(() => (carbonFailed.value ? '--' : stats.value.carbon_kg.toFixed(1)))
const certStatText = computed(() => (certsFailed.value ? '--' : String(stats.value.certificates)))
const showA11yPanel = ref(false)
const user = ref({})
const stats = ref({
  total_recycled: 0,
  recycled_count: 0,
  carbon_kg: 0,
  points: 0,
  certificates: 0,
})
const badges = ref([
  { key: 'first_recycle', name: '首次回收', icon: 'success', type: 'achievement', earned: false },
  { key: 'recycle_10', name: '回收10次', icon: 'medal-o', type: 'achievement', earned: false },
  { key: 'recycle_100', name: '回收100次', icon: 'checked', type: 'achievement', earned: false },
  { key: 'carbon_10kg', name: '减碳10kg', icon: 'leaf', type: 'carbon', earned: false },
  { key: 'carbon_100kg', name: '减碳100kg', icon: 'fire', type: 'carbon', earned: false },
  { key: 'cert_1', name: '获得证书', icon: 'award', type: 'certificate', earned: false },
])
const milestones = ref([
  { carbon_kg: 10, label: '减塑新星', reached: false },
  { carbon_kg: 50, label: '环保达人', reached: false },
  { carbon_kg: 100, label: '绿色先锋', reached: false },
  { carbon_kg: 500, label: '减碳专家', reached: false },
  { carbon_kg: 1000, label: '地球卫士', reached: false },
])

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString('zh-CN')
}

function badgeColor(type) {
  const colors = {
    achievement: 'bg-blue',
    carbon: 'bg-green',
    certificate: 'bg-gold',
  }
  return colors[type] || 'bg-gray'
}

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  carbonFailed.value = false
  certsFailed.value = false
  try {
    const me = await api.getUserMe().catch(() => null)
    // GET /users/me 返回 { user }；用户字段都在这层里面。
    const meUser = me && me.user
    if (meUser) {
      user.value = meUser
      // 减碳量不在 /users/me 上：真实来源是 GET /carbon-accounts/me 的 account 层；
      // 证书同理来自 GET /certificates/me。读 user 上的同名字段恒为 undefined，
      // 会让「减碳 0kg / 0 张证书」这种假数字长期挂展示。
      const [carbon, certs] = await Promise.all([
        api.getCarbonAccount().catch(() => {
          carbonFailed.value = true
          return null
        }),
        getMyCertificates().catch(() => {
          certsFailed.value = true
          return null
        }),
      ])
      const carbonAccount = carbon && carbon.account
      stats.value = {
        total_recycled: Number(meUser.total_recycled_kg) || 0,
        // 徽章 recycle_10/100 的唯一判据：服务端核验通过时原子累加的次数。
        recycled_count: Number(meUser.total_recycled_count) || 0,
        carbon_kg: Number(carbonAccount && carbonAccount.total_carbon_reduction_kg) || 0,
        points: Number(meUser.points_balance) || 0,
        certificates: Array.isArray(certs && certs.certificates) ? certs.certificates.length : 0,
      }
      // 碳量与证书接口失败时不能按 0 重算徽章：那会把已获得的徽章翻成未获得。
      // 失败侧只展示 --，并保留上一次的徽章/里程碑状态。
      if (!carbonFailed.value && !certsFailed.value) {
        updateBadges()
      }
    }
  } catch (e) {
    error.value = e?.message || '加载失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

function updateBadges() {
  const carbon = stats.value.carbon_kg

  // 次数徽章按 recycled_count 判定，重量只用于里程碑展示（见 utils/badgeRules.js）。
  badges.value = evaluateBadges(badges.value, {
    recycledCount: stats.value.recycled_count,
    carbonKg: carbon,
    certificates: stats.value.certificates,
  })

  // Update milestones
  milestones.value = milestones.value.map(m => ({
    ...m,
    reached: carbon >= m.carbon_kg,
  }))
}

function goTo(path) {
  router.push(path)
}

function toggleA11y() {
  showA11yPanel.value = !showA11yPanel.value
}

onMounted(load)
</script>

<style scoped>
.profile-page {
  padding-bottom: 24px;
}
.profile-header {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 24px 16px;
  background: linear-gradient(135deg, #10b981, #059669);
  color: #fff;
}
.avatar {
  width: 72px;
  height: 72px;
  border-radius: 50%;
  background: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;
}
.avatar image {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.user-info {
  flex: 1;
}
.nickname {
  font-size: 20px;
  font-weight: 700;
}
.user-id {
  font-size: 13px;
  opacity: 0.8;
  margin-top: 4px;
}
.join-date {
  font-size: 12px;
  opacity: 0.7;
  margin-top: 2px;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.badge-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding: 0 16px;
}
.badge-item {
  width: calc(33.333% - 8px);
  background: #fff;
  padding: 12px;
  border-radius: 12px;
  text-align: center;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.badge-icon {
  width: 40px;
  height: 40px;
  border-radius: 50%;
  margin: 0 auto 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
}
.bg-blue { background: #3b82f6; }
.bg-green { background: #10b981; }
.bg-gold { background: #f59e0b; }
.bg-gray { background: #9ca3af; }
.badge-name {
  font-size: 12px;
  color: #333;
  font-weight: 500;
}
.badge-date {
  font-size: 10px;
  color: #999;
  margin-top: 4px;
}
.milestone-list {
  padding: 0 16px;
}
.milestone-item {
  display: flex;
  align-items: center;
  gap: 10px;
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 8px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.milestone-item.reached {
  border-left: 4px solid #10b981;
}
.milestone-label {
  flex: 1;
  font-size: 14px;
  color: #333;
  font-weight: 500;
}
.milestone-carbon {
  font-size: 13px;
  color: #10b981;
  font-weight: 600;
}
.stats-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
  padding: 0 16px;
}
.stat-item {
  background: #fff;
  padding: 14px 8px;
  border-radius: 12px;
  text-align: center;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.stat-value {
  font-size: 18px;
  font-weight: 700;
  color: #10b981;
}
.stat-label {
  font-size: 11px;
  color: #666;
  margin-top: 4px;
}
.action-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
  padding: 16px;
}
.action-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 16px 8px;
  background: #fff;
  border-radius: 12px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
  font-size: 12px;
  color: #666;
}

.a11y-toggle-btn {
  position: fixed;
  bottom: 24px;
  right: 24px;
  z-index: 1000;
  border-radius: 50%;
  width: 48px;
  height: 48px;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
}
</style>
