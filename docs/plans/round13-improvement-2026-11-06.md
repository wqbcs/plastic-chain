# Round 13 诊断与落地（2026-11-06）

> 上游：[round12-report-2026-11-06.md](./round12-report-2026-11-06.md)
> 本轮主线：**把"已实现但用户到不了"的存量能力接通**，并修复由此暴露的构建级缺陷。

---

## 1. 诊断（全部为实测证据，非推测）

| # | 现象 | 证据 | 本质 |
| --- | --- | --- | --- |
| D1 | `/feed/recent` 上一轮已改为真实聚合，但全仓无调用点 | `grep feed` 仅命中 `api/index.ts` 定义 | 功能实现 ≠ 功能可用，缺最后一公里 |
| D2 | 8 个已完成页面的路由在源码中 0 次引用：`/leaderboard`、`/challenges`、`/league`、`/certificate`、`/points-ledger`、`/team-leaderboard`、`/dpp-scan`、`/notification-settings` | 对 pages/ 全量 `router.push`/`to=` 检索为空 | 用户入口缺失，页面等于不存在 |
| D3 | `/map-nearby` 页面 + `getNearbyPoints` 完整，但无任何入口 | 同上 | 同上 |
| D4 | 积分流水点击明细跳 `/recycling-order`，该路由不存在 | `router/index.js` 无此路径；后端也无 `GET /recycling-orders/:id` | 死链被兜底路由静默吞成"回首页" |
| D5 | 路由守卫用前缀白名单，写的是 `'/notifications'`，实际路由是 `'/notification'` | 旧 `AUTH_REQUIRED` 数组 | 通知中心从未被门禁保护；前缀匹配还会误伤公开页 |
| D6 | `UserProfile.vue` 从未被路由/组件引用，因此从未进入构建 | 全仓 0 引用 | 「无人引用的代码」不会报错，一接上就连爆两个编译错误 |
| D7 | `vue-tsc --noEmit` 实测 0 报错 | `tmp/round13_vuetsc.log` | CI 仍挂 `continue-on-error`，防线处于"报告态空转" |
| D8 | `app.json` 的 pages/subpackages 与 vue-router 路由存在系统性漂移 | app.json 仅 3 个主包页面 + 9 个分包，缺 Certificate/Gamification/League 等 | 当前无微信原生构建脚本，暂不影响交付；作为清理项记录 |

---

## 2. 本轮落地（4 个提交）

| 提交 | 内容 | 验收 |
| --- | --- | --- |
| `5c66c74` | 首页接入真实 `/feed/recent`，抽出 `HomeFeed.vue`；后端补空库与跨日边界用例 | vitest `HomeFeed.test.js` 4 例；`TestMallGetRecentFeed_EmptyDB`、`_CrossDayBoundary` 通过 |
| `5033227` | 补齐二级入口（`@/config/homeMenu`）+ 修复积分流水死链（如实提示"订单详情暂未开放"，补 4 语言） | `Home.test.js` 入口-路由一致性 7 例；i18n 513 键缺 0 |
| `e50536b` | 打通 `/profile` 路由与入口，修复 `A11yPanel` 的 prop v-model、`LanguageToggle` 注释内标签字面量导致的 SFC 自定义块错误 | `pnpm build` 通过（此前这两个组件从未被编译）；vitest 512 例绿 |
| `81d8a19` | 打通 `/certificates`、`/planets`、`/share` 三个路由与抽屉入口；首页星球卡片改指 `/planets`、邀请行为改为跳转分享页；修复 `ShareCode` 具名导入报错与"统计失败兜底 0" | `pnpm build` 成功 10.28s；vitest 55 文件 **515 用例全绿** |

门禁实测：契约缺口 0 / AUTHZ 0 / 孤儿 95（仅告警）；i18n 缺键 0；vitest 55 文件 515 用例；`pnpm build` 成功；`vue-tsc` 0 报错。

### 2.1 本批暴露的三个"从未被编译"缺陷

这三个页面此前从未被任何路由引用，因此从未进入构建，缺陷一直潜伏：

| 页面 | 构建期报错 | 根因 |
| --- | --- | --- |
| `ShareCode.vue` | `"getInviteStats" is not exported by "src/api/index.ts"` | `api/index.ts` 只导出默认对象，方法挂在对象上；旧写法用具名导入 |
| `A11yPanel.vue` | `v-model cannot be used on a prop` | 自定义组件的 `show` 是 prop，不能用 `v-model:show` |
| `LanguageToggle.vue` | `type=van-button ... "default" is not exported` | 文件顶部 JSDoc 写了真实标签字面量，SFC 解析器把它当成自定义块 |

同类风险仍然存在：只要页面无人引用，`vue-tsc` 也扫不到它。这是 D7（`vue-tsc` 处于 `continue-on-error`）与"无引用页面不编译"叠加产生的系统性盲区。

---

## 3. 与清单的对抗性审查（本轮新条目）

| 提议 | 挑刺方反驳 | 裁定 |
| --- | --- | --- |
| 在抽屉里一次加 7 个入口 | "菜单越长越没人看，是不是把仓库结构直接投射给用户？" | **保留但收敛**：只放用户可理解的能力（主页/流水/证书/榜/挑战/联赛/护照），不做管理端与调试页 |
| 给 `/recycling-order` 新建详情页 | "没有后端详情接口，前端详情页只能展示列表已有字段，属于造需求" | **否决**，改为如实 Toast；待后端有详情接口再做 |
| 把 `vue-tsc` 立刻翻成硬门禁 | "CI 注释约定需连续 3 次 PR 零报错后由主理人拍板" | **降级为建议**：本地 0 报错已记录，翻硬门禁留待主理人，避免擅自改 CI 策略 |
| 删除 `app.json` | "无构建脚本引用，删了也行" | **暂不删**：可能有未入库的微信构建流程，先记录漂移，确认后再删 |

---

## 4. 遗留（按优先级）

**P0（功能性缺口）**
- 任务进度/领取仍为 501：需要 `user_task_progress` 表 + 核销事件接入 + 发奖事务。属跨表事务改造，必须单独立项。

**P1**
- `vue-tsc` 翻硬门禁（证据已备：本地 0 报错）。
- Home 页面文案仍是硬编码中文（4 语言仅覆盖部分页面）；把 `HOME_CARDS/HOME_MENU` 文案纳入 i18n。
- `/dashboard`、`/verifier` 保持"直链入口"策略：需确认是运营大屏/核验员专用，还是应该给 C 端入口；未确认前不擅自暴露。
- `app.json` 与路由漂移：确认微信构建流程后再调整。

**P2**
- `USER_PROFILE` 的徽章规则 `@/utils/badgeRules` 单测覆盖情况需复核（当前靠页面隐式覆盖）。
- 首页动态的 action 文案由后端拼接中文，ja/ko 场景不可翻译；若要真国际化需改成结构化字段（`material_code` + `verb`）。

**Backlog（阻塞）**
- 微信真机联调（无 AppID/Secret）、4 类人工标注、Linux 4 核 p95、真实 MySQL 压测。

---

## 5. 安全复核（本轮范围）

按 TRAE-security-review 口径复核 `09fadbe` / `5159af4` / 本批前端改动，结论：**未发现可证实可利用的问题**。

以下两点低于报告门槛，仅作加固记录：
- 演示登录（`demo:` + code）只在 `APP_ENV != production` 生效；若部署方漏配 `APP_ENV`，会以演示态运行。属配置信任边界，非漏洞，但建议部署脚本显式 `APP_ENV=production`。
- H5 演示身份在 `crypto.getRandomValues` 不可用时回退 `Math.random`；现网浏览器均具备 crypto，且演示态不承载真实资产，暂不处理。

---

## 6. R18 落地：任务中心闭环（P0 完成）

### 6.1 问题与第一性原理

上一轮遗留的 P0 是「任务进度/领取全为 501」。诊断确认：

- `TaskService.GetProgress` 恒返 0、`ClaimReward` 是空实现（`backend/internal/service/gamification/task_service.go` 原实现）；
- 若把恒 0 当真实进度返回 200，用户会看到「所有任务都没做」——而核销其实已经发生；若把空领取返回 200，就是资金级谎报；
- 根本问题不是「缺一张进度表」，而是把「进度」误当成需要单独维护的状态。**进度是对权威事件的投影**（订单、减碳、邀请、连续天数、星球），冗余落库必然与事实漂移。

因此本轮只持久化「领取」这一不可重放的副作用，进度全部实时派生。

### 6.2 改动

| 层 | 改动 |
| --- | --- |
| 领域 | `gamification` 包收敛为纯任务目录（`TaskCatalog`），删除 GetProgress/UpdateProgress/ClaimReward 三个假方法；新增 `TaskClaim` 模型与四个哨兵错误 |
| 迁移 | `00004_task_claims.go` 新建 `task_claims`，唯一索引 `(user_id, task_id, period_key)`；`migrate_test` 版本行数 4→5 并新增表断言 |
| 仓储 | `VerifiedOrderStatsForUser`、`DistinctVerifiedDaysForUser`、`CountByInviterInWindow`、`TaskClaimRepository`；`points` 抽出 `AddEarnTx` 供事务复用 |
| 服务 | 新增 `internal/service/task_service.go`：周期窗口（日/ISO 周/月/ONCE）、6 种指标派生、streak 连续天数、领取单事务 |
| 接口 | 新增 `GET /tasks/progress`；`GET /tasks/:id/progress` 返回真实进度；`POST /tasks/:id/progress` → **410**（禁止客户端自报进度）；`POST /tasks/:id/claim` 返回奖励与余额 |
| 前端 | `/tasks` 路由 + 抽屉入口；批量进度一次拉取；`metric_supported=false` 显示「暂未开放」；领取状态机与 409/412/422 可读提示 |

月度任务分组也一并展示——后端一直有 3 个月度任务，旧页面却只渲染日/周/特别，属于「数据在但用户看不到」。

### 6.3 对抗性审查

| 提议 | 挑刺方反驳 | 裁定 |
| --- | --- | --- |
| 建 `user_task_progress` 表存进度 | 「核销写入时忘了同步进度怎么办？补数据、改口径时会不会漂移？」 | **否决**。投影不应持久化；改为实时派生，单一事实源 |
| 保留 `POST /tasks/:id/progress` 供离线补报 | 「客户端能自增进度，就能自己领奖，等于刷分接口」 | **否决**，改 410。进度只能来自服务端核销 |
| 前端逐任务请求 14 次 | 「弱网下 14 个请求会让页面转很久，且部分失败会显示半套数据」 | **改成批量接口**，一次成功/一次失败，状态一致 |
| share 任务先按 0 进度展示 | 「用户会以为分享没生效，实际是根本没统计」 | **如实标注 metric_supported=false**；该任务目前不可完成的问题转入下一轮处理 |
| 领取失败自动重试 | 「412/422 是确定性失败，自动重试只会放大无效请求」 | **不重试**，按状态码给可读文案 |

### 6.4 实测门禁

| 门禁 | 结果 |
| --- | --- |
| `go test -race ./...` | 全绿（日志 `docs/plans/round13-go-test.log`） |
| 契约审计 `audit_contract.py --strict` | 缺口 0 / AUTHZ 0 / 孤儿 94（新接口被前端调用，孤儿少 1） |
| i18n 键检查 | 缺键 0 |
| `check_git_refs.py` / `check_homoglyphs.py` | 通过 |
| C 端 `vitest --coverage` | 55 文件 **518 用例全绿**，覆盖率阈值通过 |
| C 端 `pnpm build` | 成功 9.29s |
| 管理端 `vitest` + `build` | 53 用例全绿，构建成功 |
| `vue-tsc --noEmit` | 0 报错 |
| `docker compose config` | **环境无 docker，跳过**（记入 backlog，非代码问题） |

### 6.5 提交

- `be65321` 后端：进度派生 + 领取事务 + 迁移 + 测试
- `46d2d45` 前端：真实进度/领取 + 路由入口 + 测试

### 6.6 本轮新发现（下一轮输入）

- **P1 share 任务不可完成**：目录里仍挂着一个没有埋点、永远无法完成的任务，用户会一直看到「暂未开放」。要么接分享事件（前端分享动作 → 服务端记账），要么先把该任务下线。不能长期展示一个不可完成任务。
- **P1 任务语义冲突**：`22 解锁第一颗星球` 标成 MONTHLY，但星球解锁是累计减碳的 ONCE 事实，按月重置没有意义；应改为 ONCE。`1 首次回收（DAILY）` 与 `31 完成首次回收（ONCE）` 奖励叠加，需产品确认是否重复激励。
- **P2 孤儿端点**：`GET/POST /tasks/:id/progress` 前端已不再调用（批量接口替代），POST 是刻意保留的 410。若确认无第三方调用，可删除并同步契约清单。
- **P2 部署门禁环境缺失**：docker 未安装，本环境无法验证 compose 配置；需在 CI 或部署机补跑。
