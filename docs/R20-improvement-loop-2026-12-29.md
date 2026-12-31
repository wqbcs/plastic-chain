# 塑链 · R20 改进循环方案（2026-12-29）

> 方法：project-maturity-loop + 灵光（lingguang.com）外部审美/参考闭环
> 原则：第一性原理 · 奥卡姆剃刀 · 对抗性审查 · 鬼才产品经理 · 不重复造轮子 · 不图省事 · 最顶配
> 本轮目标：在 R19「信任层 > 可观测层 > 体验层 > 扩展层」排序不变的前提下，把本轮灵光辅助首页视觉迭代的结论落成分层清单，并把尚未在本项目验证的灵光通道按价值排队；不把视觉翻新当成新价值来源。

---

## 1. 定位复盘：先回答三个反问问题

### 1.1 这个项目定位是什么
延续 R19：**面向校园/社区/品牌方的循环再生数字孪生基础设施 + 多端业务前台**。实体循环单元板是载体，AI 识别 / DPP / 碳核算 / 链上存证 / 积分激励是信任引擎；可变现的是合规披露、碳资产、赛事举证与品牌合作数据，不是单页功能数量。

### 1.2 产品核心价值是什么
三个可验证结果，排序不变：
1. **可信**：每一次回收、再生、碳减排可追溯、可审计、可防篡改。
2. **可感知**：用户能看到行为转化为积分、证书、减排量、履历。
3. **可运营**：组织者能用数据做运营决策、赛事举证、商务谈判。

### 1.3 当前推进方向有什么问题
结合本轮首页诊断与代码事实，本轮再确认四类风险：

- **低价值打磨陷阱**：视觉「配色/留白/图标」迭代边际收益递减，若脱离信任层与关键路径闭环，容易堆成无验收标准的像素微调。灵光的版式建议只作线索，每条必须回源码/几何核对，不照抄参考稿。
- **结构与视觉混层**：「一主五辅、数据带合并、邀请码挪个人页」属于信息架构（IA）变更，牵路由与入口；不能在视觉闭环里顺手改路由。
- **令牌语义被误读**：琥珀金 `--su-accent` 是既定的「积分/奖励/亮点」语义色，全站多处复用；单卡图标换色前要先核它是不是在承担既定语义，不能凭截图观感改全局令牌。
- **文档/快照漂移**：参考稿、before 图、诊断结论必须进归档台账并过 git；现状判断以代码 + 可执行测试为准，不沿用旧文口径。

### 1.4 结论：本轮调整策略
- 不扩大视觉翻新范围；结构项挂起待产品裁决，单页低风险项才允许在后续迭代落地。
- 优先补信任层证据链与关键路径闭环（R19 排序延续）。
- 灵光只承担「外部审美 + 参考稿 + 边界审查」角色，不进仓库改代码、不跑测试。

---

## 2. 现状基线（本轮实测，命令可复跑）

| 层 | 事实 | 取证 |
|---|---|---|
| 工具链 | Go 1.27.0 windows/amd64、Node v22.23.2、pnpm 12.15.0 | 命令行版本输出 |
| 后端构建/静态 | `go build ./...` 退出 0；`go vet ./...` 退出 0 | 本轮实测 |
| 后端测试 | 259 个 `*_test.go` 文件；`pkg/...`、`internal/service/...`、`internal/handler/...`、`internal/repository/...`、`internal/contract/...`、`internal/contract_r12/...` 本轮 `go test ./internal/... -count=1` 全部 ok、无 FAIL/panic（含 e2e 本轮实测通过）。本轮 handler 层补测：共享 `mapServiceError` 404/400/403/500 分支裁决 8 例（d4e1710）；纯辅助函数（供给类型/分页/尾号/随机码/手机号规整与校验/核验口令）（2a34d9b）；上下文参数解析 + DPP JSON-LD 条件键契约（9d2184e）；`requireUserID`/`mustUserID` 鉴权解析 401 分支（98335dd）；点位公开 DTO 映射 `publicPoints`/`publicPointsWithDist` 距离指针 null 保留与凭据字段不穿透契约（2c7bf2d）。repository 层补 `Apply` 排序白名单命中/回退、方向大小写归一、未知方向回落、分页偏移 `(Page-1)*PageSize`、`id ASC` 兜底列的直接契约测试（84cf8d2，DryRun 读 ORDER BY/LIMIT 子句）。配对扫描结论：contest/gamification/share TTL/validateMediaURL/materialSourceOf/handleTeamError 等其余薄包装与防御分支已有直接或间接覆盖，不再重复造测。**环境坑**：go-sqlite3 需 `CGO_ENABLED=1` 且 gcc 在 `D:\mingw64\bin`；新会话默认 `CGO_ENABLED=0` 会令 sqlite 用例报 `Binary was compiled with 'CGO_ENABLED=0'` stub，先补 `D:\bin;D:\mingw64\bin` 到 PATH 再设 `CGO_ENABLED=1` | 本轮 `go test -count=1` |
| C 端测试 | vitest **95 文件 / 1052 用例**（全通过，0 失败）；`invite`/`apiRefresh` 两文件暖缓存复跑 10/10 绿，属 transform/collect 争用竞态非断言失败。此前新增 `badgeIcons` 映射回退 2 例、`wsBase` 协议换算/同源/兜底 9 例、`tripsToAfford` 3 例；本轮补 `dispatch.formatRemainingKg` 非数值兜底 1 例、`carbon.shareQrUrl` 空链接/基址拼接/中文与特殊字符转义 3 例。**续轮复跑**：暖缓存全量 `vitest run` 95 文件 / 1052 用例全通过（跳过 0、失败 0），争用偶发失败本轮未复现 | 本轮 `npx vitest run` + 复跑 |
| 后台测试 | vitest **15 文件 / 158 用例**（全通过，0 失败）；`adminEnvelopeContract` 的 unwrap 拦截器用例靠 `importActual` 冷加载 axios 链，暖缓存复跑 26/26 绿。本轮新增 `fmtDateTime/fmtDate` 空值/成形/非法回退 6 例，`constants` 类目/角色 label 回落 6 例、`messages` 本地化映射/中文透传/未知英文兜底 5 例。**续轮复跑**：暖缓存全量 `vitest run` 15 文件 / 158 用例全通过 | 本轮 `npx vitest run` + 复跑 |
| i18n | 四语（en-US / ja-JP / ko-KR / zh-CN），并集 1432 键、代码引用 983，缺键 0；四语顶层模块各 55 个无重复 | `check_i18n_keys/structure` |
| 路由可达 | 每条路由都有入口或在白名单写明原因；`/dashboard` 仅演示直达，正式入口在 PC 后台 | `check_route_reachability` |
| 文案诚实 | 四语模板无「替架构吹牛」措辞，摘要旁挂内部哈希链说明 | `check_claim_honesty` |
| 失败归因 | 60 个页面/组件失败文案走统一归因，不直传英文原文 | `check_failure_copy` |
| 首屏预算 | 合计 9 文件 542.2 KB（gzip 195.5 KB），预算 ≤560 / ≤200 KB，在预算内 | `check_first_screen_budget` |

> 口径说明：后端 `internal/e2e` 三条旅程依赖本机开发库（`scripts/e2e.ps1`），本轮未跑；图标字体/后台静态等产物门禁落地改动后需在 `make ci`（Windows 对应 `scripts/` 与 `scripts/e2e.ps1`）里补齐。本轮后端测试为 cached 结果，未加 `-count=1` 强制重跑。

---

## 3. 本轮灵光辅助开发闭环记录（C 端首页 r2）

归档目录：`docs/assets/lingguang/rounds/2026-12-29-c-home-r2/`（before 实拍 JPG、1600×900 参考稿 PNG、验收记录.md）。

闭环链路：
1. 起体验站 `node tools/demo-server.mjs --dist=frontend-mini-program/dist`（:8099，无需 MySQL）。
2. 内置浏览器实拍首页 1280×960 → 转 JPG(q88) 归档 `before/`。
3. 新隔离灵光会话挂图（File + DataTransfer 注入 file input），以请教姿态提「诊断 + 出参考稿」，不限制其布局发挥。
4. 灵光先出六点诊断，再出一张 1600×900 参考稿；位图从第二个回答 iframe 内 `a[href]/img[src]` 取回（桶 `asap_serivce/uri/file/as/upload_image_*.png`）。

六点诊断（已逐条回源码核对，裁决见 §4）：
1. 信息层级无锚点，数据卡最大视觉元素是「——」，六卡完全等权。
2. 主次不清：AI 回收是核心转化入口，却与其余入口同尺寸。
3. 材质打架：深绿卡 / 白卡 / 米色底 / 琥珀图标 / 高饱和黄警告条同屏五种材质。
4. 留白节奏：外面空、里面挤；六卡重复同一大圆角 + 重投影节奏。
5. 图标一致性：深绿实底 / 琥珀实底 / 浅绿淡底三种容器，线性面性不统一。
6. 首屏数据卡 55/45 宽度无依据，深绿卡与白卡材质不统一像两个版本。

> 外站两条提醒的处置：①「截图未见底部 TabBar」判为实拍视口未截到底部，回路由表核实有全局导航，不记缺陷；②右下角蓝色无障碍悬浮球是系统级外部覆盖层，关键操作按钮避免放右下角（与既有 148px 底部留白结论一致）。

---

## 4. 改进清单（分层裁决，按价值与可执行性排序）

### 4.1 分层裁决总览

| 层 | 含义 | 处置原则 |
|---|---|---|
| A · IA / 结构 | 牵路由、入口、首屏格位、信息架构 | 挂起待产品裁决，视觉闭环里不擅改 |
| B · 全局设计令牌 | 跨页共享色板/投影/描边/图标体系 | 先核既定语义与复用面，再走全局专项，不单页改 |
| C · 单页低风险 | 不碰结构、不碰令牌语义，可在本页落地 | 可进后续迭代，落地后补 after 复核 |
| D · 信任 / 工程层 | 可信、可审计、可观测、契约与负空间测试 | R19 主锚点，优先于视觉 |

### 4.2 P0（优先，高收益低破坏）

| 编号 | 改进项 | 层 | 开源参考 / 方法 | 验收标准 |
|---|---|---|---|---|
| P0-01 | 关键信任模块持续补对抗性负空间测试（证书链、存证、一致性、数据完整性）。已落地十四批：① `dataintegrity` 尾数偏好 z∈[2,3)、等差 CV∈[0.02,0.10) 中段判定、等比负值守卫，3 条；② `certseal` KeyManager 未知/退役 key id 与空后缀不得回退放行，2 条；③ `eidas` CMS 可解析但链不受信（空信任池）必须拒绝，1 条；④ `internal/service` 生产者证书链删除记录→序号缺口必须被抓到（与 carbon 链删行用例同构），1 条；⑤ `dppval` 必填字段类型错配/空串、数值字段非数值、范围边界 0/100 inclusive、eIDAS 有值而 seal_hash 空串，4 条；⑥ `org_cert` 媒体 URL 白名单补 parse-error（非法转义）/协议相对/邮件协议 3 条；⑦ `carbon_service` 来源归一化补未知/空值归并与大小写空格归一 6 条；⑧ `carbon_service.Import` 空批次幂等、缺材质类型拒落库、合法批次来源归一落库 3 条，`generateVerificationCode` 定长 6 位数字串/取值边界/不重复 2 条，`domain/points.Sources()` 单例集合完整/无重复/顺序一致 1 条；⑨ `evidence_service.BuildPackage` 聚合仓储失败回退：闭库首查询错误透传、缺回收点表第二查询错误透传，均断言错误返回且不产出空包，2 条；⑩ `competition_handler` 证据包端点服务错误→500 映射契约 1 条；⑪ 竞争台全家聚合失败回退闭库负空间：申报书页/育人报告/对账声明/IP 台账/外部佐证台账/覆盖矩阵 6 个服务的 Build* 入口在 SQL 句柄关闭后必须透传错误并返回 nil 对象（不产出零值空表/空台账），6 条；`pitch_service` 仅透传 appSvc 错误，不重复造用例。⑫ 后台主读服务聚合失败回退闭库负空间：仪表盘快照、榜单 TopN/排名、满意度聚合、通知列表、任务进度、游戏化中心、调度看板/任务列表、团队后台列表、个人影响面板、申诉聚合/列表、挑战列表/进度、邀请名单/统计、用户列表/积分流水、点位公开列表 14 个服务的 Build/Get/List 入口在 SQL 句柄关闭后必须透传错误并返回 nil 对象/零值（不产出空表/空中心/空看板/空列表），14 条；大屏 BigScreenService 按设计吞掉子查询错误做降级、不返回错误，不补闭库契约；⑬ `pkg/dppsig` KeyRing 构造器配置校验与空环降级：未配置返回 nil 环、nil 环方法安全降级（Enabled/Kid/Sign/JWKS/Verify/KnowsKid 均不出有效产物）、缺 kid/坏私钥/退役 JSON 非法/退役重复当前 kid/坏退役 JWK 五种配置错误必须报错并点名，8 条；经核对 batch_passport/billing/subscription/processing_shop/source_product/badge 六服务均已有独立 `*_test.go`（非空占位），其闭库回退由对应测试承担。⑭ `internal/repository` 四个零覆盖真实仓储补 sqlite 内存契约：notification_preference（缺省默认 on、显式 false 落库不被默认值覆盖、upsert 单行、空入参拒绝）、challenge_claim / task_claim（唯一键 do-nothing 防双发、未命中返回 nil）、task_share（周期去重、按用户过滤闭区间计数），共 10 条；⑮ `internal/model` 纯规则函数补单元测试：申诉状态机合法/拒绝迁移、理由码集合判定、用户角色默认与 admin 判定、回收单真实来源口径、库存状态阈值三档、订阅计量码往返与未知兜底、合作 tier 佣金率、幂等键确定性，共 8 条；⑯ `internal/dto` ParseListQuery 分页契约收紧：page_size 0/负值回落默认 20、超限硬封顶 100，替换原先宽松的「≤200」断言 1 条；⑰ `internal/service/saas` 规则函数边界补测：合规报告状态机非法当前态/非法目标态与合法自循环/跨边、配额状态 79/80/99/100 边界、利用率非正计划值兜底，5 条；⑱ C 端 `dispatch.utils` 纯函数对称补 `formatRemainingKg` 非数值兜底 1 条；`api/carbon.shareQrUrl` 空链接/统一基址拼接/中文与特殊字符转义 3 条；逐字段比对 `api/notification.ts`、`types/contract.ts` 的 `RecoveryCandidate` 与后端 `model.Notification`、`NotificationStats`、`NotificationEventOption`、`CandidatePoint` JSON 契约，字段一一对应、无漂移。另：后台 `api/dispatch.ts` 的任务状态枚举/`DispatchTask`/看板 `boards`/碳汇总 `saved_carbon_kg`/团队证书类型声明与后端 `model.DispatchTask`、service 看板负载结构、carbon-summary 信封、`CertRecord` 公开子集对齐；后台 `api/notification.ts` 统计改 `total/read`（对齐 `NotificationGlobalStats`）、群发响应 `{ count }`、`audience` 为 `number[]`。两处均仅改 TS 文档声明，运行时取值未动；vue-tsc 0、后台 158 用例绿。dataintegrity 阈值、生产者链序号判定、dppval 必填类型判定均已实测变异打红 | D | 既有 `certseal/eidas/dataintegrity` 模式；Go `httptest` | 负空间用例可被变异打红；成功/失败路径契约对齐 |
| P0-02 | 守住既有闭环验收闸门：新增端点/组件必须有真实调用方 + 契约测试，禁止「写而不用」。已补 `AppealHandler` 错误映射契约测试（401/400/404/500/200 全分支，stub `AppealService`）；本轮按处理器/函数名反查 `internal/handler` 全量配对：contest（33 例，别名下两个测试文件）、gamification 401/200、WS 路由/令牌、点位公开映射空距离/凭据剥离均已覆盖；补 `GamificationHandler` 中心页/成就流的服务端 500 内部错误映射 2 条（mock 注入错误）；竞争台八端点（证据包/覆盖矩阵/申报书页/育人报告/IP 台账/外部佐证/路演稿/对账）服务错误→500 闭库契约，本轮补齐覆盖矩阵/申报书页/育人报告/路演稿/对账五端点。点位公开映射薄包装复用已测的 `Public()`，不另补重复用例 | D | 既有 `check_route_reachability`、合同测试模式 | 无死端点；路由可达性门禁保持 0 违规 |
| P0-03 | 现状判断回填代码事实：R20 清单与后续台账以 `go build/vet`、vitest、静态门禁输出为准，删除过期「已完成」误标 | D | 文档一致性门禁 `docs-integrity` | 文档引用可验证，无漂移 |
| P0-04 | 把 `make ci` 固化为合入标准（Windows 走等价脚本），本地 build/test/vet/静态门禁全绿再提交 | D | GitHub Actions + Makefile 既有链路 | 合入前门禁可复跑、结果留痕 |

### 4.3 P1（第二轮推进）

| 编号 | 改进项 | 层 | 说明 / 参考 |
|---|---|---|---|
| P1-01 | 首页「数据带合并 + 主行动按钮」方案做产品裁决稿：一屏内积分/减碳是否并为一条等高深绿数据带，右侧放「开始回收」主按钮 | A | 仅出方案与取舍，不改路由；裁决前保留双卡现状 |
| P1-02 | 首页格位收敛裁决：高频行动（AI 回收、附近回收点）留首屏，其余功能目录收二级页/个人页；与 R19 已挂起的「六宫格收敛、邀请码挪个人页」并案 | A | 沿用前轮结论，不擅自动 `HOME_CARDS` / `HOME_MENU` 配置 |
| P1-03 | 全局令牌一致性专项：核对琥珀金 `--su-accent` 的既定复用面（商城卡、成就、金币图标、任务行等），明确「奖励/亮点」语义边界；图标容器配色是否收进绿色系，作为跨页令牌评估，不单卡改 | B | 复用 Vant/Element Plus 主题变量，不自建设计 token 引擎 |
| P1-04 | 投影与描边令牌专项：评估 `--su-shadow`（`0 8px 24px rgba(31,77,51,.10)`）是否减薄、以 hairline 描边替代部分阴影分层；改动跨页统一，避免单页阴影与兄弟页打架 | B | 复用既有 CSS 变量体系，不引入新阴影库 |
| P1-05 | DPP 消费者扫码页、AI 识别/提交、兑换订单关键路径 UX 与错误边界加固 | D | 既有 ErrorBoundary / SkeletonLoader 模式 |
| P1-06 | 积分流水与碳账户可视化增强「可感知」，不新增无人调用的端点 | D | ECharts + WebSocket 既有组合（见 OPEN_SOURCE_RESEARCH §4） |
| P1-07 | 桌面宽铺壳层：本端为移动端 H5，真机 375–390 单栏；桌面浏览器演示时页面无 `max-width` 壳层、内容满铺 1280px，宫格右空与底部留白由此放大。评估是否在非移动视口给主内容区限最大宽度居中（不影响真机布局） | B | 2026-12-30 c-home-r4 灵光评审 P1-1/P1-2 归属；纯布局壳层，不碰卡片与令牌 |

### 4.4 P2（第三轮扩展）

| 编号 | 改进项 | 层 | 说明 |
|---|---|---|---|
| P2-01 | 开放 API 与白标能力 | 扩展 | 信任层稳定后再做 |
| P2-02 | 多租户 SaaS | 扩展 | 先有租户边界与权限模型 |
| P2-03 | 赛事/运营大屏与数字孪生可视化 | 扩展 | 数据可观测后再接；动画关闭、LTTB 降采样等性能基线沿用既有调研 |
| P2-04 | AI 材质识别再训练 | 功能 | 数据闭环稳定后迭代模型 |
| P2-05 | 图标体系统一为一套线性图标（24 网格、统一描边粗细、主卡深绿底 + 纸色线稿作唯一强调） | B | 素材层统一，依赖 P1-03 令牌裁决 |

### 4.5 C 层：可在后续单页迭代落地的低风险项（不碰结构/令牌语义）

| 编号 | 改进项 | 备注 |
|---|---|---|
| C-01 | 失败态警告条：`van-notice-bar` 仅在 `summaryFailed` 出现；评估去掉高饱和底色横幅、降为一行琥珀色小字提示，避免抢注意力 | **已落地**（2026-12-29 c-home-c01）：去横幅底色，`--su-warn` 深琥珀 13px 单行；**同级对齐**（2026-12-29 c-profile-tip）：`UserProfile.vue` 失败提示条按同口径降级。`OfflineTip/EmptyState` 旧硬编码留待令牌统一专项 |
| C-02 | 首页卡内留白：核对 `feature-card` 的 `padding:16px / gap:8px`，在不挤压相邻格前提下给足呼吸 | **不落地**（2026-12-29 源码/几何复核）：3 列窄卡（375px 视口下内容宽约 74px），padding 16 已是标准内边距；内部 gap 8 对应图标 40 + 标题 14 + 说明 11 三行堆叠，加到 10/12 会推高卡片、与 summary/invite 行节奏冲突，边际收益极低，属低价值像素打磨；保持现状 |
| C-03 | 首页次要文案层级：副标题/说明文字与标题的字重、墨色分档复核 | **不落地**（2026-12-29 复核）：`feature-name` 14px/600/`--su-text-1`，`feature-desc` 11px/常规/`--su-text-2`，两级字重与墨色分档齐备、无混色；说明 11px 受窄卡约束，不强行放大，保持现状 |
| C-04 | 登录页演示提示提级：紧贴主按钮、加浅底或信息图标提权重，措辞改「免注册直接进入，数据仅保存在本机」 | **部分进展**（2026-12-29）：合并重复 `.login-demo-note` 样式块、去掉降低对比度的 opacity；提示条浅底/图标提级与措辞仍挂起（产品/法务裁决） |

### 4.6 明确不做（避免低价值陷阱）

- 不新增「无人调用」的端点，不把测试用例数/页面数当核心指标。
- 不在视觉闭环里顺手改路由、入口格位、邀请码常驻位（A 层待裁决）。
- 不凭截图观感改全局色板/投影/图标体系（B 层先做跨页评估）。
- 不做无备份的大规模 Git 重写；提交只取本轮明确文件，禁止 `git add -A`。
- 不被单一框架绑架各端：后端 Go、C 端 Vue3+Vant、后台 Vue3+Element Plus、AI 识别 FastAPI，保持平台最优栈。
- 不在主仓复刻开源已有能力（骨架屏、错误边界、ECharts 看板、LCA 系数表均已调研复用，见 §6）。

---

## 5. 已挂起的前轮遗留项（并案，不重复立卡）

- **六宫格收敛 / 邀请码挪个人页**：R19-c-home 轮已判为 IA 变更，待产品裁决；与 P1-02 并案。
- **流水摘要行终态**：后端已补 `today_recycled_count` / `today_by_material`，前端摘要行已落地；明细默认收起、摘要行表达继续观察，不重复开工。
- **A11yToolbar 快捷钮常驻压内容**：控件级行为（`onScroll > 100px` 展开竖排快捷钮），三条改造路径（点球展开 / 整体左移横向 / 仅大字号或减弱运动用户自动展开）记控件 backlog，不单页改。
- **悬浮球与邀请码卡瞬时重叠**：前轮裁决「不动」——滚动瞬时态、箭头完整可点，不拿永久版面缺陷换瞬时遮挡；保留 148px 底部留白。
- **登录页挂起项（c-login R1，2026-12-29）**：① 真机微信授权 / 演示访客的按钮分态文案（当前演示环境沿用「微信一键登录」文案）；② 协议同意态与合规勾选（现 `van-cell` 两端对齐、无 checkbox、`to="#"` 占位）；③ 首屏价值主张标题（现大标题为内部系统名「循环数字孪生系统」）；④ 徽章圆底对比、琥珀单点、logo 图标语义。①③属 A/产品文案与法务裁决，②属合规决策，④并入 P1-03/P1-04/P2-05 令牌专项，均不在视觉闭环内擅改。
- **孤儿运营屏 `/dashboard`（2026-12-29 复测）**：`Dashboard.vue`（WS 实时看板）在 C 端包内无入口、直达可达，定位上属后台/调度工具，与消费者主流程无关；PC 端真正的后台看板已单独归档。待 IA 裁决：从 C 端包移除 / 并入后台 / 保留为员工扫码兜底入口；裁决前不做单页美化，也不为它补 demo 图表夹具。
- **后台派单列表 `/dispatch-list`（admin-dispatch-list，2026-12-30 闭环）**：本轮已落地距离/碳减排列右对齐 + 等宽数字、禁用改派按钮补原因 tooltip。剩余挂起：① 后端列表补用户/点位名称 join（现裸 ID，`OrderListView` 已有「名称优先 + `#id` 回落」写法可参照）；② 改派弹窗点位下拉选择器 + 改前距离/碳减排试算预览（需点位列表与试算接口，产品决策）；③ 全后台筛选交互统一（即查 vs 查询按钮）、动作色/谨慎动作色归类、表格列宽与筛选后行消失提示，并入全局交互/令牌专项，不单页拆；④ 改派备注 `maxlength` 与必填策略待产品裁决。
- **待后端拆分队列有效/过期计数（2026-12-30 m-verify-pending 二轮）**：`/m/pending-orders` 的 `total` 未拆 valid/expired，前端头部「共 n 单在等」在未分页完时只能展示已加载数；待后端补 `valid_total/expired_total` 后再校准头部文案，前端不硬凑第三套口径。
- **后台改派审计 `/dispatch-audit`（admin-dispatch-audit，2026-12-30 闭环）**：本轮已落地人工改派空备注「未填写」占位、筛选无结果空态文案、alert 文案诚实化（去掉「不可变」过度承诺）。剩余挂起：① **后端 append-only 审计留痕**——现状 `Reassign` 原地 UPDATE 同一任务行，缺独立不可变决策日志表；需后端设计每条决策一行的审计表（操作员/备注/前后点位/时间），或降级改名「派单记录」并移除留痕承诺；② 列表名称 join 与派单列表并案；③ 操作员列与状态列 1:1 冗余是否合并、订单只读链接，待确认详情页/权限后裁决。
- **争议申诉 + 通知中心（c-appeals-notify，2026-12-30 闭环）**：本轮已落地申诉截断提示、成功后清 `order_id` 防重提、深链兜底、未知状态码回落中文、订单号正则整数校验；通知中心刷新失败 catch、失败/真空态拆分、重试入口、列表守卫保留旧数据。剩余挂起：① 后端 errcode→本地化文案映射（申诉/通知冲突码当前透英文内部码，前端不得透出）；② notification store `loadList` 请求序号 / AbortController 并发防护；③ 未读态未读标识令牌化 + 暗色主题 + aria-label（并入全局令牌专项）；④ 通知 `onOpen` 关联业务跳转与重复 body toast 占位；⑤ 申诉/通知列表分页与「加载更多」入口；⑥ 跨页时间格式公共函数（显式 YYYY-MM-DD HH:mm）。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-appeals-notify/`。
- **我的兑换订单（c-exchange-orders，2026-12-30 闭环）**：本轮已落地未知状态码回落通用中文、深链兜底回首页、取消后刷新失败保留旧列表不切错误面板。剩余挂起并入上条：跨页时间格式公共函数、列表 reset/翻页并发序号守卫。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-exchange-orders/`。
- **溯源查询页（c-trace，2026-12-30 续轮闭环）**：本轮已落地徽章映射补 `DIAMOND`、阶段/徽章/审计动作三处未知码回落本地化词条。剩余挂起：① Trace 标签映射 `Object.hasOwn` 原型链键命中守卫（与代码库其他 plain lookup 并案健壮性专项）；② 跨页时间格式公共函数、深链 `router.back()` 兜底家族等沿用既有 backlog。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-trace/`。
- **游戏化中心（c-gamification，2026-12-30 续轮闭环）**：本轮已落地 `onRefresh` 按 `loadCenter` 返回值分流（成功/失败 toast，补 `gamification.refresh_failed` 四语词条）；store catch 只存 Error 对象，错误态走 ErrorBoundary 兜底通用文案，不透出英文内部 message。剩余挂起：① `loadCenter` in-flight Promise 复用 / 请求序号并发守卫（与 notification store 并案）；② 错误态按 401/5xx 分流，401 提供「去登录」出口；③ `setCenter(null)` 内存/缓存分叉待后端空 data 口径确认再核。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-gamification-refresh/`。
- **跨校联赛（c-league，2026-12-30 续轮闭环）**：本轮已落地 `load()` 返回三态（成功 `true` / 失败 `false` / 守卫早退 `'busy'`），`onRefresh` 按返回值分流：成功弹 `refreshed`、失败弹 `load_failed`、并发拦截静默不重复提示；错误态本就走 `userFacingError` 分类兜底，无英文透出。剩余挂起：页面级并发仅做拦截静默，in-flight Promise 复用 / 请求序号守卫并入 store 级并发专项；跨页时间格式公共函数、深链兜底家族沿用既有 backlog。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-league-refresh/`。
- **徽章映射双源对齐（c-trace 续轮，2026-12-30）**：本轮已给休眠组合式 `useTraceLogic.js` 补 `DIAMOND` 段位键（对齐 Trace.vue 本地映射与 `badgeRules.js` 的 `TIER_I18N_KEY`；后端枚举 BRONZE/SILVER/GOLD/DIAMOND），单测断言由「原样返回 DIAMOND」改为本地化「钻石零碳者」，未知等级样例改 PLATINUM。剩余挂起：① 单一数据源收敛——`useTraceLogic.js` 当前仅被单测引用、Trace.vue 另写本地映射、`badgeRules.js` 的 `tierLabelKey` 已在线上 MyImpact 使用；后续独立提交把 Trace.vue 的阶段/徽章/动作映射收敛到 `badgeRules.js`，休眠组合式删除或派生自它，避免三份键表再漂移；② 未知等级回落分叉统一——组合式现原样返回英文码，Trace.vue 回落 `trace.badge_unknown`，收敛时统一为本地化 unknown；③ `Object.hasOwn` 原型链守卫沿用 c-trace ①。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-trace-composable-badge/`。
- **就近回收点（c-map-nearby，2026-12-30 续轮闭环）**：本轮已落地 `load()` 返回布尔（成功 `true` / 失败 `false`），`onRefresh` 把成功 toast 挂到数据加载结果上——仅定位成功且点位请求成功才弹 `refreshed`；定位失败仍弹原因 `tipSub`；点位请求失败不补弹 toast（错误面板已呈现），401 保持无 toast。剩余挂起：错误态 401/5xx 分流给「去登录」出口、in-flight Promise 复用 / 并发序号守卫并入专项；跨页时间格式公共函数、深链兜底家族沿用既有 backlog。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-map-nearby-refresh/`。
- **AI 识别扫码（c-ai-capture，2026-12-30 续轮闭环）**：本轮已落地识别/提交两处归类函数共三处后端 `data.message` 直返的 `isUserFacingMessage` 守卫——英文绑定/参数错误（`missing image` / `invalid weight or material` 等）回退本地四语通用词，中文业务消息照常透传；4013 业务码分支与状态码优先级保持不变。剩余挂起：后端 errcode→本地化文案映射并入申诉/通知既有 ①，前端不做 code→i18n 逐条映射；in-flight Promise 复用 / 并发序号守卫并入专项。另：本轮灵光会话提交后浏览器通道压力降级、回答帧不可达未取回，裁决基于源码契约与后端可达性核验，待通道恢复回会话 `16ab9d63-760f-4c57-8379-d9ba86e5c502` 补读对账。归档见 `docs/assets/lingguang/rounds/2026-12-30-c-aicapture-server-message-guard/`。
- **后台批次护照校验抽屉（admin-passport-verify-contract，2026-12-31 闭环）**：审计发现并修复视图读取的嵌套形状与后端 VerifyDPP 扁平契约断裂——视图旧读 `verifyResult.seal/eidas/content`（后端无此嵌套对象）与 `verifyResult.rules`（后端字段为 `conformance_errors`），三层结论兜底「未返回」、规则列表不渲染；`signature?.state` 与 `valid` 本就对齐。已对齐扁平字段 `seal_valid / eidas_valid / eidas_status / content_valid / conformance_errors`；`layerText` 改为扁平 `{valid,status}` 契约，eIDAS `absent`（本就没盖）/ `indeterminate`（没法验）归 warning，不标绿也不当失败标红；新增 `ruleLabel` 只展示稳定层与规则 ID 码，后端 dppval 英文诊断 message 不直显。剩余挂起：① dppval 规则失败项中文文案本地化归后端/backlog（与 errcode→本地化映射并案），前端不做 code→文案逐条映射；② 抽屉真实渲染截图复核待后台 dev 通道（5174）恢复后补。归档见 `docs/assets/lingguang/rounds/2026-12-31-admin-passport-verify-contract/`。
- **任务中心积分徽标单位本地化（c-taskrow-badge-i18n，2026-12-31 闭环）**：`TaskRow.vue` 积分徽标原内联 `+N 分`，en/ja/ko 下残留中文；改为 `taskCenter.unit_points` 词条（zh 分 / en pts / ja pt / ko 점），与 Mall、Leaderboard 既有积分单位词条同模式。门禁：`check_i18n_keys` / `check_i18n_structure` 绿、`vue-tsc` 0 错误、TaskCenter 6/6；四语词条与组件行尾保持 HEAD 原样，无 EOL churn。归档见 `docs/assets/lingguang/rounds/2026-12-31-taskrow-badge-i18n/`。
- **路由变更读屏播报本地化（c-a11y-route-announce，2026-12-31 闭环）**：`useA11y.js` 路由播报原内联 `已进入 ${title}`，多语言下残留中文；改为 `translate('a11y.route_entered', { title })`，新增四语词条（zh 已进入 {title} / en Navigated to {title} / ja {title} を表示しました / ko {title}로 이동했습니다）。`translate` 在该组合式本就已引入，未给纯 util 引入 i18n 耦合。门禁：i18n keys/structure 绿、`vue-tsc` 0、useA11y+a11y 聚焦 77/77、全量 1087/1087；无 EOL churn。归档见 `docs/assets/lingguang/rounds/2026-12-31-a11y-route-announce/`。
- **硬编码中文存量（advisory 棘轮，2026-12-31 审计，未落地）**：`node scripts/scan_hardcoded_i18n.mjs --check` 报 37 处 / 11 文件，基线 15（2026-11-06 陈旧；该扫描不在 `fe-static`/CI 硬门禁内，属技术债计量）。分类裁决：
  ① **信任关键，待本地化**——`dppVerifyClient.js` 8 条本机验签结论 `detail`（扫描按中文分句计 20），经 `DPPScan.vue` L71 `:label="localVerify.detail"` 直显，多语言下残留中文。迁移方向：util 只回 `status`，视图按 status 映射 i18n（kid/algo 走插值）；需 8099 体验站渲染复核 + 同步单测，信任关键模块不盲改。
  ② **a11y 播报残留**——`a11y.js` L659 跳链指令 `announce('已跳至主内容')`；纯 util 刻意零依赖（不 import locale/vue），本地化需在组件/模板层兜底，不为播报文案打破该边界，挂起待 a11y 架构专项。
  ③ **界面兜底文案**——`Dashboard.vue` L174 月轴「月」、`mapMarker.js` L61 材质后缀「等 N 种」。
  ④ **内部/开发兜底，随专项收敛**——PointMap 4 个 prop 默认值（父页面 `MapNearby.vue` L64/66/69/70 已注入 i18n，default 仅开发兜底）、点位名兜底「回收点」（`mapMarker.js` L174 / `api/map.ts` L82）、`ApiError` 兜底「请求失败」（`contract.ts` L15）、`errorBoundary.ts` L99 console.error（内部日志不上屏）。
  ⑤ **品牌专有名，禁止翻译**——`mapTiles.js` L6 高德地图版权署名、`serviceArea.js` L5 `高德千舆` provider。
  存量逐条迁移收敛后再 `--update-baseline`；本轮不把基线刷成现状来掩盖缺口。

---

## 6. 开源与外部资源复用策略（不重复造轮子）

延续 `OPEN_SOURCE_RESEARCH.md` 既有结论，本轮不重造：

- **骨架屏 / 感知性能**：复用 Vant `van-skeleton` 既有 SkeletonLoader，分阶段加载 + 异常降级 + 本地缓存兜底。
- **碳减排计算（LCA）**：不引入 ecoinvent/brightway 全库；沿用 `CarbonCoefficient` 系数表 + 简单公式，系数经后台 `sys_config` / `carbon_coefficients` 热更新；赛事级精确 LCA 再独立部署 brightway 服务，由 AI 推理层调用。
- **错误边界**：复用既有 ErrorBoundary 分层兜底，不自研小程序错误框架。
- **实时看板**：Vue3 + WebSocket + ECharts 既有组合；`animation:false`、LTTB 降采样等性能约束沿用调研基线。
- **设计组件**：Vant / Element Plus 生态优先，不自研组件库；主题色走组件库 CSS 变量/主题变量覆盖。

> 后续新增功能前先在 GitHub / 博客 / 文档检索成熟实现与既有 ADR，确无复用再自研；自研结论回填 `OPEN_SOURCE_RESEARCH.md`。

---

## 7. 灵光（lingguang.com）通道在本项目的验证状态

通用操作手册见 `D:\xinjian\prompt\lingguang`（门禁 errors 0 / warns 0；版本以该仓 `package.json` 为准）。本项目侧通道状态：

### 7.1 已验证（本轮/前轮实证）

| 通道 | 状态 | 取证 / 备注 |
|---|---|---|
| 对话问答 + 结构化诊断 | ✅ | 六点 P0/P1/P2 式诊断，正文在跨域 `queryId=` iframe |
| 整图参考稿（图生参考版式） | ✅ | 1600×900 PNG，位图在第二个回答 iframe，`asap_serivce` 桶直链 GET 下载 |
| 静态 HTML 参考稿（网页报告单文件） | ✅ | 375 宽自包含 HTML，274 行 / 9,983B，0 `http`/`<link>`/`<script>`/外部 `img`；源码从回答 iframe `<pre>` 回讨、剔除 gutter 行号；归档 `r2/reference/LG-HOME-R2-002-ref-workbench-375.html` |
| 挂图上传（file-input 注入） | ✅ | 派发 addimg 按钮原生事件 → 瞬态 `input[type=file]` → File+DataTransfer + change；判据看缩略图 + chip |
| 识图核对（背景色/形态/文字） | ✅ | 低成本结构化结论，色值仅近似 |
| 源码边界审查（单模块投喂） | ✅ | 2026-12-30 admin-dispatch-list 实证：整页源码 + 实况描述一次投喂，回源码/兄弟页/后端 model 逐条核对；模型「空值渲染 0.00」判为误读（后端字段 not null default 0），不照单落地 |
| 素材归档台账 | ✅ | 26 轮 `rounds/<日期>-<页面>/`，before/after/reference + 验收记录 |

> 页面覆盖盘点（2026-12-29 浏览器复测，demo :8099 逐路由实拍）：C 端有实质内容的页面已逐页送审；剩余未闭环路由在 demo 下均为空态/错误态或已被核验员 M 端覆盖——`/appeals`（还没有申诉记录）、`/exchange-orders`（暂无兑换订单 + 去兑换好物）、`/notification`（通知列表空）、`/team-leaderboard`（暂无团队排名数据）、`/team-detail/1`（团队不存在空壳：排名 #-、0 人、暂无成员、团队目标未配置）、`/carbon-method`（核算因子未配置，空披露态）、`/notification-settings`（目录依赖服务端 fixture，demo 走 `loadError` 空态，开关行未渲染）、裸 `/certificate`（缺证书编号空态；带编号的详情页已归档）、裸 `/dpp-scan`（扫码输入壳，已归档）、`/verify-report`（重定向 `/verifier`，M 端轮次已覆盖）。这些页在补出真实 fixture 或有可评审列表态前，不再重复跑视觉闭环。
>
> 唯一非空未归档路由 `/dashboard`（`Dashboard.vue`，实时运营看板）：C 端源码内**无任何入口**（grep 无 router-link / `push('/dashboard')`），仅直达 URL 可达，属误入消费者包的孤儿运营屏；真实后台看板在 PC 端 Element Plus 后台（已归档 `2026-12-29-admin-dashboard`）。demo 下图表卡留白是 WS 快照夹具未下发 `month_series/month_label/series_started_month` 所致（数据缺口，非源码缺陷）。处置并入 §5 IA 待裁决，本轮不单页出美化参考稿；若后续要评审该屏，先给 `tools/demo-server.mjs` 的 `buildDemoSnapshot` 补齐 12 个月序列夹具再截图。

### 7.2 待验证（按价值排队）

| 优先级 | 通道 | 在塑链的用途 | 边界/风险 |
|---|---|---|---|
| 1 | 图生图 / 指尖改图（局部精修） | 拿首页 before 局部涂抹卡片/图标区，出局部美化参考，再回码 | 涂抹后快照易挂；删 path 不等于 React 态撤销；挂图有回显风险 |
| 1b | 指尖改图本项目复测（2026-12-29） | 首页归档快照进画布，验证局部精修链路 | ⚠️ 新隔离轻会话：画布挂载、两笔 drag、DOM 删 path 救快照、完成钮点亮均通；但点「完成」后涂鸦上传失败——`notSuccessImg` + 进度环 100% + 文案「修复数据加载错误」，network 0 条 `aigc_mmdata`，未取得局部改造产物。单次样本，可能是上传瞬时网络错误；待下轮换底图/换会话复，不在本轮连环重发烧配额 |
| 2 | 图生视频（照片动起来） | 关键页/动效参考短片，评估过渡与反馈节奏 | ✅ 本项目实证（2026-12-29，c-home-video R1）：首页底图 → 照片动起来 → 出 8.04s / 832×624 / 752,706B mp4，归档 `rounds/2026-12-29-c-home-video/`。进度条假卡死，成片去 `/creation?tab=video` 台账抓 `aigc_mmdata/afts/file` 直链；画幅是平台档位（非精确 16:9），只作动效节奏参考 |
| 3 | 多图融合 / 多图生视频 | 多端截图融合参考 | 必须分两次挂两张图，chip 整体切换；融合进度常卡 12%，产物去台账取 |
| 4 | 文档产物（PPT/Word/Excel/PDF） | 赛事举证材料、方案稿参考 | 文档直链是 24h 过期 OSS 签名 URL，需及时落盘 |
| 5 | 长文本按 schema 反推 | 把键表/枚举粘进去按结构出文件 | 模型自查数字不可信，验收要求贴原文 |
| — | 闪应用（可交互原型） | 与静态 HTML 参考稿区分：闪应用是平台托管可运行原型，本项目尚未取到其源码/安装包 | 闪应用台账/详情无源码导出按钮；只能截屏/录屏原型 |

### 7.3 已知边界（手册判例，本轮不重踩）

- 截图不渲染跨域 iframe 内容，正文只认 `getPageText`/iframe 探针，不拿截图当「读到回答」的证据。
- 单次输入 ≤ 8,800 字符；超了切段或走附件。
- 外站方向性结论可能反（配色、截断、链接、控件态），必须回源码/几何核对。
- 闪应用工作区快照可能 `snapshot_failed`，换轻量标签访问，不在原标签硬刚。

---

## 8. 对抗性审查（鬼才产品经理视角）

- **评委视角**：最容易被追问「数据可信度」与「业务闭环真实性」，不是功能或页面多少；答辩材料优先准备存证链、碳核算口径、核验流程证据。
- **运营视角**：最需要可审计、可导出、可解释，而不是更多菜单；看板/流水要能支撑赛事举证。
- **工程师视角**：最怕死端点 + 伪测试 + 文档漂移导致维护成本爆炸；闸门与契约测试优先于视觉翻新。
- **产品视角**：首页是「回收工作台」不是「功能陈列架」；但把它改成工作台属于 IA 演进，先裁决再动手，避免在无后端演示态下做无法复核的结构改动。

---

## 9. 固定验收闸门（后续每轮必查）

1. **真实调用方**：新增端点/组件必须有页面或测试调用，不允许写而不用。
2. **契约测试**：路径、响应、错误语义三者对齐，至少覆盖成功与失败路径。
3. **负空间测试**：验证「某事不发生」时，可用变异测试证明会红。
4. **文档一致性**：路线图/台账以代码事实回填，引用可验证（`docs-integrity`）。
5. **最小门禁**：后端 `go build ./...` + `go vet ./...` + 相关包测试；C 端 `vitest run` + 静态脚本；后台对应门禁；改动后重建 dist 再拍 after，避免旧包残留误判。
6. **Git 检查点**：只提交本轮明确文件，严禁 `git add -A`；提交信息说明价值与验收方式；归档素材按命名规范打标入库。
7. **视觉闭环纪律**：外站不碰仓库、不跑测试；参考稿只借版式，文案/数字/单位回源码；结构项不随视觉闭环落地。

---

## 10. 下一循环建议（不中断）

1. P0-01 信任层配对扫描已收敛：后端 handler/service/repository/middleware/model/dto/pkg 与 C 端/后台纯函数均逐目录核对，剩余未挂兄弟测试的五个 handler（contest/gamification/leaderboard_ws/notify_ws/point_public）已被既有覆盖测试间接承担；`evidence_service.BuildPackage` 闭库首查询/缺回收点表第二查询错误透传已有负空间用例，存证/证书端点契约负空间由 ②③⑤⑥⑪⑫ 批次覆盖。编排层其余失败回退路径多为仓储错误透传，内存库难以强制触发，暂不硬造重复用例；后续仅在出现新模块或变异测试打红时再补。已知时序敏感项：`internal/ws` `TestReadPump_PongHandler` 靠固定 sleep（50ms/200ms）等 ping/pong 回环，全量并行压力下偶发一例失败；单包隔离、3 轮复跑与全量套件复跑均绿，ReadPump 生命周期代码无缺陷，未改测试；若再次出现先复跑单包确认是否 flake，连续两轮红再把固定等待改为轮询到期判定。
2. 待产品裁决后再推进 P1-01/P1-02 首页 IA 方案；裁决前只做 §4.5 的 C 层单页低风险微调。
3. 按 §7.2 排队补验灵光局部改图（图生图/指尖改图）通道；静态 HTML 参考稿已验证归档，产物归档到对应 `rounds/` 目录并回填通用手册。
4. 补齐后端全量测试与后台单测基线记录，消除本轮未复跑项。
5. **CI 热修（2026-12-31，commit `42de727`）**：`TestNorthStarMonthlyGauge` / `TestDashboardSnapshotNorthStarUsesCalendarMonth` 在月末（12/31）红——测试用 `time.Now().AddDate(0,-1,0)` 造「上月」订单，目标月没有 31 号时 Go 把不存在的 11/31 归一化成 12/1，订单落进本月窗口，月度北极星把上月重量算进本月。已改为取上月月中 15 号中午（每个自然月都存在），云主机干净 Go 环境复现并复跑 service/metrics 全包绿，CI run `52894842907` Test(race) 与 gosec 均 success。生产月度窗口口径未改。
6. **低优边界（待计费周期真正落地时再处理）**：`subscription_service.go` 的 `BillingPeriodEnd`、`challenge_repository.go` 种子挑战的 `EndAt` 用 `now.AddDate(0,1,0)`，月末开通会把到期日滚到次月 1–3 号，单周期长度在 28–31 天间漂移；后续若做续订/到期判定，应先归一到月初再退月，或改用固定天数与「最小日」钳制，避免月末滚动。当前为种子/SaaS 脚手架，不影响现有门禁。

> 结论：项目方向总体正确，R19 的「信任层 > 可观测层 > 体验层 > 扩展层」排序继续有效；本轮灵光闭环产出的是分层 backlog 与通道验证清单，不在无裁决前提下扩大结构翻新。
