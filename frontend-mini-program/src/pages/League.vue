<template>
  <van-nav-bar title="跨校联赛" left-text="返回" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="league-page">
    <ErrorBoundary :error="error" @retry="load">
      <!-- 组织 Top（总榜）-->
      <van-tabs v-model:active="metric" @change="onMetricChange">
        <van-tab title="碳减排榜" name="carbon" />
        <van-tab title="积分榜" name="points" />
      </van-tabs>

      <van-dropdown-menu active-color="#1989fa">
        <van-dropdown-item v-model="scope" :options="scopeOptions" @change="onScopeChange" />
      </van-dropdown-menu>

      <!-- 当前钻取的组织筛选（从组织列表选入） -->
      <view v-if="selectedOrg" class="org-filter">
        <span>正在查看：{{ selectedOrg.name }}</span>
        <van-button size="mini" @click="clearOrg">返回总榜</van-button>
      </view>

      <van-pull-refresh :model-value="loading" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <van-list>
            <van-cell
              v-for="e in entries"
              :key="(e.organization_id || 't') + '-' + e.rank"
              :title="rowTitle(e)"
              :label="`${metric === 'carbon' ? '减碳 ' + toFixed(e.score, 1) + ' kg' : '积分 ' + toFixed(e.score, 0)} · 成员 ${e.member_count || 0}${e.team_count ? ' · 团队 ' + e.team_count : ''}`"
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
                >看团队</van-button>
              </template>
            </van-cell>
          </van-list>
          <van-empty v-if="!loading && !entries.length" description="暂无联赛数据" />
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { getLeague } from '@/api/league'

const router = useRouter()

const loading = ref(false)
const error = ref(null)
const scope = ref('all')
const metric = ref('carbon')
const entries = ref([])
const selectedOrg = ref(null)

const scopeOptions = [
  { text: '总榜', value: 'all' },
  { text: '本周', value: 'week' },
  { text: '本月', value: 'month' },
  { text: '赛季', value: 'season' },
]

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) wx.navigateBack()
  else router.back()
}

function rowTitle(e) {
  return `#${e.rank} ${e.organization_name || ('团队 ' + (e.team_id || ''))}`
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
    error.value = (e && e.message) || '加载失败'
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
  Toast('已刷新')
}

onMounted(load)
</script>

<style scoped>
.league-page { padding: 56px 12px 24px; background: #f7f8fa; min-height: 100vh; }
.org-filter {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 12px;
  background: #e8f5e9;
  color: #2e7d32;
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
  background: #9e9e9e;
}
.tier-S { background: #ff7043; }
.tier-A { background: #ffa726; }
.tier-B { background: #ffee58; color: #333; }
.tier-C { background: #66bb6a; }
.tier-D { background: #9e9e9e; }
</style>
