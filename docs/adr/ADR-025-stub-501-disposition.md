# ADR-025：118 个 501 桩与「200 断言红墙」的分域处置

- 状态：已裁定（2026-11-02）；**三通道已于 2026-11-02 全部落地**（见 §7 执行记录）
- 背景文档：`docs/plans/improvement-plan-2026-11-02.md`（P1-02）、`deliverables/塑链・改进方案与开源调研_v3.md`（§1.3 砍掉结论）、`backend/internal/qagate/stub_detector_red_test.go`（裁定③）

## 1. 问题

三方事实相互冲突，`go test -race` 因此恒红（118+2 例）：

1. `stub_handlers.go` 142 个 handler 方法中 118 个返回 501（NotImplemented）；
2. `stub_handlers_test.go` 对这 118 个桩逐一断言 **HTTP 200**（nil service + 无参数）；
3. `internal/qagate` 裁定③：**禁止为桩写契约测试刷覆盖率**；桩的处置只能是「实现 or 返回 501」。

冲突点：断言 200 的测试既不是有效规格（nil 依赖 + 无输入），又与 501 实现直接矛盾；
`contract_r12` 的 2 例 JSON-LD 测试（TestDPPJSONLDFormat/FallbackToJSON）则是**真契约测试**
（真实装配 + 真实造数），被同一个 501 桩卡住——同一文件里「真契约」与「假规格」必须分开裁定。

## 2. 裁定框架（三通道）

| 通道 | 判据 | 端点形态 | 对应测试处置 |
|---|---|---|---|
| A. 实现 | 信任层核心 / 已有服务层就绪 / 有真实调用方 | 真实现 + 真测试 | 200 断言保留并补强（错误路径也要覆盖） |
| B. 明确未开放 | 有业务前景但非当前焦点（B 端企业功能） | 保持 501 + 机器可读码，路由注释标明 | 断言由 200 **更正**为 501 + 错误码断言（见 §4） |
| C. 删除 | v3 已裁定砍掉 / 零调用方 / 纯攻击面 | 删路由 + 删 handler + 删桩测试（同一提交） | 随端点一并删除，不留空断言 |

**禁止事项**：不得为转绿而批量删测试；不得把 501 断言包装成「实现」；
不得让「未开放」端点返回 200 空数据（qagate 扫描的就是这种撒谎）。

## 3. 分域裁定

| 域 | 红例 | 裁定 | 理由（证据） |
|---|---|---|---|
| DPP 验证链（GetDPPJSONLD、DPPResolverHandler.Resolve、QRHandler.GenerateItemQR） | 3+2(契约) | **A 实现（首批切片）** | 信任层旗舰；`batchPassportSvc` 已真实装配（app.go:209-213）；`pkg/gs1`、`skip2/go-qrcode`、姊妹实现 `ResolveGS1DPP`/`GenerateBatchQR` 均在；contract_r12 真契约测试已存在 |
| BatchPassport admin CRUD（ListByOrg/Get/RegisterDPP/ReadDPPByProductID/SearchDPPs） | 5 | A 实现（批次二） | 批次护照是赛事举证与合规披露的数据底座；服务层方法已存在（service 接口已定义且非空实现） |
| Task/Planet（任务/星球游戏化） | 9 | A 实现（批次二） | C 端游戏化闭环在跑（F1–F7），任务/星球是其上游数据 |
| BOM 导入解析 | 9 | A 实现（批次三） | 结构化 BOM 已建模（F6），解析/校验是履约面 |
| ShareToken | 3 | A 实现（批次三） | 分享令牌是履历分享飞轮的组成部分 |
| CarbonHub（滴滴/腾讯/蚂蚁森林对接） | 2 | **B 明确未开放** | 外部平台对接无业务窗口；v3 §1.4 已裁定推迟；C 端入口已随 P0-04 删除 |
| SaaS 多租户 | 17 | B 明确未开放（商业化验证后再议） | §2.6 商业化路径为推断，未经验证；模型已建但无付费事实 |
| Supplier 供应商数据 | 19 | B 明确未开放 | B 端供应链有前景但非当前焦点（v3） |
| ERP 对接 | 14 | B 明确未开放 | 同上 |
| Scenario 场景化 | 5 | **C 删除** | v3 砍掉的扩展面；零调用方 |
| CarbonAsset 企业碳资产 | 10 | C 删除 | v3 §1.4 砍掉企业碳交易 |
| Marketplace 碳交易 | 15 | C 删除 | v3 砍掉跨链/交易；纯攻击面 |
| TreeProject | 7 | C 删除 | v3 砍掉 |

## 4. 测试断言裁定（证据）

以下断言被判定为**错误断言**（assert-200-for-nothing），依据：

1. `NewXxxHandler(nil)`（nil 依赖）+ 无参数输入 + 断言 200 —— 任何诚实实现都不可能满足
  （缺依赖必须 5xx、缺参数必须 400），该断言唯一能满足的实现是「撒谎实现」，
  恰好是 qagate 扫描器要消灭的东西（`stub_detector_red_test.go` §检测口径）。
2. 替代覆盖方案：A 通道端点由「真实实现 + 真实测试（成功/缺参/未找到/内部错误四路径）」
  与 `contract_r12` 真契约测试覆盖；B 通道端点由「501 + 机器可读码」断言覆盖。

据此，本 ADR 批准后，红例按批次以**单独提交**逐域调整，提交说明必须引用本 ADR 编号。

## 5. 首批切片（本 ADR 随附落地）

DPP 验证链 3 端点（GetDPPJSONLD / DPPResolverHandler.Resolve / QRHandler.GenerateItemQR）：

- `GetDPPJSONLD`：Get(batchNo) → 组装 JSON-LD（@context 含 gs1.org/voc 真实词表 IRI，
  @type=dpp:DigitalProductPassport）；Accept 协商——`application/ld+json` 给 JSON-LD，
  否则回落普通 JSON。满足 contract_r12 两例真契约。
- `Resolve`：通配符 URI（完整 https:// 或紧凑 01/… 段）→ `pkg/gs1.ParseGS1DigitalLink` →
  有批次号走 `Get`、仅 GTIN 走 `ReadDPPByProductID`；解析失败 400、未找到 404。
- `GenerateItemQR`：batch_no + serial → `pkg/gs1.BuildGS1DigitalLink`（01/10/21）→
  PNG（复用 `GenerateBatchQR` 的响应形态）。

**切片验收**：`go test -race ./internal/contract_r12/...` 转绿；handler 包红例从 118 减到 115；
红例总数只减不增；无批量删除。

## 6. 后果

- `go test -race` 在本切片后仍红（115 例），属「待 P1-02 后续批次」的声明式遗留；
  每批次 = 一个域 = 一个提交，直到 B/C 通道清零。
- stub_handlers.go 随批次瘦身；最终目标：文件消失（真实现迁往各域 handler 文件）。
- qagate 的「app.go 出现 stub 字样」断言在全部 A/C 通道落地前继续红——这是正确的报警，不是噪声。

## 7. 执行记录（2026-11-02，全部落地）

| 批次 | 提交 | 结果 |
|---|---|---|
| 切片一（DPP 验证链 3 端点） | `6e333aa` + `cf7b881` | contract_r12 全绿；红例 120→115 |
| A 批次二（BatchPassport CRUD 5 + Task/Planet 9） | `b3baa63` | 红例 115→101 |
| B 通道（CarbonHub/SaaS/Supplier/ERP 断言更正） | `7e1f463` | 红例 101→47；52 例转「501+5100+端点自报」诚实规格，未删测试 |
| C 通道（Scenario/CarbonAsset/Marketplace/TreeProject 删除） | `bdf1964` | 红例 47→12；删 35 路由 + 4 handler + 35 桩测试（−561 行）；孤儿路由 123→93 |
| A 批次三（ShareToken 3 + BOM 9） | `dcbc8ab` | **红例 12→0，全量 `go test -race ./...` EXIT=0**（覆盖率 89.1%，无 DATA RACE） |

**改判记录**：无。C 通道四域删前核查（前端双端 grep 零命中、跨包仅 app.go/stub_handlers 引用、
scripts/契约审计无依赖）均成立，无一域需要由 C 改判为 A/B。

**计数勘误**：§3 表中 Marketplace 应为 14（原估 15）、CarbonAsset 应为 9（原估 10）、
C 通道合计 35（原估 37）——以落地实测为准。

**遗留事项**：
1. `scenario`/`carbon_asset`/`marketplace`/`treeproject` 四个 service 包已无路由/handler 引用，
   包体与包内单测暂存——最终处置（删除或归档说明）另立 ADR。
2. `stub_handlers.go` 仍含 CarbonHub/SaaS/Supplier/ERP 四组 501 桩（B 通道既定语义），
   其「实现或彻底移除」取决于商业化验证（见方案文档 §2.6 推断项）。
3. `stub_handlers.go` 名称已不符实（大部分为真实现），重命名/拆分属下一棒次的
   结构性整理，与功能无关。
