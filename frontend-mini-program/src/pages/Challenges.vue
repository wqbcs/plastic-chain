<template>
  <van-nav-bar :title="t('challenge.title')" left-text="返回" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="challenges-page">
    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="4">
        <!-- 自适应「今日推荐」卡：按行为原型置顶最匹配挑战（推荐逻辑为纯函数，可单测） -->
        <van-cell-group v-if="recommendation" inset class="recommend-card">
          <template #title>
            <view class="recommend-header">
              <van-tag type="primary" class="recommend-tag">{{ t('challenge.recommended') }}</van-tag>
              <text class="recommend-reason">{{ reasonText(recommendation.reason) }}</text>
            </view>
          </template>
          <van-cell :title="recommendation.challenge.title" :label="recommendation.challenge.description" />
          <van-cell
            :title="metricLabel(recommendation.challenge.metric)"
            :value="`${recommendation.challenge.reward_points || 0} ${t('challenge.points_unit')}`"
          />
          <!-- 推荐卡内嵌进度：把"推荐 → 我做到哪了"在卡内自洽闭环，不必下滚找列表 -->
          <van-progress
            :percentage="progressOf(recommendation.challenge.id).percent || 0"
            :show-pivot="false"
            color="var(--su-primary)"
            track-color="var(--su-primary-tint)"
            class="recommend-progress"
          />
          <van-cell
            :title="t('challenge.progress')"
            :value="`${t('challenge.progress_hint')} ${progressOf(recommendation.challenge.id).current} / ${recommendation.challenge.target}`"
          />
          <view class="challenge-action">
            <van-button size="small" type="primary" round @click="focusRecommendation">
              {{ t('challenge.recommend_go') }}
            </van-button>
          </view>
        </van-cell-group>

        <van-cell-group v-for="c in challenges" :key="c.id" inset class="challenge-card">
          <van-cell :title="c.title" :label="c.description" />
          <van-progress
            :percentage="progressOf(c.id).percent || 0"
            :show-pivot="false"
            color="var(--su-primary)"
            track-color="var(--su-primary-tint)"
          />
          <van-cell
            :title="`${t('challenge.progress')} ${progressOf(c.id).current} / ${c.target}`"
            :value="`${progressOf(c.id).percent || 0}%`"
          />
          <view class="challenge-action">
            <van-button size="small" type="primary" plain round @click="loadProgress(c.id)">{{ t('challenge.view_progress') }}</van-button>
          </view>
        </van-cell-group>
        <van-empty v-if="!loading && !challenges.length" :description="t('challenge.empty')" />
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import { getCenter } from '@/api/gamification'
import { useI18nStore } from '@/locale/i18n'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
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

/** 合并 challenge 行与其 user progress，供推荐纯函数判定 completed（未拉取则乐观视为未完成）。 */
function enrichedChallenges() {
  return (challenges.value || []).map((c) => ({ ...c, ...progressOf(c.id) }))
}

/** 行为原型 → 推荐挑战：纯函数链（signals → classify → recommend），无副作用。 */
const recommendation = computed(() => {
  if (!center.value) return null
  const signals = signalsFromCenter(center.value)
  const arc = classifyArchetype(signals)
  return recommendChallenge(arc, enrichedChallenges())
})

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
  } catch (err) {
    error.value = err
    showToast(t('challenge.load_failed'))
  } finally {
    loading.value = false
  }
}

async function loadProgress(id) {
  try {
    const data = await api.getChallengeProgress(id)
    if (data && data.progress) progresses[id] = data.progress
  } catch (err) {
    showToast(t('challenge.progress_load_failed'))
  }
}

function progressOf(id) {
  return progresses[id] || { current: 0, target: 0, percent: 0, completed: false }
}

function reasonText(reason) {
  // 诚实区分：preferred_metric = 命中该原型偏好度量；fallback = 无匹配，回退首个未完成。
  return t(`challenge.recommended_reason.${reason}`)
}

function metricLabel(metric) {
  // 按度量类型 i18n（避免硬编码文案）；t() 缺失键时回退 key 本身，未知度量显示原始值。
  const key = `challenge.metric.${metric}`
  const val = t(key)
  return val === key ? metric : val
}

function focusRecommendation() {
  // 把推荐挑战置顶并加载其进度，强化"可感知"——把抽象原型落到具体行动。
  if (!recommendation.value) return
  loadProgress(recommendation.value.challenge.id)
  if (typeof uni !== 'undefined' && uni.pageScrollTo) {
    uni.pageScrollTo({ scrollTop: 0, duration: 0 })
  }
}

function goBack() {
  router.back()
}

onMounted(load)
</script>

<style scoped>
.challenges-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 56px 12px 24px;
}
.challenge-card,
.recommend-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  margin-bottom: 12px;
  overflow: hidden;
}
.recommend-card { margin-bottom: 16px; }
.recommend-header { display: flex; align-items: center; gap: 8px; }
.recommend-tag { font-size: 12px; }
.recommend-reason { font-size: 12px; opacity: 0.75; }
/* 推荐卡内嵌进度：把"推荐 → 我做到哪了"在卡内自洽闭环，不必下滚找列表。 */
.recommend-progress { margin: 4px 16px; }
.challenge-action {
  display: flex;
  justify-content: flex-end;
  padding: 4px 16px 16px;
}
</style>
