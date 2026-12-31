<template>
  <view class="task-row" :class="{ 'task-row--done': finished }">
    <view class="task-row__icon">
      <van-icon :name="icon" :color="iconColor" />
    </view>

    <view class="task-row__info">
      <!-- 标题与酬劳同一行：酬劳是「多少」，动作是「做什么」，
           两者必须分居两侧，不能轮流占用同一个槽位。 -->
      <view class="task-row__head">
        <text class="task-row__title">{{ item.task.title }}</text>
        <text v-if="item.task.reward_points > 0" class="task-row__badge">+{{ item.task.reward_points }} {{ t('taskCenter.unit_points') }}</text>
      </view>

      <text class="task-row__desc">{{ item.task.description }}</text>

      <view v-if="item.metric_supported" class="task-row__progress">
        <view class="task-row__track">
          <view class="task-row__fill" :style="{ width: percent + '%' }"></view>
        </view>
        <!-- 单位并入进度行，「目标：1 次回收」不再单独占一行：
             同一件事在一张卡上说两遍，14 张卡就说了 28 遍。 -->
        <text class="task-row__progress-text">
          {{ done ? t('taskCenter.reached') : t('taskCenter.progress') }}
          {{ currentText }} / {{ targetText }} {{ unitText }}
          <text v-if="overageText" class="task-row__over">{{ overageText }}</text>
        </text>
      </view>
      <text v-else class="task-row__unsupported">{{ t('taskCenter.progress_unsupported') }}</text>

      <text v-if="resetLine" class="task-row__reset">{{ resetLine }}</text>
      <text v-if="hint" class="task-row__hint">{{ hint }}</text>
    </view>

    <view class="task-row__action">
      <van-button
        v-if="canClaim"
        size="small"
        type="primary"
        :loading="claiming"
        @click="$emit('claim')"
      >{{ t('taskCenter.claim') }}</van-button>
      <text v-else-if="item.claimed" class="task-row__state task-row__state--muted">{{ t('taskCenter.claimed') }}</text>
      <text v-else-if="item.completed" class="task-row__state">{{ t('taskCenter.completed') }}</text>
    </view>
  </view>
</template>

<script setup>
import { computed } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const props = defineProps({
  item: { type: Object, required: true },
  /** 周期重置文案，如「今天 24:00 重置」；一次性任务传空串 */
  resetText: { type: String, default: '' },
  /** 卡片级提醒，如分享任务的「需在分享页完成真实分享后才记录」 */
  hint: { type: String, default: '' },
  icon: { type: String, default: 'clock-o' },
  iconColor: { type: String, default: 'var(--su-primary)' },
  claiming: { type: Boolean, default: false },
})

defineEmits(['claim'])

const { t } = useI18nStore()

/** 口径 → 单位词条。后端加新口径而前端未发版时，退化成裸数字而不是英文枚举码。 */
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

/** 连击任务的「重置」不是清零：连续天数跨天保留，每天只是把「今天投过了吗」
 *  重新问一遍。挂「今天 24:00 重置」会让人以为 2/3 到 24:00 变回 0/3。 */
const resetLine = computed(() => {
  if (props.item.task.metric === 'streak') return t('taskCenter.reset_streak')
  return props.resetText
})

/** 只取量纲的短单位，与页面速览卡的「还差 1 天」共用同一套词条。 */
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

const target = computed(() => Number(props.item.task.target) || 0)
const current = computed(() => {
  const raw = Number(props.item.current) || 0
  return Math.max(0, Math.min(raw, target.value || raw))
})
const percent = computed(() => {
  if (!props.item.metric_supported) return 0
  return Math.max(0, Math.min(100, Number(props.item.percent) || 0))
})
const done = computed(() => props.item.completed || (target.value > 0 && current.value >= target.value))
const canClaim = computed(() => props.item.metric_supported && props.item.completed && !props.item.claimed)
const finished = computed(() => props.item.claimed || (props.item.completed && !canClaim.value))

const unitText = computed(() => {
  const key = METRIC_UNITS[props.item.task.metric]
  if (!key) return ''
  const label = t(key)
  // 词条本身已带单位名（「次回收」），中文里要空格分隔数字与单位
  return label ? ` ${label}` : ''
})

const fmt = (v) => (Number.isInteger(v) ? String(v) : v.toFixed(1))

const currentText = computed(() => fmt(current.value))
const targetText = computed(() => fmt(target.value))

/** 超额量必须带单位：页面满是积分，「+2.1」会被读成 2.1 积分，其实是 2.1 kg。
 *  但单位只取量纲（kg / 次 / 天），完整单位「kg 减碳」留给上面的进度行，
 *  否则同一行会连说两遍「次回收」。 */
const overageText = computed(() => {
  if (!props.item.metric_supported) return ''
  const over = (Number(props.item.current) || 0) - target.value
  if (over <= 0) return ''
  const short = SHORT_UNITS[props.item.task.metric]
  return t('taskCenter.overage', { value: fmt(over), unit: short ? t(short) : '' })
})

</script>

<style scoped>
.task-row {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px 12px;
  border-bottom: 1px solid var(--su-line);
}

.task-row:last-child {
  border-bottom: none;
}

.task-row--done .task-row__title {
  color: var(--su-text-2);
}

.task-row__icon {
  flex-shrink: 0;
  width: 40px;
  height: 40px;
  border-radius: var(--su-radius-icon);
  background: var(--su-primary-tint);
  display: flex;
  align-items: center;
  justify-content: center;
}

.task-row__info {
  flex: 1;
  min-width: 0;
}

.task-row__head {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.task-row__title {
  flex: 1;
  min-width: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-1);
  line-height: 1.35;
}

.task-row__badge {
  flex-shrink: 0;
  font-size: 11px;
  font-weight: 600;
  color: var(--su-accent);
  background: rgba(224, 163, 60, 0.14);
  border-radius: 8px;
  padding: 1px 6px;
  white-space: nowrap;
}

.task-row__desc {
  display: block;
  margin-top: 3px;
  font-size: 12px;
  color: var(--su-text-3);
  line-height: 1.45;
}

.task-row__progress {
  margin-top: 8px;
}

.task-row__track {
  height: 5px;
  background: var(--su-line);
  border-radius: 3px;
  overflow: hidden;
}

.task-row__fill {
  height: 100%;
  background: var(--su-primary);
  border-radius: 3px;
  transition: width 0.3s ease;
}

.task-row__progress-text {
  display: block;
  margin-top: 4px;
  font-size: 11px;
  color: var(--su-text-2);
  white-space: normal;
  overflow-wrap: anywhere;
}

.task-row__over {
  margin-left: 4px;
  color: var(--su-brand, #2f7d5d);
}

.task-row__unsupported {
  display: block;
  margin-top: 6px;
  font-size: 11px;
  color: var(--su-text-3);
}

.task-row__reset,
.task-row__hint {
  display: block;
  margin-top: 3px;
  font-size: 11px;
  color: var(--su-text-3);
  white-space: normal;
  overflow-wrap: anywhere;
}

.task-row__action {
  flex-shrink: 0;
  min-width: 52px;
  display: flex;
  justify-content: flex-end;
  align-self: center;
}

.task-row__state {
  font-size: 12px;
  color: var(--su-primary);
  white-space: nowrap;
}

.task-row__state--muted {
  color: var(--su-text-3);
}
</style>
