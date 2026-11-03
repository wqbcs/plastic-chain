# 缺口记录：兑换订单「取消 / 退款」链路

> 状态：**已落地（2026-11-03）**。第 0 节是本轮落地结果与产品决策；
> 第 1、2 节保留为缺口发现时的原始记录（描述的是落地前的代码事实，不再改变）。
> 记录日期：2026-11-03　触发来源：E2E 收口轮（自提码并发 + 取消退款核查）。

## 0. 落地结果（2026-11-03）

- 新增 C 端 `POST /api/v1/exchange-orders/{id}/cancel`，仅订单归属人可调
  （与 `confirm-pickup` 同一归属判据：`id + user_id + status='PENDING'` 单条条件更新）。
- 单事务四件事：状态 `PENDING → CANCELLED`（判 `RowsAffected`，0 行即回滚失败）、
  回补积分、回补库存、写 `RETURN` 流水（`Amount=+total_points`，
  `BalanceAfter` 取事务内回补后的真实余额）。
- 幂等与竞争：重复取消 / 对 `COMPLETED` 取消 → `409 order_not_pending`；
  跨账号或不存在 → `404`；取消与核销并发时两条条件更新只可能命中一条，恰好 1 成功。
- 覆盖测试：handler 四类失败分支 + 并发（`handler/mall_handler_test.go`）、
  仓储层条件更新（`repository/exchange_order_repository_test.go`）、
  E2E 取消旅程 + 取消后不可核销（`internal/e2e/e2e_l3_test.go`）、
  同单并发「取消 + 核销」（`internal/e2e/e2e_concurrency_test.go`）。

### 产品决策（v1，本轮拍定）

**只按状态判定可取消：`PENDING` 任意时刻都能取消，不引入时间窗、不引入审核流。**

理由：

1. `PENDING` 下的积分与库存只是「被占用」，不是「已消费」——状态本身就是唯一可靠的判据，
   再加一层时间窗会让同一笔钱出现「可退 / 不可退」两个口径。
2. 时间窗必然要求配套的「过期自动取消」，那会是第二套回补实现；两套实现并行是
   「同一单回补两次」最典型的温床（本文件第 4 节风险 1）。
3. 审核流会把 C 端自助取消变成人工工单，而当前没有对应的运营角色、队列与 SLA，
   引入即产生「申请无人处理」的新缺口。
4. **到期未取自提的过期回收属于另一条策略，本轮不做**：它是履约失败（可能牵涉点位、
   物流与责任归属），语义与「用户主动撤销」不同，不能复用这条取消路径草率处理。

## 1. 缺口发现时的现状（历史记录，2026-11-03 前）

**兑换订单只有两条写入路径，没有取消/退款端点：**

| 方法 | 路由 | 行为 |
|------|------|------|
| `POST` | `/api/v1/exchange-orders/create` | 单事务：条件扣积分 → 条件扣库存 → 建单（`PENDING`）→ 写 `SPEND` 流水 |
| `POST` | `/api/v1/exchange-orders/:id/confirm-pickup` | 条件更新 `id + user_id + status=PENDING` → `COMPLETED` |
| `GET` | `/api/v1/exchange-orders` | 列表 |

（路由定义见 `backend/internal/app/app.go:460-464`。）

**由此产生的状态事实：**

- 业务代码只会写入 `PENDING` 与 `COMPLETED` 两个状态；
- `CANCELLED` 只出现在 `mall_handler_test.go` 里由测试**手工造数据**，没有任何业务路径能写出该状态；
- `PointsTransaction` 的 `Type` 注释里列了 `RETURN`，`ReturnOrder` 模型也存在，但两者都与兑换退款无关：
  - `RETURN` 无任何写入路径（全仓检索只有模型注释、DDL 枚举与文档提到它）；
  - `ReturnOrder` 走的是 **回收订单退货**（`POST /return-orders` → `recycling_service.SubmitReturn`，仅把 `RecyclingOrder` 置为 `RETURNED`），不触碰兑换单；
- 因此：**用户下单后，积分与库存被永久占用，唯一出路是把东西提走（`COMPLETED`）**。自提码过期（`pickup_expiry_at` 7 天）也不会触发任何回收动作。

## 2. 为什么需要

- 产品口径已明确要求：「退款/取消时积分原路退回」「取消/退款时自动回补库存」（见 `docs/prd_final.md:251`、`docs/prd_final.md:414`）。
- 现在的失败模式是**用户侧永久损失**：选错商品、选错自提点、或 7 天内到不了点位，50~100 积分直接蒸发，库存也回不来。运营只能手工改库，而手工改库既没有流水、也无从审计。
- `docs/R9-integration-CONTRACT.md:111` 已把「是否纳入 `CANCELLED`」列为待定项并选了 (a) 不做——那是**契约侧**的诚实选择，不等于业务侧可以一直缺这个能力。

## 3. 最小设计要点（本轮已按此实现，见第 0 节）

1. **端点**：`POST /api/v1/exchange-orders/:id/cancel`，C 端归属者本人调用（与核销同权限模型）。本轮实现为**无请求体**；`reason` 留作后续扩展，不在 v1 范围。
2. **状态机**：`PENDING → CANCELLED`，只允许从 `PENDING` 出发。`COMPLETED` / 已 `CANCELLED` 一律 `409 order_not_pending`（与核销重复调用同一语义，前端无需学第二套错误码）。
3. **单事务四件事**（与下单完全对称）：
   - 条件更新 `id + user_id + status='PENDING'` → `CANCELLED`，**以 RowsAffected 判定**，0 行即回滚返回 409（这是幂等的唯一实现方式，不要先查后写）；
   - `points_balance += total_points`（用条件更新或事务内读—改—写，保证 `balance_after` 可算）；
   - `stock_quantity += quantity`；
   - 写一条 `Type=RETURN`、`SourceType=EXCHANGE`、`Amount=+total_points`、`SourceID=<order_no>` 的流水，`BalanceAfter` 取事务内回补后余额。
4. **虚拟权益**的取消同样适用（无库存可回补，只回积分），不要按 `supply_type` 分叉出第二套逻辑。
5. **可选（后续）**：过期自动取消（定时任务扫 `pickup_expiry_at < now` 且 `PENDING`），复用同一个内部函数，避免出现「过期」与「取消」两条互不相同的回补实现。

## 4. 风险（必须在实现前想清楚）

| # | 风险 | 说明 / 最小对策 |
|---|------|-----------------|
| 1 | **重复取消导致双倍回补** | 两次并发取消若都读到 `PENDING` 再各自回补，积分会被退两次。必须用「条件更新 0 行即失败」把状态迁移当作幂等闸门，禁止 `SELECT` 后再 `UPDATE`。 |
| 2 | **取消与核销竞争** | 同一单可能同时被核销与取消。两条路径都必须是条件更新（`status=PENDING`），数据库层面只允许一条成功，另一条拿 409；不能出现「已 COMPLETED 又被退款」。 |
| 3 | **库存回补越界** | 无脑 `+=` 会把库存补到超过原始上架量（例如管理员已改小库存）。建议回补时记录来源，或至少监控 `stock_quantity > 初始值` 的异常；不要用「读—算—写」跨事务实现。 |
| 4 | **流水方向与余额一致性** | `RETURN` 流水的 `BalanceAfter` 必须等于事务内真实余额；否则对账时「余额 = 流水累加」立刻不成立。 |
| 5 | **已核销订单被越权取消** | 端点必须按 `user_id` 过滤（与 `confirm-pickup` 一致），他人订单一律 `404`，不泄露订单存在性。 |
| 6 | **并发基础已验证但没有回补场景** | 新增的 `e2e_concurrency_test.go` 已证明 20 并发下单时自提码唯一、库存/余额守恒、`balance_after` 逐笔不同；取消链路落地时应照抄同一套守恒断言（成功数 × 单价/数量），否则回补侧的并发缺陷没有任何测试能抓到。 |

## 5. 验收建议（实现后补的 E2E）

下单 → 取消 → 断言：积分回补到取消前余额、库存 `+quantity`、`RETURN` 流水方向为正且 `balance_after` 一致、订单终态 `CANCELLED`；随后重复取消 → `409`；并发取消 × N → 只有一次成功、余额只回补一次。

> 上述验收已在 2026-11-03 落地（见第 0 节测试清单）。

