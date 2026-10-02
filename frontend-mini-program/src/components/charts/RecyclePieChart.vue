/**
 * 回收类型分布饼图 - ECharts 饼图组件
 * 展示不同塑料材质的回收占比
 */
<template>
  <view class="recycle-pie-chart">
    <canvas
      type="2d"
      :id="canvasId"
      :style="{ width: '100%', height: height + 'rpx' }"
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
    // Format: [{ name: 'PE', value: 45 }, { name: 'PP', value: 30 }, ...]
  },
  height: {
    type: Number,
    default: 280,
  },
  center: {
    type: Array,
    default: () => ['50%', '55%'],
  },
  radius: {
    type: Array,
    default: () => ['40%', '70%'],
  },
})

const canvasId = ref(`recycle-pie-${Date.now()}`)
let chart = null

// 材质颜色映射
const materialColors = {
  PE: '#3b82f6',
  PP: '#8b5cf6',
  PET: '#10b981',
  PS: '#f59e0b',
  PVC: '#ef4444',
  ABS: '#ec4899',
  PC: '#06b6d4',
  PA: '#84cc16',
  PLA: '#14b8a6',
  OTHER: '#6b7280',
}

const defaultColors = Object.values(materialColors)

function initChart() {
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
      trigger: 'item',
      formatter: '{b}: {c}kg ({d}%)',
    },
    legend: {
      orient: 'vertical',
      right: '5%',
      top: 'center',
      textStyle: { fontSize: 11, color: '#6b7280' },
    },
    series: [{
      name: '回收材质',
      type: 'pie',
      radius: props.radius,
      center: props.center,
      data: props.data,
      emphasis: {
        itemStyle: {
          shadowBlur: 10,
          shadowOffsetX: 0,
          shadowColor: 'rgba(0, 0, 0, 0.5)',
        },
      },
      label: {
        show: true,
        formatter: '{b}\n{d}%',
        fontSize: 10,
        color: '#6b7280',
      },
      itemStyle: {
        borderColor: '#fff',
        borderWidth: 2,
      },
      color: defaultColors,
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
.recycle-pie-chart {
  width: 100%;
  overflow: hidden;
}
</style>
