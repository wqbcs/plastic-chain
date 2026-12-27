<template>
  <van-nav-bar :title="t('league.title')" :left-text="t('leaderboard.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="league-page">
    <ErrorBoundary :error="error" @retry="load">
      <!-- 组织 Top（总榜）-->
      <van-tabs v-model:active="metric" @change="onMetricChange">
        <van-tab :title="t('leaderboard.carbon_rank')" name="carbon" />
        <van-tab :title="t('leaderboard.points_rank')" name="points" />
      </van-tabs>

      <van-dropdown-menu active-color="#1989fa">
        <van-dropdown-item v-model="scope" :options="scopeOptions" @change="onScopeChange" />
      </van-dropdown-menu>

      <!-- 当前钻取的组织筛选（从组织列表选入） -->
      <view v-if="selectedOrg" class="org-filter">
        <span>{{ t('league.viewing', { name: selectedOrg.name }) }}</span>
        <van-button size="mini" @click="clearOrg">{{ t('league.back_to_top') }}</van-button>
      </view>

      <van-pull-refresh :model-value="loading" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <van-list>
            <van-cell
              v-for="e in entries"
              :key="(e.organization_id || 't') + '-' + e.rank"
              :title="rowTitle(e)"
              :label="rowLabel(e)"
            >
              <template #icon>
                <view class="rank-badge" :class="tierClass(e.tier)">#{{ e.rank }}</view>
              </template>
              <template #right-icon>
                <van-button
                  v-if="!selectedOrg && e.organization_id && e.organization_id > 0"
                  size="mini"
                  type="primary"
                  plain
                  @click.stop="drillDown(e)"
                >{{ t('league.view_teams') }}</van-button>
              </template>
            </van-cell>
          </van-list>
          <van-empty v-if="!loading && !entries.length" :description="t('league.empty')" />
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { getLeague } from '@/api/league'
import { userFacingError } from '@/utils/apiFailure'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()

const loading = ref(false)
const error = ref(null)
const scope = ref('all')
const metric = ref('carbon')
const entries = ref([])
const selectedOrg = ref(null)

const scopeOptions = computed(() => [
  { text: t('leaderboard.scope_all'), value: 'all' },
  { text: t('leaderboard.scope_week'), value: 'week' },
  { text: t('leaderboard.scope_month'), value: 'month' },
  { text: t('leaderboard.scope_season'), value: 'season' },
])

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) wx.navigateBack()
  else router.back()
}

function rowTitle(e) {
  return `#${e.rank} ${e.organization_name || t('league.unnamed_team', { id: e.team_id || '' })}`
}

function rowLabel(e) {
  const score = metric.value === 'carbon'
    ? t('league.label_carbon', { value: toFixed(e.score, 1) })
    : t('league.label_points', { value: toFixed(e.score, 0) })
  const parts = [score, t('league.members', { count: e.member_count || 0 })]
  if (e.team_count) parts.push(t('league.teams', { count: e.team_count }))
  return parts.join(' · ')
}

function tierClass(tier) {
  return 'tier-' + (tier || 'D')
}

function toFixed(v, n = 0) {
  const num = Number(v)
  if (Number.isNaN(num)) return '0'
  return num.toFixed(n)
}

async function load() {
  if (loading.value) return
  loading.value = true
  error.value = null
  try {
    const orgID = selectedOrg.value ? selectedOrg.value.id : null
    const data = await getLeague(orgID, scope.value, metric.value, 50)
    entries.value = Array.isArray(data.entries) ? data.entries : []
  } catch (e) {
    // 不直传 e.message：底层的英文原文会让用户以为是自己的操作有问题（见 utils/apiFailure.js）
    error.value = userFacingError(e, t, 'league.load_failed')
  } finally {
    loading.value = false
  }
}

function onMetricChange() { load() }
function onScopeChange() { load() }
function clearOrg() { selectedOrg.value = null; load() }
function drillDown(e) {
  selectedOrg.value = { id: e.organization_id, name: e.organization_name }
  load()
}

async function onRefresh() {
  await load()
  showToast(t('league.refreshed'))
}

onMounted(load)
</script>

<style scoped>
.league-page { padding: 56px 12px 24px; background: var(--su-ground); min-height: 100vh; }
.org-filter {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 12px;
  background: var(--su-primary-tint);
  color: var(--su-primary);
  font-size: 13px;
}
.rank-badge {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  font-weight: 700;
  color: #fff;
  margin-right: 8px;
  background: var(--su-text-3);
}
.tier-S { background: #ff7043; }
.tier-A { background: #ffa726; }
.tier-B { background: #ffee58; color: var(--su-text-1); }
.tier-C { background: var(--su-primary); }
.tier-D { background: var(--su-text-3); }
</style>
