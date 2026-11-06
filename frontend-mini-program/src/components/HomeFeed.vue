<template>
  <!-- 今日动态卡片：只呈现 GET /feed/recent 的真实聚合；feed 为 null 时整块不渲染 -->
  <section v-if="stats" class="feed-section">
    <div class="feed-head">
      <span class="feed-title">{{ t('feed.title') }}</span>
      <span class="feed-participants">{{ t('feed.participants', { count: stats.participants }) }}</span>
    </div>
    <div class="feed-stats">
      <div class="feed-stat">
        <div class="feed-stat-value">
          {{ stats.todayKg.toFixed(1) }}<span class="feed-stat-unit">kg</span>
        </div>
        <div class="feed-stat-label">{{ t('feed.today_recycled') }}</div>
      </div>
      <div class="feed-stat">
        <div class="feed-stat-value">
          {{ stats.weekCarbonKg.toFixed(1) }}<span class="feed-stat-unit">kg</span>
        </div>
        <div class="feed-stat-label">{{ t('feed.week_carbon') }}</div>
      </div>
    </div>
    <div v-if="stats.activities.length" class="feed-list">
      <div v-for="(a, i) in stats.activities" :key="i" class="feed-item">
        <span class="feed-dot" aria-hidden="true"></span>
        <span class="feed-action">{{ a.action }}</span>
        <span class="feed-time">{{ a.time_ago }}</span>
      </div>
    </div>
    <div v-else class="feed-empty">{{ t('feed.empty') }}</div>
  </section>
</template>

<script setup>
/**
 * HomeFeed - 首页「今日动态」展示组件。
 *
 * 输入是后端 `GET /api/v1/feed/recent` 的原始 data 块：
 *   { today_total_recycled_kg, this_week_carbon_reduction_kg,
 *     total_participants, recent_activities: [{ action, anonymous, time_ago }] }
 *
 * 约束：这里只做展示与数字格式化，不做任何估算、放大或占位；
 * 后端没给（feed=null）就整块不渲染，聚合为 0 就显示 0 + 如实空态。
 */
import { computed } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  feed: {
    type: Object,
    default: null,
  },
})

const stats = computed(() => {
  if (!props.feed) return null
  return {
    todayKg: Number(props.feed.today_total_recycled_kg) || 0,
    weekCarbonKg: Number(props.feed.this_week_carbon_reduction_kg) || 0,
    participants: Number(props.feed.total_participants) || 0,
    activities: Array.isArray(props.feed.recent_activities)
      ? props.feed.recent_activities
      : [],
  }
})
</script>

<style scoped>
.feed-section {
  margin: 0 16px 16px;
  background: #fff;
  border-radius: 14px;
  padding: 14px 16px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
}
.feed-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}
.feed-title {
  font-size: 15px;
  font-weight: 600;
  color: #212121;
}
.feed-participants {
  font-size: 12px;
  color: #4caf50;
}
.feed-stats {
  display: flex;
  gap: 12px;
  margin-top: 10px;
}
.feed-stat {
  flex: 1;
  background: #f1f8e9;
  border-radius: 10px;
  padding: 10px 12px;
}
.feed-stat-value {
  font-size: 20px;
  font-weight: 700;
  color: #2e7d32;
  line-height: 1.1;
}
.feed-stat-unit {
  font-size: 12px;
  font-weight: 400;
  margin-left: 2px;
}
.feed-stat-label {
  margin-top: 2px;
  font-size: 12px;
  color: #6d6d6d;
}
.feed-list {
  margin: 10px 0 0;
}
.feed-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 0;
  font-size: 13px;
  color: #424242;
  border-top: 1px solid #f2f2f2;
}
.feed-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #66bb6a;
  flex: none;
}
.feed-action {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.feed-time {
  flex: none;
  font-size: 12px;
  color: #9e9e9e;
}
.feed-empty {
  margin-top: 10px;
  font-size: 13px;
  color: #9e9e9e;
}
</style>
