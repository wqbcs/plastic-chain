<template>
  <van-nav-bar :title="teamName" left-text="返回" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="detail-page">
    <ErrorBoundary :error="error" @retry="load">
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
              <span>排名 #{{ entry ? entry.rank : '-' }}</span>
              <span>{{ memberCount }} 人</span>
            </view>
            <view class="overview-scores">
              <span>碳减排 {{ entry ? entry.total_carbon_reduction_kg.toFixed(1) : '0' }} kg</span>
              <span>积分 {{ entry ? entry.total_points.toFixed(0) : '0' }}</span>
            </view>
          </view>
        </view>

        <!-- P1-1 占位：发起 PK / 分享（R11 暂未实现） -->
        <view class="actions">
          <van-button size="small" plain type="primary" @click="soon('PK 功能')">发起 PK</van-button>
          <van-button size="small" plain type="default" @click="soon('分享功能')">分享团队</van-button>
        </view>

        <!-- 队内个人排名 -->
        <van-cell-group title="队内个人排名">
          <van-cell
            v-for="m in members"
            :key="m.user_id"
            :class="{ 'rank-current': m.is_current_user }"
            :title="`#${m.rank} ${m.nickname}${m.is_captain ? '（队长）' : ''}${m.is_current_user ? '（我）' : ''}`"
            :label="`碳减排 ${m.carbon_reduction_kg.toFixed(1)} kg`"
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
          <van-empty v-if="!loading && !members.length" description="暂无成员" />
        </van-cell-group>
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, onMounted, h } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Toast } from 'vant'
import teamApi from '@/api/team'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const TIER_COLOR = { S: '#f5a623', A: '#ee0a24', B: '#1989fa', C: '#07c160', D: '#969799' }
function TierTag(props) {
  const color = TIER_COLOR[props.tier] || TIER_COLOR.D
  return h('span', { class: 'tier-tag', style: { background: color } }, props.tier)
}

const route = useRoute()
const router = useRouter()
const teamId = Number(route.params.id)
const teamName = ref(`团队 #${teamId}`)
const entry = ref(null)
const members = ref([])
const memberCount = ref(0)
const loading = ref(true)
const error = ref(null)

function avatarColor(id) {
  const hue = (Number(id) * 47) % 360
  return `hsl(${hue}, 60%, 55%)`
}
function avatarText(name) {
  return name && name.length ? name.charAt(0) : '?'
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
  try {
    const [carbonData, pointsData, memberData] = await Promise.all([
      teamApi.getTeamLeaderboard('all', 'carbon', 1000, false),
      teamApi.getTeamLeaderboard('all', 'points', 1000, false),
      teamApi.getTeamMembers(teamId),
    ])
    applyEntry('carbon', carbonData)
    applyEntry('points', pointsData)
    members.value = (memberData && memberData.members) || []
    memberCount.value = members.value.length
  } catch (err) {
    error.value = err
    Toast('团队详情加载失败')
  } finally {
    loading.value = false
  }
}

function soon(name) {
  Toast(`${name}敬请期待（R11 后续迭代）`)
}
function goBack() {
  router.back()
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
.overview { display: flex; align-items: center; padding: 14px 16px; background: #fff; }
.overview-info { flex: 1; }
.overview-name { font-size: 18px; font-weight: 600; display: flex; align-items: center; gap: 8px; }
.overview-meta { display: flex; gap: 14px; font-size: 13px; color: #888; margin: 4px 0; }
.overview-scores { display: flex; gap: 14px; font-size: 13px; color: #1989fa; }
.actions { display: flex; gap: 10px; padding: 10px 16px; }
.rank-current :deep(.van-cell__title) {
  color: #2e7d32;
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
</style>
