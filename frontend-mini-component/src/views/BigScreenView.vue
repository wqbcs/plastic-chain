<template>
  <div class="bigscreen">
    <!-- 封榜遮罩 -->
    <div v-if="frozen" class="freeze-banner">
      <el-icon><VideoPause /></el-icon>
      <span>封榜中 · {{ freezeLabel }}</span>
      <span v-if="freezeCountdown > 0" class="countdown">距封榜 {{ freezeCountdown }}s</span>
    </div>

    <header class="bs-header">
      <div class="bs-title">{{ freezeLabel || '塑链循环再生 · 实时排行大屏' }}</div>
      <div class="bs-sub">
        参与人数 {{ participants }} · 累计减排 {{ totalCarbonKg }} kg
        <span class="live-dot" :class="{ off: !connected }" />
        {{ connected ? '实时' : '重连中' }}
      </div>
    </header>

    <main class="bs-body">
      <section class="bs-teams">
        <div class="panel-title">团队榜 TOP 10</div>
        <div ref="teamChart" class="chart"></div>
      </section>
      <section class="bs-personal">
        <div class="panel-title">个人榜 TOP 20</div>
        <el-table :data="personal" size="small" height="560" stripe>
          <el-table-column type="index" label="名次" width="60" />
          <el-table-column prop="nickname" label="用户" />
          <el-table-column label="碳(kg)">
            <template #default="{ row }">{{ formatScore(row.score) }}</template>
          </el-table-column>
          <el-table-column label="来源" width="76">
            <template #default="{ row }">
              <!--
                原来这一列叫「段位」，读 row.tier —— 但个人榜条目根本没有 tier
                字段（只有团队榜有 S/A/B/C/D），整列恒为「—」，等于摆了一列占位。
                个人榜真正该向观众交代的是「这行是真人还是演示造数」：
                大屏是要投给评委和路演观众看的，把种子数据混进排行榜而不标注，
                就是拿演示数据当真实业绩。
              -->
              <el-tag v-if="isDemo(row)" type="info" size="small">演示</el-tag>
              <span v-else class="bs-real">真实</span>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </main>
  </div>
</template>

<script setup>
import { ref, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { echarts } from '@/utils/echartsCore'
import http from '@/api/index'

const teamChart = ref(null)
const teams = ref([])
const personal = ref([])
const participants = ref(0)
const totalCarbonKg = ref(0)
const frozen = ref(false)
const freezeLabel = ref('')
const freezeCountdown = ref(0)
const connected = ref(false)

let chart = null
let socket = null
let reconnectTimer = null

// 本地快照兜底：HTTP / WS 都未就绪时，先渲染上一张已落本地的快照，避免投屏刷新白屏。
// 与 C 端 Dashboard 的 cache 同口径；后台 H5 落 localStorage，测试环境无该全局时跳过。
const CACHE_KEY = 'admin_bigscreen_latest'

function loadCached() {
  if (typeof localStorage === 'undefined') return null
  try {
    const raw = localStorage.getItem(CACHE_KEY)
    return raw ? JSON.parse(raw) : null
  } catch (e) {
    return null
  }
}

function cacheSnapshot(snap) {
  if (typeof localStorage === 'undefined' || !snap) return
  try {
    localStorage.setItem(CACHE_KEY, JSON.stringify(snap))
  } catch (e) {
    /* 配额不足等异常不阻断主流程 */
  }
}

function apiBase() {
  return (import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080/api/v1').replace(
    /\/api\/v1$/,
    ''
  )
}

/** 首帧：HTTP 快照（断线/冷启动立即有数据） */
async function fetchSnapshot() {
  try {
    const res = await http.get('/admin/bigscreen/snapshot', {
      params: { scope: 'all', metric: 'carbon', limit: 10 },
    })
    applySnapshot(res)
  } catch (e) {
    /* 静默：WS 会补 */
  }
}

function applySnapshot(snap) {
  if (!snap) return
  teams.value = snap.teams || []
  personal.value = snap.personal || []
  participants.value = snap.participants || 0
  totalCarbonKg.value = Number(snap.total_carbon_kg || 0).toFixed(1)
  frozen.value = Boolean(snap.frozen)
  freezeLabel.value = snap.freeze_label || ''
  freezeCountdown.value = Number(snap.freeze_countdown_sec) || 0
  cacheSnapshot(snap)
  renderTeamChart()
}

function handleResize() {
  if (chart) chart.resize()
}

function renderTeamChart() {
  if (!chart) return
  const names = teams.value.map((t) => t.team_name)
  // 后端团队榜口径是 total_carbon_reduction_kg（碳减排 kg）；早期快照曾带 score，做兜底兼容。
  // 此前误取 t.score，而后端团队对象并无该字段，柱体值为 undefined → 柱子不可见（只剩类目轴）。
  const scores = teams.value.map((t) => t.total_carbon_reduction_kg ?? t.score ?? 0)
  const colors = teams.value.map((t) => tierColor(t.tier))
  chart.setOption(
    {
      animation: false,
      grid: { left: 90, right: 40, top: 20, bottom: 30 },
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
      xAxis: { type: 'value', name: 'kg' },
      yAxis: {
        type: 'category',
        inverse: true,
        data: names,
        axisLabel: { color: '#fff' },
      },
      series: [
        {
          type: 'bar',
          barMaxWidth: 18,
          data: scores.map((v, i) => ({
            value: v,
            itemStyle: { color: colors[i], borderRadius: [0, 3, 3, 0] },
          })),
          label: { show: true, position: 'right', color: '#fff' },
        },
      ],
    },
    true
  )
}

function tierColor(tier) {
  return { S: '#f7ba2a', A: '#67c23a', B: '#409eff', C: '#909399', D: '#c0c4cc' }[tier] || '#409eff'
}

// 个人榜条目没有 tier 字段（那是团队榜的 S/A/B/C/D），个人榜只透出 data_source。
// 大屏是投给评委/路演观众看的，「这行是不是演示造数」必须写在脸上。
function isDemo(row) {
  return !!(row && row.data_source === 'DEMO')
}

function formatScore(v) {
  return Number(v || 0).toFixed(1)
}

/** WebSocket 实时流（board:live 房间，每 3s 推送） */
function connectSocket() {
  const url = `${apiBase()}/ws/leaderboard?scope=all&metric=carbon`
  try {
    socket = new WebSocket(url)
  } catch (e) {
    scheduleReconnect()
    return
  }
  socket.onopen = () => {
    connected.value = true
  }
  socket.onmessage = (ev) => {
    let snap = ev.data
    if (typeof snap === 'string') {
      try {
        snap = JSON.parse(snap)
      } catch (e) {
        return
      }
    }
    applySnapshot(snap)
  }
  socket.onclose = () => {
    connected.value = false
    scheduleReconnect()
  }
  socket.onerror = () => {
    connected.value = false
  }
}

function scheduleReconnect() {
  if (reconnectTimer) return
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null
    connectSocket()
  }, 3000)
}

onMounted(async () => {
  await nextTick()
  if (teamChart.value) {
    chart = echarts.init(teamChart.value)
  }
  // 先把本地上一张快照上屏：HTTP 拉取与 WS 未连上的间隙不空白。
  const cached = loadCached()
  if (cached) applySnapshot(cached)
  await fetchSnapshot()
  connectSocket()
  if (typeof window !== 'undefined') window.addEventListener('resize', handleResize)
})

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('resize', handleResize)
  if (chart) chart.dispose()
  if (socket) socket.close()
  if (reconnectTimer) clearTimeout(reconnectTimer)
})
</script>

<style scoped>
.bigscreen {
  background: #0b1a2b;
  color: #fff;
  min-height: 100vh;
  padding: 16px 24px;
}
.freeze-banner {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  background: linear-gradient(90deg, #c0392b, #e74c3c);
  color: #fff;
  padding: 8px 16px;
  font-size: 16px;
  font-weight: 600;
  display: flex;
  align-items: center;
  gap: 10px;
  z-index: 10;
}
.countdown {
  margin-left: auto;
  font-size: 13px;
  opacity: 0.9;
}
.bs-header {
  text-align: center;
  padding: 12px 0 20px;
}
.bs-title {
  font-size: 28px;
  font-weight: 800;
  letter-spacing: 2px;
}
.bs-sub {
  margin-top: 8px;
  font-size: 14px;
  color: #9fb3c8;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
}
.live-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #67c23a;
  display: inline-block;
}
.live-dot.off {
  background: #e6a23c;
}
.bs-body {
  display: grid;
  grid-template-columns: 1.2fr 1fr;
  gap: 24px;
}
.panel-title {
  font-size: 18px;
  font-weight: 700;
  margin-bottom: 12px;
  color: #cfe3ff;
}
.chart {
  height: 560px;
  background: rgba(255, 255, 255, 0.04);
  border-radius: 12px;
}
.bs-personal {
  /* 深色大屏下条纹行必须是同色系明度台阶；覆盖 EP 的 --el-fill-color-lighter（条纹行底色真正取值变量），避免近白底配浅字 */
  --el-fill-color-lighter: rgba(255, 255, 255, 0.09);
}
.bs-personal :deep(.el-table) {
  background: transparent;
}
.bs-personal :deep(.el-table tr),
.bs-personal :deep(.el-table th.el-table__cell),
.bs-personal :deep(.el-table td.el-table__cell) {
  background: rgba(255, 255, 255, 0.04);
  color: #e6f0fa;
}
/* 特异性对齐 EP `.el-table--striped .el-table__body tr.el-table__row--striped td.el-table__cell`，否则被默认近白底压过 */
.bs-personal :deep(.el-table__body tr.el-table__row--striped td.el-table__cell) {
  background: rgba(255, 255, 255, 0.09);
}
.bs-real {
  color: var(--su-text-3, #909399);
  font-size: 12px;
}
</style>
