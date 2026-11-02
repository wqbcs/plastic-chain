# 塑链 · R12 第一波（基础体验 + 赛事核心）产品需求文档（PRD）

> 文档类型：简单 PRD（含开源参考总表）· 仅做 PRD 与调研，不含实现代码
> 负责人：许清楚（Product Manager）
> 关联迭代：R12 第一波（6 项：OP-1 / UX-1 / SP-1 / FE-3 / FE-1 / CO-4）
> 关联既有文档：`docs/R12-improvement-research.md`、`docs/R11-team-leaderboard-PRD.md`、`docs/R11-team-leaderboard-ARCHITECTURE.md`、`docs/OPEN_SOURCE_RESEARCH.md`
> 技术栈（不变）：Go/Gin/GORM/MySQL 后端（测试 glebarez/sqlite）· 微信小程序 C 端 `frontend-mini-program/`（Vue3+Vant）· 管理后台 `frontend-mini-component/`（Vue3+Element Plus）· Python FastAPI+YOLOv8 AI 服务 `ai-inference/`（本波不改）
> 强约束（用户）：**禁止重复造轮子**——实现任一功能前必须先找开源参考；§6 对 6 项逐项列出 ≥2 个真实可查的开源项目/博客/API，并说明可复用点与集成风险。

---

## 0. 契约基线（必须与现有后端一致，不重复造轮子）

### 0.1 复用既有模块（R11 已交付，本波直接依赖）

| 既有模块 | 位置 | 本波复用方式 |
|----------|------|--------------|
| `team_service` / `leaderboard_service` | `backend/internal/service/` | SP-1 大屏与 FE-3 通知直接读取团队榜/个人榜聚合结果，不重写聚合 |
| WebSocket Hub | `backend/internal/ws/hub.go`（`gorilla/websocket`，含心跳/广播/`SnapshotProvider`） | SP-1 大屏、FE-3 推送扩展该 Hub（加 room/按 user 定向，见 §5 Q2） |
| 小程序 Vant 组件 / 后台 Element Plus 组件 | `frontend-mini-program/` / `frontend-mini-component/` | 所有新页面沿用既有组件与 `response` 信封、`AuthRequired`/`AdminAuth` 中间件 |
| `CarbonCoefficient` / `RecyclingOrder` / `RecoveryPoint` 模型 | `backend/internal/model/models.go` | 见 0.2 字段契约 |

### 0.2 数据模型契约（既有字段，PRD 不臆造）

- **`RecyclingOrder`**（已具备）：`verify_code`(varchar16)、`verify_code_expires_at`、`status`(PENDING_VERIFY→VERIFIED)、`verified_by`、`recovery_point_id`、`material_type`、`weight_kg`、`carbon_reduction_kg`。→ **FE-1 核验直接复用 `verify_code` 机制与核验状态机**，不新建订单表。
- **`RecoveryPoint`**（已具备）：`manager_user_id`、`current_stock_kg`、`capacity_per_day_kg`、`qr_code_url`、`lat/lng`、`status`。→ **FE-1 库存管理读写 `current_stock_kg`**。
- **`CarbonCoefficient`**（已具备，缺来源字段）：`material_type`、`recycle_reduction_factor`、`transport_emission_factor`、`processing_energy_factor`、`grid_electricity_emission`、`is_active`、`effective_from/to`。→ **CO-4 仅需新增 `source` / `standard_version` / `source_url` 字段**，使因子可追溯，**不破坏现有计算链路**（R11 实测 `carbon_score = weightKg × factor` 由 `recycling_service` 调用）。

### 0.3 本波新增的「端」

| 新增端 | 形态（待 §5 Q1 裁决） | 用途 |
|--------|----------------------|------|
| **核验端（M 端）** | 候选：①独立轻量小程序 ②管理后台子模块 ③C 端「核验员模式」 | FE-1 扫码核验 + 库存 + 异常上报 |
| **实时大屏端** | 独立 Web 页面（Vue3 + ECharts，复用后台同栈）| SP-1 赛事投屏 |
| **WebSocket 服务** | 扩展现有进程内 Hub（加 room）或独立 Centrifugo（待 Q2） | SP-1 滚榜 + FE-3 推送 |

---

## 1. 产品目标

> 五目标彼此正交：G1 是转化入口、G2 是赛事场景、G3 是现场效率、G4 是触达、G5 是合规。

| 编号 | 目标 | 对应需求 | 北极星 / 成功度量 |
|------|------|----------|-------------------|
| **G1** | **降低首投门槛** | OP-1（性能底座）、UX-1 | 新用户 7 日首投率 ≥40%（V2.0 §2.2）；小程序首屏 ≤2s（V2.0 §7.1） |
| **G2** | **赛事实时可视** | SP-1 | 校园/园区赛事可投屏实时滚榜 + 封榜，零现场部署额外服务 |
| **G3** | **核验数字化** | FE-1 | 回收点核验员扫码核验 ≤10s/单；异常上报线上化，积分到账时效 ≤1min |
| **G4** | **实时触达** | FE-3 | 投放成功/核验通过/排行榜变动/赛事开始 4 类事件可订阅推送，触达率可观测 |
| **G5** | **碳核算合规可溯** | CO-4 | 塑料品类碳因子带「来源/标准版本」标注，赛事评审可溯源因子出处 |

---

## 2. 用户故事

- **US1（C 端用户·新用户）**：作为新用户，我要 3 步内完成首次投放（拍照→投递→兑换），并有引导气泡提示，以便快速获得正反馈、不被复杂流程劝退。
- **US2（C 端用户·老用户）**：作为老用户，我要能按事件订阅通知（投放成功/积分到账/榜单变动/赛事开始），并在通知中心查看历史，以便不错过关键动态。
- **US3（核验员）**：作为回收点核验员，我要扫码识别订单/用户并一键核验通过/驳回，并登记库存、上报异常，以便在驿站现场高效处理投递。
- **US4（核验员·库存）**：作为核验员，我要查看本回收点实时库存与容量，并在核验时自动增减库存，以便掌握收运节奏、避免爆仓。
- **US5（管理员·赛事）**：作为运营，我要能配置赛事实时大屏（选榜单维度、设封榜时间），并把大屏投到现场屏幕，以便制造悬念与公信力。
- **US6（管理员·触达）**：作为运营，我要能向指定人群群发站内信/推送（如赛事开始、活动），并查看送达情况，以便做活动运营。
- **US7（管理员·合规）**：作为运营/数据管理员，我要能维护塑料品类 LCA 碳因子并标注来源与标准版本，以便碳减排计算可追溯、满足赛事评审合规。
- **US8（赛事观众）**：作为现场观众，我要看到实时滚动的团队/个人榜单大屏（含封榜悬念），以便感受赛事氛围与排名变化。

---

## 3. 需求池

> 优先级：P0 = 本波必做（OP-1/UX-1/SP-1/FE-3/FE-1）；P1 = 本波次重要（CO-4）。每条均含「涉及端」与「开源参考（≥2，附链接与可复用点）」。

### P0-1 · OP-1 性能与监控体系（P0 · 工作量 M）

| 项 | 内容 |
|----|------|
| 描述 | 小程序前端分包预加载 + 三级缓存（内存/IndexedDB/网络）+ RUM 埋点 + 骨架屏；后端新增 pprof 端点与 Prometheus metrics 端点。 |
| 涉及端 | C 端小程序、后端 |
| 验收标准（可测试） | ① 主包体积 ≤ 2MB 红线，团队榜/商城/溯源拆为独立分包，首屏（首页）LCP ≤2s（web-vitals 实测 `LCP` p75）；② 列表页冷启动先渲染 `wx.setStorageSync` 缓存再后台刷新，断网可看上次数据；③ 列表/详情页骨架屏（`van-skeleton`）占位，请求失败回退错误态+重试（沿用 `OPEN_SOURCE_RESEARCH.md §1/§3`）；④ 后端 `GET /debug/pprof`（仅内网）与 `GET /metrics`（Prometheus 格式）可访问，暴露 QPS/耗时/goroutine 等指标；⑤ 前端异常经 aegis-mp-sdk 全量上报。 |
| 开源参考 | ① **web-vitals**（https://github.com/GoogleChrome/web-vitals，Apache-2.0）：`onLCP/onCLS/onINP` 采集真实用户核心指标，对齐 V2.0 §7.1 首屏 ≤2s。② **腾讯云 aegis-mp-sdk**（https://cloud.tencent.com/document/product/248/87245，商业 SaaS/免费额度）：小程序 RUM 性能/接口测速/异常上报，零自建。③ **分包+三级缓存模式**（https://www.whbaitui.com/news/2889.html，博客）：分包加载、内存→本地→云三级缓存、长列表 recycle。④ **Vant `van-skeleton`**（小程序原生骨架组件，零依赖）：列表/详情首屏占位。⑤ **Prometheus + Grafana**（https://github.com/prometheus/client_golang Apache-2.0 / https://github.com/grafana/grafana AGPL-3.0）：后端 metrics 端点 + 看板。 |

### P0-2 · UX-1 新手引导 3 步（P0 · 工作量 S）

| 项 | 内容 |
|----|------|
| 描述 | 首次用户从注册到完成第一次投放 ≤3 步（AI 拍照→投递→兑换），引导气泡 + 进度指示；首屏高亮「一键回收」主按钮。 |
| 涉及端 | C 端小程序（后台配置引导文案可复用同样模式） |
| 验收标准（可测试） | ① 新用户首次进入走 3 步引导（步骤可读 `SysConfig` 配置），第 3 步结束即完成一次投放；② 引导完成状态写入本地 + 后端标记（`User` 或 `SysConfig` 标记 `onboarded`），二次进入不再弹；③ 首屏「一键回收」按钮置顶高亮（V2.0 §5.1.1）；④ 引导流程可中断/跳过，不阻断主流程。 |
| 开源参考 | ① **driver.js**（https://github.com/kamranahmedse/driver.js，MIT，25.8k★）：产品引导/高亮/分步，框架无关（网页/后台端直接复用）。② **vue3-tour**（https://github.com/alexandreDavid/vue3-tour，MIT）：Vue3 SPA 步骤引导（`v-tour` + steps 数组），后台端同栈。③ **intro.js**（https://github.com/usablica/intro.js，AGPL-3.0，商用需授权）：引导范式参考（注意授权，仅借鉴交互，**不直接依赖**）。④ **3-5-7 原则**（https://hb.zx.zbj.com/baike/19399.html，博客）：3 秒授权/5 步核心流程/7 天记忆，定量化首投转化依据。 |

### P0-3 · SP-1 赛事实时大屏（P0 · 工作量 M）

| 项 | 内容 |
|----|------|
| 描述 | 赛事/排行榜实时大屏：WebSocket 滚榜 + 封榜（freeze）机制 + ECharts 可视化，适合校园/园区赛事投屏；复用 R11 团队榜/个人榜数据。 |
| 涉及端 | 实时大屏端（Web）、后端、管理后台（配置） |
| 验收标准（可测试） | ① 大屏打开即建立 WebSocket，周期性（默认 3s，心跳退避）收到榜单快照，排名变化有平滑过渡；② 封榜开关开启后，新提交标记 FROZEN、不影响公开排名（借鉴 `hydro-realboard` 双阶段逻辑），封榜时间可后台配置；③ 图表含团队 Top10 柱状/个人榜滚动列表 + 实时碳减排总量数字卡；④ 沿用 `OPEN_SOURCE_RESEARCH.md §4` 工程化约束：`animation:false`、`sampling:'lttb'`、心跳指数退避、内存水位降级防 OOM；⑤ 断线自动重连（1s→2s→4s…退避），不雪崩。 |
| 开源参考 | ① **Apache ECharts**（https://github.com/apache/echarts，Apache-2.0）：大屏可视化主库。② **vue-echarts**（https://github.com/ecomfe/vue-echarts，MIT）：Vue3 封装，后台/大屏同栈复用。③ **hydro-realboard**（https://github.com/HandsomeRun/hydro-realboard，AGPL-3.0）：实时滚榜 + 封榜（freeze）+ 双阶段提交范式（**仅借鉴逻辑，不引入其源码**，AGPL 商用风险见 §6）。④ **Centrifugo**（https://github.com/centrifugal/centrifugo，Apache-2.0）：可选实时消息中间件（规模化时替代进程内 Hub，见 §5 Q2）。⑤ **gorilla/websocket**（https://github.com/gorilla/websocket，BSD-2-Clause）：后端 WS（已用于 `ws/hub.go`）。 |

### P0-4 · FE-3 消息通知中心（P0 · 工作量 M）

| 项 | 内容 |
|----|------|
| 描述 | 站内信 + WebSocket 实时推送；用户可按事件订阅（投放成功/排行榜变动/赛事开始/核验通过）；管理后台可群发。 |
| 涉及端 | C 端小程序、后端、管理后台 |
| 验收标准（可测试） | ① 新增通知实体（标题/正文/类型/关联 ID/已读），C 端有「通知中心」页（列表+未读红点+已读/全部已读）；② 4 类事件（投放成功、积分到账、榜单变动、赛事开始）触发后端推送，登录用户经 WS 实时收到，未在线则落站内信、下次进入拉取；③ 用户可在设置页开关订阅类型；④ 管理后台可圈选人群（按角色/团队/全员）群发，并显示送达/已读统计；⑤ 沿用现有 `ws/hub.go`（扩展按 `user_id` 定向，见 Q2），不另起消息服务。 |
| 开源参考 | ① **NATS**（https://github.com/nats-io/nats-server，Apache-2.0，CNCF）：Pub/Sub 消息总线，事件→主题→订阅者模型，未来规模化解耦用。② **Redis Pub/Sub**（https://redis.io，BSD-3）：轻量发布订阅（若引入 Redis 缓存层可顺带复用）。③ **gorilla/websocket / 现有 ws hub**：实时推送通道（零新依赖）。④ **OASIS**（https://github.com/isuru89/oasis）：事件驱动「事件→规则→奖励」通知模型参考。⑤ **Centrifugo**（同上）：用户定向频道（user-limited channel）开箱即用。 |

### P0-5 · FE-1 M 端核验（P0 · 工作量 L）

| 项 | 内容 |
|----|------|
| 描述 | 回收点核验员用的扫码核验（扫码识别订单/用户）+ 库存管理 + 异常上报；管理后台配套审核页。复用 `RecyclingOrder.verify_code` 与核验状态机。 |
| 涉及端 | 核验端（待 §5 Q1 裁决形态）、后端、管理后台（审核） |
| 验收标准（可测试） | ① 核验员扫码（订单码/用户码）→ 后端解析 `verify_code`，返回订单与用户信息，一键「通过/驳回（填原因）」；② 核验通过即时更新 `RecyclingOrder.status=VERIFIED`、`verified_by`、`verified_at`，并触发积分到账 + FE-3 推送；③ 库存管理：核验时按 `weight_kg`/`material_type` 增减 `RecoveryPoint.current_stock_kg`，展示容量水位；④ 异常上报：污损/错投/纠纷等类型，写入订单 `notes` 或异常表，后台可审核；⑤ 管理后台「核验审核页」列出待审异常，支持通过/驳回。 |
| 开源参考 | ① **WasteWise**（https://github.com/yashgargdev/WasteWise，GPL-3.0）：用户门户 + Machine Interface 双应用范式，扫码计重实时加分（**仅借鉴交互，GPL 不引入源码**）。② **微信小程序扫码 API `wx.scanCode`**（https://developers.weixin.qq.com/miniprogram/dev/api/device/scan/wx.scanCode.html，官方）：C 端/核验端原生扫码入口。③ **jsQR**（https://github.com/cozmo/jsQR，Apache-2.0）：纯前端扫码（核验端若为 Web/H5 形态时，摄像头→ImageData→解析）。④ **ZXing**（https://github.com/zxing/zxing，Apache-2.0）：扫码解码库（多端备选）。⑤ **StarsBlocks**（https://github.com/StarsBlocks/starsblocks）：NFC+QR 识别 + 市政实时看板范式（核验+看板一体化参考）。 |

### P1-1 · CO-4 天工 LCA 系数（P1 · 工作量 M）

| 项 | 内容 |
|----|------|
| 描述 | 为塑料品类接入 LCA 碳排因子「来源/标准版本」字段，对接公开 LCA 数据库/天工 TIDAS 思路，使碳减排计算可追溯因子来源（非仅写死常量）。 |
| 涉及端 | 后端、管理后台 |
| 验收标准（可测试） | ① `CarbonCoefficient` 新增 `source`(如 `TIANGONG`/`IPCC`/`BUILTIN`)、`standard_version`、`source_url` 字段，旧数据默认 `BUILTIN` 不破坏计算；② 管理后台「碳因子管理」页可编辑因子并标注来源，列表展示来源徽标；③ 碳减排计算（`recycling_service`）优先使用带 `source` 的因子，结果可反向查询「本次减排用了哪个因子、哪个标准版本」；④ 提供天工 LCA 因子导入模板（CSV/JSON），支持运营定期同步（而非联网实时拉取，见 Q3）；⑤ 系数仍热更新（不破坏 R11 配置驱动架构）。 |
| 开源参考 | ① **天工 TIDAS LCA**（https://github.com/tiangong-lca · https://tidas.tiangong.earth/，开源免费）：中国 LCA 开源体系，兼容 ILCD/eILCD，因子可追溯——**本次因子来源字段的对齐标杆**。② **openLCA**（https://www.openlca.org/，开源）：LCA 软件 + 因子管理范式，天工官方推荐搭配。③ **carbonify**（https://github.com/TheoLvs/carbonify）：Base Carbone 数据接入示例。④ **lcaac**（https://github.com/kleis-technology/lcaac）：LCA as Code，因子即代码可版本化。⑤ **IPCC 排放因子库**（https://www.ipcc-nggip.iges.or.jp/，公开）：权威排放因子来源，作为 `source=IPCC` 基准。 |

---

## 4. UI 设计稿

> 重点：SP-1 大屏、FE-3 通知中心、FE-1 核验流程。布局用 ASCII；数据流用 Mermaid。

### 4.1 C 端小程序

**① 新手引导（UX-1，P0-2）** — 首次进入 3 步气泡引导：
```
┌─────────────────────────────────────┐
│  [引导气泡①]  “点这里一键回收”  → 高亮「+ 一键回收」 │
│  [引导气泡②]  “拍张照，AI 识别材质”                        │
│  [引导气泡③]  “投到回收点，扫码完成首投 🎉”               │
│  进度：●──●──●  (3/3)  [跳过]                              │
└─────────────────────────────────────┘
```

**② 通知中心（FE-3，P0-4）** — 我的页入口 `van-tabbar` 消息 icon 带未读红点：
```
┌─────────────────────────────────────┐
│ <van-nav-bar title="通知">  [全部已读] │
│ <van-tabs> [全部][投放][榜单][赛事]    │  ← 订阅类型筛选
│ <van-list>                            │
│  ● 投放成功  您本次回收 1.2kg ♻️ +12分 │
│  ● 榜单变动  您所在团队升至第 2 名 ▲   │
│  ○ 赛事开始  校园碳中和挑战赛今日开赛  │
│ </van-list>  <van-empty v-if="!list"> │
└─────────────────────────────────────┘
```

### 4.2 管理后台（Element Plus）

**① 碳因子管理（CO-4，P1-1）**：`frontend-mini-component/src/views/CarbonFactor.vue`
```
┌──────────────────────────────────────────────┐
│ 碳因子管理  [+ 新增] [导入天工LCA] [导出]        │
│ <el-table>                                      │
│ | 材质 | 减排因子 | 来源 | 标准版本 | 生效 | 操作 | │
│ | PET  | 2.52    | TIANGONG | v0.2 | ✓ |编辑| │
│ | PP   | 2.10    | IPCC     | 2019 | ✓ |编辑| │
│ | 默认 | 2.52    | BUILTIN  | -    | ✓ |编辑| │
│ </el-table>  <el-tag>来源徽标</el-tag>           │
└──────────────────────────────────────────────┘
```

**② 通知群发 + 大屏配置（FE-3 / SP-1）**：新增「消息群发」「赛事大屏」菜单
```
群发：<el-form> 标题/正文 + 人群(<el-select>全员/角色/团队) + [发送] → 送达统计
大屏：选择榜单维度(团队/个人) + 封榜时间<el-time-picker> + [生成投屏链接]
```

### 4.3 核验端（FE-1，P0-5）— 形态待 §5 Q1

**扫码核验流程（Mermaid）**：
```mermaid
flowchart TD
    A[核验员打开核验端] --> B[扫码 wx.scanCode / jsQR]
    B --> C{解析 verify_code}
    C -->|成功| D[展示订单+用户信息<br/>材质/重量/碳量]
    C -->|失败/过期| E[提示：码无效或已过期]
    D --> F[一键 通过 / 驳回填因]
    F -->|通过| G[status=VERIFIED<br/>verified_by/at 写入<br/>积分到账+FE-3推送]
    F -->|驳回| H[写 notes/异常表<br/>后台待审]
    G --> I[库存 current_stock_kg ± weight]
    H --> I
    I --> J[返回待核列表]
```

**核验端主页（ASCII，若为独立小程序/C端管理员模式）**：
```
┌─────────────────────────────────────┐
│ 回收点：XX驿站  库存 86/100kg ▮▮▮▯▯ │
│ [📷 扫码核验]  [➕ 库存登记]           │
│ ── 待核验/异常 ──                      │
│ 订单 #1024  PET 1.2kg  [通过][驳回]   │
│ 异常：污损上报 待审 [查看]             │
└─────────────────────────────────────┘
```

### 4.4 实时大屏（SP-1，P0-3）

**布局（投屏 16:9）**：
```
┌──────────────────────────────────────────────────────┐
│  塑链 · 校园碳中和挑战赛 实时榜    [封榜中·FROZEN]  ⏱ 倒计时 │
├───────────────────────┬──────────────────────────────┤
│  团队 Top10（ECharts 柱状，animation:false）            │ 实时碳减排总量       │
│  #1 环保先锋社 2100kg ▓▓▓▓▓▓▓▓▓▓                      │ 数字卡 +1234.5 kg   │
│  #2 绿动宿舍  1650kg ▓▓▓▓▓▓▓▓                         │ 参与人数 1,280      │
│  #3 计算机2301 ▓▓▓▓▓▓▓                               │ 个人榜滚动列表       │
│  ...（lttb 降采样，平滑过渡）                          │ （WebSocket 推送）  │
└───────────────────────┴──────────────────────────────┘
```

**大屏数据流（Mermaid）**：
```mermaid
flowchart LR
    SVC[team_service/leaderboard_service<br/>聚合榜单] --> HUB[ws Hub<br/>SnapshotProvider]
    EVT[事件: 核验通过/新订单] --> HUB
    HUB -->|WebSocket 3s 心跳退避| SCR[大屏 ECharts]
    ADMIN[后台封榜开关] -->|freeze 标志| HUB
    HUB -->|FROZEN 新提交不计公开排名| SCR
```

---

## 5. 待确认问题（决策版 + 建议结论）

| # | 问题 | 建议结论（推荐方案） |
|---|------|----------------------|
| **Q1** | **核验端形态**：独立轻量小程序 / 管理后台子模块 / C 端「核验员模式」？ | 推荐 **C 端「核验员模式」+ 后台审核页**：复用现有小程序登录与 `wx.scanCode`，不新增小程序账号体系；独立小程序需额外类目资质。若核验员非微信用户，则降级为后台子模块。（待架构师/主理人裁决） |
| **Q2** | **WebSocket 服务部署形态**：扩展进程内 Hub 加 room / 独立 Centrifugo？通知是否需 per-user 定向？ | 推荐 **扩展现有进程内 Hub（`ws/hub.go`）加 room（按 `user_id`/榜单维度）**，零新依赖，延续 R11「无新依赖」原则；Centrifugo 仅作为 >1 实例/万级连接时的备选。FE-3 通知需 per-user 定向（room=`user:{id}`），SP-1 大屏用广播 room。 |
| **Q3** | **LCA 系数数据来源**：天工联网实时拉取 / 定期同步 / 运营手动录入？ | 推荐 **运营手动录入 + 天工 LCA 定期（如季度）同步导入**（CSV/JSON 模板），**不联网实时拉取**——避免外部依赖与合规风险；因子来源字段 (`source`) 落地即可溯源。实时拉取留作后续。 |
| **Q4** | **微信订阅消息**：FE-3 是否走微信 `subscribeMessage` 模板（需小程序类目+模板申请）？ | 站内信 + WS 实时推送本波必做；**微信订阅消息作 P2 增强**（需类目资质与用户授权，待运营确认模板）。WS 推送覆盖在线场景，离线靠站内信。 |
| **Q5** | **封榜触发权限与归属**：谁可封榜？后台配置还是大屏本地开关？ | 推荐 **管理后台配置封榜时间与开关**（运营可控、可审计），大屏仅展示 FROZEN 状态，不暴露操作入口，避免现场误操作。 |
| **Q6** | **分包/三级缓存对发布流程的影响**：主包体积红线与现有 CI 是否兼容？ | 推荐沿用既有分包策略，新增分包（大屏/通知独立包）不进主包；CI 增加主包体积卡点（≤2MB）。骨架屏/缓存为前端改造，不触后端。 |

---

## 6. 开源参考总表（逐项 ≥2，真实可查）

> 原则（延续 `OPEN_SOURCE_RESEARCH.md`）：不重复造轮子、按最顶配落地。**许可证红线**：AGPL-3.0（hydro-realboard、intro.js、Grafana、UNDP）/ GPL-3.0（WasteWise）**仅借鉴思路与交互，不直接将其源码作为本项目依赖**（商用/网络分发需开源或购授权）；其余均为宽松许可证（MIT/Apache-2.0/BSD），可安全引入。

| 开源项目 / 资料 | URL | 许可证 | 可复用组件 / 模式 | 落地项 | 集成风险 |
|----------------|-----|--------|-------------------|--------|----------|
| **web-vitals** | https://github.com/GoogleChrome/web-vitals | Apache-2.0 | `onLCP/onCLS/onINP/onFCP` 真实用户核心指标采集 | OP-1 | 低；小程序端需适配（web-vitals 面向 Web，小程序用 aegis 或自采等效指标） |
| **腾讯云 aegis-mp-sdk** | https://cloud.tencent.com/document/product/248/87245 | 商业 SaaS（免费额度） | 小程序 RUM 性能/接口测速/异常全量上报 | OP-1 | 低；需接入 SDK Key，数据出公网（合规评估） |
| **分包+三级缓存模式** | https://www.whbaitui.com/news/2889.html | 博客 | 分包加载、内存→本地→云三级缓存、长列表 recycle | OP-1 | 低；模式借鉴 |
| **Vant `van-skeleton`** | https://vant-ui.github.io/ | MIT | 小程序原生骨架屏组件 | OP-1 | 低；零依赖 |
| **Prometheus + Grafana** | https://github.com/prometheus/client_golang · https://github.com/grafana/grafana | Apache-2.0 / AGPL-3.0 | 后端 `/metrics` 端点 + 看板 | OP-1 | 中；Grafana AGPL 仅自托管看板不触发商用授权；需部署监控栈 |
| **driver.js** | https://github.com/kamranahmedse/driver.js | MIT | 产品引导/高亮/分步（框架无关） | UX-1 | 低；网页/后台端直接复用 |
| **vue3-tour** | https://github.com/alexandreDavid/vue3-tour | MIT | Vue3 `v-tour` 步骤引导 | UX-1 | 低；后台/Vue 同栈 |
| **intro.js** | https://github.com/usablica/intro.js | AGPL-3.0（商用授权） | 引导范式 | UX-1 | 高；AGPL 商用需购授权，**仅借鉴交互** |
| **gorilla/websocket** | https://github.com/gorilla/websocket | BSD-2-Clause | Go WebSocket（已用于 `ws/hub.go`） | SP-1 / FE-3 | 低；已依赖 |
| **Apache ECharts** | https://github.com/apache/echarts | Apache-2.0 | 大屏可视化主库 | SP-1 | 低 |
| **vue-echarts** | https://github.com/ecomfe/vue-echarts | MIT | Vue3 ECharts 封装 | SP-1 | 低；后台/大屏同栈 |
| **hydro-realboard** | https://github.com/HandsomeRun/hydro-realboard | AGPL-3.0 | 实时滚榜 + 封榜(freeze) + 双阶段提交 | SP-1 | 高（AGPL）；**仅借鉴封榜逻辑**，不引入源码 |
| **Centrifugo** | https://github.com/centrifugal/centrifugo | Apache-2.0 | 实时消息中间件（user-limited channel） | SP-1 / FE-3 | 中；引入需独立部署新服务，本波优先进程内 Hub |
| **NATS** | https://github.com/nats-io/nats-server | Apache-2.0 | Pub/Sub 事件总线（CNCF） | FE-3 | 中；需部署新服务，规模化备选 |
| **Redis Pub/Sub** | https://redis.io | BSD-3 | 轻量发布订阅 | FE-3 | 中；需引入 Redis |
| **OASIS** | https://github.com/isuru89/oasis | — | 事件驱动「事件→规则→奖励」模型 | FE-3 | 低；思路借鉴 |
| **WasteWise** | https://github.com/yashgargdev/WasteWise | GPL-3.0 | 用户门户+Machine Interface 扫码计重范式 | FE-1 | 高（GPL）；**仅借鉴交互**，不引入源码 |
| **微信小程序 `wx.scanCode`** | https://developers.weixin.qq.com/miniprogram/dev/api/device/scan/wx.scanCode.html | 官方 API | 原生扫码入口 | FE-1 | 低；需小程序相机权限 |
| **jsQR** | https://github.com/cozmo/jsQR | Apache-2.0 | 纯前端扫码（摄像头→ImageData→解析） | FE-1 | 低；核验端 Web/H5 形态可用 |
| **ZXing** | https://github.com/zxing/zxing | Apache-2.0 | 扫码解码库（多端备选） | FE-1 | 低 |
| **StarsBlocks** | https://github.com/StarsBlocks/starsblocks | — | NFC+QR 识别 + 市政看板范式 | FE-1 / SP-1 | 低；思路借鉴 |
| **天工 TIDAS LCA** | https://github.com/tiangong-lca · https://tidas.tiangong.earth/ | 开源免费 | 中国 LCA 开源体系，因子可追溯，兼容 ILCD/eILCD | CO-4 | 低；数据开放；接入为数据导入，非代码依赖 |
| **openLCA** | https://www.openlca.org/ | 开源 | LCA 软件 + 因子管理范式 | CO-4 | 低；天工官方推荐搭配 |
| **carbonify** | https://github.com/TheoLvs/carbonify | — | Base Carbone 数据接入示例 | CO-4 | 低；思路借鉴 |
| **lcaac** | https://github.com/kleis-technology/lcaac | — | LCA as Code，因子即代码可版本化 | CO-4 | 低；思路借鉴 |
| **IPCC 排放因子库** | https://www.ipcc-nggip.iges.or.jp/ | 公开 | 权威排放因子（source=IPCC 基准） | CO-4 | 低；数据引用 |

> **许可证处置小结**：可安全引入（MIT/Apache-2.0/BSD）——web-vitals、aegis(服务)、driver.js、vue3-tour、gorilla/websocket、ECharts、vue-echarts、Centrifugo、NATS、Redis、jsQR、ZXing、天工/openLCA(数据)。**仅借鉴不依赖**（AGPL/GPL）——hydro-realboard、intro.js、Grafana(自托管看板 OK)、WasteWise、UNDP Carbon Registry（如后续用）。所有模块均有开源范式可印证，满足「禁止重复造轮子」强约束。

---

## 附录 · 第一波 6 项一句话定义

| 编号 | 维度 | 一句话定义 |
|------|------|------------|
| P0-1 | OP-1 | 小程序分包+三级缓存+骨架屏+RUM 埋点，后端 pprof/Prometheus 指标，守住首屏 ≤2s。 |
| P0-2 | UX-1 | 新用户 3 步引导（拍照→投递→兑换）+ 气泡进度，把首投门槛压到最低。 |
| P0-3 | SP-1 | 赛事实时滚榜大屏，WebSocket+ECharts+封榜机制，校园/园区可投屏。 |
| P0-4 | FE-3 | 站内信+WebSocket 推送通知中心，4 类事件可订阅，后台可群发。 |
| P0-5 | FE-1 | 核验员扫码核验+库存管理+异常上报，复用 `verify_code`，积分到账即时化。 |
| P1-1 | CO-4 | 碳因子加「来源/标准版本」字段，对齐天工 LCA，让减排计算可追溯。 |

*© 塑链项目团队 · R12 第一波 PRD（研究/产品视角产出，不含实现代码）。所有开源证据均经联网核实（2026-08-01）。*
