# 塑链 · R12 FE-4 智能派单 / 分布式微循环调度 —— 系统架构设计 + 任务分解

> 文档类型：架构设计 + 任务分解（Architect 产出，不含实现代码）
> 分支：`feat/r12-fe4-dispatch`（自 master@4e85bec，PRD 已 commit `2f1ea3e`）
> 标签：`r12-fe4` ｜ 复用来源：PRD `docs/R12-fe4-dispatch-PRD.md`、调研 `docs/R12-improvement-research.md`
> 设计基线：所有字段名 / 函数签名 / 路由均**已 Read 真实代码确认**，非凭印象。

---

## 0. 设计裁决（6 项要点，逐条定稿）

| # | 要点 | 裁决 |
|---|------|------|
| 1 | 派单实体 | 新增轻量实体 `DispatchTask`（仅记录派单决策，**不改写** `recycling_orders` / `recovery_points` 主表；改派时**仅**同步 `RecyclingOrder.RecoveryPointID`）。状态机 `RECOMMENDED→ASSIGNED→MANUAL_OVERRIDE` 与订单状态机解耦。 |
| 2 | 推荐服务 | `DispatchService.Recommend(lat,lng,weight,material)`：复用 `LocationService.Nearest(lat,lng,0)` 取全部 ACTIVE 点（已按距离升序）→ Go 端 `CurrentStockKg+weight ≤ CapacityPerDayKg` 过滤 → 距离升序 + 余量(=Capacity−Stock)降序 二级排序 → 返回 Top-N（默认 3）。复杂度 O(n log n)+O(n)，纯 Go，sqlite/MySQL 双跑。 |
| 3 | C 端接入 | 提交时**同步**调 `Recommend`，首位候选自动写 `RecyclingOrder.RecoveryPointID` 并落 `DispatchTask(status=ASSIGNED)`（订单与派单原子，沿用现有 best-effort 风格，不引入 DB 事务）。范围内无可用点 → 返回明确业务错误 `ErrNoAvailableRecoveryPoint`（**不静默失败**、不建孤儿订单）。 |
| 4 | 隐性碳减排口径（关键） | `SavedCarbonKg = max(0,(baseline_km − assigned_km)) × WeightKg × TransportEmissionFactor`。`baseline_km` **裁决为「容量可用候选集中最大距离」**（见 §5 待明确 Q2，已给可测试默认值）。结果**仅**作运营/组织级 ESG 指标，**绝不**写入 `CarbonAccount.TotalCarbonReductionKg`。 |
| 5 | 管理后台 | 调度看板（按回收点聚合负载率/今日指派/待核验，只读聚合）+ 手动改派（`MANUAL_OVERRIDE`，记 `OperatorID`/`Note`，同步 `RecyclingOrder.RecoveryPointID`，不改写核验/计碳逻辑）。落点 `frontend-mini-component`（Vue3 + Element Plus）。 |
| 6 | 零新依赖 | MVP 启发式足矣，**不引入** OR-Tools / 图计算；所有计算在 Go 层，**禁用** DB 专有函数（距离/几何/聚合下推一律禁止，保证 sqlite 内存测试可跑）。 |

---

## 1. 实现方案

### 1.1 技术难点与框架选型

| 难点 | 选型 / 处理 |
|------|------------|
| 就近 + 容量双因子派单 | **复用既有** `LocationService`（纯 Go haversine，`Nearest` 已按距离升序返回 `RecoveryPointWithDist`）。容量判定在 Go 端，不写 SQL。 |
| 负载均衡排序 | Go `sort.SliceStable`：主键距离升序、次键剩余容量降序。无外部求解器。 |
| 隐性碳减排核算 | 复用 `CarbonCoefficient.TransportEmissionFactor`（与回收直接减排同口径家族），不新造维度。 |
| 改派不破坏既有状态机 | `DispatchTask` 与 `RecyclingOrder` 状态机解耦；改派只 `UPDATE recovery_orders.recovery_point_id` 一列 + 写 `DispatchTask` 记录，不动 `PENDING_VERIFY→VERIFIED` 与 `AdjustStockKg`。 |
| 前端管理后台 | 复用 `frontend-mini-component` 既有栈：Vue3 `<script setup>` + Element Plus + Pinia + vue-router + axios（拦截器已统一解包 `{code,message,data}`）+ ECharts（`useECharts.js`）。 |
| 可移植 / 可测 | 全部聚合在 Go 计算；仓库层仅做简单 `WHERE`/`COUNT`，无任何方言函数。 |

架构分层（沿用项目既有 handler→service→repository→model）：
- **handler**：`DispatchHandler`（新增）+ 修改 `RecyclingHandler.SubmitOrder`（透传 `origin_lat/lng`）。
- **service**：`DispatchService`（新增）+ 修改 `RecyclingService.SubmitOrder`（调用 `Recommend`）。
- **repository**：`DispatchTaskRepository`（新增）+ `RecyclingOrderRepository` 增 `UpdateRecoveryPointID`。
- **model**：`DispatchTask`（新增）。
- **前端**：`api/dispatch.js` + `DispatchBoardView.vue` + `DispatchListView.vue`（+ R8 `DispatchAuditView.vue`）。

### 1.2 为什么不引入 OR-Tools / 路网图（对齐 PRD §5/§6）
单城市多站点下「最近可用 + 负载均衡」启发式已满足 MVP；OR-Tools 全局 VRP（R10）、路网 Dijkstra（R11）、IoT 预测（R12）、加工坊反向集运（R13）均为 P2，本批仅预留 `DispatchTask.SourceType=PRODUCTION`。

---

## 2. 文件列表（相对路径）

### 后端（新增 / 修改）
```
backend/internal/model/dispatch_task.go              # 新增：DispatchTask 实体 + 常量 + 表名
backend/internal/repository/dispatch_task_repository.go   # 新增：派单仓储（CRUD + 聚合）
backend/internal/repository/recycling_repository.go  # 修改：新增 UpdateRecoveryPointID(id, pointID)
backend/internal/service/dispatch_service.go         # 新增：DispatchService（Recommend/Assign/Reassign/ComputeSavedCarbon/SumSavedCarbon）
backend/internal/service/recycling_service.go        # 修改：SubmitOrder 接入 Recommend（写 RecoveryPointID + 落 DispatchTask）
backend/internal/service/recycling_service.go        # 修改：RecyclingOrderCreateRequest 增加 OriginLat/OriginLng（在 model 中）
backend/internal/handler/dispatch_handler.go         # 新增：派单接口（看板/列表/改派/碳汇总/出证）
backend/internal/handler/recycling_handler.go        # 修改：SubmitOrder 绑定 origin_lat/lng 透传；响应附派单结果
backend/internal/app/app.go                          # 修改：接线 DispatchService + 注册路由
backend/pkg/errcode/errcode.go                       # 修改：新增 ErrNoAvailableRecoveryPoint（选空闲码，如 4012）
backend/internal/model/models.go                     # 修改：RecyclingOrderCreateRequest 增加 OriginLat/OriginLng
```

### 前端（frontend-mini-component，管理后台）
```
frontend-mini-component/src/api/dispatch.js          # 新增：派单 API 封装
frontend-mini-component/src/views/DispatchBoardView.vue   # 新增：调度看板（R4，含 ECharts 负载条）
frontend-mini-component/src/views/DispatchListView.vue   # 新增：派单列表 + 改派弹窗（R5）
frontend-mini-component/src/views/DispatchAuditView.vue  # 新增（R8 P1）：改派审计列表
frontend-mini-component/src/router/index.js          # 修改：新增 dispatch 路由
frontend-mini-component/src/layouts/AdminLayout.vue   # 修改：菜单新增「智能调度」
```

### C 端（R7，独立微信小程序工程，非本仓库）
```
<wechat-mini-program>/pages/recycle/submit.*         # C 端提交页：展示 Top-3 候选卡（R7，仅 UI，调后端 /recycling-orders/submit 或 /recommend）
```
> 说明：`frontend-mini-component` 是**管理后台**（Vue3）；C 端微信小程序为独立工程，本架构仅定义其调用的 API 契约（§4），UI 落点不在本仓库。

### 文档 / 图
```
docs/R12-fe4-dispatch-ARCHITECTURE.md                # 本文
docs/R12-fe4-dispatch-class-diagram.mermaid          # 类图
docs/R12-fe4-dispatch-sequence-diagram.mermaid       # 时序图
```

---

## 3. 数据结构与接口（Mermaid classDiagram）

```mermaid
classDiagram
    %% ===== 既有复用（只读引用，不修改） =====
    class LocationService {
        <<interface>>
        +HaversineKm(aLat,aLng,bLat,bLng float64) float64
        +Nearest(lat,lng float64, limit int) []RecoveryPointWithDist
    }
    class RecoveryPointWithDist {
        +RecoveryPoint
        +DistanceM float64
    }
    class RecoveryPoint {
        +ID uint64
        +Name string
        +Lat float64
        +Lng float64
        +Status string
        +CurrentStockKg float64
        +CapacityPerDayKg float64
        %% 注：无 remainingKg() 方法；T2 内联 remaining = CapacityPerDayKg - CurrentStockKg
    }
    class CarbonCoefficient {
        +MaterialType string
        +TransportEmissionFactor float64
    }
    class RecyclingOrder {
        +ID uint64
        +UserId uint64
        +RecoveryPointID uint64
        +MaterialType string
        +WeightKg float64
        +Status string
    }
    class CertRecord {
        +CertNo string
        +SubjectType string
        +SubjectID uint64
        +CarbonKg float64
        +PayloadHash string
        +VerifyUrl string
    }
    class CertService {
        <<interface>>
        +Issue(...) *CertRecord
    }

    %% ===== 新增：派单实体 + 服务 + 仓储 =====
    class DispatchTask {
        +ID uint64
        +SourceType string
        +SourceOrderID uint64
        +UserID uint64
        +OriginLat float64
        +OriginLng float64
        +AssignedPointID uint64
        +AssignedDistanceM float64
        +CandidateJSON string
        +SavedCarbonKg float64
        +Status string
        +OperatorID uint64
        +Note string
        +CreatedAt time.Time
        +UpdatedAt time.Time
    }
    class DispatchService {
        +Recommend(lat,lng,weightKg,material string) ([]Candidate, error)
        +AssignOnSubmit(orderID,userID,lat,lng,weightKg,material string) (*DispatchTask, error)
        +Reassign(taskID,newPointID,operatorID uint64, note string) (*DispatchTask, error)
        +ComputeSavedCarbon(candidates []Candidate, chosenIdx int, weightKg, factor float64) float64
        +Board(date string) ([]PointLoad, error)
        +ListTasks(opts) ([]DispatchTask, int64, error)
        +SumSavedCarbon(from,to string) (float64, error)
    }
    class DispatchTaskRepository {
        +Create(*DispatchTask) error
        +FindByID(id uint64) (*DispatchTask, error)
        +List(opts) ([]DispatchTask, int64, error)
        +UpdateColumns(id uint64, cols map) error
        +CountAssignedTodayByPoint(pointID uint64) (int64, error)
        +SumSavedCarbon(from,to string) (float64, error)
    }
    class DispatchHandler {
        +SubmitHook(c *gin.Context)
        +Board(c *gin.Context)
        +ListTasks(c *gin.Context)
        +Reassign(c *gin.Context)
        +CarbonSummary(c *gin.Context)
        +IssueTeamCert(c *gin.Context)
    }
    class Candidate {
        +PointID uint64
        +DistanceM float64
        +RemainingKg float64
        +Name string
    }
    class PointLoad {
        +PointID uint64
        +Name string
        +LoadPct float64
        +TodayAssigned int64
        +PendingVerify int64
    }

    %% ===== 关系 =====
    RecoveryPointWithDist --|> RecoveryPoint : embeds
    LocationService ..> RecoveryPointWithDist : returns
    DispatchService --> LocationService : uses
    DispatchService --> DispatchTaskRepository : uses
    DispatchService --> CarbonCoefficient : reads factor
    DispatchService ..> DispatchTask : creates/updates
    DispatchService ..> Candidate : returns
    DispatchService ..> PointLoad : returns
    DispatchTaskRepository --> DispatchTask : persists
    DispatchHandler --> DispatchService : calls
    RecyclingService --> DispatchService : SubmitOrder calls Recommend
    RecyclingOrder <.. DispatchTask : SourceOrderID (RECYCLE)
    CertService ..> CertRecord : issues (R9 TEAM)
    DispatchService ..> CertService : IssueTeamCert (R9)
```

> 注：`RecyclingService` 为既有接口，仅 `SubmitOrder` 行为被增强（调用 `DispatchService`），接口签名不变（仍是 `SubmitOrder(userID, req)`），handler 透传新增的 `OriginLat/OriginLng`。

---

## 4. 程序调用流程（Mermaid sequenceDiagram）

### 4.1 C 端提交 → 同步自动派单（R3 + R1 + R6）

```mermaid
sequenceDiagram
    actor U as C端用户
    participant RH as RecyclingHandler
    participant RS as RecyclingService
    participant DS as DispatchService
    participant LS as LocationService
    participant RP as RecoveryPointRepo
    participant DTR as DispatchTaskRepo
    participant CC as CarbonCoefficient

    U->>RH: POST /recycling-orders/submit {material_type, est_weight_kg, origin_lat, origin_lng}
    RH->>RS: SubmitOrder(userID, req{...,OriginLat,OriginLng})
    RS->>DS: Recommend(OriginLat, OriginLng, WeightKg, MaterialType)
    DS->>LS: Nearest(lat,lng,0)  %% 全部 ACTIVE，按距离升序
    LS->>RP: ListActive()
    RP-->>LS: []RecoveryPoint
    LS-->>DS: []RecoveryPointWithDist (DistanceM)
    DS->>DS: 过滤 CurrentStockKg+weight ≤ CapacityPerDayKg
    DS->>DS: 排序 距离↑ / 余量↓
    DS-->>RS: top-N candidates (含距离/余量)
    alt 无可用点
        DS-->>RS: ErrNoAvailableRecoveryPoint
        RS-->>RH: error 4012
        RH-->>U: 「附近暂无可接收点」
    else 有候选
        RS->>RS: order.RecoveryPointID = candidates[0].PointID
        RS->>RP: Create(order)  %% 订单落库（含指派点）
        RS->>CC: GetCoefficientByMaterial(material).TransportEmissionFactor (默认0.1)
        CC-->>RS: factor
        RS->>DS: AssignOnSubmit(order.ID, userID, lat,lng,weight,material)
        DS->>DS: ComputeSavedCarbon(candidates, 0, weight, factor)
        DS->>DTR: Create(DispatchTask{status=ASSIGNED, AssignedPointID, AssignedDistanceM, CandidateJSON, SavedCarbonKg})
        DTR-->>DS: ok
        DS-->>RS: *DispatchTask
        RS-->>RH: order + 派单结果(assigned_point_id, distance_m, candidates, saved_carbon_kg)
        RH-->>U: 201 {order_id, recovery_point_id, saved_carbon_kg, candidates}
    end
```

### 4.2 运营手动改派（R5，状态机解耦）

```mermaid
sequenceDiagram
    actor A as 运营/管理员
    participant DH as DispatchHandler
    participant DS as DispatchService
    participant DTR as DispatchTaskRepo
    participant RR as RecyclingOrderRepo
    participant CC as CarbonCoefficient

    A->>DH: POST /admin/dispatch/tasks/:id/reassign {new_point_id, note}
    DH->>DS: Reassign(taskID, newPointID, operatorID, note)
    DS->>CC: GetCoefficientByMaterial(...) factor
    DS->>DTR: UpdateColumns(taskID, {status:MANUAL_OVERRIDE, assigned_point_id:new, operator_id, note, saved_carbon_kg:recomputed, assigned_distance_m:recomputed})
    DS->>RR: UpdateRecoveryPointID(orderID, newPointID)  %% 仅改一列，不动状态机/计碳
    DS-->>DH: *DispatchTask
    DH-->>A: 200 {task, new_point_id}
```

### 4.3 调度看板聚合（R4，只读）

```mermaid
sequenceDiagram
    actor A as 运营/管理员
    participant DH as DispatchHandler
    participant DS as DispatchService
    participant RP as RecoveryPointRepo
    participant DTR as DispatchTaskRepo
    participant RR as RecyclingOrderRepo

    A->>DH: GET /admin/dispatch/board?date=YYYY-MM-DD
    DH->>DS: Board(date)
    DS->>RP: ListActive()
    RP-->>DS: []RecoveryPoint
    loop 每个 ACTIVE 回收点
        DS->>DTR: CountAssignedTodayByPoint(pointID, date)
        DS->>RR: ListPendingByPoint(pointID) 计数
        DS->>DS: loadPct = CurrentStockKg/CapacityPerDayKg
    end
    DS-->>DH: []PointLoad{pointID,name,loadPct,todayAssigned,pendingVerify}
    DH-->>A: 200 {boards:[]}
```

---

## 5. Anything UNCLEAR（待 team-lead 裁决）

> 以下为无法由 Architect 单方面定夺的产品/数据决策，列出交 team-lead 裁决；每项均已给**推荐默认**以便 Engineer 直接开工。

1. **无可用点时的行为（PRD §7 Q1 关联）**
   - 推荐：MVP 强制**自动指派首位**，若范围内无可用点 → 返回 `ErrNoAvailableRecoveryPoint`（新码，建议 4012），**不建订单**（原子拒绝），C 端展示「附近暂无可接收点」。
   - 备选：仍建订单（`RecoveryPointID=0`）并提示用户稍后手动选点。
   - *裁决点*：采用「原子拒绝」还是「建单待选」？

2. **baseline_distance_km 口径（PRD §7 Q2，R6 关键）**
   - 推荐（已写进 §0.4 公式）：`baseline_km = max(distance_m 于「容量可用候选集」) / 1000`。理由：完全由同一次 `Recommend` 输出派生，无需额外配置，且 `saved = (最远候选 − 最近指派) × 重量 × 因子 ≥ 0`，可测试。
   - 备选：平台/城市 depot 中心距离（需新增配置中心回收点）；或用户原选点距离。
   - *裁决点*：确认采用「候选集最远点」口径（推荐）。

3. **R7 C 端推荐 UI 是否本批 & 落点（PRD §7 Q1 关联）**
   - `frontend-mini-component` 是**管理后台**，C 端微信小程序为独立工程。R7（提交前 Top-3 候选卡）属 C 端 UI，本批是否实现？若实现，落点在独立小程序工程，本架构仅提供 API 契约（`/recycling-orders/submit` 响应已含 `candidates`，或新增 `POST /recycling-orders/recommend` 预览端点）。
   - *裁决点*：R7 本批做（C 端工程）还是仅留后端能力、UI 延后？

4. **R9 组织级证书的组织映射缺失（PRD §7 Q4/Q5）**
   - `RecoveryPoint` **没有 `OrgID` 字段**，无法直接按 Organization rollup 派单碳收益。
   - 推荐：本批 R9 先产出**「按日全平台汇总」**的 `CertRecord(SubjectType=TEAM, SubjectID=0/平台)`，组织维度（按学校/企业）待给 `RecoveryPoint` 加 `OrgID` 迁移后补（列为 R9 的依赖，或本批仅预留接口）。
   - *裁决点*：R9 本批做「全平台汇总证书」即可，还是需先补 `RecoveryPoint.OrgID` 迁移以支持按组织 rollup？

5. **R10–R13（P2）仅设计占位**
   - 本批**不实现** OR-Tools VRP（R10）、收运人/路网（R11）、IoT 预测（R12）、加工坊反向集运（R13）。`DispatchTask.SourceType=PRODUCTION` 字段已就位，供 R13 复用 `ProductionBatch.ID` 作为 `SourceOrderID`。
   - *裁决点*：确认 P2 不在本分支实现（仅文档占位）。

6. **SubmitOrder 派单同步/异步（PRD §7 Q3 关联）**
   - 推荐：**同步**（订单与 `DispatchTask` 同一请求内创建，沿用现有 best-effort 风格，不引 DB 事务；`DispatchTask` 写失败仅记日志，订单已带 `RecoveryPointID`）。
   - *裁决点*：确认同步方案（异步 + 补偿列为后续优化）。

---

## 6. 依赖包清单（Required Packages）

**后端：零新增依赖。**
```
# 全部为既有依赖，本批不引入任何新模块
github.com/gin-gonic/gin        # 既有 Web 框架
gorm.io/gorm                   # 既有 ORM（sqlite / MySQL 双方言）
github.com/plastic-chain/backend/internal/service   # 复用 LocationService / CarbonRepository
github.com/plastic-chain/backend/pkg/errcode        # 新增一个错误码常量
```

**前端（frontend-mini-component）：零新增依赖。**
```
vue@^3                      # 既有
element-plus@^2             # 既有组件库（表格/弹窗/标签）
pinia                       # 既有状态
vue-router@^4               # 既有路由
axios                       # 既有 HTTP（拦截器已解包信封）
echarts                     # 既有（useECharts.js 封装，调度看板负载条复用）
```

---

## 7. 任务列表（按依赖排序）

> 说明：本角色通用模板有「≤5 任务」软上限，但 team-lead 明确要求按 R1–R13 分解（P0=R1-R6 / P1=R7-R9 / P2=R10-R13）。**本批遵循 team-lead 显式指令**，将 13 项需求按层/优先级归并为 **T1–T7**，不拆成 13 个细碎任务、不单文件成任务。

| Task | 名称 | 源文件（新增/修改） | 依赖 | 优先级 | 覆盖需求 |
|------|------|---------------------|------|--------|----------|
| **T1** | 数据层：DispatchTask 实体 + 仓储 | 新增 `model/dispatch_task.go`、`repository/dispatch_task_repository.go`；修改 `model/models.go`（RecyclingOrderCreateRequest 增 OriginLat/OriginLng） | — | P0 | R1 |
| **T2** | 派单服务：Recommend / Assign / Reassign / SavedCarbon / 聚合 | 新增 `service/dispatch_service.go`；修改 `service/recycling_service.go`（SubmitOrder 接入 Recommend）；修改 `pkg/errcode`（ErrNoAvailableRecoveryPoint）；修改 `app.go`（接线 DispatchService） | T1 | P0 | R1,R2,R3,R6(计算口径) |
| **T3** | 接口与路由：提交接入 / 改派 / 看板 / 碳汇总 | 新增 `handler/dispatch_handler.go`；修改 `handler/recycling_handler.go`（SubmitOrder 透传 origin + 响应附派单）；修改 `repository/recycling_repository.go`（UpdateRecoveryPointID）；修改 `app.go`（注册路由） | T2 | P0 | R3,R4,R5,R6 |
| **T4** | 前端管理后台：调度看板 + 派单列表 + 改派弹窗 | 新增 `api/dispatch.js`、`views/DispatchBoardView.vue`、`views/DispatchListView.vue`；修改 `router/index.js`、`layouts/AdminLayout.vue` | T3 | P0 | R4,R5 |
| **T5** | C 端推荐 UI（R7）+ 改派审计（R8） | C 端工程 `pages/recycle/submit.*`（Top-3 候选卡）；新增 `views/DispatchAuditView.vue` + `api/dispatch.js` 审计接口；修改 `router`/`AdminLayout` | T3,T4 | P1 | R7,R8 |
| **T6** | 组织级碳收益汇总 + TEAM 证书（R6 汇总 API, R9） | 修改 `service/dispatch_service.go`（SumSavedCarbon/按组织）、`handler/dispatch_handler.go`（CarbonSummary / IssueTeamCert 复用 certSvc.Issue） | T2 | P1 | R6(汇总),R9 |
| **T7** | P2 设计占位（R10–R13） | 仅文档 / 接口预留（`SourceType=PRODUCTION` 已就位），不实现 | — | P2 | R10,R11,R12,R13 |

> 优先级映射：P0 = T1–T4（MVP 关键路径）；P1 = T5,T6；P2 = T7（设计占位）。
> 依赖链：T1 → T2 → T3 → {T4, T5, T6}；T7 独立。

---

## 8. 共享知识（Shared Knowledge，供 Engineer）

- **统一响应信封**：`{code, message, data}`，`code===0` 成功。后端 `pkg/response`：`Success`(200)/`Created`(201)/`Paginated`(分页 `data={items,pagination}`)/`BadRequest`(400)/`Error`(自定义码)。前端 `api/index.js` 拦截器已 `unwrap` 为 `data`，API 封装函数直接返回 `data`，无需再解包。
- **鉴权**：C 端 `POST /recycling-orders/submit` 走 `AuthRequired()`（JWT Bearer）；后台 `/admin/dispatch/*` 走 `AdminAuth()`。无新增鉴权机制。
- **距离/容量全部在 Go 计算**，仓储层只做简单 `WHERE`/`COUNT`，**严禁** SQL 距离/几何/聚合函数（保证 sqlite 测试可跑）。
- **`RecoveryPointWithDist`** 已内嵌 `RecoveryPoint`，可直接读 `ID`/`CurrentStockKg`/`CapacityPerDayKg`/`DistanceM`，无需二次查询。
- **碳因子取数**：`carbonRepo.GetCoefficientByMaterial(materialType)` 取 active 行；`TransportEmissionFactor` 缺失/≤0 时 fallback `0.1`（与 `recycling_service.getCarbonFactor` 同风格）。
- **隐性碳减排绝不写个人账户**：`SavedCarbonKg` 只进 `DispatchTask.SavedCarbonKg` 与运营汇总，**禁止**调用 `carbonRepo.CreditReduction`。
- **改派铁律**：只 `UPDATE recycling_orders SET recovery_point_id=?` 一列 + 写 `DispatchTask`；不动 `status`、不动 `AdjustStockKg`、不触发计碳/积分。
- **状态常量**：`DispatchTask` 状态 `RECOMMENDED`/`ASSIGNED`/`MANUAL_OVERRIDE`；`SourceType` `RECYCLE`/`PRODUCTION`。
- **候选快照**：`CandidateJSON` 存 Top-N 候选（point_id/name/distance_m/remaining_kg）的 JSON，供审计与 baseline 复算。

---

## 9. 任务依赖图（Mermaid graph）

```mermaid
graph TD
    T1[T1 数据层: DispatchTask+Repo] --> T2[T2 派单服务: Recommend/Assign/Reassign]
    T2 --> T3[T3 接口与路由]
    T3 --> T4[T4 前端看板+列表+改派]
    T3 --> T5[T5 C端推荐UI+R8审计]
    T2 --> T6[T6 碳汇总+TEAM证书]
    T7[T7 P2设计占位] -.独立.-> T7
    classDef p0 fill:#e6ffed,stroke:#2da44e;
    classDef p1 fill:#fff8e6,stroke:#d4a017;
    classDef p2 fill:#f0f0f0,stroke:#999;
    class T1,T2,T3,T4 p0;
    class T5,T6 p1;
    class T7 p2;
```

---

*© 塑链项目团队 · FE-4 架构设计（Architect 产出），分支 `feat/r12-fe4-dispatch`，不自行 commit。*
