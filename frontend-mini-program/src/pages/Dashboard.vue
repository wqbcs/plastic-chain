<template>
  <view class="dashboard-page">
    <van-nav-bar :title="t('dashboard.title')" :border="false" fixed />

    <!-- 错误边界：WS 失败不白屏，提供重试入口（复用 P4 ErrorBoundary） -->
    <ErrorBoundary :error="error" @retry="onRetry">
      <!-- 骨架屏：连接中占位，降低感知等待（复用 P4 SkeletonLoader） -->
      <SkeletonLoader :loading="loading && !latest" :row="6" :title="true">
        <view class="dashboard-body">
          <!-- 连接状态条 -->
          <view class="ws-state" :class="stateClass">
            <van-icon :name="stateIcon" />
            <text class="ws-state-text">{{ stateText }}</text>
          </view>

          <!-- 实时折线：回收量 / 碳减排 -->
          <view class="chart-card">
            <view class="card-title">{{ t('dashboard.month_trend') }}</view>
            <canvas ref="chartCanvas" type="2d" id="dashboard-chart" class="chart-canvas"></canvas>
            <view v-if="seriesNote" class="chart-note">{{ seriesNote }}</view>
            <view v-if="trendEmpty" class="chart-note">{{ t('dashboard.trend_empty') }}</view>
          </view>

          <!-- 核心指标卡 -->
          <view class="card-title">{{ t('dashboard.core_metrics') }}</view>
          <van-grid :column-num="3" :border="false" class="stat-grid">
            <van-grid-item v-for="s in stats" :key="s.label">
              <view class="stat-cell">
                <van-icon :name="s.icon" class="stat-icon" />
                <view class="stat-value">
                  {{ s.value }}<text class="stat-unit">{{ s.unit }}</text>
                </view>
                <view class="stat-label">{{ s.label }}</view>
              </view>
            </van-grid-item>
          </van-grid>
          <!-- 演示数据在生产环境不存在，所以这行在生产不会出现（值为 0 时隐藏）。
               写出来是因为 dev 库里确实混着造数单：数字变小得有地方解释。 -->
          <view v-if="excludedNote" class="chart-note excluded-note">{{ excludedNote }}</view>

          <!-- 回收点库存排行 -->
          <view class="card-title">{{ t('dashboard.recovery_ranking') }}</view>
          <view class="rank-list">
            <view v-for="(p, idx) in ranking" :key="p.id" class="rank-row">
              <text class="rank-no">{{ idx + 1 }}</text>
              <view class="rank-main">
                <view class="rank-head">
                  <text class="rank-name">{{ p.name }}</text>
                  <text class="rank-val">{{ fmtTrim(p.stock_kg, 2) }} kg</text>
                </view>
                <view class="rank-bar">
                  <view class="rank-bar-fill" :style="{ width: barWidth(p.stock_kg) }"></view>
                </view>
              </view>
            </view>
            <van-empty v-if="!ranking.length" :description="t('dashboard.no_data')" />
          </view>
        </view>
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
/**
 * Dashboard.vue - 塑链实时运营看板（P5 前端）
 * 消费 GET /ws/dashboard 的 DashboardSnapshot 流：
 *   - ECharts（canvas type=2d）月度回收走势柱状图（近 12 个月北极星）
 *   - 6 张核心指标卡 + 回收点库存排行
 * 为什么图不是「实时折线」：累计回收量是单调累计值，3 秒一刷的折线天然近乎水平，
 * 一个屏幕内只有几个点，读者既看不出趋势也读不出增速 —— 那是把最贵的版面拿来画直线。
 * 现在图上的东西是后端 snapshot 里的 month_series（最近 12 个自然月的已核验重量），
 * 它才回答运营真正关心的问题：这个月比上个月是变好还是变差。
 * 性能约束（docs/OPEN_SOURCE_RESEARCH.md §4）：
 *   - animation:false、只渲染 12 根柱（不再维护 60 点环形缓冲）
 *   - 指数退避重连 + 心跳（见 src/utils/ws.js）
 * 复用 P4 基础设施：ErrorBoundary / SkeletonLoader / useResource / cache / captureError
 */
import { ref, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
// ECharts 不在这里静态引入（见 initChart 注释）：它只在「小程序 canvas 画图」时才需要。
import DashboardSocket, { RealtimeSocket } from '@/utils/ws'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useResource } from '@/composables/useResource'
import { buildWsUrl } from '@/utils/wsBase'
import { getCache, setCache } from '@/utils/cache'
import { fmtKg, fmtInt, fmtTrim } from '@/utils/number'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  /** 外部注入的快照（测试 / 嵌入式复用）；为空则由 WS 流驱动 */
  snapshot: { type: Object, default: null },
  /** 覆盖 WS 地址（测试用） */
  url: { type: String, default: '' },
  /** 是否自动连接 WS（测试可关闭） */
  autoConnect: { type: Boolean, default: true }
})

// 浏览器 H5 与微信小程序分别走原生 WebSocket / wx.connectSocket；
// 基址统一由 utils/wsBase 推导（默认同源，不再硬编码 localhost:8080 —— 见该文件头）。
const WS_URL =
  props.url ||
  (import.meta.env.VITE_WS_DASHBOARD_URL || buildWsUrl('/ws/dashboard'))
// 有 wx 全局（小程序）走 DashboardSocket；否则浏览器原生 RealtimeSocket。
const useNativeSocket = typeof wx === 'undefined' && typeof WebSocket !== 'undefined'

// 冷启动：先渲染缓存，再后台刷新（异常降级，不白屏）
const latest = ref(getCache('dashboard.latest', null))
const wsState = ref('connecting')
let socket = null
let chart = null
// H5 下图表画在这个 canvas 上：用模板 ref 拿元素，而不是 document.getElementById。
// 后者在真浏览器里「能用」，但把组件挂到未 attach 的容器里（单测、SSR 后的隐藏面板）就查不到，
// 且页面里万一出现第二个同 id 元素会静默画错对象。
const chartCanvas = ref(null)
// H5 下挂到 window 的 resize 回调：卸载时必须摘掉，否则路由来回切会越挂越多
let h5ResizeHandler = null
let firstResolved = false

// 数据资源组合式：loading（骨架屏）/ error（错误边界）/ retry（重连）
// openStream 为函数声明（已提升），此处可直接引用
const resource = useResource('dashboard.stream', openStream, {
  initialValue: getCache('dashboard.latest', null),
  ttl: 10 * 60 * 1000
})

const { loading, error, retry: resourceRetry } = resource

/**
 * 月度图的注解：窗口里存在「平台开始运营之前」的月份时，说明那些空柱不是零回收。
 *
 * 后端 snapshot 专门下发了 series_started_month（有记录以来的第一个已核验月份），
 * 就是给这件事用的；前端此前一直没读。没有它，1-6 月那六根零柱会被读成「那半年没干活」。
 */
const seriesNote = computed(() => {
  const started = latest.value?.series_started_month
  const months = latest.value?.month_series
  if (!started || !Array.isArray(months) || !months.length) return ''
  // 窗口第一个月就已经是开始月：那说明整张图都在运营期内，无需解释
  if (String(months[0].month) >= String(started)) return ''
  return t('dashboard.series_hint', {
    year: String(started).slice(0, 4),
    month: String(Number(String(started).slice(5, 7)))
  })
})

/** 月度走势序列为空（无快照或未下发 month_series）时给一句空态，不再留一块空白图 */
const trendEmpty = computed(() => {
  const months = latest.value?.month_series
  return !Array.isArray(months) || !months.length
})

/** 未计入的演示数据。与后台同一口径：北极星只算真实订单。 */
const excludedNote = computed(() => {
  const n = Number(latest.value?.excluded_demo_orders || 0)
  if (!n) return ''
  return t('dashboard.excluded_demo', { count: fmtInt(n) })
})

/** 核心指标卡（顺序固定，渲染时取 latest 字段） */
const stats = computed(() => [
  // 重量两位小数、计数取整：同一张卡上两套口径混用，读到的精度取决于后端碰巧返回几位
  { label: t('dashboard.total_recycled'), value: fmtKg(latest.value?.total_recycled_kg), unit: 'kg', icon: 'replay' },
  { label: t('dashboard.total_carbon'), value: fmtKg(latest.value?.total_carbon_kg), unit: 'kg', icon: 'fire-o' },
  { label: t('dashboard.active_points'), value: fmtInt(latest.value?.active_points), unit: t('dashboard.unit_point'), icon: 'location-o' },
  { label: t('dashboard.today_orders'), value: fmtInt(latest.value?.today_orders), unit: t('dashboard.unit_order'), icon: 'orders-o' },
  { label: t('dashboard.total_users'), value: fmtInt(latest.value?.total_users), unit: t('dashboard.unit_user'), icon: 'user-o' },
  { label: t('dashboard.points_circulated'), value: fmtInt(latest.value?.points_circulated), unit: t('dashboard.unit_credit'), icon: 'gold-coin-o' }
])

/** 回收点按库存降序 */
const ranking = computed(() => {
  const list = (latest.value && latest.value.recovery_points) || []
  return list.slice().sort((a, b) => (Number(b.stock_kg) || 0) - (Number(a.stock_kg) || 0))
})

function barWidth(stock) {
  const nums = ranking.value.map((r) => Number(r.stock_kg) || 0)
  const max = nums.length ? Math.max(...nums) : 0
  const v = Number(stock) || 0
  if (!max || v <= 0) return '0%'
  // 4% 是「非零就看得见」的下限：0.1kg 也画一条线会误导成「这里有库存」，
  // 但 1kg 对 500kg 的比例只有 0.2%，不给下限就彻底看不见。
  return `${Math.max(4, Math.round((v / max) * 100))}%`
}

/** x 轴标签：12 个月里只取月份数字，年份交给 tooltip，省横向宽度 */
function monthTick(month) {
  const mm = String(month || '').slice(5, 7)
  return mm ? `${Number(mm)}月` : ''
}

/**
 * ECharts 配置：月度回收走势（单系列柱状，当月高亮）。
 *
 * 三处刻意的选择：
 *   1) 不设 legend —— 只有一根柱子，图例只是把标题复述一遍，还占掉 30px 高度；
 *   2) 当月柱用主色、其余月用淡色，读者第一眼就落在「现在」；
 *   3) 关动画 + 不显示 symbol：这块图在投屏上会被反复重绘，动画反而干扰读数。
 */
function buildOption() {
  const series = Array.isArray(latest.value?.month_series) ? latest.value.month_series : []
  const months = series.map((p) => p.month)
  const ticks = months.map((m) => monthTick(m))
  const currentMonth = latest.value?.month_label || (months.length ? months[months.length - 1] : '')
  const unit = t('dashboard.unit_kg')
  const bars = series.map((p) => ({
    value: Number(p.kg) || 0,
    // 当月单独着色：itemStyle 按数据项覆盖，避免再拆一个 series（两个 series 会各自参与堆叠/图例计算）
    itemStyle: p.month === currentMonth ? { color: '#2f7d5d' } : { color: 'rgba(47,125,93,0.45)' }
  }))
  return {
    animation: false,
    grid: { left: 40, right: 12, top: 20, bottom: 22 },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      // tooltip 里给完整月份 + 单位：x 轴为了省宽度丢了年份，这里补回来
      formatter: (items) => {
        const it = Array.isArray(items) ? items[0] : items
        if (!it) return ''
        const m = months[it.dataIndex] || ''
        return `${m}<br/>${fmtKg(it.value)} ${unit}`
      }
    },
    xAxis: {
      type: 'category',
      data: ticks,
      axisLabel: { fontSize: 10, interval: 0 },
      axisTick: { show: false }
    },
    yAxis: {
      type: 'value',
      axisLabel: { fontSize: 10 },
      splitLine: { lineStyle: { type: 'dashed', opacity: 0.5 } }
    },
    series: [
      {
        name: `${t('dashboard.month_series')}(${unit})`,
        type: 'bar',
        barMaxWidth: 14,
        data: bars
      }
    ]
  }
}
function updateChart() {
  if (!chart) {
    // 骨架屏期间 canvas 根本不在 DOM 里（onMounted 时取不到），首帧数据到达后才有 ——
    // 所以每张快照都补一次「还没有图就先建图」。没有这行，慢网/首次访问时大屏永远是白框。
    // 走 nextTick：此刻刚给 latest 赋值，DOM 还没把 canvas 渲染出来。
    nextTick(() => {
      if (!chart) initChart()
    })
    return
  }
  try {
    chart.setOption(buildOption())
  } catch (e) {
    /* 图表渲染异常不影响数据流 */
  }
}

/**
 * 两条运行时的图表初始化：小程序 canvas node / 浏览器 DOM canvas。
 *
 * ECharts 走运行时动态 import 而不是顶部静态 import：按需版仍有 600KB+
 * （gzip ~210KB），不该让每个页面（含地图页）都背。
 *
 * 历史教训：这里曾经第一行就是 `if (!wx.createSelectorQuery) return`，于是
 * **浏览器里「实时大屏」只有一块 220px 高的空白画布** —— 没图、也没解释。
 * 而大屏最常见的打开方式恰恰是浏览器投屏。空白画布比画错的图更糟：
 * 画错至少看得出来是错的。现在两条运行时共用同一份 buildOption 与同一个
 * canvas 元素，只是取尺寸的通道不同（wx node / DOM element）。
 */
let chartIniting = null
async function initChart() {
  // 幂等 + 并发去重：onMounted 与 chartCanvas 的 watch 会在同一轮各触发一次，
  // 而函数体里有一个 await(import echarts)。只判 `if (chart) return` 挡不住并发 ——
  // 两个调用都在 await 前通过检查，最后在同一个 canvas 上 init 两次，
  // 控制台报「There is a chart instance already initialized on the dom」，
  // 而且 chart 变量只剩后一个实例，resize/dispose 都作用不到前一个（真泄漏）。
  if (chart) return
  if (chartIniting) return chartIniting
  const isMiniProgram = typeof wx !== 'undefined' && typeof wx.createSelectorQuery === 'function'
  const isBrowser = !isMiniProgram && typeof document !== 'undefined'
  if (!isMiniProgram && !isBrowser) return // 测试环境：wx 与 DOM canvas 都不在
  // 先把 wx 抓成本地引用：下面有一个 await，等回到这里时全局 wx 可能已经不在了
  // （小程序销毁、单测 afterEach 删全局），届时裸写 wx.xxx 会抛 ReferenceError。
  const wxApi = isMiniProgram ? wx : null

  let echarts
  try {
    // 按需版：只装折线图 + grid/tooltip/legend（见 utils/echartsCore 的清单纪律），
    // 整包是 1.13MB / gzip 381KB —— 小程序主包红线 2MB，这一项就吃掉一半。
    echarts = (await import('@/utils/echartsCore')).default
  } catch (e) {
    captureError(e, { page: 'Dashboard', phase: 'loadEcharts' })
    return
  }

  if (wxApi) {
    try {
      wxApi.createSelectorQuery()
        .select('#dashboard-chart')
        .fields({ node: true, size: true })
        .exec((res) => {
          if (!res || !res[0] || !res[0].node) return
          const canvas = res[0].node
          const dpr = (wxApi.getWindowInfo && wxApi.getWindowInfo().pixelRatio) || 2
          canvas.width = res[0].width * dpr
          canvas.height = res[0].height * dpr
          chart = echarts.init(canvas, null, {
            width: res[0].width,
            height: res[0].height,
            devicePixelRatio: dpr
          })
          chart.setOption(buildOption())
        })
    } catch (e) {
      captureError(e, { page: 'Dashboard', phase: 'initChart' })
    }
    return
  }

  // ---- H5：真浏览器 canvas ----
  try {
    // 优先模板 ref；getElementById 只作兜底（兼容 ref 尚未赋值的边缘时机）
    const canvas = chartCanvas.value || document.getElementById('dashboard-chart')
    if (!canvas || typeof canvas.getContext !== 'function') return
    // 尺寸取 CSS 盒子（.chart-canvas 是 width:100% / height:220px），
    // 再用 devicePixelRatio 放大 backing store —— 否则高 DPI 屏上线条是糊的。
    const w = canvas.clientWidth || 320
    const h = canvas.clientHeight || 220
    const dpr = (typeof window !== 'undefined' && window.devicePixelRatio) || 1
    canvas.width = Math.round(w * dpr)
    canvas.height = Math.round(h * dpr)
    chart = echarts.init(canvas, null, { width: w, height: h, devicePixelRatio: dpr })
    chart.setOption(buildOption())
    if (typeof window !== 'undefined') {
      h5ResizeHandler = () => {
        if (chart) chart.resize()
      }
      window.addEventListener('resize', h5ResizeHandler)
    }
  } catch (e) {
    captureError(e, { page: 'Dashboard', phase: 'initChartH5' })
  }
}

/** 应用单个快照：更新 latest + 环形缓冲（上限 60）+ 缓存 + 图表 */
function applySnapshot(snap) {
  if (!snap) return
  latest.value = snap
  setCache('dashboard.latest', snap)
  wsState.value = 'open'
  updateChart()
}

/** 资源 fetcher：建立 WS 流，首个快照到达即 resolve（驱动骨架屏关闭） */
function openStream() {
  return new Promise((resolve, reject) => {
    try {
      socket = useNativeSocket
        ? new RealtimeSocket({ url: WS_URL })
        : new DashboardSocket({ url: WS_URL })
    } catch (e) {
      reject(e)
      return
    }
    socket
      .onMessage((snap) => {
        applySnapshot(snap)
        if (!firstResolved) {
          firstResolved = true
          resolve(snap)
        }
      })
      .onError((err) => {
        wsState.value = 'error'
        captureError(err, { page: 'Dashboard', phase: 'ws' })
        if (!firstResolved) {
          firstResolved = true
          reject(err)
        }
      })
      .onClose(() => {
        if (!firstResolved) wsState.value = 'closed'
      })
      .onOpen(() => {
        wsState.value = 'open'
      })
    socket.connect()
  })
}

function start() {
  firstResolved = false
  resource.load()
}

function onRetry() {
  if (socket) socket.close()
  resourceRetry()
}

// 外部注入快照（测试 / 嵌入式）即时渲染
watch(
  () => props.snapshot,
  (s) => {
    if (s) applySnapshot(s)
  },
  { immediate: true }
)

// canvas 一出现就建图：骨架屏退场与首帧数据常常是同一轮渲染，等下一张快照才建图
// 就意味着中间有几秒是一块白框（真机上表现为「大屏没有图」）。
watch(chartCanvas, (el) => {
  if (el && !chart && !chartIniting) chartIniting = initChart().finally(() => {
    chartIniting = null
  })
})

onMounted(() => {
  chartIniting = initChart().finally(() => {
    chartIniting = null
  })
  if (props.autoConnect) start()
})

onUnmounted(() => {
  if (socket) socket.close()
  if (typeof window !== 'undefined' && h5ResizeHandler) {
    window.removeEventListener('resize', h5ResizeHandler)
    h5ResizeHandler = null
  }
  // canvas 实例要显式 dispose：ECharts 会挂 rAF 与事件监听，只置空引用不释放，
  // 离开大屏页后它仍在后台跑。
  if (chart) {
    try {
      chart.dispose()
    } catch (e) {
      /* 已释放则忽略 */
    }
    chart = null
  }
})

// 连接状态展示
const stateIcon = computed(() => {
  if (error.value) return 'warning-o'
  if (wsState.value === 'open') return 'success'
  if (loading.value && !latest.value) return 'replay'
  return 'clock-o'
})
const stateText = computed(() => {
  if (error.value) return t('dashboard.connection_failed')
  // 收过帧就是已连接：这里以前返回的是 connecting（「实时连接中」），
  // 于是页面明明在刷新数字，状态条却一直说正在连接 —— 自己拆自己的台。
  if (wsState.value === 'open') return t('dashboard.connected')
  if (loading.value && !latest.value) return t('dashboard.connecting_text')
  return t('dashboard.reconnecting')
})
const stateClass = computed(() =>
  error.value ? 'is-error' : wsState.value === 'open' ? 'is-ok' : 'is-pending'
)
</script>

<style scoped>
.dashboard-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding-top: 48px;
  padding-bottom: 24px;
}
.dashboard-body {
  padding: 12px;
}
.card-title {
  font-size: 15px;
  font-weight: bold;
  color: var(--su-text-1);
  margin: 16px 4px 10px;
  padding-left: 10px;
  border-left: 4px solid var(--su-primary);
}
.ws-state {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  padding: 6px 10px;
  border-radius: 8px;
  margin-bottom: 4px;
}
.ws-state.is-ok {
  color: var(--su-primary);
  background: var(--su-primary-tint);
}
.ws-state.is-pending {
  color: var(--su-accent);
  background: rgba(224, 163, 60, 0.12);
}
.ws-state.is-error {
  color: var(--su-danger);
  background: rgba(198, 40, 40, 0.10);
}
.chart-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 10px;
  box-shadow: var(--su-shadow);
}
.excluded-note {
  margin-top: 2px;
}
.chart-note {
  margin-top: 6px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--su-text-3);
}
.chart-canvas {
  width: 100%;
  height: 220px;
  display: block;
}
.stat-grid {
  background: transparent;
}
.stat-cell {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 12px 4px;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  margin: 4px;
  box-shadow: var(--su-shadow);
}
.stat-icon {
  font-size: 20px;
  color: var(--su-primary);
  margin-bottom: 6px;
}
.stat-value {
  font-size: 16px;
  font-weight: 700;
  color: var(--su-text-1);
}
.stat-unit {
  font-size: 10px;
  font-weight: 400;
  color: var(--su-text-3);
  margin-left: 2px;
}
.stat-label {
  font-size: 11px;
  color: var(--su-text-2);
  margin-top: 2px;
}
.rank-list {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 8px 12px;
  box-shadow: var(--su-shadow);
}
.rank-row {
  display: flex;
  align-items: center;
  padding: 10px 0;
  border-bottom: 1px solid var(--su-line);
}
.rank-row:last-child {
  border-bottom: none;
}
.rank-no {
  width: 22px;
  text-align: center;
  font-weight: 700;
  color: var(--su-text-3);
}
.rank-main {
  flex: 1;
  margin-left: 8px;
}
.rank-head {
  display: flex;
  justify-content: space-between;
  font-size: 13px;
  margin-bottom: 6px;
}
.rank-name {
  color: var(--su-text-1);
  font-weight: 500;
}
.rank-val {
  color: var(--su-primary);
}
.rank-bar {
  height: 6px;
  background: var(--su-line);
  border-radius: 3px;
  overflow: hidden;
}
.rank-bar-fill {
  height: 100%;
  background: linear-gradient(90deg, var(--su-primary-deep), var(--su-primary));
  border-radius: 3px;
  transition: width 0.3s ease;
}
</style>
