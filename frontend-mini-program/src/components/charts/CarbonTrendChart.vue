/**
 * 碳减排趋势图 - ECharts 折线图组件
 * 展示用户/企业的碳减排历史趋势
 */
<template>
  <view class="carbon-trend-chart">
    <canvas
      type="2d"
      :id="canvasId"
      :style="{ width: '100%', height: height + 'rpx' }"
      @touchstart="onTouchStart"
    />
  </view>
</template>

<script setup>
import { ref, onMounted, onUnmounted, watch } from 'vue'
import * as echarts from 'echarts'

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
    default: '碳减排趋势',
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
let chart = null

function initChart() {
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
}

function updateChart() {
  if (!chart || !props.data?.length) return
  
  const dates = props.data.map(d => d.date)
  const values = props.data.map(d => d.value)
  
  const option = {
    title: {
      text: props.title,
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
      name: '碳减排',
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
</style>
