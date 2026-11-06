/**
 * 回收类型分布饼图 - ECharts 饼图组件
 * 展示不同塑料材质的回收占比
 */
<template>
  <view class="recycle-pie-chart">
    <canvas
      ref="canvasEl"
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
const canvasEl = ref(null)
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
  // 小程序（uni-app）路径：保留原行为
  if (typeof uni !== 'undefined' && uni.createSelectorQuery) {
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
      name: t('charts.recycle_material'),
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
