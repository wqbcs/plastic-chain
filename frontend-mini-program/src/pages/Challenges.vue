<template>
  <van-nav-bar :title="t('challenge.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="challenges-page">
    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="4">
        <!-- 推荐卡：按行为原型置顶最匹配挑战（推荐逻辑为纯函数，可单测） -->
        <ChallengeCard
          v-if="recommendation"
          :challenge="recommendation.challenge"
          :progress="progressOf(recommendation.challenge.id)"
          :reason="reasonText(recommendation.reason)"
          featured
          @act="goAct"
        />

        <!-- 推荐卡已把这一条置顶展示，列表再列一次就是同一挑战出现两遍 -->
        <ChallengeCard
          v-for="c in listChallenges"
          :key="c.id"
          :challenge="c"
          :progress="progressOf(c.id)"
          @act="goAct"
        />

        <van-empty v-if="!loading && !challenges.length" :description="t('challenge.empty')" />
      </SkeletonLoader>
    </ErrorBoundary>

    <!-- 只有 2 个挑战是后端事实，但空白本身需要一句解释：
         学生看到大片留白只会以为页面没做完。这条说明列表边界，不给假内容。
         放在页面级（不是 SkeletonLoader 内），宽度天然吃满，不会被裁。 -->
    <view v-if="!loading && challenges.length" class="challenges-note">
      <text class="challenges-note__text">{{ t('challenge.list_boundary', { count: challenges.length }) }}</text>
    </view>

    <!-- 底部出口：内容不足一屏时贴底，内容变长自然随流 -->
    <view v-if="!loading && challenges.length" class="challenges-cta">
      <van-button type="primary" round block @click="goAct">{{ t('challenge.cta') }}</van-button>
    </view>
  </view>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import { getCenter } from '@/api/gamification'
import { useI18nStore } from '@/locale/i18n'
import { fmtTrim } from '@/utils/number'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import ChallengeCard from '@/components/ChallengeCard.vue'
import {
  signalsFromCenter,
  classifyArchetype,
  recommendChallenge,
} from '@/utils/archetype'

const router = useRouter()
const i18nStore = useI18nStore()
const t = (key, params) => i18nStore.t(key, params)
const challenges = ref([])
const progresses = reactive({})
const center = ref(null)
const loading = ref(true)
const error = ref(null)

/**
 * 合并 challenge 行与其 user progress，供推荐纯函数判定 completed。
 *
 * 只并入 current / completed，**不并入 target**：progressOf 在进度还没拉回来时
 * 返回占位 { current: 0, target: 0 }，整体展开会把挑战自身的 target 覆盖成 0，
 * 推荐卡就渲染成「0 / 0」——一个目标为零的挑战。
 */
function enrichedChallenges() {
  return (challenges.value || []).map((c) => {
    const p = progressOf(c.id)
    return { ...c, current: p.current, completed: p.completed }
  })
}

/** 行为原型 → 推荐挑战：纯函数链（signals → classify → recommend），无副作用。 */
const recommendation = computed(() => {
  if (!center.value) return null
  const signals = signalsFromCenter(center.value)
  const arc = classifyArchetype(signals)
  return recommendChallenge(arc, enrichedChallenges())
})

/** 列表里的挑战：排除已被「今日推荐」置顶的那一条。 */
const listChallenges = computed(() => {
  const all = challenges.value || []
  const rec = recommendation.value
  if (!rec || !rec.challenge) return all
  return all.filter((c) => c.id !== rec.challenge.id)
})

/**
 * 拉取某条挑战的进度。silent=true 时失败不弹 toast —— 进页面批量预拉时
 * 个别行失败很正常，弹一串 toast 反而像页面坏了。
 *
 * just_awarded 表示这一趟查询刚刚完成了奖励发放：钱到账是必须告诉用户的事，
 * 但不能每行各弹一次，所以先累加到 pendingAwardPoints，等批量预拉结束再弹一句。
 */
let pendingAwardPoints = 0

async function loadProgress(id, { silent = false } = {}) {
  try {
    const data = await api.getChallengeProgress(id)
    if (data && data.progress) {
      progresses[id] = data.progress
      if (data.progress.just_awarded) {
        pendingAwardPoints += Number(data.progress.challenge?.reward_points || 0)
      }
    }
  } catch (err) {
    if (!silent) showToast(t('challenge.progress_load_failed'))
  }
}

function flushAwardToast() {
  if (pendingAwardPoints <= 0) return
  const points = pendingAwardPoints
  pendingAwardPoints = 0
  showToast(t('challenge.reward_toast', { points }))
}

async function load() {
  loading.value = true
  error.value = null
  // 列表与 center 两路独立降级：center 失败不阻断列表（推荐卡缺数据则优雅隐藏），
  // 列表失败才进 ErrorBoundary。奥卡姆剃刀：单趟并行，不二次拉取。
  try {
    const [data, centerData] = await Promise.all([
      api.getChallenges(),
      getCenter().catch(() => null),
    ])
    challenges.value = (data && data.challenges) || []
    center.value = centerData || null
    // 进页面就把进度拉回来：挑战只有几条，让用户先点「查看我的进度」
    // 才看得到「0 / 500」是没必要的一步动作，也容易让人误以为进度就是 0。
    // 这一趟同时会触发后端的懒结算：达标但没发过的挑战在这一轮里到账。
    void Promise.all(challenges.value.map((c) => loadProgress(c.id, { silent: true })))
      .then(flushAwardToast)
  } catch (err) {
    error.value = err
    showToast(t('challenge.load_failed'))
  } finally {
    loading.value = false
  }
}

function progressOf(id) {
  return progresses[id] || { current: 0, target: 0, percent: 0, completed: false, awarded: false }
}

/**
 * 推荐依据必须可验证。
 *
 * 早前固定印「匹配你的活跃习惯」——一句无法核对的话（学生看不出是哪条习惯）。
 * 现在按行为原型把「判你属于哪一档用的那几个数」摊开：一档一句，带真实信号。
 * 缺哪项就显示通用的「为你精选一项进行中」，绝不编一个没用过的数。
 */
function reasonText(reason) {
  if (reason === 'fallback') return t('challenge.recommended_reason.fallback')
  const signals = signalsFromCenter(center.value)
  const arc = classifyArchetype(signals)
  const key = `challenge.recommended_reason.${arc}`
  // 减碳量必须按屏上精度取整（7.65 → 7.7）：同一屏里进度写 7.7、推荐依据写 7.65，
  // 就是「同屏两个数打架」，这类裂缝比任何配色问题都伤信任。
  const text = t(key, {
    kg: fmtTrim(signals.carbonKg, 1),
    days: signals.activeDays,
    badges: signals.badgesEarned,
  })
  // t() 在缺键时返回 key 本身：此时退回通用文案，不把键名印到屏上。
  return text === key ? t('challenge.recommended_reason.fallback') : text
}

/**
 * 挑战靠「投递回收」推进：积分和减碳都从核销产生，所以按钮都送去
 * 唯一能产生进度的入口（AI 回收）。早前按钮点下去只是重新拉一次已经预拉好的
 * 进度、对屏幕没有任何影响 —— 是假按钮。
 */
function goAct() {
  router.push('/ai')
}

function goBack() {
  router.back()
}

onMounted(load)

defineExpose({ load })
</script>

<style scoped>
.challenges-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 56px 12px 24px;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
}

.challenges-note {
  width: 100%;
  padding: 4px 4px 0;
  box-sizing: border-box;
}

.challenges-note__text {
  display: block;
  font-size: 11px;
  line-height: 1.6;
  color: var(--su-text-3);
  white-space: normal;
  overflow-wrap: anywhere;
}

.challenges-cta {
  margin-top: auto;
  padding-top: 16px;
  /* 104px 避让：全局无障碍浮球固定在右下（高 56 + 底距 24） */
  padding-bottom: 104px;
}
</style>
