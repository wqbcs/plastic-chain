# 塑链 · R12 第三波后续批次 PRD：FE-6 开放 API 平台 + SP-4 开发者 API

> 文档类型：简单 PRD（只读开放 API 平台收敛）
> 负责人：许清楚（Product Manager）
> 关联迭代：R12 第三波后续（标签 `r12-third-wave` / 分支 `feat/r12-openapi`）
> 赛道映射：FE-6 开放 API 平台（生态扩展）· SP-4 开发者 API / 开放生态（赛事「开放生态」加分项）
> 开源范式对齐：OASIS Embeddable Engine（可嵌入、标准 API）、UNDP National Carbon Registry（标准 REST API）、Hedera Guardian（可验证凭证）——本批取其**只读、可嵌入、防篡改核验**内核，不引入其依赖。

---

## 0. 复用声明与约束（顶部必读）

- **复用既有鉴权**：直接使用 `backend/internal/middleware/api_key.go` 的 `APIKeyAuth(sysConfigRepo)`——校验请求头 `X-Api-Key`，合法值存 `SysConfig(carbon.wellbeing.api_key)`，缺失/非法返回 `401 {code: 2008}`。**本批不重写鉴权**，仅把既有只读接口收敛到统一 `/api/v1/open/*` 组并挂同一中间件（R12 第三波第一批已将其挂在 `/carbon` 组，并叠加 `carbonLimiter`）。
- **复用既有数据与逻辑**：
  - `TeamService.GetTeamLeaderboard(scope, metric, limit, force)`（团队榜聚合，维度 `all/week/month/season` × `carbon/points`）；
  - `CarbonAccount`（用户碳账户表：`total_recycled_kg` / `total_carbon_reduction_kg` / `cycles_completed` / `badge_level` / `level_progress` / `last_activity_at`）；
  - `CertRecord`（碳减排凭证：`cert_no` / `subject_type` / `subject_name` / `carbon_kg` / `payload_hash` / `verify_url` / `issued_at`）+ `CertService.GetByCertNo` / `LatestBySubject` / `computeCertPayloadHash` 防篡改逻辑。
- **零新依赖**：后端不引入新 Go module；前端后台管理页复用 Vue3 + Element Plus 既有栈，不新增 npm 包。
- **sqlite 可移植**：沿用既有 sqlite 内存库测试约束，不引入 MySQL 专有语法。
- **分支**：`feat/r12-openapi`。
- **背景事实**：R12 第三波第一批已落地 `/api/v1/carbon/public`（碳普惠只读，经 `APIKeyAuth`）与证书查询端点；本批目标是将上述**零散只读 API 收敛为统一平台**，而非另起炉灶。

---

## 1. 产品目标

1. **收敛零散只读 API 为统一开放平台**：将已有的 `/carbon/public` 碳普惠只读接口与证书查询，连同新增的团队榜只读接口，统一收敛到 `/api/v1/open/*` 命名空间，全部由同一 `APIKeyAuth` 保护，降低第三方接入心智负担。
2. **为赛事「开放生态」提供可嵌入只读数据**：优先开放「团队榜 / 碳账户 / 证书核验」三类只读 API，供第三方大屏、小程序、外部验证方嵌入，争取赛事开放生态加分。
3. **提供最低可用的开发者自助入口**：在管理后台提供 API Key 申请/查看页（P2），让管理员生成与查看 Key，无需改代码即可向合作方分发只读凭证。

---

## 2. 用户故事与验收标准

### US-1 · 第三方大屏嵌入团队榜（FE-6 / SP-4）
**作为**赛事第三方大屏开发者，**我希望**通过统一的只读 API 拉取团队榜（按 carbon/points、all/week/month/season 维度），**以便**在大屏上嵌入实时/准实时排名与 Tier。
- **验收标准**
  - 端点 `GET /api/v1/open/leaderboard/team?scope=&metric=&limit=` 复用 `TeamService.GetTeamLeaderboard`，返回字段与既有 `TeamLeaderboardEntry` 一致：`rank` / `team_id` / `team_name` / `avatar_url` / `tier` / `total_carbon_reduction_kg` / `total_points` / `member_count` / `delta_vs_prev`。
  - 必须携带 `X-Api-Key` 头；缺失/非法返回 `401 + code 2008`（复用 `APIKeyAuth`）。
  - 参数归一化与既有 service 一致：`scope` 默认 `all`、`metric` 默认 `carbon`、`limit` 默认 50；非法值回落默认值。
  - 端点只读，不暴露任何写接口或原始明细表。

### US-2 · 碳普惠/第三方展示个人碳账户（FE-6 / SP-4）
**作为**碳普惠或第三方展示方，**我希望**按 `user_id` 查询某用户碳账户派生只读视图（累计减碳 / 等级 / 积分 / 回收量 / 循环次数），**以便**对外展示个人减排成果。
- **验收标准**
  - 端点 `GET /api/v1/open/carbon/:user_id`（兼容 `?user_id=` 查询参数）返回 `CarbonAccount` 派生只读视图，至少包含：`total_carbon_reduction_kg` / `total_recycled_kg` / `cycles_completed` / `badge_level` / `level_progress` / `last_activity_at`。
  - 「积分」字段为派生字段，来源待确认（`User.points_balance` 或 `PointsTransaction` 余额），在视图中作为 `points` 输出。
  - 用户不存在时返回空视图或 `404`，行为与既有 `GetPublicView` 一致。
  - 复用 `APIKeyAuth`；**不返回** `open_id`、`phone` 等敏感 PII；仅公开聚合/派生字段。

### US-3 · 外部验证方核验碳减排凭证（FE-6 / SP-4）
**作为**外部凭证验证方（企业 ESG / 赛事评审），**我希望**通过证书号核验塑链颁发的碳减排凭证，**以便**确认减排量真实且未被篡改。
- **验收标准**
  - 端点 `GET /api/v1/open/cert/verify/:cert_no` 复用 `CertRecord` + `computeCertPayloadHash` 防篡改逻辑，返回结构化核验对象：`subject_type` / `subject_name` / `carbon_kg` / `issued_at` / `verify_url` / `payload_hash` / `verified`（布尔，重算 canonical payload 的 sha256 与存储 `payload_hash` 比对）。
  - 证书不存在返回 `404` + 明确 message。
  - 复用 `APIKeyAuth`；响应不泄露签发者隐私（`issued_by` 省略或脱敏）。
  - 端点只读，不提供签发/吊销能力。

### US-4 · 管理员自助管理 API Key（SP-4，P2）
**作为**塑链平台管理员，**我希望**在管理后台生成/查看/吊销 API Key，**以便**向合作方分发只读接入凭证而无需改代码。
- **验收标准**
  - 后台新增「开放 API / API Key 管理」页（Element Plus），列出当前 Key（掩码展示，如 `sk-****abcd`），支持「生成新 Key」「复制」「吊销」。
  - 写回 `SysConfig`：`carbon.wellbeing.api_key`（单 Key）或新增 `openapi.keys`（多 Key JSON 数组）——以§6 待确认 Q1 决策为准；写操作仅限后台管理员（`AdminAuth`），**不经**开放只读中间件。
  - 页面仅管理员可见；生成时给出安全提示（Key 仅展示一次）。
  - 前端零新依赖。

### US-5 · 第三方接入方获取统一接入文档（SP-4，P1）
**作为**潜在第三方接入方，**我希望**有一份统一的接入文档（鉴权方式、端点清单、字段说明、示例），**以便**快速上手对接。
- **验收标准**
  - 文档列出：Base URL、鉴权（`X-Api-Key`）、三个只读端点 + 参数 + 响应字段、错误码（`401/2008`、`404`）、频率提示。
  - 每个端点附 `curl` 示例与 JSON 响应示例（见 §4.2）。
  - 文档随本批交付（可独立为 `docs/openapi-guide.md`），优先于开发者门户上线。

---

## 3. 需求池（P0 / P1 / P2）

| ID | 来源 | 需求 | 优先级 | 工作量 | 验收要点 |
|----|------|------|--------|--------|----------|
| O-1 | FE-6 / SP-4 | 收敛统一只读组 `/api/v1/open/*`，挂既有 `APIKeyAuth`；将既有 `/carbon/public` 纳入统一平台 | P0 | S | 新组与既有 `/carbon` 组共用同一中间件；`X-Api-Key` 缺失/非法统一 `401/2008` |
| O-2 | FE-6 / SP-4 | `GET /api/v1/open/leaderboard/team` 复用 `GetTeamLeaderboard` | P0 | S | 返回字段等同 `TeamLeaderboardEntry`；scope/metric/limit 归一化；只读 |
| O-3 | FE-6 / SP-4 | `GET /api/v1/open/carbon/:user_id` 碳账户派生只读视图 | P0 | S | 含累计减碳/等级/积分/回收量/循环次数；不含 PII；复用 `APIKeyAuth` |
| O-4 | FE-6 / SP-4 | `GET /api/v1/open/cert/verify/:cert_no` 证书核验（含 `verified` 防篡改比对） | P0 | S | 复用 `CertRecord` + 重算 `payload_hash`；404 处理；只读 |
| O-5 | SP-4 | 第三方接入文档（端点/字段/示例/错误码） | P1 | S | 三个端点均有 curl + JSON 示例；覆盖 `401/2008`、`404` |
| O-6 | FE-6 | 既有 `/carbon/public` 与证书查询端点处置策略（保留别名 or 弃用迁移） | P1 | S | 与 O-1 协同；迁移策略由架构师裁决，需公告第三方 |
| O-7 | SP-4 | 后台 API Key 管理页（生成/查看/吊销，掩码展示） | P2 | M | 仅管理员可见（`AdminAuth`）；写回 `SysConfig`；零新前端依赖 |
| O-8 | SP-4 | 多 Key 支持（`openapi.keys` JSON 数组）+ 按 Key 维度可吊销 | P2 | M | 依赖 Q1 决策与 O-7；每个 Key 独立生成/吊销，不破坏既有单 Key 兼容 |

> 工作量图例：S（<1 周）/ M（1–3 周）/ L（>3 周）。P0 四项均为只读 + 复用既有逻辑，工作量 S；开发者门户（O-7/O-8）为 P2 工作量 M。

---

## 4. UI 设计稿

### 4.1 后台 · API Key 管理页（P2，O-7）
```
┌──────────────────────────────────────────────────────────┐
│ 开放 API / API Key 管理                        [+ 生成新 Key] │
├──────────────────────────────────────────────────────────┤
│ Key 列表                                                    │
│ ┌────────────────────┬────────┬────────────┬────────────┐ │
│ │ Key（掩码）        │ 状态   │ 创建时间   │ 操作       │ │
│ ├────────────────────┼────────┼────────────┼────────────┤ │
│ │ sk-****a1b2        │ 启用   │ 2025-...   │ 复制 / 吊销 │ │
│ │ sk-****7c9d        │ 启用   │ 2025-...   │ 复制 / 吊销 │ │
│ └────────────────────┴────────┴────────────┴────────────┘ │
│                                                            │
│ 生成后弹窗（仅展示一次）：                                  │
│   sk-3f9a1c7b2e4d5f6081a2b3c4d5e6f708                      │
│   [复制]  [关闭]                                           │
│   提示：Key 仅展示一次，请妥善保存；泄露后可吊销并生成新 Key │
└──────────────────────────────────────────────────────────┘
```
- 仅管理员可见（复用 `AdminAuth`）；写操作走 `SysConfig`，不经开放只读中间件。
- 前端零新依赖，全部使用 Element Plus 既有组件（表格 / 弹窗 / 按钮 / 提示）。

### 4.2 第三方接入文档结构（P1，O-5）
```
# 塑链开放 API 接入指南
## 1. 概述（用途、只读、赛事开放生态）
## 2. 鉴权（请求头 X-Api-Key；缺失/非法 → 401 / code 2008）
## 3. 基础信息（Base URL、JSON、时区 UTC+8）
## 4. 端点
### 4.1 GET /api/v1/open/leaderboard/team
   参数: scope(all/week/month/season) · metric(carbon/points) · limit
   响应: [ {rank, team_id, team_name, avatar_url, tier,
            total_carbon_reduction_kg, total_points, member_count, delta_vs_prev}, ... ]
   示例: curl -H "X-Api-Key: ***" {base}/open/leaderboard/team?scope=season&metric=carbon&limit=20
### 4.2 GET /api/v1/open/carbon/:user_id
   响应: { total_carbon_reduction_kg, total_recycled_kg, cycles_completed,
           badge_level, level_progress, last_activity_at, points }
   示例: curl -H "X-Api-Key: ***" {base}/open/carbon/123
### 4.3 GET /api/v1/open/cert/verify/:cert_no
   响应: { subject_type, subject_name, carbon_kg, issued_at,
           verify_url, payload_hash, verified }
   示例: curl -H "X-Api-Key: ***" {base}/open/cert/verify/CERT-20250101-AB12CD
## 5. 错误码（401/2008 缺或错 Key；404 证书/用户不存在；429 频率限制*）
## 6. 频率与合规提示（只读、不得转售、PIPL 数据授权）
```
> `*`：是否返回 `429` 取决于 §6 Q3 对既有 `carbonLimiter` 的复用决策。

---

## 5. 非目标（明确不做）

- **写操作**：本平台全部端点只读（GET），不提供任何 POST/PUT/DELETE 业务写接口。
- **OAuth2 / 第三方账号体系**：鉴权沿用既有 API Key，不引入 OAuth2 或开放账号体系。
- **网关限流（新建）**：本批不新建限流中间件/网关；是否复用既有 `carbonLimiter` 见 Q3，但**不**新增限流能力。
- **真实计费 / 配额商业化**：不引入按量计费、付费套餐、商业配额。
- **链上存证验证**：`CertRecord` 为本地 `payload_hash` 防篡改，本批不做链上验证对接（UNDP/Hedera registry 对接不在范围内）。
- **证书签发 / 授权同意流程本体**：本批仅开放只读查询与核验；证书签发仍走既有 C 端/后台流程。用户数据授权「允许公开」开关已裁决推迟至 P2 合规后续（本批默认对持合法 Key 方公开聚合数据，见 §6 Q2）。
- **不重写既有中间件/服务**：`APIKeyAuth`、`TeamService`、`CarbonAccount`、`CertRecord` 全部复用，不在本批改动其实现。

---

## 6. 待确认问题 → 裁决结果（全部已裁决，基线见 `docs/R12-third-wave-ARCHITECTURE.md` §8）

> 以下 5 条原「待确认问题」已由架构师在 R12 第三波第一批架构文档 §8 裁决，本批 PRD 直接采信，契约字段已与代码核实。

1. **多 Key 还是单 Key？→ 单 Key 优先，多 Key 向后兼容（推迟至 O-8/P2）。** 本批（O-1~O-6）维持单 Key `carbon.wellbeing.api_key`，不引入 `openapi.keys`、不改动 `APIKeyAuth`。O-8 预留 `SysConfig(openapi.keys)` = JSON 数组 `["sk-xxx","sk-yyy"]`，校验语义扩展为「单 Key 命中或数组任一命中」，存量配置继续有效、零迁移。
2. **开放数据是否需用户授权同意？→ 本批默认公开（持合法 Key 即可读）。** C 端「允许公开我的减排数据」开关列为 P2 合规后续，不在本批阻塞；涉 PIPL 的正式授权流程由法务/P2 另走。
3. **是否复用既有频率限制？→ 复用既有 `carbonLimiter`，不新建。** `/open` 组与 `/carbon` 组共用同一 `carbonLimiter` 实例（约 10/min、burst 5）；按 Key 维度限流属 O-8(P2) 后续。
4. **既有端点如何处置？→ 保留为稳定别名（不弃用、不迁移）。** `/api/v1/carbon/public` 与新 `/api/v1/open/carbon/:user_id` **复用同一 `CertHandler.PublicCarbon` 实现**（逻辑单源、零分叉）；既有 `/api/v1/certificates/:cert_no`（C 端 AuthRequired）保留，公开核验为新增 `/api/v1/open/cert/verify/:cert_no`（APIKeyAuth 域）。文档标注 legacy alias，契约等同、零破坏已接入第三方。
5. **碳账户开放视图的「积分」字段来源？→ 取 `User.points_balance`（O(1) 单表），绝不输出 PII。** `points` 作为派生字段输出；不返回 `open_id`/`phone` 等敏感字段。team 维度聚合视图复用既有 `GetPublicView`，本批不额外扩展。

---

*© 塑链项目团队 · 简单 PRD，仅供 R12 第三波后续批次评审，不含任何实现代码与架构设计。*
