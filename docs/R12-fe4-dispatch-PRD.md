# 塑链 · R12 FE-4 智能派单 / 分布式微循环调度 PRD

> 文档类型：简单 PRD（Product Requirement Document，仅产品视角，不含代码/架构）
> 负责人：许清楚（Product Manager）
> 分支：`feat/r12-fe4-dispatch`（自 master@4e85bec 切出）｜ 标签：`r12-fe4`
> 对齐来源：`R12-improvement-research.md` §第三波计划（L272）/ §1.1 FE-4（L49-55）/ §2 开源总表（L214-217）

---

## 0. 技术约束（强制对齐）

- **复用既有能力，不重造**：
  - 距离/就近计算**必须复用** `backend/internal/service/location_service.go` 的 `LocationService.HaversineKm(...)` 与 `Nearest(lat, lng, limit)`——纯 Go haversine，已在 CO-1/UX-2 落地，**严禁**在 SQL 写距离/几何函数（测试库是纯 Go SQLite，DB 专有函数不可移植）。
  - 容量判断（回收点是否可接收）在 **Go 应用层**用 `RecoveryPoint.CurrentStockKg + weight ≤ CapacityPerDayKg` 完成，不下推到 SQL。
- **复用既有模型**：`RecoveryPoint`（`Lat`/`Lng`/`CurrentStockKg`/`CapacityPerDayKg`/`Status`）、`RecyclingOrder`（`RecoveryPointID`/`WeightKg`/`Status: PENDING_VERIFY→VERIFIED`）、`CarbonCoefficient`（`TransportEmissionFactor`，默认 0.1 kg CO₂/(kg·km)）、`CarbonAccount`（口径参考）、`CertRecord`（口径参考）。
- **零新重依赖**：MVP 用启发式（O(n log n) 排序 + O(n) 过滤），**不引入** OR-Tools / 图计算库；sqlite 与 MySQL 双方言可跑。
- **碳核算不新造维度**：派单隐性碳减排复用 `CarbonCoefficient.TransportEmissionFactor` 同一口径，作为**运营/ESG 指标**独立统计，**不写入**用户个人 `CarbonAccount.TotalCarbonReductionKg`（避免与回收直接减排重复计入）。

---

## 1. 产品目标（3 个清晰、正交）

1. **降低微循环隐性碳排**：将回收订单智能匹配到「最近且容量可用」的回收点，缩短无效运输距离，用统一系数量化节省的运输碳排。
2. **提升运营调度效率**：为运营提供可视化调度看板与一键改派，把原本靠人工/经验的点位分配转为系统推荐 + 可追溯记录。
3. **闭环「回收→再生」物流**：MVP 打通用户下单→回收点指派；为后续加工坊产出（PROCESSING_SHOP）回收集运留好扩展锚点，不本批实现。

---

## 2. 用户故事（含验收标准）

### US-1 · C 端用户（MVP 必需）
作为**小程序 C 端用户**，我在提交回收订单时（携带定位）希望系统直接推荐/指派最近且能接收的回收点，以便少跑路、不白跑（容量已满的点不再被推荐）。

**验收标准**
- 推荐/指派结果来自 `LocationService.Nearest` 的 haversine 排序 + Go 端容量过滤（仅 `Status=ACTIVE` 且 `CurrentStockKg + weight ≤ CapacityPerDayKg` 的点）。
- 返回 Top-N（默认 3）候选，含距离（米）与剩余容量；首位自动写入 `RecyclingOrder.RecoveryPointID`（status=ASSIGNED）。
- 若范围内无可用点（全部满/无 ACTIVE），明确提示「附近暂无可接收点」，不静默失败。

### US-2 · 运营 / 管理员（MVP 必需）
作为**运营/管理员**，我希望在后台看到派单列表与调度看板（点位负载、待核订单分布），并能手动改派，以便纠正系统误派与应对临时闭点。

**验收标准**
- 看板按回收点聚合展示：今日指派数、当前 `CurrentStockKg/CapacityPerDayKg` 负载率、待核验订单。
- 改派操作将 `DispatchTask.Status` 置为 `MANUAL_OVERRIDE`，记录 `OperatorID` 与改派前后点位；`RecyclingOrder.RecoveryPointID` 同步更新。
- 改派不破坏既有 `PENDING_VERIFY→VERIFIED` 状态机与核验后 `AdjustStockKg` 逻辑。

### US-3 · 运营（碳收益，MVP 必需）
作为**运营**，我希望看到派单优化带来的「节省运输距离 / 隐性碳减排」汇总，以便用于 ESG 汇报与赛事评审，且口径与平台既有碳核算一致。

**验收标准**
- 每条 `DispatchTask` 记录 `SavedCarbonKg = (baseline_distance_km − assigned_distance_km) × WeightKg × TransportEmissionFactor`（系数来自 `CarbonCoefficient`，与回收直接减排同一套口径）。
- 汇总仅作运营/组织级指标；**不**进入用户个人 `CarbonAccount`。
- 可选：按组织（Organization）rollup 生成 `CertRecord`（subject=TEAM）用于 ESG/赛事申报，复用 FE-5 证书口径（不新造证书类型）。

### US-4 · 收运人（P2 可选，本批不做）
作为**可选收运人角色**，我希望看到分配给我的收运路线与批次，以便按最优顺序收运。→ 见 P2。

---

## 3. 需求池（P0 = 本批 MVP 关键路径 / P1 = 应做 / P2 = 增强）

| 编号 | 优先级 | 需求 | 工作量 | 说明 |
|------|--------|------|--------|------|
| R1 | **P0** | 新增轻量实体 `DispatchTask`：`SourceType`(RECYCLE/PRODUCTION)、`SourceOrderID`、`UserID`、`OriginLat/Lng`、`AssignedPointID`、`AssignedDistanceM`、`CandidateJSON`(排序候选)、`SavedCarbonKg`、`Status`、`OperatorID`、`Note` | M | 仅记录派单决策，不改写既有订单/回收点主表 |
| R2 | **P0** | 派单推荐服务 `DispatchService.Recommend(originLat, originLng, weightKg, materialType)`：复用 `LocationService.Nearest` + Go 端容量过滤 + 距离升序/余量降序排序，返回 Top-N | L | 启发式，O(n log n)+O(n)，sqlite 可跑 |
| R3 | **P0** | C 端下单接入：提交时自动指派首位候选并写入 `RecyclingOrder.RecoveryPointID`，落 `DispatchTask`(status=ASSIGNED) | L | 插入点对齐 `SubmitOrder`（其当前不写 RecoveryPointID） |
| R4 | **P0** | 调度看板（后台 Element Plus）：回收点负载率、今日指派数、待核验订单分布 | M | 只读聚合，复用既有接口 |
| R5 | **P0** | 运营手动改派：改 `DispatchTask`→`MANUAL_OVERRIDE` + 同步 `RecyclingOrder.RecoveryPointID` | S | 记录 OperatorID/Note |
| R6 | **P0** | 隐性碳减排量化：`SavedCarbonKg` 按 `TransportEmissionFactor` 计算，运营汇总视图（按日/组织） | M | 复用 CarbonCoefficient 口径，不计入个人碳账户 |
| R7 | P1 | C 端推荐 UI：提交前展示 Top-3 候选卡片（距离/余量/一键选），非强制自动指派 | S | 提升用户感知与可控性 |
| R8 | P1 | 改派审计列表：记录每次改派前后点位、操作人、时间，可追溯 | S | 运营合规 |
| R9 | P1 | 按组织（Organization）rollup 派单碳收益 → 可选生成 `CertRecord`(TEAM) | M | 复用 FE-5 证书口径 |
| R10 | P2 | **OR-Tools 全局 VRP 优化**：多订单→多车/多点批量路径求解（替代/增强启发式） | L | 重求解器，独立服务，默认不引入 |
| R11 | P2 | 收运人角色 + 收运路线规划（Dijkstra/路网图） | L | 需收运人实体与指派状态 |
| R12 | P2 | 实时交通 / 动态容量预测（LSTM 类填充预测） | L | 依赖 IoT/历史数据，本批无 |
| R13 | P2 | 加工坊产出（PROCESSING_SHOP / `ProductionBatch`）反向集运调度 | L | 复用本批 DispatchTask.SourceType=PRODUCTION |

---

## 4. UI / 交互设计稿

### 4.1 调度流程（MVP 实时按单派单）

```mermaid
flowchart TD
    A[C端用户提交回收订单<br/>携带定位 lat/lng + weight_kg] --> B[DispatchService.Recommend]
    B --> C[复用 LocationService.Nearest<br/>取全部 ACTIVE 回收点按 haversine 排序]
    C --> D[Go 端过滤容量可用<br/>CurrentStockKg + weight ≤ CapacityPerDayKg]
    D --> E[排序: 距离升序, 余量降序 负载均衡]
    E --> F[返回 Top-N 候选 + 自动指派首位]
    F --> G[Write DispatchTask<br/>status=ASSIGNED, saved_carbon_kg]
    G --> H[SubmitOrder 写入 RecyclingOrder.RecoveryPointID]
    H --> I[后续 VerifyOrder 按 RecoveryPointID 入库/计碳]
```

### 4.2 DispatchTask 状态机

```mermaid
stateDiagram-v2
    [*] --> RECOMMENDED: 系统生成候选(未采纳)
    RECOMMENDED --> ASSIGNED: 用户采纳 / 自动指派
    ASSIGNED --> MANUAL_OVERRIDE: 运营后台改派
    MANUAL_OVERRIDE --> MANUAL_OVERRIDE: 再次改派
    ASSIGNED --> [*]
    MANUAL_OVERRIDE --> [*]
```

### 4.3 页面结构（文字描述）

**C 端 · 提交页（R7 可选增强，R3 必做自动指派）**
```
[AI 识别材质] [重量 __kg] [我的定位 📍]
→ 系统推荐卡（Top-3）：
  [① 阳光回收点 · 320m · 余量 78% · 推荐✔]   ← 自动选中
  [② 校园驿站   · 540m · 余量 45%]
  [③ 北门点位   · 910m · 余量 12%]
[确认投递]
```

**后台 · 调度看板（R4）**
```
[调度看板] 日期 ____ | 按回收点 / 按组织
┌────────────┬─────────┬──────────┬──────────┐
│ 回收点      │ 负载率   │ 今日指派  │ 待核验    │
├────────────┼─────────┼──────────┼──────────┤
│ 阳光回收点  │ 62%     │ 18       │ 5        │
│ 校园驿站    │ 88%⚠   │ 9        │ 2        │
└────────────┴─────────┴──────────┴──────────┘
[派单列表] 单号/材质/重量/指派点/距离/状态[改派▾]
```

**后台 · 改派弹窗（R5）**
```
改派订单 #R123 → 当前：阳光回收点(320m)
  可选：校园驿站(540m,余45%) / 北门点位(910m,余12%)
  [选点] [确认改派] 备注：原点临时闭店
→ DispatchTask.MANUAL_OVERRIDE，OperatorID 记录
```

---

## 5. 开源调研与复用锚点（≥3 参考，不重复造轮子）

| 开源项目 | 调度模型 | 借鉴点（本平台落地方式） |
|----------|----------|--------------------------|
| **ECOVERSE** (itzdineshx) | 贪心最近邻 + OR-Tools VRP + LSTM 填充预测 + CO₂ 追踪；`RouteOptimizer` 以 `Bin(lat,lng,fill)` 为单位；阈值 `FILL_THRESHOLD` | 借鉴「**容量阈值 + 距离**」双因子与「**CO₂ 追踪**」叙事。本平台落地：用 `RecoveryPoint.CurrentStockKg/CapacityPerDayKg` 作容量阈值（Go 端判），`HaversineKm` 作距离，CO₂ 用 `TransportEmissionFactor` 算 saved_carbon_kg。**不引入 OR-Tools**（留 P2）。 |
| **Mojtaba-abd/smart-waste-management** | Google OR-Tools TSP（仅 critical bins）+ Vue3/Vite + Leaflet 地图；按填充%分 Normal/Warning/Critical | 借鉴「**仅对高优先级/紧急订单做优化**」与「**前端 Leaflet 地图可视化**」。本平台落地：MVP 先做全量实时启发式（轻于 TSP），后台看板可后续用 Leaflet/腾讯地图叠加点位负载；OR-Tools 全局求解列为 P2。 |
| **SmartBins** (elisazanni) | Dijkstra 路网图（OpenStreetMap/osmnx）+ 按街道聚合填充中位数 + 贪心选下一街道 + Telegram 通知 | 借鉴「**路网图最短路 + 区域聚合**」与「**变更路线即通知**」。本平台落地：MVP **不做路网图**（仅直线 haversine，合规且 sqlite 可跑）；「改派即通知」复用既有 `NotificationService`；路网 Dijkstra/收运人路径规划列为 P2（R11）。 |

**MVP 调度启发式结论（评估后）**：MVP 阶段用「**最近可用回收点 + 容量/负载均衡**」启发式（距离升序为主、剩余容量降序为辅）即可满足单城市多站点场景，复杂度 O(n log n) 排序 + O(n) 过滤，纯 Go、sqlite 可测、可移植；**OR-Tools 重求解器列为 P2（R10）**，仅在多订单批量路径优化收益显著时引入。

---

## 6. 非目标（Out-of-scope，避免膨胀）

- 不做真实路网/实时交通路由（Dijkstra/osmnx）——P2（R11）。
- 不引入 OR-Tools 或任何新优化/图计算第三方依赖——P2（R10）。
- 不做 IoT 填充预测 / 动态容量预测——P2（R12）。
- 不做收运人角色与收运路线规划——P2（R11）。
- 不把派单隐性碳减排计入用户个人 `CarbonAccount`（避免与回收直接减排重复）——仅运营/组织级指标（R6/R9）。
- 不做加工坊产出反向集运（PROCESSING_SHOP → 回收/分销）——P2（R13），仅预留 `DispatchTask.SourceType=PRODUCTION`。

---

## 7. 待确认问题（≤5）

1. **自动指派 vs 用户自选**：MVP 是提交时**强制自动指派**首位候选（R3），还是**推荐 Top-3 由用户确认**（R7 提前做）？影响 C 端交互与 `DispatchTask` 初始状态（ASSIGNED vs RECOMMENDED）。
2. **baseline 口径**：`SavedCarbonKg` 的 baseline 距离取「用户原选点 / 城市 depot 中心点 / 全市平均距离」哪一种？影响碳收益数值与 ESG 申报可比性。
3. **派单粒度确认**：本批确认为「**按单实时派单**」（提交即算），非「按区域/时段批量调度」；批量调度是否明确归入 P2？
4. **DispatchTask 与 ProductionBatch 关系**：加工坊产出（FE-2 `ProductionBatch`）反向集运是否本批仅预留字段（`SourceType=PRODUCTION`），实体关联延至 R13？
5. **组织级碳收益证书**：R9 按 Organization rollup 生成 `CertRecord`(TEAM) 是否本批做，还是仅提供汇总 API、证书留待 FE-5 证书中心统一出？

---

*© 塑链项目团队 · 简单 PRD，仅供 FE-4 评审，不含任何实现代码与架构设计。*
