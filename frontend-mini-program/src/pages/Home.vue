<template>
  <van-nav-bar :title="greeting" fixed :border="false" safe-area-inset-top>
    <template #right>
      <view class="nav-icons">
        <view class="nav-bell" @click="go('/notification')">
          <van-icon name="bell" size="22" />
          <view v-if="notify.unreadCount" class="bell-badge">{{ badgeText }}</view>
        </view>
        <van-icon name="user-o" size="22" class="nav-user" @click="openUserDrawer" />
      </view>
    </template>
  </van-nav-bar>

  <view class="home-page">
    <!-- UX-1 新手引导：未完成且后端也未标记时浮层展示 -->
    <OnboardingGuide
      v-if="showGuide"
      :steps="onboardingSteps"
      @finish="onOnboardedFinish"
      @skip="onOnboardedSkip"
    />

    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="5">
        <!-- 概览：积分 + 碳减排双卡 -->
        <section class="summary">
          <div class="summary-card">
            <div class="summary-value">{{ pointsText }}</div>
            <div class="summary-label">{{ t('home.my_points') }}</div>
          </div>
          <div class="summary-card secondary">
            <div class="summary-value">{{ carbonText }}<span v-if="!carbonFailed" class="unit">kg</span></div>
            <div class="summary-label">{{ t('home.total_carbon') }}</div>
          </div>
        </section>

        <!-- 数据加载失败时如实提示，不把默认 0 当成真实余额；失败态降级为轻量琥珀小字，不抢成功态注意力 -->
        <van-notice-bar
          v-if="summaryFailed"
          class="summary-tip"
          left-icon="info-o"
          :text="t('home.partial_failed')"
        />

        <!-- 今日动态：只吃 GET /feed/recent 的真实已核销聚合，无数据时如实空态 -->
        <HomeFeed :feed="feed" />

        <!-- 三大功能入口 -->
        <section class="feature-grid">
          <div
            v-for="c in cards"
            :key="c.name"
            class="feature-card"
            @click="go(c.path)"
          >
            <view class="feature-icon-block" :class="`feature-icon-block--${c.tone}`">
              <van-icon :name="c.icon" size="20" />
            </view>
            <div class="feature-name">{{ c.title }}</div>
            <div class="feature-desc">{{ c.desc }}</div>
          </div>
        </section>

        <!-- 邀请有礼：入口指向完整的邀请分享页（含统计与海报），不再只做复制 -->
        <view v-if="store.inviteCode" class="invite-card" @click="goShare">
          <view class="invite-icon">
            <van-icon name="coupon-o" size="20" color="var(--su-accent)" />
          </view>
          <view class="invite-info">
            <div class="invite-label">{{ t('home.my_invite_code') }}</div>
            <div class="invite-code">{{ store.inviteCode }}</div>
          </view>
          <view class="invite-arrow"><van-icon name="arrow" size="16" color="#fff" /></view>
        </view>
      </SkeletonLoader>
    </ErrorBoundary>

    <!-- 用户抽屉 -->
    <van-popup
      v-model:show="store.showUserDrawer"
      position="right"
      class="user-drawer"
    >
      <div class="drawer-inner">
        <div class="drawer-avatar">{{ initial }}</div>
        <div class="drawer-name">{{ nickname || t('home.default_user') }}</div>
        <van-cell-group inset>
          <van-cell :title="t('home.user_id')" :value="String(store.userId || '-')" />
          <van-cell :title="t('home.invite_code')" :value="store.inviteCode || '-'" />
          <van-cell :title="t('home.my_points')" :value="pointsText" />
          <van-cell :title="$t('mall.orders.title')" is-link @click="goExchangeOrders" />
        </van-cell-group>
        <!-- 二级入口：这些页面此前无任何导航入口，用户无法到达 -->
        <van-cell-group inset class="drawer-menu">
          <van-cell
            v-for="m in menu"
            :key="m.name"
            :title="m.title"
            is-link
            @click="openMenu(m.path)"
          />
        </van-cell-group>
        <van-button
          type="danger"
          block
          round
          class="logout-btn"
          @click="onLogout"
        >
          {{ t('home.logout') }}
        </van-button>
      </div>
    </van-popup>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import api from '@/api'
import { useMainStore } from '@/store'
import { useNotificationStore } from '@/store/notification'
import { ONBOARDING_STEPS } from '@/config/onboarding'
import { HOME_CARDS } from '@/config/homeCards'
import { HOME_MENU } from '@/config/homeMenu'
import { getGreeting } from '@/composables/useHomeLogic'
import { NotifySocket, dispatchGameEvent } from '@/utils/ws'
import { deriveWsBase } from '@/utils/wsBase'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import OnboardingGuide from '@/components/OnboardingGuide.vue'
import HomeFeed from '@/components/HomeFeed.vue'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const store = useMainStore()
const notify = useNotificationStore()
const { t } = useI18nStore()

const loading = ref(true)
const error = ref(null)
const nickname = ref('')
const pointsBalance = ref(0)
const carbonKg = ref(0)
const meFailed = ref(false)
const carbonFailed = ref(false)
const pointsText = computed(() => (meFailed.value ? '--' : String(pointsBalance.value)))
const carbonText = computed(() => (carbonFailed.value ? '--' : carbonKg.value))
const summaryFailed = computed(() => meFailed.value || carbonFailed.value)
// 今日动态：仅承载 GET /feed/recent 返回的真实聚合；请求失败保持 null（不展示，
// 也不编造任何数字）。activities 为空时由模板展示如实空态。
const feed = ref(null)

// 功能入口：单一事实来源在 @/config/homeCards，测试会校验每个入口都能命中路由。
const cards = HOME_CARDS
// 抽屉里的二级入口，同样由配置驱动、同样受路由一致性测试保护。
const menu = HOME_MENU

// UX-1：引导步骤文案（来自可配置 onboarding 配置，缺省走默认 3 步）
const onboardingSteps = ONBOARDING_STEPS
// 仅在「本地未完成 且 后端也未标记」时展示引导
const showGuide = computed(() => !store.onboarded)

function onOnboardedFinish() {
  store.setOnboarded(true)
  // 后端标记（PRD ②）：尽力上报，失败静默（本地标记已生效）
  api.markOnboarded().catch(() => {})
}

function onOnboardedSkip() {
  // 跳过同样记为已引导，避免反复打扰（不阻断主流程）
  store.setOnboarded(true)
}

const greeting = computed(() => getGreeting(nickname.value))

// FE-3：红点角标（最多显示 99+）
const badgeText = computed(() => {
  const n = notify.unreadCount
  return n > 99 ? '99+' : String(n)
})

// FE-3：实时通知推送（user:{id} 房间）。
// 浏览器端走原生 WebSocket（NotifySocket）；微信端暂用轮询 refreshStats 兜底，
// 待微信基础库支持 wx.connectSocket 到 /ws/notify 时再统一。
let notifySocket = null

function connectNotifySocket() {
  const token = api.authToken.value || ''
  if (!token) return
  const base = deriveWsBase({ explicit: import.meta.env.VITE_WS_BASE_URL, apiBase: import.meta.env.VITE_API_BASE_URL })
  notifySocket = new NotifySocket({
    url: `${base}/ws/notify?token=${encodeURIComponent(token)}`,
  })
  notifySocket
    .onMessage((msg) => {
      // 先剥离 game_event（OP-3 动画），返回 null 表示已被消费；其余交给通知通道。
      const remaining = dispatchGameEvent(msg)
      if (remaining && remaining.data) {
        notify.pushRealtime(remaining.data)
      }
    })
    .onError(() => {
      /* 静默：退避重连由 NotifySocket 处理 */
    })
    .onClose(() => {
      /* 静默 */
    })
  try {
    notifySocket.connect()
  } catch (e) {
    /* 环境不支持时跳过，轮询兜底 */
  }
}
const initial = computed(() =>
  nickname.value ? nickname.value.slice(0, 1).toUpperCase() : '?'
)

async function load() {
  loading.value = true
  error.value = null
  meFailed.value = false
  carbonFailed.value = false
  try {
    const [me, carbon] = await Promise.all([
      api.getUserMe().catch(() => {
        meFailed.value = true
        return null
      }),
      api.getCarbonAccount().catch(() => {
        carbonFailed.value = true
        return null
      }),
    ])
    // GET /users/me 的响应是 { user: {...} }，不是扁平对象。
    const meUser = me && me.user
    if (meUser) {
      nickname.value = meUser.nickname || ''
      pointsBalance.value = Number(meUser.points_balance) || 0
      if (meUser.id) store.setUserId(meUser.id)
      if (meUser.invite_code) store.setInviteCode(meUser.invite_code)
      // 后端若已标记引导完成（二次进入），以后端为准
      if (typeof meUser.onboarded === 'boolean') store.setOnboarded(meUser.onboarded)
    }
    // GET /carbon-accounts/me 同样包一层 { account }。
    const carbonAccount = carbon && carbon.account
    if (carbonAccount) {
      carbonKg.value = Number(carbonAccount.total_carbon_reduction_kg || 0).toFixed(1)
    }
  } catch (err) {
    error.value = err
  } finally {
    loading.value = false
  }
  // 动态是次要信息，失败不阻断首页；但绝不填伪造值。
  loadFeed()
}

async function loadFeed() {
  try {
    // 原样保存后端 data 块，格式化与空态由 HomeFeed 组件负责；不在此处派生。
    feed.value = (await api.getRecentFeed()) || null
  } catch (e) {
    feed.value = null
  }
}

function go(path) {
  router.push(path)
}

function openUserDrawer() {
  store.showUserDrawer = true
}

// 「我的」抽屉里的兑换订单入口：先收起抽屉再跳转，避免返回时抽屉仍展开。
function goExchangeOrders() {
  store.showUserDrawer = false
  router.push('/exchange-orders')
}

// 抽屉二级入口：同样先收起抽屉，避免从目标页返回时抽屉仍展开。
function openMenu(path) {
  store.showUserDrawer = false
  router.push(path)
}

// 邀请有礼：进入完整的邀请分享页（邀请统计 + 复制 + 海报）。
function goShare() {
  router.push('/share')
}

async function onLogout() {
  await api.logout().catch(() => {})
  store.showUserDrawer = false
  router.replace('/login')
}

onMounted(() => {
  store.loadOnboarding()
  load()
  notify.refreshStats().catch(() => {})
  connectNotifySocket()
})
</script>

<style scoped>
.home-page {
  padding-top: 48px;
  /* 底部留白要整块让开右下角那颗无障碍悬浮球：球 fixed 在 bottom 80px、直径约 55px，
     它的顶边落在视口底往上 135px 处。原来的 24px 留白让球压住「星球解锁」卡，
     100px 时仍会蹭到邀请码卡右上角的箭头（实拍量到 25px 重叠），140px 时只剩 4px 贴边，
     148px 让出 12px 空隙。 */
  padding-bottom: 148px;
  min-height: 100vh;
}
.nav-user {
  cursor: pointer;
}
.nav-icons {
  display: flex;
  align-items: center;
  gap: 16px;
}
.nav-bell {
  position: relative;
  cursor: pointer;
}
.bell-badge {
  position: absolute;
  top: -8px;
  right: -10px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 8px;
  background: var(--su-danger);
  color: #fff;
  font-size: 10px;
  line-height: 16px;
  text-align: center;
  box-sizing: border-box;
}
.summary {
  display: flex;
  gap: 12px;
  padding: 16px;
}
.summary-card {
  flex: 1;
  background: linear-gradient(135deg, var(--su-primary), var(--su-primary-deep));
  color: #fff;
  border-radius: var(--su-radius-card);
  padding: 18px 16px;
  box-shadow: var(--su-shadow);
}
.summary-card.secondary {
  background: var(--su-surface);
  color: var(--su-text-1);
}
.summary-value {
  font-size: 28px;
  font-weight: 700;
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
}
.summary-value .unit {
  font-size: 14px;
  font-weight: 400;
  margin-left: 2px;
}
.summary-label {
  margin-top: 6px;
  font-size: 13px;
  opacity: 0.9;
}
/* 失败态提示：去横幅底色，深琥珀小字单行，避免压过数据卡与功能宫格 */
.summary-tip {
  background: transparent;
  padding: 4px 16px 0;
  font-size: 13px;
  color: var(--su-warn);
}
.summary-tip :deep(.van-notice-bar__text),
.summary-tip :deep(.van-notice-bar__left-icon) {
  color: var(--su-warn);
}
.feature-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 12px;
  padding: 0 16px;
}
.feature-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 16px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  box-shadow: var(--su-shadow);
  cursor: pointer;
}
.feature-icon-block {
  width: 40px;
  height: 40px;
  border-radius: var(--su-radius-icon);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.feature-icon-block--primary {
  background: var(--su-primary);
  color: #fff;
}
.feature-icon-block--accent {
  background: var(--su-accent);
  color: #fff;
}
.feature-icon-block--neutral {
  background: var(--su-primary-tint);
  color: var(--su-primary);
}
.feature-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-1);
}
.feature-desc {
  font-size: 11px;
  color: var(--su-text-2);
}
.invite-card {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 16px 16px 0;
  padding: 16px;
  background: linear-gradient(135deg, var(--su-primary), var(--su-primary-deep));
  color: #fff;
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  cursor: pointer;
}
.invite-info {
  flex: 1;
  min-width: 0;
}
.invite-label {
  font-size: 12px;
  opacity: 0.85;
}
.invite-code {
  margin-top: 4px;
  font-size: 16px;
  font-weight: 600;
  letter-spacing: 0.02em;
}
.invite-arrow {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background: var(--su-accent);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.user-drawer {
  width: 78%;
  max-width: 320px;
}
.drawer-inner {
  padding: 32px 20px;
}
.drawer-avatar {
  width: 64px;
  height: 64px;
  border-radius: 50%;
  background: var(--su-primary);
  color: #fff;
  font-size: 28px;
  font-weight: 700;
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0 auto 12px;
}
.drawer-name {
  text-align: center;
  font-size: 18px;
  font-weight: 600;
  color: var(--su-text-1);
  margin-bottom: 20px;
}
.logout-btn {
  margin-top: 24px;
}
.drawer-menu {
  margin-top: 16px;
}
</style>
