<template>
  <view class="ms-list">
    <view
      v-for="m in items"
      :key="m.carbonKg"
      class="ms-item"
      :class="{
        'ms-item--reached': m.reached,
        'ms-item--next': m.isNext,
        'ms-item--far': !m.reached && !m.isNext,
      }"
    >
      <van-icon
        :name="m.reached ? 'success' : 'clock-o'"
        size="16"
        :color="m.reached || m.isNext ? 'var(--su-primary)' : 'var(--su-text-3)'"
      />
      <view class="ms-body">
        <view class="ms-head">
          <text class="ms-label">{{ titleOf(m) }}</text>
          <text
            class="ms-value"
            :class="{ 'ms-value--reached': m.reached, 'ms-value--next': m.isNext }"
          >{{ rightTextOf(m) }}</text>
        </view>
        <view class="ms-bar">
          <view class="ms-bar__fill" :style="{ width: m.progressPercent + '%' }" />
        </view>
      </view>
    </view>
    <view v-if="!items.length" class="ms-empty">
      {{ failed ? t('profile.badge_load_failed') : t('gamification.no_milestones') }}
    </view>
  </view>
</template>

<script setup>
/**
 * 减碳里程碑列表 · 「我的资料」与「游戏化中心」同一份呈现。
 *
 * 两页此前各写一套：资料页有一版带进度条、中心页只有四行灰字「累计减碳 N kg」，
 * 同一份服务端数据两套观感。现在档位（来自 GET /gamification/center）由调用方
 * 传进来，呈现只在这里做一份。
 *
 * 只做呈现派生：不改阈值、不改 reached（reached 由服务端给，客户端只信它）。
 */
import { computed } from 'vue'
import { useI18nStore } from '@/locale/i18n'
import { decorateMilestones } from '@/utils/milestones'

const props = defineProps({
  /** 服务端下发的里程碑原数组：[{ carbon_kg, label, reached }] */
  milestones: { type: Array, default: () => [] },
  /** 累计减碳 kg（用于进度与差额；调用方传哪个源的都可以） */
  carbonKg: { type: Number, default: 0 },
  /** 加载失败：显示失败文案，不伪造档位 */
  failed: { type: Boolean, default: false },
})

const { t } = useI18nStore()

const items = computed(() =>
  decorateMilestones(props.milestones, Number((Number(props.carbonKg) || 0).toFixed(1)))
)

/** 有译文键用译文，服务端新增档位退回「N kg」。 */
function titleOf(m) {
  return m.labelKey ? t(m.labelKey) : `${m.carbonKg} kg`
}

/** 三态文案：已达成 / 下一档差多少 / 更远的档只报阈值。 */
function rightTextOf(m) {
  if (m.reached) return t('profile.milestone_reached')
  if (m.isNext) return t('profile.milestone_gap', { gap: m.gapKg.toFixed(1) })
  return `${m.carbonKg} kg`
}
</script>

<style scoped>
.ms-list {
  padding: 0 16px;
}
.ms-item {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--su-surface);
  padding: 12px 14px;
  border-radius: var(--su-radius-card);
  margin-bottom: 8px;
  box-shadow: var(--su-shadow);
}
.ms-item--reached {
  border-left: 4px solid var(--su-primary);
}
/* 下一档是全页唯一「马上就能拿到」的地方，必须比其余几条重；
   更远的档一律虚淡，避免四五条长得一模一样、把成长感藏死。 */
.ms-item--next {
  border: 1px solid rgba(46, 74, 58, 0.22);
  background: rgba(46, 74, 58, 0.05);
  box-shadow: none;
}
.ms-item--far {
  background: transparent;
  box-shadow: none;
  border: 1px solid var(--su-line);
  opacity: 0.72;
}
.ms-body {
  flex: 1;
  min-width: 0;
}
.ms-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}
.ms-label {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: var(--su-text-1);
  font-weight: 500;
}
.ms-value {
  font-size: 12px;
  color: var(--su-text-3);
  font-weight: 600;
  flex-shrink: 0;
}
.ms-value--reached {
  color: var(--su-primary);
}
.ms-value--next {
  color: var(--su-primary-deep);
  font-weight: 700;
}
.ms-bar {
  margin-top: 6px;
  height: 3px;
  border-radius: 2px;
  background: rgba(46, 74, 58, 0.1);
  overflow: hidden;
}
.ms-bar__fill {
  height: 100%;
  border-radius: 2px;
  background: var(--su-primary);
  transition: width 0.3s ease;
}
.ms-item--far .ms-bar__fill {
  background: var(--su-text-3);
  opacity: 0.5;
}
.ms-empty {
  font-size: 12px;
  color: var(--su-text-3);
  text-align: center;
  padding: 16px 0;
}
</style>
