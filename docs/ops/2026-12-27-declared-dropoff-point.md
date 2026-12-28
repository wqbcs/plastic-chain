# 投放点位由用户选定：提交契约加了 recovery_point_id

日期：2026-12-27
影响面：C 端「附近回收点」→「AI 回收」→ 下单；后端 SubmitOrder / DispatchService.Assign

## 之前是什么样

地图页 [去投放] 只把点位的 lat/lng 带进 AI 回收页，下单契约（`POST /api/v1/recycling-orders/submit`）
只收 `material_type / est_weight_kg / origin_lat / origin_lng`。后端按 origin 调
`DispatchService.Recommend` 排序（核验员可达优先 → 距离 → 余量），取第一名落单。

两个后果：

1. **用户选的点位可能不算数。** 他站在 A 点门口点 [去投放]，排序把单子给了 B 点：
   容量更足、或 B 点配了核验员。A 点核验员的队列按点位过滤，看不到这一单；
   料收走了、核销码核不动，2 小时宽限期后自动关闭，用户积分归零。
2. **派单记录可能与订单不一致。** `Assign` 按自己的排序写 `dispatch_tasks.assigned_point_id`，
   C 端拿它与入口带来的点位一比，弹出「已改派到 X」——人就在自己选的点门口。

## 现在是什么样

契约新增可选字段 `recovery_point_id`（不传则行为完全不变）。

- `SubmitOrder` 先用 `DispatchService.IsCandidate` 在服务端复核这个点：
  ACTIVE、材质受支持（`AcceptesMaterial`）、当日容量够（`CurrentStock + weight <= CapacityPerDay`）。
  这三条与派单候选集共用同一份判定，不另写一套口径。
- 复核通过：订单落在该点，`point_attribution = DECLARED`，不再被排序挪走。
- 复核不通过（停用 / 满了 / 不收这种料）：退回正常派单，落最近可收点，`attribution = DISPATCH`；
  日志留 `declared point not receivable now, fallback to dispatch`，前端用既有
  `dropoff_reassigned` 文案如实告知改派到了哪里。
- 复核过程自身出错（仓储抖动）：不阻断下单，降级为正常派单并 `log.Printf` 留痕。
- `Assign` 新增首选点位参数：传订单最终落点，派单记录与订单从此说同一件事；
  传 0 时保持原有「排序首选」语义（测试与其它调用点占位）。

C 端 `AICapture` 提交时带上 `recovery_point_id`（来自地图页 query 的 `point`），
入口副标题由「提交后按该点位就近派单」改为「提交后优先落在这个点位；它若已停收或满仓，
会自动改派最近可收的点」，四语同步。

## 边界

- 无定位也无点位（直接进 AI 识别流程）：不写点位，落 `recovery_point_id = 0`，
  M 端队列的「未归属单」通道照旧接住（见 `ListPendingReachableByPoint`）。
- 核销时仍以核销人为准（S8 口径未变）：`MANUAL_OVERRIDE` 与 `attribution` 的既有规则不动。
- `IsCandidate` 查的是未截断候选全集，因此「在 Top-3 之外但人已走到门口」的点也认。

## 怎么验的

单测（`backend/internal/service/recycling_declared_point_test.go`）：

- `HonorsChosenPointEvenWhenDispatchWouldPickAnother` — origin 摆在派单首选点旁，订单仍落用户选的点，`DECLARED`
- `WritesDispatchTaskOnTheSamePointUserChose` — 派单记录 `assigned_point_id` 与订单一致
- `FallsBackToDispatchWhenChosenPointIsFull` — 选中点满容量 → 改派，`DISPATCH`
- `FallsBackToDispatchWhenChosenPointDoesNotAcceptMaterial` — 选中点不收 PET → 改派
- `IsCandidateMatchesRecommendationSet` — ACTIVE 算、INACTIVE 不算、id=0 不算

接口实测（本机，探针用户已清理）：

| 场景 | 订单 recovery_point_id | attribution | 派单记录 assigned |
| --- | --- | --- | --- |
| 带 `recovery_point_id=2`，origin 在 #1 旁 | 2 | DECLARED | 2 |
| 不带 id，同 origin | 4 | DISPATCH | 4 |

门禁：`go test ./...`、C 端 vitest 73 文件 835 例、`npm run build`、18 条 `check_*.mjs` 全过。
C 端 390×844 实拍：入口提示两行完整、未溢出。
