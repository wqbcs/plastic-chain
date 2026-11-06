/**
 * 碳减排趋势图 - ECharts 折线图组件
 * 展示用户/企业的碳减排历史趋势
 */
<template>
  <view class="carbon-trend-chart">
    <!-- 无障碍标题：canvas 图表对读屏不可见，提供 DOM 文本（视觉隐藏） -->
    <span class="sr-only">{{ displayTitle }}</span>
    <canvas
      ref="canvasEl"
      type="2d"
      :id="canvasId"
      :style="{ width: '100%', height: height + 'px' }"
      @touchstart="onTouchStart"
    />
  </view>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import * as echarts from 'echarts'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  data: {
    type: Array,
    required: true,
    // Format: [{ date: '2024-01', value: 12.5 }, ...]
  },
  height: {
    type: Number,
    default: 300,
  },
  title: {
    type: String,
    default: '',
  },
  showArea: {
    type: Boolean,
    default: true,
  },
  colors: {
    type: Array,
    default: () => ['#10b981', '#059669'],
  },
})

const canvasId = ref(`carbon-trend-${Date.now()}`)
const canvasEl = ref(null)
let chart = null

const displayTitle = computed(() => props.title || t('charts.carbon_trend_title'))

function initChart() {
  // 小程序（uni-app）路径：保留原行为
  if (typeof uni !== 'undefined' && uni.createSelectorQuery) {
    const query = uni.createSelectorQuery().in(this)
    query.select(`#${canvasId.value}`)
      .fields({ node: true, size: true })
      .exec((res) => {
        if (!res[0]) return
        const canvas = res[0].node
        const ctx = canvas.getContext('2d')

        const dpr = uni.getSystemInfoSync().pixelRatio
        canvas.width = res[0].width * dpr
        canvas.height = res[0].height * dpr
        ctx.scale(dpr, dpr)

        chart = echarts.init(canvas, null, {
          width: res[0].width,
          height: res[0].height,
        })

        updateChart()
      })
    return
  }

  // H5 回退路径：本工程实际是 vite H5（无 uni 运行时），直接用 DOM canvas；
  // 与 Dashboard.vue 的 wx 守卫同一原则——运行时缺失不得让页面崩溃。
  const canvas = canvasEl.value
  if (!canvas) return
  const dpr = (typeof window !== 'undefined' && window.devicePixelRatio) || 1
  const rect = canvas.getBoundingClientRect()
  const w = rect.width || 300
  const h = rect.height || 150
  canvas.width = w * dpr
  canvas.height = h * dpr
  chart = echarts.init(canvas, null, { width: w, height: h })
  updateChart()
}

function updateChart() {
  if (!chart || !props.data?.length) return
  
  const dates = props.data.map(d => d.date)
  const values = props.data.map(d => d.value)
  
  const option = {
    title: {
      text: displayTitle.value,
      left: 'center',
      textStyle: { fontSize: 14, color: '#666' },
    },
    tooltip: {
      trigger: 'axis',
      formatter: (params) => {
        const p = params[0]
        return `${p.axisValue}<br/>${p.seriesName}: ${p.value.toFixed(2)} kg`
      },
    },
    grid: {
      left: '3%',
      right: '4%',
      bottom: '3%',
      containLabel: true,
    },
    xAxis: {
      type: 'category',
      data: dates,
      axisLine: { lineStyle: { color: '#e5e7eb' } },
      axisLabel: { color: '#6b7280', fontSize: 11 },
    },
    yAxis: {
      type: 'value',
      name: 'kg',
      nameTextStyle: { color: '#9ca3af' },
      axisLine: { show: false },
      splitLine: { lineStyle: { color: '#f3f4f6' } },
      axisLabel: { color: '#6b7280' },
    },
    series: [{
      name: t('charts.carbon_series'),
      type: 'line',
      data: values,
      smooth: true,
      symbol: 'circle',
      symbolSize: 6,
      lineStyle: { color: props.colors[0], width: 3 },
      itemStyle: { color: props.colors[0] },
      areaStyle: props.showArea ? {
        color: {
          type: 'linear',
          x: 0, y: 0, x2: 0, y2: 1,
          colorStops: [
            { offset: 0, color: props.colors[0] + '30' },
            { offset: 1, color: props.colors[0] + '05' },
          ],
        },
      } : null,
    }],
    // 性能优化
    animation: false,
  }
  
  chart.setOption(option, true)
}

function onTouchStart(e) {
  if (chart) {
    chart.dispatchAction({
      type: 'showTip',
      seriesIndex: 0,
      dataIndex: e.changedTouches[0].clientX,
    })
  }
}

watch(() => props.data, updateChart, { deep: true })

onMounted(initChart)
onUnmounted(() => {
  if (chart) {
    chart.dispose()
    chart = null
  }
})
</script>

<style scoped>
.carbon-trend-chart {
  width: 100%;
  overflow: hidden;
}

/* 视觉隐藏但读屏可达（WCAG 1.1.1 非文本内容的文本替代） */
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
  border: 0;
}
</style>
