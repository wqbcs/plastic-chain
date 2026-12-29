<template>
  <view class="challenge-card" :class="{ 'challenge-card--featured': featured, 'challenge-card--done': done }">
    <view v-if="featured" class="challenge-card__header">
      <van-tag type="primary" class="challenge-card__tag">{{ t('challenge.recommended') }}</van-tag>
      <text v-if="reason" class="challenge-card__reason">{{ reason }}</text>
    </view>

    <view class="challenge-card__body">
      <view class="challenge-card__icon">
        <van-icon :name="iconName" color="var(--su-primary)" />
      </view>

      <view class="challenge-card__info">
        <text class="challenge-card__title">{{ challenge.title }}</text>
        <text class="challenge-card__desc">{{ challenge.description }}</text>

        <!-- 时间维度：后端一直下发 start_at / end_at，此前页面从未渲染，
             于是「冲刺」挑战看不到还剩几天，学生判断不了来不来得及。 -->
        <view v-if="deadline" class="challenge-card__deadline" :class="'challenge-card__deadline--' + deadline.state">
          <van-icon :name="deadline.icon" size="12" />
          <text>{{ deadline.text }}</text>
        </view>

        <view v-if="hasReward" class="challenge-card__reward">
          <van-icon name="gold-coin-o" color="var(--su-accent)" />
          <text>{{ t('challenge.reward_line', { points: challenge.reward_points }) }}</text>
        </view>

        <view class="challenge-card__progress">
          <view class="challenge-card__track">
            <view class="challenge-card__fill" :style="{ width: percent + '%' }"></view>
          </view>
          <view class="challenge-card__progress-row">
            <text class="challenge-card__progress-text">{{ progressLine }}</text>
            <text v-if="gapLine" class="challenge-card__gap">{{ gapLine }}</text>
          </view>
          <!-- 达标 = 已到账（后端懒结算，达标即发）。这句必须出现在卡上：
               否则「进度满格 + 已达成」的学生不知道钱到底进没进。 -->
          <view v-if="awarded" class="challenge-card__awarded">
            <van-icon name="checked" color="var(--su-primary)" size="12" />
            <text>{{ t('challenge.reward_paid') }}</text>
          </view>
        </view>
      </view>

      <view class="challenge-card__action">
        <van-button size="small" type="primary" round :disabled="done" @click="$emit('act')">
          {{ done ? t('challenge.done_btn') : t('challenge.go_act') }}
        </van-button>
      </view>
    </view>
  </view>
</template>

<script setup>
import { computed } from 'vue'
import { useI18nStore } from '@/locale/i18n'
import { fmtTrim } from '@/utils/number'
import { daysLeft, deadlineState, gapToTarget, monthDay } from '@/utils/challengeMeta'
import { useCountUp } from '@/utils/useCountUp'

/**
 * 挑战卡：推荐卡与列表卡共用一份实现。
 *
 * 此前两处各写一份 HTML，已经分叉出「同动作两种按钮样式」「推荐卡多一行 header」
 * 「完成态只出现在一处」三个差异。同一份数据两套呈现 = 必然再分叉，所以抽组件，
 * 差异只留一个 `featured` 开关。
 */
const props = defineProps({
  challenge: { type: Object, required: true },
  progress: { type: Object, default: () => ({ current: 0, target: 0, percent: 0, completed: false, awarded: false }) },
  featured: { type: Boolean, default: false },
  /** 推荐依据文案（仅推荐卡传），由父级按行为原型生成。 */
  reason: { type: String, default: '' },
})

defineEmits(['act'])

const { t } = useI18nStore()

/** 度量 → 已验证可用的 Vant 图标；未知度量回退勋章图标，避免引用失效图标。 */
const METRIC_ICONS = { carbon: 'fire-o', points: 'gold-coin-o', orders: 'orders-o' }
/** 度量 → 单位词条。target 是裸数字，不带单位就变成「90 / 500」看不出是什么。 */
const METRIC_UNITS = { carbon: 'challenge.unit.carbon', points: 'challenge.unit.points', orders: 'challenge.unit.orders' }

const iconName = computed(() => METRIC_ICONS[props.challenge.metric] || 'medal-o')
const done = computed(() => !!props.progress.completed)
const awarded = computed(() => !!props.progress.awarded)
const hasReward = computed(() => Number(props.challenge.reward_points || 0) > 0)
const percent = computed(() => {
  // 有目标时用「屏上正显示的那个数」重算宽度：滚动过程中条、数字、差额三者同源，
  // 否则会出现条已走满、文字还是旧值这种自相矛盾的一帧。
  if (target.value > 0) return Math.max(0, Math.min(100, (currentShown.value / target.value) * 100))
  return Math.max(0, Math.min(100, Number(props.progress.percent) || 0))
})
const target = computed(() => Number(props.challenge.target || 0))

const unitStr = computed(() => {
  const key = METRIC_UNITS[props.challenge.metric]
  if (!key) return ''
  const val = t(key)
  return val === key ? '' : val
})

/** 进度行：「进度 90 / 500 积分」；达标后封顶并改口「已达成」。
 *  数字走一遍（useCountUp）：值从旧到新时滚 400ms，首次渲染直接终值。
 *  进度、差额、百分比三处都吃同一个 shown，滚动过程中三者不会各说各的。 */
const currentRaw = computed(() => Math.min(Number(props.progress.current || 0), target.value))
const { shown: currentShown } = useCountUp(currentRaw, { duration: 400 })

const progressLine = computed(() => {
  const body = `${fmtTrim(currentShown.value, 1)} / ${target.value}${unitStr.value ? ' ' + unitStr.value : ''}`
  return done.value ? `${t('challenge.reached')} ${body}` : `${t('challenge.progress')} ${body}`
})

/** 还差多少：达标就不显示，避免「还差 0」这种废话。
 *  用 currentShown（屏上正显示的那个数）算差额，而不是原始值——
 *  滚动中间帧若拿原始值算，会出现「进度 3.2 / 50 · 还差 42.4」这种同屏不可复算。 */
const gapLine = computed(() => {
  if (done.value || !target.value) return ''
  const gap = gapToTarget(currentShown.value, target.value, fmtTrim)
  if (gap <= 0) return ''
  return t('challenge.gap_left', { left: fmtTrim(gap, 1), unit: unitStr.value })
})

/** 截止信息：状态决定文案与图标，非法时间整块不渲染（不猜、不硬编一个日期）。 */
const deadline = computed(() => {
  const state = deadlineState(props.challenge.end_at)
  if (state === 'unknown') return null
  const days = daysLeft(props.challenge.end_at)
  const md = monthDay(props.challenge.end_at)
  const date = md ? t('challenge.deadline_date', { month: md.month, day: md.day }) : ''
  if (state === 'ended') {
    return { state, icon: 'clock-o', text: t('challenge.deadline_ended', { date }) }
  }
  if (state === 'today') {
    return { state, icon: 'clock-o', text: t('challenge.deadline_today') }
  }
  return {
    state,
    icon: state === 'soon' ? 'underway-o' : 'clock-o',
    text: t('challenge.deadline_left', { days, date }),
  }
})
</script>

<style scoped>
.challenge-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  margin-bottom: 12px;
  overflow: hidden;
  padding: 14px 12px;
}

/* 推荐卡的差异只做在卡片层（左侧主色竖条），不靠按钮轻重去暗示——
   两张卡点下去跳的是同一个投递页，按钮长得不一样等于让按钮替卡片说谎。 */
.challenge-card--featured {
  border-left: 3px solid var(--su-primary);
  margin-bottom: 16px;
}

.challenge-card__header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}

.challenge-card__tag {
  font-size: 12px;
  /* 不压缩、不换行：早前 flex 把「今日推荐」挤成了竖排两行「今日推 / 荐」 */
  flex-shrink: 0;
  white-space: nowrap;
}

.challenge-card__reason {
  font-size: 12px;
  color: var(--su-text-3);
  flex: 1;
  min-width: 0;
  line-height: 1.5;
}

/* 顶部对齐：图标、标题首行、右侧按钮落在同一条视觉基线上 */
.challenge-card__body {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.challenge-card__icon {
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

.challenge-card__info {
  flex: 1;
  min-width: 0;
}

.challenge-card__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-1);
  display: block;
}

.challenge-card__desc {
  font-size: 12px;
  color: var(--su-text-3);
  display: block;
  margin-top: 2px;
  line-height: 1.5;
}

.challenge-card__deadline {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 6px;
  font-size: 11px;
  color: var(--su-text-2);
}

/* 快到期才用强调色：天天用红色提醒等于没有提醒 */
.challenge-card__deadline--soon {
  color: var(--su-warning, #c8791a);
  font-weight: 600;
}

.challenge-card__deadline--today {
  color: var(--su-danger, #c0392b);
  font-weight: 600;
}

.challenge-card__deadline--ended {
  color: var(--su-text-3);
}

.challenge-card__reward {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--su-accent);
}

.challenge-card__progress {
  margin-top: 8px;
}

.challenge-card__track {
  height: 6px;
  background: var(--su-line);
  border-radius: 3px;
  overflow: hidden;
}

.challenge-card__fill {
  height: 100%;
  background: var(--su-primary);
  border-radius: 3px;
  transition: width 0.3s ease;
}

/* 完成态：满格 + 深主色，和「进行中」的浅进度分开 */
.challenge-card--done .challenge-card__fill {
  background: var(--su-primary-deep, var(--su-primary));
}

.challenge-card__progress-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  margin-top: 3px;
}

.challenge-card__progress-text {
  font-size: 11px;
  color: var(--su-text-2);
}

.challenge-card__gap {
  font-size: 11px;
  color: var(--su-text-3);
  flex-shrink: 0;
}

.challenge-card__awarded {
  display: flex;
  align-items: center;
  gap: 3px;
  margin-top: 3px;
  font-size: 11px;
  color: var(--su-primary);
  font-weight: 600;
}

.challenge-card__action {
  flex-shrink: 0;
  min-width: 72px;
  padding-top: 2px;
  display: flex;
  justify-content: flex-end;
}
</style>
