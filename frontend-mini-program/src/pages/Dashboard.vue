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
            <view class="card-title">{{ t('dashboard.recycled_trend') }}</view>
            <canvas type="2d" id="dashboard-chart" class="chart-canvas"></canvas>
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

          <!-- 回收点库存排行 -->
          <view class="card-title">{{ t('dashboard.recovery_ranking') }}</view>
          <view class="rank-list">
            <view v-for="(p, idx) in ranking" :key="p.id" class="rank-row">
              <text class="rank-no">{{ idx + 1 }}</text>
              <view class="rank-main">
                <view class="rank-head">
                  <text class="rank-name">{{ p.name }}</text>
                  <text class="rank-val">{{ fmt(p.stock_kg) }} kg</text>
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
 *   - ECharts（canvas type=2d）实时折线（回收量 + 碳减排）
 *   - 6 张核心指标卡 + 回收点库存排行
 * 性能约束（docs/OPEN_SOURCE_RESEARCH.md §4）：
 *   - animation:false、series sampling:'lttb'、环形缓冲上限 60（内存水位降级）
 *   - 指数退避重连 + 心跳（见 src/utils/ws.js）
 * 复用 P4 基础设施：ErrorBoundary / SkeletonLoader / useResource / cache / captureError
 */
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
// ECharts 不在这里静态引入（见 initChart 注释）：它只在「小程序 canvas 画图」时才需要。
import DashboardSocket, {
  RealtimeSocket,
  shapeSnapshot,
  appendToRingBuffer,
  buildRingBuffer,
  RING_BUFFER_MAX
} from '@/utils/ws'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useResource } from '@/composables/useResource'
import { getCache, setCache } from '@/utils/cache'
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
// 默认 WS 基址与 Home.vue 通知通道一致（剥离 /api/v1 后缀，dev 直连 8080）。
const WS_BASE = (import.meta.env.VITE_WS_BASE_URL || 'ws://localhost:8080').replace(/\/api\/v1$/, '')
const WS_URL =
  props.url || (import.meta.env.VITE_WS_DASHBOARD_URL || `${WS_BASE}/ws/dashboard`)
// 有 wx 全局（小程序）走 DashboardSocket；否则浏览器原生 RealtimeSocket。
const useNativeSocket = typeof wx === 'undefined' && typeof WebSocket !== 'undefined'

// 冷启动：先渲染缓存，再后台刷新（异常降级，不白屏）
const latest = ref(getCache('dashboard.latest', null))
const ring = ref(buildRingBuffer([], getCache('dashboard.ring', []), RING_BUFFER_MAX))
const wsState = ref('connecting')
let socket = null
let chart = null
let firstResolved = false

// 数据资源组合式：loading（骨架屏）/ error（错误边界）/ retry（重连）
// openStream 为函数声明（已提升），此处可直接引用
const resource = useResource('dashboard.stream', openStream, {
  initialValue: getCache('dashboard.latest', null),
  ttl: 10 * 60 * 1000
})

const { loading, error, retry: resourceRetry } = resource

/** 核心指标卡（顺序固定，渲染时取 latest 字段） */
const stats = computed(() => [
  { label: t('dashboard.total_recycled'), value: fmt(latest.value?.total_recycled_kg), unit: 'kg', icon: 'replay' },
  { label: t('dashboard.total_carbon'), value: fmt(latest.value?.total_carbon_kg), unit: 'kg', icon: 'fire-o' },
  { label: t('dashboard.active_points'), value: fmt(latest.value?.active_points), unit: t('dashboard.unit_point'), icon: 'location-o' },
  { label: t('dashboard.today_orders'), value: fmt(latest.value?.today_orders), unit: t('dashboard.unit_order'), icon: 'orders-o' },
  { label: t('dashboard.total_users'), value: fmt(latest.value?.total_users), unit: t('dashboard.unit_user'), icon: 'user-o' },
  { label: t('dashboard.points_circulated'), value: fmt(latest.value?.points_circulated), unit: t('dashboard.unit_credit'), icon: 'gold-coin-o' }
])

/** 回收点按库存降序 */
const ranking = computed(() => {
  const list = (latest.value && latest.value.recovery_points) || []
  return list.slice().sort((a, b) => (Number(b.stock_kg) || 0) - (Number(a.stock_kg) || 0))
})

function barWidth(stock) {
  const nums = ranking.value.map((r) => Number(r.stock_kg) || 0)
  const max = nums.length ? Math.max(...nums) : 0
  if (!max) return '0%'
  return `${Math.max(4, Math.round((Number(stock) / max) * 100))}%`
}

function fmt(n) {
  if (n == null || isNaN(Number(n))) return '—'
  return Number(n).toLocaleString('zh-CN')
}

function formatTime(ts) {
  if (!ts) return '--:--:--'
  const d = new Date(ts)
  const p = (x) => String(x).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

/** ECharts 配置：关闭动画 + lttb 降采样 + 双面积折线 */
function buildOption() {
  const times = ring.value.map((p) => formatTime(p.ts))
  const recycled = ring.value.map((p) => p.recycled)
  const carbon = ring.value.map((p) => p.carbon)
  return {
    animation: false,
    grid: { left: 44, right: 16, top: 36, bottom: 24 },
    tooltip: { trigger: 'axis' },
    legend: { data: [t('dashboard.total_recycled') + '(kg)', t('dashboard.total_carbon') + '(kg)'], top: 0, textStyle: { fontSize: 10 } },
    xAxis: { type: 'category', boundaryGap: false, data: times, axisLabel: { fontSize: 10 } },
    yAxis: { type: 'value', axisLabel: { fontSize: 10 } },
    series: [
      {
        name: t('dashboard.volume_series'),
        type: 'line',
        smooth: false,
        showSymbol: false,
        sampling: 'lttb',
        areaStyle: { opacity: 0.12 },
        lineStyle: { width: 2 },
        data: recycled
      },
      {
        name: t('dashboard.carbon_series'),
        type: 'line',
        smooth: false,
        showSymbol: false,
        sampling: 'lttb',
        areaStyle: { opacity: 0.12 },
        lineStyle: { width: 2 },
        data: carbon
      }
    ]
  }
}

function updateChart() {
  if (!chart) return
  try {
    chart.setOption(buildOption())
  } catch (e) {
    /* 图表渲染异常不影响数据流 */
  }
}

/**
 * 小程序 canvas type=2d 初始化（仅小程序运行时；测试环境 wx 缺失则跳过）
 *
 * ECharts 走运行时动态 import 而不是顶部静态 import：它 1.1MB（gzip ~378KB），
 * 而 H5 下这个函数第一行就 return（H5 没有 wx.createSelectorQuery）——顶部静态
 * import 等于让每个页面（含地图页）都为一段根本不会执行的代码付费。
 * 拆成动态后它只在「真的在小程序里画图」时才下载。
 */
async function initChart() {
  if (typeof wx === 'undefined' || !wx.createSelectorQuery) return
  let echarts
  try {
    echarts = await import('echarts')
  } catch (e) {
    captureError(e, { page: 'Dashboard', phase: 'loadEcharts' })
    return
  }
  try {
    wx.createSelectorQuery()
      .select('#dashboard-chart')
      .fields({ node: true, size: true })
      .exec((res) => {
        if (!res || !res[0] || !res[0].node) return
        const canvas = res[0].node
        const dpr = (wx.getWindowInfo && wx.getWindowInfo().pixelRatio) || 2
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
}

/** 应用单个快照：更新 latest + 环形缓冲（上限 60）+ 缓存 + 图表 */
function applySnapshot(snap) {
  if (!snap) return
  latest.value = snap
  ring.value = appendToRingBuffer(ring.value, shapeSnapshot(snap), RING_BUFFER_MAX)
  setCache('dashboard.latest', snap)
  setCache('dashboard.ring', ring.value)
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

onMounted(() => {
  initChart()
  if (props.autoConnect) start()
})

onUnmounted(() => {
  if (socket) socket.close()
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
  if (wsState.value === 'open') return t('dashboard.connecting')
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
