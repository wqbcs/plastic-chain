# ADR-033：投放点位由用户选定 —— 提交契约新增可选 `recovery_point_id`

- 状态：已采纳（2026-12-27）
- 取代：ADR-030 §5.5「UX-2 的真实落地方式：不新增 recovery_point_id」中的结论部分
  （不取代其问题判断与坐标兜底做法）
- 影响范围：`backend/internal/handler/recycling_handler.go`、
  `backend/internal/service/{recycling_service,dispatch_service}.go`、
  `frontend-mini-program/src/pages/{MapNearby,AICapture}.vue`、四语 `ai_capture.dropoff_preset_note`

## 1. 问题

ADR-030 §5.5 的裁定是：下单契约只收 `material_type / est_weight_kg / origin_lat / origin_lng`，
点位一律由后端 `DispatchService.Recommend` 按「核验员可达优先 → 距离 → 余量」决定，
并用契约测试**禁止**前端再传 `recovery_point_id`。当时的理由成立：让前端传一个后端不认的
点位 id，等于把订单挂到一个可能不存在的资源上。

但落到真实动线上，这个裁定漏掉了一种状态：**用户已经在页面上显式选好了点位**。
地图页 [去投放] 只把坐标带进 AI 回收页，后端按坐标重新排序 —— 而排序的第一权重是
「有没有人核销」，其次才是距离。于是：

- 用户站在 A 点门口点 [去投放]，A 点暂无核验员，B 点有 → 订单被分配给 B；
- A 点核验员的队列按点位过滤（`ListPendingByPoint`），看不到这一单；
- 料被收走、核销码核不动，2 小时宽限期后订单自动关闭，积分归零。

这是「静默失败」：页面全绿，用户全程以为自己投对了地方。

同一处还留下一处自相矛盾：`Assign` 按自己的排序写 `dispatch_tasks.assigned_point_id`，
而订单 `recovery_point_id` 是另一路写进去的。C 端拿 `dispatch.assigned_point_id` 与入口
带来的点位一比，就弹「已改派到 X」——而用户人就在自己选的点门口。

## 2. 可选方案

| 方案 | 代价 | 否决理由 |
| --- | --- | --- |
| A. 维持 §5.5，前端只传坐标 | 0 改动 | 问题 1 原样存在；「用户选了点」这个事实被丢弃，改派只能靠坐标巧合 |
| B. 前端传 id，后端无条件采用 | 小 | 点位可能在用户选完之后停用/满容量/不收这种料，无条件采用就是把订单挂到收不了的地方，用户白跑 |
| C. 前端传 id，后端**按派单同一份口径复核**后再决定（采纳） | 1 个可选字段 + 1 个 `IsCandidate` 方法 | — |

## 3. 裁定

采用 **C**。契约新增**可选**字段 `recovery_point_id`：不传时行为与 §5.5 完全一致（按 origin 派单），
传时按下列顺序落点：

1. `DispatchService.IsCandidate(pointID, lat, lng, weight, material)` 复核该点此刻是否
   「真收得动」——ACTIVE、材质受支持（`RecoveryPoint.AcceptsMaterial`）、当日容量够
   （`current_stock + weight <= capacity_per_day`）。这三条与派单候选集**共用同一份判定**，
   不另写口径，避免「派单说能收、复核说不能收」。
2. 通过 → 订单落该点，`point_attribution = DECLARED`。
3. 不通过 → 退回正常 `Recommend`，落最近可收点，`attribution = DISPATCH`，并 `log` 留
   `declared point not receivable now, fallback to dispatch`；前端用既有 `dropoff_reassigned`
   文案如实告知改派去向。
4. 复核自身出错（仓储抖动）→ **不阻断下单**，降级为正常派单 + 日志；一次数据库超时
   不该让整个投放入口瘫掉。
5. `Assign` 增加首选点位参数：传订单最终落点，派单记录与订单从此说同一件事；
   传 0 保持「排序首选」语义（既有测试与其它调用点）。

`IsCandidate` 查的是**未截断**候选全集（`recommendAll`），不是 Top-N。理由：用户可能已经
走到门口，而该点在 Top-3 之外；此时「排序上不占优」不代表「不能收」。

## 4. 为什么这不是把 §5.5 的理由否掉

§5.5 真正担心的是**客户端声称优先于事实**（把订单挂到前端以为存在的点位）。本次变更没有
推翻这一点：

- 不存在的点位仍然 400（`ErrRecoveryPointNotFound`，S8 既有校验未动）；
- 声明点位是否可用，由**服务端**判定，客户端只是「表达意愿」；
- 归属仍以核销人为准（S8 口径未变），`DECLARED` 只记录「用户声明的落点」，不是所有权。

换句话说：从「前端说了算」改成「前端说意愿、服务端裁决」。

## 5. 后果

- 正面：用户选的点只要还收得动就一定生效；改派只在必要时发生且被如实说明；派单记录与
  订单不再互相矛盾（少了「已改派到 X」的假警报）。
- 负面：多一个可选字段与一个接口方法；`IsCandidate` 每次提交多一次 `ListActive` 级别的查询
  （单次投递，用户可接受；若将来批量场景出现，需要缓存候选集）。
- 保持的边界：无定位且无点位时仍落 `recovery_point_id = 0`，由 M 端队列的「未归属单」通道
  （`ListPendingReachableByPoint`）接住；2 小时宽限期与 10 分钟核销码有效期不变。

## 6. 验证

- 单测 `backend/internal/service/recycling_declared_point_test.go`：
  尊重选择（origin 摆在排序首选点旁，仍落用户点）、派单记录同点、满容量改派、
  材质不收改派、`IsCandidate` 三态（ACTIVE / INACTIVE / id=0）。
- 接口实测（本机，探针已清理）：带 `id=2` 且 origin 在 #1 旁 → 订单 2 / `DECLARED` / 派单记录 2；
  不带 id → 4 / `DISPATCH` / 派单 4。
- 契约测试改为断言 `recovery_point_id` 随单提交；四语入口副标题同步为
  「提交后优先落在这个点位；它若已停收或满仓，会自动改派最近可收的点」。
- 门禁：`go test ./...`、C 端 73 文件 835 例、`npm run build`、18 条 `check_*.mjs` 全 PASS。
