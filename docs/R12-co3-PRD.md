# 塑链 R12 · CO-3 溯源生产者认证 + 工厂参观视频 — 简单 PRD

> 文档类型：简单 PRD（产品目标 + 用户故事 + 需求池 P0/P1/P2 + UI 设计稿 + 待确认问题）
> 产出角色：产品经理 许清楚
> 关联迭代：R12 后续批次（CO-3），优先级 P2（研究文档原定），本 PRD 建议按 M 工作量推进
> 语言：中文

---

## 一、现状对齐（务必复用，不新建平行体系）

### 1.1 后端模型（已核查，文件:行号）

| 模型 | 位置 | 关键字段 | 与 CO-3 的关系 |
|---|---|---|---|
| `SourceRecord` | `backend/internal/model/models.go`（`type SourceRecord struct`） | `ID, ProductID, Stage, StageData(json), Operator, ChainTxHash(varchar66), Verified, CreatedAt` | 无 producer/material/weight 直存列；producer 经 `ProductID → Product → ProductionBatch.OrgID` 推导。`ChainTxHash` 为链上存证占位，**P2 认证锚定可复用**。 |
| `Organization` | `backend/internal/model/organization.go`（L1–L18） | `ID, Name, Type(SCHOOL/ORG/ENTERPRISE/COMMUNITY/GOVERNMENT/PROCESSING_SHOP), Status(ACTIVE/INACTIVE), CreatedAt, UpdatedAt` | **producer 主体 = Organization（type 含 PROCESSING_SHOP / ENTERPRISE）**。当前无任何认证/视频字段 → 需扩展。 |
| `ProductionBatch` | `backend/internal/model/production_batch.go`（L10–L32） | `OrgID`（加工坊组织）、`SourceRecordID`、`MaterialType`、`InputKg/OutputKg`、`TraceCode` 等 | producer 维度 = `OrgID`。认证可挂在 Org 上，随批次/溯源码透出。 |
| `Product` | `backend/internal/model/models.go`（`type Product struct`） | `ProductionBatchID, MaterialType, WeightKg, CarbonReductionKg, …` | producer 链：`Product → ProductionBatch → Org`。 |
| `CertRecord` | `backend/internal/model/cert_record.go`（L9–L23） | `CertNo, SubjectType(USER/TEAM), SubjectID, SubjectName, CarbonKg, SourceRef, PayloadHash(sha256 防篡改), VerifyUrl, IssuedBy, IssuedAt` | **P2 可扩展 `SubjectType` 至 ORG/PRODUCER 复用为「生产者认证凭证」**，`PayloadHash` 提供防篡改，`VerifyUrl` 提供核验入口。 |

> 核查结论：仓库内不存在 `producer / factory / 认证 / certified / factory_video / tour_video` 等字段（grep 仅命中 `gamification_service.go` 一处无关注释）。CO-3 为净新增特性，**认证主体复用 `Organization`，不新增 Producer 实体**。

### 1.2 C 端溯源页（已核查）

- 位置：`frontend-mini-program/src/pages/Trace.vue`
- 现有结构：顶部扫码/输入 → `api.getSourceProduct(code)` 返回 `product` + `timeline` → `product-info-card`（名称 + `badge_level` 等级徽标 + stats：循环次数/重量/材质/减排量）→ `timeline-section`（流转时间轴）→ 操作按钮。
- 现状：无 producer/认证展示、无视频卡。**认证徽标 + 视频卡挂在 product-info-card 与时间轴之间**即可（见 §四）。

### 1.3 管理后台（已核查）

- `frontend-mini-component/src/views/OrganizationManage.vue`：组织 CRUD，抽屉表单仅含 `name/type/status`（L52–L77）。**「生产者认证」标记表单可在此抽屉扩展**（type 含 PROCESSING_SHOP/ENTERPRISE 时显示认证区）。
- `frontend-mini-component/src/views/ProcessingShopManage.vue`：批次协作（分配/推进/成品录入），按 Org 维度。
- API 范式：`frontend-mini-component/src/api/organization.js`、`processingShop.js`（list/create/update/delete 风格，建议沿用 `updateOrganization` 承载认证标记）。

---

## 二、开源参考与借鉴（已联网核实，不凭空设计）

1. **chain-badger**（https://github.com/ruthlessfish/chain-badger）
   - 可验证成就徽章：ERC-1155 + **Soulbound 选项（不可转让 = 身份绑定）** + EIP-712 后端签名领取 + `hasClaimed` 防重放。
   - 借鉴：①「企业认证」定位为 **Soulbound 式身份徽标**（绑定到具体 Organization，不可转让）；②标记/核验需后端权限 + 防重放（开关幂等）；③徽标组件化展示（BadgeCard 范式）。

2. **Hedera Guardian**（https://hedera.com/product/sustainability-studio，开源 ESG dMRV）
   - policy-as-code + **Verifiable Credentials** + **TrustChain 审计追踪**（每一步上链不可篡改）+ 角色审批流（Standard Registry 发布策略、验证人审批）。
   - 借鉴：①生产者认证 = 一种轻量 **policy-as-code 审批流**（运营标记即「签发凭证」）；②认证锚定复用 `SourceRecord.ChainTxHash` / `CertRecord.PayloadHash`，实现 tamper-proof 审计追踪。

3. **UNDP National Carbon Registry**（https://github.com/undp/undp-national-carbon-registry，开源 DPG）
   - 开源 MRV + **activity timeline 审计追踪** + **Open RESTful API 只读暴露**供第三方核验。
   - 借鉴：①认证详情页呈现「认证活动时间线 / 审计追踪」增强透明；②P2 阶段通过 **API 只读暴露** `verify_url` / `payload_hash` / 认证状态，对齐其 Open API 范式，支撑校园/企业 ESG 外部核验。

---

## 三、产品目标与用户故事

### 3.1 产品目标（一句话）
**在 C 端溯源页为加工坊/企业生产者提供「可验证认证徽标 + 工厂参观视频」，以最低成本增强全链路信任，支撑校园/企业 ESG 场景的可验证背书。**

### 3.2 量化价值（3 条）
1. **信任可见度**：溯源页认证徽标露出覆盖率 ≥ 80%（已认证组织在其全部在链成品溯源页展示徽标）。
2. **参与转化**：带「工厂参观视频」的溯源页平均停留时长较无视频基线 **+30%**（埋点对比）。
3. **运营效率**：生产者认证由运营在后台单次标记、即时生效，**标记到 C 端可见时延 ≤ 1 分钟**，零开发介入。

### 3.3 用户故事（三类视角）
- **C 端查看者（普通用户/ESG 审计方）**：As a 溯源查看者，I want 在扫码看到成品时同时看到生产者的「企业认证徽标」并可点开看「工厂参观视频」，so that 我能确认这家工厂真实可信、减少漂绿疑虑。
- **生产者 / 企业运营**：As a 加工坊/企业运营，I want 我的组织在被平台认证后，徽标自动出现在所有我方产品的溯源页，so that 我的ESG 背书能被终端用户与合作伙伴看到，提升品牌信任。
- **平台运营**：As a 平台运营，I want 在后台对 Organization 一键标记「生产者认证」并填写认证类型/编号与视频链接，so that 我能以极低人力成本维护可信生产者名录，且标记可审计、可撤销。

---

## 四、需求池（P0 / P1 / P2，每条含验收标准）

### P0 — 认证徽标展示 + 后台标记开关（Must have）
**后端**
- P0-1 扩展 `Organization` 模型（复用，不新建表）：新增 `Certified bool`（默认 false）、`CertType varchar(32)`（如 RCS/GRS/企业自查/ESG）、`CertNo varchar(64)`、`CertIssuedAt date`、`CertExpiresAt *date`、`CertLogoURL varchar(255)`。
- P0-2 后台 `updateOrganization` 支持设置上述字段（运营标记即生效；撤销=置 `Certified=false`）；标记操作写审计日志（谁、何时、旧值→新值）。

**C 端**
- P0-3 溯源接口 `getSourceProduct` 返回中补充生产者信息：`producer`（名称 + `Certified` + `CertType` + `CertLogoURL`），经 `Product → ProductionBatch.OrgID` 推导。
- P0-4 溯源页（`Trace.vue`）product-info-card 下方展示「企业认证」徽标（已认证时显示 logo + 文案「已认证生产者 · {CertType}」；未认证不显示）。

**验收标准（P0）**
- AC1：运营在 `OrganizationManage` 抽屉对任一 `PROCESSING_SHOP`/`ENTERPRISE` 组织勾选「认证」并保存后，该组织 `Certified=true` 且字段入库。
- AC2：该组织名下任一在链成品（经 `ProductionBatch.OrgID` 关联）溯源页均出现认证徽标；非认证组织不显示。
- AC3：撤销认证后，C 端徽标在 ≤ 1 分钟内消失（缓存刷新）。
- AC4：标记/撤销操作在审计日志可查（操作者、时间、变更前后值）。

### P1 — 工厂参观视频嵌入 + 认证详情页（Should have）
**后端**
- P1-1 `Organization` 新增 `FactoryTourURL varchar(255)`（外链或对象存储 URL），与 P0 认证字段同表单维护。

**C 端**
- P1-2 溯源页在认证徽标下方增加「工厂参观」视频卡（封面图 + 标题 + 点击全屏播放；支持外链 H5/视频 URL）。
- P1-3 新增「认证详情」入口（点徽标或「查看认证」）：展示认证类型、编号、签发/到期日、活动审计时间线（标记/续期/撤销记录）。

**验收标准（P1）**
- AC1：运营填入 `FactoryTourURL` 并保存后，对应溯源页视频卡可正常加载播放（外链或对象存储均可）。
- AC2：点「查看认证」进入详情页，认证字段与审计时间线完整、准确，时间与审计日志一致。
- AC3：视频 URL 为空时，视频卡隐藏且不报错；URL 非法时 C 端静默降级（不阻塞溯源主流程）。

### P2 — 认证链上锚定（复用 SourceRecord/CertRecord）+ API 只读暴露（Nice to have）
**后端**
- P2-1 复用 `CertRecord`：扩展 `SubjectType` 枚举至 `ORG`/`PRODUCER`，以 Organization 为 `SubjectID` 生成「生产者认证凭证」，`PayloadHash=sha256(canonical payload)` 防篡改，`VerifyUrl` 指向只读核验端点。
- P2-2 认证标记时，将凭证摘要写入关联的 `SourceRecord.ChainTxHash`（占位→真实存证哈希，待链上能力就绪）；未就绪时保留占位、不阻塞。
- P2-3 开放**只读**核验 API：返回 `Certified`、`CertType`、`CertNo`、`PayloadHash`、`VerifyUrl`、审计摘要，供第三方/ESG 审计方调用（对齐 UNDP Open API 范式）。

**验收标准（P2）**
- AC1：标记认证后生成 `CertRecord(SubjectType=PRODUCER)`，其 `PayloadHash` 与组织认证字段一致、可本地复算验证。
- AC2：只读 API 能在不登录情况下返回认证状态与 `payload_hash`；写操作（标记/撤销）不通过该 API 暴露。
- AC3：链上能力就绪时，`SourceRecord.ChainTxHash` 写入真实哈希且与 `CertRecord` 摘要对应；未就绪时降级为占位且不报错。

---

## 五、UI 设计稿描述（不写代码，仅描述布局）

### 5.1 C 端溯源页（`Trace.vue`）
- **位置**：在现有 `product-info-card`（产品名 + 等级徽标 + 四宫格 stats）之下、 `timeline-section`（流转时间轴）之上，插入「生产者认证区」。
- **认证徽标卡**：左侧圆形/方形认证 logo（`CertLogoURL`），右侧两行文案——主行「✅ 已认证生产者」，副行「{CertType} · 认证编号 {CertNo}」；右侧箭头「查看认证」进入 P1 详情页。未认证组织整块不渲染。
- **工厂参观视频卡（P1）**：认证区下方一行视频卡——16:9 封面 + 播放角标 + 标题「走进工厂 · 实地探访」；点击拉起全屏播放器（H5 `<video>` 或外链 Webview）。URL 为空则隐藏。
- **认证详情页（P1）**：独立页/弹层，顶部组织名 + 认证状态，中部字段列表（类型/编号/签发/到期），底部「认证活动审计时间线」（标记/续期/撤销节点 + 时间 + 操作人）。

### 5.2 管理后台「生产者认证」标记表单（`OrganizationManage.vue` 抽屉内扩展）
- **触发**：抽屉编辑 `type ∈ {PROCESSING_SHOP, ENTERPRISE}` 的组织时，表单底部展开「生产者认证」分区（学校/社区/政府类型不显示）。
- **字段**（Element Plus 控件）：
  - 开关「生产者认证」（`Certified`，默认关）
  - 选择「认证类型」（`CertType`：RCS / GRS / 企业自查 / ESG，下拉）
  - 输入「认证编号」（`CertNo`）
  - 日期「签发日 / 到期日」（`CertIssuedAt` / `CertExpiresAt`）
  - 输入「认证徽标图 URL」（`CertLogoURL`）
  - 输入「工厂参观视频 URL」（`FactoryTourURL`，P1）
- **交互**：保存即调用 `updateOrganization` 持久化并写审计日志；到期日早于今天时徽标展示「已过期」灰态（可选增强）。

---

## 六、待确认问题（≤5 个）

1. **认证主体**：确认为 `Organization`（type=PROCESSING_SHOP/ENTERPRISE）复用，不新增 `Producer` 实体？还是某些场景需把「品牌方/委托方」与「实际加工坊」区分（双主体）？
2. **视频存储**：`FactoryTourURL` 存**外链**（B 站/腾讯视频）还是平台**对象存储**直链？涉及带宽/合规与后台上传组件工作量。
3. **审核流**：标记是否需**二级审核**（运营提交 → 主管审批生效），还是运营单点标记即时生效？（影响 P0 工作量与审计设计）
4. **认证生命周期**：是否需要**到期提醒/自动失效**（到期日驱动徽标灰态 + 运营待办），还是仅手动撤销？
5. **P2 链上锚定范围**：本迭代是否仅做 `CertRecord` 复用 + 只读 API（P2 全做），还是先把 `SourceRecord.ChainTxHash` 真实上链也纳入（依赖链上能力就绪度）？

---

*© 塑链项目团队 · CO-3 简单 PRD（产品视角），不含实现代码。复用约束：后端零新增第三方依赖、严禁 SQL 专属函数；前端沿用现有 Vant4 / Element Plus 范式。*
