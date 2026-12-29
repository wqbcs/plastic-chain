<template>
    <!-- 「团队榜」原本是第一组 tabs 里的一个 tab，选中即跳走 —— 但 tabs 的语义是
         「切换本页内容」，用它做页面跳转会留下一个说假话的状态：从团队榜返回后，
         这个 tab 仍高亮着「团队榜」，而下面列的其实是个人榜。改成导航栏右侧入口，
         跳转与切换各归各位。
         外部审美看过这一屏后指出：右侧纯文字入口容易被当装饰扫过去，建议收进 tab 行。
         试过 tab 行的 nav-right 插槽，本项目的 Vant/Vue 版本在「默认插槽＋具名插槽混排」
         下编译报 Codegen node is missing，故仍放在导航栏右侧 —— 但补一个 › 并交给主色，
         让它从「装饰文字」变成「可点的入口」。 -->
    <van-nav-bar
      :title="t('leaderboard.title')"
      :left-text="t('common.back')"
      left-arrow
      :right-text="teamEntryText"
      :border="false"
      fixed
      class="leaderboard-nav"
      @click-left="goBack"
      @click-right="goTeam"
    />

  <view class="leaderboard-page">
    <van-tabs v-model:active="metric" @change="onMetricChange">
      <van-tab :title="t('leaderboard.points_rank')" name="points" />
      <van-tab :title="t('leaderboard.carbon_rank')" name="carbon" />
    </van-tabs>

    <ErrorBoundary :error="error" @retry="load">
      <!-- 下拉刷新：用户手动刷新榜单（小程序原生下拉 + 浏览器降级） -->
      <van-pull-refresh :model-value="refreshing" @update:model-value="refreshing = $event" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 「我」的卡放在榜单之前：用户点进排行榜想知道的是「我第几、离上面差多少」，
               这两件事原来一件沉在 8 行之后、一件根本没算。名次是主角，榜单是参照。 -->
          <view v-if="!loading && myRow" class="my-card">
            <view class="my-card-head">
              <view class="my-rank-avatar avatar-block avatar-block--neutral">
                {{ avatarInitial(myRow.nickname || t('leaderboard.my_rank')) }}
              </view>
              <view class="my-card-id">
                <view class="my-card-label">{{ t('leaderboard.my_rank') }}</view>
                <!-- 没昵称时不显示「用户#0」这种内部编号：上面已经写着「我的排名」，
                     再补一串伪 id 只是占位噪音。 -->
                <view v-if="myRow.nickname" class="my-card-name">{{ myRow.nickname }}</view>
              </view>
              <view class="my-card-pos">
                <text class="my-card-rank-no">#{{ myRow.rank }}</text>
                <text class="my-card-score">{{ scoreText(myRow.score) }}</text>
              </view>
            </view>
            <!-- 差距只在算得出来的时候说：上一名不在本次返回的榜单里就闭嘴，
                 不拿「第 1 名」或自己编一个数顶上。 -->
            <view v-if="gapToPrev" class="my-card-gap">{{ gapToPrev }}</view>
            <view v-else-if="myRow.in_top" class="my-card-gap is-in-top">{{ t('leaderboard.in_top_hint') }}</view>
          </view>

          <van-list>
            <van-cell
              v-for="e in entries"
              :key="e.user_id"
              :class="cellClass(e)"
              :title="titleText(e)"
              :label="scoreText(e.score)"
            >
              <template #icon>
                <!-- slot 根保持唯一：头像 + 三甲徽标包在一层 flex 里，
                     多根并列在这个 Vue 版本下会触发 slot 编译缺陷。 -->
                <view class="lead-cell">
                  <van-image v-if="e.avatar_url" :src="e.avatar_url" round width="40" height="40" class="avatar" />
                  <!-- 没有头像的人原来是一模一样的灰色人形图标，八行看下来像「还没加载出来」。
                       首字色块既能区分人，也不需要任何图片资源。
                       颜色不再按 user_id 铺成彩虹：八种无含义的色相是噪音，还稀释品牌绿。
                       现在颜色只承载一件事 —— 前三名用金银铜，其余统一中性底。 -->
                  <view v-else :class="avatarClass(e.rank)">
                    {{ avatarInitial(e.nickname) }}
                  </view>
                  <!-- 三甲与 #4 起原来完全同构，唯一的区别是没含义的头像底色。
                       不做领奖台（会把首屏让给陌生人），只加金/银/铜小徽，行高不动。 -->
                  <view v-if="tierOf(e.rank)" :class="badgeClass(e.rank)" aria-hidden="true">
                    {{ e.rank }}
                  </view>
                </view>
              </template>
            </van-cell>
          </van-list>
          <van-empty v-if="!loading && !entries.length" :description="t('leaderboard.empty')" />
          <!-- 榜单排除 TEST 残留但保留 DEMO（演示库若连演示用户也排除，榜直接空掉）。
               保留就必须说清楚：不写这句，用户会把「小林爱回收 480 分」当真人。 -->
          <view v-if="!loading && entries.length && hasDemoEntry" class="demo-note">
            {{ t('leaderboard.demo_note') }}
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useMainStore } from '@/store'
import { useI18nStore } from '@/locale/i18n'
import {
  avatarInitial,
  hasDemoEntries,
  leaderboardAvatarClass,
  leaderboardBadgeClass,
  leaderboardCellClass,
  leaderboardGapToPrev,
  leaderboardTier,
} from '@/utils/leaderboard'

const router = useRouter()
const store = useMainStore()
const { t } = useI18nStore()
const metric = ref('points')
const entries = ref([])
/** 后端返回的「我」的名次；未登录 / 取不到名次时为 null。 */
const me = ref(null)

/** 补上榜单行需要的身份信息（后端只算名次，不回头查昵称）。 */
const myRow = computed(() => {
  if (!me.value) return null
  return {
    rank: me.value.rank,
    score: me.value.score,
    in_top: me.value.in_top,
    user_id: store.userId ?? 0,
    nickname: store.userInfo?.nickname || '',
  }
})

/** 榜单里只要出现演示账号，就必须在页脚说明一声（诚实口径，与看板同做法）。 */
const hasDemoEntry = computed(() => hasDemoEntries(entries.value))
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)

/** 分数文案统一走这里：碳减排榜是 kg，积分榜是分，两个 tab 不能各写一套。 */
function scoreText(score) {
  const n = Number(score) || 0
  return metric.value === 'carbon'
    ? `${n.toFixed(1)} kg CO₂`
    : t('leaderboard.score_points', { score: n })
}

/** 前三名返回 1/2/3，其余返回 0（CSS 用 tier1..tier3 上金银铜）。 */
function tierOf(rank) {
  return leaderboardTier(rank)
}

/** 团队榜入口文案：文字 + ›，让它在导航栏右侧看起来是入口而不是装饰。 */
const teamEntryText = computed(() => t('leaderboard.team_rank') + ' ›')

/** 行 class：前三名带 tier1..3，当前用户行高亮。 */
function cellClass(e) {
  return leaderboardCellClass(e, store.userId)
}

/** 头像底：前三名金银铜，其余统一中性。 */
function avatarClass(rank) {
  return leaderboardAvatarClass(rank)
}

/** 三甲徽标 class。 */
function badgeClass(rank) {
  return leaderboardBadgeClass(rank)
}

/**
 * 「距上一名还差多少」—— 这页最该有、原来完全没有的一个数字。
 * 差值计算本身在 utils/leaderboard.js（纯函数、可单测）：
 * 上一名必须真的在本次返回的 entries 里，否则宁可不显示，也不自己编一个数。
 * 这里只负责把差值按当前 tab 的口径写成一句话。
 */
const gapToPrev = computed(() => {
  if (!myRow.value || myRow.value.in_top) return null
  const gap = leaderboardGapToPrev(myRow.value.rank, myRow.value.score, entries.value)
  if (!gap) return null
  return metric.value === 'carbon'
    ? t('leaderboard.gap_carbon', { n: gap.diff.toFixed(1) })
    : t('leaderboard.gap_points', { n: gap.diff })
})

/** 行标题：前三名已有金银铜徽标，标题里就不再重复名次；#4 起用 #N 前缀补名次。 */
function titleText(e) {
  const name = e.nickname || t('leaderboard.user_prefix', { id: e.user_id })
  const me = isCurrentUser(e) ? t('leaderboard.me') : ''
  return tierOf(e.rank) ? name + me : '#' + e.rank + ' ' + name + me
}

/** 团队榜是另一页（有我的团队、入队、队内排名），不是本页的一个筛选值。 */
function goTeam() {
  router.push('/team-leaderboard')
}

// 高亮当前登录用户所在行（数据来自 Home 登录后写入的 store.userId）。
function isCurrentUser(e) {
  return store.userId != null && e.user_id === store.userId
}

async function load() {
  loading.value = true
  error.value = null
  try {
    const data = await api.getLeaderboard(metric.value, 50)
    entries.value = (data && data.entries) || []
    me.value = (data && data.me) || null
  } catch (err) {
    error.value = err
            showToast(t('leaderboard.load_failed'))
  } finally {
    loading.value = false
  }
}

// 下拉刷新回调：重新拉取后复位 refreshing，避免刷新态卡死。
async function onRefresh() {
  refreshing.value = true
  try {
    await load()
  } finally {
    refreshing.value = false
  }
}

function onMetricChange(name) {
  metric.value = name
  load()
}

function goBack() {
  router.back()
}

onMounted(load)
</script>

<style scoped>
.leaderboard-page { padding-top: 48px; padding-bottom: 20px; }
.avatar { margin-right: 6px; flex: 0 0 auto; }
.avatar-block {
  width: 40px;
  height: 40px;
  border-radius: 50%;
  color: #fff;
  font-size: 16px;
  font-weight: 600;
  line-height: 40px;
  text-align: center;
}
/* 头像色只承载一件事：前三名金银铜，其余统一中性 —— 不再按 user_id 铺彩虹。
   中性底用品牌绿的最浅一档，深绿字，白底对比度够（#2e7d32 / #eef4e6 ≈ 7:1）。 */
.avatar-block--neutral {
  background: #eef4e6;
  color: #2e7d32;
}
.avatar-block--tier1 {
  background: linear-gradient(160deg, #f6d365, #d9a409);
  color: #4a3400;
}
.avatar-block--tier2 {
  background: linear-gradient(160deg, #e6eaee, #b8c2cc);
  color: #37474f;
}
.avatar-block--tier3 {
  background: linear-gradient(160deg, #e3b07a, #b8743a);
  color: #3e2410;
}
/* 三甲小徽：叠在头像右上角，不占行宽、不和名字抢基线。
   放进行内（flex 并列）时它会挤在头像与昵称之间的空隙里，看着像错位。 */
.lead-cell {
  position: relative;
  display: flex;
  align-items: center;
  flex: 0 0 auto;
  margin-right: 10px;
}
.tier-badge {
  position: absolute;
  top: -3px;
  right: -4px;
  min-width: 18px;
  height: 18px;
  padding: 0 3px;
  box-sizing: border-box;
  border-radius: 9px;
  border: 2px solid #fff;
  font-size: 11px;
  font-weight: 700;
  line-height: 14px;
  text-align: center;
  flex: 0 0 auto;
}
.tier-badge--1 { background: #f6d365; color: #4a3400; }
.tier-badge--2 { background: #d7dde3; color: #37474f; }
.tier-badge--3 { background: #e3b07a; color: #3e2410; }
/* 前三名的分数加重一档，用字重区分层次，不加底色、不加分隔线 */
.rank-cell--tier1 :deep(.van-cell__label),
.rank-cell--tier2 :deep(.van-cell__label),
.rank-cell--tier3 :deep(.van-cell__label) {
  color: #212121;
  font-weight: 600;
}
/* 当前用户行高亮：绿色描边 + 浅底，突出“我”的位置 */
.rank-current :deep(.van-cell__title) {
  color: var(--su-primary);
  font-weight: 600;
}
/* 团队榜入口：放在 tab 行右侧，和 tab 同高，不参与 v-model */
.team-entry {
  align-self: center;
  padding: 0 14px 0 8px;
  font-size: 13px;
  color: var(--su-primary);
  flex: 0 0 auto;
}
/* 演示数据说明：一行灰字，不抢榜单主体的视觉权重 */
.demo-note {
  padding: 12px 16px 20px;
  font-size: 12px;
  line-height: 1.5;
  color: #8a8a8a;
  text-align: center;
}

/* 「我」的卡：进页第一眼看到的就是它，用主色描边 + 浅底，比任何一行榜单都重 */
.my-card {
  margin: 12px 16px;
  padding: 14px;
  border: 1px solid var(--su-primary);
  border-radius: 12px;
  background: var(--su-primary-tint);
}
.my-card-head {
  display: flex;
  align-items: center;
  gap: 10px;
}
.my-rank-avatar {
  width: 36px;
  height: 36px;
  line-height: 36px;
  font-size: 15px;
  flex: 0 0 auto;
  margin-right: 0;
}
.my-card-id {
  min-width: 0;
  flex: 1;
}
.my-card-label {
  font-size: 12px;
  color: var(--su-text-2);
}
.my-card-name {
  font-size: 14px;
  font-weight: 600;
  color: #212121;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.my-card-pos {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  flex: 0 0 auto;
}
.my-card-rank-no {
  font-size: 22px;
  font-weight: 700;
  line-height: 1.1;
  color: var(--su-primary);
}
.my-card-score {
  font-size: 12px;
  color: var(--su-text-2);
}
/* 差距句：这一行才是这页的激励来源 —— 差 30 分就够得着 */
.my-card-gap {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px dashed rgba(46, 125, 50, 0.28);
  font-size: 13px;
  color: #2e7d32;
}
.my-card-gap.is-in-top {
  color: var(--su-text-2);
}
</style>
