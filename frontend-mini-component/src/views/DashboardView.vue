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

    <!-- 第一块必须是「今天有什么要处理」，而且必须能点进去。
         这一屏所有别的数字都不是行动项：用户数、商品数、库存量，
         运营看完只会点头。只有这一条能让人起身去做事，所以它排第一，
         并且是整个屏上唯一的实心强调块。 -->
    <el-card
      shadow="never"
      class="todo-bar"
      :class="{ 'is-clear': !pendingCount }"
      @click="goPendingOrders"
    >
      <div class="todo-bar__main">
        <div class="todo-bar__num">{{ error ? '—' : pendingCount }}</div>
        <div class="todo-bar__text">
          <div class="todo-bar__title">待核验回收单</div>
          <div class="todo-bar__meta">
            今日提交 {{ error ? '—' : fmtInt(summary.today_orders) }} 单
            <span class="todo-bar__dot">·</span>
            {{ pendingCount ? '处理完才算这单结束' : '现在没有压着的单' }}
          </div>
        </div>
      </div>
      <div class="todo-bar__go">
        {{ pendingCount ? '去核验' : '查看核验审核' }}
        <span class="todo-bar__arrow">›</span>
      </div>
    </el-card>

    <!-- 异常面：库存积压和「有多少料没进碳账本」是同一件事的两面，
         并排放在行动条下面，运营扫一眼就知道哪里不对劲。 -->
    <el-row :gutter="16" class="charts-row">
      <el-col :md="12">
        <el-card shadow="never">
          <template #header>回收点库存排名</template>
          <div :ref="rankChart.el" class="chart"></div>
        </el-card>
      </el-col>
      <el-col :md="12">
        <el-card shadow="never" class="funnel-card">
          <template #header>
            <div class="series-card__head">
              <span>核验漏斗</span>
              <span class="series-card__hint">只有「已通过」计入碳账本</span>
            </div>
          </template>

          <!-- 没取到就明说，不画四个 0：四个 0 的漏斗看起来像「平台刚上线」 -->
          <div v-if="!funnel" class="funnel-empty">
            <span>订单状态分布没有取到</span>
            <el-button size="small" :loading="loading" @click="reload">重试</el-button>
          </div>

          <div v-else-if="funnel.total === 0" class="funnel-empty">
            <span>库里还没有回收订单</span>
          </div>

          <div v-else class="funnel">
            <div class="funnel__top">
              <div class="funnel__rate">
                <span class="funnel__rate-num">{{ funnel.passRate }}%</span>
                <span class="funnel__rate-label">核验通过率</span>
              </div>
              <div class="funnel__meta">
                <div>提交 {{ funnel.total }} 单，入账 {{ totalCredited }} 单</div>
                <!-- 把「漏掉的量」说成一句人话：运营看的是「还有多少塑料没变成碳」 -->
                <div v-if="funnel.leaked > 0" class="funnel__meta-warn">
                  {{ funnel.leaked }} 单未入账（待核验 / 超时 / 驳回）
                </div>
                <div v-if="sourceNote" class="funnel__meta-note">{{ sourceNote }}</div>
              </div>
            </div>

            <div
              v-for="row in funnel.rows"
              :key="row.status"
              class="funnel__row"
            >
              <span class="funnel__label" :class="{ 'is-warn': !row.credited }">{{ row.label }}</span>
              <span class="funnel__track">
                <span
                  class="funnel__bar"
                  :class="{ 'is-warn': !row.credited }"
                  :style="{ width: barWidth(row) }"
                ></span>
              </span>
              <span class="funnel__count">{{ row.count }}</span>
              <span class="funnel__pct">{{ row.pct }}%</span>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 趋势：北极星数字并进卡头，不再单占一条横幅——同一个数字在一屏里占了两块地，
         信息量却没有增加。空月由后端补 0，但「平台还没开始」那段不再画进图里：
         用一条灰虚线表达「数据不存在」，读者看到的仍然是「一条线」，不如直接从起点画。 -->
    <el-card shadow="never" class="series-card">
      <template #header>
        <div class="series-card__head">
          <div class="series-card__title">
            <span>月度循环重量</span>
            <span class="series-card__hint">{{ seriesLead }} · 仅统计已核验订单</span>
          </div>
          <div class="series-card__north">
            <span class="series-card__num">{{ error ? '—' : fmtKg(summary.month_recycled_kg) }}</span>
            <span class="series-card__unit">kg 本月</span>
          </div>
        </div>
      </template>
      <div :ref="northStarChart.el" class="chart"></div>
      <p v-if="seriesStartNote" class="series-card__note">{{ seriesStartNote }}</p>
      <p v-if="excludedNote" class="series-card__note is-quiet">{{ excludedNote }}</p>
    </el-card>

    <!-- 规模：一行紧凑数字。八张同等大小的卡片会让人以为它们同等重要，
         而它们回答的是同一类问题「盘子有多大」，够用就行。 -->
    <el-card shadow="never" class="kpi-strip">
      <div class="kpi-strip__row">
        <div v-for="card in cards" :key="card.label" class="kpi">
          <div class="kpi__value">{{ card.value }}</div>
          <div class="kpi__label">{{ card.label }}</div>
        </div>
      </div>
    </el-card>

    <el-card shadow="never" class="recent-card">
      <template #header>
        <div class="series-card__head">
          <span>最近 {{ recentOrders.length || 5 }} 单（含未入账）</span>
          <span class="series-card__hint">按提交时间倒序，状态与上方漏斗同一口径</span>
        </div>
      </template>
      <el-table :data="recentOrders">
        <!-- 数字列一律右对齐：1 / 2 / 0.80 混排时左对齐会读成参差不齐，
             右对齐小数点和个位才能对齐成一列 -->
        <el-table-column prop="id" label="订单号" width="110" align="right" />
        <el-table-column prop="user_id" label="用户 ID" width="110" align="right" />
        <el-table-column label="重量(kg)" width="110" align="right">
          <template #default="{ row }">{{ fmtKg(row.weight_kg) }}</template>
        </el-table-column>
        <el-table-column label="状态">
          <template #default="{ row }">
            <el-tag :type="statusTagType(row.status)" size="small">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="提交时间" min-width="160">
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
import { useRouter } from 'vue-router'
import { useDashboardStore } from '@/store/dashboard'
import { useECharts } from '@/composables/useECharts'
import { fmtDateTime, fmtInt, fmtKg } from '@/utils/format'
import { buildStatCards } from '@/utils/dashboardCards'
import { recyclingStatusLabel, recyclingStatusTag } from '@/utils/orderStatus'
import { buildSeriesStartNote, splitSeriesAtStart } from '@/utils/seriesStartNote'
import { buildVerifyFunnel } from '@/utils/verifyFunnel'
import TableEmpty from '@/components/TableEmpty.vue'

// 状态文案走 utils/orderStatus 的单一口径：此前这里自带一张 { PENDING, COMPLETED } 表，
// 与后端 recycling_orders 的真实枚举（VERIFIED/EXPIRED/REJECTED）完全不相交，
// 于是「近期订单」每行都直接把 VERIFIED 印在 tag 里。
const statusLabel = recyclingStatusLabel
const statusTagType = recyclingStatusTag

const store = useDashboardStore()
const { summary, loading, error } = storeToRefs(store)
const router = useRouter()

// 失败时给一个人能点的出口，而不是让人刷新整页
function reload() {
  store.load()
}

/** 待处理单数单独拎出来：它是这屏唯一的行动项，不该和其余七个数一起排队。 */
const pendingCount = computed(() => Number(summary.value?.pending_orders || 0))

/**
 * 行动条点了就去能真正消化这批单的那一屏，并且把状态筛好——不该让人进去自己再找一遍。
 *
 * 这里踩过一次真坑：`pending_orders` 来自 `RecyclingOrderRepository.CountPending()`，
 * 数的是 `recycling_orders.status = PENDING_VERIFY`（回收单），不是 exchange_orders。
 * 第一版把它跳去「兑换订单」筛 PENDING，点进来看到「共 0 笔」——行动条反倒把人
 * 领进一个空列表，比原来那个死数字更糟。核销动作的落点在核验审核屏。
 */
function goPendingOrders() {
  router.push({ path: '/verify-review', query: { status: 'PENDING_VERIFY' } })
}

// pending 与 today 都已经在首屏的行动条里说过了（待处理 8 / 今日提交 12）。
// 网格只承担「盘子有多大」，不与行动项、今日增量混类——同一个数字同屏出现两次，
// 运营就会开始怀疑哪个才是准的。按稳定 key 过滤，不按中文 label。
const cards = computed(() => buildStatCards(summary.value, !!error.value, ['pending', 'today']))

const recentOrders = computed(() => summary.value.recent_orders || [])
const monthSeries = computed(() => summary.value.month_series || [])

// 序列固定 12 个桶，平台没跑起来的那几个月也是 0。后端给了「最早一条已核验记录的月份」，
// 这里据此区分「尚未开始」与「真的零回收」——两者在折线上长得一模一样，
// 不写清楚，运营会把还没上线的月份当成断档去追责。
// 判定本身在 utils/seriesStartNote.js 里（纯函数，边界有单测）。
const seriesStartNote = computed(() =>
  buildSeriesStartNote(summary.value.series_started_month, monthSeries.value)
)

// 起点判定仍走纯函数（边界有单测），只是它的用途从「切两段画」变成「决定从哪个月开画」。
const northStarSplit = computed(() =>
  splitSeriesAtStart(summary.value.series_started_month, monthSeries.value)
)

// 图上不再画「尚未开始」那一段：一条从 0 躺到 11 月的灰虚线仍然是一条线，
// 读者照样会把它读成「回收量是 0」。直接从起点月份开画，起点之前的桶整个丢掉，
// 并把「为什么只有三个月」交给卡头的 seriesLead 一句话交代。
const chartSeries = computed(() => {
  const rows = monthSeries.value
  const cut = northStarSplit.value.cut
  return cut > 0 ? rows.slice(cut) : rows
})

/** 窗口长度写在卡头上：图变短了，得有一句话解释为什么只有这么几个月。 */
const seriesLead = computed(() => {
  const n = chartSeries.value.length
  return n > 0 ? `近 ${n} 个月` : '近 12 个月'
})

// 北极星折线：x 轴只显示「月」两位数，减少视觉噪声；y 轴单位 kg 写在 name 上。
const northStarChart = useECharts(() => ({
  animation: false,
  grid: { left: 44, right: 16, top: 24, bottom: 28 },
  tooltip: { trigger: 'axis', valueFormatter: (v) => `${fmtKg(v)} kg` },
  xAxis: {
    type: 'category',
    data: chartSeries.value.map((p) => p.month),
    axisLabel: { formatter: (v) => String(v).slice(5) },
  },
  yAxis: { type: 'value', name: 'kg', splitNumber: 4 },
  series: [
    {
      type: 'line',
      smooth: true,
      symbolSize: 6,
      data: chartSeries.value.map((p) => p.kg),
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

// 核验漏斗（替代原来那张「运营概览」柱图）。
// 原图把用户数、商品数、订单数画在同一条 y 轴上，除第一根外全贴着零线，
// 信息量为零还占半个卡位；换成「提交 → 入账」的闸门结构后，
// 运营能一眼看到有多少塑料被挡在碳账本之外。
// 漏斗口径 = 仅真实订单。后端 real_order_status_counts 取不到时**不回落**到全量：
// 回落就等于把演示造数又算回业务指标里，那正是这条口径要解决的事。
// 返回 null 时视图会显示「没有取到」并提供重试，而不是画一个看起来很假的通过率。
const funnel = computed(() => buildVerifyFunnel(summary.value?.real_order_status_counts))

// 演示/测试数据构成：有演示单时在漏斗卡里明说，没有就不提（避免无话找话的空行）。
// 这段文案的价值不在于「好看」，而在于评审问「这些数字是真的吗」时，
// 屏幕上已经先回答了：多少是真实的，多少是造出来演示的。
// 北极星未计入的演示数据。文案只报事实、不打感情牌：多少单、多少 kg。
// 演示数据在生产环境不存在，因此这行在生产不会出现（值为 0 时整行隐藏）。
const excludedNote = computed(() => {
  const o = Number(summary.value?.excluded_demo_orders || 0)
  if (!o) return ''
  const kg = Number(summary.value?.excluded_demo_kg || 0)
  return `未计入：${o} 单演示数据${kg ? `（${fmtKg(kg)} kg）` : ''}`
})

const sourceNote = computed(() => {
  const counts = summary.value?.order_source_counts
  if (!counts || typeof counts !== 'object') return ''
  const demo = Number(counts.DEMO || 0) + Number(counts.TEST || 0)
  if (!demo) return ''
  const real = Number(counts.REAL || 0)
  return `口径：真实订单 ${real} 单；另有 ${demo} 单演示/测试数据未计入漏斗`
})

const totalCredited = computed(() => {
  const row = funnel.value?.rows.find((r) => r.credited)
  return row ? row.count : 0
})

// 占比条宽度直接用百分比：分母就是提交总量，所以四条加起来正好铺满。
// 最小值给 2%：一单占不到 2% 时给 0 宽度的条会让人以为那一行坏了。
function barWidth(row) {
  return `${Math.max(row.pct > 0 ? 2 : 0, row.pct)}%`
}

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
/* 行动条：全屏唯一的实心强调块，一眼看见、一点就进 */
.todo-bar {
  cursor: pointer;
  background: var(--su-primary);
  border: none;
  transition: filter 0.15s ease;
}
.todo-bar:hover {
  filter: brightness(1.08);
}
/* 0 单时降级成普通白底：没有事要做，就不该再喊 */
.todo-bar.is-clear {
  cursor: default;
  background: #fff;
  border: 1px solid var(--su-border, #e4e7ed);
}
.todo-bar :deep(.el-card__body) {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  padding: 16px 20px;
}
.todo-bar__main {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.todo-bar__num {
  font-size: 34px;
  font-weight: 700;
  line-height: 1;
  color: #fff;
  font-variant-numeric: tabular-nums;
}
.todo-bar.is-clear .todo-bar__num {
  color: var(--su-primary);
}
.todo-bar__title {
  font-size: 15px;
  font-weight: 600;
  color: #fff;
}
.todo-bar.is-clear .todo-bar__title {
  color: var(--su-text-1);
}
.todo-bar__meta {
  margin-top: 4px;
  font-size: 12.5px;
  color: rgba(255, 255, 255, 0.78);
}
.todo-bar.is-clear .todo-bar__meta {
  color: var(--su-text-3);
}
.todo-bar__dot {
  margin: 0 6px;
}
.todo-bar__go {
  flex: none;
  font-size: 13px;
  color: #fff;
  white-space: nowrap;
}
.todo-bar.is-clear .todo-bar__go {
  color: var(--su-text-2, #4b5563);
}
.todo-bar__arrow {
  margin-left: 2px;
}
.dash-error {
  display: flex;
  align-items: center;
  gap: 12px;
}
.dash-error__hint {
  font-size: 13px;
}
.series-card__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}
.series-card__title {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}
/* 北极星数字并进卡头后，它是这一屏的主数字，但不再占一块独立的空间 */
.series-card__north {
  display: flex;
  align-items: baseline;
  gap: 4px;
  flex: none;
}
.series-card__num {
  font-size: 24px;
  font-weight: 700;
  line-height: 1.1;
  color: var(--su-primary);
  font-variant-numeric: tabular-nums;
}
.series-card__unit {
  font-size: 12px;
  color: var(--su-text-3);
}
/* 口径脚注保留但压低：它们是「数据可信」的支撑，不该和主数字抢注意力 */
.series-card__note.is-quiet {
  margin-top: 2px;
  opacity: 0.85;
}
.kpi-strip :deep(.el-card__body) {
  padding: 14px 8px;
}
.kpi-strip__row {
  display: flex;
  align-items: stretch;
}
.kpi {
  flex: 1 1 0;
  min-width: 0;
  padding: 0 12px;
  text-align: center;
}
/* 分隔靠细线而不是卡片边框：一行数字读起来是一句话，不是八张卡 */
.kpi + .kpi {
  border-left: 1px solid var(--su-border, #e4e7ed);
}
.kpi__value {
  font-size: 20px;
  font-weight: 700;
  line-height: 1.2;
  color: var(--su-primary);
  font-variant-numeric: tabular-nums;
}
.kpi__label {
  margin-top: 3px;
  font-size: 12px;
  color: var(--su-text-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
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
.charts-row {
  margin-top: 4px;
}
.chart {
  height: 280px;
}
/* 漏斗：与左边的排名图等高（.chart 280px），否则并排两张卡会一高一矮显得没对齐 */
.funnel {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 280px;
  justify-content: center;
}
.funnel__top {
  display: flex;
  align-items: center;
  gap: 18px;
  padding-bottom: 10px;
  border-bottom: 1px dashed var(--su-border, #e4e7ed);
}
.funnel__rate {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
}
.funnel__rate-num {
  font-size: 30px;
  font-weight: 700;
  line-height: 1.1;
  color: var(--su-primary);
  font-variant-numeric: tabular-nums;
}
.funnel__rate-label {
  color: var(--su-text-3);
  font-size: 12px;
}
.funnel__meta {
  color: var(--su-text-3);
  font-size: 12px;
  line-height: 1.7;
}
/* 未入账那行用暖色提醒：它是这一屏唯一「需要人去追」的量 */
.funnel__meta-note {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
.funnel__meta-warn {
  color: #b8860b;
}
.funnel__row {
  display: grid;
  /* 第一列按「已关闭（超时）」这条最长标签量出来的固定宽度：
     太窄会把它折成两行，行高被撑开，四行就挤在一块看不清 */
  grid-template-columns: 112px 1fr 40px 52px;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}
.funnel__label {
  color: var(--su-text-2, #4b5563);
  white-space: nowrap;
}
.funnel__label.is-warn {
  color: var(--su-text-3);
}
.funnel__track {
  height: 10px;
  border-radius: 5px;
  background: #eef1ee;
  overflow: hidden;
}
.funnel__bar {
  display: block;
  height: 100%;
  border-radius: 5px;
  background: var(--su-primary);
}
.funnel__bar.is-warn {
  background: #c4cfc6;
}
.funnel__count {
  text-align: right;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.funnel__pct {
  text-align: right;
  color: var(--su-text-3);
  font-variant-numeric: tabular-nums;
}
.funnel-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  min-height: 280px;
  color: var(--su-text-3);
  font-size: 13px;
}
.recent-card {
  margin-top: 4px;
}
</style>
