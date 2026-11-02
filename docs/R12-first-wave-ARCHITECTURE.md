# 塑链 · R12 第一波（基础体验 + 赛事核心）系统架构设计

> 文档类型：架构设计 + 任务分解（SOP 架构阶段产出，不含实现代码）
> 架构师：高见远（Gao）· 角色 software-architect
> 输入：`docs/R12-first-wave-PRD.md`、`docs/R12-improvement-research.md`、既有基础设施代码
> 关联迭代：R12 第一波（OP-1 / UX-1 / SP-1 / FE-3 / FE-1 / CO-4）
> 技术栈：Go/Gin/GORM/MySQL（测试 glebarez/sqlite）· C 端小程序 `frontend-mini-program/`（Vue3+Vant）· 管理后台 `frontend-mini-component/`（Vue3+Element Plus）· Python FastAPI+YOLOv8 AI（本波不改）
> 铁律：**禁止引入 AGPL/GPL 依赖**；WebSocket **扩展现有进程内 Hub**（零新依赖）；CO-4 仅给 `CarbonCoefficient` 加 3 字段、不破坏 `carbon_score=weightKg×factor` 链路。

---

## §0 决策裁决表（Q1–Q6 逐项拍板）

> 以下结论为本迭代**最终裁决**，工程实现以本表为准，不再保留「待裁决」。

| # | 问题 | **裁决结论** | 理由 | 影响文件 / 端 |
|---|------|--------------|------|----------------|
| **Q1** | 核验端形态 | **C 端「核验员模式」+ 后台审核页** | ① 复用现有 `wx.scanCode` 与 C 端登录，零新增账号体系；② 后端 `/api/v1/m` 路由组 + `MAdminAuth`（roles `manager`/`recycler`）+ `MLogin` **已存在**，仅 `VerifyDelivery`/`RegisterStock`/`ReportIssue` 为桩，补全即可；③ 独立小程序需额外类目资质，本波不做。 | `frontend-mini-program/`：新增核验员模式页 + store；`backend`：`recycling_handler.go`/`recycling_service.go`（真实验核）；`frontend-mini-component/`：`VerifyReviewView.vue`（异常审核） |
| **Q2** | WebSocket 部署 | **扩展现有进程内 `ws/hub.go` 加 room（零新依赖）**；Centrifugo 仅作规模化备选（本波不引入） | R11 已定「无新依赖」原则；`Hub` 当前仅全局广播，加 `rooms` 即可支持定向。Room 命名：`user:{id}`（FE-3 定向）、`board:live`（SP-1 榜单广播）。 | `backend/internal/ws/hub.go`（MODIFY）；新增 `handler/leaderboard_ws.go`、`service/notification_service.go` |
| **Q3** | LCA 系数来源 | **运营手动录入 + 天工 LCA 定期（季度/赛前）同步导入（CSV/JSON 模板），不联网实时拉取** | 避免外部依赖与合规风险；`source` 字段落地即可溯源；实时拉取留 P2。旧数据默认 `BUILTIN`。 | `model/models.go`（`CarbonCoefficient` +3 字段）；`service/carbon_service.go`（导入/导出）；后台 `CarbonFactorView.vue` |
| **Q4** | 微信订阅消息 | **本波仅站内信 + WS 实时推送；`subscribeMessage` 降级 P2** | 在线场景 WS 覆盖，离线落站内信、下次进入拉取；订阅消息需类目资质与用户授权，成本高于收益，留 P2。 | `service/notification_service.go`；C 端 `NotificationCenter.vue` + WS 工具 |
| **Q5** | 封榜权限 | **管理后台配置封榜时间与开关（`SysConfig`：`leaderboard.freeze.enabled` / `leaderboard.freeze.at` / `leaderboard.freeze.label`），大屏仅展示 FROZEN** | 运营可控、可审计；大屏不暴露操作入口，避免现场误操作。封榜采用「展示冻结」：冻结期间大屏快照走 memoized 缓存，公开排名不再变动。 | `service/bigscreen_service.go`（memoize）；后台 `BigScreenConfig.vue`；`ws` 快照含 `frozen` 字段 |
| **Q6** | 分包体积红线 | **新增「大屏/通知」独立分包不进主包；CI 增加主包体积卡点（≤2MB）** | 沿用既有分包策略；骨架屏/缓存为前端改造不触后端。大屏 Web 页挂在后台项目（独立 route/lazy chunk），不影响小程序主包。 | `frontend-mini-program/app.json`（subpackages）、`vite.config.js`（size gate）；后台 `package.json` 增 `echarts`/`vue-echarts` |

---

## §1 实现方案

### 1.1 框架选型（沿用既有栈，新增依赖最小化）

| 层 | 选型 | 新增依赖 | 许可证 | 说明 |
|----|------|----------|--------|------|
| 后端 WS | 扩展 `gorilla/websocket`（已依赖）进程内 Hub + room | **0** | BSD-2 | 零新依赖 |
| 后端监控 | `net/http/pprof`（标准库）+ 手写 `/metrics` Prometheus 文本格式 | **0** | — | 不引入 `prometheus/client_golang`，降低供应链风险；如后续需丰富指标再引入 |
| C 端引导 | Vant `van-popup`/`van-steps` 自定义（小程序无 DOM，driver.js 不适用） | **0** | MIT(Vant) | `driver.js`/`vue3-tour` 仅用于 Web/后台 |
| 后台/大屏可视化 | `echarts` + `vue-echarts` | **2**（后台） | Apache-2.0 / MIT | SP-1 大屏必需 |
| 后台引导（可选） | `driver.js` | **0/1**（后台，可选） | MIT | 后台首次巡检引导，非阻塞 |
| C 端 RUM（可选） | 腾讯云 `aegis-mp-sdk` | **0**（SDK 包可选，提供 no-op 回退） | 商业 SaaS 免费额度 | 不阻断构建，缺 Key 时自动降级 |

### 1.2 模块划分

**后端（Go）**
- `model`：CO-4 `CarbonCoefficient` 加 `source`/`standard_version`/`source_url`；新增 `Notification` 模型；`User` 加 `onboarded`（UX-1）。
- `ws`：`Hub` 增加 room（定向/广播），保留全局广播给既有运维大屏。
- `repository`：新增 `notification_repository`；`carbon_repository` 增 Upsert/Import/List(带 source)；`recovery_point_repository` 增 `AdjustStockKg`（±）；`points_repository` 增 `AddEarn`。
- `service`：新增 `notification_service`（持久化 + WS 定向推送）、`bigscreen_service`（榜单快照 + 封榜 memoize + `SnapshotProvider` 适配器）、`carbon_service`（因子 CRUD/导入/导出）；`recycling_service` 补全真实验核（Verify/Reject/ReportIssue）+ `getCarbonFactor` 改读 `CarbonCoefficient`；`team_service` 导出 `InvalidateLeaderboards()`（验核后刷新缓存）。
- `handler`：新增 `notification_handler`、`leaderboard_ws`、`carbon_handler`；`recycling_handler` 真实验核；`app.go` 接线 realtime Hub、新路由、pprof/metrics。

**前端 C 端（`frontend-mini-program/`，Vue3+Vant）**
- OP-1：分包 + 三级缓存（`utils/cache.js`：内存→`wx.setStorageSync`→网络）+ `van-skeleton` 骨架 + RUM 回退。
- UX-1：`OnboardingGuide.vue` 三步气泡引导（步骤读 `SysConfig`），`onboarded` 标记。
- FE-3：`NotificationCenter.vue` + `NotificationSettings.vue` + `utils/ws.js`（实时推送）+ 未读红点。
- FE-1：核验员模式（`store/verifier.js` 切换角色上下文）+ `VerifierHome.vue` + `VerifyScan.vue`（`wx.scanCode`）。

**前端管理后台（`frontend-mini-component/`，Vue3+Element Plus）**
- CO-4：`CarbonFactorView.vue`（因子管理 + 来源徽标 + 导入/导出）。
- FE-3：`NotificationBroadcast.vue`（圈选人群群发 + 送达/已读统计）。
- SP-1：`BigScreenConfig.vue`（封榜开关/时间 + 生成投屏链接）。
- FE-1：`VerifyReviewView.vue`（异常审核）。
- 实时大屏端：`BigScreenView.vue`（独立 route + lazy chunk，ECharts + `animation:false` + `sampling:'lttb'` + 心跳/重连退避）。

**部署形态**
- 后端单体进程：运维大屏 Hub（全局）+ 实时 Hub（room）共存；pprof 仅内网端口。
- 大屏为后台项目内独立路由（或独立静态托管），投屏机访问 `/#/big-screen?scope=team&token=...`。
- 无新增中间件（NATS/Redis/Centrifugo 留规模化备选）。

---

## §2 文件列表及相对路径

> 图例：**【新】** 新增文件；**【改】** 修改既有文件。后端模型迁移由 GORM AutoMigrate 自动完成。

### 2.1 后端 Go

| 文件 | 状态 | 说明 |
|------|------|------|
| `backend/internal/model/models.go` | 【改】 | `CarbonCoefficient` 加 `source`/`standard_version`/`source_url`（默认 `BUILTIN`/-/空）；`User` 加 `Onboarded bool` |
| `backend/internal/model/notification.go` | 【新】 | `Notification` 模型（UserID/EventType/Title/Body/RefType/RefID/IsRead/ReadAt） |
| `backend/internal/ws/hub.go` | 【改】 | 加 `rooms map[string]map[*Client]bool`、`defaultRoom`；`Subscribe/Unsubscribe/PublishToRoom/PublishToUser/BroadcastGlobal`；周期 tick 按 `defaultRoom` 定向 |
| `backend/internal/repository/notification_repository.go` | 【新】 | 通知 CRUD、按用户分页、标记已读/全部已读、广播写入 |
| `backend/internal/repository/carbon_repository.go` | 【改】 | 增 `UpsertCoefficient`、`ImportCoefficients(rows)`、`ListWithSource()`；既有 `GetCoefficientByMaterial` 复用 |
| `backend/internal/repository/recovery_point_repository.go` | 【改】 | 增 `AdjustStockKg(pointID, delta float64)`（clamp ≥0） |
| `backend/internal/repository/points_repository.go` | 【改】 | 增 `AddEarn(userID, amount, sourceType, sourceID, desc)`（写 `PointsTransaction` + 增 `User.PointsBalance`） |
| `backend/internal/repository/recycling_repository.go` | 【改】 | 增 `RejectOrder(code, reason)`（写 `notes`+状态 REJECTED）、`ListPendingByPoint(pointID, page, size)` |
| `backend/internal/service/notification_service.go` | 【新】 | `Notify/Broadcast/ListForUser/MarkRead/MarkAllRead/Stats`；依赖 `NotificationRepository` + `ws.Hub` |
| `backend/internal/service/bigscreen_service.go` | 【新】 | `BuildSnapshot(scope,metric,limit)`（读 team/leaderboard/sysConfig）；封榜 memoize；`leaderboardProvider` 实现 `ws.SnapshotProvider` |
| `backend/internal/service/carbon_service.go` | 【新】 | 因子 `List/Upsert/Import/Export`（CO-4），校验 `source` 枚举 |
| `backend/internal/service/recycling_service.go` | 【改】 | 真 `VerifyOrder(code, verifierID)`/`RejectOrder`/`ReportIssue`；`getCarbonFactor` 优先读 `CarbonCoefficient`，回退硬编码；验核后触发积分 + 通知 + 库存 + 榜单失效 |
| `backend/internal/service/team_service.go` | 【改】 | 导出 `InvalidateLeaderboards()`（包装 `invalidateAll`） |
| `backend/internal/handler/recycling_handler.go` | 【改】 | `VerifyDelivery`→真实验核；`RejectOrder`；`ReportIssue` 真实写异常 |
| `backend/internal/handler/notification_handler.go` | 【新】 | C 端列表/已读/设置；后台群发/统计 |
| `backend/internal/handler/leaderboard_ws.go` | 【新】 | `GET /ws/leaderboard?scope=&metric=&token=` → realtime Hub `board:live` |
| `backend/internal/handler/carbon_handler.go` | 【新】 | 后台因子 CRUD + 导入/导出 |
| `backend/internal/handler/dashboard_ws.go` | 【改】 | 适配 room 共存（既有全局广播行为不变） |
| `backend/internal/app/app.go` | 【改】 | 接线 realtimeHub/notificationService/carbonService；新增路由；注册 pprof/`/metrics`；验核/通知/因子/大屏路由 |
| `backend/cmd/server/main.go` | 【改】 | `AutoMigrate` 增加 `&model.Notification{}` |
| `backend/pkg/errcode/errcode.go` | 【改】 | 增 `VerifyCodeExpired=4006`、`OrderAlreadyVerified=4007`、`VerifyCodeInvalid=4008` |

### 2.2 前端 C 端 `frontend-mini-program/`

| 文件 | 状态 | 说明 |
|------|------|------|
| `src/pages/NotificationCenter.vue` | 【新】 | 通知中心（列表 + 未读红点 + 全部已读） |
| `src/pages/NotificationSettings.vue` | 【新】 | 订阅类型开关 |
| `src/pages/VerifierHome.vue` | 【新】 | 核验员主页（库存水位 + 待核/异常） |
| `src/pages/VerifyScan.vue` | 【新】 | 扫码核验（`wx.scanCode` → 调用 `verify-delivery`） |
| `src/components/OnboardingGuide.vue` | 【新】 | UX-1 三步气泡引导（Vant） |
| `src/components/SkeletonCard.vue` | 【新】 | OP-1 骨架占位（封装 `van-skeleton`） |
| `src/api/notification.js` | 【新】 | 通知中心/设置 API |
| `src/api/verifier.js` | 【新】 | M 端验核/库存/异常 API |
| `src/utils/cache.js` | 【新】 | 三级缓存（内存 Map→storage→网络） |
| `src/utils/ws.js` | 【新】 | 小程序 WebSocket 客户端（心跳/退避重连） |
| `src/utils/rum.js` | 【新】 | aegis-mp-sdk 薄封装（缺 Key 时 no-op） |
| `src/store/notification.js` | 【新】 | 未读数 state |
| `src/store/verifier.js` | 【新】 | 核验员模式 + manager token |
| `src/router/index.js` | 【改】 | 新增通知中心/设置/核验员路由（独立分包） |
| `src/pages/Home.vue` | 【改】 | 引导挂载点 + 核验员模式入口 |
| `src/store/index.js`（或 user store） | 【改】 | `onboarded` 标记 + 切换 |
| `app.json` | 【改】 | 新增 `subpackages`（通知/核验员分包） |
| `vite.config.js` | 【改】 | 分包预加载 + 主包体积卡点脚本（Q6） |

### 2.3 前端管理后台 `frontend-mini-component/`

| 文件 | 状态 | 说明 |
|------|------|------|
| `src/views/CarbonFactorView.vue` | 【新】 | CO-4 因子管理（来源徽标 + 导入/导出） |
| `src/views/NotificationBroadcast.vue` | 【新】 | FE-3 群发 + 送达/已读统计 |
| `src/views/BigScreenConfig.vue` | 【新】 | SP-1 封榜开关/时间 + 生成投屏链接 |
| `src/views/VerifyReviewView.vue` | 【新】 | FE-1 异常审核（通过/驳回） |
| `src/views/BigScreenView.vue` | 【新】 | SP-1 实时大屏（ECharts + vue-echarts） |
| `src/api/carbon.js` | 【新】 | 因子 API |
| `src/api/notification.js` | 【新】 | 通知 API |
| `src/api/bigscreen.js` | 【新】 | 大屏配置/投屏链接 API |
| `src/router/index.js` | 【改】 | 增路由（lazy）+ 大屏独立 layout |
| `src/layouts/*.vue` 或菜单配置 | 【改】 | 新增菜单项（因子/群发/大屏/审核） |
| `package.json` | 【改】 | 增 `echarts`、`vue-echarts`（必需）；`driver.js`（可选） |

### 2.4 文档（本波产出）

| 文件 | 状态 |
|------|------|
| `docs/R12-first-wave-ARCHITECTURE.md` | 【新】（本文件） |
| `docs/R12-class-diagram.mermaid` | 【新】 |
| `docs/R12-sequence-diagram.mermaid` | 【新】 |

---

## §3 数据结构与接口

### 3.1 Mermaid 类图

详见 `docs/R12-class-diagram.mermaid`，要点如下：

- **`CarbonCoefficient`**：保留全部既有字段，新增 `Source(string)`、`StandardVersion(string)`、`SourceURL(string)`；旧行迁移默认 `Source="BUILTIN"`。
- **`Notification`【新】**：`UserID/EventType/Title/Body/RefType/RefID/IsRead/ReadAt/CreatedAt`；与 `User` 一对多。
- **`User`**：新增 `Onboarded bool`（UX-1）。
- **`RecyclingOrder`**：复用 `VerifyCode`/`VerifyCodeExpiresAt`/`Status`(PENDING_VERIFY→VERIFIED/REJECTED)/`VerifiedBy`/`VerifiedAt`/`Notes`/`WeightKg`/`RecoveryPointID`；验核流程不改表结构。
- **`RecoveryPoint`**：`AdjustStockKg(delta)`（±，clamp≥0）。
- **`Hub`【改】**：`rooms map[string]map[*Client]bool`、`defaultRoom string`；`Subscribe/Unsubscribe/PublishToRoom/PublishToUser/BroadcastGlobal`；`Client` 增加 `rooms []string`。
- **`SnapshotProvider` 接口**：`BuildPayload()([]byte,error)`；`leaderboardProvider` 实现之。
- **服务依赖**：`NotificationService → Hub`；`RecyclingService → NotificationService + TeamService + CarbonCoefficient`；`BigScreenService → TeamService + LeaderboardService + SysConfig`；`CarbonService → CarbonCoefficient`。

### 3.2 关键模型定义（Go 片段，仅示意字段）

```go
// CarbonCoefficient（在 models.go 增量追加）
type CarbonCoefficient struct {
    // ...既有字段保持不变...
    Source          string `gorm:"column:source;type:varchar(16);not null;default:'BUILTIN'" json:"source"`            // BUILTIN/TIANGONG/IPCC/...
    StandardVersion string `gorm:"column:standard_version;type:varchar(32);default:''" json:"standard_version"`
    SourceURL       string `gorm:"column:source_url;type:varchar(255);default:''" json:"source_url"`
}

// Notification【新文件 model/notification.go】
type Notification struct {
    ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
    EventType string    `gorm:"column:event_type;type:varchar(32);not null" json:"event_type"` // deposit_success/points_credited/rank_changed/contest_start/verify_pass
    Title     string    `gorm:"column:title;type:varchar(128);not null" json:"title"`
    Body      string    `gorm:"column:body;type:varchar(512);not null;default:''" json:"body"`
    RefType   string    `gorm:"column:ref_type;type:varchar(32);default:''" json:"ref_type"`
    RefID     uint64    `gorm:"column:ref_id;type:bigint unsigned;default:0" json:"ref_id"`
    IsRead    bool      `gorm:"column:is_read;type:boolean;default:false" json:"is_read"`
    ReadAt    *time.Time `gorm:"column:read_at" json:"read_at"`
    CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}
func (Notification) TableName() string { return "notifications" }

// User 增量
type User struct {
    // ...既有字段...
    Onboarded bool `gorm:"column:onboarded;type:boolean;default:false" json:"onboarded"`
}
```

### 3.3 WebSocket 消息协议（JSON Schema）

**① 大屏榜单快照（`board:live` 周期推送，默认 3s）**
```json
{
  "type": "leaderboard_snapshot",
  "ts": 1690000000000,
  "scope": "all", "metric": "carbon",
  "frozen": false,
  "freeze_label": "校园碳中和挑战赛",
  "freeze_countdown_sec": 0,
  "total_carbon_kg": 1234.5,
  "participants": 1280,
  "teams":    [ {"rank":1,"team_id":1,"team_name":"环保先锋社","tier":"S","score":2100.0,"member_count":30} ],
  "personal": [ {"rank":1,"user_id":2,"nickname":"小红","score":120.5} ]
}
```

**② 用户通知推送（`user:{id}` 事件触发）**
```json
{
  "type": "notification",
  "ts": 1690000000000,
  "data": {
    "id": 12, "event_type": "verify_pass",
    "title": "核验通过", "body": "订单 #1024 已核验，积分已到账 +12",
    "ref_type": "recycling_order", "ref_id": 1024,
    "created_at": "2026-08-20T10:00:00Z", "is_read": false
  }
}
```

**③ 客户端订阅（连接时由 URL query 决定，无需上行消息）**
- 大屏：`GET /ws/leaderboard?scope=all&metric=carbon&token=<adminOrShareToken>`
- C 端：`GET /ws/notify?token=<userJWT>`（连接即加入 `user:{uid}` 房间）

### 3.4 Hub Room 设计（核心扩展）

```
Hub
 ├─ clients: map[*Client]bool            // 全部连接（全局广播 + 清理）
 ├─ rooms:  map[string]map[*Client]bool  // room -> 成员集合
 ├─ defaultRoom: string                  // 周期 tick 目标房间（realtime Hub = "board:live"；dashboard Hub = "" 即全局）
 ├─ Subscribe(c, room) / Unsubscribe(c, room)
 ├─ PublishToRoom(room, payload)         // 定向（FE-3 单用户 = PublishToRoom("user:"+uid, p)）
 ├─ PublishToUser(uid, payload)          // = PublishToRoom("user:"+uid, p)
 └─ BroadcastGlobal(payload)             // 既有全局广播（运维大屏）
```
- 客户端连接时：若带有效 `token`，`UserID` 解析后自动 `Subscribe(c, "user:"+uid)`。
- 大屏客户端：连接即 `Subscribe(c, "board:live")`。

---

## §4 程序调用流程（时序图）

> 完整 Mermaid 见 `docs/R12-sequence-diagram.mermaid`，以下为四张核心图。

### 4.1 SP-1 实时滚榜 + 封榜

```mermaid
sequenceDiagram
    participant Admin as 后台(运营)
    participant Cfg as SysConfig
    participant Screen as 大屏(BigScreenView)
    participant WS as realtime Hub(board:live)
    participant BS as BigScreenService
    participant TS as TeamService
    participant LS as LeaderboardService

    Screen->>WS: GET /ws/leaderboard?scope=all&metric=carbon
    WS->>Screen: 订阅 board:live，立即首帧
    loop 每 3s（ticker）
        WS->>BS: BuildSnapshot(scope,metric,limit)
        BS->>Cfg: 读 leaderboard.freeze.*
        BS->>TS: GetTeamLeaderboard(scope,metric,limit,force)
        BS->>LS: GetTop(metric,limit)
        BS-->>WS: LeaderboardSnapshot(含 frozen)
        WS-->>Screen: 推送快照（ECharts 平滑过渡）
    end
    Admin->>Cfg: 开启封榜 + 设定 freeze.at
    Note over BS: 封榜生效→快照 memoize，frozen=true，公开排名冻结
    WS-->>Screen: 后续推送 frozen=true + 倒计时
```

### 4.2 FE-3 事件 → 实时推送

```mermaid
sequenceDiagram
    participant Svc as RecyclingService/Admin
    participant NS as NotificationService
    participant DB as NotificationRepo
    participant Hub as realtime Hub(user:{uid})
    participant App as C端小程序(ws.js)

    Svc->>NS: Notify(uid, event, title, body, ref)
    NS->>DB: Insert Notification(IsRead=false)
    NS->>Hub: PublishToUser(uid, notificationJSON)
    Hub-->>App: WS 推送 type=notification
    App->>App: 更新未读红点 + 本地缓存
    Note over App: 离线时落库，下次进入 GET /notifications 拉取
```

### 4.3 FE-1 扫码核验 → 积分到账

```mermaid
sequenceDiagram
    participant V as 核验员(C端核验模式)
    participant H as RecyclingHandler
    participant RS as RecyclingService
    participant RR as RecyclingRepo
    participant PR as RecoveryPointRepo
    participant PTS as PointsRepo
    participant NS as NotificationService
    participant TS as TeamService

    V->>H: POST /api/v1/m/verify-delivery {verification_code}
    H->>RS: VerifyOrder(code, verifierID)
    RS->>RR: FindByVerifyCode(code)
    RR-->>RS: Order(PENDING_VERIFY)
    RS->>RR: UpdateStatus(VERIFIED, verified_by, verified_at)
    RS->>PTS: AddEarn(userID, amount, RECYCLE_VERIFY, orderID)
    RS->>PR: AdjustStockKg(pointID, +weightKg)
    RS->>NS: Notify(userID, verify_pass, "核验通过", ...)
    RS->>TS: InvalidateLeaderboards()
    RS-->>H: ok
    H-->>V: {status:VERIFIED, points:+12}
    NS-->>Hub: PublishToUser(userID) 实时通知
```

### 4.4 CO-4 因子导入（季度同步）

```mermaid
sequenceDiagram
    participant Op as 运营(后台)
    participant CH as CarbonHandler
    participant CS as CarbonService
    participant CR as CarbonRepo
    participant DB as CarbonCoefficient

    Op->>CH: POST /admin/carbon-coefficients/import (CSV/JSON)
    CH->>CS: Import(rows)
    CS->>CS: 校验 source 枚举 + 字段
    CS->>CR: UpsertCoefficient(逐行, 同 material_type 更新)
    CR->>DB: INSERT/UPDATE(source,standard_version,source_url,factors)
    CS-->>CH: 导入成功 N 行
    Note over RS: recycling_service.getCarbonFactor 后续优先读该表（CO-4 生效）
```

---

## §5 任务列表（T1–T13，按实现顺序分组）

> 依赖关系：前端任务可并行，但均依赖对应后端 API（T5）就绪；后端按 模型→WS→仓储→服务→Handler 自底向上。

| ID | 任务 | 涉及文件（关键） | 依赖 | 优先级 |
|----|------|------------------|------|--------|
| **T1** | 后端数据模型与迁移 | `model/models.go`【改】、`model/notification.go`【新】、`cmd/server/main.go`【改】、`pkg/errcode/errcode.go`【改】 | — | P0 |
| **T2** | WebSocket Hub 房间扩展（Q2） | `ws/hub.go`【改】 | — | P0 |
| **T3** | 后端仓储层扩展 | `repository/notification_repository.go`【新】、`carbon_repository.go`【改】、`recovery_point_repository.go`【改】、`points_repository.go`【改】、`recycling_repository.go`【改】 | T1 | P0 |
| **T4** | 后端服务层：通知/大屏/碳因子/真实验核 | `service/notification_service.go`【新】、`bigscreen_service.go`【新】、`carbon_service.go`【新】、`recycling_service.go`【改】、`team_service.go`【改】 | T2,T3 | P0 |
| **T5** | 后端 Handler + 路由 + 监控端点 | `handler/recycling_handler.go`【改】、`notification_handler.go`【新】、`leaderboard_ws.go`【新】、`carbon_handler.go`【新】、`dashboard_ws.go`【改】、`app/app.go`【改】 | T4 | P0 |
| **T6** | C 端性能与监控底座（OP-1） | `utils/cache.js`【新】、`utils/ws.js`【新】、`utils/rum.js`【新】、`components/SkeletonCard.vue`【新】、`app.json`【改】、`vite.config.js`【改】、`router/index.js`【改】 | — | P0 |
| **T7** | C 端新手引导 3 步（UX-1） | `components/OnboardingGuide.vue`【新】、`pages/Home.vue`【改】、`store/index.js`【改】 | T1(轻) | P0 |
| **T8** | C 端通知中心 + 订阅 + WS（FE-3） | `pages/NotificationCenter.vue`【新】、`NotificationSettings.vue`【新】、`api/notification.js`【新】、`store/notification.js`【新】 | T5 | P0 |
| **T9** | C 端核验员模式（FE-1） | `pages/VerifierHome.vue`【新】、`VerifyScan.vue`【新】、`api/verifier.js`【新】、`store/verifier.js`【新】、`router/index.js`【改】 | T5 | P0 |
| **T10** | 后台碳因子管理（CO-4） | `views/CarbonFactorView.vue`【新】、`api/carbon.js`【新】 | T5 | P1 |
| **T11** | 后台群发 + 大屏配置 + 审核（FE-3/SP-1/FE-1） | `views/NotificationBroadcast.vue`【新】、`BigScreenConfig.vue`【新】、`VerifyReviewView.vue`【新】、`api/notification.js`【新】、`api/bigscreen.js`【新】、`router/index.js`【改】、`layouts`【改】 | T5 | P0 |
| **T12** | 实时大屏端（SP-1） | `views/BigScreenView.vue`【新】、`router/index.js`【改】、`package.json`【改】（echarts/vue-echarts） | T5 | P0 |
| **T13** | 测试与集成校验 | 后端单测（notification/verify/ws room/CO-4 import）、前端冒烟、迁移校验、许可证扫描、CI 主包体积卡点（Q6） | T1–T12 | P0 |

**任务分组逻辑**：T1–T5 后端自底向上；T6–T9 C 端；T10–T12 后台/大屏；T13 收口。

---

## §6 依赖包列表（许可证红线）

### 6.1 可安全引入（MIT / Apache-2.0 / BSD / 标准库）

| 包 | 层 | 许可证 | 用途 | 改动点 |
|----|----|--------|------|--------|
| `gorilla/websocket` | 后端 | BSD-2 | 既有，room 扩展 | 无新增（已依赖） |
| `net/http/pprof` | 后端 | 标准库 | OP-1 pprof | `app.go` import |
| （手写 `/metrics`） | 后端 | — | OP-1 Prometheus 文本格式 | 不引入 client_golang |
| `echarts` | 后台 | Apache-2.0 | SP-1 大屏 | `frontend-mini-component/package.json` |
| `vue-echarts` | 后台 | MIT | SP-1 ECharts Vue 封装 | 同上 |
| `driver.js` | 后台（可选） | MIT | 后台首次引导 | 同上（可选） |
| `Vant van-skeleton` | C 端 | MIT | OP-1 骨架 | 无新增依赖 |
| `aegis-mp-sdk` | C 端（可选） | 商业 SaaS 免费额度 | OP-1 RUM | 可选，缺 Key 时 no-op 回退 |

### 6.2 仅借鉴、不引入源码（AGPL / GPL / 规模化备选）

| 项目 | 许可证 | 借鉴点 | 处置 |
|------|--------|--------|------|
| `hydro-realboard` | AGPL-3.0 | 实时滚榜 + 封榜(freeze) 双阶段逻辑 | 仅借鉴「展示冻结」思路，不引入源码 |
| `intro.js` | AGPL-3.0 | 引导交互范式 | 仅借鉴，C 端用 Vant、后台用 driver.js 替代 |
| `Grafana` | AGPL-3.0 | 监控看板 | 自托管看板不触发授权；本项目后端仅暴露 `/metrics`，不依赖其代码 |
| `WasteWise` | GPL-3.0 | 扫码计重实时加分交互 | 仅借鉴交互，不引入源码 |
| `Centrifugo` / `NATS` / `Redis` | Apache/BSD | 规模化消息中间件 | 本波不引入；仅作 >1 实例/万级连接备选，文档记录 |

> **红线结论**：本波**后端零新增第三方依赖**；前端后台仅新增 `echarts`+`vue-echarts`（均宽松许可证）。任何 AGPL/GPL 项目一律「逻辑借鉴、源码不依赖」。

---

## §7 共享知识（跨端约定）

### 7.1 WebSocket 协议规范
- 统一 `type` 判别字段：`leaderboard_snapshot` / `notification`；首帧（`deliverInitial`）即刻推送，避免空等。
- 心跳：沿用 `ws/hub.go` 既有 `pingPeriod`（pongWait*9/10），客户端 `wx.onSocketMessage` 收到 Ping 回 Pong。
- 重连退避：客户端指数退避 `1s→2s→4s→...→上限 30s`，不雪崩。
- 定向：`user:{id}` 房间（FE-3）；广播：`board:live` 房间（SP-1）；全局：既有运维大屏。
- 鉴权：连接 URL `?token=`；无效 token 仍允许匿名（大屏演示），但仅加入 `board:live` 不加入 `user:{id}`。

### 7.2 错误码约定（`errcode`）
- 沿用现有 2xxx 鉴权 / 3xxx 权限 / 4xxx 参数 / 5xxx 系统。
- 本波新增：`VerifyCodeExpired=4006`、`OrderAlreadyVerified=4007`、`VerifyCodeInvalid=4008`。
- 响应信封统一 `{"code":0,"message":"success","data":...}`（见 `pkg/response`）。

### 7.3 缓存与降级策略
- **大屏 lttb 降采样**：`BigScreenService` 返回 Top N（默认 10 队 / 20 人），前端 `sampling:'lttb'`；`animation:false` 防抖动；内存水位：单客户端 `send` 缓冲满（256）即丢弃慢客户端，防 OOM。
- **封榜 memoize**：`BigScreenService` 在 `frozen=true` 时缓存首帧快照，直至 `frozen=false` 才刷新，保证「公开排名冻结」。
- **三级缓存**：C 端列表/详情先读内存 Map → `wx.setStorageSync` → 网络；断网展示上次数据 + 错误态重试。
- **CO-4 计算兜底**：`getCarbonFactor` 读 `CarbonCoefficient` 失败/无行时回退硬编码表，绝不破坏 `carbon_score=weightKg×factor` 链路；旧数据 `source=BUILTIN`。
- **榜单缓存**：复用 `teamService` 既有 5min 缓存；验核后 `InvalidateLeaderboards()` 刷新（封榜期间跳过刷新以冻结排名）。

### 7.4 其他约定
- 通知「赛事开始」由后台群发（`Broadcast`）触发；投放成功在 `SubmitOrder` 成功后写通知；积分到账/核验通过在 `VerifyOrder` 写通知。
- 封榜配置走既有 `SysConfig`（`leaderboard.freeze.enabled`/`at`/`label`），后台 `BigScreenConfig.vue` 读写，复用 `/admin/configs` 机制。
- 投屏链接格式：`{后台域名}/#/big-screen?scope=team&metric=carbon`（可带一次性 `token` 参数，由后台生成）。

---

## §8 待明确事项（本阶段确实无法确定者）

1. **封榜期间新提交的精确「FROZEN 标记」**：本波采用「展示冻结」（memoized 快照 + 跳过榜单缓存失效），未对单条 `RecyclingOrder` 打 `frozen` 列。若评审要求逐单标记，需增 `frozen bool` 字段并在聚合中排除——列为 P2 细化。
2. **订阅消息资质（Q4 降级项）**：微信 `subscribeMessage` 模板 ID 需运营在开放平台申请，本波不阻塞；待模板就绪后接入 `notify` 旁路。
3. **aegis-mp-sdk Key**：OP-1 RUM 为可选；缺 Key 时 `utils/rum.js` 自动 no-op，不阻断构建与验收。
4. **M 端账号来源**：核验员（`manager`/`recycler`）账号由运营在后台创建并绑定 `RecoveryPoint.manager_user_id`；`MLogin` 已存在，账号开通流程沿用既有后台用户管理，不在本波新建。

---

*© 塑链项目团队 · R12 第一波架构设计（高见远/Gao）。集成点均经既有代码核实；许可证红线已守住（后端零新增依赖，前端仅增 echarts/vue-echarts）。*
