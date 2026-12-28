# 后台按需装配与产物体积：Element Plus + ECharts 双线收紧

日期：2026-12-27　范围：`frontend-mini-component/`（运营后台）、`scripts/`、CI

## 一、为什么动

后台首屏（`index.html` 同步引用的资源）长期停在 **~1.43MB / gzip ~406KB**，其中两个 1MB 级 chunk 反复出现：

| 现象 | 真实原因 |
| --- | --- |
| `index-*.js` 1,011.30 kB，且 hash 在多次业务改动后**始终不变** | `import * as echarts from 'echarts'`（整包） |
| 另一个 1MB 级 chunk、CSS 300KB 级 | `app.use(ElementPlus)` + `element-plus/dist/index.css`（整包） |

后台只画「一条折线 + 两根柱」，只用到 39 种 `el-*` 组件。整包意味着绝大多数用户永远用不到的代码被下载、解析、执行。

## 二、做了什么

### 1. Element Plus：显式登记，而不是官方自动解析

先试官方方案 `unplugin-vue-components` + `unplugin-auto-import`，**本机连续两次安装失败**（`Failed to create symlink … os error 2`，Windows 建不了软链）。放弃自动解析，改成手写登记：

- `src/element.js`：具名引入 39 个组件 → `REGISTERED_COMPONENTS`，`ElLoading` 走 `REGISTERED_DIRECTIVES`，导出 `installElement(app)`。
- `src/elementStyles.js`：逐个 `import 'element-plus/theme-chalk/el-xxx.css'`（约 45 个，含 `el-overlay`/`el-popper`/`el-message`/`el-loading`/`el-scrollbar`），不再引 `dist/index.css`。
- `src/main.js`：去掉 `import ElementPlus` 与整包 CSS，改 `installElement(app)`。
- `App.vue`：`<el-config-provider :locale="zhCn">` 承接语言包（原先由整包 `app.use(ElementPlus, { locale })` 提供）。

**为什么选显式登记**：它把「用了哪些组件」变成可读、可 diff、可门禁的文件。官方 unplugin 的解析结果藏在构建期，漏组件只会在运行期表现为「某个页面空白」，无从 review。

### 2. ECharts：从 `echarts/core` 自装配

对照实验暴露了真凶：把 `element.js` 临时裁到只剩 3 个组件再 build，**那个 1,011.30 kB 的 chunk 体积与 hash 完全不变** —— 说明 EP 早就被摇掉了，1MB 是 ECharts。

- 新增 `src/utils/echartsCore.ts`：只 `use()` `LineChart` / `BarChart` / `Grid` / `Tooltip` / `Legend` / `Title` / `CanvasRenderer`。
- `composables/useECharts.ts` 与 `views/BigScreenView.vue` 改为从该文件取 `echarts`；`EChartsOption` 仍 `import type` 自整包（类型不进产物，配置文件提示不缩水）。

## 三、数字

| 指标 | 改造前 | 改造后 | 变化 |
| --- | --- | --- | --- |
| dist 总量 | 2.51 MB | **1.52 MB** | −39% |
| 首屏（同步引用） | ~1.43 MB / gzip ~406 KB | **931.9 KB / gzip 271.8 KB** | −35% / −33% |
| 最大 chunk | 1,011.30 KB（echarts 整包） | **717.0 KB / gzip 244.1 KB**（EP + 业务） | 少一个 1MB 级 chunk |
| CSS | 整包 300KB 级 | 214.9 KB / gzip 27.8 KB | 只带用到的组件样式 |

CI 的后台首屏预算随之从 1500KB / 430KB **收紧到 1050KB / 340KB**（余量够加一两个组件或一种新图表，不够把整包塞回来）。

## 四、两道新门禁（都已入 CI 或在文档外可跑）

### `scripts/check_admin_bundle.mjs`（入 CI，带 `--selftest`）

1. 源码扫描：除 `import type` 外，任何 `from 'echarts'` 整包引入判红 —— 这条规则用 7 条样本自证（`--selftest`），防止门禁自己坏掉没人知道。
2. 产物预算：单 chunk raw ≤900KB / gzip ≤280KB、全部 JS gzip ≤500KB、dist ≤2.0MB。

### `scripts/check_admin_visual.mjs`（手动，需后端 + dist 静态服务）

漏引一个 `theme-chalk` css **不会报错**：`el-table` 仍是表格，只是没有行分隔线；`el-button` 仍是按钮，只是没有内边距。单测与 `vue-tsc` 都看不见。这个脚本用真实 Chrome 读**计算样式**：

- `.el-table td` 必须有 1px 分隔线，`.el-table th` 字重必须是 600（浏览器默认是 700，能区分「样式到了」与「样式没到」）；
- 页面有 canvas 时必须**有墨**（读 alpha 通道非零像素数）。ECharts 漏登记图表类型时 canvas 照样存在、只是全透明，只查元素存在抓不到；
- 任一项不过即红，并把截图落到临时目录。

当前跑 5 页（`/dashboard`、`/users`、`/orders`、`/recovery-points`、`/bigscreen`）全绿：折线 61,316 墨点、大屏柱状 608 墨点。

## 五、踩过的坑（写下来省下一次）

1. **误判 1MB chunk 是 Element Plus**：只靠「体积变小了没」判断是否真按需不可靠，用「裁到 3 个组件再 build」的对照实验才定位到 ECharts。
2. **门禁自己写错**：`kebabFromComponent` 多拼一个 `el-` 前缀，产出 `el--alert.css` 把 39 项全判成「漏引样式」；修正为 `'el' + name.slice(2)`。
3. **注释被当成代码**：`elementStyles.js` 注释里解释「为什么不引 `element-plus/dist/index.css`」被判成真引用；改成只匹配 `import '…'` 语句。
4. **规则过严**：一开始要求所有 `element-plus` 具名引入都集中在 `element.js`，但 `ElMessage`/`ElMessageBox` 是函数式服务，本来就得在用到的文件里 import —— 已收窄为只拦 echarts 整包。
5. **中文路径**：脚本里用 `new URL(import.meta.url).pathname` 会拿到 `%E5%A1%91%E9%93%BE`，必须 `fileURLToPath`。
6. **EP 表格没有外框**：`.el-table` 的 `border-top-width` 本来就是 0（行分隔线画在 `td` 上），第一版断言把正常页面判成「样式没引」。
7. **`<el-icon><Xxx /></el-icon>` 写在注释里**会被 `check_ep_icons.mjs` 当成图标名 `Xxx` 报错 —— 注释里不要写真实标签形态。

## 六、维护纪律

- 新增 `el-*` 组件：必须同时进 `element.js` 与 `elementStyles.js`，`check_ep_tags.mjs` 会拦。
- 新增图表类型（饼/漏斗/仪表盘…）：必须回 `src/utils/echartsCore.ts` 补一行 `use()`，否则运行期只报一句「Series xxx is not exists」，整块空白；`check_admin_visual.mjs` 的「canvas 有墨」就是为这一刻准备的。
- 不要再引入 `unplugin-*` 自动解析（本机装不上）；如换机器装得上，也要保留 `element.js` 的显式清单作为可 review 的真实来源。
