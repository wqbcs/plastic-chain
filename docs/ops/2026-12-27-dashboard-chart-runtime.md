# 实时大屏：一张折线图的包体、双运行时、同源推送与图例

> 2026-12-27。`frontend-mini-program/src/pages/Dashboard.vue`、`src/utils/echartsCore.js`、
> `src/utils/wsBase.js`、`src/tests/Dashboard.test.js`、`vite.config.js`、`tools/demo-server.mjs`。

这一轮把「大屏」从「看起来有个白框」修到「真出图、有图例、有数据、包体砍半」。
四条改动是串起来的：包体决定图表怎么引入，引入方式决定运行时怎么初始化，
运行时决定 canvas 什么时候存在，而 canvas 上的图例又踩了一个静默失败。

## 1. 包体：为一张折线图付整个图形库，不划算

`vendor-charts` 原来是整包 echarts：1,132.96 kB / gzip 381.47 kB。
C 端真正画图的只有大屏这一个页面的一张双线图，其余五个图表组件
（`src/components/charts/*`、`src/components/CompetitionChart/TrendChart.vue`）先用
「把 echarts 换成桩」的对照实验查了一遍：产物里根本没有它们的引用点，只有测试在引用它们。
它们和 Dashboard 里自绘的 `buildOption` 功能重复，属于死代码。

于是删掉五个组件与三个对应测试（`charts.test.js` / `CarbonTrendChart.test.js` /
`RecyclePieChart.test.js`），新建 `src/utils/echartsCore.js` 只注册真的用到的部分：
`LineChart` + `Title/Tooltip/Grid/Legend/AxisPointer` + `CanvasRenderer`。

结果：1,132.96 kB → **527.23 kB / gzip 180.07 kB**。

这个文件里写了一条纪律，因为按需引入最坑的地方不是报错，而是**不报错**：

> 以后谁要画新的图类型、用到新的组件，必须回来在这里补一行。缺注册的图表只是静默不渲染。

## 2. 运行时：小程序走 node 查询，浏览器走 DOM canvas

`initChart()` 原来第一行就是 `if (typeof wx === 'undefined' || !wx.createSelectorQuery) return`，
所以在浏览器（体验站、H5）里它永远直接返回，页面只剩一块空白画布。改成双运行时：

- 小程序：`wx.createSelectorQuery().select('#dashboard-chart').fields({ node, size })`；
- 浏览器：取模板里的 `ref="chartCanvas"`（`getElementById` 只作兜底，因为单测里组件挂在
  未 attach 的容器上时取不到自身 DOM），按 `clientWidth/clientHeight`（兜底 320×220）与
  `devicePixelRatio` 放大 backing store，并挂 `resize` 监听，`onUnmounted` 时摘掉并 `dispose()`；
- `initChart` 顶部加 `if (chart) return` 保证幂等；`wx` 先抓成局部 `wxApi`
  （`await import` 之后全局 `wx` 可能已被删，裸写会抛 `ReferenceError`）。

还有一个「骨架屏把 canvas 藏起来了」的连锁问题：`onMounted` 时 canvas 还在
`SkeletonLoader` 里，`initChart` 静默返回，之后再没人补。修法：`updateChart()` 发现
`!chart` 时 `nextTick` 里补一次 `initChart()`，另外 `watch(chartCanvas)` 兜住「canvas 出现得比数据晚」。

## 3. 推送：把三条硬编码的 `ws://localhost:8080` 收进一处

CSP 的 `connect-src 'self' wss: https:` 会把一切 `ws://` 拦掉，而 `Dashboard.vue` / `Home.vue`
都写着 `ws://localhost:8080` —— 表现是体验站大屏永远「出错了，请点击重试」，网络面板只有一条
空 `errorText`。新建 `src/utils/wsBase.js`（`normalizeWsBase` / `deriveWsBase` / `buildWsUrl`）：

```
优先级：VITE_WS_BASE_URL  →  由 VITE_API_BASE_URL 推（绝对地址→同 host 的 ws/wss；相对→页面 origin）
                         →  兜底 ws://localhost:8080
剥掉 /api/v1 后缀再拼 /ws/xxx
```

同时 `tools/demo-server.mjs` 在**同一个端口**上实现了极简 WebSocket（`/ws/dashboard`，101 握手，
首帧立即推 + 每 2s 一帧，字段与后端 snapshot 同口径）。同源之后 CSP 不需要放宽。

## 4. 图例：不报错的一块空白

`buildOption()` 里 `legend.data` 用的是 `dashboard.total_recycled`，而 `series[].name` 用的是
`dashboard.volume_series`。名字不一致时 ECharts 既不画图例也不报错，那个位置就是空的。
现在两处共用同一对变量 `volName / co2Name`。

补了守这类问题的用例（`src/tests/Dashboard.test.js`，现 11 例）：

- `legend.data` 里每个名字都必须在 `series[].name` 里能找到；
- 两条线都带 `(kg)` 单位、`animation:false` 仍关着（关动画是为了小程序端低端机不卡）。

## 5. 体验站产物不再带 sourcemap

`build.sourcemap` 原来是写死的 `true`，而体验站产物是直接对外服务的静态站点：
dist 从 1.56 MB 涨到 7.89 MB，多出来的 6 MB 全是 `.map`，等于把源码连同内部注释一起发出去。
改成默认关，需要排线上报错时单次打开：

```powershell
$env:SL_BUILD_SOURCEMAP='1'; npm run build:demo
```

并在 `tools/demo-server.mjs --selftest` 里加了一条断言「体验站产物不带 sourcemap」，
和既有的「不把接口打到外部域名」同一位置、同一口径。

## 验证

| 项 | 值 |
| --- | --- |
| `vendor-charts` | 527.23 kB / gzip 180.07 kB（原 1,132.96 kB / 381.47 kB） |
| `npm run build:demo` | 成功，dist 1.56 MB，`.map` 0 个 |
| C 端 `npx vitest run` | 68 文件 / 777 例全绿 |
| `node tools/demo-server.mjs --selftest` | 全绿（含大屏 WS 同源、无 sourcemap） |
| 云主机 chromium 实测（390×844，dpr=2） | canvas 692×440，墨量 185,084，**顶部图例带 3,939**（修复前 0） |

最后一项是新增的判定方式：图例在 `top:0`、绘图区 `grid.top:36`，所以量 canvas **顶部 22 CSS px**
的墨量就能单独判断「图例到底画没画」，不用靠肉眼。

## 踩坑记录

- **量到的是旧包。** 换 `dist` 的那条命令前面挂了 `pkill -f 'serve.mjs'`，它把自己的 shell 也匹配、
  直接 SIGTERM 掉，后面的 `mv` 从未执行。于是「代码改了、像素没变」，差点又去改代码。
  以后遇到这种不一致，先核对 `index.html` 引用的 chunk 名，再决定改不改代码。
- **`--dump-dom` 输出的行数为 0 / CDP 超时**，在 Windows 本机上大概率是 CPU 被别的进程占满
  （当时 `codearts-agent`、若干 watchdog 进程各占满核），不是页面死循环。换云主机复现即可澄清。
- 一次性替换 import 的脚本把这五个 `.vue` 写成了 1 字节空文件，`git checkout -- <paths>` 逐字还回后
  才 `git rm`。批量改文件的脚本必须能「写坏了还能救」，先确认文件在 git 里是干净的。
