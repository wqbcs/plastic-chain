# R13 第四轮独立审计 · 鉴权覆盖面

> 审计人：齐活林（交付总监）· 独立执行，不采信任何成员自报结论
> 日期：2026-08-04
> 维度：**鉴权与暴露面覆盖**（前三轮未覆盖的维度）
> 前序：第一轮项目审计 `R13-project-audit-2026-08-03.md`、第三轮路由契约比对 `R13-contract-audit-round3.md`

---

## 0. 为什么做这一轮

前三轮分别覆盖了「工程质量」「部署可运行性」「前后端路由契约」。有一个维度始终没有被机械检查过：
**每一条路由实际套用了哪条中间件链，是否与它所承载的数据敏感度匹配。**

这个维度特别容易出「做了但没接通」——中间件写好了、注册了、单测也过了，但某几条路由恰好挂在了组外面。
单测不会发现，因为单测通常直接调 handler，绕开了路由组。

## 1. 方法

不抽样。从 `backend/internal/app/app.go` 的 `NewRouter()` 逐层展开路由组树，
对每个组记录其 `Use()` 链，再把叶子路由归属到对应链上。对可疑项进入 handler 源码逐行验证。

**中间件链全景**（`app.go:154-365`）：

| 挂载点 | 中间件链 | 说明 |
|---|---|---|
| 根引擎 `r` | `CORS` + `StructuredLogger` | 全局，无鉴权 |
| `/health` | 仅全局 | 合理 |
| `/ws/dashboard`<br>`/ws/leaderboard`<br>`/ws/notify` | **仅全局，无鉴权** | 见 §2.2 / §2.3 |
| `/api/v1/auth/*` | 全局 + `authLimiter`（部分） | 见 §2.1 |
| `/api/v1`（公开若干） | 仅全局 | `recovery-points` / `feed/recent` / `source/:code`，只读公开数据，合理 |
| `/api/v1/admin/login` | 全局 + `authLimiter` | 刻意放在公开组（拿 token 前不能要求 token），**正确** |
| `/api/v1`（c 组） | 全局 + `AuthRequired` | C 端主体，正确 |
| `/api/v1/admin` | 全局 + `AdminAuth` | 后台主体，正确 |
| `/api/v1/carbon` | 全局 + `APIKeyAuth` + `carbonLimiter` | 碳普惠对外，正确 |
| `/api/v1/open` | 全局 + `APIKeyAuth` + `carbonLimiter` | 开放平台，正确 |
| `/api/v1/m/login` | **仅全局** | 见 §2.1 |
| `/api/v1/m/*`（mAuth 子组） | 全局 + `MAdminAuth` | 正确 |
| `/debug/pprof/*`、`/metrics` | **仅全局** | 已立项 SEC-5，本轮不重复 |

整体结论：**组级中间件设计是正确的**，边界划分清晰，`admin/login` 放公开组这类细节处理得当。
问题集中在「挂在组外面的那几条」。

---

## 2. 发现

### 2.1 AUTHZ-1（P1）· M 端登录无限流，且 bcrypt 让它同时成为 CPU 耗尽放大器

**证据**：`app.go:348-350`
```go
m := v1.Group("/m")
{
    m.POST("/login", authHandler.MLogin)   // ← 无 authLimiter
    mAuth := m.Group("")
    mAuth.Use(middleware.MAdminAuth())
    ...
}
```

对照全部 5 个凭据入口：

| 端点 | 限流 |
|---|---|
| `POST /api/v1/auth/register` | ✅ authLimiter |
| `POST /api/v1/auth/login` | ✅ authLimiter |
| `POST /api/v1/auth/wechat-login` | ✅ authLimiter |
| `POST /api/v1/admin/login` | ✅ authLimiter |
| `POST /api/v1/m/login` | ❌ **无** |

5 个里漏了 1 个。`authLimiter` 定义在 `app.go:169`（5 req/min per IP，burst 2），
写得没问题，只是这一条没套上——典型的「做了但没接通」。

**为什么是 P1 而不是 P2**：`MLogin`（`auth_handler.go:169-204`）用 bcrypt 校验口令
（`crypto.ComparePasswordHash`，`auth_handler.go:194`）。bcrypt 单次约 100ms CPU。
这让该端点具有**双重危害**：

1. **撞库**：M 端账号是回收点管理员，权限包括核销订单、登记库存、驳回订单——
   拿下一个 M 端账号即可伪造回收量、刷积分。而登录名是**联系电话**
   （`recoveryRepo.FindByContactPhone`，`auth_handler.go:180`），手机号是弱枚举空间。
2. **CPU 耗尽**：无鉴权 + 无限流 + 每请求 100ms bcrypt = 天然的放大攻击面。
   并发 100 请求即可吃满一个核。这比撞库更好利用，因为不需要猜中任何口令。

**修法**：`m.POST("/login", authLimiter, authHandler.MLogin)`。一行。

**附带（P3）**：`auth_handler.go:189` 在「回收点存在但管理员账号不存在」时返回
`"manager account not found"`，而其余失败返回 `"invalid phone or password"`。
这个措辞差异构成用户枚举侧信道。建议统一为后者。

---

### 2.2 AUTHZ-2（P2）· 三个 WebSocket 升级器 `CheckOrigin` 无条件放行

**证据**：
- `handler/dashboard_ws.go:21` — `CheckOrigin: func(r *http.Request) bool { return true }`
- `handler/leaderboard_ws.go:18` — 同上
- `handler/notify_ws.go:18` — 同上

`dashboard_ws.go:15-17` 的注释已自认：「permissive for the demo dashboard...
in production this should validate the Origin header」——知道要改，没改。

**为什么只是 P2**：本项目 WS 鉴权走 `?token=` 查询参数而非 Cookie。
CSWSH（跨站 WebSocket 劫持）的前提是浏览器自动携带凭据；query token 不会被自动携带，
攻击页面无法获取受害者的 token（除非已有 XSS，那时已经全线失守）。
所以真实影响退化为「任意源可发起匿名连接」，与 §2.4 的资源问题合流。

仍应修：纵深防御，且能顺带收敛 §2.4 的攻击面。建议按 `APP_ENV` 分支——
development 放行，production 校验 Origin 白名单（复用 `middleware.CORS()` 已有的允许列表，
避免两处配置漂移）。

---

### 2.3 AUTHZ-3（P2）· 匿名 `/ws/dashboard` 持续外泄平台级经营指标

**证据**：`app.go:160-161`
```go
// Realtime dashboard stream (anonymous demo allowed; optional ?token= for auth).
r.GET("/ws/dashboard", dashboardWSHandler.Handle)
```

推送载荷为 `service.DashboardSnapshot`（`dashboard_service.go:20-30`）：

```go
TotalRecycledKg  float64  `json:"total_recycled_kg"`
TotalCarbonKg    float64  `json:"total_carbon_kg"`
ActivePoints     int64    `json:"active_points"`
TodayOrders      int64    `json:"today_orders"`
TotalUsers       int64    `json:"total_users"`
PointsCirculated int      `json:"points_circulated"`
RecoveryPoints   []RecoveryPointStat `json:"recovery_points"`
```

**逐字段核查过，无任何 PII**——全是聚合量，回收点信息本身也是公开的（垃圾桶位置）。
所以不是数据泄露事故，而是**经营数据泄露**：总用户数、今日订单量、积分流通量
属于竞对情报，任何人 `wscat -c ws://host/ws/dashboard` 即可持续订阅。

定级 P2 而非 P0。但需要产品侧确认：大屏是否真的要允许匿名？
如果大屏部署在校园公共场所的展示机上，匿名是刚需（展示机不方便存 token）；
如果只在后台内网看，就该要求鉴权。这是产品决策，不是技术决策。

---

### 2.4 AUTHZ-4（P2）· WebSocket 升级无连接数上限，goroutine 可被无限拉起

**证据**：三个 WS 端点均无鉴权（`/ws/dashboard`、`/ws/leaderboard` 完全匿名；
`/ws/notify` 无 token 时 `userID=0` 仍然 `hub.Register(client)`，见 `notify_ws.go:45-50`），
且升级路径上无任何速率限制或连接数上限。每个连接会：
- 分配一个 `Client` 结构 + `send` channel（`ws.NewClient`）
- 启动 2 个 goroutine（`go client.WritePump()` / `go client.ReadPump()`，`notify_ws.go:55-56`）
- 被 `WritePump` 的 ticker 持有直到断连（`hub.go:313`）

无认证的 goroutine 工厂。建议：给 WS 升级路径加 per-IP 连接数上限
（复用现有 `middleware.RateLimit` 的 keyFunc 模式，零新依赖）。

---

## 3. 经验证安全的项（重要，避免后续重复审计）

### 3.1 `/ws/notify` 不存在横向越权 ✅

初始假设是：房间号如果来自客户端传参，任何人都能订阅他人通知。**验证后否定**。

`notify_ws.go:37-53`：
```go
var userID uint64
if token := c.Query("token"); token != "" {
    if claims, err := jwt.ParseAndValidate(token); err == nil {
        userID = claims.UserID          // ← 来自已验签的 claims
    }
}
...
if userID != 0 {
    h.hub.Subscribe(client, "user:"+strconv.FormatUint(userID, 10))
}
```

房间号由**验签后的 JWT claims** 推导，不接受任何客户端指定。token 无效时 `userID=0`，
不订阅任何用户房间。设计正确。

### 3.2 客户端无法自主订阅任意房间 ✅

`ws/hub.go:292-307` 的 `ReadPump` **完全丢弃入站消息**：
```go
for {
    if _, _, err := c.conn.ReadMessage(); err != nil {
        break
    }
}
```
读取结果既不解析也不路由，只用于探测断连与刷新 read deadline。
即不存在「客户端发 subscribe 帧加入任意房间」的通路。设计正确。

### 3.3 组级边界划分正确 ✅

`AuthRequired` / `AdminAuth` / `MAdminAuth` / `APIKeyAuth` 四套中间件各司其职，
`/api/v1/admin/login` 刻意放公开组并加限流（`app.go:188-190` 有注释说明理由）——
这类「必须绕过鉴权但要补偿性防护」的细节处理得当。

---

## 4. 对第三轮 P0-D 结论的修正

第三轮把 `PointsTransaction` 判为「模型/仓储都在，但两头悬空的死链」。**本轮修正**：

`DashboardService`（`dashboard_service.go:33-38`）持有 `pointsRepo *repository.PointsTransactionRepository`，
并用它计算大屏的 `PointsCirculated` 字段。所以：

- **仓储层不是死代码**，它有真实在跑的调用方。
- 缺失的**只有 HTTP 端点**（handler + 路由）。

这加强了「补齐」相对「删除」的性价比：仓储已被生产路径验证可用，
补一个 handler + 一条路由即可打通，不存在「补出来的代码没人验证过」的风险。
已同步给许清楚作为决策输入。

---

## 5. 汇总

| ID | 级别 | 问题 | 位置 | 修复成本 |
|---|---|---|---|---|
| AUTHZ-1 | **P1** | M 端登录无限流（撞库 + bcrypt CPU 放大） | `app.go:350` | 1 行 |
| AUTHZ-2 | P2 | 3 处 WS `CheckOrigin` 无条件放行 | `dashboard_ws.go:21`<br>`leaderboard_ws.go:18`<br>`notify_ws.go:18` | 小 |
| AUTHZ-3 | P2 | 匿名大屏外泄经营指标 | `app.go:161` | 需产品决策 |
| AUTHZ-4 | P2 | WS 无连接数上限 | 三处 WS 升级路径 | 中 |
| AUTHZ-5 | P3 | MLogin 错误措辞不一致导致用户枚举 | `auth_handler.go:189` | 1 行 |
| AUTHZ-6 | P3 | `/auth/refresh` 无限流（无鉴权 DB 查询放大器） | `app.go:179` | 见下 |

零 P0。这是四轮审计里第一次没有 P0——说明组级鉴权设计本身是扎实的。

### 5.1 AUTHZ-6 补录 —— 由工具抓出、人工漏掉的一条

**本条不是人工审计发现的，是把规则固化进 `scripts/audit_contract.py` 之后，工具抓出来的。**
我在 §2.1 手工列举「全部 5 个凭据入口」时，把 `POST /api/v1/auth/refresh` 漏了——
它在 `app.go:179`，紧挨着 3 个已加限流的兄弟端点，视觉上完全融入。
这恰好证明了 §6 的论点：**人工每轮重读 `app.go` 不可靠，必须机器化。**

**定级 P3 的理由**：`RefreshToken`（`auth_service.go:246-247`）走 `jwt.ParseRefreshToken`
做签名校验，不是 bcrypt。HS256 验签极廉价且无密钥不可伪造，**不存在暴力破解风险**，
也没有 §2.1 那样的 CPU 放大。残留风险只是「无鉴权的数据库查询放大器」
（每请求一次 `refreshRepo.GetByUserID`，`auth_service.go:252`）。

**修复时必须注意的陷阱（务必不要直接套 `authLimiter`）**：
本项目是**校园场景**，大量学生共用同一 NAT 出口。`authLimiter` 是
5 req/min **per ClientIP**（`app.go:169-171`）——直接套到 refresh 上，
一个宿舍楼的学生会互相挤占配额，token 刷新失败即掉线。这会造成大面积误伤。
建议二选一：
- (a) 单独定义一个宽松限流器（如 60 req/min per IP），refresh 专用；
- (b) 从 refresh token 的 claims 解出 UserID 作为限流 key（`middleware.RateLimit`
  已支持自定义 keyFunc，零改造），按用户而非按 IP 计数——这是更正确的做法，
  NAT 无关，且精确匹配「单个用户不该高频刷 token」的真实意图。

**顺带记录一处做得对的地方**：`auth_service.go:48-51` 的 `hashToken` 只持久化
refresh token 的 SHA-256，从不存明文。库被拖走也无法直接冒用会话。这是正确设计。

---

## 6. 方法论沉淀

**「中间件写对了」和「中间件套上了」是两件事。**

本轮唯一的 P1 不是中间件实现有问题——`authLimiter` 写得完全正确，
5 个凭据入口里 4 个都套上了。问题是第 5 个恰好挂在组外面，
而它旁边的 `mAuth` 子组又把后续 4 条路由保护得好好的，视觉上非常像「已经保护了」。

这类缺陷单测抓不到：handler 单测直接调 `MLogin`，根本不经过路由组。
契约测试也抓不到：请求能通，只是没限流。
**只有把路由树和中间件链一起展开做覆盖比对才会显形。**

建议做成常态化检查：扩展 `scripts/audit_contract.py`，
在解析 `Group()` 链时一并记录 `Use()` 链，输出「路由 → 中间件链」全表，
并对「凭据类端点必须有限流」「写操作端点必须有鉴权」这类规则做断言。
这比人工每轮重读 `app.go` 可靠得多。

**已落地，且立刻兑现了价值。** `scan_backend()` 现在同时解析 `Use()` 链与路由行
内联中间件实参，`check_authz()` 断言两条规则。接进去跑第一次就抓出了
AUTHZ-6（`/auth/refresh` 缺限流）——**而那正是我人工审计时漏掉的一条**。
写规则的人自己都会漏，这是机器化最直接的论据。

限流器识别不硬编码变量名，而是收集所有 `xxx := middleware.RateLimit(...)` 的左值
（`RX_LIMITER_DEF`），所以将来新增限流器无需改脚本。

### 6.1 扫描器自证（沿用第三轮确立的纪律）

第三轮确立过一条纪律：**任何「扫描得出零缺陷」的结论，必须先自证扫描器覆盖面。**
断言类检查还要多证一步——**证明它不是恒真的**。

自证方法：临时移除 `PUBLIC_WRITE_ALLOW` 中的 `/api/v1/auth/logout`，重跑。

```
移除 logout 白名单后违规数: 3（应为 3，多出的即 logout）
    POST /api/v1/auth/logout   写操作端点无鉴权中间件
    POST /api/v1/auth/refresh  凭据端点缺限流
    POST /api/v1/m/login       凭据端点缺限流
```

两个方向都得到证明：
1. **规则真的在求值**——白名单一撤，被遮蔽项立即浮出，不是恒返回空。
2. **`auth` 识别没坏**——其余约 100 条写操作端点全部正确通过。
   若中间件链解析有 bug，这里会喷出几十条假阳性；一条都没有，说明
   `resolve_mw()` 的递归继承是对的。
