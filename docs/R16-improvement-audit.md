# R16 · 塑链改进审查清单（Code Review Audit）

> **角色**：Code Reviewer（对抗性审查视角）　**日期**：2026-08-11
> **方法论**：第一性原理 · 奥卡姆剃刀 · 鬼才产品经理 · 不重复造轮子
> **调研来源**：R-Cycle（GS1 数字产品护照）、RecycleGO 开源溯源、无废城市/双碳政策痛点、再生资源"五流合一"(GB/T 45076-2024)、区块链溯源实践

---

## 0. 总体印象（Summary）

塑链是我审过的**最讲纪律**的项目之一。S1–S11 这条对抗性审查 lineage 是它的核心资产：
跨页对账（S7）、归属真源化（S8）、计数器原子化（S9）、证书防篡改（S10）、组织认证同锁（S11）——
每一环都是"先审出真缺陷，再修掉根因"，且都带变异测试证明测试不是假绿。

**本审计的两条主线**：
1. **向外看**：联网调研显示，行业与政策的焦点已经从"有没有溯源"转向"溯源能不能跨主体、跨标准、对齐国标"。这给项目指了三条高价值延伸方向（数字产品护照 / 五流合一 / 国标符合性）。
2. **向内看**：在 VerifyOrder 与 SubmitOrder 这条"核销→派生账"链路上，我找到了 **两个 🔴 级正确性缺陷**，它们和 S9 是**同一类**——读-改-写丢失更新与 fire-and-forget 静默丢失——只是换了两张表。这正是 S 系列精神最该继续打的地方。

**最该先做的**：不是加花哨功能，而是把 S9 没覆盖到的两张表（用户累计重量、碳账户徽章等级）和 VerifyOrder 的派生写也焊死。见 §5。

---

## 1. 调研合成（Research Synthesis）

### 1.1 行业：数字产品护照（DPP）已成塑料循环的主战场
- **R-Cycle**（26 家龙头企业联合，基于 **GS1 标准**）：给每批再生塑料发"数字产品护照"，记录
  来源、聚合物类型、纯度等级、熔体循环次数，下游可凭此指定原料品质。2022  Sustainability Award。
  → 启示：塑链已有 `CertRecord` 哈希链印章（S10/S11），**天然适合承载"批次数字护照"**，
  无需引入区块链——这正是奥卡姆剃刀的胜利（见 S10 纪要：万级以下全量哈希链足够）。
- **RecycleGO**：开源区块链全生命周期追踪。→ 仅作设计参考；本项目用服务端密钥 HMAC + 哈希链
  已实现"不可篡改+可验算"双性质，不重复造轮子。

### 1.2 政策：无废城市 / 双碳 的真实痛点（赛事贴合的弹药）
- **回收数据不透明、难以监管决策**（idmakers.cn 四川案例）：城乡网点分布不均、分拣专业化低、
  数据不透明。→ 塑链的覆盖矩阵（S2）+ 跨页对账（S7）正好是答案，应**显式对齐"无废城市 KPI"**。
- **"五流合一"再生资源交易平台**（boolv.com，GB/T 45076-2024）：2025-06-01 实施的 7 项再生资源
  国标覆盖**信息存证、回收溯源、交易平台建设**。→ 塑链溯源目前只覆盖"信息流+物流"，
  **合同流/资金流/票据流**是空白，对齐国标即对齐评审口径。
- **交易不透明、质量标准缺失**（sina 城市矿山、tsight.io）：区块链溯源被反复点名解决"信任难题"。
  → 塑链的印章链（S10）已提供技术底座，缺的是"把哪几流装进去"的产品定义。

### 1.3 竞赛：评委最看重的（与 S1–S6 一致）
创新维度看重"技术独创+标准符合"；社会价值(红旅)看重"生态文明+区域下沉"。
**GB/T 国标符合性**与**无废城市区域覆盖**是当前最容易补、最易被评委认出的两块。

---

## 2. 功能增添（Feature Additions）

| # | 功能 | 优先级 | 开源/标准参考 | 为什么不重复造轮子 |
|---|------|--------|--------------|-------------------|
| F-A | **批次数字产品护照（DPP）** | 🔴 P0 | R-Cycle（GS1 标准） | 复用 `pkg/certseal` 哈希链+印章，给每批再生颗粒发可扫码护照（来源/材质/纯度/熔次），不引入区块链 |
| F-B | **五流合一存证** | 🟡 P1 | GB/T 45076-2024 "信息存证" | 在现有 `CertRecord`/审计链上扩展合同/资金/票据流字段，对齐国标而非另起系统 |
| F-C | **社交裂变海报** | 🟡 P1 | html2canvas（小程序 canvas） | 复用 roadmap F2，生成个人循环足迹海报 |
| F-D | **团队/战队碳减排 PK** | 🟡 P1 | ECharts × 排行榜 | 复用已有 leaderboard 基础设施（S-EXPORT 可导） |
| F-E | **生产者 ESG / 工厂参观资料** | 💭 P2 | — | 复用 S11 组织认证，挂视频/ESG 文档增强信任 |

---

## 3. 内容改进（Content Improvements）

| # | 改进点 | 优先级 | 依据 |
|---|--------|--------|------|
| C-A | **回收点地图可视化** | 🟡 P1 | 微信地图 API（小程序原生，不引 Leaflet） |
| C-B | **减碳等效科普**（"相当于种 N 棵树 / 少开 N 公里"） | 🟡 P1 | 复用 `CarbonEquivalence` 配置表，对标 tsight.io 公众沟通 |
| C-C | **方法学透明页面强化** | 🟡 P1 | 已有 `/carbon/methodology`，补"取样不确定性"披露（CO-5 精神） |
| C-D | **生产者认证工厂参观视频/ESG 资料** | 💭 P2 | 见 F-E |

---

## 4. 细节优化 / 用户体验（UX）

| # | 优化项 | 优先级 | 复用 |
|---|--------|--------|------|
| U-A | Skeleton Loading / Empty State / Error-Retry | 🟡 P1 | 复用 UX-6 已建的 `ErrorBoundary`/`RetryButton` |
| U-B | 新手引导（AI 拍照→投递→兑换 3 步） | 🟡 P1 | — |
| U-C | 微交互动画 | 💭 P2 | Vant 内置 + UX-7 减弱动效闸门 |

> 注：UX-6（无障碍）/ UX-7（适老化）已交付且 359 测例全绿，细节优化应**站在其上**而非另起炉灶。

---

## 5. 🔴 后端正确性审查发现（Code Review Blockers）

> 这是本审计最值钱的部分。以下问题与 S9 是**同一家族**，只是 S9 没铺到这两张表和这条路径。

### B1 🔴 P0-B：VerifyOrder 派生写 fire-and-forget → 静默永久丢失，且无重试安全
`recycling_service.go:424/436/455` 三处：
```go
if err := s.pointsRepo.AddEarn(...); err != nil {
    log.Printf(...)        // 仅记日志，continue
}
// AdjustStockKg / CreditReduction 同理
```
- **为什么是 🔴**：三处派生写各自原子（S9 的 `gorm.Expr`），但**任一处瞬时失败=该订单的积分/库存/碳账永久少记**，只有一行日志。而 `total_carbon_reduction_kg` 正是答辩头条数字——S 系列最恨的就是"算得出来但对不上"。
- **为什么不能简单包大事务**：S9 红线已定——VERIFIED 代表**物理签收已发生**，因积分失败回滚 VERIFIED 等于否认事实。所以正确模型是 **VERIFIED 无条件落库 + 派生写幂等可重放**，而非 all-or-nothing。
- **修复方向**：per-order 效果账本 `verify_effects(order_id, effect, status, attempts, last_error)`，
  包裹每个派生写为**幂等+可重放**；提供 admin replay 修复失败项。VERIFIED 翻转保持独立无条件。
  （本 turn 即实施，见 S12。）

### B2 🔴 updateUserStats 读-改-写丢失更新 + 吞错误
`recycling_service.go:533-552`：
```go
totalKg := user.TotalRecycledKg + weightKg          // 读-改-写，无事务
s.userRepo.Update(userID, {"total_recycled_kg": totalKg})
account.CyclesCompleted + 1
s.carbonRepo.UpdateProgress(userID, totalKg, cycles) // 又把 racy 的 totalKg 写进碳账户
```
- **为什么是 🔴**：这**正是 S9 已消灭的 lost update 模式**，且污染 `carbon_accounts.total_recycled_kg`——
  该列**直接驱动徽章等级（BRONZE/SILVER/GOLD/DIAMOND）**。两个并发提交同一用户 → 一人重量凭空消失 → 徽章等级可能永远低一档。
- **更糟**：函数**无返回值，吞掉所有 error**（`return` on err），失败完全不可见。
- **修复方向**：`total_recycled_kg` 改 `gorm.Expr("total_recycled_kg + ?", weightKg)` 原子累加；
  函数返回 error；徽章等级在事务内读当前累计值重算。（本 turn 实施。）

### B3 🟡 AddEarn 余额读在事务外 → 缓存列漂移
`points_repository.go:109` `balanceAfter := user.PointsBalance + amount` 在 `r.db.Transaction` **之外**读取。
- 并发两笔 AddEarn 同用户：都读到旧余额→后者覆盖前者→`users.points_balance` 缓存列丢失更新。
  （`UserPoints()` 从流水重算是对的，但任何直接读该列的逻辑会拿到旧值。）
- 修复方向：余额在事务内读取，或直接以流水为唯一真源、删除缓存列。

### B4 💭 SubmitOrder 在"提交"而非"核销"时更新用户累计重量
`recycling_service.go:213` `updateUserStats` 在提交即调用，但碳账在**核销**才入账（S9）。
→ 已提交未核销/被拒的订单重量会先算进 `total_recycled_kg`，与碳账户口径不一致。
建议：用户累计重量也改为在 VERIFIED 时计入（与碳账同源），或显式标记为"提交口径"。
**S13 已修复**：将 `updateUserStats` 从 `SubmitOrder` 移到 `VerifyOrder`，与碳账同步计入。

---

## 6. 赛事贴合（Competition Alignment）

| # | 对齐项 | 优先级 | 落地形态 |
|---|--------|--------|---------|
| S-A | **GB/T 45076-2024 标准符合性映射** | 🔴 P0 | 证据包新增"标准符合性"页，逐条映射 7 项国标（信息存证/溯源/交易平台） |
| S-B | **无废城市 KPI 契合矩阵** | 🟡 P1 | 复用 S2 覆盖矩阵，加一列"无废城市指标映射" |
| S-C | **五流合一存证导出** | 🟡 P1 | 见 F-B，导出合规模板 |

---

## 7. 本 Turn 行动（Next Actions）

按"最顶配、不图省事"原则，本 turn 立即实施 **B1 (P0-B) + B2**，因为它们：
- 是 S9 精神的延续（把原子化/可重放焊到 S9 没覆盖的表与路径）；
- 直接守护答辩头条数字（碳总量、徽章等级）不被静默污染；
- 都带对抗性测试 + 变异测试，延续项目质量方法论。

实施后将：写入 R16 实现纪要、roadmap 加 S12 行、wb-index 侧信道提交打 tag
`s12-verify-effects-idempotent`、追加记忆、清理临时文件，然后回到循环取下一候选
（B3 修复 / F-A 数字产品护照 / S-A 国标符合性）。

---

## 8. S12 实现纪要（2026-08-11）

### 8.1 B1 (P0-B): VerifyEffect 幂等账本

**新增文件**:
- `backend/internal/model/verify_effect.go` — VerifyEffect 模型 + 常量
- `backend/internal/repository/verify_effect_repository.go` — 仓储层（CreateOrIgnoreUpsert / MarkSuccess / MarkFailed / ListPending）

**修改文件**:
- `backend/internal/service/recycling_service.go`:
  - 新增 `verifyEffectRepo` 字段
  - `NewRecyclingService` 增加最后一个参数 `verifyEffectRepo`
  - `VerifyOrder` 中三点派生写（AddEarn / AdjustStockKg / CreditReduction）前后各增加 verify effect 记录
  - 幂等保证：同一 (order_id, effect_type) 的 SUCCESS 状态不会被覆盖
- `backend/internal/app/app.go`:
  - 新增 `verifyEffectRepo := repository.NewVerifyEffectRepository(db)`
  - 传入 `NewRecyclingService` 最后参数
- `backend/cmd/server/main.go`:
  - AutoMigrate 增加 `&model.VerifyEffect{}`
- 所有调用 `NewRecyclingService` 的测试文件已更新（增加 nil 参数）

**测试**:
- `backend/internal/service/recycling_verify_effects_test.go`（新建，4 个测试）:
  - `TestVerifyEffectsLedger`: 完整核销流程，验证 Points 和 Carbon 效应记录为 SUCCESS
  - `TestVerifyEffectsIdempotentReplay`: 二次核销不重复计数
  - `TestVerifyEffectsFailureRecording`: 无 verifyEffectRepo 时降级为日志
  - `TestUpdateUserStatsAtomic`: B2 修复验证原子累加

### 8.2 B2: updateUserStats 原子化修复

**修改**:
- `backend/internal/service/recycling_service.go`:
  - `updateUserStats` 返回值从 `void` 改为 `error`
  - 使用 `gorm.Expr("total_recycled_kg + ?", weightKg)` 原子累加，消除读-改-写丢失更新
  - 错误向上返回，调用方（SubmitOrder）记录日志而非吞掉

**测试**: 通过 `TestUpdateUserStatsAtomic` 验证

### 8.3 门禁结果

- `go build ./...` ✅
- `go vet ./...` ✅
- `go test ./...` ✅ (16 packages, all green)
- `scripts/check_homoglyphs.py backend` ✅ (203 Go files, clean)
