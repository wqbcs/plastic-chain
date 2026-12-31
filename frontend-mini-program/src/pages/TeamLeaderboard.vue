<template>
  <van-nav-bar :title="t('leaderboard.team_rank')" :left-text="t('leaderboard.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="team-page">
    <!-- 我的团队卡片 / 加入团队入口：放在错误边界之外，榜单失败时仍保留可点 -->
    <view v-if="myTeam" class="my-team-card" @click="goDetail(myTeam.team_id)">
      <view class="my-team-head">
        <span class="my-team-title">{{ t('leaderboard.my_team') }}</span>
        <TierTag v-if="myTeam.entry" :tier="myTeam.entry.tier" />
      </view>
      <view class="my-team-name">{{ teamName(myTeam) }}</view>
      <view class="my-team-meta">
        <span v-if="myTeam.entry">{{ t('leaderboard.rank_prefix') }} #{{ myTeam.entry.rank }}</span>
        <span>{{ myTeam.role === 'captain' ? t('leaderboard.captain') : t('leaderboard.member') }}</span>
        <span class="my-team-link">{{ t('leaderboard.view_detail') }} ›</span>
      </view>
    </view>

    <view v-else-if="myTeamLoaded && !myTeamError" class="join-card">
      <van-field
        v-model="inviteCode"
        :placeholder="t('leaderboard.join_placeholder')"
        :border="false"
        class="join-field"
      />
      <van-button type="primary" size="small" :loading="joining" @click="onJoin">{{ t('leaderboard.join') }}</van-button>
    </view>

    <ErrorBoundary :error="error" @retry="load">
      <!-- 下拉刷新：用户手动刷新榜单（小程序原生下拉 + 浏览器降级） -->
      <van-pull-refresh :model-value="refreshing" @update:model-value="refreshing = $event" @refresh="onRefresh">
        <!-- 指标切换与范围筛选放在骨架屏之外：切换时筛选器不随列表一起消失，布局不跳 -->
        <van-tabs v-model:active="metric" @change="onMetricChange">
          <van-tab :title="t('leaderboard.carbon_rank')" name="carbon" />
          <van-tab :title="t('leaderboard.points_rank')" name="points" />
        </van-tabs>

        <van-dropdown-menu active-color="var(--su-primary, #1F4D33)">
          <van-dropdown-item v-model="scope" :options="scopeOptions" @change="onScopeChange" />
        </van-dropdown-menu>

        <SkeletonLoader :loading="loading" :row="6">
          <van-list>
            <van-cell
              v-for="e in entries"
              :key="e.team_id"
              :class="{ 'rank-current': isMyTeam(e) }"
              :title="`#${e.rank} ${e.team_name}${isMyTeam(e) ? t('leaderboard.my_team_label') : ''}`"
              :label="scoreLabel(e)"
              @click="goDetail(e.team_id)"
            >
              <template #icon>
                <view v-if="e.avatar_url" class="avatar-wrap">
                  <van-image :src="e.avatar_url" round width="40" height="40" />
                </view>
                <view v-else class="avatar-block" :style="{ background: avatarColor(e.team_id) }">
                  {{ avatarText(e.team_name) }}
                </view>
              </template>
              <template #right-icon>
                <TierTag :tier="e.tier" />
              </template>
            </van-cell>
          </van-list>
          <van-empty v-if="!loading && !entries.length" :description="t('leaderboard.empty_team')" />
          <!-- 演示队必须说清楚：评委看到「环工2301班 48.4 kg」不会怀疑，但那确实是示例数据 -->
          <view v-if="!loading && entries.length && hasDemoTeam" class="demo-note">
            {{ t('leaderboard.demo_note') }}
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted, h } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import teamApi from '@/api/team'
import { failureKind, isUserFacingMessage } from '@/utils/apiFailure'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useI18nStore } from '@/locale/i18n'
import { avatarHue, avatarInitial, hasDemoEntries } from '@/utils/leaderboard'
import { fmtInt, fmtTrim } from '@/utils/number'

// Tier 徽章（S/A/B/C/D），颜色与等级对应。定义在本文件以贴合架构文件清单（不新增组件文件）。
const TIER_COLOR = { S: '#f5a623', A: '#ee0a24', B: '#1989fa', C: '#07c160', D: '#969799' }
function TierTag(props) {
  const color = TIER_COLOR[props.tier] || TIER_COLOR.D
  return h('span', { class: 'tier-tag', style: { background: color } }, props.tier)
}

const router = useRouter()
const { t } = useI18nStore()

const scope = ref('all')
const scopeOptions = computed(() => [
  { text: t('leaderboard.scope_all'), value: 'all' },
  { text: t('leaderboard.scope_week'), value: 'week' },
  { text: t('leaderboard.scope_month'), value: 'month' },
  { text: t('leaderboard.scope_season'), value: 'season' },
])
const metric = ref('carbon')
const entries = ref([])
// 团队榜的「演示口径」按成员来源派生（后端只标整队都是演示账号的队），
// 判定逻辑与个人榜共用同一个纯函数，避免两处各写一遍。
const hasDemoTeam = computed(() => hasDemoEntries(entries.value))
const myTeam = ref(null)
// myTeamLoaded：我的团队请求结束（成功或失败）后才决定是否显示加入入口，避免已入队用户先看到加入卡闪现。
const myTeamLoaded = ref(false)
// myTeamError：/teams/mine 非 404 失败时置位，此时不把用户引导回加入入口。
const myTeamError = ref(false)
const inviteCode = ref('')
const joining = ref(false)
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
// 榜单请求序号：连续切换指标/范围时，慢返回的过期响应不得覆盖新榜单。
let reqSeq = 0

function teamName(mt) {
  return mt && mt.entry && mt.entry.team_name ? mt.entry.team_name : t('leaderboard.unnamed_team')
}
function isMyTeam(e) {
  return myTeam.value != null && e.team_id === myTeam.value.team_id
}
function scoreLabel(e) {
  const isCarbon = metric.value === 'carbon'
  // 碳最多两位小数（与期看板同精度），积分是计数不给小数位；
  // 直接插值会把 64.35000000000001 这种浮点尾巴原样上屏。
  const score = isCarbon
    ? fmtTrim(e.total_carbon_reduction_kg, 2)
    : fmtInt(e.total_points)
  const unit = isCarbon ? ' kg CO₂' : ` ${t('leaderboard.unit_points')}`
  const parts = [score + unit, t('leaderboard.members_count', { count: e.member_count })]
  if (e.delta_vs_prev && e.delta_vs_prev > 0) {
    parts.push(t('leaderboard.ahead', { value: e.delta_vs_prev.toFixed(1) }))
  }
  return parts.join(' · ')
}
// Q7 首字母色块兜底：头像缺失时用队名首字符 + 由 team_id 派生的稳定色相。
// 两个函数与个人榜共用 utils/leaderboard.js —— 同一套算法在两张榜里各写一份，
// 迟早会出现「同一个队在两页颜色不一样」。
function avatarColor(teamId) {
  return `hsl(${avatarHue(teamId)}, 60%, 55%)`
}
function avatarText(name) {
  return avatarInitial(name)
}

async function loadMyTeam() {
  try {
    const data = await teamApi.getMyTeam()
    myTeam.value = data && data.team_id ? data : null
  } catch (err) {
    // 仅 404（确实未入队）才视为无团队；5xx / 断网等不能静默替用户判成「没队」，
    // 否则有队用户会被加入入口引导重复提交。
    if (failureKind(err) === 'notFound') {
      myTeam.value = null
    } else {
      myTeamError.value = true
      showToast(t('leaderboard.load_failed_team'))
    }
  } finally {
    myTeamLoaded.value = true
  }
}

async function loadLeaderboard(force = false) {
  const seq = ++reqSeq
  loading.value = true
  error.value = null
  try {
    const data = await teamApi.getTeamLeaderboard(scope.value, metric.value, 50, force)
    if (seq !== reqSeq) return // 过期响应丢弃：避免慢请求把新榜单覆盖回旧口径
    entries.value = (data && data.entries) || []
  } catch (err) {
    if (seq !== reqSeq) return
    error.value = err
    showToast(t('leaderboard.load_failed_team'))
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

async function load() {
  await Promise.all([loadMyTeam(), loadLeaderboard(false)])
}

async function onRefresh() {
  refreshing.value = true
  try {
    // 下拉刷新语义是「拿最新数据」：force 使后端 5 分钟缓存失效，否则刷新名不副实。
    await Promise.all([loadMyTeam(), loadLeaderboard(true)])
  } finally {
    refreshing.value = false
  }
}

async function onJoin() {
  const code = inviteCode.value.trim()
  if (!code) {
    showToast(t('leaderboard.invite_required'))
    return
  }
  joining.value = true
  try {
    await teamApi.joinTeam(code)
    showToast(t('leaderboard.join_success'))
    inviteCode.value = ''
    await load()
  } catch (err) {
    // 后端业务消息是给人看的（中文），但体验站/网关也可能回英文原文，只认中文那条
    const bizMsg = err && err.response && err.response.data && err.response.data.message
    showToast(isUserFacingMessage(bizMsg) ? bizMsg : t('leaderboard.join_failed'))
  } finally {
    joining.value = false
  }
}

function onMetricChange() {
  // v-model:active 已同步 metric，这里只需重拉榜单
  loadLeaderboard(false)
}
function onScopeChange() {
  // v-model 已同步 scope，这里只需重拉榜单
  loadLeaderboard(false)
}
function goDetail(teamId) {
  router.push(`/team-detail/${teamId}`)
}
function goBack() {
  router.back()
}

onMounted(load)
</script>

<style scoped>
.team-page { padding-top: 48px; padding-bottom: 20px; }
.avatar-wrap, .avatar-block {
  width: 40px;
  height: 40px;
  margin-right: 10px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-weight: 600;
  font-size: 18px;
}
.rank-current :deep(.van-cell__title) {
  color: var(--su-primary);
  font-weight: 600;
}
.my-team-card {
  margin: 10px 12px;
  padding: 12px 14px;
  border-radius: 10px;
  background: linear-gradient(135deg, var(--su-primary-tint), var(--su-primary-tint));
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.06);
}
.my-team-head { display: flex; align-items: center; justify-content: space-between; }
.my-team-title { font-size: 13px; color: var(--su-text-2); }
.my-team-name { font-size: 18px; font-weight: 600; margin: 6px 0; }
.my-team-meta { display: flex; gap: 12px; font-size: 13px; color: var(--su-text-2); align-items: center; }
.my-team-link { margin-left: auto; color: var(--su-primary, #1F4D33); }
.join-card {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 10px 12px;
  padding: 4px 10px;
  border-radius: 10px;
  background: var(--su-surface);
}
.join-field { flex: 1; }
.demo-note {
  margin: 8px 12px 16px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--su-text-3, #969799);
  text-align: center;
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
</style>
