/**
 * echartsCore.ts - 后台侧 ECharts 的「只装用得到的那几件」
 *
 * 为什么需要这个文件：`import * as echarts from 'echarts'` 会把整包（约 1.0MB，gzip 340KB）
 * 打进产物，而运营后台真正画的只有「折线 + 柱状」。改成从 echarts/core 起装配后，
 * 同一份代码只带走一条折线和柱子的实现。
 *
 * 纪律（改这个文件前先读一遍）：
 *   1. 这里只登记**确实被图表用到的**类型和组件。多加一个 Datasets/DataZoom 就是几百 KB。
 *   2. 新增图类型（饼、漏斗、仪表盘……）时必须回来补一行 `echarts.use([...])`，
 *      否则运行期只报一句「Series xxx is not exists」，整块图表直接空白。
 *   3. 两个消费者（composables/useECharts.ts 与 views/BigScreenView.vue）都必须从这里取
 *      echarts，不要再 import 'echarts' 整包；`scripts/check_admin_bundle.mjs` 会拦。
 */
import * as echarts from 'echarts/core'
import { BarChart, LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TitleComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

echarts.use([
  // 图表类型：运营看板北极星折线、回收点库存柱、大屏近 7 天回收柱
  LineChart,
  BarChart,
  // 坐标系与交互：grid 必须显式登记，否则折线会铺满整个画布、坐标轴也不出现
  GridComponent,
  TooltipComponent,
  LegendComponent,
  TitleComponent,
  // 渲染器：后台只跑浏览器，不需要 SVG/服务端渲染
  CanvasRenderer,
])

export { echarts }
// 类型从整包取：`import type` 只在编译期存在，不会进产物；这样图表配置仍然拿到完整
// 的 EChartsOption 提示，而不是 core 里那个宽泛的 EChartsCoreOption。
export type { EChartsOption } from 'echarts'
