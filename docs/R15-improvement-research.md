# R15 改进清单与开源调研

> 生成日期：2026-08-11　｜　基线：`master` @ `1a5c03e`（S8 归属真源化）
> 方法：全仓只读审计（27 handler / 125 端点 / 30 service）+ 互联网调研（开源平台、技术博客、赛事评审规则原文）
> 原则：第一性原理 · 奥卡姆剃刀 · 对抗性审查

---

## 〇、本轮最重要的一个判断

赛事风向在 2026 年发生了可验证的变化。《2026挑战杯风向变了：评委不再看你的PPT，看你的"证据链"》与辽宁省赛/校赛评审细则原文相互印证，共同指向同一条：

> **"实践过程——这是今年评审最看重的维度，没有之一。"**
> 评委看到"计划""准备""打算"三个词，直接扣分。
> 数据要有原始性（Excel 截图优于文字描述），反馈要有真实性。

这句话对本项目的含义，不是"再加一个功能"，而是：**我们已有的数字，必须经得起追问**。

一个团队被问倒的典型现场不是"你为什么没做 AR 导航"，而是"你这个碳减排 1200kg 是怎么算出来的？——那你后台这个点位的库存怎么和订单对不上？"

所以 R15 的第一优先级不是新功能，是**让既有数字站得住**。这与 S7（跨页对账）、S8（归属真源）是同一条线的第三步。

---

## 一、开源调研：可复用参考

| 项目 | 地址 | 与本项目的关系 | 可复用点 |
|---|---|---|---|
| **EcoLoop** | github.com/alanbulan/EcoLoop | **最贴近的对标物**：智能废品回收全栈平台，FastAPI + Vue3 + 用户端/回收员端小程序 + 管理后台 | 模块划分（`/withdrawals` 提现、`/reviews` 订单评价、`/inventory` 入库出库盘点）；**我们缺提现与盘点** |
| **AfriCycle** | github.com/Kanasjnr/Africycle | 区块链回收循环经济，多废物流（塑料/电子/金属） | 三层测试体系（Jest 单测 + Vitest 集成 + Playwright E2E）；QR 批次核验；**分品类计重与质量评估** |
| **CarbonX** | github.com/aleenaharoldpeter/carbonx | AI 碳信用交易与可持续平台 | 塑料足迹计算器独立成页；FAQ + AI 客服；**开发者中心（Developer Hub）**——我们有 `/open/*` 开放 API 却无门户 |
| GORM 原子更新实践 | StackOverflow #61471082 / CSDN 152035989 | 直接对应本轮 S9 | `gorm.Expr` 把加法交给数据库；`RowsAffected==0` 判定；悲观锁 `clause.Locking{Strength:"UPDATE"}` |

**调研得到的最有价值的一段反面教材**（CSDN，临床试验入组场景，与我们的库存/碳账户完全同构）：

> 请求 A 查到 `EnrolledCount` 是 99，请求 B 也查到 99。A 计算 99+1=100 写库，B 也计算 99+1=100 写库。
> 结果两个人都入组成功，计数最终是 100，**但实际入组了 101 人**。

把 `EnrolledCount` 换成 `total_carbon_reduction_kg`，就是本项目当前的真实状态。

---

## 二、审计发现的真实缺陷（带文件路径与行号）

### 🔴 P0 · 会产生脏数据 / 崩溃

| 编号 | 缺陷 | 证据 | 影响 |
|---|---|---|---|
| **S9-1** | `CarbonRepository.CreditReduction` 读-改-写非原子 | `carbon_repository.go:77-87` 先 `GetOrCreate` 读出 `acct`，Go 内存里 `+kg`，再写**绝对值** | 并发核销丢失更新。`total_carbon_reduction_kg` 是**答辩头号数字**，也是碳排行榜真源 |
| **S9-2** | `RecoveryPointRepository.AdjustStockKg` 读-改-写非原子 | `recovery_point_repository.go:114-125` 同上模式 | 库存少记 → 派单按 `CurrentStockKg + weight > CapacityPerDayKg` 筛容量 → 点位显得更空 → 持续派单 → **现场爆仓** |
| **S9-3** | 正确实现已存在却是死代码 | `recycling_repository.go:131` `IncrementStockKg` 用了 `gorm.Expr("current_stock_kg + ?")`——**写法正确、零调用者**；而 `recycling_service.go:287` 的 `IncrementStockKg` 转调了**有竞态的** `AdjustStockKg` | 同一件事两份实现，正确的那份没接线。且订单仓储写点位表属**越层** |
| **P0-A** | 13 处类型断言不带 `ok` | `user_handler.go:26,38,55,66,119`；`recycling_handler.go:38,77,118,131,152`；`mall_handler.go:81,82,112` | 中间件兜底下不易触发，但 `base_repository.go:32` `cond[0].(string)` + 索引是双重风险 |
| **P0-B** | 积分与碳账户跨表写入无事务 | `base_repository.go:59` `Transaction` 封装**从未被调用** | 部分失败 → 账实不符 |

### 🟡 P1 · 声称与现实的落差（答辩会被问穿）

| 编号 | 缺陷 | 证据 |
|---|---|---|
| **UX-5** | 无障碍"最后一公里"断裂 | `utils/a11y.js`、`useA11y.js` 基建齐全，路线图 `:920` 宣称已交付 5 个指令；但 **`pages/` 下 21 个页面对 `v-a11y*`/`useAnnouncer` 引用数为 0，`aria-label` 出现 0 次** |
| **FE-5** | "链上存证"实为伪链上 | `models.go:309` `ChainTxHash` 字段**从未被写入** |
| **OP-5** | 审计日志算了又扔 | `middleware/audit_db.go:66-67` `_ = start` / `_ = payloadHash`——耗时与载荷哈希计算完直接丢弃 |
| **TEST-1** | 6 个 service 零测试 | 其中 `dispatch_service.go:183` `ComputeSavedCarbon` **产出进入赛事举证包**，却无测试 |
| **OP-7** | 幂等记录永不清理 | `idempotency_record_repository.go:35` `DeleteExpired` 零调用，表无限增长 |
| **SEC-7** | 幂等写失败静默 | `middleware/idempotency_db.go:83` `_ = idemRepo.Create(record)` → 幂等性静默失效 |

### 💭 P2 · 增量价值

| 编号 | 内容 | 依据 |
|---|---|---|
| I18N-1 | 无 `vue-i18n`，`$t(` 零引用，文案全硬编码 | 国际赛道需要；`Home.vue:29,33,54` |
| OPEN-1 | `/open/*` 5 个端点无任何消费方与门户 | 参考 CarbonX 的 Developer Hub |
| MALL-1 | `DecrementStock` 零调用 | 商城可能超卖 |
| DEAD-1 | `UserHandler.UpdateMe` → `UserService.UpdateMe` 整条链无路由 | 死链 |
| ROADMAP-1 | 路线图"待办"清单严重过期 | `:23-31` 仍写"小程序 C 端页面待实现"，而 21 个页面早已存在 |
| FE-7 / OP-4 | AR 导航、海报真机适配 | 历史遗留 P2 |

---

## 三、本轮执行顺序（奥卡姆剃刀：先修会烂账的，再补会被问的）

1. **S9 计数原子化** ← 本轮实施。唯一会**持续产生**错误数字的缺陷。
2. UX-5 无障碍最后一公里（基建已完成，接线成本低，答辩可核查）
3. TEST-1 `dispatch_service` 测试（数字进举证包却无测试）
4. P0-B 事务边界 + P0-A 类型断言加固

### 为什么不是"把 VerifyOrder 全包进一个事务"

这是最容易想到的写法，但它是错的。核销那一刻，**塑料已经物理交付**了——用户把东西给出去了，M 端扫了码。如果因为一行积分流水写失败就把"已核销"回滚掉，等于平台否认一件真实发生过的事。

代码里那句注释其实已经想清楚了：`// The order is already VERIFIED; a points failure must not roll it back.`

所以正确的模型不是"一个大事务"，而是分层：
- **物理事实**（订单已核销）——不可回滚，先落地；
- **派生账目**（积分、碳、库存）——必须与事实一致，且**每一笔都要原子**。

S9 修的正是第二层里最底层的那个洞：连单笔加法本身都不是原子的。事务边界（P0-B）是下一层的问题，两者不能混为一谈。

---

## 四、S9 设计红线

1. **加法交给数据库**：`gorm.Expr("col + ?", delta)`，绝不在 Go 内存里算完写绝对值。
2. **保留原有契约**：`AdjustStockKg` 原先在点位不存在时返回 `ErrNotFound`（经由 `FindByID`）。改为单条 UPDATE 后，必须用 `RowsAffected == 0` 复现这一契约——这正是本项目 `MEMORY.md` already 记录过的 GORM 陷阱。
3. **钳制不能丢**：原实现有 `newVal < 0 → 0`。用 `CASE WHEN ... THEN 0 ELSE ... END`（标准 SQL，SQLite/MySQL 通用）在库内完成，而不是退回内存计算。
4. **消灭重复实现**：删除越层且无人调用的 `RecyclingOrderRepository.IncrementStockKg`，保留唯一真源。
5. **测试必须真能抓到竞态**：并发 N goroutine 各加 1，断言总和恰好为 N。修复前必失败，修复后必通过——用变异测试证明。

---

## 五、S10 证书防篡改：把"过度承诺"改成"真承诺"

### 5.1 问题：一枚摘要不可能同时具备两个互斥性质

FE-5 给每张碳减排证书存了一个 `payload_hash`——无密钥 sha256(规范化 JSON)。代码注释、接口文档、契约测试都把它称作"防篡改"。**它不是。**

无密钥摘要的"任何人可复现"与"防篡改"，是同一枚摘要无法同时具备的两个性质。正因为任何人都能算，**改完数据的人也能算**。攻击者拿到数据库写权限后：

```sql
UPDATE cert_records SET carbon_kg = 999.9, payload_hash = '<自己重算的值>' WHERE id = 42;
```

校验端点会返回 `verified: true`。整套"链上存证"在这一步就穿了。

更值得记下来的是，这个漏洞被**写进了契约测试**：

```go
// TestOrgCertCO3PayloadHashRecomputable is the anti-tamper contract: the
// payload_hash ... must equal a hash a third party recomputes independently
```

一句注释同时说了 "anti-tamper" 和 "third party recomputes independently"。两件事互相否定，而测试守的是后者。**这不是测试写错了——它验的行为一直是对的，错的是贴在上面的标签。** 标签错了比代码错了更危险：代码错了会被测试抓，标签错了会被人信。

### 5.2 为什么不能"换成带密钥的就完事"

直觉方案是把 `payload_hash` 直接换成 HMAC。这会砸掉一个真实的价值：**公示口径可被第三方独立验算**——评委、合作方、审计都能拿着公开的规范化规则自己算一遍。这是透明性，不该被牺牲。

所以正确做法是**拆开，不是替换**：

| 字段 | 密钥 | 谁能算 | 挡得住 | 挡不住 |
|---|---|---|---|---|
| `payload_hash` | 无 | 任何人 | 口径不一致、传输出错 | 蓄意改数据（重算即可） |
| `integrity_seal` | 有（服务端） | 只有服务端 | 改内容 | 删除整行 |
| `prev_seal` 链 | 无 | 任何人 | 删除 / 插入 / 换序 | 同时握有密钥和写权限的人重建整条链 |

三者盲区互补，缺一不可。**这不是堆料，是每一项都在补前一项漏掉的那一类攻击。**

### 5.3 开源调研：三个候选，全部只借设计不借代码

| 项目 | 许可 | 做什么 | 为什么不用 |
|---|---|---|---|
| sealchain | AGPL-3.0 | 应用层哈希链存证 | **AGPL 是许可雷**：本项目要交付给赛事/合作方，网络分发条款会污染整个后端 |
| `golang.org/x/mod/sumdb/tlog` | BSD（官方） | RFC 6962 Merkle 透明日志 | 为百万级条目 + 包含性证明设计。本项目证书量级是**百级**，引入 tile 存储属自找复杂度 |
| janos/hashchain | BSD | Go 哈希链 | **它是无密钥的**——正好是我们要修的那个洞。照抄等于换个包名重犯同一个错 |

三者还有一个共同硬伤：**都自带存储**（JSONL / 文件 / tile）。本项目的证书已经是 GORM 表里的行，接入任何一个都变成双写，随之而来的是"哪边是真源"这个永远说不清的问题。

**结论：借设计，不借代码。** 真正需要的密码学部分是标准库三行：

```go
mac := hmac.New(sha256.New, key)
mac.Write(framed)
return hex.EncodeToString(mac.Sum(nil))
```

为这三行引入一个自带存储的第三方依赖，是把"不重复造轮子"用反了方向——**不重复造轮子的前提是那个轮子确实是你要的形状。**

### 5.4 实现中被抓到的四个坑

**坑 1：`chain_seq uint64` + `default:0` + 唯一索引 → 第二条存量记录必然插不进去。**
S10 之前的证书没有链位置。若用 0 表示"不在链上"，唯一索引会在第二条存量记录处直接拒绝。改为 `*uint64`（NULL）：MySQL 与 SQLite 的唯一索引都允许多个 NULL，且 NULL 在语义上就是"不在链上"。**类型选对了，问题不用解决，它不存在。**

**坑 2：字段拼接的边界碰撞。**
朴素拼接下 `("ab","c")` 与 `("a","bc")` 会得到同一枚印章——印章可在证书间挪用。解法是每个字段前加 8 字节大端长度前缀，再拼算法名做头。`TestFramingResistsFieldBoundaryCollision` 钉死这一点。

**坑 3（最值得记）：`verified = sealValid` 是错的，被既有对抗测试当场打脸。**
实现时写成"有印章就以印章为准"，跑测试立刻挂在 `TestOpenVerifyCertTamperedCarbonKg`。原因是**印章封的是 `payload_hash`，不是 `carbon_kg` 本身**。攻击者只改 `carbon_kg`、不动摘要，印章照样验得过。

```
只看 content_match → 改数据 + 重算摘要即可绕过（摘要无密钥）
只看 seal_valid    → 改数据但不动摘要即可绕过（印章封的是摘要）
```

必须 `contentMatch && sealValid` 才算过。**一个早先写的对抗测试，在今天拦住了一个新引入的漏报——这就是保留对抗性测试的全部理由。**

**坑 4：降级不能撒谎。**
未配密钥时若让 `Verify(in, "")` 返回 true，全链校验就会输出"一切完好"——那是**主动说谎**，比报错严重得多。所以 `seals_valid` 与 `seals_checked` 必须分开返回：`false + 未检查` ≠ `校验失败`。算法名 `seal_algo` 逐行落盘，降级永远可查、永远可见。

### 5.5 并发：与 S9 同源的读-改-写，但这次不能下推给数据库

追加链尾天然是"读链尾 → 算下一格 → 写入"，正是 S9 刚修过的形状。区别在于 S9 能把加法下推给数据库（`gorm.Expr("col + ?")`），链尾不行——`seq` 和 `prev_seal` 要参与 HMAC 计算，必须先在应用侧算出来。

既然消除不了读-改-写，就必须让**冲突可被发现**：`chain_seq` 上的唯一索引让抢输的那笔插入直接失败，重试时重新读到新链尾。乐观并发控制，代价只在真冲突时付，不引入锁与死锁。

变异测试证明这两处都承重：

| 变异 | 结果 |
|---|---|
| `chainAppendRetries: 5 → 1` | `TestConcurrentIssuanceKeepsChainContiguous` 3/3 失败 |
| 唯一索引 → 普通索引 | 并发签发产生两条 `seq=1`，链断裂被抓 |

### 5.6 链头公示：为什么不需要区块链

哈希链能证明"台账内部自洽"，但拦不住一个**同时握有密钥和写权限**的人把整条链重建一遍。堵死这条路不需要上链，需要的是把链头放到平台控制不了的地方：路演当天截图、答辩材料印一行、发一条带时间戳的公开帖。此后任何对历史的改写都会与那个已经离开平台的数字对不上。

这就是 AWS QLDB `GetDigest` 的模型。**锚点的价值来自它在别人手里，而不是来自它存在哪条链上。**

端点：`GET /api/v1/open/cert/chain/checkpoint`

### 5.7 交付面

| 类别 | 内容 |
|---|---|
| 新包 | `pkg/certseal`（HMAC-SHA256 + 长度前缀分帧 + `hmac.Equal` 常数时间比较） |
| 模型 | `CertRecord` +4 字段：`chain_seq *uint64`（唯一索引）/ `prev_seal` / `integrity_seal` / `seal_algo` |
| 仓储 | `ChainTip` / `ListChain`（**刻意不分页**）/ `CountSealed` / `CountUnsealed` / `IsDuplicateChainSeq` |
| 服务 | `createSealed`（乐观并发追加）/ `VerifyCert` 重写 / `VerifyChain` / `Checkpoint` |
| 端点 | `GET /open/cert/chain/verify`、`GET /open/cert/chain/checkpoint`（APIKeyAuth + 限流） |
| 配置 | `CERT_SEAL_KEY`：生产必填 / >=32 字节 / 不得复用 `JWT_SECRET`，三条均为启动期 fail-closed |
| 测试 | certseal 12 + service 16 + handler 7 + config 5 = **40 个新测试**；另 2 组变异测试证明关键路径承重 |
| 措辞纠正 | 两处把"可复现摘要"讲成"防篡改"的注释（org-cert handler + CO-3 契约测试） |

### 5.8 遗留（登记为 S11 候选）

- **org-cert 尚未接入印章**：组织认证的 `payload_hash` 仍是无密钥摘要，同类过度承诺，影响面较小（认证信息本身来自第三方机构，可交叉核验）。
- **密钥轮换**：目前换 key 会让历史证书印章全部失效。正解是 `seal_algo` 里带 key id（如 `HMAC-SHA256-CHAIN-V1/k2`），校验时按 id 取对应 key。算法名字段已预留承载能力，不需要再改表。
- **`ListChain` 不分页**：证书到万级时需演进为 Merkle 树 + 包含性证明（RFC 6962），而**不是**把校验偷偷改成抽样。

### 5.9 一句话

> 老实现把"任何人都能验算"讲成了"防篡改"。这两件事互相否定。
> S10 没有替换那枚摘要——它保留了透明性，另加一把只有服务端有的锁。

## 六、S11-① 组织认证（生产者证书）接入同一把锁

### 6.1 问题：S10 修好的"过度承诺"，在组织认证这边还是原样

S10 把碳减排证书的无密钥 sha256「防篡改」改成了真承诺（HMAC + 哈希链）。
但组织认证（生产者证书，存于 `Organization` 派生出的 `CertRecord`，`subject_type=PRODUCER`）
仍是老样子：

- `OrgCertOpenHandler.Verify` 返回的 `payload_hash` 被注释成「防篡改 payload hash」；
- `pkg/certseal` 的印章逻辑只接在碳证书上，生产者证书签发时 `chain_seq/prev_seal/integrity_seal/seal_algo` 全留空。

同一套「任何人都能重算」的逻辑，对攻击者同样可用——签发后把组织字段改了、
顺手用新字段重算摘要，外部核验者照样验算通过。这正是 S10 在碳证书上抓住的盲区，
只是换了个表。

### 6.2 开源调研：组织对第三方凭证做防篡改证明，业界怎么做

- **W3C Verifiable Credentials (VC)**：核心三步 `canonicalize → hash → proof`。
  「proof」必须**绑定 issuer 密钥**，验证者用 issuer 公钥确认 (1) 凭证出自预期签发方、
  (2) 签发后未被改动。本方案的 `integrity_seal`（HMAC，密钥 = `CERT_SEAL_KEY`）
  就是 VC proof 的「平台即 issuer」简化版——不引入 DID 基础设施，但威胁模型一致。
- **OpenBadges (IMS Global)**：徽章断言带 `issuedOn` + `recipient` + `verify` 的
  `creator` 签名 URL。可取的是「证明挂在谁能验证上」而不是「证明挂在数据上」。
- **Certificate Transparency (RFC 6962)**：哈希链 + 公开日志。S10 已采用其思想；
  生产者链同理用 `prev_seal` 链，但**不**接 CT 日志（单租户、<10k 行，无外部验证者）。

结论：借设计不借代码。VC 的「密钥 proof 绑定 issuer」+ CT 的「哈希链可公示」直接落到
`pkg/certseal`（S10 已建、直接复用），不引入新依赖。

### 6.3 关键设计决策：生产者链必须**独立**，不能并入碳链

三条硬约束决定了不能简单让生产者记录加入 S10 的碳链：

1. `ChainTip/ListChain/CountSealed` 只按 `chain_seq IS NOT NULL` 全局过滤，无
   `subject_type` 分区；唯一索引 `uk_cert_chain_seq` 只锁 `chain_seq` 单列。
   生产者 `seq=1` 会与碳证书 `seq=1` 撞唯一索引。
2. `contentMatchesHash` 用碳证书的 canonical（`computeCertPayloadHash`），而生产者记录
   的摘要由**另一套** canonical（`computeProducerCertPayloadHash`，来自 `Organization`
   字段）算出——混用会全面失配。
3. 生产者凭证**可变**（每组织一条、原地重认证），碳链要求邻位 `prev_seal` 咬合、
   不可变。把可变的凭证套进不可变链会逼出「重认证顶掉下游记录」的怪象。

**决策**：只新增 **一个** 列 `ProducerChainSeq *uint64`（自带唯一索引
`uk_producer_chain_seq`），复用已有的 `prev_seal / integrity_seal / seal_algo` 三列。
- 不把 Org 字段冗余落到 `CertRecord`（避免双写漂移）；核验时**从当前库里的
  `Organization` 实时复算**摘要，与记录里的 `PayloadHash` 比对。
- 生产者的「链」只保证**序号连续 + 每条带密钥印章**，不强制邻位 `prev_seal` 咬合
  （凭证可变，见模型注释）——这与碳链语义不同，是有意为之，不是偷懒。

### 6.4 实现要点（与 S10 对齐，但生产者链独立且凭证可变）

- `sealProducerRecord(isNew)`：`isNew=true` 从 `ProducerChainTip` 取 `seq=tip+1`、
  `prev_seal=tip 印章`；`isNew=false`（原地重认证）保留既有 `seq/prev_seal`，只重算本行
  印章——绝不动下游记录的咬合。
- 并发：`ProducerChainSeq` 唯一索引让抢输者重试（同 S9/S10 乐观并发类），重试前清掉
  回填主键与 seq 重新读链尾。
- 诚实降级：sealer 未配置时 `ProducerChainSeq=nil`、`SealAlgo=NONE`，核验如实上报
  `seals_checked=false / verified=false`，不假装安全。
- 端点对称：`/org-cert/chain/verify`（全链核验）+ `/org-cert/chain/checkpoint`
  （可公示链头），与碳证书 `/cert/chain/*` 成对，同样受 APIKeyAuth + 限流保护。

### 6.5 被变异测试抓住的同一盲区（S10 教训复现）

S10 之前一枚对抗性测试抓住「篡改 carbon_kg 但 payload_hash 没动 → 印章仍过 → verified 假真」。
S11-① 用生产者证书复现同一盲区：

- `TestOpenOrgVerifyCatchesUntamperedHashFieldTamper`：只改组织 `cert_type`、不动
  `CertRecord.PayloadHash` → `content_match=false`、`seal_valid=true`（旧摘要上的印章仍有效）、
  `verified=false`。**这是 `/org-cert/:org_id` 端点 `verified=content_match&&seal_valid`
  这一行的变异测试锚点。**
- 变异证明（亲手做）：把该行从 `verified = contentMatch && sealValid` 改成
  `verified = sealValid`（去掉 contentMatch），该测试**变红**；改回后绿。
  同样的变异也施加在 `VerifyOrgChain` 的 `verified = contentsMatch && sealsValid &&
  seqContiguous` 上，`TestOpenOrgChainVerifyCatchesUntamperedHashFieldTamper` 同样抓到。
  两处盲点都不是「假绿」。

### 6.6 交付面

- 模型：`CertRecord.ProducerChainSeq`（+ 唯一索引）。
- 仓储：`ProducerChainTip / ProducerListChain / ProducerCountSealed /
  ProducerCountUnsealed`（均按 `subject_type=PRODUCER` 过滤，碳链零影响）。
- 服务：`OrganizationCertService` 新增 `VerifyOrgChain / ProducerCheckpoint`；
  `UpdateCert`（认证/重认证）与 `VerifyOrgCert` 走印章；`Verified = contentMatch && sealValid`。
- 端点：`/org-cert/chain/verify`、`/org-cert/chain/checkpoint`、`/org-cert/:org_id` 现返回
  `seal_algo / sealed / content_match / seal_valid / verified`。
- 测试：service 层 10 个对抗性测试 + handler 层 8 个 HTTP 契约测试（含 2 处变异测试锚点）。
- 全门禁：gofmt / build / vet / `go test ./...`（18 包全绿）通过。

### 6.7 遗留（登记为后续项）

- `seal_algo` 带 key-id（如 `HMAC-SHA256-CHAIN-V1/k2`）支持密钥轮换——轮换后旧印章
  必须失败、且必须先 checkpoint 链头。
- `ProducerListChain` 到万级时演进为 RFC6962 Merkle + 包含性证明（同碳链 `ListChain`）。
- S11 其余候选：org-cert 之外的其他凭证类型是否也需要独立链，按需扩展 `pkg/certseal`。

### 6.8 一句话

> 同一把锁，第二张凭证。组织认证的「可复现」还在，但「防篡改」现在由只有平台有的密钥背书，
> 而不是一句谁都能验算的摘要自己保证自己。
