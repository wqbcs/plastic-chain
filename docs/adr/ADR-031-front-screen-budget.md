# ADR-031 首屏预算：不需要的东西不下载

- 状态：已采纳
- 日期：2026-12-27
- 关联：Round 20 §10、`docs/plans/round20-refocus-and-repo-tidy-2026-12-26.md`、ADR-030（附近地图渲染）

## 1. 问题

PRD Q2 给 C 端首屏定了 1s 预算。实测地图页首屏要下 **~1909KB JS**，其中 1099KB 是 ECharts——而地图页根本不画任何图表。

追下去是两个独立的错误，都属同一类：**把「某些页面才需要的东西」放进了「所有页面都要走的路径」**。

1. `Dashboard.vue` 顶部静态 `import * as echarts`。ECharts 因此被 Rollup 归到 `sub-social` 的静态依赖，而 `sub-social` 又被入口预加载——图表库就这么挂进了每个页面的首屏。可 `initChart()` 的第一行是 `if (typeof wx === 'undefined' || !wx.createSelectorQuery) return`：H5 端永远不会用到它。
2. `i18n.js` 把 zh-CN / en-US / ja-JP / ko-KR 四份词典（合计 ~213KB）写成同一个字面量。任何一个用户都为自己看不懂的三种语言付流量。

## 2. 决策

**按「执行路径是否真的会用到」决定加载时机，而不是按「模块是否同属一个功能」打包。**

具体三条：

1. **运行时才会用到的重依赖，走动态 `import()`。** ECharts 改为 `initChart()` 内 `await import('echarts')`；失败落 `captureError(phase:'loadEcharts')`，不吞异常。同时在 `manualChunks` 里把 `echarts|zrender` 显式拆成 `vendor-charts`（默认会落进通用 `vendor` 并被入口预加载），并用 `trimIndexPreload` 兜底剔除 `index.html` 里残留的图表库预载行。
2. **词典按语言懒加载，默认语言同步。** 词条拆到 `src/locale/messages/<code>.js`（纯数据，不做逻辑）；zh-CN 静态引入随首屏，其余走 `LOCALE_LOADERS`。`ensureLocale(code)` 取词条，`setLocale(locale)` 先取词条再切当前语言——切换过程中宁可短暂维持旧语言，也不让用户看到一堆键名。
3. **共享逻辑显式归 `shared`，但可懒加载资源要豁免。** `manualChunks` 把 `src/{utils,api,composables,store,locale,config}` 归到 `shared`，避免 Rollup 把共用模块塞进某个页面 chunk（实测过 `MapNearby` 因此连带 31KB 的 AI 识别页）。**但 `locale/messages/` 必须豁免**：第一版把整个 `locale` 都归进 `shared`，动态 `import('./messages/en-US')` 退化成了同包引用，懒加载当场失效。

## 3. 顺带修掉的一个既有 UX bug

`installI18n` 过去无条件用系统语言覆盖缓存里的选择：用户手动选了英文，刷新一次又回中文。现在优先级是 **用户显式选择 > 系统语言 > 默认语言**；只有缓存里没有有效选择时才做系统语言探测。

## 4. 一致性与并发

- `setLocale` 是异步的（要等词典回来），因此加了**切换序号**：先发起的请求若晚于后发起的返回，直接作废。连点语言切换、或「插件自动探测」与「用户选择」撞车时，都不会被慢请求拽回旧语言。
- `t()` 会读一次 `dictTick`：词典异步装载完成后自增，正在渲染的组件因此重新取词条，不会停在回退文案上。
- 词条缺失时 `translate()` 回退默认语言而不是抛键名——少一份词典不该让界面变成 `mapNearby.accepts`。

## 5. 代价与边界

- 非中文用户切语言时多一次额外请求（en-US 37KB / ja-JP 45KB / ko-KR 41.4KB）。这是用「一次小请求」换「所有人每次都下 3 份」。
- 首屏会先以默认语言渲染，再切到用户语言。这是懒加载的固有代价，用「切语言前先把词典取回」把它限制在首帧之内。
- `shared` 目前 91.6KB（主要是 zh-CN 词典 + utils）。若继续增长，下一步是把 `locale` 再拆细，而不是把词典塞回入口。

## 6. 实测

| 指标 | 优化前 | 优化后（中文用户） | 优化后（英文用户） |
| --- | --- | --- | --- |
| 地图页首屏 JS | ~1909 KB | 653 KB | 690 KB |
| 首屏下载图表库 | 是（1099 KB） | 否 | 否 |
| 首屏下载他语词典 | 是（3 份） | 否 | 否（只下 en-US） |
| DCL（localhost） | 481 ms | 402 ms | 402 ms |

口径：localhost 实测，不含 RTT 与带宽，**不能替代真实 3G 数字**；与网络无关的硬指标是首屏 JS 体积下降 66%。3G 补测仍是未完成项，已记入 Round 20 下一轮入口。

## 7. 复核点

1. 新增重型依赖（地图瓦片、图表、编辑器）时，先问「这个页面的执行路径会走到吗」，会走到才允许静态引入。
2. 任何 `manualChunks` 规则都要复核「会不会把动态 import 拉回静态链」——`locale/messages` 那次翻车就是模板。
3. i18n 门禁 `scripts/check_i18n_keys.mjs` 已改为直接读 `locale/messages/`，新增语言必须同时补 `LOCALE_LOADERS` 与 `LOCALES`，否则切过去会静默回退默认语言。
