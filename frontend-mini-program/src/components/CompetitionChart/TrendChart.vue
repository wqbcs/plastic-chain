<template>
  <view class="competition-chart">
    <canvas
      type="2d"
      :id="canvasId"
      :style="{ width: '100%', height: height + 'px' }"
    />
  </view>
</template>

<script setup>
import { ref, onMounted, onUnmounted, watch } from 'vue'
import * as echarts from 'echarts'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  data: {
    type: Array,
    required: true,
  },
  height: {
    type: Number,
    default: 280,
  },
})

const canvasId = ref(`comp-chart-${Date.now()}`)
let chart = null

function initChart() {
  // H5 浏览器无 uni 运行时：跳过小程序 canvas 查询，不抛错。
  if (typeof uni === 'undefined' || !uni.createSelectorQuery) return
  const query = uni.createSelectorQuery()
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
  
  const option = {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'cross' },
    },
    legend: {
      data: [t('competitionChart.orders'), t('competitionChart.carbon')],
      bottom: 0,
    },
    grid: {
      left: '3%',
      right: '4%',
      bottom: '15%',
      containLabel: true,
    },
    xAxis: {
      type: 'category',
      data: props.data.map(d => d.date),
      axisLabel: { color: '#6b7280', fontSize: 10 },
    },
    yAxis: [
      { type: 'value', name: t('competitionChart.orders_axis'), axisLabel: { color: '#6b7280' } },
      { type: 'value', name: 'kg', axisLabel: { color: '#6b7280' } },
    ],
    series: [
      {
        name: t('competitionChart.orders'),
        type: 'bar',
        data: props.data.map(d => d.orders),
        itemStyle: { color: '#3b82f6', borderRadius: [4, 4, 0, 0] },
      },
      {
        name: t('competitionChart.carbon'),
        type: 'line',
        yAxisIndex: 1,
        data: props.data.map(d => d.carbon),
        smooth: true,
        itemStyle: { color: '#10b981' },
        areaStyle: {
          color: {
            type: 'linear',
            x: 0, y: 0, x2: 0, y2: 1,
            colorStops: [
              { offset: 0, color: '#10b98140' },
              { offset: 1, color: '#10b98105' },
            ],
          },
        },
      },
    ],
    animation: false,
  }
  
  chart.setOption(option, true)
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
.competition-chart {
  width: 100%;
  overflow: hidden;
}
</style>
