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
      <span class="feed-participants" :class="{ 'feed-participants--empty': stats.participants === 0 }">{{ t('feed.participants', { count: stats.participants }) }}</span>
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
    <!-- 摘要行：这一块真正的信息量只有三件事 —— 今天投了多少次、
         都是什么料、最近一次多久前。原来用 8 条同句式流水表达它，
         占掉近三分之一屏却没多给一个事实。摘要行由后端真实聚合算出
         （today_recycled_count / today_by_material），不是拿前 10 条凑的。 -->
    <div v-if="stats.todayCount > 0" class="feed-summary">
      <span class="feed-summary-main">{{ t('feed.today_count', { n: stats.todayCount }) }}</span>
      <span v-if="materialMix" class="feed-summary-sep" aria-hidden="true">·</span>
      <span v-if="materialMix" class="feed-summary-mix">{{ materialMix }}</span>
      <span v-if="latestAgo" class="feed-summary-sep" aria-hidden="true">·</span>
      <span v-if="latestAgo" class="feed-summary-ago">{{ t('feed.recent_one', { ago: latestAgo }) }}</span>
    </div>
    <div v-if="stats.activities.length" class="feed-list">
      <div v-for="(a, i) in visibleActivities" :key="i" class="feed-item">
        <span class="feed-dot" aria-hidden="true"></span>
        <span class="feed-action">{{ activityText(a) }}</span>
        <span class="feed-time">{{ relativeAgo(a.acted_at) }}</span>
      </div>
      <!-- 明细默认收起：摘要行已经把「多少次/什么料/多久前」说完，
           再默认铺 3 条同句式流水只是把行动区挤下去。想核对细节的人点开即可。 -->
      <div class="feed-toggle" @click="listOpen = !listOpen">
        {{ listOpen ? t('feed.hide_list') : t('feed.show_list', { n: stats.activities.length }) }}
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
import { materialLabel, materialShortLabel } from '@/utils/material'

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
    todayCount: Number(props.feed.today_recycled_count) || 0,
    byMaterial:
      props.feed.today_by_material && typeof props.feed.today_by_material === 'object'
        ? props.feed.today_by_material
        : {},
    activities: Array.isArray(props.feed.recent_activities)
      ? props.feed.recent_activities
      : [],
  }
})

/** 材质分布：「塑料瓶 1 / 塑料桶 1」，按次数降序。
 *  用短名而不是码：这行要给攒瓶子的普通人读，「PET 1」是行业写法，
 *  「PET 塑料瓶 1」又长又重复（码和品类是同一件事）。超过两类就收成
 *  「塑料瓶 等 3 类」——材质类目以后只会变多，这一行必须先定好收口规则，
 *  否则玻璃、金属一进来就会把它挤成两行。未知码原样回退，不编译名。 */
const materialMix = computed(() => {
  if (!stats.value) return ''
  const entries = Object.entries(stats.value.byMaterial)
    .map(([code, n]) => [String(code), Number(n) || 0])
    .filter(([, n]) => n > 0)
    .sort((a, b) => b[1] - a[1])
  if (!entries.length) return ''
  const names = entries.map(([code, n]) => materialShortLabel(code, t) + ' ' + n)
  if (names.length <= 2) return names.join(' / ')
  return t('feed.summary_more', { first: materialShortLabel(entries[0][0], t), n: names.length })
})

/** 最近一次投放/兑换的时间差，复用列表里的相对时间格式。 */
const latestAgo = computed(() => {
  if (!stats.value || !stats.value.activities.length) return ''
  return relativeAgo(stats.value.activities[0].acted_at)
})

/** 明细默认收起：摘要行已把概况说完，展开是本地行为，不额外请求接口。 */
const listOpen = ref(false)
const visibleActivities = computed(() => {
  const all = stats.value ? stats.value.activities : []
  return listOpen.value ? all : []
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
/* 零值不承担「正向参与」语义：退回中性灰，避免空态被读成成绩 */
.feed-participants--empty {
  color: var(--su-text-3);
}
.feed-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 6px;
  margin-top: 10px;
  font-size: 13px;
  color: #424242;
}
.feed-summary-main {
  font-weight: 600;
  color: #2e7d32;
}
.feed-summary-sep {
  color: #bdbdbd;
}
.feed-summary-mix,
.feed-summary-ago {
  color: #565d66;
  font-size: 12px;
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
  font-variant-numeric: tabular-nums;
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
