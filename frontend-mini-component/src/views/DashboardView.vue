<template>
  <div class="dashboard">
    <!-- 概览失败时整屏的 0 都是假的：必须明说「没取到」，并给重试入口 -->
    <el-alert
      v-if="error"
      type="warning"
      :closable="false"
      show-icon
      title="概览数据没有取到"
    >
      <template #default>
        <div class="dash-error">
          <span class="dash-error__hint">下面这些 0 不是真实数值，而是接口失败后的占位。先确认服务在运行，再重试。</span>
          <el-button size="small" :loading="loading" @click="reload">重试</el-button>
        </div>
      </template>
    </el-alert>

    <!-- 北极星：月度循环塑料总重量。放在最上面，是因为这一屏别的数字都是过程量
         （用户数、订单数、库存），只有它能回答「这个月到底让多少塑料重新进了循环」。
         累计量也一并给出来：单看月度会被「基期太差」骗，单看累计会被「只增不减」骗。 -->
    <el-card class="north-star" shadow="never">
      <div class="north-star__body">
        <div class="north-star__label">本月循环塑料总重量</div>
        <div class="north-star__value">
          <span class="north-star__num">{{ error ? '—' : fmtKg(summary.month_recycled_kg) }}</span>
          <span class="north-star__unit">kg</span>
        </div>
        <div class="north-star__meta">
          <span>{{ summary.month_label || '本月' }}</span>
          <span class="north-star__dot">·</span>
          <span>历史累计 {{ fmtKg(summary.total_recycled_kg) }} kg</span>
        </div>
      </div>
    </el-card>

    <!-- 北极星走势：只给「本月一个数」看不出这个月在变好还是变差。
         空月由后端补 0，折线不会跳过死月份 —— 这是刻意的，跳过等于美化。
         但「0」有两种含义：真的零回收，和平台还没开始。两者必须说清楚，
         否则运营会把尚未上线的月份读成「断档」。 -->
    <el-card shadow="never" class="series-card">
      <template #header>
        <div class="series-card__head">
          <span>月度循环重量（近 12 个月）</span>
          <span class="series-card__hint">按自然月，仅统计已核验订单</span>
        </div>
      </template>
      <div :ref="northStarChart.el" class="chart"></div>
      <p v-if="seriesStartNote" class="series-card__note">{{ seriesStartNote }}</p>
    </el-card>

    <el-row :gutter="16">
      <el-col v-for="card in cards" :key="card.label" :xs="12" :sm="8" :md="4">
        <el-card class="stat-card" shadow="hover">
          <div class="stat-value">{{ card.value }}</div>
          <div class="stat-label">{{ card.label }}</div>
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="16" class="charts-row">
      <el-col :md="12">
        <el-card shadow="never">
          <template #header>回收点库存排名</template>
          <div :ref="rankChart.el" class="chart"></div>
        </el-card>
      </el-col>
      <el-col :md="12">
        <el-card shadow="never">
          <template #header>运营概览</template>
          <div :ref="barChart.el" class="chart"></div>
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" class="recent-card">
      <template #header>近期订单</template>
      <el-table :data="recentOrders">
        <el-table-column prop="id" label="订单号" width="120" />
        <el-table-column prop="user_id" label="用户" />
        <el-table-column label="状态">
          <template #default="{ row }">
            <el-tag :type="statusTagType(row.status)" size="small">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="创建时间" min-width="160">
          <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
        </el-table-column>
        <template #empty>
          <TableEmpty :error="error" :loading="loading" empty-text="暂无数据" :retrying="loading" @retry="reload" />
        </template>
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { storeToRefs } from 'pinia'
import { useDashboardStore } from '@/store/dashboard'
import { useECharts } from '@/composables/useECharts'
import { fmtDateTime, fmtKg } from '@/utils/format'
import { buildStatCards } from '@/utils/dashboardCards'
import { recyclingStatusLabel, recyclingStatusTag } from '@/utils/orderStatus'
import { buildSeriesStartNote, splitSeriesAtStart } from '@/utils/seriesStartNote'
import TableEmpty from '@/components/TableEmpty.vue'

// 状态文案走 utils/orderStatus 的单一口径：此前这里自带一张 { PENDING, COMPLETED } 表，
// 与后端 recycling_orders 的真实枚举（VERIFIED/EXPIRED/REJECTED）完全不相交，
// 于是「近期订单」每行都直接把 VERIFIED 印在 tag 里。
const statusLabel = recyclingStatusLabel
const statusTagType = recyclingStatusTag

const store = useDashboardStore()
const { summary, loading, error } = storeToRefs(store)

// 失败时给一个人能点的出口，而不是让人刷新整页
function reload() {
  store.load()
}

const cards = computed(() => buildStatCards(summary.value, !!error.value))

const recentOrders = computed(() => summary.value.recent_orders || [])
const monthSeries = computed(() => summary.value.month_series || [])

// 序列固定 12 个桶，平台没跑起来的那几个月也是 0。后端给了「最早一条已核验记录的月份」，
// 这里据此区分「尚未开始」与「真的零回收」——两者在折线上长得一模一样，
// 不写清楚，运营会把还没上线的月份当成断档去追责。
// 判定本身在 utils/seriesStartNote.js 里（纯函数，边界有单测）。
const seriesStartNote = computed(() =>
  buildSeriesStartNote(summary.value.series_started_month, monthSeries.value)
)

// 图上也要分段：注解在图表下方，而眼睛在线上。前段（尚未开始）画灰色虚线 + 空心点，
// 正式段画品牌色实线。两段断开而不是连起来，避免把「还没跑」看成「从 0 爬升」。
const northStarSplit = computed(() =>
  splitSeriesAtStart(summary.value.series_started_month, monthSeries.value)
)
const hasSplit = computed(() => northStarSplit.value.cut > 0)

// 北极星折线：x 轴只显示「月」两位数，减少视觉噪声；y 轴单位 kg 写在 name 上。
const northStarChart = useECharts(() => ({
  animation: false,
  grid: { left: 44, right: 16, top: 32, bottom: 28 },
  tooltip: { trigger: 'axis', valueFormatter: (v) => `${fmtKg(v)} kg` },
  legend: hasSplit.value
    ? { top: 0, right: 0, itemWidth: 14, itemHeight: 8, textStyle: { color: '#5b6b60', fontSize: 11 } }
    : undefined,
  xAxis: {
    type: 'category',
    data: monthSeries.value.map((p) => p.month),
    axisLabel: { formatter: (v) => String(v).slice(5) },
  },
  yAxis: { type: 'value', name: 'kg' },
  series: hasSplit.value
    ? [
        {
          name: '尚未开始',
          type: 'line',
          smooth: false,
          connectNulls: false,
          symbol: 'emptyCircle',
          symbolSize: 5,
          data: northStarSplit.value.before,
          lineStyle: { color: '#b6c2b9', width: 1.5, type: 'dashed' },
          itemStyle: { color: '#b6c2b9', borderWidth: 1 },
        },
        {
          name: '已核验回收量',
          type: 'line',
          smooth: true,
          connectNulls: false,
          symbolSize: 6,
          data: northStarSplit.value.live,
          lineStyle: { color: '#1f4d33', width: 2 },
          itemStyle: { color: '#1f4d33' },
          areaStyle: { color: 'rgba(31, 77, 51, 0.10)' },
        },
      ]
    : [
        {
          type: 'line',
          smooth: true,
          symbolSize: 6,
          data: monthSeries.value.map((p) => p.kg),
          lineStyle: { color: '#1f4d33', width: 2 },
          itemStyle: { color: '#1f4d33' },
          areaStyle: { color: 'rgba(31, 77, 51, 0.10)' },
        },
      ],
}))

// 库存排名用横向条形：点位名是中文长串（「兰工坪校区东门回收点」），
// 竖着画时 4 个名字在 570px 里必然糊成一团，而且 0 kg 那个点位的柱子根本看不见——
// 运营会以为「这个点不存在」。横向排布能把名字完整放在左侧，0 值至少还留一行名字。
// inverse 让第一名在顶部：排名从上往下读，不跟着 echarts 的「类目从下往上」倒过来。
const rankChart = useECharts(() => ({
  animation: false,
  // 库存是公斤数，悬停时也得走 fmtKg：后端 decimal→float 会带出 12.300000000000001 这种尾巴
  tooltip: { trigger: 'axis', valueFormatter: (v) => `${fmtKg(v)} kg` },
  grid: { left: 8, right: 56, top: 8, bottom: 24, containLabel: true },
  xAxis: { type: 'value', name: 'kg', nameGap: 12, axisLabel: { formatter: (v) => fmtKg(v) } },
  yAxis: {
    type: 'category',
    inverse: true,
    data: summary.value.recovery_points.map((p) => p.name),
    axisLabel: { width: 148, overflow: 'truncate' },
  },
  series: [
    {
      type: 'bar',
      barMaxWidth: 18,
      data: summary.value.recovery_points.map((p) => p.stock_kg),
      itemStyle: { color: '#1f4d33', borderRadius: [0, 3, 3, 0] },
      // 数值直接写在条尾：横向条形图不写数值，读者还得回头对坐标轴
      label: { show: true, position: 'right', formatter: (p) => fmtKg(p.value), color: '#5b6b60', fontSize: 11 },
    },
  ],
}))

const barChart = useECharts(() => ({
  animation: false,
  tooltip: { trigger: 'axis' },
  xAxis: { type: 'category', data: ['用户', '商品', '回收点', '订单', '待处理'] },
  yAxis: { type: 'value' },
  series: [
    {
      type: 'bar',
      data: [
        summary.value.user_total,
        summary.value.item_total,
        summary.value.recovery_total,
        summary.value.order_total,
        summary.value.pending_orders,
      ],
      itemStyle: { color: '#1f4d33' },
    },
  ],
}))

onMounted(() => {
  store.load()
})
</script>

<style scoped>
.dashboard {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.dash-error {
  display: flex;
  align-items: center;
  gap: 12px;
}
.dash-error__hint {
  font-size: 13px;
}
.north-star {
  border-left: 4px solid var(--su-primary);
}
.north-star__label {
  color: var(--su-text-3);
  font-size: 13px;
}
.north-star__value {
  display: flex;
  align-items: baseline;
  gap: 6px;
  margin-top: 6px;
}
.north-star__num {
  font-size: 40px;
  font-weight: 700;
  line-height: 1.1;
  color: var(--su-primary);
  font-variant-numeric: tabular-nums;
}
.north-star__unit {
  font-size: 14px;
  color: var(--su-text-3);
}
.north-star__meta {
  margin-top: 6px;
  color: var(--su-text-3);
  font-size: 13px;
}
.north-star__dot {
  margin: 0 6px;
}
.series-card__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}
.series-card__hint {
  color: var(--su-text-3);
  font-size: 12px;
}
.series-card .chart {
  height: 220px;
}
/* 起点注解：必须能和图例、坐标轴标签区分开，否则会被当成又一个图例项 */
.series-card__note {
  margin: 8px 0 0;
  color: var(--su-text-3);
  font-size: 12px;
  line-height: 1.6;
}
.stat-card {
  text-align: center;
}
.stat-value {
  font-size: 28px;
  font-weight: 700;
  color: var(--su-primary);
}
.stat-label {
  margin-top: 4px;
  color: var(--su-text-3);
  font-size: 13px;
}
.charts-row {
  margin-top: 4px;
}
.chart {
  height: 280px;
}
.recent-card {
  margin-top: 4px;
}
</style>
