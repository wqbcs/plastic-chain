<template>
  <van-nav-bar title="团队榜" left-text="返回" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="team-page">
    <ErrorBoundary :error="error" @retry="load">
      <!-- 我的团队卡片 / 加入团队入口 -->
      <view v-if="myTeam" class="my-team-card" @click="goDetail(myTeam.team_id)">
        <view class="my-team-head">
          <span class="my-team-title">我的团队</span>
          <TierTag :tier="myTeam.entry ? myTeam.entry.tier : 'D'" />
        </view>
        <view class="my-team-name">{{ teamName(myTeam) }}</view>
        <view class="my-team-meta">
          <span v-if="myTeam.entry">排名 #{{ myTeam.entry.rank }}</span>
          <span>{{ myTeam.role === 'captain' ? '队长' : '成员' }}</span>
          <span class="my-team-link">查看详情 ›</span>
        </view>
      </view>

      <view v-else class="join-card">
        <van-field
          v-model="inviteCode"
          placeholder="输入团队邀请码加入"
          :border="false"
          class="join-field"
        />
        <van-button type="primary" size="small" :loading="joining" @click="onJoin">加入</van-button>
      </view>

      <van-pull-refresh :model-value="refreshing" @update:model-value="refreshing = $event" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 指标切换：碳减排 / 积分 -->
          <van-tabs v-model:active="metric" @change="onMetricChange">
            <van-tab title="碳减排榜" name="carbon" />
            <van-tab title="积分榜" name="points" />
          </van-tabs>

          <!-- scope 下拉：总 / 周 / 月 / 赛季 -->
          <van-dropdown-menu active-color="#1989fa">
            <van-dropdown-item v-model="scope" :options="scopeOptions" @change="onScopeChange" />
          </van-dropdown-menu>

          <van-list>
            <van-cell
              v-for="e in entries"
              :key="e.team_id"
              :class="{ 'rank-current': isMyTeam(e) }"
              :title="`#${e.rank} ${e.team_name}${isMyTeam(e) ? '（我的团队）' : ''}`"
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
          <van-empty v-if="!loading && !entries.length" description="暂无团队排名数据" />
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, onMounted, h } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import teamApi from '@/api/team'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

// Tier 徽章（S/A/B/C/D），颜色与等级对应。定义在本文件以贴合架构文件清单（不新增组件文件）。
const TIER_COLOR = { S: '#f5a623', A: '#ee0a24', B: '#1989fa', C: '#07c160', D: '#969799' }
function TierTag(props) {
  const color = TIER_COLOR[props.tier] || TIER_COLOR.D
  return h('span', { class: 'tier-tag', style: { background: color } }, props.tier)
}

const router = useRouter()

const scope = ref('all')
const scopeOptions = [
  { text: '总榜', value: 'all' },
  { text: '本周', value: 'week' },
  { text: '本月', value: 'month' },
  { text: '赛季', value: 'season' },
]
const metric = ref('carbon')
const entries = ref([])
const myTeam = ref(null)
const inviteCode = ref('')
const joining = ref(false)
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)

function teamName(mt) {
  return mt && mt.entry && mt.entry.team_name ? mt.entry.team_name : '未命名团队'
}
function isMyTeam(e) {
  return myTeam.value != null && e.team_id === myTeam.value.team_id
}
function scoreLabel(e) {
  const score = metric.value === 'carbon' ? e.total_carbon_reduction_kg : e.total_points
  const unit = metric.value === 'carbon' ? ' kg CO₂' : ' 分'
  const parts = [score + unit, `${e.member_count} 人`]
  if (e.delta_vs_prev && e.delta_vs_prev > 0) parts.push(`领先 ${e.delta_vs_prev.toFixed(1)}`)
  return parts.join(' · ')
}
// Q7 首字母色块兜底：头像缺失时用 team_name 首字符 + 由 team_id 派生的稳定色相。
function avatarColor(teamId) {
  const hue = (Number(teamId) * 47) % 360
  return `hsl(${hue}, 60%, 55%)`
}
function avatarText(name) {
  return name && name.length ? name.charAt(0) : '?'
}

async function loadMyTeam() {
  try {
    const data = await teamApi.getMyTeam()
    myTeam.value = data && data.team_id ? data : null
  } catch (err) {
    myTeam.value = null // 未入队（404）视为无团队卡片
  }
}

async function loadLeaderboard(force = false) {
  loading.value = true
  error.value = null
  try {
    const data = await teamApi.getTeamLeaderboard(scope.value, metric.value, 50, force)
    entries.value = (data && data.entries) || []
  } catch (err) {
    error.value = err
    Toast('团队榜加载失败')
  } finally {
    loading.value = false
  }
}

async function load() {
  await Promise.all([loadMyTeam(), loadLeaderboard(false)])
}

async function onRefresh() {
  refreshing.value = true
  try {
    await load()
  } finally {
    refreshing.value = false
  }
}

async function onJoin() {
  const code = inviteCode.value.trim()
  if (!code) {
    Toast('请输入邀请码')
    return
  }
  joining.value = true
  try {
    await teamApi.joinTeam(code)
    Toast('已加入团队')
    inviteCode.value = ''
    await load()
  } catch (err) {
    Toast((err && err.response && err.response.data && err.response.data.message) || '加入失败')
  } finally {
    joining.value = false
  }
}

function onMetricChange(name) {
  metric.value = name
  loadLeaderboard(false)
}
function onScopeChange(name) {
  scope.value = name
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
  color: #2e7d32;
  font-weight: 600;
}
.my-team-card {
  margin: 10px 12px;
  padding: 12px 14px;
  border-radius: 10px;
  background: linear-gradient(135deg, #e8f5e9, #f1f8e9);
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.06);
}
.my-team-head { display: flex; align-items: center; justify-content: space-between; }
.my-team-title { font-size: 13px; color: #666; }
.my-team-name { font-size: 18px; font-weight: 600; margin: 6px 0; }
.my-team-meta { display: flex; gap: 12px; font-size: 13px; color: #888; align-items: center; }
.my-team-link { margin-left: auto; color: #1989fa; }
.join-card {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 10px 12px;
  padding: 4px 10px;
  border-radius: 10px;
  background: #fff;
}
.join-field { flex: 1; }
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
