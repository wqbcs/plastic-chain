/**
 * 回收统计柱状图 - ECharts 柱状图组件
 * 展示各类塑料回收数量对比
 */
<template>
  <view class="recycle-bar-chart">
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
    // Format: [{ name: 'PE', value: 1250 }, ...]
  },
  height: {
    type: Number,
    default: 260,
  },
  title: {
    type: String,
    default: '',
  },
  orient: {
    type: String,
    default: 'horizontal', // 'horizontal' or 'vertical'
  },
  showValue: {
    type: Boolean,
    default: true,
  },
})

const canvasId = ref(`bar-${Date.now()}`)
let chart = null

const barColors = ['#3b82f6', '#8b5cf6', '#10b981', '#f59e0b', '#ef4444', '#ec4899', '#06b6d4', '#84cc16']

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
  
  const isHorizontal = props.orient === 'horizontal'
  
  const option = {
    title: {
      text: props.title || t('charts.recycle_type_title'),
      left: 'center',
      textStyle: { fontSize: 14, color: '#666' },
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
    },
    grid: isHorizontal ? {
      left: '3%',
      right: '10%',
      bottom: '3%',
      containLabel: true,
    } : {
      left: '10%',
      right: '3%',
      bottom: '15%',
      containLabel: true,
    },
    xAxis: isHorizontal ? {
      type: 'value',
      name: 'kg',
      nameTextStyle: { color: '#9ca3af' },
      axisLine: { lineStyle: { color: '#e5e7eb' } },
      splitLine: { lineStyle: { color: '#f3f4f6' } },
    } : {
      type: 'category',
      data: props.data.map(d => d.name),
      axisLine: { lineStyle: { color: '#e5e7eb' } },
      axisLabel: { color: '#6b7280', fontSize: 11, rotate: 30 },
    },
    yAxis: isHorizontal ? {
      type: 'category',
      data: props.data.map(d => d.name),
      axisLine: { lineStyle: { color: '#e5e7eb' } },
      axisLabel: { color: '#6b7280' },
    } : {
      type: 'value',
      name: 'kg',
      nameTextStyle: { color: '#9ca3af' },
      axisLine: { show: false },
      splitLine: { lineStyle: { color: '#f3f4f6' } },
    },
    series: [{
      name: t('charts.recycle_volume'),
      type: 'bar',
      data: props.data.map(d => d.value),
      itemStyle: {
        color: (params) => barColors[params.dataIndex % barColors.length],
        borderRadius: [4, 4, 0, 0],
      },
      label: props.showValue ? {
        show: true,
        position: isHorizontal ? 'right' : 'top',
        formatter: '{c} kg',
        fontSize: 10,
        color: '#6b7280',
      } : null,
      barMaxWidth: 30,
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
.recycle-bar-chart {
  width: 100%;
  overflow: hidden;
}
</style>
