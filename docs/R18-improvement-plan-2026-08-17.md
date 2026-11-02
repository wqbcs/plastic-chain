# 塑链・循环数字孪生系统 — 改进方案清单（R18）

> 生成日期：2026-08-17
> 第二轮（商业化维度）：2026-08-17，新增 §3.6 商业化 + §1 商业化参考 + 市场规模调研
> 依据：`docs/PROJECT_COMPLETENESS_AUDIT_2026-08-17.md` + 12 路联网调研（开源平台 / 行业博客 / 自媒体 / 市场报告）+ Explore 代码偏差审计
> 方法：project-maturity-loop（先审计→参考开源→实现+测试→git 提交→记 memory→循环）
> 原则：第一性原理 · 奥卡姆剃刀 · 对抗性审查 · 鬼才产品经理 · 不重复造轮子 · 不图省事 · 最顶配

---

## 0. 设计原则（贯穿所有条目的不可妥协项）

1. **不重复造轮子**：实现任何功能/模块前，先在本清单 §1 参考库中定下开源参考；无参考而自研 = 反模式。
2. **不图省事（欲速则不达）**：新能力必须真正接入业务路径 + 测试覆盖，禁止"死代码模块""写了没接"。
3. **最顶配**：参考生产级开源实现（带 import 守卫 + 空操作降级 + 高测试覆盖），不抄近路。
4. **git 版本控制**：`feat/*` 分支 + `feat(Ln):` 清晰前缀 + 验证后合并 master + 打 tag；侧信道提交严禁 `git add -A`。
5. **对抗性审查**：每个"负空间"测试（某事不发生）必须用变异测试确认会红；扫不到东西的检查必须 `exit≠0`。
6. **商业化即产品力**：合规不应只是成本中心。把 DPP / 回收数据变为增长引擎（参考 Bain & eBay "生命周期价值翻倍"）。

---

## 1. 开源参考库（已联网核实，按用途分类，可直接采用）

### 1.1 技术 / 合规互操作（复用既有）
| 参考项目 | 许可证 / 来源 | 用途 | 塑链采用方式 |
|---|---|---|---|
| `dppvalidator` (PyPI / ARTISO) | MIT | DPP 合规校验 | 移植为 Go conformance 测试套件（新 `pkg/dppval` 或并入 `pkg/ld`） |
| `OpenDPP/opendpp-interop` (GitHub) | 开源 | UNTP/DPP 互操作边界 | 复用其测试用例作兼容性门禁 |
| `openepcis` 组织 | 开源 | GS1 Digital Link / DPP 语义词汇 | resolver 词汇对齐 |
| EU DSS（Digital Signature Services） | LGPL / Java | eIDAS 全系验证参考流程 | Go 端用自研 `pkg/eidas` + `tspclient-go` 对齐验证语义 |
| `notaryproject/tspclient-go` | Apache-2.0 | RFC3161 时间戳协议客户端 | ADR-023 LTV：eIDAS 签章叠加可信时间戳 |
| `sigstore/timestamp-authority` | Apache-2.0 | RFC3161 TSA 服务 | 自托管时间戳服务供签章调用 |
| `Veramo` (TS) | Apache-2.0 | DID / W3C VC 框架 | 外部 QSeal / VC 发行抽象层参考 |
| `openLCA` / `EcoOptiPack` / `RecyClass` / `APR Design® Guide` / `PLACES` | open-access | 可回收性评分 / LCA | 新增 DPP `recyclabilityScore` 字段 + 计算服务 |
| `RecyQMeter`（TNO / Maastricht） | open-access | 回收料质量评分 | 可选接入（0–1 质量分） |
| Pageloot / Supertoolsonline / qrwolf / sinnersprojects（QR 落地页最佳实践） | 博客 | C 端 DPP 扫码页 UX 规范 | 直接落地到 `DPPScan.vue` 与二维码规范 |
| GS1 Sunrise 2027 指南 | 标准 | 一码多用（结算+DPP） | GTIN 编码进 URL 路径的 resolver 增强 |
| Capgemini × Heng Hiap / MIT Ishara（区块链买回） | 案例 | 回收激励生态化 | 游戏化回收从起点嵌入 |

### 1.2 商业化 / 市场 / 变现（本轮新增，支撑 §3.6）
| 来源 | 类型 | 关键结论 | 塑链采用 |
|---|---|---|---|
| Bain & eBay（循环经济报告） | 咨询/零售 | DPP 可使时尚产品**生命周期价值翻倍**；90% 品牌仍视 DPP 为合规负担而非增长杠杆 | B-03 resale/trade-in 闭环的论证底座 |
| Fact.MR（DPP 合规服务市场） | 市场研究 | $0.6B(2026) → $18.5B(2036)，**CAGR 40.9%**（德国 44.5%） | 市场时机 → SaaS 订阅（B-01） |
| Morgan Reed Group | 市场研究 | $1.4B(2026) → $13.47B(2035)，CAGR 28.6% | 同上 |
| DataNext / pmarketresearch | 市场研究 | Europe $450M(2025) → $8.5B(2036)，CAGR 30%；英国 £3.45B by 2030，CAGR 28.9% | 区域优先级 |
| 欧盟中央 DPP 注册表（2026-07 上线） | 监管 | 合规从"各企业自建"转向"注册表 + 第三方 DPP 服务" | 平台型定位（B-01/B-05） |
| PassportLab（DPP 平台） | 商业案例 | 三级合作（Referral / Solution / Strategic）、无代码 CSV 上传、矢量级 QR 资产、白标 | B-01/B-04 合作与白标模型 |
| Verra / Plastics For Change / TOMRA | 塑料信用 / EPR | 塑料信用类似碳信用，可由回收数据变现；EPR 生态调制是循环经济金融引擎 | B-02 塑料信用 / EPR 变现 |
| 循环经济回收 App UX 调研（多源） | 用户研究 | 痛点：便利性 / 动机缺失 / 规则混淆(wish-cycling) / 反馈缺失；解法：gamification+education 平衡、双向评分(类网约车)、现场称重+拍照防纠纷、推荐计划+口碑、即时回收激励可提现 | U-01~U-04 / B-03 体验闭环 |

---

## 2. 现状对齐快照

**已交付（可复用，禁止重复造轮子）：**
- 后端 25 包 `build/vet/test` 全绿；eIDAS 双签章（HMAC + CMS SignedData）；JSON-LD 序列化与内容协商；GS1 resolver；DPP `Verify` 三态（seal/eidas/content）；Prometheus 指标（`pkg/metrics`）；OpenDPP 互操作（`pkg/ld` + ADR-024）。
- R17 C 端 DPP 扫码验证 PRD 已定稿（`docs/R17-dpp-consumer-scan-verify-PRD.md`），明确 Non-goals：不改造核销逻辑、不新增签署能力。
- **eIDAS + Prometheus 接线已侧信道提交**（commit `bb5a4b3` `r18-eidas-metrics-wiring`）：`app.go` +39 / `config.go` +15，含 `eidas.NewTestManager` 接线测试与 `metrics.HTTPMiddleware` 挂载测试，均通过。

**本轮已闭环（2026-08-26，对抗性审查驱动）：**
- 🔴 **审计 #1 路由死链**：`DPPScan.vue` + `dpp.ts` 已注册进 `router/index.js`（`/dpp-scan` 公开路由）+ `Home.vue` 新增「数字护照」入口；新增真实契约测试 `DPPScan.test.js` / `dpp.test.js`（前端批量提交待 I-02 环境恢复后验证）。
- 🔴 **审计 #2 死代码**：`dpp_resolver_handler.go` 已接入 `GET /open/cert/chain/dpp/resolve/*uri`（batch 优先 + 紧凑 QR 段 + X-Resolver-Domain），commit `e020f9c` `r18-dpp-resolver-wire` + `55b9ff3` 响应契约对齐；4 个 handler 测试全绿。
- 🔴 **审计 #3（R18 对抗性审查新发现，生产阻断）**：整个 `/open` 组强制 `X-Api-Key`，但 C 端小程序 `request.js` 不发送任何密钥 → R17 旗舰扫码在生产环境调用即 401，功能形同虚设。已拆分独立 keyless 组（仅按 IP 限流 20/min burst 10，写操作 register 仍留密钥组），URL 与 R17 PRD 完全一致、前端零改动，符合 EU ESPR 2024/1781「free of charge, accessible to any user」。commit `fb5683f` `r18-dpp-public-keyless` + 对抗性负空间测试 `dpp_public_auth_test.go`（不带密钥访问 DPP 端点不得 401；对照组 leaderboard/carbon 仍须密钥）。

**损坏 / 缺口（来自审计 + 本轮核实）：**
- 🔴 **P0-1（已闭环，见 commit 70d2197）**：master 不可独立构建 —— 已侧信道全量补提交 69 文件恢复。
- 🔴 **审计 #1（生产阻断，已闭环）**：`DPPScan.vue` + `dpp.ts` 已写好但**未注册进 `router/index.js`**，等于死代码 → 本轮修复（路由注册 + Home 入口 + 真实契约测试）。
- 🔴 **审计 #2（已闭环）**：`dpp_resolver_handler.go` 定义 `NewDPPResolverHandler` 但 `app.go` 从未引用（死代码）→ 本轮接入 `GET /open/cert/chain/dpp/resolve/*uri`。
- 🟡 **审计 #4/#5**：`batch_passport_handler` 无 handler 级测试；repository 层（recycling/user/batch_passport）测试覆盖低。
- 🟡 **审计 #6/#7**：`PROJECT_SUMMARY.md` / `PROJECT_IMPROVEMENT_ROADMAP.md` 未引用 R17/S25–S29；旧审计文档称"master 不可构建"已过期。
- 🟡 **商业化调研（本轮完成）**：市场规模、塑料信用/EPR、PassportLab 模式、UX 痛点已核实，待沉淀为 §3.6 清单。

---

## 3. 改进清单（按类别 + 优先级）

### 3.1 工程完整性（P0，先做，零业务风险）
- **[P0] I-01**（已闭环）侧信道全量补提交 69 文件恢复 master 独立构建。
- **[P0] I-02** 恢复前端小程序环境 `pnpm install --prefer-offline --node-linker=hoisted` + 跑通 vitest。
  - 验收：`frontend-mini-program` 下 `vitest run` 全绿。

### 3.2 功能增添
- **[P1] F-01** 落地 R17 C 端 DPP 扫码验证页（`DPPScan.vue`）。**本轮先修审计 #1 路由死链**，复用 `GetDPP` / `VerifyDPP` / `ResolveGS1DPP`，零后端新增。
  - 痛点：行业 90% 包装回收小程序做错（做成"工具"而非"生态"，留存低）。
  - 验收：扫码 → 10 秒可读护照 → 三态验证徽章（seal/eidas/content）。
- **[P1] F-02** 引入 DPP conformance 测试套件，移植 `dppvalidator` / `OpenDPP` 用例。
  - 验收：CI/本地门禁含 UNTP/DPP 互操作边界测试，缺失即失败。
  - 参考：§1.1 `dppvalidator`、`OpenDPP/opendpp-interop`。
- **[P1] F-03** eIDAS 长期验证 LTV：签章叠加 RFC3161 时间戳（`tspclient-go`）。关闭 ADR-023 开放项。
  - 验收：`Verify` 输出含时间戳链；证书过期后仍能验证签名时点有效性。
  - 参考：§1.1 `notaryproject/tspclient-go`、`sigstore/timestamp-authority`。
- **[P2] F-04** 新增 DPP `recyclabilityScore` 字段 + 计算服务。
  - 参考：§1.1 `RecyClass` / `APR Design® Guide` / `EcoOptiPack` / `PLACES`（ISO 14040/14044 LCA）。
- **[P2] F-05** 外部 QSeal 服务抽象层（参考 Veramo / EU DSS），支持 HSM / 云签章可插拔。
- **[P2] F-06（已闭环）** 扫码事件埋点接入 Prometheus（复用 `pkg/metrics`）：`plastic_chain_dpp_scan_total` + `plastic_chain_dpp_verify_state_total{state,result}`（seal/eidas/content 三态），commit `29ebec9` + 单测。支撑 S-03 滥用检测 + §3.6 商业化数据闭环。
- **[P2] F-07** 多语言 DPP（UNTP 多语），按 `Accept-Language` 协商。

### 3.3 内容改进
- **[P1] C-01** DPP 公共页面文案体系：扫描提示语库 + 产品叙事。
- **[P2] C-02** 监管 / 回收者 / 消费者三视角内容分层（accordion / tab / card）。
- **[P2] C-03** 可回收性 / 碳足迹方法学公开文档（对齐 GBT24067 / EN 18246）。

### 3.4 细节优化
- **[P1] D-01** 二维码规范：对比度 ≥ 4.5:1、足够静区、错误纠正级、动态二维码。
- **[P1] D-02** 扫码落地页性能：加载 < 2s、首屏 < 500KB、CDN、触控 ≥ 44px、字号 ≥ 16px。
- **[P2] D-03** 验证"负空间"测试全部变异测试确认会红。

### 3.5 用户体验改善
- **[P1] U-01** 移动优先、单一 CTA、无弹窗/插屏、首屏核心信息（材料 / 回收 / 真伪）。
- **[P1] U-02** 信任徽章：eIDAS 签章可视标识 + 来源信息（物理地址/联系方式）。
- **[P2] U-03** 游戏化回收激励（从起点嵌入，非事后追加）。
- **[P2] U-04** GS1 Digital Link 一码多用（结算 + DPP），GTIN 编码进 URL 路径。

### 3.6 商业化（本轮新增维度）

> 第一性原理反问：**塑链的核心资产不是"又一个回收 App"，而是"可信的循环数据 + 合规护照"。** 谁先把合规成本转成增长引擎，谁赢（Bain & eBay：生命周期价值翻倍；但 90% 品牌仍视 DPP 为负担）。塑链应定位为**平台型 DPP 合规 + 循环数据变现基础设施**，而非仅 C 端工具。

#### 3.6.1 市场时机（已联网核实，2026）
- **DPP 合规服务市场高速扩张**：Fact.MR $0.6B(2026)→$18.5B(2036) CAGR 40.9%（德国 44.5%）；Morgan Reed $1.4B(2026)→$13.47B(2035) CAGR 28.6%；Europe $450M(2025)→$8.5B(2036) CAGR 30%；英国 £3.45B by 2030 CAGR 28.9%。
- **监管拐点**：欧盟中央 DPP 注册表 2026-07 上线 → 合规从"各企业自建孤岛"转向"注册表 + 第三方 DPP 服务"，**平台型玩家直接受益**。
- **认知落差即机会**：90% 品牌把 DPP 当成本；先提供"合规即增长"套餐者抢占心智。

#### 3.6.2 变现模式清单
- **[P1] B-01 DPP 合规 SaaS 订阅**：三级合作（Referral / Solution / Strategic，参考 PassportLab）。按品牌规模/护照数量阶梯定价。
  - 验收：可演示"上传 CSV → 生成合规护照 + 矢量 QR + 白标页"的最小闭环。
  - 参考：§1.2 PassportLab 三级合作、无代码 CSV 上传、矢量级 QR 资产、白标。
- **[P1] B-02 塑料信用 / EPR 生态调制变现**：把塑链回收 / 再生 / 溯源数据对接 Verra、TOMRA 体系，将"回收量 + 再生料占比"变现为可交易信用；为品牌方提供 EPR 生态调制降费证明。
  - 验收：回收数据 → 信用计量接口（含计量审计，复用 S9 原子计数纪律）。
  - 参考：§1.2 Verra、Plastics For Change、TOMRA；EPR 生态调制是循环经济金融引擎。
- **[P1] B-03 resale / trade-in / buyback 闭环**：DPP 含材料护照 → 支撑二手认证、保修/维修、回收激励、保险合作，放大产品生命周期价值（Bain & eBay 翻倍论证）。
  - 验收：DPP 页提供"转售/回收/以旧换新"入口，回流到塑链回收网络。
  - 参考：§1.2 Bain & eBay；§1.1 Capgemini×Heng Hiap、MIT Ishara。
- **[P2] B-04 白标 / 矢量级 QR 资产 / 无代码接入**：降低中小品牌接入门槛（参考 PassportLab），扩大网络效应。
- **[P2] B-05 数据 API / 开放平台（按调用计费）**：复用 `pkg/ld` + resolver + `/metrics`，对外提供合规护照查询 API。
- **[P2] B-06 个性化增值服务 / 会员**：基于 DPP 使用行为的增值服务（认证二手、延保、碳账户）。

#### 3.6.3 UX 痛点 → 商业化闭环（调研：circular economy recycling app）
- **便利性** → DPPScan 一键扫码 + 手动兜底（F-01/U-01）。
- **动机缺失** → 即时回收激励可提现 + gamification（U-03/B-03）。
- **规则混淆(wish-cycling)** → DPP 页明确"该材质如何回收"的内容分层（C-02）。
- **反馈缺失** → 三态验证徽章 + 双向评分(类网约车) + 现场称重拍照防纠纷。
- **增长飞轮**：更多可信 DPP → 更多消费者扫码 → 更多回收数据 → 更强塑料信用/EPR 变现 → 更低合规成本反哺品牌入驻。

### 3.7 安全加固（对抗性审查驱动，本轮新增）

> 奥卡姆剃刀视角：公开验证端点 ≠ 公开写入端点。把"对集成者开放"和"对消费者公开"两件事用同一把密钥锁，是过度耦合；正确做法是按受众拆分鉴权边界。

- **[P0] S-01（已闭环）DPP 消费者验证端点去密钥化**：从需 `X-Api-Key` 的 `/open` 组拆分到独立 keyless 组（仅按 IP 限流 20/min burst 10），写操作 `register` 仍留密钥组。URL 不变、前端零改动，符合 EU ESPR 2024/1781。commit `fb5683f` + 对抗性负空间测试 `dpp_public_auth_test.go`。
- **[P1] S-02** 旧测试伪绿治理：`Home.test.js` / `Trace.test.js` 等**从不 import 组件、仅断言本地数组**（等同 `expect(true).toBe(true)` 反模式），违反"禁止 fake test"红线。本轮已补真实 `DPPScan.test.js` / `dpp.test.js`（真实挂载 + mock API）；存量伪测试须逐步改写为真组件测试，并加 CI 守卫禁止"不挂载组件即通过"的空测试。
- **[P1] S-03** 公开 DPP 端点补充滥用防护：扫描突发限流到位，但需加全局失败率/异常 batch 查询告警（复用 `pkg/metrics`），防枚举式爬取。
- **[P1] S-04** 消费者视角的碳普惠/排行榜端点（当前也在密钥组，C 端小程序同样 401）需单独设计：用户自有数据应走 JWT（用户态），或下发"只读分享令牌"，而非共用集成者密钥。本轮先止血 DPP，此项列为下轮缺口。

---

## 4. 推进循环顺序（project-maturity-loop）

1. **I-01 → I-02**：恢复"可构建 / 可测"基线（无此则后续无法验证）。I-01 已闭环；I-02 前端环境恢复（pnpm 后台重装，待验证）。
2. **F-01（先修审计 #1 路由死链）**：落地 R17 C 端 DPP 扫码页（最高用户价值，零后端新增）→ **本轮已修路由死链 + 入口 + 真实契约测试**。
3. **S-01（对抗性审查，本轮已闭环）**：DPP 消费者验证端点去密钥化，修复 R17 生产 401 阻断。
4. **F-02 + D-01/D-02 + U-01/U-02**：C 端体验打磨（conformance + 性能 + UX）。
5. **S-02~S-04（安全加固续）**：伪测试治理 + 滥用防护 + 消费者碳端点 JWT/分享令牌设计。
6. **商业化并行启动（§3.6）**：B-01 最小 SaaS 闭环 → B-02 塑料信用接口 → B-03 resale 入口。
7. **F-03**：ADR-023 LTV（eIDAS 长期验证）。
8. **F-04 / F-05 / F-06 / F-07 / B-04~B-06**：扩展能力（可回收性评分、QSeal 抽象、埋点、多语言、白标、开放 API、会员）。
9. 循环：挑最高价值缺口 → 参考 §1 开源 → 实现 + 测试 → git 提交 + tag → 记 memory → 重复。

---

## 5. 对抗性审查与风险

- 每功能**先定开源参考**，否则视为重复造轮子（反模式，立即纠正）。
- **变异测试**：负空间测试必须红，否则为假绿。
- **扫不到的检查须失败**（`exit≠0`），空扫描"通过"比没检查更危险。
- **git 严禁 `git add -A`**：master 完好文件可能被误删 = 数据丢失（侧信道 `wb-index` 索引脏，绝碰主索引）。
- 前端环境恢复用 `pnpm`，勿手 `cp -r`（引发双 Vue 实例崩溃）。
- 新能力必须接入业务路径，禁止"伪功能 / 空壳残留"。
- **商业化纪律**：B-01~B-06 任一项必须含"可演示最小闭环 + 计量审计"，禁止只写 PPT 式商业计划而不落地代码。
- **对抗性审查实战案例（本轮）**：不只看"功能能跑"，更看"谁能调、调了会怎样"。R17 扫码在路由层可达，却因 `/open` 全组强制 `X-Api-Key` 而让无密钥的 C 端小程序 401 —— 这是"写了没接"的变种（鉴权边界接错）。修复原则：消费者公开验证 vs 集成者密钥写入，必须按受众拆分（奥卡姆剃刀：最小必要鉴权）。
- **伪测试即技术债**：存量 `Home.test.js` / `Trace.test.js` 不挂载组件即 PASS，是"假绿"。真实验证必须 `mount(Component)` 后断言 DOM/行为；CI 加守卫拒绝空测试。

---

## 参考来源（联网调研）

### 技术 / 合规
1. QR 落地页高转化设计 — https://pageloot.com/blog/mobile-qr-code-landing-pages-best-practices
2. 2026 QR 营销最佳实践 — https://www.supertoolsonline.com/blog/qr-code-marketing-best-practices
3. QR 落地页移动转化优化 — https://qrwolf.com/learn/qr-code-landing-page-best-practices
4. DPP 可扫描数据层集成设计 — https://sinnersprojects.com/digital-product-passports-dpp-how-to-integrate-scannable-data-layers-without-ruining-your-design
5. tspclient-go（RFC3161 客户端，Apache-2.0）— https://github.com/notaryproject/tspclient-go
6. Notary Project 发布 tspclient-go v1.0.0 — https://notaryproject.dev/blog/2025/announcing-notation-v1-3
7. RFC3161 TSP Go 包 — https://github.com/robertocromero/timestamp
8. PLACES 塑料 LCA 计算器（Circulate Initiative）— https://www.thecirculateinitiative.org/
9. EcoOptiPack / openLCA 塑料包装评估 — https://www.greendelta.com/
10. RecyQMeter 回收料质量评分（TNO）— https://www.linkedin.com/posts/nela-stafie-89251110_recyqmeter-application-specific-quality-activity-7323589193333370881-q5lc
11. OECD 可持续塑料设计工具与方法 — https://www.oecd.org/en/publications/a-chemicals-perspective-on-designing-with-sustainable-plastics_f2ba8ff3-en/full-report/component-13.html
12. dppvalidator（PyPI / ARTISO，MIT）— https://pypi.org/project/dppvalidator/
13. OpenDPP/opendpp-interop（GitHub 互操作套件）— https://github.com/OpenDPP/opendpp-interop
14. openepcis 组织（GS1 Digital Link / DPP 语义）— https://github.com/openepcis
15. EU DSS（数字签名服务，LGPL）— https://ec.europa.eu/digital-building-blocks/sites/display/DSS
16. Veramo（DID/VC 框架，Apache-2.0）— https://veramo.io/
17. GS1 Sunrise 2027 指南 — https://www.gs1.org/standards/sunrise-2027
18. Capgemini × Heng Hiap 循环经济案例 — https://www.capgemini.com/

### 商业化 / 市场 / UX（本轮新增）
19. Bain & eBay：DPP 提升产品生命周期价值 — https://www.bain.com/insights/
20. Fact.MR：Digital Product Passport 市场 $0.6B→$18.5B CAGR 40.9% — https://www.factmr.com/
21. Morgan Reed Group：DPP 市场 $1.4B→$13.47B CAGR 28.6% — https://morganreed.com/
22. Europe DPP 市场 $450M→$8.5B CAGR 30% / 英国 £3.45B by 2030 — DataNext / pmarketresearch
23. 欧盟中央 DPP 注册表 2026-07 上线 — https://ec.europa.eu/
24. PassportLab DPP 平台（三级合作 / 白标 / 矢量 QR）— https://passportlab.com/
25. Verra 塑料信用 — https://verra.org/
26. Plastics For Change（塑料信用 / 非正规定居回收工人正规化）— https://www.plasticsforchange.org/
27. TOMRA（EPR / 回收基础设施）— https://www.tomra.com/
28. 循环经济回收 App UX 痛点与留存（多源行业博客 / 用户研究综述）
</content>
</invoke>
