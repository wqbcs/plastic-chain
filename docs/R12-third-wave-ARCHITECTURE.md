# 塑链 · R12 第三波第一批架构设计（FE-2 / FE-5 / OP-2）

> 文档类型：系统架构设计 + 任务分解（Architecture + Task Breakdown）
> 负责人：高见远（Architect / software-architect）
> 分支：`feat/r12-third-wave`
> 上游：PRD `docs/R12-third-wave-PRD.md`（许清楚）· 调研 `docs/R12-improvement-research.md`
> 配套图：类图 `docs/R12-third-wave-class-diagram.mermaid` · 时序图 `docs/R12-third-wave-sequence-diagram.mermaid`

---

## §0 设计决策（含 5 项待确认问题的裁决）

主理人对 PRD「§6 待确认问题」的 5 项裁决，本架构**直接采用**，不再反问：

| # | 待确认问题 | 裁决 | 架构落地 |
|---|-----------|------|---------|
| 1 | 加工坊 subtype 实现 | 在 `Organization.Type`(varchar16) 新增枚举值 `PROCESSING_SHOP`，**不另建 ProcessingShop 表**，复用 Organization，以 `type` 区分 | 仅扩展枚举常量 `OrgTypeProcessingShop = "PROCESSING_SHOP"`；数据隔离 = 后台按 `type=PROCESSING_SHOP` + 本厂 `org_id` 过滤 |
| 2 | FE-5 证书导出格式 | 受「零新依赖」约束，后端只生成并持久化 DB 凭证记录 `CertRecord`（含 `cert_no`/`payload_hash`/`verify_url`），返回前端；前端 `CertificateView.vue` 用 **canvas 绘制 + 保存图片**，不引入服务端 PDF 库 | `CertRecord` 新表；`CertificateView.vue` 用内置 canvas API |
| 3 | 碳普惠接口鉴权 | API Key 方案：请求头 `X-Api-Key`，合法值存 `SysConfig(carbon.wellbeing.api_key)`，middleware 校验；接口**只读**（聚合视图，不暴露原始表、不写） | 新增 `APIKeyAuth` middleware；新增只读组 `GET /api/v1/carbon/public`；与后续 FE-6/SP-4 开放 API 同源 |
| 4 | 成品计量字段 | `ProductionBatch` 同时持 `input_kg`(原料重量) 与 `output_kg`(再生颗粒重量)，**双字段不合并** | 见 §2 `ProductionBatch` 字段表 |
| 5 | OP-2 覆盖范围 | 仅覆盖 **HTTP 请求层**（错误态/空态/重试/离线提示 + 请求封装增强）；WebSocket 断连复用既有 `src/utils/ws.js` 重连逻辑，本批不重写 | OP-2 组件 + `src/utils/request.js` 增强；不动 `ws.js` |

**全局性硬约束（来自 PRD §0）**
- 复用既有模型 `CarbonAccount` / `RecyclingOrder` / `SourceRecord`（溯源链），不新建存证主表。
- **零新后端依赖**；前端仅用既有 Vant（C 端）/ Element Plus（后台）+ 内置 canvas API，**不引新包**。
- sqlite 内存库可移植：所有字段/索引兼容 sqlite 与 MySQL 双方言（decimal / varchar / uniqueIndex 均兼容）。
- 时间统一 **UTC+8**；API 响应信封统一 `{code, message, data}`。

---

## §1 实现方案 + 框架选型

### 1.1 技术栈（沿用既有，零新增）
- **后端**：Go + Gin + GORM（MySQL/sqlite 双方言），分层架构 `handler → service → repository → model`，与现有代码完全一致（参考 `organization_handler.go` / `organization_repository.go` / `gamification_service.go`）。
- **C 端前端**：Vue3 + Vant 微信小程序（`frontend-mini-program/`），请求层复用 `src/api/index.js`（自动带 token + 401 单飞刷新）。
- **后台前端**：Vue3 + Element Plus（`frontend-mini-component/`），请求层 `src/api/index.js` + `src/utils/envelope.js`。

### 1.2 关键技术决策
1. **加工坊 = Organization 视角**：不新建表，避免跨表 Join 与数据冗余；`ProductionBatch.OrgID` 外键指向 `organizations.id`（该行 `type=PROCESSING_SHOP`）。
2. **状态机显式化**：`ProductionBatch` 状态流转用 service 层 `allowedTransitions` 映射表强制 `PENDING→PRODUCING→DONE→SHIPPED` 仅前向，每步写 `operator_id` + `updated_at`（US-1 验收）。
3. **团队碳口径唯一源**：TEAM 证书的减排量**复用** `TeamRepository.AggregateForTeams(metric=carbon, scope=all)`，与团队榜同一口径，杜绝双口径（参见 `team_repository.go` `OrgAggRows`/`TeamAggRows`）。
4. **凭证防篡改（本地 DB）**：`payload_hash = sha256(canonical(payload))` 落库，`verify_url` 指向本地查询；**不上链**（满足 PRD 非目标「不接入真实区块链」）。
5. **SysConfig 热配置**：加工坊操作员工厂绑定（`shop.operator.<userID>`）与 API Key（`carbon.wellbeing.api_key`）均走 SysConfig，延续 gamification/team-season 既有范式，缺失回退默认、绝不 panic。
6. **API Key 只读组**：`/api/v1/carbon/public` 独立于 JWT 鉴权组，仅本组挂 `APIKeyAuth`；默认建议叠加 `middleware.RateLimit` 防刷（见 §7）。
7. **OP-2 统一组件**：错误/空态/离线/重试四态抽为通用组件，统一触发「请求失败自动重试 + 离线检测」的 `src/utils/request.js`；复用既有 `EmptyState.vue`（增强而非重建），与既有 `ErrorBoundary.vue` 职责划清（见 §7）。

---

## §2 数据模型 / 接口（含字段表）

### 2.1 新增模型（GORM）

#### 2.1.1 `ProductionBatch`（新表 `production_batches`）
```go
type ProductionBatch struct {
    ID               uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    BatchNo          string    `gorm:"column:batch_no;type:varchar(32);not null;uniqueIndex" json:"batch_no"` // PB-{YYYYMMDD}-{rand6}
    OrgID            uint64    `gorm:"column:org_id;type:bigint unsigned;not null;index" json:"org_id"`        // 加工坊 Organization(id)
    RecyclingOrderID uint64    `gorm:"column:recycling_order_id;type:bigint unsigned;index" json:"recycling_order_id"` // 可空，分配来源
    SourceRecordID   uint64    `gorm:"column:source_record_id;type:bigint unsigned;index" json:"source_record_id"`   // 原料批次溯源节点(复用 SourceRecord)
    MaterialType     string    `gorm:"column:material_type;type:varchar(16);not null" json:"material_type"`
    InputKg          float64   `gorm:"column:input_kg;type:decimal(10,2);not null;default:0" json:"input_kg"`   // 原料重量
    OutputKg         float64   `gorm:"column:output_kg;type:decimal(10,2);not null;default:0" json:"output_kg"` // 再生颗粒重量
    ProductName      string    `gorm:"column:product_name;type:varchar(100);not null;default:''" json:"product_name"`
    OperatorID       uint64    `gorm:"column:operator_id;type:bigint unsigned" json:"operator_id"`
    Status           string    `gorm:"column:status;type:varchar(16);not null;default:'PENDING';index" json:"status"` // PENDING/PRODUCING/DONE/SHIPPED
    TraceCode        string    `gorm:"column:trace_code;type:varchar(20);uniqueIndex" json:"trace_code"` // 成品溯源码(R9)，DONE 时生成
    Remark           string    `gorm:"column:remark;type:varchar(255);default:''" json:"remark"`
    CreatedAt        time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
    UpdatedAt        time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}
func (ProductionBatch) TableName() string { return "production_batches" }
```
**状态机常量**（service 层）：
```go
const (
    BatchPending    = "PENDING"
    BatchProducing  = "PRODUCING"
    BatchDone       = "DONE"
    BatchShipped    = "SHIPPED"
)
// allowedTransitions: PENDING→PRODUCING→DONE→SHIPPED（仅前向）
```

#### 2.1.2 `CertRecord`（新表 `cert_records`）
```go
type CertRecord struct {
    ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    CertNo      string    `gorm:"column:cert_no;type:varchar(32);not null;uniqueIndex" json:"cert_no"` // CERT-{YYYYMMDD}-{rand6}
    SubjectType string    `gorm:"column:subject_type;type:varchar(16);not null" json:"subject_type"`   // USER / TEAM
    SubjectID   uint64    `gorm:"column:subject_id;type:bigint unsigned;not null;index" json:"subject_id"`
    SubjectName string    `gorm:"column:subject_name;type:varchar(100);not null;default:''" json:"subject_name"`
    CarbonKg    float64   `gorm:"column:carbon_kg;type:decimal(10,2);not null;default:0" json:"carbon_kg"`
    SourceRef   string    `gorm:"column:source_ref;type:varchar(255);default:''" json:"source_ref"`     // 关联存证引用(摘要)
    PayloadHash string    `gorm:"column:payload_hash;type:varchar(66);not null" json:"payload_hash"`    // sha256 防篡改
    VerifyUrl   string    `gorm:"column:verify_url;type:varchar(255);not null" json:"verify_url"`
    IssuedBy    uint64    `gorm:"column:issued_by;type:bigint unsigned" json:"issued_by"`
    IssuedAt    time.Time `gorm:"column:issued_at;not null" json:"issued_at"`
    CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
    UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}
func (CertRecord) TableName() string { return "cert_records" }
```
索引：`UNIQUE(cert_no)`、`INDEX(subject_type, subject_id)`。

#### 2.1.3 `Organization`（扩展，无新表）
仅新增枚举常量，无 schema 变更（`Type` 已是 `varchar(16)`，容纳 `PROCESSING_SHOP`）：
```go
const (
    OrgTypeSchool        = "SCHOOL"
    OrgTypeOrg           = "ORG"
    OrgTypeEnterprise    = "ENTERPRISE"
    OrgTypeCommunity     = "COMMUNITY"
    OrgTypeGovernment    = "GOVERNMENT"
    OrgTypeProcessingShop = "PROCESSING_SHOP" // ← 新增
)
```

### 2.2 新增仓储（接口签名）
```go
// ProductionBatchRepository
func (r *ProductionBatchRepository) Create(b *model.ProductionBatch) error
func (r *ProductionBatchRepository) FindByID(id uint64) (*model.ProductionBatch, error)
func (r *ProductionBatchRepository) ListFilter(q dto.ListQuery, orgID uint64, status string) ([]model.ProductionBatch, int64, error)
func (r *ProductionBatchRepository) AdvanceStatus(id uint64, to string, operatorID uint64) error
func (r *ProductionBatchRepository) RecordOutput(id uint64, inputKg, outputKg float64, name, traceCode string) error

// CertRecordRepository
func (r *CertRecordRepository) Create(c *model.CertRecord) error
func (r *CertRecordRepository) GetByCertNo(no string) (*model.CertRecord, error)
func (r *CertRecordRepository) ListBySubject(t string, id uint64) ([]model.CertRecord, error)
func (r *CertRecordRepository) LatestBySubject(t string, id uint64) (*model.CertRecord, error)
```
实现沿用 `BaseRepository` + `Apply(scoped, q, allowedSort, ...)` 白名单排序（参考 `organization_repository.go`）。

### 2.3 新增服务（接口签名）
```go
// ProcessingShopService
type ProcessingShopService interface {
    ListShops(adminID uint64) ([]model.Organization, error)                 // 列 PROCESSING_SHOP 组织(分配下拉)
    AllocateBatch(req AllocateBatchReq) (*model.ProductionBatch, error)      // 分配/新建批次(写 SourceRecord 入库节点)
    ListBatches(adminID uint64, q dto.ListQuery) ([]model.ProductionBatch, int64, error) // 数据隔离后列表
    AdvanceStatus(adminID, id uint64, to, remark string) error              // 状态机流转
    RecordOutput(adminID, id uint64, req RecordOutputReq) error             // 成品录入(双计量+溯源码+PRODUCED 节点)
}

// CertService
type CertService interface {
    IssueCert(userID uint64, req IssueCertReq) (*model.CertRecord, error)   // 签发 USER/TEAM 证书
    GetPublicView(userID, teamID uint64) (*CarbonPublicView, error)        // 碳普惠只读聚合
    GetByCertNo(no string) (*model.CertRecord, error)                       // 查看/验证
}
type CarbonPublicView struct {
    TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
    CertNo                 string  `json:"cert_no"`
    Level                  string  `json:"level"`
    LastUpdated            time.Time `json:"last_updated"`
}
```

### 2.4 新增 Handler + 路由
**后台（AdminAuth，前缀 `/api/v1/admin`）**
| Method | Path | Handler | 说明 |
|--------|------|---------|------|
| GET | `/processing-shops` | ProcessingShopHandler.ListShops | 列 PROCESSING_SHOP 组织（分配下拉）|
| POST | `/processing-batches` | ProcessingShopHandler.CreateBatch | 分配/新建批次（recycling_order_id→org_id）|
| GET | `/processing-batches` | ProcessingShopHandler.ListBatches | 列表（org_id/status/keyword/分页）|
| GET | `/processing-batches/:id` | ProcessingShopHandler.BatchDetail | 详情 |
| POST | `/processing-batches/:id/advance` | ProcessingShopHandler.Advance | 状态流转 `{to_status, remark}` |
| POST | `/processing-batches/:id/product` | ProcessingShopHandler.RecordProduct | 成品录入 `{input_kg, output_kg, product_name, material_type}` |

**C 端（AuthRequired，前缀 `/api/v1`）**
| Method | Path | Handler | 说明 |
|--------|------|---------|------|
| GET | `/certificates/me` | CertHandler.MyCertificates | 我的证书列表 |
| POST | `/certificates/issue` | CertHandler.Issue | 签发 `{subject_type, subject_id?}` |
| GET | `/certificates/:cert_no` | CertHandler.View | 查看/验证 |

**公开只读（APIKeyAuth，前缀 `/api/v1/carbon`）**
| Method | Path | Handler | 说明 |
|--------|------|---------|------|
| GET | `/public?user_id=|team_id=` | CertHandler.PublicCarbon | 碳账户只读聚合视图（不写、不暴露原始表）|

### 2.5 新增 Middleware
```go
// backend/internal/middleware/api_key.go
func APIKeyAuth(sysConfigRepo *repository.SysConfigRepository) gin.HandlerFunc {
    // 读 header X-Api-Key，比对 SysConfig(carbon.wellbeing.api_key)
    // 不匹配 → 401 {code:2001, message:"missing/invalid api key"}
}
```

---

## §3 调用流程

完整时序见 `docs/R12-third-wave-sequence-diagram.mermaid`（4 张：签发证书 / 批次流转 / 成品录入 / 碳普惠只读）。要点：

1. **签发证书（C 端）**：`CertHandler.Issue` → `CertService.IssueCert` 读 `CarbonAccount`（USER）或复用 `TeamAggRows`（TEAM）→ 生成 `cert_no`/`payload_hash`/`verify_url` → `CertRecordRepository.Create` → 返回 `CertRecord`；前端 `CertificateView.vue` canvas 绘制 + 保存图片。
2. **批次流转（后台）**：`ProcessingShopHandler.Advance` → `ProcessingShopService.AdvanceStatus` 经 `SysConfig(shop.operator.<adminID>)` 解析本厂 `org_id` 做数据隔离 → 校验状态机 → `ProductionBatchRepository.AdvanceStatus` 写 `operator_id`+`updated_at` → 追加 `SourceRecord` 阶段节点。
3. **成品录入（后台）**：`RecordOutput` 写 `input_kg`/`output_kg` 双字段 + 生成 `trace_code` + 追加 `SourceRecord(stage=PRODUCED, 绑定原料 source_record_id)`。
4. **碳普惠只读（外部）**：`APIKeyAuth` 校验 `X-Api-Key` → `CertHandler.PublicCarbon` → `CertService.GetPublicView` 读 `CarbonAccount`+`LatestBySubject` → 返回 `CarbonPublicView`（只读、无写、无原始表）。

---

## §4 任务列表 T21–T25（按实现顺序）

| ID | 描述 | 产出文件（新增/修改） | 依赖 | 顺序 |
|----|------|----------------------|------|------|
| **T21** | 模型 + 迁移 + 错误码 | **新增** `backend/internal/model/production_batch.go`、`backend/internal/model/cert_record.go`；**修改** `backend/internal/model/organization.go`（加 `OrgTypeProcessingShop` 常量）、`backend/pkg/errcode/errcode.go`（加 `ErrBatchNotFound`/`ErrBatchInvalidTransition`/`ErrCertNotFound` + 码 `4009/4010/4011`）；DB 迁移：`production_batches`、`cert_records` 建表 + `cert_no`/`batch_no`/`trace_code` 唯一索引（在 DB 初始化处 `AutoMigrate` 或等价 SQL） | 无 | 1 |
| **T22** | 仓储层 | **新增** `backend/internal/repository/production_batch_repository.go`、`backend/internal/repository/cert_record_repository.go`（CRUD + 按 org/status/subject 过滤 + 唯一索引保证） | T21 | 2 |
| **T23** | 服务层 | **新增** `backend/internal/service/processing_shop_service.go`（分配/列表隔离/状态机/成品录入+溯源码+SourceRecord 追加）、`backend/internal/service/cert_service.go`（签发 USER/TEAM + 只读聚合 + payload_hash + verify_url） | T22 | 3 |
| **T24** | Handler + 路由 + 中间件 + 前端 | **新增** `backend/internal/handler/processing_shop_handler.go`、`backend/internal/handler/cert_handler.go`、`backend/internal/middleware/api_key.go`；**修改** `backend/internal/app/app.go`（装配 repo/service/handler/middleware + 注册三类路由）；<br>**C 端前端新增** `frontend-mini-program/src/api/certificate.js`、`src/pages/CertificateView.vue`、`src/components/ErrorState.vue`、`src/components/OfflineTip.vue`、`src/components/RetryButton.vue`、`src/utils/request.js`；**修改** `src/router/index.js`（加 `/certificate`）、`src/components/EmptyState.vue`（增强 retry/离线插槽）；<br>**后台前端新增** `frontend-mini-component/src/api/processingShop.js`、`src/views/ProcessingShopManage.vue`；**修改** `src/router/index.js`、`src/layouts/AdminLayout.vue`（加「加工坊协作」菜单） | T23, T21, T22 | 4 |
| **T25** | 测试 + QA | **新增** `backend/internal/service/processing_shop_service_test.go`（状态机迁移）、`cert_service_test.go`（签发+只读视图）、`backend/internal/repository/*_test.go`、`backend/internal/middleware/api_key_test.go`、handler 集成测试（基于 `BuildApp` + sqlite）；**前端新增** `CertificateView.test.js`（mock canvas）、`ErrorState/RetryButton/OfflineTip` 测试、`request.test.js`（重试/离线）；QA：迁移 dry-run、API 契约核对、OP-2 四态在至少一列表页覆盖验证 | T24 | 5 |

> 说明：P1 项（R9 溯源码展示、R10 上架联动、R11 存证补全、R12 图片导出、R13 后台统一空态）已在本设计预留字段/钩子（如 `trace_code`、`verify_url`、SysConfig 热配置），随 T24 一并实现或作为后续小步迭代，不阻塞 P0 关键路径。

---

## §5 依赖包

**后端：零新依赖。** 全部复用既有 `gin` / `gorm` / `gorm.io/driver` / `time` / `crypto/sha256`（标准库）。不引入任何 PDF / 区块链 / ORM 新库。

**前端：零新包。**
- C 端：复用既有 `vant`、`vue`、`pinia`；证书绘制用**浏览器/小程序内置 canvas API**（无第三方 canvas 库）；请求增强基于既有的 `wx.request` / `fetch` 封装。
- 后台：复用既有 `element-plus`、`@element-plus/icons-vue`、`vue`、`pinia`。

> 与 PRD §0「零新依赖」硬约束一致；OP-2 仅为纯前端组件 + 请求层增强，不新增运行期依赖。

---

## §6 共享知识（跨文件约定）

1. **API Key middleware**：命名 `APIKeyAuth(sysConfigRepo)`；挂载于只读组 `v1.Group("/carbon")` 之上（仅 `GET /public`），**独立于** `AuthRequired`/`AdminAuth`。Header 名 `X-Api-Key`；合法值 `SysConfig(carbon.wellbeing.api_key)`；失败返回 `401 {code:2001}`（复用既有 missing-token 码，或新增 `2008` 专用码，由工程师统一）。
2. **SysConfig 键约定（新增）**
   - `carbon.wellbeing.api_key`（STRING）：碳普惠只读接口合法 Key。
   - `shop.operator.<userID>`（INT/STRING）：加工坊操作员工厂绑定 `org_id`，实现「本厂」数据隔离；缺失则拒绝访问。
3. **状态机枚举常量**（放 `model` 或 `service` 包，全局唯一）
   - `BatchPending / BatchProducing / BatchDone / BatchShipped`；迁移表 `PENDING→PRODUCING→DONE→SHIPPED` 仅前向。
4. **凭证号 / 批次号生成规则**
   - `cert_no = CERT-{YYYYMMDD}-{rand6}`（UTC+8 日期）。
   - `batch_no = PB-{YYYYMMDD}-{rand6}`。
   - 并发防重：先写后依赖 `UNIQUE` 索引；冲突则重生成（回退循环，上限 N 次）。
5. **时间统一 UTC+8**：所有 `issued_at` / `updated_at` / 日期串均按 `time.FixedZone("UTC+8", 8*3600)` 生成（参照 `gamification_service.go` `serverDateStr`）。
6. **响应信封**：统一 `{code:0, message, data}`（`pkg/response`）；列表用 `Paginated`；错误用 `BadRequest`/`NotFound`/`InternalError`。
7. **payload_hash 防篡改**：`sha256(canonical_json({subject_type, subject_id, carbon_kg, issued_at}))`，`canonical_json` 键有序，落库 `payload_hash`（varchar66）。
8. **团队证书口径**：TEAM 减排量**必须**走 `teamRepo.AggregateForTeams(metric="carbon", scope="all")`，与团队榜同口径，禁止另算。
9. **OP-2 组件触发约定**：`ErrorState` / `EmptyState` / `OfflineTip` / `RetryButton` 统一由 `src/utils/request.js` 的失败/离线回调驱动；`EmptyState` 在既有组件上增强（增加 `retry` 插槽与离线态），不与 `ErrorBoundary.vue` 重复（后者负责渲染期 crash 兜底，本批仅 P2 接入）。
10. **前端路由 meta**：C 端新页面 `subpackage` 标注分包（参照 `router/index.js` 的 `PREFETCH_RULES`）；后台新页面加 `meta.title` 并在 `AdminLayout.vue` 菜单注册。

---

## §7 待明确（设计残留风险，不与 PRD 待确认问题重复）

1. **证书 canvas 真机适配**：`CertificateView.vue` 在小程序/移动端需处理 DPR 缩放、跨域字体/图片（CORS）、iOS 保存图片权限与 `canvas.toTempFilePath` 兼容性；建议真机多机型走查（高风险，无头测试难覆盖）。
2. **碳普惠接口限流**：`/carbon/public` 当前无频率限制，API Key 泄露可被刷；建议复用既有 `middleware.RateLimit`（参照 `app.go` auth 限流）叠加到该组，限流 key 取 `X-Api-Key` 或 IP。
3. **加工坊操作员工厂绑定无 UI**：`shop.operator.<userID>` 仅靠后台「系统配置」页手工录入，无专用管理界面；运营易配错导致「看不到本厂订单」。建议后续补一个轻量绑定页（P2）。
4. **批次「分配」触发源未定义**：谁创建首条 `ProductionBatch`？本批采用**后台手工分配**（ops 将 `RecyclingOrder` 指给某加工坊），自动分配/派单属 FE-4（智能调度），不在本批；上线初期「订单接收」 inbox 可能为空，需在 PRD/运营说明中明示。
5. **凭证防伪有限**：`payload_hash` 仅本地 DB 防篡改、未上链，`verify_url` 仅供本地查询；满足「零新依赖/不接真实区块链」约束，但对外公信力弱于链上存证（与 PRD 非目标一致，记录为已知边界）。
6. **OP-2 与既有 ErrorBoundary 职责重叠**：`ErrorState`（请求错误）与 `ErrorBoundary.vue`（渲染 crash）两套重试/提示逻辑需明确边界，避免用户看到两套「重试」入口（P2 才做页面级 crash 兜底）。
7. **并发签发同一用户/团队证书**：`IssueCert` 未做「同周期唯一」约束，重复点击可能生成多张 `CertRecord`；如需「每人/每队每期一张」，需在 service 层加幂等（按 `subject_type+subject_id+期` 查重），本批暂允许多张历史凭证。

---

*© 塑链项目团队 · R12 第三波第一批架构设计（高见远）· 仅供工程实现，不含实现代码。*
