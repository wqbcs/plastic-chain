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
          <!-- 徽章与里程碑是两条线：徽章记「做过什么」，里程碑记「累计减碳多少」。
               两者阈值有重合（50/100 kg），不说一句就变成两套互相打架的等级。 -->
          <view class="section-lead">{{ $t('profile.badges_lead') }}</view>
          <view class="badge-grid">
            <view
              v-for="badge in badges"
              :key="badge.key"
              class="badge-item"
              :class="{ earned: badge.earned }"
            >
              <!-- 已解锁一律深绿实底、锁定一律灰虚线空圈。此前已解锁的两枚
                   一枚蓝圆勾、一枚深绿圆星，蓝色还不在品牌色板里。 -->
              <view class="badge-icon" :class="{ 'badge-icon--locked': !badge.earned }">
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
          <view class="section-lead">{{ $t('profile.milestones_lead') }}</view>
          <view class="milestone-list">
            <view
              v-for="m in milestones"
              :key="m.carbonKg"
              class="milestone-item"
              :class="{
                reached: m.reached,
                'milestone-item--next': m.isNext,
                'milestone-item--far': !m.reached && !m.isNext,
              }"
            >
              <van-icon
                :name="m.reached ? 'success' : 'clock-o'"
                size="16"
                :color="m.reached || m.isNext ? 'var(--su-primary)' : 'var(--su-text-3)'"
              />
              <view class="milestone-body">
                <view class="milestone-head">
                  <text class="milestone-label">{{ milestoneTitle(m) }}</text>
                  <!-- 三档三句话：已达成说「已达成」、下一档说「还差 2.3 kg」、
                       更远的档只说阈值，不重复五遍「7.7 / N」（五条长得一模一样
                       等于把「我在长大」这件事藏死）。 -->
                  <text
                    class="milestone-carbon"
                    :class="{ 'milestone-carbon--reached': m.reached, 'milestone-carbon--next': m.isNext }"
                  >{{ milestoneRightText(m) }}</text>
                </view>
                <view class="milestone-bar">
                  <view class="milestone-bar__fill" :style="{ width: m.progressPercent + '%' }" />
                </view>
              </view>
            </view>
            <view v-if="!milestones.length" class="badge-empty">
              {{ centerFailed ? $t('profile.badge_load_failed') : $t('profile.badge_empty') }}
            </view>
          </view>

          <!-- 数据统计 -->
          <view class="section-title">{{ $t('profile.stats') }}</view>
          <view class="stats-grid">
            <!-- 四个数字各自是一扇门：投放次数→投递记录、减碳→我的影响、
                 积分→积分流水、证书→证书中心。数字摆着点不动和积分流水页
                 顶部那个 90 分是同一个病。 -->
            <view class="stat-item" @click="goTo('/my-deliveries')">
              <!-- 标签是「累计投放(次)」，就必须放次数。这里原先是 stats.total_recycled，
                   那是**总重量 kg**，于是页面出现「2.5 次」这种小数次数（实拍抓到）。 -->
              <view class="stat-value">{{ stats.recycled_count }}</view>
              <view class="stat-label">{{ $t('profile.total_recycled') }}</view>
              <van-icon class="stat-chevron" name="arrow" size="10" />
            </view>
            <view class="stat-item" @click="goTo('/my-impact')">
              <view class="stat-value">{{ carbonStatText }}</view>
              <view class="stat-label">{{ $t('profile.carbon_kg') }}</view>
              <van-icon class="stat-chevron" name="arrow" size="10" />
            </view>
            <view class="stat-item" @click="goTo('/points-ledger')">
              <view class="stat-value">{{ stats.points }}</view>
              <view class="stat-label">{{ $t('profile.points') }}</view>
              <van-icon class="stat-chevron" name="arrow" size="10" />
            </view>
            <view class="stat-item" @click="goTo('/certificates')">
              <view class="stat-value">{{ certStatText }}</view>
              <view class="stat-label">{{ $t('profile.certificates') }}</view>
              <van-icon class="stat-chevron" name="arrow" size="10" />
            </view>
          </view>

          <van-notice-bar
            v-if="carbonFailed || certsFailed"
            left-icon="info-o"
            :text="$t('profile.partial_failed')"
          />

          <!-- 操作入口 -->
          <view class="action-grid">
            <view class="action-item" @click="goTo('/certificates')">
              <van-icon name="award" size="24" color="var(--su-primary)" />
              <span>{{ $t('certificate.title') }}</span>
            </view>
            <view class="action-item" @click="goTo('/points-ledger')">
              <van-icon name="records" size="24" color="var(--su-primary)" />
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
import { getCenter as getGamificationCenter } from '@/api/gamification'
import { decorateMilestones } from '@/utils/milestones'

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
// 色彩也收敛成两态：解锁 = 深绿实底，锁定 = 灰虚线。原来的蓝/绿/金三分色
// 让「首次回收」和「排行榜前十」看起来属于两套体系。
const BADGE_STYLES = {
  first_recycle: { icon: 'success' },
  heavy_recycler: { icon: 'medal-o' },
  top_ten: { icon: 'star-o' },
  inviter: { icon: 'friends-o' },
}
const badges = ref([])

// 里程碑的档位由服务端 gamification.milestone.carbon_kg 配置下发，前端不写死。
// 此前这里写死 10/50/100/500/1000 五档，比后端默认档位多出一个「10 kg」——
// 页面上那条「减塑新星 10 kg」在后端根本不存在。
const serverMilestones = ref([])
const centerFailed = ref(false)
const levelProgressKg = ref(0)

// 减碳值优先用碳账户（与「我的影响」同源）；碳账户失败时退回中心接口的
// level_progress_kg，避免整屏进度条全塌到 0。
const effectiveCarbonKg = computed(() => (carbonFailed.value ? levelProgressKg.value : stats.value.carbon_kg))

// 进度与差额按「页面上显示的那一位小数」计算：7.7 + 42.4 必须正好等于 50，
// 不能用未舍入的 7.65 去减（那样页面会出现 7.7 / 还差 42.4 / 合计 50.1）。
const milestones = computed(() =>
  decorateMilestones(serverMilestones.value, Number(effectiveCarbonKg.value.toFixed(1)))
)

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString(locale.value)
}

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  carbonFailed.value = false
  certsFailed.value = false
  badgesFailed.value = false
  centerFailed.value = false
  try {
    const me = await api.getUserMe().catch(() => null)
    // GET /users/me 返回 { user }；用户字段都在这层里面。
    const meUser = me && me.user
    if (meUser) {
      user.value = meUser
      // 减碳量不在 /users/me 上：真实来源是 GET /carbon-accounts/me 的 account 层；
      // 证书同理来自 GET /certificates/me。读 user 上的同名字段恒为 undefined，
      // 会让「减碳 0kg / 0 张证书」这种假数字长期挂展示。
      const [carbon, certs, badgeData, center] = await Promise.all([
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
        // 里程碑档位只认服务端配置；失败就整块显示加载失败，绝不回退成前端写死的档位。
        getGamificationCenter().catch(() => {
          centerFailed.value = true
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
      if (center) {
        levelProgressKg.value = Number(center.level_progress_kg) || 0
        serverMilestones.value = Array.isArray(center.milestones) ? center.milestones : []
      } else {
        serverMilestones.value = []
      }
      // 徽章以服务端返回为准，前端只映射图标；失败时不重算、不伪造。
      if (Array.isArray(badgeData && badgeData.badges)) {
        badges.value = badgeData.badges.map((b) => ({
          key: b.key,
          name: b.name,
          earned: Boolean(b.earned),
          ...(BADGE_STYLES[b.key] || { icon: 'medal-o' }),
        }))
      }
    }
  } catch (e) {
    error.value = userFacingError(e, t, 'profile.load_failed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

/** 档位名：有译文键就用译文，服务端新增档位就用「N kg」兜底。 */
function milestoneTitle(m) {
  return m.labelKey ? t(m.labelKey) : `${m.carbonKg} kg`
}

/** 右侧三态文案：已达成 / 下一档还差多少 / 更远的档只报阈值。 */
function milestoneRightText(m) {
  if (m.reached) return t('profile.milestone_reached')
  if (m.isNext) return t('profile.milestone_gap', { gap: m.gapKg.toFixed(1) })
  return `${m.carbonKg} kg`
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
  /* 四枚徽章排 2×2：原来 3 列会让第二行只剩一枚、右侧空出一大片白，
     而名字最长的「排行榜前十」在 4 列宽度下会被挤成两行。 */
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  padding: 0 16px;
}
.badge-item {
  background: var(--su-surface);
  padding: 14px 10px;
  border-radius: var(--su-radius-card);
  text-align: center;
  box-shadow: var(--su-shadow);
  min-width: 0;
}
.badge-empty {
  grid-column: 1 / -1;
  font-size: 12px;
  color: var(--su-text-3);
  text-align: center;
  padding: 16px 0;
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
  /* 解锁态唯一的底色：深绿实底。类名里不再挂 bg-*，这里就必须自己给，
     否则白图标落在白卡上等于没图标（实拍抓到过一轮）。 */
  background: var(--su-primary);
}
.bg-green { background: var(--su-primary); }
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
/* 区块导语：徽章与里程碑是两条线，不说一句就成两套打架的等级。 */
.section-lead {
  font-size: 11px;
  color: var(--su-text-3);
  padding: 0 16px 8px;
  line-height: 1.5;
}
.milestone-list {
  padding: 0 16px;
}
.milestone-item {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--su-surface);
  padding: 12px 14px;
  border-radius: var(--su-radius-card);
  margin-bottom: 8px;
  box-shadow: var(--su-shadow);
}
.milestone-item.reached {
  border-left: 4px solid var(--su-primary);
}
/* 下一档是全页唯一一处「马上就能拿到」的地方，必须比其余四条重：
   深绿描边 + 淡绿底 + 彩色文案。剩下的未达成档一律弱化，避免五条一模一样。 */
.milestone-item--next {
  border: 1px solid rgba(46, 74, 58, 0.22);
  background: rgba(46, 74, 58, 0.05);
  box-shadow: none;
}
.milestone-item--far {
  background: transparent;
  box-shadow: none;
  border: 1px solid var(--su-line);
  opacity: 0.72;
}
.milestone-body {
  flex: 1;
  min-width: 0;
}
.milestone-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}
.milestone-label {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: var(--su-text-1);
  font-weight: 500;
}
.milestone-carbon {
  font-size: 12px;
  color: var(--su-text-3);
  font-weight: 600;
  flex-shrink: 0;
}
.milestone-carbon--reached {
  color: var(--su-primary);
}
.milestone-carbon--next {
  color: var(--su-primary-deep);
  font-weight: 700;
}
/* 进度条只做一件事：让「走到哪」不用心算。2px 细条，已达成的满格深绿。 */
.milestone-bar {
  margin-top: 6px;
  height: 3px;
  border-radius: 2px;
  background: rgba(46, 74, 58, 0.1);
  overflow: hidden;
}
.milestone-bar__fill {
  height: 100%;
  border-radius: 2px;
  background: var(--su-primary);
  transition: width 0.3s ease;
}
.milestone-item--far .milestone-bar__fill {
  background: var(--su-text-3);
  opacity: 0.5;
}
.stats-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
  padding: 0 16px;
}
.stat-item {
  position: relative;
  background: var(--su-surface);
  padding: 14px 8px;
  border-radius: var(--su-radius-card);
  text-align: center;
  box-shadow: var(--su-shadow);
  cursor: pointer;
}
.stat-item:active {
  transform: scale(0.98);
}
/* 右下角的细箭头是「这格能点」的唯一提示，压得很淡，不抢数字。 */
.stat-chevron {
  position: absolute;
  right: 6px;
  bottom: 6px;
  color: var(--su-text-3);
  opacity: 0.55;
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
  /* 给右下角的箭头让位，避免「累计投放(次)」的括号被箭头压住。 */
  padding-right: 6px;
}
.action-grid {
  display: grid;
  /* 三个入口就排三列：沿用 4 列会在右侧空一格，看着像漏了一个功能。 */
  grid-template-columns: repeat(3, 1fr);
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
