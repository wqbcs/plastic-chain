<template>
  <van-nav-bar :title="teamName" :left-text="t('leaderboard.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="detail-page">
    <van-empty v-if="notFound" :description="t('teamGoal.team_not_found')" />
    <ErrorBoundary v-else :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="5">
        <!-- 团队概览 -->
        <view class="overview">
          <view v-if="entry && entry.avatar_url" class="avatar-wrap">
            <van-image :src="entry.avatar_url" round width="56" height="56" />
          </view>
          <view v-else class="avatar-block" :style="{ background: avatarColor(teamId) }">
            {{ avatarText(teamName) }}
          </view>
          <view class="overview-info">
            <view class="overview-name">
              {{ teamName }}
              <TierTag v-if="entry" :tier="entry.tier" />
            </view>
            <view class="overview-meta">
              <span>{{ t('leaderboard.rank_prefix') }} #{{ entry ? entry.rank : '-' }}</span>
              <span>{{ t('leaderboard.members_count', { count: memberCount }) }}</span>
            </view>
            <view class="overview-scores">
              <span>{{ t('teamGoal.carbon_value', { value: entry ? fmtTrim(entry.total_carbon_reduction_kg, 2) : '—' }) }}</span>
              <span>{{ t('teamGoal.points_value', { value: entry ? fmtInt(entry.total_points) : '—' }) }}</span>
            </view>
          </view>
        </view>

        <!-- P1-1 发起 PK：团队级 PK 后端端点尚未开放（/challenges 为个人维度），
             诚实降级为占位；分享团队已落实为真实分享卡（复用 SharePoster） -->
        <view class="actions">
          <van-button size="small" plain type="primary" @click="onStartPK">{{ t('teamGoal.start_pk') }}</van-button>
          <van-button size="small" plain type="default" @click="onShareTeam">{{ t('teamGoal.share_team') }}</van-button>
        </view>

        <!-- F7 团队分享海报：复用 SharePoster（variant=team：团队名 + 成员数 + 排名 + 徽章） -->
        <view v-if="sharePosterData" class="team-share-section">
          <SharePoster ref="posterRef" variant="team" :data="sharePosterData" />
          <van-button
            size="small"
            round
            color="var(--su-primary)"
            :loading="posterBusy"
            @click="onGenerateTeamPoster"
          >
            {{ t('teamGoal.share_btn') }}
          </van-button>
        </view>

        <!-- 队内个人排名 -->
        <van-cell-group :title="t('teamGoal.member_rank_title')">
          <van-cell
            v-for="m in members"
            :key="m.user_id"
            :class="{ 'rank-current': m.is_current_user }"
            :title="`#${m.rank} ${m.nickname}${m.is_captain ? t('teamGoal.captain_label') : ''}${m.is_current_user ? t('leaderboard.my_label') : ''}`"
            :label="t('teamGoal.carbon_value', { value: fmtTrim(m.carbon_reduction_kg, 2) })"
          >
            <template #icon>
              <view v-if="m.avatar_url" class="avatar-wrap-sm">
                <van-image :src="m.avatar_url" round width="36" height="36" />
              </view>
              <view v-else class="avatar-block-sm" :style="{ background: avatarColor(m.user_id) }">
                {{ avatarText(m.nickname) }}
              </view>
            </template>
          </van-cell>
          <van-empty v-if="!loading && !members.length" :description="t('teamGoal.empty_members')" />
        </van-cell-group>

        <!-- F4 团队集体目标：进度条 + 阶梯解锁 + 参与广度；goal 接口失败时整组不渲染，避免只剩孤标题 -->
        <van-cell-group v-if="goalView" :title="t('teamGoal.title')">
          <!-- 未配置占位 -->
          <view v-if="goalView && !goalView.configured" class="goal-empty">
            {{ goalEmptyText }}
          </view>

          <!-- 已配置：进度条 + 阶梯 + 里程碑 -->
          <view v-else-if="goalView && goalView.configured" class="goal-card">
            <view class="goal-header">
              <view class="goal-title">{{ goalView.goal && goalView.goal.title }}</view>
              <view class="goal-window" v-if="goalView.goal && goalView.goal.start_at">
                {{ goalWindowText }}
              </view>
            </view>

            <!-- 进度条 -->
            <view class="goal-progress">
              <van-progress
                :percentage="goalView.progress ? Math.round(goalView.progress.pct) : 0"
                :show-pivot="false"
                color="var(--su-primary)"
                track-color="var(--su-line)"
              />
              <view class="goal-progress-meta">
                <span>{{ goalView.progress ? (goalView.progress.value || 0) : 0 }}</span>
                <span v-if="goalView.progress && goalView.progress.tier_name">
                  / {{ goalView.progress.tier_name }}
                </span>
              </view>
            </view>

            <!-- 阶梯解锁状态 -->
            <view v-if="goalView.goal && goalView.goal.tiers && goalView.goal.tiers.length" class="goal-tiers">
              <view
                v-for="(t, idx) in goalView.goal.tiers"
                :key="idx"
                class="goal-tier"
                :class="{ 'tier-reached': isTierReached(t) }"
              >
                <van-icon :name="isTierReached(t) ? 'success' : 'clock-o'" />
                <span>{{ t.name }}</span>
                <span class="goal-tier-threshold">{{ t.threshold }}</span>
              </view>
            </view>

            <!-- 参与广度 + 里程碑 -->
            <view class="goal-stats">
              <view class="goal-stat">
                <span class="goal-stat-val">{{ goalView.progress ? goalView.progress.members_contributed : 0 }}</span>
                <span class="goal-stat-label">{{ t('teamGoal.members_contributed') }}</span>
              </view>
              <view class="goal-stat">
                <span class="goal-stat-val">{{ goalView.progress ? goalView.progress.total_members : 0 }}</span>
                <span class="goal-stat-label">{{ t('teamGoal.total_members') }}</span>
              </view>
              <view v-if="goalView.progress && goalView.progress.milestone_unlocked" class="goal-stat goal-stat-milestone">
                <van-icon name="medal" />
                <span>{{ t('teamGoal.milestone_new', { name: goalView.progress.milestone_unlocked }) }}</span>
              </view>
            </view>
          </view>
        </van-cell-group>
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted, h, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import teamApi from '@/api/team'
import SharePoster from '@/components/SharePoster/SharePoster.vue'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useI18nStore } from '@/locale/i18n'
import { fmtInt, fmtTrim } from '@/utils/number'
import { avatarHue, avatarInitial } from '@/utils/leaderboard'

const { t, locale } = useI18nStore()
const TIER_COLOR = { S: '#f5a623', A: '#ee0a24', B: '#1989fa', C: '#07c160', D: '#969799' }
function TierTag(props) {
  const color = TIER_COLOR[props.tier] || TIER_COLOR.D
  return h('span', { class: 'tier-tag', style: { background: color } }, props.tier)
}

const route = useRoute()
const router = useRouter()
const teamId = Number(route.params.id)
const teamName = ref(t('teamGoal.team_default_name', { id: teamId }))
const entry = ref(null)
const members = ref([])
const memberCount = ref(0)
const loading = ref(true)
const error = ref(null)
// 404：团队不存在或已解散，渲染空态而非整页错误边界。
const notFound = ref(false)
// F4 团队集体目标（nil-safe：未配置时配置占位，不硬失败团队页）
const goalView = ref(null)

// F7 团队分享海报（复用 SharePoster：团队维度 = 累计碳减排 + 成员数 + 排名）
const sharePosterData = ref(null)
const posterRef = ref(null)
const posterBusy = ref(false)

function avatarColor(id) {
  return `hsl(${avatarHue(id)}, 60%, 55%)`
}
function avatarText(name) {
  return avatarInitial(name)
}

function applyEntry(metric, data) {
  const found = (data && data.entries || []).find((e) => e.team_id === teamId)
  if (!found) return
  if (!entry.value) {
    entry.value = { team_id: teamId, rank: found.rank, tier: found.tier, team_name: found.team_name, avatar_url: found.avatar_url }
  }
  if (metric === 'carbon') entry.value.total_carbon_reduction_kg = found.total_carbon_reduction_kg
  else entry.value.total_points = found.total_points
  if (found.team_name) teamName.value = found.team_name
  if (found.avatar_url) entry.value.avatar_url = found.avatar_url
}

async function load() {
  loading.value = true
  error.value = null
  notFound.value = false
  try {
    const [carbonData, pointsData, memberData, goal] = await Promise.all([
      teamApi.getTeamLeaderboard('all', 'carbon', 1000, false).catch(() => ({ entries: [] })),
      teamApi.getTeamLeaderboard('all', 'points', 1000, false).catch(() => ({ entries: [] })),
      teamApi.getTeamMembers(teamId).catch((e) => {
        if (e && e.response && e.response.status === 404) {
          notFound.value = true
          return { members: [] }
        }
        throw e
      }),
      teamApi.getTeamGoal(teamId).catch(() => null),
    ])
    applyEntry('carbon', carbonData)
    applyEntry('points', pointsData)
    members.value = (memberData && memberData.members) || []
    memberCount.value = members.value.length
    goalView.value = goal || null
  } catch (err) {
    error.value = err
    showToast(t('teamGoal.load_failed'))
  } finally {
    loading.value = false
  }
}

function goBack() {
  router.back()
}

// ===== F7 团队分享 =====

/** 团队分享海报载荷（团队维度：累计碳减排 + 成员数 + 排名） */
const teamSharePosterData = computed(() => {
  const e = entry.value || {}
  return {
    nickname: teamName.value,
    carbon_kg: Number(e.total_carbon_reduction_kg || 0),
    points: Number(e.total_points || 0),
    members: memberCount.value,
    rank: e.rank || null,
    tier: e.tier || '',
    date: new Date().toLocaleDateString(locale.value),
  }
})

/** 点击"分享团队"：组装海报载荷，触发渲染（不复制、不下载，只提示已就绪） */
function onShareTeam() {
  sharePosterData.value = teamSharePosterData.value
  showToast(t('teamGoal.share_ready'))
}

/** 点击"生成团队分享卡"：调 SharePoster.toDataURL 导出 */
async function onGenerateTeamPoster() {
  if (!sharePosterData.value) {
    onShareTeam()
  }
  posterBusy.value = true
  try {
    // SharePoster 挂在 v-if 上：刚赋完值同 tick 组件尚未挂载，posterRef 为 null，需等下一帧再取。
    await nextTick()
    const dataUrl = await posterRef.value?.toDataURL?.()
    if (dataUrl && typeof window !== 'undefined') {
      const link = document.createElement('a')
      link.href = dataUrl
      link.download = `team-${teamId}-poster.png`
      link.click()
      showToast(t('teamGoal.share_copied'))
    } else {
      showToast(t('teamGoal.share_failed'))
    }
  } catch {
    showToast(t('teamGoal.share_failed'))
  } finally {
    posterBusy.value = false
  }
}

/** 发起 PK：团队级 PK 后端端点尚未开放，诚实降级 */
function onStartPK() {
  showToast(t('teamGoal.pk_coming'))
}

// ===== F4 团队目标辅助 =====

/** 目标窗口文本（start_at ~ end_at），无窗口则空；end_at 缺失时只显示起算日。 */
const goalWindowText = computed(() => {
  const g = goalView.value && goalView.value.goal
  if (!g || !g.start_at) return ''
  const fmt = (d) => {
    if (!d) return ''
    const t = new Date(d)
    if (isNaN(t.getTime())) return ''
    return `${t.getMonth() + 1}/${t.getDate()}`
  }
  const start = fmt(g.start_at)
  const end = fmt(g.end_at)
  if (!end) return start
  return `${start} - ${end}`
})

/** 未配置目标占位文案。 */
const goalEmptyText = computed(() => {
  const g = goalView.value
  if (!g || g.configured) return ''
  return t('teamGoal.not_configured')
})

/** 判断某阶梯是否已达到（基于 progress.value）。 */
function isTierReached(tier) {
  const p = goalView.value && goalView.value.progress
  return !!p && p.value >= tier.threshold
}

onMounted(load)
</script>

<style scoped>
.detail-page { padding-top: 48px; padding-bottom: 20px; }
.avatar-wrap, .avatar-block {
  width: 56px;
  height: 56px;
  margin-right: 12px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-weight: 600;
  font-size: 22px;
}
.avatar-wrap-sm, .avatar-block-sm {
  width: 36px;
  height: 36px;
  margin-right: 10px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-weight: 600;
  font-size: 15px;
}
.overview { display: flex; align-items: center; padding: 14px 16px; background: var(--su-surface); }
.overview-info { flex: 1; }
.overview-name { font-size: 18px; font-weight: 600; display: flex; align-items: center; gap: 8px; }
.overview-meta { display: flex; gap: 14px; font-size: 13px; color: var(--su-text-2); margin: 4px 0; }
.overview-scores { display: flex; gap: 14px; font-size: 13px; color: var(--su-primary); }
.actions { display: flex; gap: 10px; padding: 10px 16px; }

/* ===== F7 团队分享海报（复用 SharePoster，参照 Trace.vue .share-poster-section） ===== */
.team-share-section {
  background: var(--su-surface);
  border-radius: 12px;
  padding: 15px;
  margin: 0 10px 10px;
  box-shadow: 0 2px 8px rgba(0,0,0,0.08);
  text-align: center;
}
.rank-current :deep(.van-cell__title) {
  color: var(--su-primary);
  font-weight: 600;
}
.tier-tag {
  display: inline-block;
  min-width: 18px;
  padding: 0 6px;
  height: 18px;
  line-height: 18px;
  border-radius: 9px;
  color: #fff;
  font-size: 12px;
  text-align: center;
  font-weight: 600;
}

/* ===== F4 团队目标 ===== */
.goal-empty {
  padding: 16px;
  color: var(--su-text-3);
  font-size: 13px;
  text-align: center;
}
.goal-card {
  padding: 12px 14px;
}
.goal-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}
.goal-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
.goal-window {
  font-size: 12px;
  color: var(--su-text-3);
}
.goal-progress {
  margin-bottom: 12px;
}
.goal-progress-meta {
  display: flex;
  gap: 6px;
  font-size: 12px;
  color: var(--su-text-2);
  margin-top: 4px;
}
.goal-tiers {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
}
.goal-tier {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px;
  border-radius: 8px;
  background: var(--su-ground);
  color: var(--su-text-3);
  font-size: 12px;
}
.goal-tier.tier-reached {
  background: var(--su-primary-tint);
  color: var(--su-primary);
}
.goal-tier-threshold {
  font-size: 11px;
  opacity: 0.7;
}
.goal-stats {
  display: flex;
  gap: 12px;
}
.goal-stat {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 8px 14px;
  background: var(--su-ground);
  border-radius: 10px;
  flex: 1;
}
.goal-stat-val {
  font-size: 18px;
  font-weight: 700;
  color: var(--su-primary);
}
.goal-stat-label {
  font-size: 11px;
  color: var(--su-text-3);
  margin-top: 2px;
}
.goal-stat-milestone {
  background: #fff3e0;
}
.goal-stat-milestone span {
  font-size: 12px;
  color: var(--su-accent);
  font-weight: 500;
}
.goal-stat-milestone :deep(.van-icon) {
  color: var(--su-accent);
}
</style>
