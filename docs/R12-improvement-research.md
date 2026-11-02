# 塑链 · R12+ 迭代改进清单与开源调研（研究模式）

> 文档类型：改进研究 / 开源调研（仅研究，不写实现代码）
> 负责人：许清楚（Product Manager）
> 关联迭代：R12 及更远（在 R11 团队排行榜、R8 管理后台、R10 看板之后）
> 技术栈：Go/Gin/GORM/MySQL 后端 · Vue3+Vant 微信小程序 C 端（`frontend-mini-program/`）· Vue3+Element Plus 管理后台（`frontend-mini-component/`）· Python FastAPI+YOLOv8 AI 服务（`ai-inference/`）· Docker Compose
> 调研方法：先对齐现状（ROADMAP / R11 PRD / R8 PRD+ARCH / V2.0 PRD），再联网检索 GitHub、掘金、少数派、腾讯云、CSDN、UNDP/Hedera 等开源与社区资料，每条改进均附可验证开源参考或真实痛点来源。

---

## 0. 现状对齐（避免重复的范围界定）

| 文档 | 已覆盖内容 | 本文档立场 |
|------|-----------|-----------|
| `PROJECT_IMPROVEMENT_ROADMAP.md` | F1 等级体系 / F2 分享裂变 / F3 消息通知(P2) / F4 排行榜(P1) / C1-C3 内容 / U1-U4 细节 / X1-X4 体验 / S1-S3 赛事；第二~五回合工程化、性能、安全、云原生 | 本文聚焦**尚未落地**或**仅被标记未实施**的项，并补齐 roadmap 未覆盖的新维度（M端、加工坊、调度、链上存证/碳普惠、游戏化中台、无障碍、AR 导航、开放 API） |
| `docs/R11-team-leaderboard-PRD.md` | 团队归属、团队榜（周/月/赛季）、Tier S~D、团队内排名、PK 海报(P1)、跨校联赛(P2)、实时大屏(P2) | 本文**不重复**团队榜本身；仅把 R11「已规划未实施」的跨校联赛(SP-3)、赛事实时大屏(SP-1)列为 R12 落地项，并深化 PK 海报真机适配(OP-4) |
| `docs/R8-admin-web-PRD.md` + `ARCHITECTURE` | 管理后台六类 CRUD + 看板（已交付 P0） | 本文不重复后台框架；新增「团队管理（R11）」「加工坊协作端(FE-2)」「回收点地图(CO-1)」等后台延展 |
| `V2.0 PRD` | 四大模块、M端核验、加工坊协作、分布式调度、链上存证、ESG/碳普惠、API 开放 | 本文把这些 V2.0 规划中**仍为空缺**的模块落地为可执行的 R12 改进项，并给出开源范式 |

> 原则（延续 `OPEN_SOURCE_RESEARCH.md` 与 roadmap）：不重复造轮子、按最顶配落地、每条改进须有可验证开源参考或可落地需求证据，禁止空想。

---

## 1. 改进清单（P0 / P1 / P2，覆盖 5 大维度）

图例：维度 = 功能增添(F) / 内容改进(C) / 细节优化(O) / 用户体验(X) / 赛事贴合(S)；工作量 S(<1周) / M(1-3周) / L(>3周)；赛事贴合 = 是/否。

### 1.1 功能增添（Feature Additions）

#### FE-1 · M 端回收点管理员小程序（轻量化核验） ｜ P0 ｜ 工作量 L ｜ 赛事贴合：部分
- **为什么做**：现有仅有 C 端小程序 + 管理后台，回收点管理员只能用后台网页或人工核验，赛事/驿站现场效率低。V2.0 PRD §5.3 明确定义 M 端（扫码核验、库存登记、站点数据、异常上报）至今空缺；真实痛点：投放后核验不及时会拖累积分到账与用户留存（V2.0 §6.2 异常流程）。
- **开源参考**：
  - `WasteWise`（https://github.com/yashgargdev/WasteWise）：用户门户 + Machine Interface（扫码、按材质计重、实时加分）双应用范式。
  - `StarsBlocks`（https://github.com/StarsBlocks/starsblocks）：市民/收集者/政府三角色，NFC+QR 识别 + 市政实时看板，IoT 智能桶愿景。
- **推荐落地方案**：在 `frontend-mini-program/` 之外新增轻量 M 端（或同一小程序内「管理员模式」）：扫码核验 `verify_code`、库存登记、异常上报；后端复用现有 `recycling_service` 核验逻辑 + `RecoveryPoint` 库存接口；不新建 heavy 后台。

#### FE-2 · 加工坊协作端（订单接收 / 进度 / 成品录入） ｜ P1 ｜ 工作量 L ｜ 赛事贴合：否
- **为什么做**：V2.0 PRD §5.2.2「加工坊协作」为空缺；链路「回收→热压→成品→上架」中加工坊环节无系统支撑，成品溯源码绑定靠人工，易断链。
- **开源参考**：`WasteWise` 多角色（user/machine）+ `Polymers`（https://github.com/PolymersNetwork/gemified-recycling-platform）多端（web/dashboard/mobile）协作范式。
- **推荐落地方案**：后台新增「加工坊」角色与协作页；后端 `Product`/`ProductionBatch` 绑定原料批次（复用既有 `SourceRecord` 溯源链）；状态机：待生产→生产中→已完成→发货。

#### FE-3 · 消息通知中心（WebSocket + 订阅消息） ｜ P0 ｜ 工作量 M ｜ 赛事贴合：是
- **为什么做**：roadmap F3（P2）长期未落地；V2.0 §5.1.2 要求「管理员扫码核验 → 积分到账 → 推送服务通知」，当前缺实时推送；赛事场景需「实时战报」提升现场感。
- **开源参考**：
  - `OASIS`（https://github.com/isuru89/oasis）：事件驱动 PBML 游戏化框架，近实时状态更新，可直接借鉴「事件→规则→奖励」模型。
  - `ServWatch`（https://gitee.com/an-xuhui231/serv-watch）：WebSocket 实时推送 + 阈值告警，前端 Vue3+Pinia+ECharts+Element Plus（与本项目后台同栈）。
- **推荐落地方案**：后端 Go 增加 WebSocket hub（既有 `backend/internal/ws/hub.go` 可扩展）；C 端订阅模板消息/订阅消息；通知类型：核验通过、积分到账、活动、团队榜变动。

#### FE-4 · 智能派单 / 分布式微循环调度 ｜ P1 ｜ 工作量 L ｜ 赛事贴合：否
- **为什么做**：V2.0 §4.4「分布式微循环调度平台」为空缺；多回收点→加工坊运输路径未优化，隐性碳排高。
- **开源参考**：
  - `SMARTBIN / ECOVERSE`（https://github.com/itzdineshx/ECOVERSE）：OR-Tools VRP 路径优化 + 填充预测。
  - `Mojtaba-abd/smart-waste-management`（https://github.com/Mojtaba-abd/smart-waste-management）：Google OR-Tools TSP + Vue3 看板 + 填充预警。
  - `SmartBins`（https://github.com/elisazanni/SmartBins）：Dijkstra 路由 + Telegram 通知。
- **推荐落地方案**：独立调度服务（Go 或 Python）调用 OR-Tools；输入回收点库存/产能/地理位置，输出派单与路径；先 MVP（单城市多站点），不接真实 IoT。

#### FE-5 · 链上存证完善 + 碳普惠对接 ｜ P1 ｜ 工作量 L ｜ 赛事贴合：是
- **为什么做**：V2.0 §4.2 链上存证仅 `SourceRecord.chain_tx_hash` 占位；§9.2 要求「提升公信力，扩大存证范围」；赛事评审与 ESG 需要可验证、可追溯的碳数据。
- **开源参考**：
  - `StarsBlocks`（BSV 区块链存证 + 市政看板）。
  - `UNDP National Carbon Registry`（https://github.com/undp/undp-national-carbon-registry）：开源国家碳信用登记 DPG，MRV 全流程 + 审计追踪 + AEF 报告，AGPL。
  - `Hedera Guardian`（https://hedera.com/product/sustainability-studio）：ESG dMRV、policy-as-code、可验证凭证，防 greenwashing。
  - `天工 TIDAS LCA`（https://github.com/tiangong-lca）：清华牵头中国 LCA 开源体系，兼容 ILCD/eILCD，区块链+隐私计算。
- **推荐落地方案**：将 `SourceRecord` 关键节点（回收量/减排量/循环次数）批量锚定到联盟链/开源 registry；对外提供可验证证书导出（对接 SP-2）；碳核算系数优先对齐天工 LCA（CO-4）。

#### FE-6 · 开放 API 平台（第三方接入） ｜ P2 ｜ 工作量 M ｜ 赛事贴合：部分
- **为什么做**：roadmap S3「开放开发者 API」与 V2.0 §9.3「API 开放」均未实施；构建循环生态需第三方扩展能力。
- **开源参考**：`OASIS` 可嵌入游戏引擎（Embeddable Engine）+ Admin/Stats API；`UNDP Carbon Registry` 标准 REST API。
- **推荐落地方案**：在现有 `api_spec` 基础上开放只读 + 受限写 API，OAuth2/API Key 鉴权；先开放排行榜/碳账户查询，逐步放开提交。

#### FE-7 · AR 找回收点导航 ｜ P2 ｜ 工作量 M ｜ 赛事贴合：否
- **为什么做**：新用户找不到回收点是首投转化瓶颈（V2.0 §2.2 首次接触痛点）。
- **开源参考**：`Polymers` AR Wayfinder（Mapbox + WebXR/Three.js，移动端 AR 标记 + 距离/桶类型/积分叠加）。
- **推荐落地方案**：C 端首页回收点地图升级为 AR 导航（Nearby + 摄像头叠加方向箭头）；优先 H5/小程序原生地图，AR 作为增强。

#### FE-8 · 游戏化中台（PBML：积分/徽章/里程碑/连续投放） ｜ P1 ｜ 工作量 L ｜ 赛事贴合：是
- **为什么做**：roadmap F1 等级体系 + F4 连续投放徽章仅部分落地（现有 `badge_service` 4 个基础徽章）；缺乏统一游戏化引擎，里程碑/连续天数/进度条散落。
- **开源参考**：
  - `OASIS`：PBML（Points/Badges/Milestones/Leaderboards）事件驱动框架，团队支持。
  - `ChuloWay/gamification-system`（https://github.com/ChuloWay/gamification-system）：全栈游戏化，积分/成就/徽章 + Socket.io 实时榜 + Redis。
  - `chain-badger`（https://github.com/ruthlessfish/chain-badger）：可验证成就徽章（Soulbound/稀有度）。
- **推荐落地方案**：抽象 `GamificationService`（事件→规则→奖励），统一驱动等级、徽章、里程碑、连续投放；与 R11 团队榜共用 metric 与 Tier 逻辑。

### 1.2 内容改进（Content Improvements）

#### CO-1 · 回收点地图与导航 ｜ P1 ｜ 工作量 M ｜ 赛事贴合：否
- **为什么做**：roadmap C1 缺失；V2.0 §5.1.1 要求「附近 3 个回收点（距离/地址/开放状态）+ 导航」，当前仅列表无地图。
- **开源参考**：`Polymers` Mapbox 热力/AR；`Mojtaba-abd` Leaflet.js 地图 + 路由可视化；`smart-waste` 最近桶定位（Geopy）。
- **推荐落地方案**：C 端集成 Leaflet/Mapbox（小程序用腾讯地图 JS API）；`RecoveryPoint` 经纬度已在表，补「导航」调起。

#### CO-2 · 商品二级分类与文创扩展 ｜ P1 ｜ 工作量 S ｜ 赛事贴合：否
- **为什么做**：roadmap C2 仅三类；V2.0 §3.4 全品类矩阵（办公/家居/艺术/包装/包饰）未落地到商城筛选。
- **开源参考**：V2.0 §3.4 适配矩阵（产品侧已定义品类）。
- **推荐落地方案**：`ExchangeItem.category` 扩展枚举 + 筛选/搜索；后台（R8）商品表单 category 下拉同步。

#### CO-3 · 溯源生产者认证 + 工厂参观视频 ｜ P2 ｜ 工作量 M ｜ 赛事贴合：部分
- **为什么做**：roadmap C3 缺失；V2.0 §5.1.4 要求「企业认证标识 + 工厂参观视频」增强信任。
- **开源参考**：`chain-badger` 可验证凭证（Soulbound 标识企业认证）；`SourceRecord` 链上存证可承载认证。
- **推荐落地方案**：溯源页增加「企业认证」徽标 + 视频链接字段；认证由运营在后台标记。

#### CO-4 · 碳核算系数接入中国 LCA 开源体系（天工 TIDAS） ｜ P1 ｜ 工作量 M ｜ 赛事贴合：是
- **为什么做**：现有 `CarbonCoefficient` 系数表为内置默认值；赛事评审/ESG 需要符合国标、可追溯的排放因子。
- **开源参考**：`天工 TIDAS`（https://github.com/tiangong-lca，https://tidas.tiangong.earth/）中国 LCA 开源体系；`carbonify`（https://github.com/TheoLvs/carbonify）Base Carbone 数据接入；`lcaac`（https://github.com/kleis-technology/lcaac）LCA as Code；`OpenLCA`（https://www.openlca.org/）。
- **推荐落地方案**：`CarbonCoefficient` 增加「因子来源/标准版本」字段，优先对齐天工 LCA 数据库；保持系数为配置热更新（roadmap §2 原则）。

### 1.3 细节优化（UI/UX Optimization）

#### OP-1 · 小程序性能与监控体系（分包 / RUM / 三级缓存 / 骨架） ｜ P0 ｜ 工作量 M ｜ 赛事贴合：否
- **为什么做**：真实痛点——社区数据「73% 用户放弃加载 >3s 的小程序，某母婴小程序首屏 5.8s 次日留存仅 21%」（https://gd.zx.zbj.com/baike/20982.html）；「每增加 1s 加载，满意度降 7.2pt」（https://hb.zx.zbj.com/baike/19399.html）。V2.0 §7.1 首屏 ≤2s 未系统保障。
- **开源参考**：
  - `28天 MVP + 分包`（https://www.whbaitui.com/news/2889.html）：分包加载、首屏仅视觉资源、三级缓存（内存→本地→云）、长列表 recycle-view。
  - `36 实战锦囊`（https://www.56dr.net/news/64814.html）：双线程模型、分包、骨架、白屏治理。
  - `腾讯云 aegis-mp-sdk`（https://cloud.tencent.com/document/product/248/87245）：RUM 前端性能监控、接口测速、异常全量上报。
- **推荐落地方案**：前端分包（团队榜/商城/溯源拆包）；接入 aegis-mp-sdk 做性能/异常监控；落地 `OPEN_SOURCE_RESEARCH.md` 已论证的骨架屏 + 本地缓存兜底；首屏资源预热。

#### OP-2 · 统一错误 / 空态 / 重试 / 离线提示 ｜ P1 ｜ 工作量 S ｜ 赛事贴合：否
- **为什么做**：roadmap U2/U3 缺失；`OPEN_SOURCE_RESEARCH.md §3` 已论证错误边界，但缺统一空态与离线提示规范。
- **开源参考**：`36 实战锦囊`（https://www.56dr.net/news/64814.html）异常治理；`OPEN_SOURCE_RESEARCH.md §3` 错误边界。
- **推荐落地方案**：抽象 `ErrorState`/`EmptyState`/`OfflineTip` 通用组件（Vant），统一 `ElMessage` 风格（后台），全页面复用。

#### OP-3 · 微交互动画（卡片切换 / 积分到账烟花） ｜ P1 ｜ 工作量 S ｜ 赛事贴合：部分
- **为什么做**：roadmap U4 缺失；情感化微交互提升留存（「支付成功页成就反馈 + 分享」使复购 +45%，https://gd.zx.zbj.com/baike/20982.html FEAR 模型）。
- **开源参考**：`zx.zbj FEAR 模型` 情感化微交互（订单提交烟花、加载品牌 IP 动画）。
- **推荐落地方案**：积分到账、徽章解锁、榜单晋级加轻量动画（Vant 内置 + CSS3，时长 300-500ms，https://hb.zx.zbj.com/baike/19399.html）。

#### OP-4 · 海报生成多端一致性 + 真机 CORS/DPR 适配 ｜ P2 ｜ 工作量 M ｜ 赛事贴合：是
- **为什么做**：roadmap F2 / R11 P1 海报在真机易黑图、空白、模糊（跨域/DPR/字体/渲染时序四大坑，https://m.php.cn/faq/2359974.html）；方案选择影响可维护性。
- **开源参考**：
  - `海报生成技术指南`（https://besthub.dev/articles/technical-guide-to-generating-poster-images-in-h5-and-mini-programs-8c6830d8938c）：html2canvas / dom-to-image / wxml-to-canvas / Painter / 服务端 Puppeteer 横向对比。
  - `juejin 海报生成`（https://juejin.cn/post/7527540172532826155）：wxml2canvas 小程序方案。
  - `geekbang 合成海报`（https://time.geekbang.org/column/article/687279）：小程序原生 canvas 绘制。
- **推荐落地方案**：复杂营销海报用**服务端渲染（Puppeteer）**保真；简单足迹卡用 `wxml-to-canvas`/`Painter`；统一处理跨域（CORS 头 / base64 内联）与 DPR。

### 1.4 用户体验改善（User Experience）

#### UX-1 · 新手引导 + 首次投放 3 步 ｜ P0 ｜ 工作量 S ｜ 赛事贴合：否
- **为什么做**：roadmap X1 缺失；V2.0 §7.4「首次投放操作步骤 ≤3 步」未落地；新用户 7 日首投率目标 ≥40%（§2.2）依赖引导。
- **开源参考**：`3-5-7 原则`（https://hb.zx.zbj.com/baike/19399.html：3 秒授权 / 5 步核心流程 / 7 天记忆）；`28天 MVP`（https://www.whbaitui.com/news/2889.html）。
- **推荐落地方案**：3 步引导弹窗（AI 拍照→投递→兑换）；首屏高亮「一键回收」主按钮（V2.0 §5.1.1）。

#### UX-2 · 扫码前自动定位最近回收点 ｜ P1 ｜ 工作量 S ｜ 赛事贴合：否
- **为什么做**：roadmap X2 缺失；减少投放步骤，提升首投转化。
- **开源参考**：`Polymers` AR/Mapbox 就近；`smart-waste` 最近桶定位。
- **推荐落地方案**：进入 AI 回收流程前，按定位预选最近 `RecoveryPoint`（复用 CO-1 地图能力）。

#### UX-3 · 每日首次投放双倍积分 + 连续投放徽章 ｜ P1 ｜ 工作量 S ｜ 赛事贴合：是
- **为什么做**：roadmap X3 / F4 缺失；运营策略拉动日活与连续留存（V2.0 双飞轮）。
- **开源参考**：`OASIS` Milestones 模块；`ChuloWay` challenges/实时榜。
- **推荐落地方案**：`GamificationService`（FE-8）规则：每日首投 ×2、连续 N 天解锁徽章；后端在 `PointsTransaction` 标记 `source_type=DAILY_BONUS/STREAK`。

#### UX-4 · 满意度监测（CSI / NPS / RFM 分群运营） ｜ P2 ｜ 工作量 M ｜ 赛事贴合：否
- **为什么做**：roadmap 无量化满意度；需数据驱动迭代。
- **开源参考**：`hb.zx.zbj CSI 公式`（CSI = NPS×0.3 + 留存×0.4 + 崩溃×-0.3）、RFM 分群（高价值/沉睡/新用户差异化触达）。
- **推荐落地方案**：埋点（V2.0 §8.3 已有）接入 aegis（OP-1）+ 满意度问卷；运营后台 RFM 分群看板。

#### UX-5 · 无障碍 / 适老化（语音导航 / 色弱对比 / 屏幕阅读） ｜ P2 ｜ 工作量 M ｜ 赛事贴合：否
- **为什么做**：包容设计缺口；校园场景含中老年/视障用户。
- **开源参考**：`smart-waste blind-friendly`（NVDA/JAWS/VoiceOver 警报，https://github.huabts.workers.dev/Himani-s-Devadiga/smart-waste-management-sustainable-ai）；`zx.zbj WCAG 2.1`（色弱可辨识、语音导航）。
- **推荐落地方案**：CTA 对比度 ≥4.5:1（https://hb.zx.zbj.com/baike/19399.html）、关键按钮语义化、语音播报（可选）。

### 1.5 赛事贴合（Competition Alignment）

#### SP-1 · 赛事实时大屏（WebSocket + ECharts 滚榜 + 封榜逻辑） ｜ P0 ｜ 工作量 M ｜ 赛事贴合：是（核心）
- **为什么做**：R11 P2-3 已规划未实施；赛事现场需要「实时滚榜」与封榜（freeze）制造悬念与公信力。
- **开源参考**：
  - `hydro-realboard`（https://github.com/HandsomeRun/hydro-realboard）：实时滚榜插件，双阶段提交（等待区/正式区）、封榜逻辑、react-spring 流畅动画——**最值得复用**。
  - `Streamer-Sales`（https://github.com/PeterH0323/Streamer-Sales）：Vue/React + WebSocket/SSE 直播数据驾驶舱范式。
  - `luckychartyu Real-time-Data-Visualization`（https://github.com/luckychartyu/Real-time-Data-Visualization-Monitoring-System-for-E-commerce-Platforms-）：Vue2+ECharts+WebSocket 销售榜。
  - `ServWatch`：Vue3+Pinia+ECharts+Element Plus 同栈实时看板。
- **推荐落地方案**：复用 `OPEN_SOURCE_RESEARCH.md §4` 的 ECharts+WebSocket 工程化约束（animation:false / sampling:lttb / 心跳退避）；新增封榜（freeze）开关；大屏复用 R11 团队榜/个人榜数据。

#### SP-2 · 数据证书 / 参赛申报导出 ｜ P1 ｜ 工作量 S ｜ 赛事贴合：是
- **为什么做**：roadmap S1「导出数据证书用于参赛申报」缺失。
- **开源参考**：`UNDP Carbon Registry` AEF 报告 + 审计追踪；`StarsBlocks` 市政看板导出。
- **推荐落地方案**：后台一键导出用户/团队碳减排证书（PDF），数据来自 `CarbonAccount` + 链上存证（FE-5）。

#### SP-3 · 跨校 / 跨组织联赛榜 ｜ P1 ｜ 工作量 M ｜ 赛事贴合：是（核心）
- **为什么做**：R11 P2-1 已标记未实施；校园碳中和挑战需多校同台。
- **开源参考**：`OASIS` 团队（teams）模块；`GitPool`（R11 已引）组织级排行。
- **推荐落地方案**：在 R11 `Team` 之上增加 `Organization`（school/org）层级，联赛榜按组织聚合；赛事模板（SP-5）配置参赛组织。

#### SP-4 · 开发者 API / 开放生态 ｜ P2 ｜ 工作量 M ｜ 赛事贴合：部分
- **为什么做**：roadmap S3；与 FE-6 同源，赛事「开放生态」加分项。
- **开源参考**：`OASIS` Embeddable Engine；`UNDP` 标准 API。
- **推荐落地方案**：同 FE-6，赛事场景优先开放「排行榜/碳账户」只读 API 供第三方大屏/小程序嵌入。

#### SP-5 · 多场景赛事模板（校园碳中和 / 班级宿舍 / 企业 ESG） ｜ P1 ｜ 工作量 M ｜ 赛事贴合：是（核心）
- **为什么做**：V2.0 §9.3 ESG/碳普惠；单一「班级宿舍」模板不足以覆盖校企多元赛事。
- **开源参考**：`Polymers` ESG Metrics + Eco-Campaigns；`Hedera Guardian` policy-as-code 模板。
- **推荐落地方案**：赛事配置中心（赛季/指标/组织/奖励/证书模板可组合），支撑校园、企业 ESG、政府碳普惠多场景。

---

## 2. 开源参考总表（项目 → 借鉴点 → 落地点）

| 开源项目 / 资料 | URL | 借鉴点 | 落地点（本文编号） |
|----------------|-----|--------|-------------------|
| WasteWise | https://github.com/yashgargdev/WasteWise | 用户门户 + Machine Interface 双应用、扫码计重实时加分 | FE-1, FE-2 |
| StarsBlocks | https://github.com/StarsBlocks/starsblocks | BSV 链上存证、市民/收集者/政府三角色、NFC+QR、市政看板 | FE-1, FE-5, SP-2 |
| Polymers | https://github.com/PolymersNetwork/gemified-recycling-platform | 实时游戏化、AR 导航(Mapbox)、ESG 指标、多端协作 | FE-2, FE-7, CO-1, UX-2, SP-5 |
| Waste-Management-System | https://github.com/yashashwiniM2005/Waste-Management-System | Flask 游戏化奖励 + 管理后台 | FE-2 |
| ScrapSnap | https://github.com/NaavyaV/scrapsnap | AI 识别 + 视频核验 + 榜 + 游戏化 | FE-1（核验参考） |
| OASIS (PBML) | https://github.com/isuru89/oasis | Points/Badges/Milestones/Leaderboards 事件驱动、团队、可嵌入 | FE-3, FE-6, FE-8, UX-3, SP-3, SP-4 |
| ChuloWay gamification-system | https://github.com/ChuloWay/gamification-system | 全栈游戏化、Socket.io 实时榜、Redis | FE-3, FE-8, UX-3 |
| chain-badger | https://github.com/ruthlessfish/chain-badger | 可验证成就徽章、Soulbound、稀有度 | FE-8, CO-3 |
| UNDP National Carbon Registry | https://github.com/undp/undp-national-carbon-registry | 开源碳信用登记、MRV、审计追踪、AEF 报告 | FE-5, SP-2, SP-4 |
| Hedera Guardian | https://hedera.com/product/sustainability-studio | ESG dMRV、policy-as-code、可验证凭证 | FE-5, SP-5 |
| 天工 TIDAS LCA | https://github.com/tiangong-lca | 中国 LCA 开源体系、兼容 ILCD/eILCD、区块链+隐私计算 | CO-4, FE-5 |
| carbonify / lcaac / OpenLCA | https://github.com/TheoLvs/carbonify · https://github.com/kleis-technology/lcaac · https://www.openlca.org/ | 碳核算/因子数据接入 | CO-4 |
| hydro-realboard | https://github.com/HandsomeRun/hydro-realboard | 实时滚榜、封榜逻辑、流畅动画 | SP-1 |
| Streamer-Sales | https://github.com/PeterH0323/Streamer-Sales | 直播数据驾驶舱（WebSocket/SSE + Vue/React） | SP-1 |
| luckychartyu Real-time-Dashboard | https://github.com/luckychartyu/Real-time-Data-Visualization-Monitoring-System-for-E-commerce-Platforms- | Vue+ECharts+WebSocket 销售榜 | SP-1 |
| ServWatch | https://gitee.com/an-xuhui231/serv-watch | Vue3+Pinia+ECharts+Element Plus 实时看板+告警（同栈） | FE-3, SP-1 |
| SMARTBIN / ECOVERSE | https://github.com/itzdineshx/ECOVERSE | OR-Tools VRP 路径优化、填充预测、CO2 追踪 | FE-4 |
| Mojtaba-abd smart-waste | https://github.com/Mojtaba-abd/smart-waste-management | OR-Tools TSP + Vue3 看板 + Leaflet | FE-4, CO-1 |
| SmartBins | https://github.com/elisazanni/SmartBins | Dijkstra 路由 + Telegram 通知 | FE-4 |
| 微信小程序性能/UX 多篇 | whbaitui · 56dr.net · 腾讯云 aegis · zx.zbj · hb.zx.zbj（见 §1.3/§1.4 链接） | 分包/三级缓存/RUM/骨架/3-5-7 原则/CSI/RFM/FEAR | OP-1, OP-2, OP-3, UX-1, UX-4 |
| 海报生成技术指南 | besthub.dev · juejin · geekbang（见 OP-4 链接） | html2canvas/wxml-to-canvas/Painter/服务端 Puppeteer 对比、CORS/DPR 坑 | OP-4 |
| smart-waste blind-friendly | https://github.huabts.workers.dev/Himani-s-Devadiga/smart-waste-management-sustainable-ai | 无障碍警报（屏幕阅读器） | UX-5 |

> 已沿用（R11 采用的 5 个范式，R12 仅深化，不重复计入新清单）：GitPool（Tier）、WISE_Energy（赛季累计/进步徽章）、naman79820/leaderboard（时间窗/确定性排序/stale cache）、leafresh-eco-platform（团队挑战/分布式锁）、EcoTrack（里程碑）。

---

## 3. 与现有路线图 / PRD 的差异与补充

| 现有文档条目 | 状态 | 本文补充 / 差异 |
|-------------|------|----------------|
| Roadmap F1 等级体系 | 部分落地（`badge_service` 4 徽章） | FE-8 统一游戏化中台，补齐里程碑/连续投放/进度条 |
| Roadmap F2 分享裂变 | 部分（R11 P1 海报） | OP-4 真机适配深化，非新功能 |
| Roadmap F3 消息通知 | P2 未实施 | FE-3 提升为 P0 并给 WebSocket+订阅消息方案 |
| Roadmap F4 排行榜 | P1→R11 团队榜 | 不重复；SP-1/SP-3 为 R11 延伸落地 |
| Roadmap C1-C3 内容 | 未实施 | CO-1/CO-2/CO-3 拆分为可落地项 |
| Roadmap U1-U4 细节 | 未实施 | OP-1~OP-4，OP-1 结合真实性能痛点升级 P0 |
| Roadmap X1-X4 体验 | 未实施 | UX-1~UX-5，新增 UX-5 无障碍 |
| Roadmap S1-S3 赛事 | 未实施 | SP-1~SP-5，S3 拆为 FE-6/SP-4 |
| V2.0 §5.3 M 端 | 空缺 | FE-1 全新模块 |
| V2.0 §5.2.2 加工坊 | 空缺 | FE-2 全新模块 |
| V2.0 §4.4 调度 | 空缺 | FE-4 全新模块 |
| V2.0 §4.2/§9.2 链上存证/碳普惠 | 占位 | FE-5 + CO-4 全新模块 |
| R8 后台 | 已交付 | 仅延展（团队管理/加工坊/地图），不重复框架 |
| R11 团队榜 | 进行中 | 仅延伸（跨校联赛/实时大屏/海报适配），不重复主体 |

**新增且路线图完全未覆盖的维度**：M 端核验（FE-1）、加工坊协作（FE-2）、分布式调度（FE-4）、链上存证+碳普惠（FE-5）、游戏化中台（FE-8）、中国 LCA 系数（CO-4）、无障碍（UX-5）、AR 导航（FE-7）、开放 API（FE-6）、赛事实时大屏封榜（SP-1）。

---

## 4. 推荐的下个迭代切入顺序（覆盖 5 大维度）

> 目标：每个迭代都同时覆盖「功能/内容/细节/体验/赛事」至少一类，避免单维堆积；优先补「缺失模块」与「赛事贴合核心」，再补「增长」与「生态」。

### R12 第一波 · 基础体验 + 赛事核心（建议首迭代）
| 维度 | 改进项 | 理由 |
|------|--------|------|
| 细节优化(O) | OP-1 性能与监控 | 真实痛点强（73% 弃用 >3s），是一切留存前提 |
| 用户体验(X) | UX-1 新手引导 3 步 | 首投转化 ≤3 步，直接拉升北极星指标 |
| 赛事贴合(S) | SP-1 赛事实时大屏（滚榜+封榜） | 赛事现场刚需，复用 R11 数据，复用 OPEN_SOURCE_RESEARCH §4 工程化 |
| 功能增添(F) | FE-3 消息通知中心 | 积分到账/核验实时反馈，WebSocket hub 可复用 |
| 功能增添(F) | FE-1 M 端核验 | 赛事/驿站现场效率，补 V2.0 最大空缺 |
| 内容改进(C) | CO-4 天工 LCA 系数 | 赛事评审合规，系数热更新不破现有架构 |

### R12 第二波 · 增长 + 游戏化 + 地图
| 维度 | 改进项 | 理由 |
|------|--------|------|
| 功能增添(F) | FE-8 游戏化中台 | 统一驱动等级/徽章/里程碑/连续投放，承上启下 |
| 用户体验(X) | UX-3 连续投放徽章 / UX-2 自动定位 | 拉升日活与首投 |
| 内容改进(C) | CO-1 回收点地图导航 | 解决「找不到点」首投瓶颈 |
| 赛事贴合(S) | SP-3 跨校联赛 / SP-5 赛事模板 | R11 延伸，多校同台 |
| 细节优化(O) | OP-3 微交互动画 | 低成本低风险提升情感留存 |
| 内容改进(C) | CO-2 商品二级分类 | 商城吸引力 |

### R12 第三波 · 生态 + 合规 + 无障碍
| 维度 | 改进项 | 理由 |
|------|--------|------|
| 功能增添(F) | FE-5 链上存证 + 碳普惠 | 公信力/ESG/赛事证书 |
| 功能增添(F) | FE-4 智能派单调度 | 运营效率、隐性碳排 |
| 功能增添(F) | FE-2 加工坊协作端 | 补全链路闭环 |
| 功能增添(F) | FE-6/SP-4 开放 API | 生态扩展 |
| 内容改进(C) | CO-3 溯源认证 + 视频 | 信任增强 |
| 用户体验(X) | UX-4 满意度监测 / UX-5 无障碍 | 数据驱动 + 包容 |
| 细节优化(O) | OP-2 统一错误空态 / OP-4 海报适配 | 体验收口 |
| 功能增添(F) | FE-7 AR 导航 | 增强（可选，资源充裕时） |

**建议**：R12 首迭代（第一波）即能产生「赛事可直接演示」的闭环（实时大屏 + M 端核验 + 通知 + 合规系数），契合「校园碳中和挑战」赛事窗口；其余按上表滚动推进，每轮交付控制在 2-3 个功能点（参考 28天 MVP「每次更新 ≤2 功能点」原则）。

---

## 5. 风险与约束（研究视角）

- **不重复造轮子**：所有模块均有开源范式可借鉴，实施前按 roadmap 原则「至少 3 个参考」复核。
- **合规**：链上存证/碳普惠涉及数据跨境与许可（UNDP AGPL、天工开源协议），商用需法务复核 license 与数据合规（PIPL/GDPR）。
- **性能**：实时大屏/WebSocket 须沿用 `OPEN_SOURCE_RESEARCH.md §4` 工程化约束，避免雪崩。
- **工作量**：L 级项（FE-1/2/4/5/8）建议独立迭代，不与赛事窗口强耦合。
- **验收基线**：以 V2.0 §7 非功能指标（首屏 ≤2s、AI ≤2s、接口成功率 ≥99.5%）为最低门槛，OP-1 监控体系保障可观测。

---

*© 塑链项目团队 · 研究模式产出，仅供 R12+ 规划评审，不含任何实现代码。*
