# 塑链 · R12 第三波后续 · 开放 API 平台架构设计（FE-6 / SP-4）

> 文档类型：架构设计 + 任务分解（只读开放 API 收敛）
> 负责人：高见远（Architect）
> 关联 PRD：`docs/R12-openapi-PRD.md`
> 关联迭代：R12 第三波后续 · 分支 `feat/r12-openapi`
> 配套交付：`docs/R12-openapi-reference.md`（O-5 第三方接入文档）、`docs/R12-openapi-class-diagram.mermaid`、`docs/R12-openapi-sequence-diagram.mermaid`
> 约束：本批仅新建文件 + 最小化扩展既有 service/handler；**不修改**已交付的 `docs/R12-third-wave-ARCHITECTURE.md` 及任何已闭环文档；不写实现代码。

---

## §0 设计决策（直接采用 PRD §6 五项裁决 + 衔接细节）

本批全部端点只读（GET），统一收敛到 `/api/v1/open/*`，挂既有 `middleware.APIKeyAuth` + 复用 `carbonLimiter`。以下五项裁决由 PRD §6 采信，本架构直接采用，契约字段已与代码核实：

### 裁决 1 · O-6 / Q4 既有端点别名策略
- **保留为稳定别名，不弃用、不迁移、零破坏已接入第三方**：`/api/v1/carbon/public`（APIKeyAuth，查询参数 `?user_id=&team_id=`）与 C 端 `/api/v1/certificates/:cert_no`（AuthRequired）保持原样。
- **逻辑单源、零分叉**：新增 `/api/v1/open/carbon/:user_id`（路径参数形态）与既有 `/carbon/public` **共用同一业务单源 `certSvc.GetPublicView`**——前者由 `OpenHandler.UserCarbon` 读路径 `:user_id` 后委托 `GetPublicView`，后者由 `CertHandler.PublicCarbon` 读查询参数后委托 `GetPublicView`。两条路径输出字段完全等同（含本批扩展字段），契约等同。
- **证书核验为独立只读端点**：新增 `/api/v1/open/cert/verify/:cert_no`，属 `APIKeyAuth` 域（`X-Api-Key`）；与既有 C 端 `AuthRequired` 的 `/certificates/:cert_no`（`CertHandler.View`）**鉴权域不同、互不替换**。两者读取同一 `CertRecord`，但开放端点额外返回 `verified`（防篡改比对）且不泄露 `issued_by`。

### 裁决 2 · Q3 频率限制
- `/open` 组与既有 `/carbon` 组**共用同一 `carbonLimiter` 实例**（定义一次、两处 `Use`）：`middleware.RateLimit(10.0/60.0, 5, keyFunc)`，key 取 `X-Api-Key` 或回退 `ClientIP`，约 10 次/分钟、burst 5。
- 本批**不新建**任何限流中间件/网关。超限返回 **HTTP 429**（`code:429, message:"rate limit exceeded"`，带 `Retry-After` 头）。
- 按 Key 维度独立限流/可吊销属 **O-8(P2)**，不在本批。

### 裁决 3 · Q1 单 Key 优先，多 Key 向后兼容
- 本批（O-1~O-6）维持单 Key：`SysConfig(carbon.wellbeing.api_key)`，复用既有 `middleware.APIKeyAuth`，**不引入 `openapi.keys`、不改 `APIKeyAuth` 实现**。
- O-8(P2) 预留 `SysConfig(openapi.keys)` = JSON 数组 `["sk-xxx","sk-yyy"]`；届时 `APIKeyAuth` 校验语义扩展为「单 Key 命中 **或** 数组任一命中」，存量单 Key 配置继续有效、**零迁移**。本批在 `SysConfig` 仅读取既有单 Key，不做写操作。

### 裁决 4 · Q5 积分字段来源
- 开放碳视图的 `points` = **`User.points_balance`**（O(1) 单表读取，经 `userRepo.FindByID`），**绝不**聚合 `PointsTransaction`，亦不输出任何 PII（`open_id`/`phone`/`issued_by` 等一律不出现在开放响应）。
- team 维度：本端点 `points` 置 **0**（团队积分见 leaderboard 端点的 `total_points`）；如后续需团队聚合积分，列为 P2 扩展。

### 裁决 5 · Q2 隐私/授权默认公开
- 本批**默认对持合法 `X-Api-Key` 的第三方公开聚合/派生数据**（减碳量、等级、积分、回收量、循环次数、证书核验）。
- C 端「允许公开我的减排数据」开关列为 **P2** 合规后续，不在本批阻塞；涉 PIPL 的正式授权流程由法务/P2 另走。

### 衔接细节（engineering）
- **挂载**：在 `app.go` 路由构建函数中，将既有 `carbonLimiter` 提升为 `/carbon` 与 `/open` 两组共享；新增 `open := v1.Group("/open")`，`open.Use(middleware.APIKeyAuth(sysConfigRepo), carbonLimiter)`，注册三条路由。
- **`certSvc` 扩展**：`NewCertService` 增加 `userRepo` 依赖（用于 `points`）；`CarbonPublicView` 扩展字段（见 §2）；新增 `VerifyCert(no) (*CertVerifyResult, error)` 复用私有 `computeCertPayloadHash` 生成 `verified`。
- **`OpenHandler`**：新增 `backend/internal/handler/open_handler.go`，持有 `teamService`、`certSvc`，实现 `TeamLeaderboard` / `UserCarbon` / `VerifyCert` 三方法。

---

## §1 框架选型

| 维度 | 选型 | 说明 |
|------|------|------|
| 后端框架 | Go + Gin + GORM（沿用） | 零新 Go module；分层 handler→service→repository→model |
| 鉴权 | `middleware.APIKeyAuth(sysConfigRepo)` | 校验 `X-Api-Key` vs `SysConfig(carbon.wellbeing.api_key)`；缺失/错→401/2008。不改写 |
| 限流 | `middleware.RateLimit`（golang.org/x/time/rate，已依赖） | 复用既有 `carbonLimiter` 实例；超限→429 |
| 数据存储 | 复用 `CarbonAccount` / `CertRecord` / `User` / `Team` 表 | sqlite 内存测试 + MySQL 双方言可移植；不引入专有语法 |
| 响应信封 | `pkg/response` 统一 `{code,message,data}` | 成功 `code:0` |
| 前端 | 本批**零前端改动** | O-7 后台 Key 管理页为 P2，不在本批；O-5 接入文档为 Markdown，非代码 |
| 部署/文档 | 静态 Markdown 接入指南 | `docs/R12-openapi-reference.md`，随本批交付，先于开发者门户 |

---

## §2 端点契约表（三个端点）

> **通用**：全部 `GET`；请求头必须 `X-Api-Key: <key>`；成功体 `{code:0,message:"success",data:...}`；失败体 `{code,message,data:null}`。
> **通用错误**：缺/错 Key → `401 {code:2008}`；超频 → `429 {code:429}`（带 `Retry-After`）。

### E1 · `GET /api/v1/open/leaderboard/team`
- **handler**：`OpenHandler.TeamLeaderboard` → `teamService.GetTeamLeaderboard(scope, metric, limit, false)`
- **Query**：
  - `scope`：`all`(默认) / `week` / `month` / `season`；非法值回落 `all`
  - `metric`：`carbon`(默认) / `points`；非法值回落 `carbon`
  - `limit`：默认 `50`，建议上限 `100`；`<=0` 回落 `50`
- **200 data**：`TeamLeaderboardEntry[]`（字段同既有：`rank, team_id, team_name, avatar_url, tier, total_carbon_reduction_kg, total_points, member_count, delta_vs_prev`）
- **错误**：`401/2008`、`429`

### E2 · `GET /api/v1/open/carbon/:user_id`
- **handler**：`OpenHandler.UserCarbon` → `certSvc.GetPublicView(userID, teamID)`
- **路径**：`user_id` (uint64)。可选查询 `?team_id=` 走团队聚合（次级路径）。
- **兼容别名（T2）**：`GET /api/v1/open/carbon?user_id=&team_id=` 复用 `CertHandler.PublicCarbon`，契约等同。
- **200 data**：`CarbonPublicView`（扩展后字段）：

  | 字段 | 类型 | 来源 |
  |------|------|------|
  | `total_carbon_reduction_kg` | number | `CarbonAccount.TotalCarbonReductionKg` |
  | `total_recycled_kg` | number | `CarbonAccount.TotalRecycledKg` |
  | `cycles_completed` | int | `CarbonAccount.CyclesCompleted` |
  | `cert_no` | string | 最近 `CertRecord.CertNo`（无则空） |
  | `level` | string | 遗留别名 = `badge_level`（为 `/carbon/public` 兼容保留） |
  | `badge_level` | string | `CarbonAccount.BadgeLevel` |
  | `level_progress` | int | `CarbonAccount.LevelProgress` |
  | `last_activity_at` | string\|null | `CarbonAccount.LastActivityAt` (RFC3339) |
  | `points` | int | `User.PointsBalance`（team 维度置 0） |
  | `last_updated` | string | 服务端 `Now().In(utc8)` (RFC3339) |

- **用户不存在**：经 `carbonRepo.GetOrCreate` **返回零值视图（非 404）**，与既有 `/carbon/public` 行为一致。
- **错误**：`401/2008`、`429`

### E3 · `GET /api/v1/open/cert/verify/:cert_no`
- **handler**：`OpenHandler.VerifyCert` → `certSvc.VerifyCert(no)`
- **路径**：`cert_no`（字符串）
- **200 data**：`CertVerifyResult`：

  | 字段 | 类型 | 说明 |
  |------|------|------|
  | `subject_type` | string | `USER` / `TEAM` |
  | `subject_name` | string | 主体名称 |
  | `carbon_kg` | number | 减排量 |
  | `issued_at` | string | 签发时间 (RFC3339) |
  | `verify_url` | string | 本地查询端点 |
  | `payload_hash` | string | 存储的 sha256 防篡改摘要 |
  | `verified` | bool | 重算 canonical payload 的 sha256 == `payload_hash` |

- **证书不存在**：`404 {code:4011}`（经 `mapServiceError` 映射 `ErrCertNotFound`）。
- **不泄露**：`issued_by` 等签发者信息不返回。
- **错误**：`401/2008`、`429`、`404/4011`

---

## §3 调用流程（时序图）

> 三端点时序见 `docs/R12-openapi-sequence-diagram.mermaid`。摘要如下（每个端点均先过 `APIKeyAuth` 再经 `carbonLimiter`，任一失败即中断）：

### E1 团队榜
```
Client → APIKeyAuth → carbonLimiter → OpenHandler.TeamLeaderboard
  → TeamService.GetTeamLeaderboard(scope, metric, limit, false)
  → response.Success([TeamLeaderboardEntry...])
```

### E2 碳账户只读视图
```
Client → APIKeyAuth → carbonLimiter → OpenHandler.UserCarbon
  → CertService.GetPublicView(userID, teamID)
       ├─ carbonRepo.GetOrCreate(userID)        // 用户不存在→零账户
       ├─ certRepo.LatestBySubject(...)          // 取 cert_no
       └─ userRepo.FindByID(userID).PointsBalance // points
  → response.Success(CarbonPublicView)
```

### E3 证书核验
```
Client → APIKeyAuth → carbonLimiter → OpenHandler.VerifyCert
  → CertService.VerifyCert(no)
       ├─ certRepo.GetByCertNo(no)               // 不存在→404/4011
       └─ computeCertPayloadHash(...) 比对 payload_hash → verified
  → response.Success(CertVerifyResult)
```

---

## §4 任务表（T1–T4，按依赖排序）

| ID | 任务 | 源文件（新建/修改） | 依赖 | 优先级 |
|----|------|----------------------|------|--------|
| **T1** | 开放 API 核心：新增 `OpenHandler` + 扩展 `certSvc` + 挂载 `/open/*` | `backend/internal/handler/open_handler.go`(新)；`backend/internal/service/cert_service.go`(改：扩展 `CarbonPublicView`/`GetPublicView`、新增 `CertVerifyResult`+`VerifyCert`、构造器增加 `userRepo`)；`backend/internal/app/app.go`(改：`NewCertService` 增 `userRepo`；提升 `carbonLimiter` 共享；`open := v1.Group("/open")` 注册三路由) | — | P0 |
| **T2** | O-6 别名衔接：在 `/open` 组注册 `/open/carbon`（查询形态）复用 `certHandler.PublicCarbon`；标注 `/carbon/public` 为 legacy alias；确认两形态契约等同 | `backend/internal/app/app.go`(改：`open.GET("/carbon", certHandler.PublicCarbon)`) | T1 | P1 |
| **T3** | 第三方接入文档（O-5） | `docs/R12-openapi-reference.md`(新) | T1 | P1 |
| **T4** | 集成测试：handler 集成测试（APIKey 对抗 + 三端点 happy path + cert 篡改 `verified` 真假 + user-not-found 零视图）+ 前端零改动回归 | `backend/internal/handler/open_handler_test.go`(新) | T1, T2 | P0 |

> **顺序**：**T1 →（T2 ∥ T3）→ T4**。T1 为基础；T2/T3 可在 T1 后并行；T4 依赖 T1+T2 完成后收口。

---

## §5 依赖包

- **后端：无新增 Go module。** 复用既有：`github.com/gin-gonic/gin`、`gorm.io/gorm`、`golang.org/x/time/rate`（限流已在用）、`crypto/sha256`（标准库）。
- **前端：无新增 npm 包**（本批零前端改动）。
- **文档：无依赖**（纯 Markdown）。

---

## §6 共享知识（跨端点约束，供 Engineer 遵循）

- 统一响应信封 `{code,message,data}`；成功 `code:0`；业务/系统错误见 `pkg/errcode`。
- 鉴权：缺/错 `X-Api-Key` → `401 {code:2008}`（`errcode.APIKeyInvalid`，由 `APIKeyAuth` 直接 `c.Abort`）。
- 限流：`carbonLimiter` 10/min、burst 5 → 超限 `429 {code:429, message:"rate limit exceeded"}`，带 `Retry-After`(秒)。
- 证书不存在 → `404 {code:4011}`（`errcode.CertNotFound`），由 `mapServiceError` 映射 `ErrCertNotFound`（见 `processing_shop_handler.go`）。
- 时间：**UTC+8** 约定；`issued_at` 用 `time.RFC3339`；`last_updated` 服务端 `time.Now().In(utc8)`。
- 防篡改：`verify` 端点重算 `computeCertPayloadHash(subject_type, subject_id, carbon_kg, issued_at)` 与存储 `payload_hash` 比对得 `verified`（**复用既有私有函数，单源**）。
- `GetPublicView` 对不存在用户经 `carbonRepo.GetOrCreate` 返回**零视图（非 404）**；团队聚合严格复用 `teamRepo.AggregateForTeams(metric="carbon", scope="all")`，与团队榜同口径（§6.8 约束）。
- `points`（开放视图）= `User.PointsBalance`；team 维度本端点置 0。
- **绝不返回 PII**：`open_id` / `phone` / `issued_by` 等敏感字段不出现在任何开放响应。
- 分支：`feat/r12-openapi`；sqlite 内存测试 + MySQL 双方言可移植。

---

## §7 待明确（本批范围外 / 需后续确认）

1. **team 维度 `points`**：本端点 team 聚合 `points` 置 0 是否可接受？若需真实团队积分，建议 P2 走团队积分聚合扩展（不阻塞本批）。
2. **`/open/carbon` 的 `team_id` 查询参数**：PRD 主路径为 `user_id`；team 聚合是否需在开放端点暴露，还是仅保留 `user_id`？建议本批仅 `user_id`，team 聚合留 P2。
3. **O-7 / O-8（P2）**：后台 API Key 管理页（生成/查看/吊销，掩码）+ 多 Key（`openapi.keys` JSON 数组）不在本批；本批仅单 Key。
4. **`cert_no` 入参校验**：是否需 400 预校验格式/长度？建议直接查库，命中即返回，未命中 404/4011（更简单、与既有一致）。
5. **C 端「允许公开」开关（Q2）**：推迟 P2 合规；本批默认对持 Key 方公开。

---

*© 塑链项目团队 · 架构设计文档（FE-6/SP-4 开放 API 平台），仅供 R12 第三波后续批次评审与 Engineer 落地，不含实现代码。*
