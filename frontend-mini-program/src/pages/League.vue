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

          <!-- 空榜要说明白「为什么空」，并给出唯一的下一站。
               此前这里压根不会空：无组织的队伍被折叠成一个叫「未分组」的伪组织，
               再被颁成 #1——三支互不相干的队伍挂着一顶冠军帽子。 -->
          <view v-if="!loading && !entries.length" class="league-empty">
            <van-icon name="flag-o" size="36" color="var(--su-text-3)" />
            <view class="league-empty__title">{{ t('league.empty_title') }}</view>
            <view class="league-empty__body">{{ t('league.empty_body') }}</view>
            <van-button class="league-empty__cta" type="primary" round size="small" @click="goTeamBoard">
              {{ t('league.go_team_board') }}
            </van-button>

            <!-- 空榜不能只留一句「暂无数据」：这里把计分、组队、榜单周期一次讲清，
                 学生才知道要做什么才能让这页出现名次。 -->
            <view class="league-how">
              <view class="league-how__title">{{ t('league.how_title') }}</view>
              <view class="league-how__row">
                <text class="league-how__idx">1</text>
                <text class="league-how__text">{{ t('league.how_1') }}</text>
              </view>
              <view class="league-how__row">
                <text class="league-how__idx">2</text>
                <text class="league-how__text">{{ t('league.how_2') }}</text>
              </view>
              <view class="league-how__row">
                <text class="league-how__idx">3</text>
                <text class="league-how__text">{{ t('league.how_3') }}</text>
              </view>
            </view>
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
import { getLeague } from '@/api/league'
import { userFacingError } from '@/utils/apiFailure'
import { useI18nStore } from '@/locale/i18n'
import { toFixed } from '@/utils/number'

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

async function load() {
  if (loading.value) return 'busy'
  loading.value = true
  error.value = null
  try {
    const orgID = selectedOrg.value ? selectedOrg.value.id : null
    const data = await getLeague(orgID, scope.value, metric.value, 50)
    const rows = Array.isArray(data.entries) ? data.entries : []
    // 兜底过滤伪组织行（id <= 0）：后端已不再产出，但旧缓存或旧版本可能还留着，
    // 「未分组拿冠军」这种行一律不渲染。
    entries.value = rows.filter((e) => Number(e.organization_id) > 0)
    return true
  } catch (e) {
    // 不直传 e.message：底层的英文原文会让用户以为是自己的操作有问题（见 utils/apiFailure.js）
    error.value = userFacingError(e, t, 'league.load_failed')
    return false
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
  const res = await load()
  // load() 返回 true 成功 / false 失败 / 'busy' 守卫拦截（上一次加载还在进行），
  // 按返回值分流，避免失败或并发拦截时也弹「已刷新」。
  if (res === true) showToast(t('league.refreshed'))
  else if (res === false) showToast(t('league.load_failed'))
}

/** 组织榜为空时的唯一出口：队伍维度排行（同一套计分口径，只是按队聚）。 */
function goTeamBoard() {
  router.push('/team-leaderboard')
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
.tier-S { background: #ff7043; }.tier-A { background: #ffa726; }
.tier-B { background: #ffee58; color: var(--su-text-1); }
.tier-C { background: var(--su-primary); }
.tier-D { background: var(--su-text-3); }
/* 空榜：给出「为什么空」和唯一的下一站，不做成一屏灰字。 */
.league-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  padding: 48px 24px 32px;
}
.league-empty__title {
  margin-top: 12px;
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
.league-empty__body {
  margin-top: 8px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--su-text-3);
}
.league-empty__cta { margin-top: 16px; }
.league-how {
  width: 100%;
  margin-top: 28px;
  padding: 16px 14px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  text-align: left;
}
.league-how__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--su-text-1);
  margin-bottom: 10px;
}
.league-how__row {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}
.league-how__idx {
  flex-shrink: 0;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: var(--su-primary-tint, rgba(46, 74, 58, 0.1));
  color: var(--su-primary);
  font-size: 10px;
  font-weight: 700;
  line-height: 16px;
  text-align: center;
}
.league-how__text {
  flex: 1;
  font-size: 12px;
  line-height: 1.6;
  color: var(--su-text-2);
}
</style>
