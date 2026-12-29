<template>
  <view class="task-page">
    <van-nav-bar
      :title="t('taskCenter.title')"
      :left-text="t('common.back')"
      left-arrow
      @click-left="goBack"
      :border="false"
      fixed
    />

    <view class="task-content">
      <!-- 速览：这一页的定位是「打开就知道今天做什么、能拿多少」，
           所以第一屏先回答「有多少钱在等我」，而不是先解释统计机制。 -->
      <view class="task-hero">
        <view class="task-hero__main">
          <text class="task-hero__num">{{ pendingPoints }}</text>
          <text class="task-hero__unit">{{ t('taskCenter.hero_points_unit') }}</text>
        </view>
        <text class="task-hero__sub">
          {{ pendingCount > 0 ? t('taskCenter.hero_pending', { count: pendingCount }) : t('taskCenter.hero_none') }}
        </text>
        <text v-if="easiest" class="task-hero__hint">
          {{ t('taskCenter.hero_hint', { title: easiest.item.task.title, gap: easiest.gapText }) }}
        </text>
        <text v-else-if="nextMilestone" class="task-hero__hint">
          {{ t('taskCenter.hero_next', { title: nextMilestone.item.task.title, gap: nextMilestone.gapText }) }}
        </text>
      </view>

      <view class="task-notice">
        <van-icon name="info-o" color="var(--su-accent)" size="12" />
        <text class="task-notice__text">{{ t('taskCenter.notice') }}</text>
      </view>

      <view v-if="errorMessage" class="task-error" role="alert">
        <text class="task-error-text">{{ errorMessage }}</text>
        <van-button size="small" plain type="primary" @click="loadProgress">{{ t('common.retry') }}</van-button>
      </view>

      <view v-if="claimMessage" class="task-claim-tip" :class="{ 'task-claim-tip--error': claimError }">
        <text>{{ claimMessage }}</text>
      </view>

      <view v-for="group in visibleGroups" :key="group.key" class="task-section">
        <view class="section-header">
          <text class="section-title">{{ t(group.titleKey) }}</text>
          <text class="section-sub">{{ t('taskCenter.task_count', { count: group.items.length }) }}</text>
        </view>

        <!-- 一次性新手任务领完就从主列表消失，只留一行可展开的归档：
             已完成的一次性引导长期占据首屏没有任何价值。 -->
        <view v-if="group.key === 'guide' && group.collapsed" class="task-list task-list--collapsed">
          <button class="task-collapse" @click="guideOpen = !guideOpen">
            <van-icon :name="guideOpen ? 'arrow-up' : 'arrow-down'" size="12" />
            <text>{{ t('taskCenter.guide_collapsed', { count: group.items.length }) }}</text>
          </button>
        </view>

        <view v-if="!(group.key === 'guide' && group.collapsed && !guideOpen)" class="task-list">
          <TaskRow
            v-for="item in group.items"
            :key="item.task.id"
            :item="item"
            :reset-text="group.resetText"
            :hint="hintOf(item)"
            :icon="group.icon"
            :icon-color="group.color"
            :claiming="claimingId === item.task.id"
            @claim="claim(item)"
          />
        </view>
      </view>

      <van-empty
        v-if="!loading && !errorMessage && progresses.length === 0"
        class="task-empty"
        :description="t('taskCenter.empty')"
      />
    </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18nStore } from '@/locale/i18n'
import { getTaskProgress, claimTask } from '@/api/task'
import TaskRow from '@/components/TaskRow.vue'

const router = useRouter()
const { t } = useI18nStore()

const progresses = ref([])
const loading = ref(false)
const errorMessage = ref('')
const claimingId = ref(null)
const claimMessage = ref('')
const claimError = ref(false)
const guideOpen = ref(false)

/** 一次性任务按「它想让人做什么」拆两类：
 *  引导 —— 注册、首单、分享，做完就该消失；
 *  里程碑 —— 首颗星球、累计 100 kg，是长期目标，和星球页共用同一套数据。
 *  三类混装在一组里（原「特别任务」）会让引导和成就看起来同权。 */
const GUIDE_METRICS = ['login', 'share', 'invite', 'orders']

const GROUPS = [
  { key: 'daily', type: 'DAILY', titleKey: 'taskCenter.group_daily', resetKey: 'taskCenter.reset_daily', icon: 'clock-o', color: 'var(--su-primary)' },
  { key: 'weekly', type: 'WEEKLY', titleKey: 'taskCenter.group_weekly', resetKey: 'taskCenter.reset_weekly', icon: 'calendar-o', color: '#2196f3' },
  { key: 'monthly', type: 'MONTHLY', titleKey: 'taskCenter.group_monthly', resetKey: 'taskCenter.reset_monthly', icon: 'award-o', color: '#7c4dff' },
  { key: 'milestone', type: 'ONCE', titleKey: 'taskCenter.group_milestone', resetKey: '', icon: 'fire', color: 'var(--su-primary)' },
  { key: 'guide', type: 'ONCE', titleKey: 'taskCenter.group_guide', resetKey: '', icon: 'smile-o', color: '#2196f3' },
]

const groups = computed(() =>
  GROUPS.map((g) => {
    let items = progresses.value.filter((p) => p.task.task_type === g.type)
    if (g.key === 'milestone') items = items.filter((p) => !GUIDE_METRICS.includes(p.task.metric))
    if (g.key === 'guide') items = items.filter((p) => GUIDE_METRICS.includes(p.task.metric))
    return {
      ...g,
      items,
      resetText: g.resetKey ? t(g.resetKey) : '',
      collapsed: g.key === 'guide' && items.length > 0 && items.every((p) => p.claimed),
    }
  }),
)

const visibleGroups = computed(() => groups.value.filter((g) => g.items.length > 0))

const claimable = computed(() =>
  progresses.value.filter((p) => p.metric_supported && p.completed && !p.claimed),
)
const pendingCount = computed(() => claimable.value.length)
const pendingPoints = computed(() => claimable.value.reduce((sum, p) => sum + (Number(p.task.reward_points) || 0), 0))

const fmt = (v) => (Number.isInteger(v) ? String(v) : v.toFixed(1))

function gapText(item) {
  const target = Number(item.task.target) || 0
  const current = Number(item.current) || 0
  const gap = target - current
  if (gap <= 0) return ''
  // 「还差 1 天连续投放」读起来像病句，缺口处只取量纲（天 / kg / 次 / 位 / 颗）
  const short = SHORT_UNITS[item.task.metric]
  const unit = short ? t(short) : ''
  return unit ? `${fmt(gap)} ${unit}` : fmt(gap)
}

/** 「最省力」= 缺口占目标比例最小，且**今天就能补上**。
 *  连击类任务（streak）一天只能加一天，比例再高今天也完不成；与它并列的
 *  「回收3次 2/3」却能靠一次投放补上，所以同比例时把能当天完成的排前面。 */
const ONDAY_METRICS = ['orders', 'carbon', 'weight', 'share', 'invite']

const easiest = computed(() => {
  const candidates = progresses.value
    .filter((p) => p.metric_supported && !p.completed && Number(p.task.target) > 0)
    .map((p) => ({
      item: p,
      ratio: (Number(p.current) || 0) / Number(p.task.target),
      oneday: ONDAY_METRICS.includes(p.task.metric),
    }))
    .filter((x) => x.ratio > 0 && x.ratio < 1)
    .sort((a, b) => b.ratio - a.ratio || Number(b.oneday) - Number(a.oneday))
  if (!candidates.length) return null
  return { item: candidates[0].item, gapText: gapText(candidates[0].item) }
})

/** 没有「差一点」的任务时，退而给长期目标里最接近的那个，避免速览卡空着。 */
const nextMilestone = computed(() => {
  const candidates = progresses.value
    .filter((p) => p.metric_supported && !p.completed && Number(p.task.target) > 0)
    .map((p) => ({ item: p, ratio: (Number(p.current) || 0) / Number(p.task.target) }))
    .sort((a, b) => b.ratio - a.ratio)
  if (!candidates.length) return null
  return { item: candidates[0].item, gapText: gapText(candidates[0].item) }
})

const METRIC_UNITS = {
  orders: 'taskCenter.unit_orders',
  carbon: 'taskCenter.unit_carbon',
  weight: 'taskCenter.unit_weight',
  invite: 'taskCenter.unit_invite',
  share: 'taskCenter.unit_share',
  login: 'taskCenter.unit_login',
  streak: 'taskCenter.unit_streak',
  planet: 'taskCenter.unit_planet',
}

/** 只取量纲的短单位，用于「还差 1 天」这类句子；完整单位留给进度行。 */
const SHORT_UNITS = {
  orders: 'taskCenter.short_orders',
  carbon: 'taskCenter.short_carbon',
  weight: 'taskCenter.short_weight',
  invite: 'taskCenter.short_invite',
  share: 'taskCenter.short_share',
  login: 'taskCenter.short_login',
  streak: 'taskCenter.short_streak',
  planet: 'taskCenter.short_planet',
}

function hintOf(item) {
  // 分享任务的细则原来写在页首黄条里，占着全页的黄金位置解释一张卡的规则；
  // 挪到该卡自己的行内，谁用谁看见。
  if (item.task.metric === 'share') return t('taskCenter.share_hint')
  return ''
}

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) {
    wx.navigateBack()
  } else {
    router.back()
  }
}

async function loadProgress() {
  loading.value = true
  errorMessage.value = ''
  try {
    progresses.value = await getTaskProgress()
  } catch (e) {
    console.error('Failed to load task progress:', e)
    errorMessage.value = t('taskCenter.load_failed')
  } finally {
    loading.value = false
  }
}

async function claim(item) {
  if (claimingId.value !== null) return
  claimingId.value = item.task.id
  claimError.value = false
  claimMessage.value = ''
  try {
    const result = await claimTask(item.task.id)
    const target = progresses.value.find((p) => p.task.id === item.task.id)
    if (target) target.claimed = true
    claimMessage.value = t('taskCenter.claim_success', { points: result.reward_points, balance: result.balance_after })
  } catch (e) {
    const status = e?.response?.status
    claimError.value = true
    if (status === 409) {
      claimMessage.value = t('taskCenter.claim_already')
      const target = progresses.value.find((p) => p.task.id === item.task.id)
      if (target) target.claimed = true
    } else if (status === 412) {
      claimMessage.value = t('taskCenter.claim_incomplete')
    } else if (status === 422) {
      claimMessage.value = t('taskCenter.claim_unsupported')
    } else {
      claimMessage.value = t('taskCenter.claim_failed')
    }
  } finally {
    claimingId.value = null
  }
}

onMounted(loadProgress)
</script>

<style scoped>
.task-page {
  background: var(--su-ground);
  min-height: 100vh;
  padding-top: 56px;
}

.task-content {
  /* 底部留出无障碍悬浮球的高度：浮球曾压住「分享给好友」的奖励区 */
  padding: 12px 12px 104px;
}

.task-hero {
  padding: 16px;
  margin-bottom: 10px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
}

.task-hero__main {
  display: flex;
  align-items: baseline;
  gap: 4px;
}

.task-hero__num {
  font-size: 30px;
  font-weight: 700;
  line-height: 1;
  color: var(--su-primary);
}

.task-hero__unit {
  font-size: 13px;
  color: var(--su-text-2);
}

.task-hero__sub {
  display: block;
  margin-top: 6px;
  font-size: 12px;
  color: var(--su-text-2);
}

.task-hero__hint {
  display: block;
  margin-top: 4px;
  font-size: 11px;
  color: var(--su-text-3);
  white-space: normal;
  overflow-wrap: anywhere;
}

.task-notice {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  padding: 8px 12px;
  margin-bottom: 10px;
  background: rgba(224, 163, 60, 0.1);
  border-radius: var(--su-radius-btn);
  color: var(--su-accent);
}

.task-notice__text {
  flex: 1;
  min-width: 0;
  font-size: 11px;
  line-height: 1.45;
  white-space: normal;
  overflow-wrap: anywhere;
}

.task-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 12px 14px;
  margin-bottom: 12px;
  background: rgba(198, 40, 40, 0.1);
  border-radius: var(--su-radius-btn);
}

.task-error-text {
  flex: 1;
  font-size: 12px;
  color: var(--su-danger);
  line-height: 1.5;
}

.task-claim-tip {
  padding: 10px 12px;
  margin-bottom: 12px;
  border-radius: 10px;
  font-size: 12px;
  line-height: 1.5;
  background: var(--su-primary-tint);
  color: var(--su-primary);
}

.task-claim-tip--error {
  background: rgba(198, 40, 40, 0.1);
  color: var(--su-danger);
}

.task-section {
  margin-bottom: 14px;
}

.section-header {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  padding: 6px 4px 8px;
}

.section-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}

.section-sub {
  font-size: 11px;
  color: var(--su-text-3);
}

.task-list {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  overflow: hidden;
}

.task-list--collapsed {
  margin-bottom: 0;
}

.task-collapse {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  padding: 12px 14px;
  background: transparent;
  border: none;
  font-size: 12px;
  color: var(--su-text-3);
  text-align: left;
}

.task-empty {
  padding: 24px 0;
}
</style>
