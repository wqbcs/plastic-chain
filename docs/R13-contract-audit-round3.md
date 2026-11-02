# R13 第三轮独立审计：前后端路由契约全量比对

> 审计人：齐活林（Qi）· 交付总监 —— 主理人独立审计，非成员自评
> 审计日期：2026-08-04
> 审计方法：机械化集合差（后端注册路由 ∩ 前端调用端点），非抽样、非人工目测
> 前两轮发现见：`docs/R13-project-audit-2026-08-03.md`、`.workbuddy/memory/2026-08-04.md`

---

## 0. 为什么做这一轮

第二轮审计逮到 AI 识别的前后端契约不匹配（前端发 FormData，后端收 JSON）。
单条缺陷本身不可怕，可怕的是**它暗示契约层从未被机械化校验过** —— 靠人工目测，
逮到一条只能说明运气好，不能说明只有一条。

所以这一轮不抽样，把**后端全部注册路由**与**两端前端全部调用端点**做完整集合差。

---

## 1. 审计方法与口径

### 1.1 数据提取

| 侧 | 提取方式 | 归一化 |
|---|---|---|
| 后端 | 递归解析 `*.go`（排除 `_test.go`）的 `.GET/.POST/.PUT/.DELETE/.PATCH("...")`，**并递归解析 `Group("...")` 变量链还原完整前缀** | `:id`/`:name` → `:p` |
| C 端 | `frontend-mini-program/src/**` 的 `url: '...'` | `${var}` → `:p` |
| 后台 | `frontend-mini-component/src/**` 的 `<任意标识符>.get/post/put/delete('...')` | 同上 |

**关键：Group 变量链必须递归还原。** 后端路由散落在 `app.go` 的嵌套 Group 里
（`/api/v1` → `/admin` → `/carbon-coefficients`），只 grep 路由字面量会得到
`/carbon-coefficients` 这种残缺片段，比对必然全是假阳性。还原后得到 **110 条完整路由骨架**。

### 1.2 一个必须记录的方法论教训

**第一版扫描脚本只匹配 `http.get(`，漏掉了 `api.get(`，直接导致后台"40 个端点全部命中"的错误结论。**

修正后统计后台请求前缀分布：

```
51 http      ← 主流写法
 1 axios     ← src/api/index.js:54，refresh token 绕过拦截器防递归（合理设计，非缺陷）
 1 api       ← src/api/satisfaction.ts:25 ← 就藏在这里
```

**唯一一个用不同导入名的文件，恰好就是唯一一个路径写错的文件。** 这不是巧合：
新功能（UX-4）由不同人在不同时间加入，绕开了既有写法，也就同时绕开了既有的一致性约束。

> 教训沉淀：任何"批量扫描得出零缺陷"的结论，必须先自证扫描器的覆盖面。
> 先统计"被扫描对象的形态分布"，确认无遗漏形态，再谈结论。

---

## 2. 审计结果总览

| 维度 | 数量 |
|---|---|
| 后端注册路由（归一化骨架） | 110 |
| C 端调用端点 | 53 |
| 后台调用端点 | 40 + 1（satisfaction，第一版漏扫） |
| **前端调用 → 后端无对应路由** | **2**（1 真 1 误报） |
| **路径写错（前缀缺失）** | **1** |
| 后端已注册 → 前端未调用 | 21（含 11 个合理项） |

---

## 3. P0 缺陷（3 条）

### P0-D · C 端 `/points-transactions` 后端无此路由

**证据链**

```
前端定义   frontend-mini-program/src/api/index.ts:566-567
           async function listPointsTransactions(params) {
             const res = await request({ url: '/points-transactions', params })
           }
前端导出   frontend-mini-program/src/api/index.ts:730
前端测试   frontend-mini-program/src/tests/api.test.js:223  api.listPointsTransactions()

后端路由   ✗ 不存在。grep 全量 *.go：
           model/models.go:85          TableName() → "points_transactions"（仅表名）
           repository/points_repository.go:20        （仅仓储层）
           handler/  ✗ 零 handler
           app.go    ✗ 零路由注册
```

**性质判定：不是运行时 404，比 404 更隐蔽。**

grep 全量 C 端页面，**没有任何页面调用 `listPointsTransactions`**。所以它是：
- 一个前端定义了、后端从未实现的**空壳函数**；
- 一个**正在测试后端不存在的接口**的测试用例（`api.test.js:223`）——伪价值测试，
  它证明的只是"前端能拼出这个 URL"，不能证明任何端到端能力。

**为什么这比普通 404 更值得警惕**：它制造了"积分流水功能已具备"的**契约幻觉**。
仓储层 `points_repository.go` 已就绪、模型已建表、前端 API 已封装、测试已"通过"——
四层齐备，唯独中间的 handler + 路由是空的。任何人看这四层证据都会以为功能是通的。

**处置建议（待 PM 拍板）**
- 方案 A（推荐）：**补齐后端**。碳账户页看积分流水是真实用户需求，且仓储层已就绪，
  只缺 handler + 路由，成本低、价值实。
- 方案 B：删除前端死函数 + 对应测试，消除契约幻觉。

---

### P0-E · `/debug/pprof/*` 与 `/metrics` 无鉴权、无环境开关，生产裸奔

**证据链**

```go
// backend/internal/app/app.go:362-363（NewRouter 主体，无任何条件分支）
// ===== R12 observability: pprof (internal) + hand-rolled /metrics =====
registerObservability(r, recyclingRepo, notificationRepo, recoveryRepo, userRepo)

// backend/internal/app/app.go:379-387
debug := r.Group("/debug/pprof")          // ← 挂在根 engine，无中间件
{
    debug.GET("/",        gin.WrapF(pprof.Index))
    debug.GET("/cmdline", gin.WrapF(pprof.Cmdline))
    debug.GET("/profile", gin.WrapF(pprof.Profile))
    debug.GET("/symbol",  gin.WrapF(pprof.Symbol))
    debug.GET("/trace",   gin.WrapF(pprof.Trace))
    debug.GET("/:name",   gin.WrapF(pprof.Index))   // ← 含 /heap /goroutine /allocs
}

r.GET("/metrics", func(c *gin.Context) { ... })    // ← 同样无中间件
```

注释自称 `pprof (internal)`，但**代码里没有任何东西让它 internal**：
没有 env 判断、没有 auth 中间件、没有 IP 白名单、没有独立监听端口。

**风险等级：P0（CWE-200 敏感信息暴露）**

| 端点 | 暴露内容 |
|---|---|
| `/debug/pprof/heap` | **完整堆内存快照** —— JWT、密码明文、DB 连接串、用户 PII 全在里面 |
| `/debug/pprof/goroutine` | 全部协程栈，暴露内部调用链与并发模型 |
| `/debug/pprof/profile` | 30 秒 CPU profile，**采集期间显著占用 CPU** → 可被反复调用做 DoS |
| `/debug/pprof/cmdline` | 进程启动参数（可能含配置路径、明文 flag） |
| `/metrics` | 用户总数、待核验订单数、活跃回收点数等业务经营指标 |

一个未鉴权的 `curl http://host/debug/pprof/heap > heap.out` 就能把整个进程内存搬走。

**处置建议**：三选一或组合
1. `if cfg.Env != "production"` 包裹 `registerObservability`；
2. 挂 admin JWT 中间件 / 独立 IP 白名单；
3. 移到独立管理端口（只 bind 127.0.0.1），不随主服务对外。

注：R12 引入这段时的设计意图（零第三方依赖手写 exposition）是对的，
**问题不在实现，在暴露面控制缺失**。

---

### P0-F · 后台满意度接口缺 `/admin` 前缀，UX-4 功能整页 404

**证据链**

```ts
// frontend-mini-component/src/api/satisfaction.ts
// 第 7 行注释（正确）：
//   GET /admin/satisfaction/aggregate?scope=global

// 第 25 行代码（错误）：
const res = await api.get('/satisfaction/aggregate', { params: { scope } })
//                         ^^^^^^^^^^^^^^^^^^^^^^^ 缺 /admin
```

```
baseURL   src/api/index.js:6   'http://localhost:8080/api/v1'
实际请求  GET /api/v1/satisfaction/aggregate
后端注册  GET /api/v1/admin/satisfaction/aggregate     ← 只有这个
结果      404
```

**代码与它自己上方 18 行处的注释直接矛盾。** 注释写对了，代码写错了。

**影响面（完整功能链全部失效）**
```
src/router/index.js:33         路由 /satisfaction 已注册
src/layouts/AdminLayout.vue:70 侧边栏菜单「满意度调研」已挂
src/views/SatisfactionView.vue 视图已实现（NPS/CSAT/CSI 全套展示）
src/api/satisfaction.ts:25     ← 断在这一行
后端 satisfaction_handler.go   已实现且路由已注册
```

**两端都做完了，就差一个 `/admin` 前缀，整条链断在中间。** 这正是 P0-D 那种
"多层齐备造成功能已交付的错觉"的又一实例——UX-4 在台账上是"已交付"。

---

## 4. P1 / P2 发现

### P1-A · `PUT /admin/carbon-coefficients/:material` 后端已实现，前端从未接入

```
后端    app.go 注册 PUT /api/v1/admin/carbon-coefficients/:p          ✓ 已实现
前端    src/api/carbon.js:6  注释里列了这个接口                        ✓ 知道它存在
        src/api/carbon.js    只实现 get / post / import / export 四个   ✗ 无 update 函数
```

后果：碳系数只能新增（POST upsert）不能按路径更新，管理员改单条系数得走全量 POST。
功能可用但不完整，注释又暗示它可用 —— 与 P0-D/F 同源的"契约幻觉"，只是等级低。

### P2-A · 4 个 `.env` 文件已被 git 跟踪

```
$ git ls-files | grep -i '\.env'
frontend-mini-component/.env
frontend-mini-component/.env.development
frontend-mini-program/.env.development
frontend-mini-program/.env.production
```

架构师本轮已在 `.gitignore` 补 `.env`，但**已跟踪文件不受 .gitignore 约束**，
必须 `git rm --cached` 才能真正移除。

当前内容仅 `VITE_API_BASE_URL`，**无密钥，暂不构成泄露**。
但这是个定时炸弹：一旦后续有人往 `.env` 里塞真实密钥，会被静默提交。
现在处理成本是 4 条 `git rm --cached`，将来处理成本是重写 git 历史 + 轮换全部密钥。

---

## 5. 21 个"后端有、前端未调"路由的分类

| 分类 | 数量 | 明细 | 判定 |
|---|---|---|---|
| 开放 API（供第三方） | 5 | `/open/carbon`、`/open/carbon/:p`、`/open/cert/verify/:p`、`/open/leaderboard/team`、`/open/org-cert/:p` | ✅ 合理，R12 第三波设计如此 |
| 碳普惠对接 | 1 | `/carbon/public`（X-Api-Key 保护） | ✅ 合理 |
| 运维探针 | 2 | `/health`、`/metrics` | ⚠️ `/metrics` 见 P0-E |
| pprof | 6 | `/debug/pprof/*` | 🔴 见 P0-E |
| WebSocket | 3 | `/ws/dashboard`、`/ws/leaderboard`、`/ws/notify` | ✅ 误报，前端经 `utils/ws.ts` 连接，非 HTTP url 字面量 |
| 账密登录/注册 | 2 | `/auth/login`、`/auth/register` | ⚠️ C 端只用微信登录，后台走 `/admin/login`；这两个是**无人调用的认证入口**，攻击面白送，建议确认是否保留 |
| 功能未接 | 2 | `PUT /admin/carbon-coefficients/:p`、`GET /admin/satisfaction/aggregate` | 🔴 见 P1-A、P0-F |

> `/auth/login` + `/auth/register` 值得单独警惕：**无人调用的认证端点是纯攻击面**。
> 若为历史遗留，应删除；若为预留，应在文档中标注并确认其密码强度校验、
> 速率限制与正式入口同级 —— 否则它会成为绕过微信登录风控的旁路。

---

## 6. 本轮结论

三轮独立审计的共同指向：**这个项目的问题不是"没做"，而是"做了但没接通"。**

- 第二轮：AI 识别（前端做了、后端做了、请求体格式对不上）
- 第三轮：满意度调研（前后端全做完、差一个 `/admin` 前缀）
- 第三轮：积分流水（模型/仓储/前端 API/测试四层齐备、中间 handler 是空的）

台账上它们都是"已交付"。**每一层单独看都是完整的，只有跨层比对才能发现断点。**
这类缺陷单元测试抓不到（各层内部自洽）、代码评审抓不到（评审只看单个 PR）、
人工目测抓不到（要同时记住 110 条后端路由和 93 个前端调用点）。

只有机械化的跨层集合差能抓到。**建议将本轮脚本固化为 CI 检查项**，
每次 PR 自动跑一次前后端契约比对，把"契约幻觉"堵在合入之前。

---

## 7. 待办转派

| 编号 | 缺陷 | 建议承接 | 前置决策 |
|---|---|---|---|
| P0-D | `/points-transactions` 无后端 | 架构师设计 → 工程师实现 | PM 拍板补齐 or 删除 |
| P0-E | pprof/metrics 裸奔 | 架构师（暴露面方案）→ 工程师 | 无需决策，必修 |
| P0-F | satisfaction 缺 `/admin` | 工程师（1 行） | 无需决策，必修 |
| P1-A | 碳系数 PUT 未接 | 工程师 | 无 |
| P2-A | 4 个 `.env` 已跟踪 | 主理人（随统一提交处理） | 无 |
| — | 契约比对脚本固化进 CI | 架构师 | PM 排期 |
