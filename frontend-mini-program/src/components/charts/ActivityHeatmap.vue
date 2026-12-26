/**
 * 用户活跃热力图 - ECharts 热力图组件
 * 展示用户回收行为的时序分布
 */
<template>
  <view class="activity-heatmap">
    <canvas
      type="2d"
      :id="canvasId"
      :style="{ width: '100%', height: height + 'px' }"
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
    // Format: [[hour, day, value], ...] 其中 hour=0-23, day=0-6
  },
  height: {
    type: Number,
    default: 200,
  },
  title: {
    type: String,
    default: '',
  },
  maxVal: {
    type: Number,
    default: 100,
  },
})

const canvasId = ref(`heatmap-${Date.now()}`)
let chart = null

const days = computed(() => Array.from({ length: 7 }, (_, i) => t(`activityHeatmap.day_${i}`)))
const hours = computed(() => Array.from({ length: 24 }, (_, i) => t('activityHeatmap.hour', { hour: i })))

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
  
  // Convert to heatmap format: [day, hour, value]
  const heatData = props.data.map(([hour, day, value]) => [day, hour, value])
  
  const option = {
    title: {
      text: props.title || t('activityHeatmap.title'),
      left: 'center',
      textStyle: { fontSize: 14, color: '#666' },
    },
    tooltip: {
      position: 'top',
      formatter: (p) => {
        return `${days.value[p.value[0]]} ${hours.value[p.value[1]]}<br/>${t('activityHeatmap.active')}: ${p.value[2]}`
      },
    },
    grid: {
      left: '10%',
      right: '5%',
      bottom: '15%',
      top: '15%',
    },
    xAxis: {
      type: 'category',
      data: hours.value,
      splitArea: { show: true },
      axisLabel: { color: '#6b7280', fontSize: 10, rotate: 0 },
      axisLine: { lineStyle: { color: '#e5e7eb' } },
    },
    yAxis: {
      type: 'category',
      data: days.value,
      splitArea: { show: true },
      axisLabel: { color: '#6b7280', fontSize: 11 },
      axisLine: { lineStyle: { color: '#e5e7eb' } },
    },
    visualMap: {
      min: 0,
      max: props.maxVal,
      show: false,
      calculable: false,
      inRange: {
        color: ['#f0fdf4', '#dcfce7', '#bbf7d0', '#86efac', '#4ade80', '#22c55e', '#16a34a'],
      },
    },
    series: [{
      name: t('activityHeatmap.active'),
      type: 'heatmap',
      data: heatData,
      label: { show: false },
      emphasis: {
        itemStyle: {
          shadowBlur: 10,
          shadowColor: 'rgba(0, 0, 0, 0.5)',
        },
      },
    }],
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
.activity-heatmap {
  width: 100%;
  overflow: hidden;
}
</style>
