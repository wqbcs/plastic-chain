# Round 21 · R14 条目代码实测核对与安全清障闭合（2026-12-29）

> 方法学沿用 R14 §1.4 教训：**以代码与可执行门禁为唯一事实来源，不继承旧台账的"已完成"口径**。
> 本轮先跑通当前门禁基线，再逐条对照 `docs/R14-improvement-roadmap.md` 需求池核代码落地证据，
> 把"四层齐备中间空心"和"文档说做了、代码没有"两类问题分开标注；随后闭合两个 S 级遗留。

---

## 0. 本轮基线（2026-12-29 实测）

| 端 | 命令 | 结果 |
| --- | --- | --- |
| 后端 build | `go build ./...` | exit 0 |
| 后端 vet | `go vet ./...` | exit 0 |
| 后端 test | `go test ./...` | exit 0（全部 ok，无 fail） |
| C 端单测 | `pnpm exec vitest run` | **91 文件 / 1025 例全绿**，时长 453s |

> 后台（frontend-mini-component）单测本轮未重跑；R14 核对以后端路由、C 端源码与依赖清单为准。

## 1. 定位反思（第一性原理 / 奥卡姆剃刀 / 对抗性自审）

- **项目定位**：校园 / 社区软塑「回收 → 再生 → 消费 → 再回收」微循环的**可信数据基础设施** + 多端业务前台。
- **核心价值**：信任层——每次回收 / 再生 / 减碳都可追溯、可审计、可校验（哈希链 + Merkle 证明 + eIDAS 签章 + 一致性校验，对齐 ESPR/DPP/GS1）；最硬的一条是「不必信任平台」，护照携带 Ed25519 对外签名、公钥免密钥公示。
- **方向复核**：R14 结论成立且未跑偏——项目已 119+ 端点、91 个前端测试文件，**再加功能的边际收益递减**。主线仍是让已有数据「可信、可解释、可举证」，而不是第 120 个端点。
- **低价值打磨陷阱（本轮继续规避）**：不再新增积分 / 徽章 / 排行榜数量，不再往 C 端首屏塞分析型可视化；不引入 DataV/DataEase/brightway2/casbin/ES 等 R14 负面清单已否决的重型方案。

## 2. R14 条目代码实测核对表

> 状态：✅ 已落地（有路由 / 源码 / 测试证据）｜🟡 部分落地（后端或前端单侧缺）｜⬜ 未落地。
> 证据列给出可复核的路由 / 文件路径。

### 2.1 批次 1 · 信任地基 + 安全清障

| 编号 | 条目 | 状态 | 代码证据 / 缺口 |
| --- | --- | --- | --- |
| UX-8 | 投放前规则透明与积分预估 | ✅ | `POST /recycling-orders/preview`（`recyclingHandler.PreviewOrder`） |
| FE-11 / FE-15 | 积分与碳流水账本 | ✅ | `GET /points/ledger`（`userHandler.ListPointsTransactions`）；C 端 `points_ledger` 路由 + `pointsLedgerFilters.test.js` |
| CO-5 | 碳核算方法学披露 | ✅ | `GET /carbon/methodology`（公开组 + `/open`）；系数溯源字段已入 `carbon` 域 |
| OP-6 | 写接口幂等防重 | ✅ | `middleware/idempotency.go` + `idempotency_db.go` + `model/idempotency_record.go` + 仓储与测试 |
| OP-5 | 全局操作审计日志 | ✅ | `GET /admin/audit-logs`（`middleware.AuditLogQuery`）；审计中间件对 admin/m 非 GET 落库 |
| SEC-1 | 脱敏 UTF-8 安全 | ✅ | `pkg/crypto/aes.go`：`MaskName`/`MaskAddress` 已 rune 级切片；`mask_test.go` 断言 `utf8.ValidString` |
| SEC-2 | JWT 密钥长度 + 算法白名单 | ✅ | 本轮闭合，见 §3.1；`MinJWTSecretLength=32`、`ValidJWTAlgorithms=[HS256]`、解析端挂 `WithValidMethods` |
| SEC-3 | C 端路由守卫与未登录引导 | ✅ | `router/index.js` `beforeEach` + `requiresAuth` / `requiresVerifier` meta |
| SEC-4 | 核心盲区包测试补盲 | ✅ | `app/config/dto/model/errcode/jwt/crypto` 等包本轮 `go test` 均有 ok 测试文件（R14 所列零覆盖已补齐） |
| SEC-5 | pprof / metrics 生产裸奔收敛 | ✅ | pprof 仅 `127.0.0.1` 诊断端口、默认关；`/metrics` 留主引擎（compose 内网 scrape，有意决策，见 `app.go:897` 注释） |
| SEC-6 | 未调用认证端点处置 | ✅ | `auth` 组仅剩 `refresh/logout/wechat-login`；`login`/`register` 已删 |
| UX-11 | 满意度聚合端点路径修复 | ✅ | `GET /admin/satisfaction/aggregate`（`satisfactionHandler.Aggregate`） |

### 2.2 批次 2 · 赛事举证

| 编号 | 条目 | 状态 | 代码证据 / 缺口 |
| --- | --- | --- | --- |
| OP-8 | 后台数据导出（ZIP+XLSX+CSV） | ✅ | `go.mod` 引入 `xuri/excelize/v2 v2.11.0`；`internal/service/evidence_service.go` 生成多 sheet XLSX + ZIP，`evidence_service_test.go` 可复现 |
| SP-6 | 赛事举证数据包一键导出 | ✅ | `/competition/evidence-package`、`coverage-matrix`、`application-sheet`、`talent-report`、`ip-ledger`、`pitch-sheet`、`reconciliation` 等端点齐全 |
| SP-8 | 数据可信度与反作弊评分 | ✅ | 规则内核 + 落库 + 仓储检索 + 提交回路 + 后台风险端点与徽章闭环，见 §3.5；热配置接线 / 看板占比 / 举证引用 / 人工复核标记为后续增强 |
| SP-7 | 五维自评看板 | ⬜ | 后台未见「赛事自评」维度页（自动取数 + 人工证据槽 + 权重可配置）。本轮未逐文件核，下一批推进时复核 |

### 2.3 批次 3 · 触达与现场健壮性

| 编号 | 条目 | 状态 | 代码证据 / 缺口 |
| --- | --- | --- | --- |
| FE-9 | 回收点实时状态与可交投标识 | ✅ | round20 §9 已落地 `accepted_materials` / `last_cleared_at` / 清运天数 / 材质 fail-open 筛点 |
| FE-10 | 争议申诉与工单闭环 | ✅ | 后端 `Appeal` 模型 + 状态机（OPEN/RESOLVED/CLOSED）+ 仓储/迁移 00014 + service/handler 6 条端点；C 端 `/appeals` 提交/列表/详情 + 驳回卡入口 + 抽屉菜单；后台申诉工单列表/裁决/概览；裁决经站内通知回告，非法状态迁移拒写并有单测。前置改造 00015：`recycling_orders.reject_reason_code` 结构化四类枚举，M 端扫码驳回传码、C 端按本地语言映射。遗留：证据图 `image_urls` 前端未接上传；超时率暂未进 `/metrics`；`due_at` 超时首版仅高亮未自动关闭 |
| FE-13 | 微信订阅消息离线触达 | ⬜ | 后端无 `subscribeMessage.send` / 授权表；注意 `subscription_service.go` 是 **SaaS 计量计费**，与微信订阅消息同名不同物，勿混淆 |
| OP-9 | 弱网请求队列与断线重放 | ⬜ | C 端无 `offlineQueue`；依赖 OP-6 幂等（已就绪），入队 / 重放 / 去重 / 超限丢弃 / 过期清理均未实现 |
| SP-10 | 大屏投影自适应与断网兜底 | ✅ | 本轮闭合，见 §3.4；C 端 Dashboard 既有 `getCache/setCache` 三后端（wx.storage/localStorage/内存）落本地快照；后台 BigScreenView 补本地快照持久化 + ECharts resize 跟随；固定设计稿 transform scale 未采用（当前为流式 grid，非 1920×1080 固定稿，不强上 scale） |

### 2.4 批次 4 · 包容与体验

| 编号 | 条目 | 状态 | 代码证据 / 缺口 |
| --- | --- | --- | --- |
| UX-6 | 小程序原生无障碍 | 🟡 | C 端 72 处 `aria-label/role/aria-hidden` 分布 19 文件，基础已铺；**后台**未接 axe-core（devDeps 无）；C 端未全覆盖、未跑读屏闭眼流程 |
| UX-7 | 大字号 / 减弱动效 | ✅ | `utils/a11yPrefs.js` + `--fs-scale` / `--motion-scale` + `A11ySettings.vue` + `GameFx` reducedMotion；`a11yPrefs.test.js` / `a11ySettings.test.js` 覆盖 |
| UX-9 | 首屏性能与分包治理 | ✅ | `vite.config.js` 按 `app.json` 分包清单 `manualChunks`；首屏预算门禁 `check_first_screen_budget.mjs` 在（round20 §14 已收紧到 560KB/200KB） |
| FE-12 | 游戏化反疲劳与动机重构 | ⬜ | 连胜补签 / 奖励衰减上限 / 信息式文案改造 / 个人总榜降曝光——本轮未核到对应实现，下一批复核 |
| CO-6 | 环境效益等价物换算 | ✅ | `GET /carbon/equivalents` |
| CO-8 | 碳系数按路径更新前端接入 | ✅ | 本轮闭合，见 §3.3；后端 `PUT /admin/carbon-coefficients/:material` 早就在；前端 `api/carbon.ts` 补 `updateCarbonCoefficient` PUT、接口类型对齐后端真实字段，视图按主键分流 PUT/POST，契约测试覆盖两条保存路径 |

### 2.5 批次 5 · 治理与长尾

| 编号 | 条目 | 状态 | 代码证据 / 缺口 |
| --- | --- | --- | --- |
| OP-7 | 细粒度 RBAC 角色模型 | ⬜ | 仍为二元 `AdminAuth` / `MAdminAuth`；无 `role_permissions` / `RequirePerm`（R14 定 P2，角色 ≤6 自研即可，保留多校区反转条件） |
| OP-10 | 依赖许可证与 SBOM 清单 | ⬜ | 无 `docs/SBOM.md`；`go list -m` / `npm ls` 未生成清单，无 GPL/AGPL/SSPL 告警门禁 |
| OP-11 | 已跟踪 .env 退出版本控制 | ✅ | 核对闭环，见 §3.2；与 R14 旧建议有一处裁决反转 |
| UX-10 | 关键操作二次确认与可撤销 | 🟡 | `POST /exchange-orders/:id/cancel` 已在；`cancellable_until` 窗口与确认封装待核 |
| FE-14 | 商城与订单搜索筛选 | ⬜ / 低优先 | 数据量未到痛点，R14 定 P2 |
| SP-9 | 中英双语展示层 | ⬜ / 低优先 | 取决于是否走国际赛道；C 端已有四语词条体系，大屏 / 证书 / 首页英文待补 |
| CO-7 | 机构侧 ESG 数据摘要 | ⬜ / 依赖 OP-8、SP-6 | 后置 |

## 3. 本轮闭合项

### 3.1 SEC-2：JWT 解析端算法白名单（代码改动）

- **缺口**：签发端用 `SigningMethodHS256`、常量 `ValidJWTAlgorithms=[HS256]` 已定义，但 `parseClaims` 调 `jwt.ParseWithClaims` 时**未挂 `jwt.WithValidMethods`**，解析端算法白名单未生效。
- **改动**：`pkg/jwt/token.go` 解析调用补 `jwt.WithValidMethods(ValidJWTAlgorithms)`；`pkg/jwt/token_test.go` 新增 `TestRejectNonWhitelistedAlgorithms`（alg=none、alg=HS384 恶意令牌必拒）。
- **负向自检（诚实记录）**：临时移除白名单选项后，两个探针仍 PASS——说明拦下它们的同时还有 v5 默认的签名 / 类型校验；白名单由标准选项强制，探针定位为「恶意 / 非本平台令牌必拒」的回归防护，不夸大为「测试单独证明了方法拦截」。
- **门禁**：`go build/vet/test ./...` 全绿。

### 3.2 OP-11：.env 跟踪核对（裁决反转，不改代码）

- **R14 旧建议**：4~5 个 `.env` 用 `git rm --cached` 退出跟踪。
- **实测核对**：
  - 后端 `backend/.env` 在磁盘但已被 `.gitignore` 忽略、**未跟踪** ✅；
  - 前端 5 个 `.env`（admin `.env`/`.env.development`；mini-program `.env.demo`/`.env.development`/`.env.production`）被跟踪，但内容仅 `VITE_API_BASE_URL` / `NODE_ENV` / 注释掉的瓦片配置，**无任何密钥**；
  - `.gitignore` 第 40–50 行是**后来的显式裁决**：前端这些属「非机密构建配置，应当继续被跟踪」，与 R14 旧建议冲突。
- **裁决**：以更新的 `.gitignore` 决策为准，**不执行 `git rm --cached`**；后端密钥类配置已忽略、`.env.example` 模板齐全，无定时炸弹。OP-11 前端部分维持现状。

### 3.3 CO-8：后台碳系数按材质更新前端接入（代码改动）

- **缺口**：后端 `PUT /admin/carbon-coefficients/:material` 早就在（复用 `Upsert` handler），但后台 `api/carbon.ts` 只有 get/post/import/export，且 `CarbonCoefficient` 接口是瘦版（material/source/value/unit），与后端真实字段脱节；视图保存一律走 POST，没有按材质更新入口。
- **改动**：
  - `api/carbon.ts`：接口类型对齐 `model.CarbonCoefficient`（四个因子值 + factor_unit/is_active/source/source_name/standard_version/source_url/boundary/uncertainty_note/effective_from/effective_to）；补 `updateCarbonCoefficient(material, payload)` → `http.put('/admin/carbon-coefficients/:material')`；`list` 返回类型修正为 `{ coefficients }` 信封。
  - `CarbonFactorView.vue`：保存按主键分流——有 `id` 的落库行走 PUT 按材质更新，新增 / 内置未落库行（无 id）走 POST 首次落库。
  - 契约测试：`adminEnvelopeContract.test.js` 补 PUT 薄封装透传用例 + 两条视图交互用例（落库行 PUT、未落库行 POST，且互斥不串调用）。
- **门禁**：后台 `vitest run` 12 文件 139 例全绿；`vue-tsc --noEmit` 类型检查 exit 0。

### 3.4 SP-10：大屏断网快照兜底与自适应（代码改动）

- **现状核对**：C 端 `Dashboard.vue` 已用 `utils/cache.ts`（wx.storage → localStorage → 内存三后端）落 `dashboard.latest` 快照，冷启动先读缓存、WS 失败不白屏，这部分既有落地；缺口在后台 `BigScreenView.vue`——只走 HTTP 首帧 + WS 流，**快照不落本地**，刷新后若 HTTP 失败且 WS 未连上即空白；ECharts 也未挂 resize。
- **改动**：
  - `BigScreenView.vue`：快照写入 `localStorage`（key `admin_bigscreen_latest`，try/catch 容错配额）；冷启动先 apply 本地上一张，再拉 HTTP 覆盖；HTTP/WS 失败不清空本地；挂 `window.resize` → `chart.resize()`，卸载摘除。
  - 全链路判 `typeof window/localStorage`，node 测试环境不抛 ReferenceError。
  - 契约测试补一条：预置本地快照、HTTP reject 时个人榜仍渲染本地行。
- **未采用项（奥卡姆剃刀）**：R14 提到的「固定设计 transform scale 自适应」未落地——当前大屏是流式 grid + 弹性列，并非 1920×1080 固定稿；强上 scale 会引入固定宽高比换算与居中偏移，得不偿失。ECharts resize 已覆盖投屏尺寸变化。
- **门禁**：后台 `vitest run` 12 文件 140 例全绿；`vue-tsc` exit 0。

### 3.5 SP-8：反作弊评分（规则内核 + 落库 + 后台复核闭环）

- **范围切分（分层解耦）**：SP-8 拆成「业务内核纯函数」与「外围落库 / 展示 / 举证对接」两层。内核自包含、零新依赖、不访问仓储、不落库、不发网络请求；外围层本轮已一并接上，风险单可落库、可检索、可在后台复核。
- **规则**（基于 `RecyclingOrder` 既有字段，阈值内置缺省、可由 SysConfig 热配置覆盖）：
  - `WEIGHT_OUTLIER` 单单重量 ≥ `MaxWeightKg`（缺省 20kg）→ +60；
  - `LOW_AI_CONFIDENCE` AI 置信度存在且 < `MinAIConfidence`（缺省 0.6）→ +20；
  - `DECLARED_ONLY` 纯客户端声称点位且重量 ≥ `DeclaredHeavyKg`（缺省 5kg）→ +15；
  - `RAPID_BURST` 短窗口内同用户订单数 ≥ `BurstMaxCount`（缺省 5）→ +25；
  - `DEMO_SOURCE` 演示 / 测试数据单独打来源标记，**不计风险分、不计入对外口径**。
- **产出**：`FraudReport{RiskScore 0–100, Level OK/WATCH/RISK, Flags[]}`；`OK`=0、`WATCH`=1–39、`RISK`≥40；分数封顶 100。规则码用显式字符串（直接进举证包 / 后台列表，现场可读，不用枚举整数）。
- **后端落地**：
  - 内核：`internal/service/fraud_scanner.go` + `fraud_scanner_test.go`（9 例）。
  - 模型：`RecyclingOrder` 补 `risk_score/risk_level/risk_flags/risk_scanned_at`；migration `00013_recycling_orders_risk.go` 幂等补列（MySQL/sqlite 同构）。
  - 仓储：`UpdateFraudResult` 落结论、`ListRiskOrders` 按风险分倒序检索、`CountRiskByLevel` 分组计数、`CountRecentByUser` 短时多单信号；仓储测试 4 例。
  - 回路：`SubmitOrder` 落库前 `applyFraudScan` 调用扫描器并写回订单；仓储抖动时信号回退 0，不阻断下单；service 接线测试 2 例。
  - 端点：`GET /admin/recycling-orders/risk`（风险单列表）、`GET /admin/recycling-orders/risk/overview`（风险概览）；handler 测试 2 例。
- **前端落地**：`api/admin.ts` 补风险字段类型 + `listRiskOrders`/`getRiskOverview`；`VerifyReviewView.vue` 表格加风险徽章列（RISK 红 / WATCH 橙 / 正常弱化）、详情弹窗展示风险判定与规则码；契约测试补 api 封装与行数据断言。
- **剩余子项（下一轮）**：阈值接 `sys_config` 热配置（复用 `readIntConfig` 缺失回退默认范式）；DashboardView 风险单占比卡片；SP-6 举证包引用「风险单占比」；可再补核验员集中度、设备指纹多账号、重量与 AI 材质区间不匹配规则（视字段可得性）；人工复核标记（已复核 / 已排除）闭环。
- **门禁**：后端 `go build/vet/test ./...` 全绿；后台 `vitest run` 12 文件 141 例全绿、`vue-tsc` exit 0。

## 4. 剩余缺口优先级（下一批入口）

按 R14 排序逻辑（信任优先 → 赛事杠杆 → 依赖拓扑 → 零依赖 / S 级）：

1. **SP-8 反作弊评分（P0，M）· 核心闭环已落地**：规则扫描器 + 落库 + 仓储 + 提交回路 + 后台风险端点与徽章已就绪（§3.5）。下一轮增强：阈值接 `sys_config` 热配置、DashboardView 风险占比卡片、SP-6 举证包引用风险单占比、人工复核标记闭环；可再补核验员集中度 / 设备指纹多账号 / 重量与 AI 材质区间不匹配规则（视字段可得性）。
2. **FE-10 申诉工单（P1，M）**：先核 `RejectOrder` 结构化理由码下发，再立 `Appeal` 状态机 + C 端 / 后台闭环。
3. **FE-13 微信订阅消息（P1，M）**：先确认模板类目可达性（待确认问题 6），未授权降级站内通知；后端用标准库 `net/http`，零 SDK。
4. **OP-9 离线队列（P1，M）**：依赖 OP-6 已就绪；仅幂等安全的 POST 入队，携带原始 `Idempotency-Key` 重放。
5. **OP-10 SBOM（P2，S）**：`go list -m -json all` + `npm ls --json` 生成清单，GPL/AGPL/SSPL 告警；标注 axe-core 类 devDependency 不进运行时。
6. **OP-7 RBAC（P2，M-L）**：角色 ≤6 自研 60–100 行映射；出现多校区 domain 隔离再反转评估 casbin。

## 5. 负面清单（继续生效，勿重复讨论）

- ❌ 引入 a11y overlay / DataV / DataEase / brightway2 / openLCA / casbin（本轮）/ ES / three.js / Cesium。
- ❌ 继续堆积分、徽章、排行榜数量；往 C 端首屏加分析型可视化。
- ❌ 把 SaaS 计量计费 `subscription_service` 误当微信订阅消息。
- ❌ 凭 R14 台账标注「已完成」，一切以代码路由 + 前端调用 + 测试为准。

## 6. 本轮未核清、下一批先复核的点

- SP-7 五维自评看板、FE-12 反疲劳机制：本轮只做了存在性 grep，未逐文件核实现细节。
- SP-10 固定设计稿 `transform: scale` 自适应是否已落地。
- UX-10 `cancellable_until` 窗口与二次确认封装完整度。
- FE-10 `RejectOrder` 结构化 `reject_reason_code` 是否已下发 C 端。
