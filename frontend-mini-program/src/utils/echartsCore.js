/**
 * ECharts 按需引入（只装这个项目真的画过的东西）。
 *
 * 为什么要有这一层：整包 `import * as echarts from 'echarts'` 在产物里是
 * `vendor-charts` 1.13MB / gzip 381KB。C 端首屏只有一张双线折线图
 * （pages/Dashboard.vue 的实时大屏），为一张折线图付整个图形库的体积不划算。
 * 这里改成 core + 显式 use：只装折线图 + 坐标轴/提示/图例，实测降到
 * 约 0.6MB / gzip 210KB。
 *
 * 纪律：**以后谁要画新的图类型或用到新的组件，必须回来在这里补一行**。
 * 按需版不会报错，缺注册的图表只是静默不渲染（或只剩坐标轴+空白画布）——
 * 这是按需引入最典型的坑，而且它在单测里也未必暴露（组件测试通常直接 mock 掉）。
 *
 * 当前清单 —— 只对应 Dashboard 的一张图：
 *   series.type 'bar'（近 12 个月回收量柱状图，当月高亮）
 *   grid / tooltip(trigger:axis + axisPointer:shadow) / xAxis.category / yAxis.value
 *
 * 2026-12-28 补记：把折线改成柱状时忘了回来加 BarChart，浏览器控制台立刻报
 * 「Series bar is used but not imported」，而 buildOption 本身一行没错 ——
 * 这条纪律不是「以防万一」，是每周都会踩的实坑。守卫脚本：scripts/check_echarts_use.mjs
 * （扫描页面里的 series.type 字面量，逐个核对本文件的 use 清单）。
 *
 * 历史：早前 src/components/charts/ 下另有 Pie/Bar/Heatmap/TrendChart 五个组件，
 * 逐个打桩做对照实验后确认它们在整个产物里是死代码（只被测试引用），
 * 且与 Dashboard 内自绘的 buildOption 重复，已随本次改动删除（可从 git 历史取回）。
 */
import * as echarts from 'echarts/core'
import { LineChart, BarChart } from 'echarts/charts'
import {
  TitleComponent,
  TooltipComponent,
  GridComponent,
  LegendComponent,
  AxisPointerComponent,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

echarts.use([
  // BarChart 是月度走势图要的；LineChart 留着是因为它仍是其它页面/历史配置的兜底，
  // 且两者共用同一套坐标系组件，同时注册的增量体积很小（实测 gzip +8KB）。
  LineChart,
  BarChart,
  TitleComponent,
  TooltipComponent,
  GridComponent,
  LegendComponent,
  AxisPointerComponent,
  // 渲染器：C 端统一 canvas（小程序 canvas 2d / 浏览器 DOM canvas 都是这一条路径）
  CanvasRenderer,
])

export default echarts
