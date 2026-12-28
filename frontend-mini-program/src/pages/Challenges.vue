<template>
  <van-nav-bar :title="t('challenge.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="challenges-page">
    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="4">
        <!-- 自适应「今日推荐」卡：按行为原型置顶最匹配挑战（推荐逻辑为纯函数，可单测） -->
        <view v-if="recommendation" class="challenge-card recommend-card">
          <view class="recommend-header">
            <van-tag type="primary" class="recommend-tag">{{ t('challenge.recommended') }}</van-tag>
            <text class="recommend-reason">{{ reasonText(recommendation.reason) }}</text>
          </view>
          <view class="challenge-body">
            <view class="challenge-icon">
              <van-icon :name="iconFor(recommendation.challenge.metric)" color="var(--su-primary)" />
            </view>
            <view class="challenge-info">
              <text class="challenge-title">{{ recommendation.challenge.title }}</text>
              <text class="challenge-desc">{{ recommendation.challenge.description }}</text>
              <view class="challenge-reward">
                <van-icon name="gold-coin-o" color="var(--su-accent)" />
                <text>{{ rewardText(recommendation.challenge) }}</text>
              </view>
              <view class="challenge-progress-block">
                <view class="challenge-progress-track">
                  <view class="challenge-progress-fill" :style="{ width: percentOf(recommendation.challenge.id) + '%' }"></view>
                </view>
                <text class="challenge-progress-text">
                  {{ progressText(recommendation.challenge) }}
                </text>
              </view>
            </view>
            <view class="challenge-action">
              <van-button size="small" type="primary" round @click="goAct">
                {{ t('challenge.go_act') }}
              </van-button>
            </view>
          </view>
        </view>

        <!-- 推荐卡已把这一条置顶展示，列表再列一次就是同一挑战出现两遍 -->
        <view v-for="c in listChallenges" :key="c.id" class="challenge-card">
          <view class="challenge-icon">
            <van-icon :name="iconFor(c.metric)" color="var(--su-primary)" />
          </view>
          <view class="challenge-info">
            <text class="challenge-title">{{ c.title }}</text>
            <text class="challenge-desc">{{ c.description }}</text>
            <view class="challenge-reward">
              <van-icon name="gold-coin-o" color="var(--su-accent)" />
              <text>{{ rewardText(c) }}</text>
            </view>
            <view class="challenge-progress-block">
              <view class="challenge-progress-track">
                <view class="challenge-progress-fill" :style="{ width: percentOf(c.id) + '%' }"></view>
              </view>
              <text class="challenge-progress-text">
                {{ progressText(c) }}
              </text>
            </view>
          </view>
          <view class="challenge-action">
            <van-button size="small" type="primary" plain round @click="goAct">
              {{ t('challenge.go_act') }}
            </van-button>
          </view>
        </view>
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
import { fmtTrim } from '@/utils/number'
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

/** 度量 → 已验证可用的 Vant 图标；未知度量回退勋章图标，避免引用失效图标。 */
const METRIC_ICONS = {
  carbon: 'fire-o',
  points: 'gold-coin-o',
  orders: 'orders-o',
}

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
 */
async function loadProgress(id, { silent = false } = {}) {
  try {
    const data = await api.getChallengeProgress(id)
    if (data && data.progress) progresses[id] = data.progress
  } catch (err) {
    if (!silent) showToast(t('challenge.progress_load_failed'))
  }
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
    void Promise.all(challenges.value.map((c) => loadProgress(c.id, { silent: true })))
  } catch (err) {
    error.value = err
    showToast(t('challenge.load_failed'))
  } finally {
    loading.value = false
  }
}

function progressOf(id) {
  return progresses[id] || { current: 0, target: 0, percent: 0, completed: false }
}

/** 进度值展示：后端给的是原始浮点（4.59），这里统一收敛成一位小数并去掉尾随 0，
 * 与看板/投递记录的 kg 展示口径一致（4.6、80），避免同一数字在不同页显示不同精度。 */
function amountOf(id) {
  return fmtTrim(progressOf(id).current, 1)
}

function percentOf(id) {
  return Math.max(0, Math.min(100, progressOf(id).percent || 0))
}

/**
 * 度量 → 单位词条。挑战的 target 是裸数字（500 / 50），不带单位上屏就变成
 * 「90 / 500」——用户不知道 500 是积分还是次数（实拍读起来像没写完）。
 * 未登记的度量只显示数字，不回落到原始码（同 TaskCenter.formatTarget 的原则）。
 */
const METRIC_UNITS = {
  carbon: 'challenge.unit.carbon',
  points: 'challenge.unit.points',
  orders: 'challenge.unit.orders',
}

/** 进度行：「进度 90 / 500 积分」，推荐卡与列表卡同一口径。 */
function progressText(challenge) {
  const unit = unitOf(challenge.metric)
  return `${t('challenge.progress')} ${amountOf(challenge.id)} / ${challenge.target}${unit ? ` ${unit}` : ''}`
}

/**
 * 奖励行：「奖励 100 积分」。
 * 早前拼的是「{度量名} · {积分} 积分」，积分类挑战会渲染成「积分 · 100 积分」——
 * 同一个词连着说两遍（实拍抓到）。奖励本身就是积分，度量已由图标和进度单位表达。
 */
function rewardText(challenge) {
  return t('challenge.reward_line', { points: challenge.reward_points || 0 })
}

function unitOf(metric) {
  const key = METRIC_UNITS[metric]
  if (!key) return ''
  const val = t(key)
  return val === key ? '' : val
}

function iconFor(metric) {
  return METRIC_ICONS[metric] || 'medal-o'
}

function reasonText(reason) {
  // 诚实区分：preferred_metric = 命中该原型偏好度量；fallback = 无匹配，回退首个未完成。
  return t(`challenge.recommended_reason.${reason}`)
}

/**
 * 挑战靠「投递回收」推进：积分和减碳都从核销产生，所以两个卡片的按钮都送去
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
</script>

<style scoped>
.challenges-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 56px 12px 24px;
}
.challenge-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  margin-bottom: 12px;
  overflow: hidden;
}
.recommend-card {
  margin-bottom: 16px;
  padding: 14px 12px;
}
.recommend-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}
.recommend-tag {
  font-size: 12px;
}
.recommend-reason {
  font-size: 12px;
  opacity: 0.75;
}
/* 横向按「顶部对齐」排：图标、标题首行、右侧按钮落在同一条视觉基线上。
   早前两处都是 align-items: center，图标会浮在四行长文案的正中间，
   与标题错开半屏高。 */
.challenge-body {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.challenge-card:not(.recommend-card) {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px 12px;
}
.challenge-icon {
  flex-shrink: 0;
  margin-top: 1px;
  width: 44px;
  height: 44px;
  border-radius: var(--su-radius-icon);
  background: var(--su-primary-tint);
  display: flex;
  align-items: center;
  justify-content: center;
}
.challenge-info {
  flex: 1;
  min-width: 0;
}
.challenge-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-1);
  display: block;
}
.challenge-desc {
  font-size: 12px;
  color: var(--su-text-3);
  display: block;
  margin-top: 2px;
}
.challenge-reward {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--su-accent);
}
.challenge-progress-block {
  margin-top: 6px;
}
.challenge-progress-track {
  height: 6px;
  background: var(--su-line);
  border-radius: 3px;
  overflow: hidden;
}
.challenge-progress-fill {
  height: 100%;
  background: var(--su-primary);
  border-radius: 3px;
  transition: width 0.3s ease;
}
.challenge-progress-text {
  font-size: 11px;
  color: var(--su-text-2);
  display: block;
  margin-top: 2px;
}
.challenge-action {
  flex-shrink: 0;
  min-width: 72px;
  padding-top: 2px;
  display: flex;
  justify-content: flex-end;
}
</style>
