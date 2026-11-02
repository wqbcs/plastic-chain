# 塑链 R12 · CO-3 架构设计 + 任务分解

> 文档类型：架构设计（一次性交付，不含实现代码）
> 产出角色：架构师 高见远
> 关联 PRD：`docs/R12-co3-PRD.md`
> 主理人裁决：已拍板 §六 全部 5 项，本文档不再质疑，仅落地。
> 语言：中文

---

## 1. 实现方案 + 框架选型

### 1.1 难点与选型

| 难点 | 选型 / 方案 | 理由 |
|---|---|---|
| 认证主体 + 视频 + 溯源 | **复用现有模型与接口**，零新建平行体系 | 主理人裁决：认证主体复用 `Organization`（type=PROCESSING_SHOP/ENTERPRISE），不新建 Producer；视频存外链 URL；溯源 producer 经 `Product → ProductionBatch.OrgID` 推导。 |
| 后端栈 | Go + Gin + GORM + MySQL；测试用 `glebarez/sqlite` 内存库 | 全部为既有依赖，**零新增第三方依赖**可行。 |
| 防篡改凭证 | 复用 `CertRecord` + `computeCertPayloadHash` 范式（sha256/crypto 标准库） | 仅需把 `SubjectType` 枚举扩展到 `ORG`/`PRODUCER`，复用既有 PayloadHash 算法与 CertNo 生成。 |
| 视频/徽标 URL 合规 | 后端 `net/url` 协议白名单校验（仅 http/https） | 标准库即可，无需第三方；违反则拒绝保存。 |
| 审计日志 | 新建最小表 `organization_cert_audit_logs` | 仓库经 grep `audit`/`OperationLog`/`audit_log` **无现成审计机制**（仅 `dispatch_task.go`、`carbon_service.go` 注释提及），故采用最小专用方案。 |
| 只读核验 API | 复用既有 `/open` 路由组（APIKeyAuth + carbonLimiter） | 与 FE-6/SP-4 开放 API 同一范式，零前端改动、零新依赖。 |

### 1.2 为何「零新依赖」可行

- 哈希：`crypto/sha256` + `encoding/hex` + `encoding/json`（标准库）。
- URL 校验：`net/url`（标准库）。
- 时间统一：`time.FixedZone("UTC+8", 8*3600)`（仓库已有 `service.utc8` 常量，直接复用）。
- 编号/随机：`service.randDigits`（既有，复用）。
- PayloadHash 算法：`service.computeCertPayloadHash`（既有，同包复用其 sha256 范式）。
- 开放只读端点：`middleware.APIKeyAuth` + `carbonLimiter`（既有，直接挂 `/open` 组）。

**结论**：全部能力均落在标准库 + 既有复用资产之上，满足「零新增第三方依赖、严禁 SQL 专属函数（距离/聚合/字符串处理全在 Go）」硬约束。

### 1.3 架构模式

分层：Model → Repository → Service → Handler → Route，与既有代码一致。认证/审计/核验逻辑收敛到 `OrganizationCertService`；溯源聚合收敛到新建 `SourceProductService`，使 `SourceHandler`/`OrganizationHandler` 保持轻薄。

---

## 2. 文件列表及相对路径

> 标注「新增 / 修改」。复用资产已核对，不平行造。

### 2.1 后端 · 新增

| 文件 | 用途 |
|---|---|
| `backend/internal/model/org_cert_audit_log.go` | `OrgCertAuditLog` 模型 + Action 常量（MARK/REVOKE/UPDATE）。认证标记/撤销/变更审计最小表。 |
| `backend/internal/service/org_cert_service.go` | `OrganizationCertService`：UpdateCert（校验+审计+可选生成 CertRecord）/ GetProducerCert / VerifyOrgCert（只读）/ computeProducerCertPayloadHash。复用 `utc8`、`randDigits`、`computeCertPayloadHash` 范式。 |
| `backend/internal/service/org_cert_validator.go` | `validateMediaURL(raw)`：http/https 协议白名单校验，空串放行。 |
| `backend/internal/service/source_product_service.go` | `SourceProductService.GetSourceProduct(code)`：聚合 `product + timeline + producer`（producer 经 Product→ProductionBatch→Org 推导；timeline 由 SourceRecord 在 Go 侧排序）。 |
| `backend/internal/repository/org_cert_audit_log_repository.go` | `OrgCertAuditLogRepository`：Create / ListByOrg(orgID 升序)。 |
| `backend/internal/handler/org_cert_open_handler.go` | `OrgCertOpenHandler.Verify`：只读核验 API，注册到 `/open/org-cert/:org_id`。 |
| `backend/internal/service/org_cert_service_test.go` | 单测：URL 校验、PayloadHash 确定性、审计落库、过期灰态、producer 推导。 |
| `backend/internal/contract_r12/r12_co3_contract_test.go` | 契约/对抗测试：标记→C 端可见、只读 API 不登录可读、PayloadHash 可本地复算。 |

### 2.2 后端 · 修改

| 文件 | 改动点 |
|---|---|
| `backend/internal/model/organization.go` | `Organization` 新增 7 字段：`Certified bool`、`CertType varchar(32)`、`CertNo varchar(64)`、`CertIssuedAt *time.Time`、`CertExpiresAt *time.Time`、`CertLogoURL varchar(255)`、`FactoryTourURL varchar(255)`；新增 `IsExpired()` 方法（灰态口径统一）。 |
| `backend/internal/model/cert_record.go` | `CertRecord` 新增 SubjectType 常量 `CertSubjectOrg="ORG"`、`CertSubjectProducer="PRODUCER"`（扩展 §1.1 既定枚举）。 |
| `backend/internal/repository/production_batch_repository.go` | 新增 `FindByID(id)`（producer 推导需要；复用既有 `*BaseRepository`）。 |
| `backend/internal/handler/source_handler.go` | `GetSource` 改为调用 `SourceProductService`，返回 `{product, timeline, producer}`（符合 PRD 既定契约，见 §8 默认①）。 |
| `backend/internal/handler/organization_handler.go` | `Update` 注入 `orgCertSvc`，识别 cert 字段（certified/cert_type/cert_no/cert_issued_at/cert_expires_at/cert_logo_url/factory_tour_url）并转交 `OrganizationCertService.UpdateCert`；从 `c.Get("admin_id")` 取操作者。 |
| `backend/internal/app/app.go` | ① 装配新 repo/service/handler；② 注册 `open.GET("/org-cert/:org_id", orgCertOpenHandler.Verify)`；③ 在既有 AutoMigrate 列表追加 `OrgCertAuditLog`（Organization 新列随既有 AutoMigrate 自动加列）。 |

### 2.3 前端 · 修改

| 文件 | 改动点 |
|---|---|
| `frontend-mini-program/src/pages/Trace.vue` | 在 `product-info-card` 与 `timeline-section` 之间插入「生产者认证区」：徽标卡（logo + 「已认证生产者 · {CertType}」+「查看认证」入口）、视频卡（P1，URL 为空隐藏、非法静默降级）、认证详情页（P1，字段 + 审计时间线）。数据来自 `api.getSourceProduct` 响应的 `producer` 字段。 |
| `frontend-mini-component/src/views/OrganizationManage.vue` | 抽屉表单扩展「生产者认证」分区（仅 `type∈{PROCESSING_SHOP, ENTERPRISE}` 显示）：开关 Certified、下拉 CertType(RCS/GRS/企业自查/ESG)、输入 CertNo、日期 CertIssuedAt/CertExpiresAt、输入 CertLogoURL、输入 FactoryTourURL(P1)；`openEdit` 回填、提交复用 `updateOrganization`。 |
| `frontend-mini-component/src/api/organization.js` | 仅补充 cert 字段注释（函数已透传 payload，无逻辑改动）。 |

---

## 3. 数据结构和接口（类图见 `docs/R12-co3-class-diagram.mermaid`）

类图已单列文件，要点如下：

- **Organization 扩展**：`Certified/CertType/CertNo/CertIssuedAt/CertExpiresAt/CertLogoURL/FacTourURL`；`IsExpired()` 统一灰态口径。
- **CertRecord 扩展**：`SubjectType ∈ {USER, TEAM, ORG, PRODUCER}`；P2 以 `SubjectType=PRODUCER, SubjectID=OrgID` 生成生产者认证凭证，`PayloadHash=sha256(canonical payload)`，`VerifyUrl=/api/v1/open/org-cert/:org_id`。
- **新增 OrgCertAuditLog**：`OrgID / OperatorID / Action / BeforeJSON / AfterJSON / CreatedAt`。
- **只读核验响应 `OrgCertVerifyResp`**：`Certified, CertType, CertNo, PayloadHash, VerifyUrl, AuditSummary[]`；不登录可读。
- **溯源响应 `SourceProductView`**：`Product product; SourceRecord[] timeline; ProducerView producer`。`ProducerView` 含 `name/certified/cert_type/cert_no/cert_logo_url/cert_expires_at/factory_tour_url/is_expired`。
- **producer 推导**：`Product.ProductionBatchID → ProductionBatch.OrgID → Organization`（Go 侧两次查询，无 SQL join/聚合）。

---

## 4. 程序调用流程（时序图见 `docs/R12-co3-sequence-diagram.mermaid`）

时序图已单列文件，覆盖三条主链路：

1. **① 后台标记认证**：`OrganizationHandler.Update` → `OrganizationCertService.UpdateCert`（取 before 快照 → `validateMediaURL` → 类型白名单 → `orgRepo.Update` 写认证列 → `auditRepo.Create` → P2 可选 `certRepo.Upsert`）。即时生效。
2. **② C 端溯源页加载**：`Trace.vue → api.getSourceProduct → SourceHandler → SourceProductService`（Product + timeline + producer 推导）→ 前端渲染徽标/视频/详情。
3. **③ 第三方只读核验 API**：`OrgCertOpenHandler.Verify`（APIKeyAuth，不登录）→ `OrganizationCertService.VerifyOrgCert`（组装只读响应，含 PayloadHash 供复算 + 审计摘要）。

---

## 5. 任务列表（T1..T8，有序 + 依赖 + P0/P1/P2）

> 顺序遵循主理人指定：模型迁移 → repository/service → handler/路由（含只读 API）→ C 端 → 后台 → 单测 → 契约/对抗测试。

| 任务 | 名称 | 来源文件 | 依赖 | 优先级 |
|---|---|---|---|---|
| **T1** | 后端模型迁移 | `model/organization.go`（+7 字段+IsExpired）、`model/cert_record.go`（ORG/PRODUCER 常量）、`model/org_cert_audit_log.go`（新）、`app.go`（AutoMigrate 追加） | 无 | P0（含 P1/P2 列同迁） |
| **T2** | 后端 repository 层 | `repository/production_batch_repository.go`（FindByID）、`repository/org_cert_audit_log_repository.go`（新） | T1 | P0/P1/P2 |
| **T3** | 后端 service 层 | `service/org_cert_validator.go`（新）、`service/org_cert_service.go`（新，含 UpdateCert/GetProducerCert/VerifyOrgCert/computeProducerCertPayloadHash）、`service/source_product_service.go`（新） | T1, T2 | P0/P1/P2 |
| **T4** | 后端 handler / 路由（含只读 API） | `handler/source_handler.go`（GetSource 聚合）、`handler/organization_handler.go`（Update 接 cert 字段）、`handler/org_cert_open_handler.go`（新，Verify）、`app.go`（注入+注册 `/open/org-cert/:org_id`） | T2, T3 | P0/P1/P2 |
| **T5** | C 端 Trace.vue 改造 | `frontend-mini-program/src/pages/Trace.vue` | T4 | P0/P1 |
| **T6** | 后台 OrganizationManage 抽屉扩展 | `frontend-mini-component/src/views/OrganizationManage.vue`、`frontend-mini-component/src/api/organization.js` | T4 | P0/P1 |
| **T7** | 单元测试 | `service/org_cert_service_test.go`（新） | T3 | P0 |
| **T8** | 契约 / 对抗测试 | `contract_r12/r12_co3_contract_test.go`（新） | T4, T5, T6 | P0/P2 |

**依赖图**：`T1 → T2 → T3 → T4 → {T5, T6}`；`T3 → T7`；`{T4,T5,T6} → T8`。

---

## 6. 依赖包列表

**零新增第三方依赖。** 全部复用既有：

- 后端运行时：gin、gorm、gorm MySQL 驱动（既有）。
- 后端测试：`glebarez/sqlite`（既有，内存库）。
- 标准库：`crypto/sha256`、`encoding/hex`、`encoding/json`、`net/url`、`time`、`strings`。
- 既有复用资产：`service.utc8`、`service.randDigits`、`service.computeCertPayloadHash`（范式）、`middleware.APIKeyAuth`、`carbonLimiter`、`pkg/errcode`（ErrOrgNotFound/ErrCertNotFound/ErrInvalidParam 等）。
- 前端：沿用既有 Vant4 / Element Plus / Vue3，无新包。

---

## 7. 共享知识（跨文件约定）

1. **URL 白名单校验函数位置**：`service.validateMediaURL(raw string) error`（`org_cert_validator.go`）。空串放行（=无视频/无徽标）；非空时 `net/url.Parse` 后仅允许 `Scheme ∈ {http, https}`，否则返回 `errcode.ErrInvalidParam`。`CertLogoURL` 与 `FactoryTourURL` 均经此校验。
2. **PayloadHash canonical payload 字段顺序（P2，固定不可改）**：
   ```json
   {"subject_type":"PRODUCER","subject_id":<org_id>,"cert_type":<CertType>,"cert_no":<CertNo>,"certified":true,"cert_issued_at":"<RFC3339 UTC+8>","cert_expires_at":"<RFC3339 UTC+8 或 \"\">"}
   ```
   由 `computeProducerCertPayloadHash` 以 `json.Marshal`（字段顺序即 struct 定义顺序）→ `sha256.Sum256` → `hex.EncodeToString` 生成。第三方可用同口径本地复算比对 `payload_hash`。
3. **producer 推导路径（Go 侧，无 SQL join/聚合）**：`Product.ProductionBatchID` → `ProductionBatchRepository.FindByID` 取 `OrgID` → `OrganizationRepository.FindByID` 取 producer 视图。C 端与只读 API 共用同一路径。
4. **徽标过期灰态判断口径（C 端与服务端统一）**：`Organization.IsExpired()` = `Certified && CertExpiresAt != nil && CertExpiresAt.Before(今日 UTC+8 零时)`。前端按 `producer.is_expired` 渲染灰态「已过期」，**不自动改库**（主理人裁决④）。
5. **审计日志字段**：`OrgCertAuditLog{OrgID, OperatorID, Action∈{MARK,REVOKE,UPDATE}, BeforeJSON, AfterJSON, CreatedAt}`；`BeforeJSON/AfterJSON` 为认证字段快照（便于审计时间线展示变更前后值）。操作者取自 `c.Get("admin_id")`。
6. **时间统一 UTC+8**：所有日期/时间以 `service.utc8` 格式化（RFC3339）；`CertIssuedAt/CertExpiresAt` 为 date 语义，存 `*time.Time`，前端按日期字符串展示。
7. **只读 API 边界**：`/open/org-cert/:org_id` 走 `APIKeyAuth + carbonLimiter`，**不登录可读**；写操作（标记/撤销）仅 `/admin/organizations/:id`（MAdminAuth）暴露，绝不经由开放端点。
8. **SourceRecord.ChainTxHash 本迭代保持占位**：主理人裁决⑤——不写真实链上哈希，不影响主流程；P2-2 暂不在 `UpdateCert` 中写入。

---

## 8. 待明确事项（无未决开放问题；以下为架构师默认决策）

> 主理人已拍板 §六 全部 5 项。下列为本人在核对代码/PRD 不一致处给出的默认决策，均标注「架构师默认」，不反问。

1. **【架构师默认】`GetSource` 现状与契约不符**：当前 `SourceHandler.GetSource` 仅返回 `{product}`，未返回 PRD 既定的 `timeline`；而 `Trace.vue` 已消费 `traceResult.timeline`。→ 默认 CO-3 一并补齐 `timeline` 聚合（SourceRecord 按 `created_at` 升序、Go 侧构建），使接口符合 `{product, timeline, producer}` 契约，避免 C 端时间轴空白。
2. **【架构师默认】无现成审计机制**：grep `audit`/`OperationLog`/`audit_log` 仅命中 `dispatch_task.go` 与 `carbon_service.go` 的注释，无独立表。→ 默认新建最小专用表 `organization_cert_audit_logs`，仅承载认证标记/撤销/变更审计，不做通用审计框架（避免过度设计）。
3. **【架构师默认】标记校验口径**：`Certified=true` 时必填 `CertType` 与 `CertNo`；`CertIssuedAt/CertExpiresAt` 可为空（date）；`CertLogoURL/FactoryTourURL` 为空时对应 UI 隐藏、后端放行。
4. **【架构师默认】撤销语义**：撤销 = `Certified=false`，**保留** `CertType/CertNo` 历史值（供审计时间线展示前后值），并写 `Action=REVOKE` 审计；不删除 `CertRecord`（保留防篡改凭证）。
5. **【架构师默认】认证主体类型白名单**：仅 `type∈{PROCESSING_SHOP, ENTERPRISE}` 可标记认证；后台仅对这两类显示认证表单；`OrganizationCertService.UpdateCert` 对其它 type 返回 `ErrInvalidParam`。
6. **【架构师默认】CertRecord(PRODUCER) 生成时机与幂等**：仅在 `Certified=true` 时生成/更新一条 `subject_type=PRODUCER` 凭证（已存在则更新 `PayloadHash` 与字段，不重复签发）；撤销时不删记录。
7. **【架构师默认】只读 API 返回组织名**：生产者名属公开 ESG 背书、非 PII，默认返回 `name`；`VerifyUrl` 指向 `/api/v1/open/org-cert/:org_id`；不返回除 PayloadHash 外的敏感字段。

---

## 9. 架构要点摘要（交付给主理人）

**文件清单（新增 8 / 修改 9）**
- 后端新增：`model/org_cert_audit_log.go`、`service/org_cert_service.go`、`service/org_cert_validator.go`、`service/source_product_service.go`、`repository/org_cert_audit_log_repository.go`、`handler/org_cert_open_handler.go`、`service/org_cert_service_test.go`、`contract_r12/r12_co3_contract_test.go`。
- 后端修改：`model/organization.go`（+7 字段+IsExpired）、`model/cert_record.go`（ORG/PRODUCER 常量）、`repository/production_batch_repository.go`（FindByID）、`handler/source_handler.go`（聚合响应）、`handler/organization_handler.go`（接 cert 字段）、`app.go`（装配+路由+AutoMigrate）。
- 前端修改：`frontend-mini-program/src/pages/Trace.vue`、`frontend-mini-component/src/views/OrganizationManage.vue`、`frontend-mini-component/src/api/organization.js`。

**任务顺序**：T1 模型迁移 → T2 repository → T3 service → T4 handler/路由(含只读 API) → T5 C 端 Trace.vue → T6 后台抽屉 → T7 单测 → T8 契约/对抗测试。依赖链：`T1→T2→T3→T4→{T5,T6}`、`T3→T7`、`{T4,T5,T6}→T8`。

**零新增依赖**：全部能力落在标准库 + 既有复用（utc8/randDigits/computeCertPayloadHash/APIKeyAuth/carbonLimiter/errcode），满足硬约束。

**架构师默认决策（7 条，详见 §8）**：① 补齐 timeline 聚合 ② 新建最小审计表 ③ 标记必填 CertType/CertNo ④ 撤销保留历史值+REVOKE 审计 ⑤ 仅 PROCESSING_SHOP/ENTERPRISE 可认证 ⑥ CertRecord(PRODUCER) 幂等生成 ⑦ 只读 API 返回组织名。

**共享约定要点**：URL 白名单校验在 `service.validateMediaURL`；PayloadHash canonical 字段顺序固定（§7.2）；producer 经 Product→ProductionBatch→Org 推导（Go 侧）；过期灰态统一 `IsExpired()` 且不自动改库；ChainTxHash 本迭代保持占位不上链。
