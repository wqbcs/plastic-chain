<template>
  <div class="satisfaction">
    <div class="page-head">
      <div>
        <h2 class="page-title">满意度调研</h2>
        <p class="page-desc">NPS·CSI 净推荐值与客户满意度聚合（30 天节流口径）</p>
      </div>
      <div class="scope-bar">
        <el-select v-model="scope" size="default" class="scope-select" @change="load">
          <el-option v-for="s in scopes" :key="s" :label="scopeLabel(s)" :value="s" />
        </el-select>
        <el-button :loading="loading" @click="load">刷新</el-button>
      </div>
    </div>

    <el-empty v-if="!loading && agg.count === 0" description="该场景暂无调研数据" />

    <template v-else>
      <el-row :gutter="16" class="kpi-row">
        <el-col :xs="12" :sm="6">
          <el-card class="kpi-card" shadow="hover">
            <div class="kpi-value" :style="{ color: npsColor }">{{ agg.nps }}</div>
            <div class="kpi-label">NPS 净推荐值</div>
            <div class="kpi-hint">推荐者% − 贬损者%</div>
          </el-card>
        </el-col>
        <el-col :xs="12" :sm="6">
          <el-card class="kpi-card" shadow="hover">
            <div class="kpi-value">{{ agg.csat.toFixed(2) }}</div>
            <div class="kpi-label">CSAT 平均满意度</div>
            <div class="kpi-hint">满分 5.00</div>
          </el-card>
        </el-col>
        <el-col :xs="12" :sm="6">
          <el-card class="kpi-card" shadow="hover">
            <div class="kpi-value">{{ agg.csi.toFixed(1) }}%</div>
            <div class="kpi-label">CSI 客户满意度指数</div>
            <div class="kpi-hint">CSAT / 5 × 100</div>
          </el-card>
        </el-col>
        <el-col :xs="12" :sm="6">
          <el-card class="kpi-card" shadow="hover">
            <div class="kpi-value">{{ agg.count }}</div>
            <div class="kpi-label">调研样本数</div>
            <div class="kpi-hint">scope = {{ agg.scope || scope }}</div>
          </el-card>
        </el-col>
      </el-row>

      <el-row :gutter="16" class="detail-row">
        <el-col :md="10">
          <el-card shadow="never" class="gauge-card">
            <template #header>NPS 仪表盘</template>
            <div :ref="gauge.el" class="gauge"></div>
          </el-card>
        </el-col>
        <el-col :md="14">
          <el-card shadow="never" class="break-card">
            <template #header>评价构成</template>
            <div class="break-item">
              <div class="break-head">
                <span class="dot promoter"></span>
                <span>推荐者（9-10 分）</span>
                <span class="break-num">{{ agg.promoters }}</span>
              </div>
              <el-progress
                :percentage="pct(agg.promoters)"
                :stroke-width="14"
                :show-text="false"
                color="#07c160"
              />
            </div>
            <div class="break-item">
              <div class="break-head">
                <span class="dot passive"></span>
                <span>被动者（7-8 分）</span>
                <span class="break-num">{{ agg.passives }}</span>
              </div>
              <el-progress
                :percentage="pct(agg.passives)"
                :stroke-width="14"
                :show-text="false"
                color="#ff976a"
              />
            </div>
            <div class="break-item">
              <div class="break-head">
                <span class="dot detractor"></span>
                <span>贬损者（0-6 分）</span>
                <span class="break-num">{{ agg.detractors }}</span>
              </div>
              <el-progress
                :percentage="pct(agg.detractors)"
                :stroke-width="14"
                :show-text="false"
                color="#ee0a24"
              />
            </div>
            <div class="break-formula">
              计算口径：NPS = (推荐者 − 贬损者) / 总数 × 100；CSAT = 满意度均值（1-5）；CSI = CSAT / 5 × 100
            </div>
          </el-card>
        </el-col>
      </el-row>
    </template>
  </div>
</template>

<script setup lang="ts">
/**
 * SatisfactionView - UX-4 满意度调研聚合视图（管理后台）
 *
 * 数据来源：GET /api/v1/admin/satisfaction/aggregate?scope=
 * 指标定义复用行业标准（不重复造轮子）：
 *   NPS  = (promoters − detractors) / total × 100   （Formbricks / 小桔 NPS 同口径）
 *   CSAT = 满意度打分均值（1-5）
 *   CSI  = CSAT / 5 × 100
 */
import { ref, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { getSatisfactionAggregate, type SatisfactionAggregate } from '@/api/satisfaction'
import { useECharts } from '@/composables/useECharts'

const SCOPE_LABELS: Record<string, string> = {
  global: '全局',
  recycle: '回收',
  mall: '兑换商城',
  contest: '赛事',
  event: '活动',
}

const scopes = ['global', 'recycle', 'mall', 'contest', 'event']
const scope = ref<string>('global')
const loading = ref(false)
const agg = ref<SatisfactionAggregate>({
  scope: 'global',
  count: 0,
  nps: 0,
  csat: 0,
  csi: 0,
  promoters: 0,
  passives: 0,
  detractors: 0,
})

const npsColor = computed(() => {
  const v = agg.value.nps
  if (v >= 50) return '#07c160'
  if (v >= 0) return '#ff976a'
  return '#ee0a24'
})

function scopeLabel(s: string): string {
  return SCOPE_LABELS[s] || s
}

function pct(n: number): number {
  if (agg.value.count <= 0) return 0
  return Math.round((n / agg.value.count) * 100)
}

const gauge = useECharts(() => ({
  animation: false,
  series: [
    {
      type: 'gauge',
      min: -100,
      max: 100,
      splitNumber: 10,
      progress: { show: true, width: 12 },
      axisLine: {
        lineStyle: {
          width: 12,
          color: [
            [0.5, '#ee0a24'],
            [0.75, '#ff976a'],
            [1, '#07c160'],
          ],
        },
      },
      axisTick: { show: false },
      splitLine: { length: 10, lineStyle: { color: '#e6e2d8', width: 1 } },
      axisLabel: { distance: 16, color: '#9aa69d', fontSize: 10 },
      pointer: { width: 4, itemStyle: { color: '#1e2a22' } },
      detail: {
        valueAnimation: false,
        formatter: '{value}',
        fontSize: 26,
        color: '#1e2a22',
        offsetCenter: [0, '72%'],
      },
      data: [{ value: agg.value?.nps ?? 0 }],
    },
  ],
}))

async function load() {
  loading.value = true
  try {
    const data = await getSatisfactionAggregate(scope.value)
    agg.value = {
      scope: data.scope || scope.value,
      count: data.count || 0,
      nps: data.nps || 0,
      csat: data.csat || 0,
      csi: data.csi || 0,
      promoters: data.promoters || 0,
      passives: data.passives || 0,
      detractors: data.detractors || 0,
    }
  } catch (e) {
    ElMessage.error('加载满意度数据失败')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  load()
})
</script>

<style scoped>
.satisfaction {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.page-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
}
.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
}
.page-desc {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--su-text-3);
}
.scope-bar {
  display: flex;
  gap: 8px;
}
.scope-select {
  width: 160px;
}
.kpi-card {
  text-align: center;
}
.kpi-value {
  font-size: 30px;
  font-weight: 700;
  color: var(--su-primary);
}
.kpi-label {
  margin-top: 4px;
  font-size: 13px;
  color: var(--su-text-2);
}
.kpi-hint {
  margin-top: 2px;
  font-size: 11px;
  color: var(--su-text-3);
}
.gauge {
  height: 280px;
}
.break-card {
  height: 100%;
}
.break-item {
  margin-bottom: 18px;
}
.break-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--su-text-1);
  margin-bottom: 6px;
}
.break-num {
  margin-left: auto;
  font-weight: 600;
}
.dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  display: inline-block;
}
.dot.promoter {
  background: #07c160;
}
.dot.passive {
  background: #ff976a;
}
.dot.detractor {
  background: #ee0a24;
}
.break-formula {
  margin-top: 8px;
  font-size: 12px;
  color: var(--su-text-3);
  line-height: 1.6;
}
</style>
