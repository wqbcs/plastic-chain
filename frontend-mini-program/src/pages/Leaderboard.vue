<template>
    <van-nav-bar :title="t('leaderboard.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="leaderboard-page">
    <van-tabs v-model:active="boardKind" @change="onBoardKindChange">
      <van-tab :title="t('leaderboard.user_rank')" name="user" />
      <van-tab :title="t('leaderboard.team_rank')" name="team" />
    </van-tabs>

    <van-tabs v-model:active="metric" @change="onMetricChange">
      <van-tab :title="t('leaderboard.points_rank')" name="points" />
      <van-tab :title="t('leaderboard.carbon_rank')" name="carbon" />
    </van-tabs>

    <ErrorBoundary :error="error" @retry="load">
      <!-- 下拉刷新：用户手动刷新榜单（小程序原生下拉 + 浏览器降级） -->
      <van-pull-refresh :model-value="refreshing" @update:model-value="refreshing = $event" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <van-list>
            <van-cell
              v-for="e in entries"
              :key="e.user_id"
              :class="{ 'rank-current': isCurrentUser(e) }"
              :title="`#${e.rank} ${e.nickname || t('leaderboard.user_prefix', { id: e.user_id })}${isCurrentUser(e) ? t('leaderboard.me') : ''}`"
              :label="metric === 'carbon' ? e.score + ' kg CO₂' : t('leaderboard.score_points', { score: e.score })"
            >
              <template #icon>
                <van-image v-if="e.avatar_url" :src="e.avatar_url" round width="40" height="40" class="avatar" />
                <!-- 没有头像的人原来是一模一样的灰色人形图标，八行看下来像「还没加载出来」。
                     首字色块既能区分人，也不需要任何图片资源。 -->
                <view v-else class="avatar avatar-block" :style="{ background: `hsl(${avatarHue(e.user_id)}, 60%, 55%)` }">
                  {{ avatarInitial(e.nickname) }}
                </view>
              </template>
            </van-cell>
          </van-list>
          <van-empty v-if="!loading && !entries.length" :description="t('leaderboard.empty')" />
          <!-- 我的名次：只列前 N 的榜单里，真实用户几乎永远排在演示数据后面，
               看不到自己那一行。而本人在不在榜、排第几，正是「排行榜前十」这类
               徽章唯一的自证方式 —— 不给这条，徽章就成了不可核验的说法。 -->
          <view v-if="!loading && myRow && !myRow.in_top" class="my-rank">
            <view class="my-rank-head">
              <view class="my-rank-avatar avatar-block" :style="{ background: `hsl(${avatarHue(myRow.user_id)}, 60%, 55%)` }">
                {{ avatarInitial(myRow.nickname || t('leaderboard.my_rank')) }}
              </view>
              <view class="my-rank-title">{{ t('leaderboard.my_rank') }}</view>
              <view class="my-rank-pos">{{ t('leaderboard.my_rank_value', { rank: myRow.rank }) }}</view>
            </view>
            <view class="my-rank-score">
              {{ metric === 'carbon' ? myRow.score.toFixed(1) + ' kg CO₂' : t('leaderboard.score_points', { score: myRow.score }) }}
            </view>
          </view>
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
import { avatarHue, avatarInitial, hasDemoEntries } from '@/utils/leaderboard'

const router = useRouter()
const store = useMainStore()
const { t } = useI18nStore()
const boardKind = ref('user')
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

// 个人/团队榜切换：选择「团队榜」跳转到团队榜专页（含我的团队卡片/入队/队内排名）。
function onBoardKindChange(name) {
  if (name === 'team') {
    router.push('/team-leaderboard')
  }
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
/* 个人/团队 与 指标 两组 tabs 之间轻微留白 */
.leaderboard-page :deep(.van-tabs) + :deep(.van-tabs) { margin-top: 2px; }
.avatar { margin-right: 10px; }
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
/* 当前用户行高亮：绿色描边 + 浅底，突出“我”的位置 */
.rank-current :deep(.van-cell__title) {
  color: var(--su-primary);
  font-weight: 600;
}
/* 演示数据说明：一行灰字，不抢榜单主体的视觉权重 */
.demo-note {
  padding: 12px 16px 20px;
  font-size: 12px;
  line-height: 1.5;
  color: #8a8a8a;
  text-align: center;
}

/* 我的名次：和榜单行同一套骨架，但用主色描边 + 浅底，一眼看出“这条是我” */
.my-rank {
  margin: 10px 16px 0;
  padding: 12px 14px;
  border: 1px solid var(--su-primary);
  border-radius: 12px;
  background: var(--su-primary-tint);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.my-rank-head {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.my-rank-avatar {
  width: 32px;
  height: 32px;
  line-height: 32px;
  font-size: 14px;
  flex: 0 0 auto;
}
.my-rank-title {
  font-size: 14px;
  color: var(--su-text-2);
}
.my-rank-pos {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-primary);
}
.my-rank-score {
  font-size: 13px;
  color: var(--su-text-2);
  flex: 0 0 auto;
}
</style>
