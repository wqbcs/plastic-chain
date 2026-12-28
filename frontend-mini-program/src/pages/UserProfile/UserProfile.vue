<template>
  <van-nav-bar :title="$t('profile.title')" :left-text="$t('profile.back')" left-arrow @click-left="router.back()" :border="false" fixed>
    <template #right>
      <LanguageToggle :compact="true" />
    </template>
  </van-nav-bar>

  <view class="profile-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="8">
          <!-- 用户头像区 -->
          <view class="profile-header">
            <view class="avatar" :style="{ backgroundImage: user.avatar ? `url(${user.avatar})` : '' }">
              <van-icon v-if="!user.avatar" name="user-o" size="40" color="var(--su-primary)" />
            </view>
            <view class="user-info">
              <view class="nickname">{{ user.nickname || $t('profile.default_name') }}</view>
              <!-- 原先这里印「ID: 68」——内部自增主键，对用户没有意义，
                   唯一作用是把系统编号暴露在脸上。加入时间才是用户认得的坐标。 -->
              <view class="join-date">{{ $t('profile.joined_at', { date: formatDate(user.created_at) }) }}</view>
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
              <view class="badge-icon" :class="[badgeColor(badge.type), { 'badge-icon--locked': !badge.earned }]">
                <van-icon :name="badge.icon" size="24" />
              </view>
              <view class="badge-name">{{ badge.name }}</view>
              <view v-if="!badge.earned" class="badge-locked">{{ $t('profile.badge_locked') }}</view>
            </view>
            <view v-if="!badges.length" class="badge-empty">
              {{ badgesFailed ? $t('profile.badge_load_failed') : $t('profile.badge_empty') }}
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
              <van-icon :name="m.reached ? 'success' : 'clock-o'" :color="m.reached ? 'var(--su-primary)' : 'var(--su-text-3)'" />
              <view class="milestone-label">{{ $t(m.labelKey) }}</view>
              <!-- 只印「10kg」阈值看不出走到哪：左上角的对勾只管「到没到」，
                   差多少全靠用户自己拿 2.5 和 10 心算。这里直接把进度写在右侧。 -->
              <view class="milestone-carbon" :class="{ 'milestone-carbon--reached': m.reached }">
                {{ m.reached ? $t('profile.milestone_reached') : milestoneProgressText(m) }}
              </view>
            </view>
          </view>

          <!-- 数据统计 -->
          <view class="section-title">{{ $t('profile.stats') }}</view>
          <view class="stats-grid">
            <view class="stat-item">
              <!-- 标签是「累计投放(次)」，就必须放次数。这里原先是 stats.total_recycled，
                   那是**总重量 kg**，于是页面出现「2.5 次」这种小数次数（实拍抓到）。 -->
              <view class="stat-value">{{ stats.recycled_count }}</view>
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
            :text="$t('profile.partial_failed')"
          />

          <!-- 操作入口 -->
          <view class="action-grid">
            <view class="action-item" @click="goTo('/certificate')">
              <van-icon name="award" size="24" color="var(--su-primary)" />
              <span>{{ $t('certificate.title') }}</span>
            </view>
            <view class="action-item" @click="goTo('/points-ledger')">
              <van-icon name="records" size="24" color="#3b82f6" />
              <span>{{ $t('payment.history') }}</span>
            </view>
            <view class="action-item" @click="goTo('/gamification')">
              <van-icon name="fire-o" size="24" color="var(--su-accent)" />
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
import api from '@/api'
import { getMyCertificates } from '@/api/certificate'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import LanguageToggle from '@/components/i18n/LanguageToggle.vue'
import { useI18nStore } from '@/locale/i18n'
import { userFacingError } from '@/utils/apiFailure'

const router = useRouter()
const { t, locale } = useI18nStore()
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const carbonFailed = ref(false)
const certsFailed = ref(false)
const badgesFailed = ref(false)
const carbonStatText = computed(() => (carbonFailed.value ? '--' : stats.value.carbon_kg.toFixed(1)))
const certStatText = computed(() => (certsFailed.value ? '--' : String(stats.value.certificates)))
const user = ref({})
const stats = ref({
  total_recycled: 0,
  recycled_count: 0,
  carbon_kg: 0,
  points: 0,
  certificates: 0,
})
// 徽章以 GET /profile/badges 为唯一事实来源；前端只负责展示样式映射，
// 不再本地推导 earned（本地推导会与后端规则漂移，接口失败时还会误判）。
const BADGE_STYLES = {
  first_recycle: { icon: 'success', type: 'achievement' },
  heavy_recycler: { icon: 'medal-o', type: 'achievement' },
  top_ten: { icon: 'star-o', type: 'carbon' },
  inviter: { icon: 'friends-o', type: 'certificate' },
}
const badges = ref([])
const milestones = ref([
  { carbon_kg: 10, labelKey: 'profile.milestone_10', reached: false },
  { carbon_kg: 50, labelKey: 'profile.milestone_50', reached: false },
  { carbon_kg: 100, labelKey: 'profile.milestone_100', reached: false },
  { carbon_kg: 500, labelKey: 'profile.milestone_500', reached: false },
  { carbon_kg: 1000, labelKey: 'profile.milestone_1000', reached: false },
])

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString(locale.value)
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
  badgesFailed.value = false
  try {
    const me = await api.getUserMe().catch(() => null)
    // GET /users/me 返回 { user }；用户字段都在这层里面。
    const meUser = me && me.user
    if (meUser) {
      user.value = meUser
      // 减碳量不在 /users/me 上：真实来源是 GET /carbon-accounts/me 的 account 层；
      // 证书同理来自 GET /certificates/me。读 user 上的同名字段恒为 undefined，
      // 会让「减碳 0kg / 0 张证书」这种假数字长期挂展示。
      const [carbon, certs, badgeData] = await Promise.all([
        api.getCarbonAccount().catch(() => {
          carbonFailed.value = true
          return null
        }),
        getMyCertificates().catch(() => {
          certsFailed.value = true
          return null
        }),
        api.getBadges().catch(() => {
          badgesFailed.value = true
          return null
        }),
      ])
      const carbonAccount = carbon && carbon.account
      stats.value = {
        total_recycled: Number(meUser.total_recycled_kg) || 0,
        // 回收次数：服务端核验通过时原子累加，仅用于展示。
        recycled_count: Number(meUser.total_recycled_count) || 0,
        carbon_kg: Number(carbonAccount && carbonAccount.total_carbon_reduction_kg) || 0,
        points: Number(meUser.points_balance) || 0,
        certificates: Array.isArray(certs && certs.certificates) ? certs.certificates.length : 0,
      }
      // 徽章以服务端返回为准，前端只映射图标；失败时不重算、不伪造。
      if (Array.isArray(badgeData && badgeData.badges)) {
        badges.value = badgeData.badges.map((b) => ({
          key: b.key,
          name: b.name,
          earned: Boolean(b.earned),
          ...(BADGE_STYLES[b.key] || { icon: 'medal-o', type: 'achievement' }),
        }))
      }
      // 里程碑是纯本地展示（由真实减碳量派生），碳量失败时保留上一次结果。
      if (!carbonFailed.value) {
        updateMilestones()
      }
    }
  } catch (e) {
    error.value = userFacingError(e, t, 'profile.load_failed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

function updateMilestones() {
  const carbon = stats.value.carbon_kg
  milestones.value = milestones.value.map(m => ({
    ...m,
    reached: carbon >= m.carbon_kg,
  }))
}

/**
 * 未达成里程碑的进度文案：「7.5 / 10 kg」。
 * 当前值按阈值封顶（减碳 12kg 时 10kg 那一档显示 10 / 10 并打勾，不是 12 / 10）。
 */
function milestoneProgressText(m) {
  const current = Math.min(stats.value.carbon_kg, m.carbon_kg)
  return `${current.toFixed(1)} / ${m.carbon_kg} kg`
}

function goTo(path) {
  router.push(path)
}

onMounted(load)
</script>

<style scoped>
.profile-page {
  padding-top: 46px;
  padding-bottom: 24px;
}
.profile-header {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 24px 16px;
  background: linear-gradient(135deg, var(--su-primary-deep) 0%, var(--su-primary) 100%);
  color: #fff;
}
.avatar {
  width: 72px;
  height: 72px;
  border-radius: 50%;
  background: var(--su-primary-tint);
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
  color: var(--su-text-1);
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
  background: var(--su-surface);
  padding: 12px;
  border-radius: var(--su-radius-card);
  text-align: center;
  box-shadow: var(--su-shadow);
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
.bg-green { background: var(--su-primary); }
.bg-gold { background: var(--su-accent); }
.bg-gray { background: var(--su-text-3); }
/* 未获得的徽章必须一眼看出没拿到：模板一直在挂 .earned，但样式表里
   从来没有对应规则 —— 2.5kg 的用户看到「百公斤达人」也是实心蓝，
   等于把还没拿到的奖章提前发了（实拍抓到）。改成虚线空圈 + 灰图标。 */
.badge-icon.badge-icon--locked {
  background: transparent;
  border: 1px dashed var(--su-line);
  color: var(--su-text-3);
}
.badge-item:not(.earned) .badge-name {
  color: var(--su-text-3);
  font-weight: 400;
}
.badge-item:not(.earned) {
  box-shadow: none;
  background: rgba(46, 74, 58, 0.04);
}
.badge-locked {
  font-size: 10px;
  color: var(--su-text-3);
  margin-top: 2px;
}
.badge-name {
  font-size: 12px;
  color: var(--su-text-1);
  font-weight: 500;
}
.badge-date {
  font-size: 10px;
  color: var(--su-text-3);
  margin-top: 4px;
}
.milestone-list {
  padding: 0 16px;
}
.milestone-item {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--su-surface);
  padding: 14px;
  border-radius: var(--su-radius-card);
  margin-bottom: 8px;
  box-shadow: var(--su-shadow);
}
.milestone-item.reached {
  border-left: 4px solid var(--su-primary);
}
.milestone-label {
  flex: 1;
  font-size: 14px;
  color: var(--su-text-1);
  font-weight: 500;
}
.milestone-carbon {
  font-size: 13px;
  color: var(--su-text-2);
  font-weight: 600;
}
.milestone-carbon--reached {
  color: var(--su-primary);
}
.stats-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
  padding: 0 16px;
}
.stat-item {
  background: var(--su-surface);
  padding: 14px 8px;
  border-radius: var(--su-radius-card);
  text-align: center;
  box-shadow: var(--su-shadow);
}
.stat-value {
  font-size: 18px;
  font-weight: 700;
  color: var(--su-primary);
}
.stat-label {
  font-size: 11px;
  color: var(--su-text-2);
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
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  font-size: 12px;
  color: var(--su-text-2);
}

/* 无障碍入口只在全局 A11yToolbar 里挂一个：同一页面放两套面板
   （页面级浮球 + 全局工具栏）会让人分不清哪个真的改了字号。 */
</style>
