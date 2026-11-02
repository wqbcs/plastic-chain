# R9 迭代 · 塑链 管理后台联调 / 列表搜索排序 / 契约一致性 PRD + 开源调研

> 文档类型：**简单 PRD（默认风格） + 开源调研结论**
> 产出角色：产品经理（许清楚 / Xu）
> 面向对象：架构师（高见远）→ 工程师
> 关联迭代：R9（关闭 R8「管理后台 ↔ 后端」联调缺口；列表搜索/排序落到真实服务端；补联调冒烟测试；硬化契约一致性）
> 调研日期：2026-07-30（GitHub API / 技术博客，star 数取当日 API 实拉值，详见各节脚注）
> 工作铁律：**欲速则不达** · **不要重复造轮子**（每模块 ≥3 个开源参考，严禁 Copy-Paste 代码）· **git 版本控制**

---

## 0. 背景与现状（已逐条查证代码核实）

R8 已交付 Web 管理控制台（`frontend-mini-component/`，Vite + Vue3 + Element Plus），接入后端已就绪的 `/api/v1/admin/*` 接口。
R8 验收评审遗留 **4 个已知缺口**（来自 team-lead 提供的清单），本人已对仓库源码逐条核实，确认属实：

| # | R8 已知缺口 | 代码核实证据（仓库真实文件:行） | 结论 |
|---|------------|-------------------------------|------|
| G1 | 列表接口仅分页，无搜索/排序；前端伪造当前页过滤 | 后端 `backend/internal/handler/admin_handler.go:99-109`（`ListAdminItems` 仅 `page/page_size`）、`:192-203`（`ListOrders` 同）、`backend/internal/handler/user_handler.go:65-76`（`ListUsers` 同）；前端 `frontend-mini-component/src/views/UserListView.vue:77-86` 注释「后端未实现 search」+ `filtered` 仅在当前页 `users.value` 上 `.filter()` | **属实**：三个列表端点全为分页-only；UserListView 仅前端当前页过滤 `nickname/phone` |
| G2 | CRUD 按契约编写但从未跑过真实后端 | `frontend-mini-component/src/api/admin.js` 的 `createItem/updateItem/deleteItem/adjustUserPoints/updateConfig` 仅按 `api_spec.md` 静态映射；无 `integration` 测试文件 | **属实**：仅静态字段映射，无运行态验证 |
| G3 | 无真实联调冒烟测试 | 仓库 `frontend-mini-component/` 下无 e2e/integration 脚本；`tests/` 仅 3 个单元文件 | **属实**：从未「起后端 + 起前端 + 点登录→看板→列表→编辑」 |
| G4 | 31 单测但无覆盖率报告、无契约映射 lint | `frontend-mini-component/src/__tests__/*.test.js` 共 31 用例（admin 15 + dashboard 4 + envelope 12，已 `grep -c` 核实）；无 `coverage` 配置、无「视图字段⊆契约字段」断言 | **属实**：覆盖率/契约 lint 缺失；字段正确性仅靠人工 |

> 补充核实（软删语义，**已据架构审计修正**，见 `docs/R9-integration-ARCHITECTURE.md` §1.6-4 / commit `a091088`）：`backend/internal/repository/exchange_item_repository.go:75-78` 的 `Delete` 为 `UpdateColumn("is_active", false)`（**逻辑软删，非 GORM `DeletedAt`**）。**但 `ListAdmin`（同文件 :52-60）当前并未过滤 `is_active`**（`is_active` 过滤属于 `ListActive`，:23-31）；故软删后该项**仍会出现在管理列表**（仅 `is_active=false`）。R9 将 `ListAdmin` 改为「默认仅上架(`is_active=true`) + `is_active` 可选(`false`/`all`)」，恢复复用 `PUT /admin/exchange-items/:id` 传 `{is_active:true}`（详见接口契约草案 §2.3 / 架构 §8 Q4）。

---

## 1. 开源调研结论（Part A · 必须项，可引用）

> 方法：围绕 4 个主题做 WebSearch + WebFetch，star/更新时间取自 GitHub API 实拉（2026-07-29）。无法核实处已显式标注。

### 1.1 服务端搜索 / 排序 / 分页：Go(Gin) + Vue3/Element Plus 成熟实践

| 方案 | Star（GitHub API 实拉） | 最近提交 | 技术栈 | 列表查询约定（具体技术） | 是否贴近本项目 |
|------|------------------------|---------|--------|------------------------|---------------|
| **gin-vue-admin**（flipped-aurora） | **24,890** | 2026-07-29（极活跃） | Vite+Vue3+Gin+Element Plus | 后端搜索结构体**内嵌 `request.PageInfo{Page,PageSize}`**，再加业务搜索字段（`form` tag）；排序用 **`orderKey string` + `desc bool`**；模糊查询用 GORM `LIKE`；`c.ShouldBindQuery(&info)`。前端 `useTable` 组合式发送扁平 `{page,pageSize,...search,orderKey,desc}`，消费 `{list,total,page,pageSize}`（见 `response.PageResult`） | ✅ **最贴近**（同 Go Gin + 同 Element Plus + 同 Vue3） |
| **go-admin**（go-admin-team） | **12,721** | 2026-05-22 | Gin + Vue + Element UI/Arco | 基于 Casbin RBAC、JWT；**swaggo 自动生成 Swagger**；代码生成器可视化产出 CRUD；列表约定与 gin-vue-admin 同源（PageInfo 内嵌） | ✅ 参考（同 Gin 后端、契约文档化思路） |
| **RuoYi-Vue**（yangzongzhuan，官方） | **3,150**（注①） | 2026-07-01 | Spring Boot + Vue/Element | 前端 `queryParams` 发送 **`pageNum/pageSize/orderByColumn/isAsc` + 业务字段**；后端 `@Table`/`BaseEntity` 解析排序（业界广泛引用该 `orderByColumn/isAsc` 约定） | ⚠️ 仅借鉴排序约定（非 Go 栈） |
| **vue-element-admin**（PanJiaChen） | **90,240** | 2024-10-24（停更但仍是范式） | Vue2 + Element UI | 经典 `el-table` + `el-pagination` 服务端分页范式、Axios 响应拦截；文档/模式被无数后台沿用 | ⚠️ 仅历史范式参考（非 Vue3） |
| **pro-table-vue3**（angelporo，fork of mengqiuleo/pro-table） | 上游 **16★**（fork 0★） | 2024-02 | Vue3 + Element Plus | 声明式 `columns`（`prop/label/search`）+ `requestApi`/`dataCallback` 服务端分页；低维护度 | ❌ 仅借鉴模式（星标过低，勿直接引依赖） |

> 注①：本仓库 API 实拉 3,150★；若依生态有大量高星 fork，有效社区远大于此数，此处仅报可验证值。
> 参考链接：
> - gin-vue-admin 搜索/排序约定（含 `SysParamsSearch`、`SearchApiParams{orderKey,desc}`、GORM `LIKE`）：https://blog.csdn.net/gitblog_00887/article/details/151133308 ；官方前端指南 https://gin-vue-admin.com/guide/web
> - go-admin：https://github.com/go-admin-team/go-admin ；RuoYi-Vue：https://github.com/yangzongzhuan/RuoYi-Vue
> - vue-element-admin：https://github.com/PanJiaChen/vue-element-admin

**结论（列表范式）**：采用与本项目同栈的 **gin-vue-admin 约定**作为唯一真源 ——
1. 后端三端点统一内嵌 `PageInfo{page,page_size}`；
2. 新增搜索字段用 `form` tag 绑定（如 `keyword`、`status`），service 层用 `LIKE`/等值拼 `WHERE`（**空值跳过**，保证兼容旧调用）；
3. 排序用 **白名单 `order_by` + `order_dir`**（借鉴 gin-vue-admin `orderKey/desc` 思路，但字段名对齐本项目 snake_case 契约），后端校验字段在白名单内以防 order-by 注入；
4. 前端统一抽一个 `useTable` 组合式（见 §1.4），发送 `{page,page_size,keyword,status,order_by,order_dir}`，继续消费既有 `data.items` + `data.pagination` 信封（**保持本项目 R8 既有契约不变**，不改成 gin-vue-admin 的 `list/total`）。

### 1.2 前后端契约测试 / 联调冒烟测试（Go API + Vue SPA）

**后端（Go）—— testify + httptest（业界标准，有真实可运行样例）**
- 用 `net/http/httptest` 两种姿势：
  - `httptest.NewRecorder()` + `engine.ServeHTTP(req, w)` 做**单 handler 集成测试**（最快，不需起端口）；
  - `httptest.NewServer(engine)` 起临时服务跑**端到端链路**（登录拿 token → 带 token 调受保护端点）。
- 断言用 `stretchr/testify` 的 `require/assert`（`assert.JSONEq` 做语义级响应比对、`require.NoError`、状态码/字段断言）。
- **表驱动 + `suite.Suite`**：`SetupSuite` 统一初始化 DB 迁移 + 装配 handler + 路由，每个用例在干净事务/迁移上跑（避免 DRY 与状态污染）。
- 可引用真实代码样例：
  - santekno《Using httptest for End-to-End Testing》：https://www.santekno.com/en/45-using-httptest-for-end-to-end-testing
  - studygolang《Go 集成测试实战 2026》：https://studygolang.com/topics/18951
  - dev.to/mbv-labs《How to write integration tests in Go apps》（testify Suite + 真实迁移 + 黑名单测试）：https://dev.to/mbv-labs/how-to-write-integration-tests-in-go-apps-18k5

**前端（Vue SPA）—— 联调冒烟**
- 推荐 **Playwright**（或 Cypress）跑一条黄金链路：`登录 → Dashboard → 用户列表（带搜索/排序）→ 编辑积分 → 兑换商品 CRUD → 软删`。比纯单元更能抓到「契约不匹配 / 字段错位」。
- 轻量备选：`vitest` + 启动 dev server（`vite preview`/`vite dev`）做集成断言（团队已用 vitest 跑 31 单测，迁移成本低）。
- 参考：datasea《Go+Vue 项目实战测试方案》明确「后端 testing+httptest，前端 Vue Test Utils/Jest，CI 内联接口一致性脚本」：https://datasea.cn/go1116061088.html

**真实项目参照**：gin-vue-admin 自带 `server/test` 集成测试目录（testify+httptest 覆盖核心链路）；go-admin 亦含 `test/` 目录。二者证明「同栈项目用 testify+httptest 做后端契约/冒烟」是成熟做法。

### 1.3 API 契约漂移防护（drift prevention）

按「**分级、先轻后重**」原则（引用 yashkapure《API Contracts Between Frontend and Backend》分层法）：
- **Tier 1（前端运行时校验，最低成本，约 10 分钟/端点）**：用 **zod**（或 `vue` 侧 `effect` 解析）对 API 响应做 `Schema.parse(data)`，失败即「响亮报错」而非静默错位。覆盖变更最频繁/出错代价最高的端点（auth、users、exchange-items）。
- **Tier 2（共享 schema 单一真源）**：把契约抽成机器可读文件 —— 本项目后端已可用 **swaggo 注释生成 OpenAPI**（gin-vue-admin/go-admin 同源做法）。用 `openapi-typescript`（npm 主流，`drwpow/openapi-typescript`，star 数请以 GitHub 为准，未逐一核验）或 **orval** 生成前端 TS 类型；**在 CI 跑生成并 diff**，一旦后端改了响应 shape，前端编译期即报错。
- **Tier 3（CI 契约测试）**：对关键路径（登录、用户、商品、订单）加 contract test，打真实/staging API 校验响应符合 schema（yashkapure 给出的 `users.test.ts` 范式）。
- **Tier 4（spec-first 治理）**：PR 级用 **oasdiff / Optic / Spectral** 做破坏性变更检测（breaking-change 需显式版本化）；Spectral 做 lint。参考 totalshiftleft《Schema-First API Development and Testing Strategy》https://totalshiftleft.ai/blog/schema-first-api-development-testing-strategy 与 dev.to/apikumo《Spec-First API Development》https://dev.to/apikumo/spec-first-api-development-make-your-openapi-file-the-source-of-truth-4lnp
- 轻量「契约映射 lint」起步（契合本项目 P1）：写一条 `vitest` 用例，断言**每个视图用到的字段名 ⊆ `api_spec.md` 中对应端点的字段**，从源头防「前端多写/拼错字段」。

> 诚实标注：oasdiff/Optic/Spectral、openapi-typescript/orval 的精确 star 数本次未逐一实拉；其作为「契约漂移防护主流开源工具」的结论基于多篇 2026 技术文章交叉印证，落地前请工程师在选型时复核实时 star/活跃度。

### 1.4 可复用 Vue3/Element Plus 搜索筛选表格组件

- **pro-table-vue3**（angelporo/mengqiuleo）：声明式 `columns`（`search.el` 决定 input/select/date-picker，`enum` 字典，`isTableSort` 排序），`requestApi` + `dataCallback` 服务端分页，hooks 分离状态/UI。能力完整但 **星标过低（上游 16★）**，不建议直接引依赖。
- **通用「ProTable」模式**（多篇文章一致范式）：`ProTable.vue` 组件 + `useTable` 组合式 +（可选）Pinia 管理 `loading/sortParams/pagination`；`columns` 驱动搜索表单与列，`@sort-change`/`@current-change` 回写请求参数。参考：百度云《基于Vue3+Element Plus 的完美表格封装指南》https://cloud.baidu.com/article/4008023 ；devpress《Vue3 开箱即用的列表页封装组件》https://devpress.csdn.net/awstech/6a461b8a662f9a54cb879a3d.html

**结论（表格组件）**：**不引入低星外部库**，尊重 R8「P0 全部用 `el-table` + `el-pagination`、不引额外表格库」决策，同时满足「最高配」——把上述 **ProTable 模式内化**为项目内部的 `useTable` 组合式（放在 `frontend-mini-component/src/composables/useTable.ts`）：统一负责 `page/page_size/keyword/status/order_by/order_dir` 拼参、loading、分页、排序回写，三个列表页（User/Order/ExchangeItem）复用之。既避免重复造轮子，又不引入无人维护的依赖。

---

## 2. 简单 PRD（R9）

### 2.1 项目信息

| 项 | 值 |
|----|----|
| Language | 中文（与需求一致） |
| 技术栈 | 后端：Go + Gin + GORM（沿用）；前端：Vite + Vue3 + **Element Plus** + Pinia + VueRouter4 + Axios（沿用 R8）；测试：Go `testify`+`httptest` / 前端 `vitest` + Playwright（新增） |
| Project Name | `admin_web_console`（目录 `frontend-mini-component/`）+ 后端 `backend/` |
| 原始需求 | 关闭 R8 管理后台 ↔ 后端联调缺口：列表搜索/排序落到真实服务端；补「起后端+起前端」联调冒烟测试；硬化前后端契约一致性（覆盖率 + 契约映射 lint） |

### 2.2 产品目标

> 让运营管理员在管理后台**真实地跨全量数据检索/排序**，并让「前端字段映射 ↔ 后端契约」在**每次提交都被自动校验**，告别手工核对与虚构的前端过滤。

3 个正交目标：
1. **真实服务端检索**：三个列表端点（`users`/`orders`/`exchange-items`）支持跨全量数据的搜索（至少按关键字段）+ 受控排序，前端不再做当前页伪造过滤。
2. **可重复的联调冒烟**：一条可自动化跑通的黄金链路（登录→看板→列表[搜索/排序]→编辑/CRUD/软删），后端 testify+httptest + 前端 Playwright/vitest 双保险。
3. **契约一致性硬化**：补单测覆盖率报告 + 契约映射 lint；以 OpenAPI（swaggo）为单一真源，CI 拦截字段漂移。

### 2.3 用户故事（运营管理员视角）

1. **As a** 运营管理员，**I want** 按手机号/昵称搜全量用户，**so that** 一次操作定位目标用户（不再翻页找人）。
2. **As a** 运营管理员，**I want** 按注册时间/积分/碳等级对用户列表排序，**so that** 快速识别高价值或异常用户。
3. **As a** 运营管理员，**I want** 按订单号/状态搜全量兑换订单并排序，**so that** 履约跟进不漏单。
4. **As a** 运营管理员，**I want** 按名称/分类搜全量兑换商品，**so that** 货架管理高效。
5. **As a** 运营管理员，**I want** 软删商品后看到成功提示且该项从列表消失，**so that** 下架操作有确定反馈。
6. **As a** 测试/运维，**I want** 一条命令起后端+前端跑通登录到编辑，**so that** 每次发版前自动证明联调没坏。
7. **As a** 架构师，**I want** CI 在视图字段与后端契约不一致时拦截，**so that** 字段漂移在合入前暴露。

### 2.4 技术规范

#### 2.4.1 Requirements Pool

**P0（Must have · 关闭核心缺口）**
- P0-1 后端：`GET /admin/users`、`GET /admin/orders`、`GET /admin/exchange-items` 在现有 `page/page_size` 基础上新增**搜索**与**排序**查询参数，service 层拼 `WHERE`（空值跳过），排序走白名单防注入；保持响应信封 `{items,pagination}` 不变。
- P0-2 前端：UserListView/OrderListView/ExchangeItemView 移除「当前页伪造过滤」（删 `UserListView.vue:77-86` 那段），改调服务端搜索/排序；列表页复用统一的 `useTable` 组合式。
- P0-3 后端集成冒烟：用 `testify`+`httptest` 覆盖黄金链路 —— 登录拿 token → 带 token 调三列表端点（含搜索/排序参数）→ 调 adjust-points / create / update / delete 商品；断言状态码、信封、关键字段。
- P0-4 前端联调冒烟：Playwright（或 vitest+dev server）脚本跑通 登录→看板→用户列表(搜索+排序)→调整积分→兑换商品 CRUD→软删。

**P1（Should have · 硬化一致性）**
- P1-1 单测覆盖率报告（前端 vitest `--coverage`，后端 `go test -cover`/`-coverprofile`），CI 展示门槛（建议前端 ≥70%、后端 ≥60%）。
- P1-2 契约映射 lint：`vitest` 用例断言「视图引用字段 ⊆ `api_spec.md` 端点字段」；并补 swaggo 注释使后端可生成 OpenAPI。
- P1-3 前端对列表响应做轻量 zod 解析（Tier 1），失败响亮报错而非静默错位。

**P2（Nice to have · 最高配演进）**
- P2-1 以 OpenAPI（swaggo 产出）为单一真源，`openapi-typescript`/`orval` 生成前端类型，CI 生成并 diff 拦截漂移（Tier 2/4）。
- P2-2 引入 Spectral/oasdiff 做 PR 级 breaking-change 检测。
- P2-3 前端 TS 迁移（`<script setup lang="ts">`），让 `useTable` 与生成类型端到端类型安全（契合 R8 已提的 TS 演进路线）。

#### 2.4.2 UI Design Draft（列表页统一形态）

```
[PageContainer 标题=用户管理]
  [actions]  keyword 输入框(昵称/手机号) | 状态 Select | [搜索][重置]   ← 服务端检索，非前端过滤
  el-table(:data=items v-loading)
    ID | 昵称(sortable) | 手机号(sortable) | 积分(sortable) | 碳等级(sortable) | 注册时间(sortable) | 操作
    ↑ @sort-change 回写 order_by/order_dir 到 useTable
  el-pagination(:total=pagination.total @current-change/@size-change → useTable)
[Dialog 调整积分] 同 R8
```
三列表页（用户/订单/商品）同构，仅搜索字段与可排序列不同；全部复用 `useTable`。

#### 2.4.3 Open Questions（提交架构师/后端确认）

- **Q1（搜索字段范围）**：各端点搜索字段白名单？建议 `users`:`keyword`(nickname/phone) ；`orders`:`keyword`(order_no)/`status` ；`exchange-items`:`keyword`(name)/`category`。请确认/补充。
- **Q2（可排序列白名单）**：允许排序的字段？建议 `users`:`created_at/points_balance/carbon_level`；`orders`:`created_at/status`；`exchange-items`:`sort_order/created_at`。需后端白名单校验防 order-by 注入。
- **Q3（排序参数命名）**：采用 `order_by`+`order_dir`（snake_case，对齐本项目契约）还是 gin-vue-admin 式 `orderKey`+`desc`？本人倾向前者，保持本项目风格统一。
- **Q4（软删语义）**：`DELETE /exchange-items/:id` 已软删 `is_active=false` 且 `ListAdmin` 已过滤；前端是否仅需「成功提示 + 列表该项消失」？是否需要「恢复/硬删」能力？
- **Q5（信封不变）**：列表响应继续用 `data.items`+`data.pagination{page,page_size,total,total_pages}`，不改为 gin-vue-admin 的 `list/total`，确认？
- **Q6（冒烟测试 DB 策略）**：后端 testify 集成测试用真实 Postgres（docker-compose 已有）还是 sqlite 内存/事务回滚？如何拿到带 `AdminAuth` 中间件的 gin engine 做 `httptest`？
- **Q7（契约 lint 形式）**：P1 先用「vitest 断言视图字段⊆`api_spec.md`」轻量起步，还是直接上 OpenAPI 生成类型？本人建议前者先落地、后者 P2。
- **Q8（OpenAPI 单一真源）**：后端是否已在 handler 写 swaggo 注释？若无，是否借 R9 补注释，使 `swag init` 产出 `docs/docs.go` 作为契约真源？

### 2.5 开源调研结论（映射到 R9，摘要）

1. **列表搜索/排序**：以 **gin-vue-admin（24.9K★，同 Go Gin+Vue3+Element Plus 栈）** 为唯一真源范式 —— 后端搜索结构体内嵌 `PageInfo{page,page_size}` + `form` tag 搜索字段 + 白名单 `order_by/order_dir`；前端统一 `useTable` 组合式。避免自创参数约定。
2. **联调冒烟**：后端用 **testify + httptest**（`NewRecorder` 单 handler / `NewServer` 端到端 + `suite.Suite` 干净事务）覆盖登录→列表[搜索/排序]→CRUD 黄金链路；前端用 **Playwright/vitest** 跑同一链路。gin-vue-admin/go-admin 自带 test 目录佐证该做法成熟。
3. **契约漂移防护**：分级落地（zod 运行时校验 → swaggo 生成 OpenAPI → openapi-typescript/orval 生成类型+CI diff → oasdiff/Spectral PR 级检测）。P1 先以「vitest 契约映射 lint」轻量起步。
4. **表格组件**：**不引低星外部库**（pro-table-vue3 仅 16★ 上游），内化 **ProTable 模式**为内部 `useTable` 组合式，尊重 R8「仅 el-table+el-pagination」决策且达最高配。

> 设计原则（用户长期偏好）：**不重复造轮子**——优先复用上述成熟范式；**欲速则不达**——按最顶配落地，不为省事走捷径；**git 版本控制**——本 PRD 独立提交 `docs/R9-integration-PRD.md`。
