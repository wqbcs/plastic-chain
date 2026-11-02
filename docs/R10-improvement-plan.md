# R10 迭代 · 塑链管理后台看板数据增强 + 服务层表驱动单测 — 改进计划 (Improvement Plan)

> 产出角色：交付总监（齐活林 / Qi）统筹 · 架构师（高见远 / Gao）设计 · 工程师（寇豆码 / Kou）实现 · QA（严过关 / Yan）验证
> 关联文档：`docs/R8-admin-web-ARCHITECTURE.md`（R8 管理后台架构）、`docs/R9-integration-PRD.md`（R9 联调）、`backend/internal/service/dashboard_service.go`
> 技术栈：Go（Gin + GORM + MySQL）后端聚合服务；Vue3 + Pinia 前端（落地规范见 R8 架构）
> 核心提交：`8367c86 feat(r10): 管理后台看板数据增强 + 服务层表驱动单测`

---

## 1. 背景与动机

1. **看板数据过薄**：R9 完成前后端联调后，后端 `/admin/dashboard` 仅返回 `pending_orders` + `recent_orders` 两个字段（见 R8 架构 §0 校准表），运营无法"一屏掌握全局"。
2. **路线图诉求**：`PROJECT_IMPROVEMENT_ROADMAP.md` F4「数据看板增强」要求新增排名/排行类可视化；管理后台看板须从"待处理订单"升级为"平台级运营指标聚合"。
3. **测试基线缺口**：彼时 service 层单测覆盖不足（仅部分 repository 契约测试），不符合路线图「测试覆盖率 > 80%」的质量基线（第四回合）。

> 原则：先读真实后端契约再动手（R8 架构 §0 已校准字段），禁止凭 api_spec.md 理想态猜测。

---

## 2. 目标（OKR）

| 维度 | 目标 | 验收 |
|------|------|------|
| 后端聚合 | `DashboardService.BuildSnapshot()` 聚合 ≥ 7 项平台指标，单接口返回完整看板 | 单测覆盖 BuildSnapshot 成功/部分失败路径 |
| 前端看板 | 改为单接口聚合 `getDashboard()`，渲染 8 张统计卡 + 回收点库存排名柱状图（替换误导性饼图） | `pnpm test` 看板相关用例全绿 |
| 测试 | 补齐 service 层表驱动单测（user 6 / badge 4 / challenge 5 cases）+ 契约测试补表 | `go test ./...` 全绿、lint 通过 |

---

## 3. 范围

| 纳入（In Scope） | 排除（Out of Scope） |
|------------------|----------------------|
| 后端 `DashboardService.BuildSnapshot()` 聚合：总用户 / 总回收量 / 碳减排 / 活跃积分 / 今日订单 / 积分流通 / 回收点库存排名 | 个人/团队排行榜页面（路线图 F4 排行榜 → 后续 **R11**） |
| 新增 `CountAll`（exchange_item / exchange_order 镜像 `UserRepository`） | handler 层单测（**R12** 候选） |
| 前端看板 store 单接口聚合 + `load()` 容错（失败保持 0/空数组） | 新增独立排行榜视图（R11） |
| service 层表驱动单测 + 契约测试补表（BuildSnapshot 需 `recycling_orders`/`points_transactions`/`challenges`） | 看板实时 WebSocket（已实现于 DashboardService + ws hub，非本迭代新增） |

---

## 4. 设计决策

### 4.1 聚合下沉到 Service 层
- `GET /admin/dashboard` 的组装逻辑从 handler 下沉到 `DashboardService.BuildSnapshot()`，handler 仅做鉴权 + 调用 + 信封封装。
- 聚合指标（字段名严格对齐 `dashboard_service.go`）：

| 字段 | 来源 | 说明 |
|------|------|------|
| `total_recycled_kg` | `RecyclingOrderRepository.SumVerified()` | 已核验订单总重 |
| `total_carbon_kg` | 同上（同一次查询返回） | 对应碳减排量 |
| `active_points` | `RecoveryPointRepository.CountActive()` | 活跃回收点积分当量 |
| `today_orders` | `RecyclingOrderRepository.CountToday()` | 当日回收订单数 |
| `total_users` | `UserRepository.CountAll()` | 平台注册用户总数 |
| `points_circulated` | `PointsTransactionRepository.SumAbsAmount()` | 积分流通总量（绝对值求和） |
| `recovery_points[]` | `RecoveryPointRepository.ListActive()` → 按 `stock_kg` 降序排名 | 回收点库存排名榜 |

- **失败语义**：任一子聚合出错即整体返回 error；WebSocket hub 跳过该 tick，不广播半截帧（保证前端 ring buffer 内 schema 稳定）。

### 4.2 前端单接口聚合
- 看板 store 由「`Promise.all` 并行 6 接口再前端汇总」（R8 架构 Q4）收敛为**单接口 `getDashboard()`**，降低首屏请求数与竞态。
- 渲染：**8 张统计卡** + **回收点库存排名柱状图**（ECharts 柱状，替换此前「材料分布饼图」——后者在 R10 校验中发现口径误导，故移除）。

### 4.3 表驱动单测
- service 层用例以 table-driven 形式组织：`user_service_test` 6 cases、`badge_service_test` 4 cases、`challenge_service_test` 5 cases。
- 契约测试（contract_test）补表：BuildSnapshot 依赖 `recycling_orders` / `points_transactions` / `challenges` 三张种子表，确保聚合路径被真实数据覆盖。

### 4.4 看板容错
- 前端 `dashboardStore.load()` 增加 `catch`，接口失败时保持 `0` / 空数组，避免 NaN 传播导致整页崩溃（与 C 端 SkeletonLoader / ErrorBoundary 容错基调一致）。

---

## 5. 任务分解（实现顺序）

| # | 任务 | 文件 | 依赖 | 验证 |
|---|------|------|------|------|
| T1 | `DashboardService.BuildSnapshot()` 聚合实现 | `backend/internal/service/dashboard_service.go` | — | 单测通过 |
| T2 | 补全 `CountAll` / `SumVerified` / `CountToday` / `CountActive` / `ListActive` | `backend/internal/repository/*` | T1 | 单测通过 |
| T3 | handler 调用 BuildSnapshot 封装信封 | `backend/internal/handler/admin_handler.go` | T1 | `go build` 通过 |
| T4 | service 层表驱动单测（user/badge/challenge） | `backend/internal/service/*_test.go` | T1,T2 | `go test` 绿 |
| T5 | 契约测试补表 | `backend/internal/contract/*_test.go` | T1 | `go test` 绿 |
| T6 | 前端看板 store 单接口聚合 + 容错 | `frontend-mini-component/src/store/dashboard.js` | — | `pnpm test` 绿 |
| T7 | 看板视图：8 统计卡 + 库存排名柱状图 | `frontend-mini-component/src/views/DashboardView.vue` + `EChart.vue` | T6 | 联调通过 |
| T8 | 全量门禁 | — | 全部 | `build/vet/lint/test` 全绿 |

---

## 6. 验证标准（质量关卡）

- [x] `go build ./...` 通过
- [x] `go vet ./...` 通过
- [x] `go test ./...` 全绿（含新增 service 表驱动用例 + 契约补表）
- [x] 前端 `pnpm test` 看板相关用例全绿（R10 时点 31/31 PASS；恢复后套件扩至 84 全绿）
- [x] 前端 `pnpm build` 通过

> 注：R10 原始验证记录为前端 31/31；经后续迭代与 R11 等，前端套件已扩展。本计划属恢复重建文档，当前基线以前端 84 tests / 后端契约+单测全绿为准。

---

## 7. 风险与遗留

| 项 | 说明 | 处置 |
|----|------|------|
| 部分失败语义 | BuildSnapshot 任一子查询失败即整体失败，hub 跳 tick | 已通过 hub 层跳过保证前端不收半截帧；可后续加「降级快照」 |
| 排行类需求 | 个人/团队排行榜（F4）未在本迭代 | 移交 **R11** |
| handler 单测 | 未覆盖 | 列入 **R12** 候选 |
| 实时性 | 看板为轮询/WS 推送，非增量 diff | 后续可加 blob diff |
