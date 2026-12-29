<template>
  <!-- 今日动态卡片：只呈现 GET /feed/recent 的真实聚合；feed 为 null 时整块不渲染 -->
  <section v-if="stats" class="feed-section">
    <div class="feed-head">
      <div class="feed-head-text">
        <span class="feed-title">{{ t('feed.title') }}</span>
        <!-- 这一块全部是「全站」口径（GET /feed/recent 的全站聚合），
             上面的积分/累计减碳是「我的」。不把口径写在脸上，用户必然把
             「本周减碳 56.1」读成自己的（它比我的累计 7.7 还大）。 -->
        <span class="feed-scope">{{ t('feed.scope') }}</span>
      </div>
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
      <div v-for="(a, i) in visibleActivities" :key="i" class="feed-item">
        <span class="feed-dot" aria-hidden="true"></span>
        <span class="feed-action">{{ activityText(a) }}</span>
        <span class="feed-time">{{ relativeAgo(a.acted_at) }}</span>
      </div>
      <!-- 默认只露 3 条：多出来的都是同句式重复（8 条里两种材质），
           全铺开占掉近三分之一屏，却不回答「我下一步做什么」。
           展开是本地折叠，不额外请求接口。 -->
      <div v-if="stats.activities.length > 3" class="feed-toggle" @click="showAll = !showAll">
        {{ showAll ? t('feed.less') : t('feed.more', { n: stats.activities.length - 3 }) }}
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
 *     total_participants, recent_activities:
 *       [{ kind, material_type, item_name, anonymous, acted_at }] }
 *
 * 约束：这里只做展示与数字格式化，不做任何估算、放大或占位；
 * 后端没给（feed=null）就整块不渲染，聚合为 0 就显示 0 + 如实空态。
 * 动态文案与相对时间由前端按当前语言组装，后端只回结构化事实。
 */
import { computed, ref } from 'vue'
import { useI18nStore } from '@/locale/i18n'
import { materialLabel } from '@/utils/material'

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

/** 默认 3 条，展开后才铺满接口给的（最多 10 条）。 */
const showAll = ref(false)
const visibleActivities = computed(() => {
  const all = stats.value ? stats.value.activities : []
  return showAll.value ? all : all.slice(0, 3)
})

function activityText(a) {
  if (a.kind === 'recycle') {
    return t('feed.action_recycle', { material: materialLabel(a.material_type, t) })
  }
  const name = a.item_name || t('feed.exchange_default')
  return t('feed.action_exchange', { name })
}

function relativeAgo(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime())) return ''
  const deltaMin = Math.floor((Date.now() - d.getTime()) / 60000)
  if (deltaMin < 1) return t('feed.just_now')
  if (deltaMin < 60) return t('feed.minutes_ago', { n: deltaMin })
  const hours = Math.floor(deltaMin / 60)
  if (hours < 24) return t('feed.hours_ago', { n: hours })
  return t('feed.days_ago', { n: Math.floor(deltaMin / 1440) })
}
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
  gap: 8px;
}
.feed-head-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.feed-title {
  font-size: 15px;
  font-weight: 600;
  color: #212121;
}
/* 口径说明：比正文再弱一档，但必须能读清 —— 它是这一块数字的定语 */
.feed-scope {
  margin-top: 2px;
  font-size: 11px;
  line-height: 1.35;
  color: #757575;
}
.feed-participants {
  font-size: 12px;
  /* #4caf50 白底 2.78:1，实测不达 4.5:1（AC-8）；换成更深一档的绿 */
  color: #2e7d32;
}
.feed-stats {
  display: flex;
  gap: 12px;
  margin-top: 10px;
}
/* 折叠入口：整行可点，字号与时间列同级，不做成按钮（它是阅读动作不是操作） */
.feed-toggle {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed #e0e0e0;
  font-size: 13px;
  color: #2e7d32;
  text-align: center;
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
  color: #565d66;
}
.feed-empty {
  margin-top: 10px;
  font-size: 13px;
  color: #565d66;
}
</style>
