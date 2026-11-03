# P1-03 诊断与最小可行方案：积分—兑换价值闭环（2026-11-03）

> 本轮只做诊断与方案，**不改业务代码**。全部结论以代码事实为证据（file:line），
> 外部结论只用已核实条目（碳普惠/蚂蚁森林），不新增未经验证的功能。

## 1. 端到端链路与断点（先看这张图）

```
[获得] 回收投递 ──► 点位核销(10min 码) ──► 订单 VERIFIED ──► 积分到账(四写事务)
   ▲            └─ 每日首投×2 / 邀请 +50 / 登录 +50
   │
   ├─(断点 D2) 积分只进不出：没有任何生产代码扣减积分
   │
[消费] 商城列表 ──► 商品详情 ──► 创建兑换订单 ──► 自提核销 ──► 完成
   │               (无库存状态派生)   (不扣分/不扣库存/无自提码)  (无归属校验)
   └─(断点 D1) 商品供给：0 条种子数据、无成本/结算字段
                                   └─(断点 D4) 前端展示 self_pickup_code / stock_status，
                                                后端不返回或不存在
```

| 编号 | 断点 | 证据 |
|---|---|---|
| D1 | **无真实商品供给**：`exchange_items` 只有建表 DDL，无任何种子商品；模型无成本/结算/供货方字段，成本由谁承担在代码里**无从表达** | [seed.go](file:///d:/xinjian/project/塑链/backend/sql/migrations/seed.go#L122)（仅 CREATE TABLE，全文无该表 INSERT）；[models.go](file:///d:/xinjian/project/塑链/backend/internal/model/models.go#L242-L260)（字段只有价格/库存/类目） |
| D2 | **积分只发不收**：全仓唯一「扣分」入口 `CreatePointsTransaction` 生产零调用；且它**先改余额、再判负、失败不回滚**（函数注释还写着「不修改余额」，与 147-148 行的 `gorm.Expr` 矛盾） | [user_service.go](file:///d:/xinjian/project/塑链/backend/internal/service/user_service.go#L140-L175)（147-148 先 Update，158-161 才判负返回） |
| D3 | **兑换订单不扣积分、不带价格**：`TotalPoints` 硬编码 0，注释直言「简化：假设用户有足够积分」 | [mall_handler.go](file:///d:/xinjian/project/塑链/backend/internal/handler/mall_handler.go#L78-L88) |
| D4 | **库存从不扣减，且条件更新无法报错**：`DecrementStock` 只有测试调用、无生产调用；其 `UpdateColumn` 在 0 行匹配时仍返回 `nil`（测试注释已写明），失败是静默的；列表也不过滤售罄 | [exchange_item_repository.go](file:///d:/xinjian/project/塑链/backend/internal/repository/exchange_item_repository.go#L53-L54)（调用方仅 `exchange_item_repository_test.go:81`）；[同文件#L25-L37](file:///d:/xinjian/project/塑链/backend/internal/repository/exchange_item_repository.go#L25-L37)；[测试注释](file:///d:/xinjian/project/塑链/backend/internal/repository/exchange_item_repository_test.go#L95) |
| D5 | **自提码缺失**：`SelfPickupCode` 是 `not null` 字段，但创建订单不赋值 → 落库为 `""`，前端成功弹窗显示空 | [models.go#L274](file:///d:/xinjian/project/塑链/backend/internal/model/models.go#L274) 与 [mall_handler.go#L80-L92](file:///d:/xinjian/project/塑链/backend/internal/handler/mall_handler.go#L80-L92)（未赋值）；[Mall.vue#L78](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/Mall.vue#L78) |
| D6 | **自提核销无归属校验/无状态机**：`UpdateStatus` 只按 `id` 更新，任何登录用户可把**别人**的订单置为 COMPLETED；也无「只能 PENDING→COMPLETED」守卫 | [exchange_order_repository.go#L45-L50](file:///d:/xinjian/project/塑链/backend/internal/repository/exchange_order_repository.go#L45-L50)；[mall_handler.go#L122-L136](file:///d:/xinjian/project/塑链/backend/internal/handler/mall_handler.go#L122-L136) |
| D7 | **前端字段契约不齐**：商品读 `stock_status`（后端模型没有）→ 永远走兜底「充足」；余额校验只在 UI 做（149 行），绕过即无约束；「提现」按钮是死入口 | [Mall.vue#L33](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/Mall.vue#L33)、[#L149](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/Mall.vue#L149)、[#L12](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/Mall.vue#L12) |

## 2. 积分获取侧（现状是健康的，别动）

| 来源 | 数量 | 频次/幂等 | 反作弊 | 证据 |
|---|---|---|---|---|
| 回收核验 | `calcInfluencePoints(weight, carbonScore)`（重量 + 碳分） | 同一订单 `verify_effect` 幂等，`PointsTransaction` 与订单状态同事务 | 10 分钟核验码 + M 端点位管理员扫码（PointAttribution 血缘：VERIFIER > DISPATCH > DECLARED） | [recycling_service.go#L156-L192](file:///d:/xinjian/project/塑链/backend/internal/service/recycling_service.go#L156-L192)、[#L524-L620](file:///d:/xinjian/project/塑链/backend/internal/service/recycling_service.go#L524-L620)、[#L942](file:///d:/xinjian/project/塑链/backend/internal/service/recycling_service.go#L942) |
| 每日首投加倍 | `base × (mult-1)`（默认倍率 2，可由配置调） | 按 `streak_last_date` 当日只发一次 | 依赖核验成功事件 | [gamification_service.go#L185-L208](file:///d:/xinjian/project/塑链/backend/internal/service/gamification_service.go#L185-L208) |
| 邀请 | +50 | `MarkRewarded` 防重复 | — | [invite_service.go#L15](file:///d:/xinjian/project/塑链/backend/internal/service/invite_service.go#L15)、[#L107](file:///d:/xinjian/project/塑链/backend/internal/service/invite_service.go#L107) |
| 登录/注册 | 初始 50 | 一次性（建号时） | — | [auth_service.go#L97](file:///d:/xinjian/project/塑链/backend/internal/service/auth_service.go#L97) |

**结论**：积分获取侧有真实闭环，问题不在「怎么赚」，而在「赚了没用」——正是碳普惠
「叫好不叫座」的同型病灶（行为被记录，但没有真实可兑换的价值出口）。

## 3. 外部结论对照（只引用已核实条目）

- 碳普惠根因是**价值闭环未打通**：用户需要「行为被记录 → 被认可 → 真实生活可兑换」，
  单一商城积分、单向流动、物质激励边际递减（山东省直机关试点研究 2025-09）。
- 蚂蚁森林 78% 用户关注任务完成度而非环保理念内化；「小游戏+广告」冲淡公益感导致老用户流失。
- 推论（本方案的取舍依据）：**在兑换出口是空的情况下，加任何游戏化只会放大动机异化**。
  因此本轮最小方案不加 streak/徽章/挑战，先把「扣分—扣库存—履约」三件事做真。

## 4. 最小可行闭环（3 个改动点，按最短路径排序）

### M1：兑换下单 = 服务端计价 + 扣积分 + 扣库存（单事务、条件更新）

- 改哪里：`mall_handler.go::CreateOrder`（现 61-99 行）+ 复用 `exchange_item_repository.go::DecrementStock`。
- 改成什么：
  1. 取商品（`FindByID`）校验 `IsActive`；`total = RequiredPoints × Quantity`；
  2. 单事务内：`UPDATE users SET points_balance = points_balance - ? WHERE id=? AND points_balance >= ?`，
     受影响行数 0 → 返回 `409 insufficient_points`；
  3. 同事务 `UPDATE exchange_items SET stock_quantity = stock_quantity - ? WHERE id=? AND stock_quantity >= ?`，
     **必须用 `RowsAffected` 判定**（现有 `DecrementStock` 在 0 行时返回 nil，沿用会静默超卖），
     0 行 → 回滚 + `409 insufficient_stock`；
  4. 同事务写 `PointsTransaction{Type:"SPEND", Amount:-total, BalanceAfter, SourceType:"EXCHANGE", SourceID:order_no}`；
  5. 订单写真实 `TotalPoints` 与 `SelfPickupCode`（见 M2）。
- 明确不做的：不加「冻结/预授权」两阶段扣分（无退款通道前是过度设计）；不引入支付/钱包。
- 验收标准（可执行断言，全部写进 `mall_handler_test.go`）：
  - 余额不足 → 409，且**用户余额不变、无 SPEND 流水、库存不变**（三不变量）；
  - 库存不足 → 409，且**余额不变、无流水**；
  - 正常兑换 → 余额减 `total`、库存减 `qty`、流水 `Amount=-total` 且 `BalanceAfter` 与用户余额一致；
  - 并发两次同额兑换（余额只够一次）→ 恰好 1 成功 1 失败，最终余额非负（`-race` 下跑）；
  - 订单 `total_points` 等于商品价 × 数量（不再是 0）。
- 成本估算：后端 ~120-160 行（含事务与错误码）+ 测试 ~120 行，**1 人日**。

### M2：履约真实化——自提码 + 订单归属 + 状态机

- 改哪里：`CreateOrder` 生成 `SelfPickupCode`（复用 `generateVerificationCode` 风格，12 位）+ `PickupExpiryAt`；
  `ConfirmPickup` 改走 `UpdateStatusForUser(id, userID, from:"PENDING", to:"COMPLETED")`。
- 改成什么：
  1. `UPDATE ... WHERE id=? AND user_id=? AND status='PENDING'`，0 行 → 404/409（不泄露「订单存在但不是你的」）；
  2. 完成时写 `CompletedAt`；
  3. 创建响应返回 `self_pickup_code`（前端已在读，见 Mall.vue:78）。
- 验收标准：
  - 用户 B 核销用户 A 的订单 → 404/403，且 A 订单状态仍为 PENDING（IDOR 回归测试）；
  - 重复核销 → 409（幂等拒绝，不产生第二次状态变更）；
  - 创建订单响应含 12 位自提码，且与库内一致。
- 成本估算：~60-80 行 + 测试 ~60 行，**0.5 人日**。

### M3：供给显式化——只让「有真实供给」的商品可兑换

- 改哪里：`ExchangeItem` 增 `SupplyType`（`SELF_OP` 自营实物 / `PARTNER_PICKUP` 合作点位寄售 / `VIRTUAL` 虚拟权益），
  `ListActive` 增加 `stock_quantity > 0` 过滤，响应补 `stock_status`（`>10 sufficient / 1-10 low / 0 out_of_stock`）。
- 改成什么：**先只允许 `VIRTUAL` 与 `PARTNER_PICKUP` 上架**，`SELF_OP` 在采购/成本台账落地前禁止创建（admin 创建校验）。
  成本台账只在 ADR/方案里定义口径（`unit_cost_cents`、`cost_bearer`），**本轮不建表**。
- 验收标准：
  - 新建 `SELF_OP` 商品被 admin 接口拒绝（400 + 原因）；
  - `ListActive` 不返回 `stock_quantity=0` 的商品；
  - `stock_status` 派生值与库存一致（0/5/20 三档各一条断言）。
- 成本估算：~80-100 行 + 迁移 + 测试 ~60 行，**0.5 人日**。

**合计 ≈ 2 人日**（不含真实供货谈判）。

## 5. 砍掉什么，为什么（奥卡姆）

| 砍掉 | 理由 |
|---|---|
| 新增游戏化（streak/徽章/挑战扩展） | 兑换出口是空的，游戏化只会加速「动机异化」（§3），先补闭环 |
| 「提现」入口（Mall.vue:12） | 无资金通道、无合规主体；保留即虚假承诺，**直接删除按钮**比实现它便宜 100 倍 |
| 实物供应链/仓储/物流 | 需要真实主体与成本承担方，属商业决策，不是工程可自决；先用合作点位寄售/虚拟权益 |
| 二级类目扩展（CO-2 已建字段） | 供给为 0 时扩类目是空转，等有 5 个以上真实 SKU 再谈 |
| 两阶段扣分/退款流 | 无退货通道前属于过度设计；M1 的单事务已保证不出现负余额 |
| 兑换订单的「成本台账表」 | 口径先写进 ADR，等采购发生再建表，避免建一张永远为空的表 |

## 6. 风险与边界

- M1 的「扣分」与 M2 的「履约」必须同批上线：只扣分不履约 = 用户积分凭空蒸发，比现状更糟。
- 商品种子数据必须由主理人提供真实供给后才上架；**代码不允许用假商品充数**（与 AI「诚实 503」同一原则）。
- 库存并发正确性依赖 MySQL 行锁 + 条件更新；SQLite 单测下条件更新同样生效，但需 `-race` 验证无 Go 层竞态。
