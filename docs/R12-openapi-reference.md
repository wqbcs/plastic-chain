# 塑链开放 API 接入指南（Open API Reference）

> 本文档面向第三方接入方（大屏、小程序、外部验证方）。
> 本平台**全部端点只读（GET）**，统一收敛于 `/api/v1/open/*`，受 API Key 保护。
> 配套架构：`docs/R12-openapi-ARCHITECTURE.md`；需求基线：`docs/R12-openapi-PRD.md`。

---

## 1. 概述

塑链开放 API 提供三类只读数据，供生态伙伴嵌入展示与核验：

- **团队榜**（实时/准实时排名与 Tier）
- **个人碳账户派生视图**（减碳量、等级、积分、回收量、循环次数）
- **碳减排凭证核验**（防篡改比对）

所有端点**不做任何写操作**，仅返回聚合/派生数据，不泄露个人敏感信息（PII）。

---

## 2. 鉴权

所有请求必须在请求头携带 API Key：

```
X-Api-Key: <your-api-key>
```

- Key 由塑链管理员分发（当前为单 Key，存于 `SysConfig(carbon.wellbeing.api_key)`）。
- 缺失或非法 Key → `401` + `{ "code": 2008, "message": "invalid or missing api key", "data": null }`。
- 请勿在客户端代码/前端暴露 Key；建议服务端代理调用。

---

## 3. 基础信息

| 项 | 值 |
|----|----|
| Base URL | `https://api.sulian.example/api/v1`（示例，以实际部署为准） |
| 协议 | HTTPS |
| 数据格式 | JSON（`Content-Type: application/json`） |
| 时区 | UTC+8；时间字段统一 `RFC3339`（如 `2025-01-01T12:00:00+08:00`） |
| 响应信封 | `{ "code": 0, "message": "success", "data": ... }`（`code=0` 为成功） |

---

## 4. 端点

### 4.1 GET /api/v1/open/leaderboard/team

团队榜（按 carbon / points，维度 all/week/month/season）。

**参数（Query）**

| 参数 | 必填 | 默认 | 说明 |
|------|------|------|------|
| `scope` | 否 | `all` | `all` / `week` / `month` / `season`；非法值回落 `all` |
| `metric` | 否 | `carbon` | `carbon` / `points`；非法值回落 `carbon` |
| `limit` | 否 | `50` | 返回条数，`<=0` 回落 `50` |

**响应字段（data 为数组）**

`rank, team_id, team_name, avatar_url, tier, total_carbon_reduction_kg, total_points, member_count, delta_vs_prev`

**示例**

```bash
curl -H "X-Api-Key: sk-xxxx" \
  "https://api.sulian.example/api/v1/open/leaderboard/team?scope=season&metric=carbon&limit=20"
```

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "rank": 1,
      "team_id": 12,
      "team_name": "绿动先锋队",
      "avatar_url": "https://cdn.sulian.example/t/12.png",
      "tier": "S",
      "total_carbon_reduction_kg": 1250.5,
      "total_points": 9800,
      "member_count": 32,
      "delta_vs_prev": 120.0
    }
  ]
}
```

---

### 4.2 GET /api/v1/open/carbon/:user_id

个人碳账户派生只读视图。

**参数**

| 参数 | 必填 | 说明 |
|------|------|------|
| `user_id` (路径) | 是 | 用户 ID（uint64） |
| `team_id` (Query) | 否 | 走团队聚合（次级路径） |

> 兼容形态：`GET /api/v1/open/carbon?user_id=&team_id=`（与既有 `/carbon/public` 契约等同）。

**响应字段（data）**

| 字段 | 类型 | 说明 |
|------|------|------|
| `total_carbon_reduction_kg` | number | 累计减碳量(kg) |
| `total_recycled_kg` | number | 累计回收量(kg) |
| `cycles_completed` | int | 循环次数 |
| `cert_no` | string | 最近证书号（无则空） |
| `level` | string | 等级（遗留别名，等同 `badge_level`） |
| `badge_level` | string | 等级（BRONZE/SILVER/...） |
| `level_progress` | int | 等级进度 |
| `last_activity_at` | string\|null | 最近活跃时间(RFC3339) |
| `points` | int | 积分（= `User.points_balance`） |
| `last_updated` | string | 视图生成时间(RFC3339, UTC+8) |

> 用户不存在时返回**零值视图**（各数值为 0、字符串为空），非 404。

**示例**

```bash
curl -H "X-Api-Key: sk-xxxx" \
  "https://api.sulian.example/api/v1/open/carbon/123"
```

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "total_carbon_reduction_kg": 86.4,
    "total_recycled_kg": 120.0,
    "cycles_completed": 24,
    "cert_no": "CERT-20250101-AB12CD",
    "level": "SILVER",
    "badge_level": "SILVER",
    "level_progress": 60,
    "last_activity_at": "2025-01-05T09:30:00+08:00",
    "points": 3200,
    "last_updated": "2025-01-10T12:00:00+08:00"
  }
}
```

---

### 4.3 GET /api/v1/open/cert/verify/:cert_no

碳减排凭证核验（含防篡改比对）。

**参数**

| 参数 | 必填 | 说明 |
|------|------|------|
| `cert_no` (路径) | 是 | 证书号，如 `CERT-20250101-AB12CD` |

**响应字段（data）**

| 字段 | 类型 | 说明 |
|------|------|------|
| `subject_type` | string | `USER` / `TEAM` |
| `subject_name` | string | 主体名称 |
| `carbon_kg` | number | 减排量(kg) |
| `issued_at` | string | 签发时间(RFC3339) |
| `verify_url` | string | 本地查询端点 |
| `payload_hash` | string | 存储的 sha256 防篡改摘要 |
| `verified` | bool | `true`=重算摘要与存储一致，凭证未被篡改 |

**示例（verified=true）**

```bash
curl -H "X-Api-Key: sk-xxxx" \
  "https://api.sulian.example/api/v1/open/cert/verify/CERT-20250101-AB12CD"
```

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "subject_type": "USER",
    "subject_name": "张三",
    "carbon_kg": 86.4,
    "issued_at": "2025-01-01T10:00:00+08:00",
    "verify_url": "/api/v1/certificates/CERT-20250101-AB12CD",
    "payload_hash": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
    "verified": true
  }
}
```

**示例（verified=false，payload 被篡改）**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "subject_type": "USER",
    "subject_name": "张三",
    "carbon_kg": 86.4,
    "issued_at": "2025-01-01T10:00:00+08:00",
    "verify_url": "/api/v1/certificates/CERT-20250101-AB12CD",
    "payload_hash": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
    "verified": false
  }
}
```

---

## 5. 错误码

| HTTP | code | message | 触发场景 |
|------|------|---------|----------|
| 401 | 2008 | invalid or missing api key | 缺/错 `X-Api-Key` |
| 404 | 4011 | certificate not found | 证书号不存在（`/cert/verify`） |
| 429 | 429 | rate limit exceeded | 超频（约 10 次/分钟，burst 5）；带 `Retry-After` 头 |
| 400 | 4001 | bad request parameter | 参数格式错误（少见） |

错误响应体示例：

```json
{ "code": 2008, "message": "invalid or missing api key", "data": null }
```

---

## 6. 频率与合规提示

- **频率**：共享限流约 **10 次/分钟 / IP 或 Key**，突发上限 5；超限返回 `429`，请遵循 `Retry-After` 重试。
- **只读**：本平台不提供任何写接口；请勿尝试 POST/PUT/DELETE。
- **合规**：
  - 数据仅用于展示与核验，**不得转售、不得用于用户画像/营销**等超出授权范围用途。
  - 涉及个人数据展示已默认聚合/派生，且不对未授权方暴露 PII；如对接需展示更细粒度个人数据，须另行取得用户 PIPL 授权。
  - Key 仅展示一次，请妥善保管；泄露请联系塑链管理员吊销并更换。
- **多 Key / 后台自助管理**：当前为单 Key；多 Key 与后台 Key 管理页为后续批次（P2），届时不破坏既有接入。

---

*© 塑链项目团队 · 开放 API 接入指南（O-5），随 R12 第三波后续批次交付。*
