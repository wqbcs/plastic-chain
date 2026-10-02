<template>
  <van-nav-bar :title="$t('competition.title')" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed>
    <template #right>
      <van-button size="small" type="primary" @click="exportPackage">{{ $t('competition.export') }}</van-button>
    </template>
  </van-nav-bar>

  <view class="competition-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="8">
          <!-- 核心指标卡 -->
          <view class="core-stats">
            <view class="core-stat">
              <view class="core-value">{{ stats.total_carbon?.toFixed(1) || 0 }}</view>
              <view class="core-label">{{ $t('carbon_asset.total_emission') }}</view>
            </view>
            <view class="core-stat">
              <view class="core-value">{{ stats.total_orders || 0 }}</view>
              <view class="core-label">{{ $t('competition.orders') }}</view>
            </view>
            <view class="core-stat">
              <view class="core-value">{{ stats.total_users || 0 }}</view>
              <view class="core-label">{{ $t('competition.active_users') }}</view>
            </view>
          </view>

          <!-- 趋势图 -->
          <view class="section-title">{{ $t('competition.trends') }}</view>
          <view class="trend-card">
            <view class="trend-row">
              <view v-for="d in trendData" :key="d.date" class="trend-item">
                <view class="trend-bar" :style="{ height: Math.max(4, d.carbon / maxCarbon * 120) + 'px' }" />
                <view class="trend-label">{{ d.date.slice(5) }}</view>
              </view>
            </view>
          </view>

          <!-- 团队排行榜 -->
          <view class="section-title">{{ $t('competition.team_leaderboard') }}</view>
          <view class="team-rank-list">
            <view v-for="(team, idx) in teamLeaderboard" :key="team.rank" class="team-rank-item" :class="`rank-${idx + 1}`">
              <view class="rank-num">{{ idx + 1 }}</view>
              <view class="rank-info">
                <view class="rank-name">{{ team.team_name }}</view>
                <view class="rank-detail">{{ team.orders }}单 · {{ team.members }}人</view>
              </view>
              <view class="rank-score">{{ team.carbon_kg.toFixed(1) }}kg</view>
            </view>
            <van-empty v-if="!teamLeaderboard.length" :description="$t('common.empty')" />
          </view>

          <!-- 个人排行榜 -->
          <view class="section-title">{{ $t('competition.personal_leaderboard') }}</view>
          <view class="personal-rank-list">
            <view v-for="(user, idx) in personalLeaderboard" :key="user.rank" class="personal-rank-item" :class="`rank-${idx + 1}`">
              <view class="rank-num">{{ idx + 1 }}</view>
              <view class="rank-avatar">
                <image v-if="user.avatar_url" :src="user.avatar_url" mode="aspectFill" />
                <van-icon v-else name="user-o" />
              </view>
              <view class="rank-name">{{ user.nickname }}</view>
              <view class="rank-score">{{ user.carbon_kg.toFixed(1) }}kg</view>
            </view>
            <van-empty v-if="!personalLeaderboard.length" :description="$t('common.empty')" />
          </view>

          <!-- 导出说明 -->
          <view class="section-title">{{ $t('competition.export') }}</view>
          <view class="export-info">
            <van-cell :title="$t('competition.evidence')" :desc="$t('competition.evidence_desc')" is-link @click="exportPackage" />
            <van-cell :title="$t('competition.leaderboard_data')" :desc="$t('competition.leaderboard_desc')" is-link />
            <van-cell :title="$t('competition.trend_chart')" :desc="$t('competition.trend_desc')" is-link />
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { getCompetitionStats, getCompetitionTrend, getTeamLeaderboard, getPersonalLeaderboard, exportEvidencePackage } from '@/api/competition'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const stats = ref({})
const trendData = ref([])
const teamLeaderboard = ref([])
const personalLeaderboard = ref([])

const maxCarbon = computed(() => Math.max(...trendData.value.map(d => d.carbon), 1))

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  try {
    const [s, t, teams, users] = await Promise.all([
      getCompetitionStats().catch(() => ({})),
      getCompetitionTrend('7d').catch(() => []),
      getTeamLeaderboard(10).catch(() => []),
      getPersonalLeaderboard(10).catch(() => []),
    ])
    stats.value = s
    trendData.value = t
    teamLeaderboard.value = teams
    personalLeaderboard.value = users
  } catch (e) {
    error.value = e?.message || '加载失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function exportPackage() {
  try {
    const result = await exportEvidencePackage()
    if (result.download_url) {
      // In mini program, use wx.downloadFile
      if (typeof wx !== 'undefined' && wx && typeof wx.downloadFile === 'function') {
        wx.downloadFile({
          url: result.download_url,
          success: (res) => {
            Toast.success('导出成功')
          },
          fail: () => {
            Toast.fail('下载失败')
          },
        })
      } else {
        window.open(result.download_url, '_blank')
        Toast.success('导出成功，请在浏览器中下载')
      }
    }
  } catch (e) {
    Toast.fail(e?.message || '导出失败')
  }
}

onMounted(load)
</script>

<style scoped>
.competition-page {
  padding-bottom: 24px;
}
.core-stats {
  display: flex;
  gap: 12px;
  padding: 16px;
}
.core-stat {
  flex: 1;
  background: linear-gradient(135deg, #10b981, #059669);
  color: #fff;
  padding: 20px 12px;
  border-radius: 14px;
  text-align: center;
  box-shadow: 0 4px 12px rgba(16, 185, 129, 0.3);
}
.core-value {
  font-size: 24px;
  font-weight: 700;
}
.core-label {
  font-size: 12px;
  opacity: 0.9;
  margin-top: 4px;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.trend-card {
  background: #fff;
  margin: 0 16px 12px;
  padding: 16px;
  border-radius: 12px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}
.trend-row {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  height: 140px;
}
.trend-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  flex: 1;
}
.trend-bar {
  width: 80%;
  max-width: 30px;
  background: linear-gradient(to top, #10b981, #34d399);
  border-radius: 4px 4px 0 0;
  min-height: 4px;
  transition: height 0.3s;
}
.trend-label {
  font-size: 10px;
  color: #999;
  margin-top: 6px;
}
.team-rank-list, .personal-rank-list {
  padding: 0 16px;
}
.team-rank-item, .personal-rank-item {
  display: flex;
  align-items: center;
  gap: 12px;
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 8px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.rank-1 { border-left: 4px solid #f59e0b; }
.rank-2 { border-left: 4px solid #9ca3af; }
.rank-3 { border-left: 4px solid #b45309; }
.rank-num {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: #f3f4f6;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  color: #666;
}
.rank-info {
  flex: 1;
}
.rank-name {
  font-size: 14px;
  font-weight: 600;
  color: #333;
}
.rank-detail {
  font-size: 12px;
  color: #999;
  margin-top: 2px;
}
.rank-score {
  font-size: 14px;
  font-weight: 700;
  color: #10b981;
}
.rank-avatar {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background: #e5e7eb;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}
.rank-avatar image {
  width: 100%;
  height: 100%;
}
.export-info {
  margin: 16px;
}
</style>
