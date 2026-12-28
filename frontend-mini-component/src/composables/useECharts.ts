/**
 * useECharts.ts - ECharts 薄封装组合式（统一管理 init / setOption / resize / dispose）
 *
 * 默认关闭动画（套用既有性能基线 animation:false）。本文件为 useECharts.js 的类型化
 * 版本（R13 P0② T3）；行为完全一致，返回契约（el / render）保持不变。
 */
import { onBeforeUnmount, onMounted, ref, watch, Ref } from 'vue'
import { echarts } from '@/utils/echartsCore'
import type { EChartsOption } from '@/utils/echartsCore'

export interface UseEChartsReturn {
  el: Ref<HTMLElement | null>
  render: () => void
}

/** ECharts 实例类型（取 init 返回值，避免版本差异造成的命名耦合） */
type EChartsInstance = ReturnType<typeof echarts.init>

export function useECharts(getOption: () => EChartsOption): UseEChartsReturn {
  const el = ref<HTMLElement | null>(null)
  let chart: EChartsInstance | null = null

  function render(): void {
    if (!chart || !el.value) return
    const option = getOption()
    chart.setOption(option, true)
  }

  function resize(): void {
    if (chart) chart.resize()
  }

  onMounted(() => {
    if (!el.value) return
    chart = echarts.init(el.value)
    render()
    window.addEventListener('resize', resize)
  })

  // 数据来源变化时重渲染
  watch(getOption, render, { deep: true })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', resize)
    if (chart) {
      chart.dispose()
      chart = null
    }
  })

  return { el, render }
}

export default useECharts
