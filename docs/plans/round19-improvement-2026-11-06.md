# Round 19 诊断与改进清单（2026-11-06）

> 输入快照：`39aab57`（R18 任务中心闭环）。工作区干净；上一轮门禁全绿。
> 本文档先落盘结论，再按清单小步实现，避免长会话中断导致结论丢失。

## 1. 现状复核（实测，不凭印象）

| 项 | 实测 |
| --- | --- |
| 分支 / 工作区 | 干净，最近提交 `39aab57` |
| 后端 | `go test -race ./...` 全绿（日志 `docs/plans/round13-go-test.log`） |
| C 端 | vitest 55 文件 518 用例通过；`pnpm build` 成功 |
| 管理端 | 53 用例通过；构建成功 |
| 契约 | 缺口 0 / AUTHZ 0 / 孤儿 94 |
| i18n | 缺键 0 |
| 未验证 | `docker compose config`（本机无 docker，记 backlog） |

R18 之后任务中心已打通：进度实时派生、领取同事务、前端路由与入口齐全。本轮不再重复诊断已完成项，直接进入新发现的真实缺陷。

### 1.1 本轮落地状态（滚动更新）

| 项 | 状态 | 证据 |
| --- | --- | --- |
| P0-1 星球任务月度刷分 | 已修复并提交 | `226be7f`（任务 22 改 ONCE + 跨月重复领取测试） |
| P0-2 星球奖励从未发放 | 已修复并提交 | `226be7f`（阈值跨越发奖 + 幂等测试） |
| P1-1 分享任务不可完成 | 已完成并提交 | `f1966ef`（`task_shares` 按日去重 + `POST /tasks/share` + 前端真实上报） |
| P1-2 页面可达性盲区 | 已完成并提交 | `8e4a878`（页面/路由双向结构测试） |
| P1-3 积分经济测算 | 文档已产出 | [round19-points-economy-2026-11-06.md](round19-points-economy-2026-11-06.md) |
| P1-5 分享页承诺与实现不符 | 已纠偏 | 邀请奖励/首投加倍/徽章门槛三条文案按代码事实修正 |
| P1-6 邀请明细永远为空 | 已修复 | `GET /invite/stats` 返回脱敏邀请明细；前端此前从未赋值 `invitedUsers` |
| P1-4 i18n 硬编码 | 已加非阻断计量 | `scripts/scan_hardcoded_i18n.mjs` + 基线（772 处/60 文件） |
| P1-7 通知订阅目录与实现漂移 | 已修复 | `Settings` 只返回真实 Notify 事件；前端不再自造默认目录；守卫测试防漂移 |
| P2-2 app.json 登记不存在的页面 | 已修复 | 删除 `carbon`/`saas` 虚构分包；新增「登记页面必须存在」结构测试 |
| P1-8 订阅开关只在本地生效 | 已修复 | 迁移 `00006` + `Notify` 偏好过滤 + `GET/PUT /notifications/preferences` + 前端服务端持久化 |
| P1-9 积分流水筛选器多数永远为空 | 已修复 | 6 个历史筛选项只保留 1 个真实值；改为 9 个实际 source_type + 静态守卫测试 |
| P1-10 SaaS 配额中间件从未挂载 | 未决（记录） | 中间件、计划配额、用量统计都有，但 `tenant_id` 从未写入上下文，路由也没挂 |
| P1-11 首页接口失败时显示 0 | 已修复 | 积分/碳减排分别用 `--` 标记失败态，并显示提示条，不再把默认 0 当真实值 |
| P1-12 个人页失败会把已得徽章翻成未得 | 已修复 | 碳量/证书失败时只显示 `--` 且跳过重算，保留上一次结果 |
| P1-13 个人页徽章目录与服务端不一致 | 已修复 | 改为渲染 `GET /profile/badges`；删除 5 个虚构徽章；加一致性守卫 |

### 1.2 横向复诊：假数据 / 永远为空 / 桩能力（2026-11-06）

本轮对 C 端页面与后端服务做了一次「承诺 vs 实现」横向扫描，结论：

- **无「永远为空」的关键页面**：Challenges / Leaderboard / League / MapNearby /
  CertificateCenter / ExchangeOrders / PointsLedger 的列表数据均来自真实接口，
  空态使用 `van-empty`，没有用假条目填充。
- **发现一处「自造目录」**：`NotificationSettings.vue` 在接口失败时用本地
  `defaultTypes()` 渲染一份硬编码目录；后端 `Settings` 同时硬编码了一份与真实
  发通知调用点不一致的目录（见 P1-7）。已在本轮修复。
- 其余 `ref([])` 均为正常初始值，后续在 `onMounted` 中由接口赋值，无「声明后
  从未赋值」的孤儿状态。


## 2. P0：经济与承诺级缺陷

### P0-1 月度星球任务被永久刷分

**现状证据**：`backend/internal/service/gamification/task_service.go` 中任务 22
（`解锁第一颗星球`）被定义为 `MONTHLY`，`Metric=planet`、`Target=1`、
`RewardPoints=1000`；而 `progressFor` 的 planet 口径按**累计减碳**返回已解锁星球数
（单调不减）。

**问题本质**：一个单调不减的指标配一个按月重置的周期 = 用户解锁水星后，每个月
都能再领 1000 积分，且永远完成。这是可无限重复领取的经济漏洞。

**第一性原理判断**：星球解锁是一次性事实，不是月度行为。周期语义必须与度量语义
一致。

**建议做法**：任务 22 改为 `ONCE`；周期键固定 `ONCE`，领取一次后永久不可再领。

**成本**：极小（一行定义 + 单测）。

**验收**：改期后同一用户跨月重复领取返回 409；`taskPeriodOf("ONCE")` 恒为 `ONCE`。

### P0-2 星球页承诺「解锁得积分」，后端从未发放

**现状证据**：
- `backend/internal/service/gamification/planet_service.go` 每颗星球定义
  `RewardPoints`（水星 100 … 海王星 20000）；
- `frontend-mini-program/src/pages/PlanetUnlock/PlanetUnlock.vue` 展示「解锁可得 X 积分」；
- 全仓检索 `PLANET_UNLOCK` / 星球发奖逻辑：**不存在**。`OnRecycleVerified` 只发
  每日首投加倍、等级/里程碑事件，从不调用 `AddEarn` 给星球奖励。

**问题本质**：对外承诺了一个从未兑现的奖励，比「暂未开放」更严重——用户按页面
预期行动，却永远拿不到积分。

**第一性原理判断**：奖励应在「阈值被跨越」的那一刻发放；跨越是天然幂等的事件
（`prevKg < threshold <= totalKg`），不需要额外去重表。

**建议做法**：在 `OnRecycleVerified` 中比较发放前后的累计减碳，跨越哪颗星球就发
哪颗的积分，并广播 `PLANET_UNLOCK` + 站内通知。历史用户不回补（本轮无生产数据
证据，避免误发；如后续确认有存量用户，再做一次性对账任务）。

**成本**：小（服务 + 装配 + 单测）。

**验收**：5kg→12kg 发放水星 100 分且只发一次；13kg→15kg 不重复发；跨 30kg 时
只发金星 300 分；积分流水 `source_type=PLANET_UNLOCK` 可审计。

## 3. P1：功能闭环与系统性盲区

### P1-1 分享任务永远无法完成

**现状证据**：任务 5（`分享给好友`，DAILY/share/目标 1）在 R18 后通过
`metric_supported=false` 如实显示「暂未开放」，但任务仍挂在页面上，用户永远无法
完成也永远无法领取。

**问题本质**：展示一个不可完成的任务 = 持续制造挫败感；长期保留「暂未开放」不是
诚实，而是未完成品的常态化。

**第一性原理判断**：分享是真实发生的客户端动作，可以由客户端上报，但必须服务端
按周期去重，否则就是无限刷分入口。

**建议做法**：新增 `task_shares`（唯一键 `user_id + period_key`）与
`POST /tasks/share`（渠道白名单），分享页在真实分享动作后上报；进度口径改为
「本周期是否有分享记录」。每日最多计 1 次，20 分/天，风险可控。

**成本**：中（模型 + 迁移 + 仓储 + 服务 + 接口 + 前端 + 测试）。

**验收**：同一天重复上报只留一条记录、进度仍为 1；次日重置；未上报时进度 0；
share 任务的 `metric_supported` 变为 true。

### P1-2 未被路由引用的页面是构建盲区

**现状证据**：R18 的 `TaskCenter.vue` 此前完整存在却从未被路由引用，`pnpm build`
不会编译它，因此其中 `ShareCode` 式的具名导入错误可以长期潜伏（R13 已实际发生
过一次构建期错误）。当前仍无法从 CI 证明「每个页面都被引用/编译」。

**问题本质**：构建只覆盖可达子图；不可达代码的编译错误不会暴露。

**建议做法**：新增一个结构性测试：扫描 `src/pages/**/*.vue`，凡不在
`src/router` 的懒加载引用中、也不在允许清单（如分包/实验页）内的，直接失败。
成本小，收益是永久性的。

**验收**：新增未被引用的页面会让测试失败；现有页面全部通过（允许清单需显式
列出理由）。

### P1-3 积分经济缺少总量视角

**现状证据**：R18 任务目录中每日任务奖励合计 280 分/天，另有周/月/ONCE 大额奖励；
星球奖励上限合计 **38900** 分（原文 38600 为手工估算错误，已按
`planet_service.go` 逐项复核修正）。全仓没有「单用户单日积分上限」或通胀评估文档。

**已完成**：测算已写入 [round19-points-economy-2026-11-06.md](round19-points-economy-2026-11-06.md)。
关键实测：seed 中的 `points_cap_per_day=500` 与 `points_per_kg_clean=100` **从未被任何代码读取**；
稳态用户日收益约 406 分，低价商品（30–100 分）约 0.07–0.25 天即可兑换。

**问题本质**：任务、星球、邀请、基础回收分多头发放，没有统一预算约束；兑换商城
的价格体系可能被击穿。

**建议做法**：先产出「积分来源/去向与日上限」测算表（文档），再决定是否引入
`SysConfig` 日上限与降级系数。不要先写代码。

**验收**：文档给出各来源日均/上限估算、与商城价格的比值、建议阈值。

### P1-7 通知订阅目录列了不存在的通知、漏了真实存在的通知

**现状证据**：
- `handler/notification_handler.go` 的 `Settings` 硬编码 6 类事件：投递成功、积分到账、
  排名变化、赛事开始、核验通过、异常上报；
- 全仓非测试代码里真实调用 `Notify` 的只有 3 类：`verify_pass`（核销通过）、
  `streak_unlock`（连续投放徽章）、`planet_unlock`（星球解锁）；
- `issue_reported` 实际是 `Broadcast` 发给管理员，不是发给用户；
- 前端 `NotificationSettings.vue` 在接口失败时还会用本地 `defaultTypes()`
  渲染同一份假目录。

**问题本质**：用户勾选「积分到账/排名变化/赛事开始」，这三类永远不会到达；
而真实会到达的「连续投放徽章/星球解锁」不在目录里。与 P1-5 同类，是对外承诺
与实现不一致。

**修复**：目录收敛到 `service.NotificationEventCatalog()`（唯一来源），handler 只透传；
前端删掉 `defaultTypes()`，接口失败时显示「订阅目录加载失败」，不再伪造。
新增 `notification_catalog_test.go` 静态守卫：扫描 `Notify` 调用点，要求与目录集合
双向相等，任一方向漂移都会让测试失败。

**未完成（已在本轮补齐，见 P1-8）**：订阅开关此前只写本机缓存，服务端 `Notify` 不读
偏好，关闭开关并不会停止推送。

**验收**：目录只含 3 个真实事件；前端失败态不渲染假条目；守卫测试在新增调用点时
强制同步更新目录。

### P1-8 通知订阅开关只在本机生效（已修复）

**现状证据**：`store/notification.js` 的 `toggleSubscription` 只写 localStorage；
`notificationService.Notify` 从不读取任何偏好；数据库也没有偏好表。

**问题本质**：页面把开关呈现为「关闭后将不再收到」，实际服务端照常投递——这是
功能层面的假承诺，和前两条同类。

**修复**：
- 新增 `notification_preferences`（唯一键 `user_id + event_type`，迁移 `00006`）；
  没有记录 = 默认开启，新增事件类型不需要给存量用户补行；
- `Notify` 在落库/推送前读取偏好，显式关闭则直接丢弃；读偏好失败时放行业务通知
  （丢一条通知比丢整条核销链路更糟）并记日志；
- 新增 `GET/PUT /notifications/preferences`，写入时按真实事件目录做白名单校验，
  拼写错误不可能悄悄落库；
- 前端 `loadSettings` 以服务端偏好为准（失败才退回本机缓存），`toggleSubscription`
  改为服务端持久化，失败时回滚本地值并提示「保存失败」；
- 管理端广播（`Broadcast`）不受偏好过滤，属于平台公告，与用户订阅语义不同。

**验收**：关闭 `planet_unlock` 后 Notify 不落库、其他事件不受影响；无偏好记录时
默认投递；重复写同一键只更新不新增；未知 event_type 返回 400。后端 `-race` 全绿。


### P1-12 个人页接口失败会把已获得徽章翻成未获得

**现状证据**：`UserProfile.vue` 对 `/carbon-accounts/me` 与 `/certificates/me` 同样
`.catch(() => null)`，随后用 `Number(...) || 0` 组装统计并**无条件**调用
`updateBadges()`。`evaluateBadges` 是按传入数值重算 `earned` 的纯函数，因此任一
接口抖动都会把 `carbon_10kg`、`cert_1` 等已获得徽章重新标成未获得，里程碑也会
退回未达成；这不只是显示问题，而是让用户误以为权益丢失。

**修复**：分别记录 `carbonFailed`/`certsFailed`；失败侧统计显示 `--`，并跳过
`updateBadges()`，保留上一次的徽章与里程碑结果；页面顶部给出「部分数据加载失败，
徽章保留上一次结果」提示条。

**未完成（已补齐）**：徽章权威数据在服务端 `badge_service.go`，本轮已改为直接渲染
`GET /profile/badges`，见 P1-13。

**验收**：接口失败时徽章不变、统计显示 `--`；构建通过。

### P1-13 个人页徽章目录与后端完全不一致（已修复）

**现状证据**：`UserProfile.vue` 本地硬编码 6 个徽章（`first_recycle / recycle_10 /
recycle_100 / carbon_10kg / carbon_100kg / cert_1`）并调用 `evaluateBadges` 本地推导；
后端 `badge_service.go` 只定义 4 个（`first_recycle / heavy_recycler / top_ten /
inviter`），且 `GET /profile/badges` 早已存在、GamificationCenter 已在用。也就是说
个人页展示的是**另一套虚构徽章**：其中 5 个永远不会被服务端授予，真正会授予的 3 个
反而看不到。

**问题本质**：与 P1-7/P1-9 同一类，但更严重——徽章是用户权益，前端自造目录等于
凭空承诺了一套不存在的成就体系。

**修复**：页面改为调用 `api.getBadges()`，服务端返回什么就展示什么；前端只保留
`BADGE_STYLES` 做图标/配色映射（未知 key 回退 `medal-o`）。徽章接口失败时显示
「徽章加载失败」，不再本地推导 earned。里程碑仍由真实减碳量派生，属纯展示。

**守卫**：新增 `src/tests/profileBadges.test.js`：映射 key 必须都存在于后端徽章目录、
后端每个徽章都必须有展示样式、页面不得再出现 `evaluateBadges`。

**验收**：个人页徽章与服务端 4 个徽章一一对应；构建通过；新守卫 4 用例通过。

### P1-11 首页接口失败时把默认 0 当成真实余额

**现状证据**：`Home.vue` 的 `load()` 对 `getUserMe()` 与 `getCarbonAccount()` 都写了
`.catch(() => null)`，而 `pointsBalance`/`carbonKg` 初始为 `0`。任一请求失败时页面
仍渲染「我的积分 0」「累计碳减排 0.0kg」，没有错误态（`error` 永远不会被赋值）。

**问题本质**：0 是一个合法且有意义的数值，用默认值冒充真实余额会让用户误判自己
的资产；这与「不显示假数据」的约束冲突。

**修复**：分别记录 `meFailed`/`carbonFailed`，失败侧显示 `--` 并隐藏 `kg` 单位，
同时展示一条「部分数据加载失败」提示条；重试时重置标记。标签文案仍按既有 i18n
技术债处理，不在本轮扩散。

**未完成**：首页概览目前没有骨架屏之外的统一错误边界；两个接口都失败时仍只显示
提示条而非整页重试。是否整页降级属产品选择，记录待确认。

### P1-10 SaaS 配额校验链路存在但从未生效（未决）

**现状证据**：
- `middleware/quota_check.go` 提供 `QuotaCheckMiddleware`，但全仓只在测试里被引用，
  `app.go` 从未挂载；
- 它依赖 `c.GetUint64("tenant_id")`，而生产代码中没有任何地方写入 `tenant_id`；
- 配额阈值硬编码 10000 API 调用 / 1000 护照，`model.Plan` 里真实的
  `IncludedAPICalls` / `IncludedPassports` 完全没被读取；
- 同时 `X-Quota-Check: passed` 与 `X-RateLimit-Reset`（固定 now+1h）是无依据的
  响应头。

**结论**：SaaS 侧的「按套餐限额」目前是脚手架，不是能力。要真正生效必须先有
「按租户 API Key 认证 → 写入 tenant_id → 挂载配额中间件」这条链路，涉及认证模型
与计费口径，属产品/架构决策，本轮只记录，不猜测式接线。

### P1-9 积分流水筛选器一半以上永远为空

**现状证据**：`PointsLedger.vue` 的筛选项为 `RECYCLE / VERIFY / EXCHANGE / ADMIN /
INVITE / CHALLENGE`；后端实际写入的 `source_type` 是 `RECYCLE_VERIFY / DAILY_BONUS /
TASK_REWARD / PLANET_UNLOCK / INVITE_REWARD / EXCHANGE / ADMIN_ADJUST /
REGISTRATION_BONUS / WECHAT_LOGIN_BONUS`。后端按精确匹配过滤，因此 6 个选项里只有
`EXCHANGE` 能筛出数据，选中其它选项都会得到空列表；同时任务、星球、邀请等主要收入
来源没有入口。

**问题本质**：与 P1-7 同一类——枚举清单与真实写入方漂移，界面提供了一条永远走不通
的路径，用户会把它理解成「我没有这类记录」。

**修复**：筛选器改为 9 个真实来源并给出准确中文标签；新增
`src/tests/pointsLedgerFilters.test.js`，静态扫描 `backend/internal` 非测试源码，
断言每个筛选值都在后端真实出现，防止再次登记幽灵来源。

**常量收敛（已完成，`dd449eb`）**：新增 `backend/internal/domain/points/sources.go`
作为 `source_type` 唯一事实来源，9 个发放点全部改为引用常量（取值不变，历史数据
无需迁移）；游戏化事件常量复用同一组值。前端守卫改为解析 `sources.go` 常量清单，
要求与筛选项**双向相等**：既禁止幽灵项，后端新增来源时也强制同步前端。

**验收**：筛选器不再包含后端从未写入的值；守卫测试通过。

### P1-4 文案 i18n 覆盖仍靠人工自觉

**现状证据**：`check_i18n_keys` 只校验「已登记的 key 是否缺失」，不校验页面硬编码
中文。本轮新增的 TaskCenter 文案即为硬编码。

**已做（非阻断计量）**：新增 `scripts/scan_hardcoded_i18n.mjs`，统计 `.vue/.js/.ts`
中**注释以外**的中文连续片段（排除 `src/locale`、测试、静态资源）。
**十八个重灾区 + 首页配置族已全量迁移**：DPPScan 68→0、ShareCode 59→0、AICapture 47→0、
TaskCenter 36→0、VerifyScan 34→1（仅剩后端请求参数）、SatisfactionSurvey 34→0、
PointsLedger 31→0、router/index.js 30→0、Mall 29→0、VerifierHome 29→0、
A11ySettings 28→0、TeamLeaderboard 25→0、CertificateView 19→0、League 19→0、
TeamDetail 16→0、UserProfile 16→0、SharePoster 15→0、NotificationCenter 15→0、
NotificationSettings 13→0、MapNearby 12→0、ActivityHeatmap 11→0；首页配置族 Home 14、
useHomeLogic 11、homeCards 12、homeMenu 10、onboarding 12 全清零。总量由
**772 处 / 60 文件降到 15 处 / 13 文件**，基线已同步收敛。
迁移 Mall 时同时删除 zh-CN 中重复的 `mall` 键块（重复对象键后者覆盖前者，前者是死代码），
并修正 ja-JP `mall.office` 误用中文的问题。迁移 VerifierHome 时删除页面内不可达的
`submitReport`（上报入口实际在 VerifyReport 页）。
迁移 TeamLeaderboard 时扩展 `leaderboard.*` 21 键（四语）：复用已有
`team_rank/carbon_rank/points_rank`，新增入队、scope、成员/领先等表达；
scope 下拉改为惰性 `computed`，语言切换即时生效。
迁移 CertificateView 时扩展 `certificate.*` 14 键（四语）：canvas 绘制文案全部
走插值词条；日期改用当前语言 `toLocaleDateString(locale)`；两个证书测试
固定 `zh-CN` 并补 Pinia 激活，断言未改。
迁移 League 时新建 `league.*` 12 键（四语），复用 `leaderboard.back/scope_*`；
行文案由模板内三元表达式改为 `rowLabel()` 插值拼接。
迁移 TeamDetail 时扩展 `teamGoal.*` 7 键（四语），复用已有 title/not_configured/
members_contributed/total_members，以及 leaderboard 的 back/rank_prefix/my_label/
members_count；分享海报日期随当前语言。
迁移 UserProfile 时扩展 `profile.*` 12 键（四语）：里程碑由 `label` 改为 `labelKey`，
按当前语言渲染；加入日期随当前语言。
迁移 SharePoster 时新建 `sharePoster.*` 11 键（四语），海报全部绘制文案插值化；
组件测试固定 `zh-CN` 并补 Pinia 激活，断言未改。
迁移 NotificationCenter 时新建 `notify.*` 12 键（四语）；同时把本地事件标签收敛到
服务端真实 3 类（`verify_pass/streak_unlock/planet_unlock`），删除 4 个永不到达的
幽灵标签，与 P1-7 的目录一致性形成前后端闭环。
迁移首页配置族时扩展 `home.*` 40 键（四语）：Home.vue 概览/抽屉/问候语走 `t()`；
homeCards、homeMenu、onboarding 改为 `titleKey/descKey` + 惰性 getter，
路由一致性测试与既有断言保持不变。
迁移 NotificationSettings 时扩展 `notify.*` 8 键（四语）：页面仅渲染服务端目录，
失败态提示「目录加载失败」，继续保持不伪造默认目录。
迁移 MapNearby 时新建 `mapNearby.*` 10 键（四语），返回按钮复用 `common.back`。
迁移 ActivityHeatmap 时新建 `activityHeatmap.*` 9 键（四语）：星期/小时轴改为
`computed`，tooltip 与系列名随语言切换；`title` 默认值改空串，渲染时回退到词条。
迁移 GameFx 时新建 `gameFx.*` 8 键（四语）：烟花金额、徽章/等级/里程碑文案与
读屏播报等价文案统一走词条；测试循环内重建 Pinia 后补固定 `zh-CN`，断言未改。
迁移 useTraceLogic 时复用 `trace.*` 词条（阶段/徽章/审计/长期有效），emoji 独立保留；
新增 `getCurrentLocale()` 供 Pinia 外的纯函数按当前语言格式化日期。
迁移 CertificateCenter 时扩展 `certificate.*` 7 键（四语）：签发校验/成功/失败提示、
分享标题与链接复制提示；返回复用 `common.back`，日期随当前语言。
迁移异常上报/登记库存时新建 `verifyReport.*` 9 键 + `verifyStock.*` 7 键（四语），
两点位 ID 字段共用词条；返回统一复用 `common.back`。
迁移 A11yToolbar 时扩展 `a11y.*` 7 键（四语）：工具栏/开关/关闭的 aria-label 与
字号短标签；无障碍语义不再只对中文用户可用。
迁移 PlanetUnlock 时新建 `planet.*` 4 键（四语）：标题、当前星球、默认地球与解锁奖励；
返回复用 `common.back`。
迁移 HomeFeed 时新建 `feed.*` 5 键（四语）：标题、参与人数、今日回收、本周减碳与空态；
组件测试补固定 `zh-CN`，断言未改。
迁移 TrendChart 时新建 `competitionChart.*` 3 键（四语）：图例、系列名与 Y 轴名。
迁移 EmptyState 时新建 `emptyState.*` 3 键（四语）：空态描述/重试/离线提示，
props 默认值改为空串、渲染时回退词条，调用方定制文案仍可透传。
迁移 Leaderboard 时扩展 `leaderboard.*` 3 键（四语）：匿名用户前缀、本人标记与积分后缀；
返回复用 `common.back`。
迁移 OP-2 三态组件族时新建 `errorState.*` 5 键（四语）：错误边界文案、重试、
加载失败、加载中后缀与离线恢复提示；props 默认值改空串、渲染期回退词条。
迁移无障碍面板/新手引导/溯源页/应用壳时新建 `app.*` 2 键 + `common.skip/finish`、
`trace.scan_placeholder/user_fallback`（均四语）；A11yPanel 字号标签复用 `a11y.short_*`。
迁移图表三件套时新建 `charts.*` 5 键（四语）：标题/系列名；标题 props 默认改空串、
渲染期回退词条，调用方自定义标题仍优先。
剩余：`Dashboard.vue` 2、`loginIdentity.js` 2，其余 11 个文件各 1 处
（`api/map.ts`、`LanguageSelector.vue`、`LazyLoad.vue`、`useA11y.js`、`Challenges.vue`、
`GamificationCenter.vue`、`MyImpact.vue`、`VerifyScan.vue`、`types/contract.ts`、
`utils/a11y.js`、`utils/errorBoundary.ts`）。
迁移 A11ySettings 时同步把组件测试固定为 `zh-CN`（jsdom 默认探测 en-US），断言未改。
基线落在 `scripts/i18n_hardcoded_baseline.json`，`--check`
为「只减不增」棘轮，默认模式只报告不阻断。

**待评估**：是否并入 CI 与 `vue-tsc` 硬门禁一起转阻断；迁移顺序按存量从高到低
（ShareCode → AICapture → TaskCenter），每次只迁一个页面并同步四种语言词条，
避免一次性大改。

## 4. P2：清理与运维

- **P2-1 孤儿端点（已处置：保留 GET + 说明）**：`GET/POST /tasks/:id/progress`
  前端已改用批量接口，静态检索确认本站零调用（`api/task.ts` 只调 `/tasks/progress`）。
  处置结论是**保留而非删除**：GET 只读、鉴权后仅返回本人数据，无刷分/越权面，且与
  批量接口共用同一 service，不存在两套口径；无法证实外部调用方为零，单方面删除等于
  静默破坏兼容。POST 维持刻意 410（客户端自报进度等于刷分洞）。留待 API 弃用窗口
  （先 `Deprecation` 标记、后删除）再清理。理由已写入 handler 注释，避免下一轮重复讨论。
- **P2-2 app.json 漂移（已修复）**：原清单登记了 `mall`/`trace`/… 前缀，但其中
  `carbon`（`pages/CarbonHub/CarbonHub`、`pages/EnterpriseCarbon/EnterpriseCarbon`）
  与 `saas`（`pages/SaaSDashboard/SaaSDashboard`）**源码中根本不存在**，只对应后端
  501 桩；这些条目让 `manualChunks` 的分包口径指向不存在的前提。已删除这两个分包
  与 Home 预加载中的对应项，并在 `pageReachability.test.js` 增加「app.json 登记页面
  必须真实存在」的结构测试，防止再次漂移。
- **P2-3 docker 门禁**：本机无 docker；需在 CI/部署机补跑 `docker compose config`。
- **P2-4 分享页桩能力如实化**：海报保存此前用空 `filePath` 调相册，必然失败；改为
  「海报生成暂未开放」；朋友圈回调只代表卡片设置成功，提示语不再声称「已分享」。

## 5. 开源与行业调研结论

> 约束：许可证不明确或 AGPL 一律不可用。以下仅评估「可借鉴」与「可复用」。

| 候选 | 链接 | 许可/活跃度 | 与栈匹配 | 结论 |
| --- | --- | --- | --- | --- |
| Init User Engine（WordPress） | https://cn.wordpress.org/plugins/init-user-engine/ | GPL（WordPress 生态），与 Go 栈无关 | 无 | **不复用**；借鉴「签到 + 连续里程碑 + 补签花费」的产品结构 |
| @afuchat/rewards | https://www.npmjs.com/package/@afuchat/rewards | MIT，npm 包 | Node 前端，非 Go | **不复用**；借鉴 points/badges/streak 三件套的数据形状 |
| dopaminejs | https://www.npmjs.com/package/dopaminejs | 许可证未在页面明确 | 无 | **不可用**（许可证不明确） |
| Supabase 徽章方案（教程） | https://rapidevelopers.com/app-features/gamification | 教程非代码库 | 思路可移植 | **借鉴**：`ON CONFLICT DO NOTHING` 做发放幂等（本项目已用同一原则） |
| 京江碳惠宝 | https://www.zhenjiang.gov.cn/zhenjiang/bmxx/202607/ec92bd3dea574963bdc0b2aeeb345a3f.shtml | 政府产品，非开源 | — | **对标**：首页任务化、积分商城、身份标识 |
| 碳惠吉林 | https://jl.gov.cn/yaowen/202606/t20260618_3643602.html | 政府产品，非开源 | — | **对标**：个人碳账户 + 多场景行为量化 + 权益兑换 |
| 武碳江湖 | http://cpc.people.com.cn/n1/2025/0319/c64387-40441768.html | 政府/企业产品 | — | **对标**：减排量余额、个人碳账户「储蓄」叙事 |

**调研结论**：

1. 行业内成熟的碳普惠产品都遵循「行为记录 → 减碳量化 → 积分激励 → 权益兑换」
   闭环；本项目的回收核销已在闭环内，任务中心是补上「激励」层，方向正确。
2. 主流游戏化实现的幂等做法就是数据库唯一约束 + `ON CONFLICT DO NOTHING`，
   与本轮 R18 的 `task_claims` 设计一致，无需引入第三方引擎。
3. 没有找到许可证干净、可直接嵌入 Go 后端的任务/积分引擎；自研（当前路线）优于
   引入 GPL/许可不明依赖。前端徽章/连续天数组件可参考 MIT 包的交互形态，但不直接
   引入依赖。
4. 行业产品普遍有「行为多样性」（步行、公交、光盘等）；本项目目前只有回收。
   扩展交通/生活行为需要外部数据源与凭证，列入 backlog，不凭空造行为。

## 6. 本轮执行顺序（小步落盘）

1. ✅ `P0-1` 任务 22 改 ONCE + 单测（`226be7f`）。
2. ✅ `P0-2` 星球解锁发奖 + 单测（`226be7f`）。
3. ✅ `P1-1` 分享记录表/接口/前端上报 + 单测（`f1966ef`）。
4. ✅ `P1-2` 页面可达性结构测试（`8e4a878`）。
5. ✅ `P1-3` 积分经济测算文档（`round19-points-economy-2026-11-06.md`）。
6. ✅ 跑全量门禁（go -race / vitest / build / 契约 / i18n）。
7. ✅ 横向复诊并落地第二批：通知订阅目录（P1-7）→ app.json 幽灵分包（P2-2）→
   通知偏好服务端持久化（P1-8）→ 积分流水筛选器（P1-9）→ 首页失败态（P1-11）→
   个人页徽章失败态（P1-12）。
8. ✅ `source_type` 收敛为 `domain/points` 常量清单，前端守卫改双向校验（`dd449eb`）。
9. ✅ P1-4 硬编码中文计量：扫描器 + 只减不增基线（772 处/60 文件），先非阻断。
10. ✅ P2-1 孤儿端点处置：确认本站零调用后**保留 GET（只读、同 service、无法证实
    外部零调用）**，理由写入 handler 注释；POST 维持刻意 410（`471bf2b`）。
11. ✅ 三项待拍板事项汇总为单页决策清单（`docs/plans/round19-decisions-2026-11-06.md`）：
    SaaS 配额、积分配置、`badgeRules` 清理均保持现状，未改数值/公式。
12. ✅ `Mall.vue` 29→0，补齐 `mall.*` 9 键（四语），删 zh-CN 重复 `mall` 块。
13. ✅ `VerifierHome.vue` 29→0，新建 `verifierHome.*` 22 键（四语），删除不可达上报代码。
14. ✅ `A11ySettings.vue` 28→0，新建 `a11ySettings.*` 22 键（四语），测试固定 zh-CN。
15. ✅ `TeamLeaderboard.vue` 25→0，扩展 `leaderboard.*` 21 键（四语），scope 改 computed。
16. ✅ `CertificateView.vue` 19→0，扩展 `certificate.*` 14 键（四语），canvas 文案插值化。
17. ✅ `League.vue` 19→0，新建 `league.*` 12 键（四语），复用 leaderboard scope/back。
18. ✅ `TeamDetail.vue` 16→0，扩展 `teamGoal.*` 7 键（四语），复用 leaderboard 通用词条。
19. ✅ `UserProfile.vue` 16→0，扩展 `profile.*` 12 键（四语），里程碑改 labelKey。
20. ✅ `SharePoster.vue` 15→0，新建 `sharePoster.*` 11 键（四语），测试固定 zh-CN。
21. ✅ `NotificationCenter.vue` 15→0，新建 `notify.*` 12 键（四语）；事件标签收敛到真实 3 类。
22. ✅ 首页配置族清零（Home 14 + useHomeLogic 11 + homeCards 12 + homeMenu 10 + onboarding 12），
    扩展 `home.*` 40 键（四语），配置改 key + 惰性 getter，测试断言未改。
23. ✅ `NotificationSettings.vue` 13→0，扩展 `notify.*` 8 键（四语），不伪造默认目录。
24. ✅ `MapNearby.vue` 12→0，新建 `mapNearby.*` 10 键（四语），返回复用 `common.back`。
25. ✅ `ActivityHeatmap.vue` 11→0，新建 `activityHeatmap.*` 9 键（四语），轴标签与 tooltip 响应语言。
26. ✅ `GameFx.vue` 11→0，新建 `gameFx.*` 8 键（四语），动画文案与读屏播报同源。
27. ✅ `useTraceLogic.js` 11→0，复用 `trace.*` 词条，新增 `getCurrentLocale()` 支撑纯函数日期格式化。
28. ✅ `CertificateCenter.vue` 10→0，扩展 `certificate.*` 7 键（四语），返回复用 `common.back`。
29. ✅ `VerifyReport.vue` 10→0，新建 `verifyReport.*` 9 键（四语）。
30. ✅ `VerifyStock.vue` 10→0，新建 `verifyStock.*` 7 键（四语），复用回收点字段词条。
31. ✅ `A11yToolbar.vue` 7→0，扩展 `a11y.*` 7 键（四语），aria-label 随语言。
32. ✅ `PlanetUnlock.vue` 7→0，新建 `planet.*` 4 键（四语），解锁奖励插值化。
33. ✅ `HomeFeed.vue` 6→0，新建 `feed.*` 5 键（四语），真实聚合与空态均随语言。
34. ✅ `TrendChart.vue` 5→0，新建 `competitionChart.*` 3 键（四语），图例/系列/Y 轴随语言。
35. ✅ `EmptyState.vue` 4→0，新建 `emptyState.*` 3 键（四语），默认值改为渲染期回退。
36. ✅ `Leaderboard.vue` 4→0，扩展 `leaderboard.*` 3 键（四语），匿名/本人/积分随语言。
37. ✅ OP-2 三态组件族 11→0（ErrorBoundary 3 / ErrorState 3 / RetryButton 3 / OfflineTip 2），
    新建 `errorState.*` 5 键（四语），默认值改为渲染期回退。
38. ✅ A11yPanel 3 / OnboardingGuide 3 / Trace 3 / App 3 → 0，共 12 处；
    新增 `app.*`、`common.skip/finish`、`trace.scan_placeholder/user_fallback`（四语）。
39. ✅ 图表三件套 5→0（CarbonTrend 2 / RecycleBar 2 / RecyclePie 1），新建 `charts.*` 5 键（四语）。
40. ⏳ 下一批候选：i18n 收尾（Dashboard → loginIdentity → 11 个单点文件）；
    三项决策拍板后再落地；`points_cap_per_day` 等配置需产品口径。

**当前门禁实测（第三批结束）**：后端 `go test -race ./...` 全绿；前端 58 文件
529 用例通过、语句覆盖 90.02%；`pnpm build` 通过；契约 strict 0 缺口（孤儿 94 条
仅告警）；i18n 0 缺键；硬编码中文棘轮 15/15（图表三件套迁移后已收敛）；同形字 clean。

## 7. 对抗性审查记录

| 方案 | 挑刺 | 裁定 |
| --- | --- | --- |
| 为星球奖励建独立领取表 | 「跨越阈值本身已幂等，再建表是过度设计」 | **不建表**，用前后碳量比较 |
| 历史已解锁用户统一补发 | 「无法区分谁是功能上线前解锁的，补发会重复发奖」 | **不回补**，无证据不批量发钱 |
| 分享任务直接下线 | 「下线能立刻消除挫败，但丢掉增长入口」 | **保留并补真实上报**；若上线后仍无分享动作，再下线 |
| 引入开源游戏化引擎 | 「Go 生态没有许可干净的成品，引入只会增加依赖面」 | **自研**，只借鉴交互与幂等模式 |
| 给每日积分设置硬上限 | 「没有测算就设阈值会误伤正常用户」 | **先文档测算**，后置代码 |
