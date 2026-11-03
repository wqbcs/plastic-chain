# 塑链・循环再生数字系统 — API 接口规范文档

## 文档信息

| 字段 | 内容 |
|------|------|
| **版本** | V1.0 |
| **修订日期** | 2026-07-26 |
| **适用产品** | 塑链・循环再生数字系统 V3.0（PRD终稿） |
| **对应架构** | 系统架构设计 V1.0 |
| **面向角色** | 后端开发、前端开发、测试工程师 |

---

## 一、API 总览与约定

### 1.1 基础信息

| 项目 | 说明 |
|------|------|
| **协议** | HTTPS（生产）/ HTTP（开发） |
| **域名** | `https://api.plastic-chain.local` |
| **基础路径** | `/api/v1/` |
| **内容类型** | `application/json` |
| **字符编码** | UTF-8 |
| **时间格式** | ISO 8601 (`2026-08-01T10:30:00Z`) |
| **时区** | UTC+8 (Asia/Shanghai) |

### 1.2 统一响应格式

```json
{
  "code": 0,
  "message": "success",
  "data": { ... }
}
```

**HTTP 状态码：**

| 状态码 | 含义 |
|--------|------|
| 200 | 成功 |
| 201 | 创建成功 |
| 400 | 请求参数错误 |
| 401 | 未认证或 Token 失效 |
| 403 | 权限不足 |
| 404 | 资源不存在 |
| 429 | 请求频率超限 |
| 500 | 服务器内部错误 |

**错误码规范：**

| 错误码前缀 | 含义 | 示例 |
|------------|------|------|
| 0 | 成功 | `code: 0` |
| 1xxx | 业务错误 | `code: 1001` 资源不存在 |
| 2xxx | 认证错误 | `code: 2001` 未登录 |
| 3xxx | 权限错误 | `code: 3001` 无操作权限 |
| 4xxx | 参数错误 | `code: 4001` 参数格式错误 |
| 5xxx | 系统错误 | `code: 5001` 数据库异常 |
| 429xx | 限流 | `code: 42901` 超过速率限制 |

### 1.3 分页规范

**请求参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `page` | int | 否 | 页码，默认 1 |
| `page_size` | int | 否 | 每页条数，默认 20，最大 100 |

**响应格式：**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [...],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total_items": 100,
      "total_pages": 5
    }
  }
}
```

### 1.4 排序与筛选规范

**排序参数 (`sort_by`)：**

| 规则 | 说明 |
|------|------|
| `field_name` | 按字段升序 |
| `-field_name` | 按字段降序 |
| 多个字段：`field1,-field2` | 先按 field1 升序，再按 field2 降序 |

**筛选参数 (`filter`)：**

采用 `key=value` 形式通过查询参数传递：
```
GET /api/v1/recycling-orders?status=PENDING_VERIFY&user_id=123
```

---

## 二、认证 API

### 2.1 微信小程序登录

```http
POST /api/v1/auth/wechat-login
```

**请求体：**
```json
{
  "code": "0a1BcDeF1gHiJkLmNoPqRsTuVwXyZ012"
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "user_id": 1001,
    "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
    "refresh_token": "dGhpcyBpcyBhIHJlZnJlc2ggdG9rZW4...",
    "token_type": "Bearer",
    "expires_in": 7200,
    "is_new_user": true
  }
}
```

**错误响应（400）：**
```json
{
  "code": 2001,
  "message": "微信登录code无效或已过期",
  "data": null
}
```

### 2.2 Token 刷新

```http
POST /api/v1/auth/refresh-token
Content-Type: application/json

{
  "refresh_token": "dGhpcyBpcyBhIHJlZnJlc2ggdG9rZW4..."
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.new",
    "refresh_token": "dGhpcyBpcyBhIG5ldyByZWZyZXNoIHRva2Vu...",
    "expires_in": 7200
  }
}
```

### 2.3 获取当前用户信息

```http
GET /api/v1/users/me
Authorization: Bearer <access_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 1001,
    "open_id": "oABC123xyz",
    "nickname": "环保达人",
    "avatar_url": "https://example.com/avatar.jpg",
    "carbon_level": "SILVER",
    "points_balance": 320,
    "total_recycled_kg": 5.75,
    "created_at": "2026-07-01T10:00:00Z"
  }
}
```

---

## 三、AI 识别 API

### 3.1 AI 图片识别

```http
POST /api/v1/ai/recognize
Content-Type: multipart/form-data
Authorization: Bearer <access_token>

form_data:
  image: [文件]
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "session_id": "ai_recog_abc123",
    "material_type": "LDPE",
    "confidence": 0.92,
    "estimated_weight_kg": 0.15,
    "pollution_level": "CLEAN",
    "carbon_reduction_kg": 0.378,
    "pending_points": 15,
    "needs_manual_review": false,
    "image_url": "https://cos.example.com/uploads/ai_abc123.jpg"
  }
}
```

**错误响应（置信度低）：**
```json
{
  "code": 1002,
  "message": "识别置信度过低，需要人工审核",
  "data": {
    "needs_manual_review": true,
    "confidence": 0.65
  }
}
```

### 3.2 上传相册图片

```http
POST /api/v1/ai/upload-image
Content-Type: multipart/form-data
Authorization: Bearer <access_token>

form_data:
  image: [文件]
```

**响应（201）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "image_url": "https://cos.example.com/uploads/user_abc123.jpg",
    "file_size_bytes": 245760
  }
}
```

---

## 四、回收订单 API

### 4.1 提交投放

```http
POST /api/v1/recycling-orders/submit
Content-Type: application/json
Authorization: Bearer <access_token>

{
  "session_id": "ai_recog_abc123",
  "recovery_point_id": 1,
  "est_weight_kg": 0.15,
  "manual_material_type": null
}
```

**响应（201）：**
```json
{
  "code": 0,
  "message": "投放提交成功",
  "data": {
    "order_id": 5001,
    "verification_code": "A7B9C3D1",
    "verify_code_expires_at": "2026-08-01T10:35:00Z",
    "recovery_point": {
      "id": 1,
      "name": "快递驿站A",
      "address": "东区宿舍楼下",
      "distance_m": 120
    }
  }
}
```

### 4.2 查询回收订单列表

```http
GET /api/v1/recycling-orders?page=1&page_size=20&status=PENDING_VERIFY&sort_by=-created_at
Authorization: Bearer <access_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "id": 5001,
        "material_type": "LDPE",
        "est_weight_kg": 0.15,
        "actual_weight_kg": null,
        "pollution_level": "CLEAN",
        "pending_points": 15,
        "status": "PENDING_VERIFY",
        "verification_code": "A7B9C3D1",
        "recovery_point_name": "快递驿站A",
        "created_at": "2026-08-01T10:30:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total_items": 1,
      "total_pages": 1
    }
  }
}
```

### 4.3 管理员核验

```http
POST /api/v1/recycling-orders/{order_id}/verify
Content-Type: application/json
Authorization: Bearer <admin_token>

{
  "verification_code": "A7B9C3D1",
  "actual_weight_kg": 0.18,
  "pollution_level": "CLEAN",
  "notes": ""
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "核验成功",
  "data": {
    "order_id": 5001,
    "points_awarded": 18,
    "carbon_reduction_kg": 0.4536
  }
}
```

---

## 五、溯源 API

### 5.1 扫码溯源

```http
GET /api/v1/source/{product_id_or_code}
```

**路径参数：**
- `product_id_or_code`：产品ID或溯源码

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "product": {
      "id": 3001,
      "unique_code": "SL2026080100030015",
      "product_name": "模块化循环单元板·书立款",
      "material_type": "LDPE",
      "cycles_completed": 2,
      "weight_kg": 0.25,
      "carbon_reduction_kg": 0.63,
      "badge_level": "GOLD"
    },
    "timeline": [
      {
        "stage": "RECYCLING",
        "stage_data": {
          "source_station": "快递驿站A",
          "material_type": "LDPE",
          "weight_kg": 0.15,
          "date": "2026-07-15T14:30:00Z"
        },
        "timestamp": "2026-07-15T14:30:00Z"
      },
      {
        "stage": "PRODUCTION",
        "stage_data": {
          "merchant_name": "本地热压坊",
          "process_method": "热压成型",
          "batch_code": "PB202608010001",
          "date": "2026-08-01T10:00:00Z"
        },
        "timestamp": "2026-08-01T10:00:00Z"
      },
      {
        "stage": "EXCHANGE",
        "stage_data": {
          "exchange_date": "2026-08-05T16:00:00Z",
          "pickup_point": "驿站自提点A"
        },
        "timestamp": "2026-08-05T16:00:00Z"
      }
    ]
  }
}
```

### 5.2 生成循环足迹海报

```http
POST /api/v1/source/{product_id}/share-poster
Authorization: Bearer <access_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "poster_url": "https://cos.example.com/posters/share_abc123.jpg",
    "share_text": "我已参与塑料循环再生 {cycles} 次，累计减排 {kg}kg CO₂！"
  }
}
```

---

## 六、积分商城 API

### 6.1 商品列表

```http
GET /api/v1/exchange-items?category=OFFICE&is_active=true&page=1&page_size=20&sort_by=-sort_order
Authorization: Bearer <access_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "id": 101,
        "name": "模块化循环单元板·书立款",
        "main_image_url": "https://example.com/products/bookend.jpg",
        "required_points": 200,
        "stock_quantity": 15,
        "stock_status": "sufficient",
        "supply_type": "PARTNER_PICKUP",
        "category": "OFFICE",
        "material": "95%回收LDPE+5%硅胶"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total_items": 8,
      "total_pages": 1
    }
  }
}
```

**库存状态枚举（由后端按 `stock_quantity` 派生，前端不得自行计算）：**
- `sufficient`：库存充足（>10）
- `low`：库存紧张（1-10）
- `out_of_stock`：已售罄（0）

C 端列表不返回 `out_of_stock` 商品：售罄即从 `/exchange-items` 列表移除，
详情接口仍可按 id 查询（用于历史订单跳转）。

**供给类型枚举（`supply_type`）：**
- `PARTNER_PICKUP`：合作点位寄售（实物）
- `VIRTUAL`：虚拟权益（无实物）
- `SELF_OP`：自营实物，枚举合法但本阶段禁止创建（采购/成本台账未落地）

### 6.2 商品详情

```http
GET /api/v1/exchange-items/{item_id}
Authorization: Bearer <access_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 101,
    "spu_id": 1,
    "sku_id": 101,
    "name": "模块化循环单元板·书立款",
    "description": "由回收塑料热压而成的模块化书立，支持拼接扩展...",
    "main_image_url": "https://example.com/products/bookend.jpg",
    "other_images": ["https://example.com/products/bookend_1.jpg"],
    "material": "95%回收LDPE+5%硅胶",
    "required_points": 200,
    "stock_quantity": 15,
    "stock_status": "sufficient",
    "supply_type": "PARTNER_PICKUP",
    "category": "OFFICE"
  }
}
```

### 6.3 创建兑换订单

```http
POST /api/v1/exchange-orders/create
Content-Type: application/json
Authorization: Bearer <access_token>

{
  "item_id": 101,
  "quantity": 1,
  "pickup_point_id": 1
}
```

`pickup_point_id` 是否必填由商品 `supply_type` 决定：
- `VIRTUAL`（虚拟权益）：可省略，订单 `pickup_point_id` 落 0；
- `PARTNER_PICKUP` / `SELF_OP`（实物/合作点位）：必填，缺失返回 400「请先选择自提点…」；
- 传了点位就必须真实存在且 `status=ACTIVE`，否则 400（不存在：`自提点不存在，请重新选择有效的自提点`；已停用：`该自提点已停用，请重新选择其他自提点`）。

**响应（201）：**
```json
{
  "code": 0,
  "message": "兑换订单创建成功",
  "data": {
    "order_id": 6001,
    "order_no": "EXO202608010001",
    "status": "PENDING",
    "self_pickup_code": "X9K2M7P4",
    "pickup_expiry_at": "2026-08-08T10:30:00Z",
    "points_spent": 200
  }
}
```

### 6.4 订单列表

```http
GET /api/v1/exchange-orders?page=1&page_size=20
Authorization: Bearer <access_token>
```

**查询参数：** `page`（默认 1，小于 1 按 1 处理）、`page_size`（默认 20，上限 100，超过按 100 截断）。
服务端固定 2 条 SQL 取数（count + 一条 LEFT JOIN 商品/自提点），不随订单数退化为 N+1。

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "id": 6001,
        "order_no": "EXO202608010001",
        "user_id": 1,
        "item_id": 7,
        "item_name": "模块化循环单元板·书立款",
        "item_image_url": "https://cdn.example.com/item.png",
        "quantity": 1,
        "total_points": 200,
        "pickup_point_id": 1,
        "pickup_point_name": "快递驿站A",
        "supply_type": "PARTNER_PICKUP",
        "status": "PENDING",
        "self_pickup_code": "ABC123XYZ789",
        "pickup_expiry_at": "2026-08-15T10:30:00Z",
        "completed_at": null,
        "created_at": "2026-08-01T10:30:00Z",
        "updated_at": "2026-08-01T10:30:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 1,
      "total_pages": 1,
      "has_more": false
    }
  }
}
```

**字段说明（只增不改）：** 既有 `ExchangeOrder` 字段全部保留；新增 `item_name`、`item_image_url`、
`pickup_point_name`、`supply_type`（商品/点位被删时为 `""`，订单行不丢）。
不新增 `points_spent`：它与 `total_points` 恒等（服务端计价 单价 × 数量），保留一个字段避免两套口径。
`has_more = page × page_size < total`，供前端「加载更多」使用。

### 6.5 确认收货

```http
POST /api/v1/exchange-orders/{order_id}/confirm-pickup
Content-Type: application/json
Authorization: Bearer <access_token>

{
  "self_pickup_code": "X9K2M7P4"
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "确认收货成功",
  "data": {
    "order_id": 6001,
    "status": "COMPLETED"
  }
}
```

已 `CANCELLED` 或已 `COMPLETED` 的订单再次核销返回 `409 order_not_pending`；他人订单返回 `404 order not found`。

### 6.6 取消兑换订单

```http
POST /api/v1/exchange-orders/{order_id}/cancel
Authorization: Bearer <access_token>
```

无请求体。仅订单归属人可调用；**只按状态判定**：`PENDING` 任意时刻均可取消，
v1 不引入时间窗与审核流（到期未取自提的过期回收属于另一条独立策略）。

单事务完成四件事：`PENDING → CANCELLED`（条件更新，0 行即失败）、回补用户积分、
回补商品库存、写一条 `RETURN` 流水（`Amount=+total_points`，`BalanceAfter=回补后真实余额`）。

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "order_id": 6001,
    "status": "CANCELLED",
    "points_refunded": 200,
    "balance_after": 600
  }
}
```

**失败：**
- `404 order not found`：订单不存在，或不属于当前用户（两者同一响应，不泄露存在性）；
- `409 order_not_pending`：订单已是 `COMPLETED` / `CANCELLED`（重复取消、取消后核销均属此类），
  该分支下积分、库存、流水均不发生任何变化。

---

## 七、归还 API

### 7.1 提交归还申请

```http
POST /api/v1/return-orders
Content-Type: application/json
Authorization: Bearer <access_token>

{
  "product_id": 3001,
  "reason": "产品损坏无法继续使用"
}
```

**响应（201）：**
```json
{
  "code": 0,
  "message": "归还申请已提交",
  "data": {
    "order_id": 7001,
    "return_points": 50,
    "verification_code": "R7N4Q8W2",
    "verify_code_expires_at": "2026-08-01T11:00:00Z"
  }
}
```

### 7.2 管理员核验归还

```http
POST /api/v1/return-orders/{order_id}/verify
Content-Type: application/json
Authorization: Bearer <admin_token>

{
  "verification_code": "R7N4Q8W2",
  "approve": true,
  "notes": ""
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "归还核验通过",
  "data": {
    "order_id": 7001,
    "points_returned": 50,
    "product_status": "RECYCLING"
  }
}
```

---

## 八、碳账户 API

### 8.1 查询碳账户

```http
GET /api/v1/carbon-accounts/me
Authorization: Bearer <access_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "total_recycled_kg": 5.75,
    "total_carbon_reduction_kg": 14.44,
    "cycles_completed": 2,
    "badge_level": "SILVER",
    "level_progress": 65,
    "last_activity_at": "2026-08-01T10:30:00Z"
  }
}
```

### 8.2 查询积分流水

```http
GET /api/v1/points-transactions?status=CREDITED&page=1&page_size=20&sort_by=-created_at
Authorization: Bearer <access_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "id": 10001,
        "amount": 15,
        "balance_after": 320,
        "type": "EARN",
        "source_type": "RECYCLE",
        "description": "投放LDPE气泡膜0.15kg",
        "status": "CREDITED",
        "created_at": "2026-08-01T10:30:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total_items": 1,
      "total_pages": 1
    }
  }
}
```

---

## 九、管理后台 API

### 9.1 管理员登录

```http
POST /api/v1/admin/login
Content-Type: application/json

{
  "username": "admin",
  "password": "***"
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "admin_id": 1,
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "role": "SUPER_ADMIN",
    "display_name": "齐活林"
  }
}
```

### 9.2 数据看板

```http
GET /api/v1/admin/dashboard
Authorization: Bearer <admin_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "overview": {
      "total_recycled_kg": 1250.50,
      "total_carbon_reduction_kg": 3125.00,
      "total_users": 1520,
      "active_users_weekly": 280,
      "total_exchanges": 890,
      "avg_cycles": 1.3
    },
    "trends": {
      "daily_recycling_last_7_days": [
        {"date": "2026-07-25", "weight_kg": 12.5},
        {"date": "2026-07-26", "weight_kg": 15.2},
        {"date": "2026-07-27", "weight_kg": 18.0},
        {"date": "2026-07-28", "weight_kg": 22.1},
        {"date": "2026-07-29", "weight_kg": 19.5},
        {"date": "2026-07-30", "weight_kg": 14.8},
        {"date": "2026-07-31", "weight_kg": 16.3}
      ],
      "daily_exchange_last_7_days": [...]
    },
    "top_recovery_points": [
      {"rank": 1, "point_id": 1, "name": "快递驿站A", "recycled_kg": 320.5},
      {"rank": 2, "point_id": 2, "name": "宿舍楼B", "recycled_kg": 280.2}
    ],
    "material_distribution": [
      {"material": "LDPE", "percentage": 45.2},
      {"material": "HDPE", "percentage": 32.1},
      {"material": "PET", "percentage": 12.7}
    ],
    "pending_tasks": {
      "pending_verifications": 3,
      "low_stock_items": 2,
      "flagged_users": 1
    }
  }
}
```

### 9.3 用户管理

```http
GET /api/v1/admin/users?page=1&page_size=20&search=admin_user&status=ACTIVE&sort_by=-created_at
Authorization: Bearer <admin_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "id": 1001,
        "nickname": "环保达人",
        "avatar_url": "https://example.com/avatar.jpg",
        "mobile": "138****5678",
        "student_id": "2026****01",
        "total_recycled_kg": 5.75,
        "points_balance": 320,
        "carbon_level": "SILVER",
        "status": "ACTIVE",
        "registered_at": "2026-07-01T10:00:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total_items": 1520,
      "total_pages": 76
    }
  }
}
```

### 9.4 管理员调整积分

```http
POST /api/v1/admin/users/{user_id}/adjust-points
Content-Type: application/json
Authorization: Bearer <admin_token>

{
  "amount": -50,
  "reason": "重复兑换订单退款"
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "积分调整成功",
  "data": {
    "user_id": 1001,
    "previous_balance": 320,
    "adjusted_amount": -50,
    "new_balance": 270,
    "transaction_id": 10025
  }
}
```

### 9.5 回收点管理

```http
GET /api/v1/admin/recovery-points
Authorization: Bearer <admin_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "id": 1,
        "name": "快递驿站A",
        "address": "东区宿舍楼下",
        "manager_name": "张三",
        "opening_hours": "08:00-20:00",
        "status": "ACTIVE",
        "current_stock_kg": 45.2,
        "total_verifications": 280,
        "total_recycled_kg": 320.5,
        "recent_activity": "2026-08-01T10:30:00Z"
      }
    ]
  }
}
```

### 9.6 商品管理

```http
GET /api/v1/admin/exchange-items?is_active=true&category=OFFICE&page=1&page_size=20
Authorization: Bearer <admin_token>
```

**创建商品：**
```http
POST /api/v1/admin/exchange-items
Content-Type: application/json
Authorization: Bearer <admin_token>

{
  "name": "模块化循环单元板·收纳盒款",
  "description": "由回收塑料热压而成的模块化收纳盒...",
  "main_image_url": "https://example.com/products/storage-box.jpg",
  "required_points": 300,
  "stock_quantity": 50,
  "supply_type": "PARTNER_PICKUP",
  "category": "OFFICE",
  "is_active": true
}
```

`supply_type` 必填且仅接受 `PARTNER_PICKUP` / `VIRTUAL`；`SELF_OP`、未知值、
缺失均返回 400。更新接口（`PUT /api/v1/admin/exchange-items/{id}`）若携带
`supply_type` 走同一套校验，不能先建再改绕过。

### 9.7 订单管理

```http
GET /api/v1/admin/orders?status=PENDING&sort_by=-created_at&page=1&page_size=20
Authorization: Bearer <admin_token>
```

### 9.8 系统配置

```http
GET /api/v1/admin/configs
Authorization: Bearer <admin_token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "config_key": "carbon_reduction_coefficient_ldpe",
        "config_value": "2.52",
        "config_type": "NUMBER",
        "description": "LDPE再生减排系数 kg CO₂/kg"
      },
      {
        "config_key": "points_per_kg_clean",
        "config_value": "100",
        "config_type": "NUMBER",
        "description": "干净废塑每kg积分数"
      },
      {
        "config_key": "ai_recognition_limit_per_day",
        "config_value": "5",
        "config_type": "NUMBER",
        "description": "单用户每日AI识别次数上限"
      },
      {
        "config_key": "points_cap_per_day",
        "config_value": "500",
        "config_type": "NUMBER",
        "description": "单用户日积分收入上限"
      }
    ]
  }
}
```

**更新配置：**
```http
PUT /api/v1/admin/configs/{config_key}
Content-Type: application/json
Authorization: Bearer <admin_token>

{
  "config_value": "200"
}
```

---

## 十、M端（回收点管理员）API

### 10.1 管理员登录

```http
POST /api/v1/m/login
Content-Type: application/json

{
  "phone": "13800138000",
  "password": "点位管理员密码"
}
```

**响应（200）：** `data = { m_admin_id, role: "manager", token }`。
凭据校验：用 `phone` 命中 `recovery_points.contact_phone`，再校验关联
`users.password_hash` 的 bcrypt 密码；手机号不存在或密码错误统一返回 401，
不区分两种失败，避免枚举点位手机号。

### 10.2 扫描核验码

```http
POST /api/v1/m/verify-delivery
Content-Type: application/json
Authorization: Bearer <m_admin_token>

{
  "verification_code": "A7B9C3D1",
  "actual_weight_kg": 0.18
}
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "核验成功",
  "data": {
    "order_id": 5001,
    "user_nickname": "环保达人",
    "material_type": "LDPE",
    "points_awarded": 18,
    "status": "VERIFIED"
  }
}
```

### 10.3 登记库存

```http
POST /api/v1/m/stock
Content-Type: application/json
Authorization: Bearer <m_admin_token>

{
  "material_type": "LDPE",
  "weight_kg": 5.2,
  "notes": "今日站点入库"
}
```

**响应（201）：**
```json
{
  "code": 0,
  "message": "库存登记成功",
  "data": {
    "stock_id": 2001,
    "current_stock_kg": 45.2
  }
}
```

### 10.4 上报异常

```http
POST /api/v1/m/report-issue
Content-Type: application/json
Authorization: Bearer <m_admin_token>

{
  "issue_type": "HEAVY_POLLUTION",
  "order_id": 5002,
  "description": "发现混入生活垃圾",
  "images": ["https://example.com/issues/img1.jpg"]
}
```

---

## 十一、公共 API

### 11.1 回收点列表

```http
GET /api/v1/recovery-points?page=1&page_size=20&lat=39.9042&lng=116.4074&max_distance=5000
```

无需登录（公开路由）。

查询参数：
- `page` / `page_size`：分页，默认 1 / 20，`page_size` 上限 100；非法值回退默认。
- `lat` / `lng`：可选。两者都提供时按 haversine 距离升序，并按 `max_distance`（米，默认 5000）过滤；缺任一项则按名称分页列出 ACTIVE 点位。
- 数据来源为 `recovery_points` 表，只返回 `status=ACTIVE` 的真实点位，不含任何占位/硬编码点位。库内无数据时返回空列表（不是错误）。

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [
      {
        "id": 1,
        "name": "快递驿站A",
        "address": "东区宿舍楼下",
        "distance_m": 120,
        "lat": 39.9052,
        "lng": 116.4084,
        "opening_hours": "08:00-20:00",
        "status": "ACTIVE"
      }
    ],
    "pagination": {"total": 1, "page": 1, "page_size": 20, "total_pages": 1}
  }
}
```

`distance_m` 仅在提供 `lat`/`lng` 时出现。空库时 `items` 为 `[]`、`pagination.total` 为 0。

### 11.1.1 管理端创建回收点

```http
POST /api/v1/admin/recovery-points
Authorization: Bearer <admin token>

{
  "name": "快递驿站A",
  "address": "东区宿舍楼下",
  "lat": 39.9052,
  "lng": 116.4084,
  "opening_hours": "08:00-20:00",
  "capacity_per_day_kg": 100,
  "status": "ACTIVE"
}
```

**响应（201）：** `data.recovery_point` 为新建点位实体（含自增 `id`）。

校验口径（400 带可执行提示）：
- `name` 至少 2 个字符、`address` 至少 4 个字符；
- `lat`/`lng` 必须是非 0 的有效经纬度；
- `status` 只接受 `ACTIVE` / `INACTIVE`，缺省为 `ACTIVE`；
- `capacity_per_day_kg` 缺省 100，`opening_hours` 缺省 `08:00-20:00`。

### 11.2 首页动态

```http
GET /api/v1/feed/recent
Authorization: Bearer <token>
```

**响应（200）：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "today_total_recycled_kg": 25.5,
    "this_week_carbon_reduction_kg": 63.75,
    "total_participants": 180,
    "recent_activities": [
      {"action": "投放了LDPE气泡膜", "anonymous": true, "time_ago": "5分钟前"},
      {"action": "兑换了模块书架", "anonymous": true, "time_ago": "1小时前"}
    ]
  }
}
```

---

## 十二、错误码汇总

### 12.1 通用业务错误码

| 错误码 | HTTP | 说明 |
|--------|------|------|
| 0 | 200 | 成功 |
| 1001 | 404 | 资源不存在 |
| 1002 | 400 | 识别置信度过低 |
| 1003 | 400 | 库存不足 |
| 1004 | 400 | 积分不足 |
| 1005 | 400 | 自提码已过期 |
| 2001 | 401 | 未登录或Token无效 |
| 2002 | 401 | Token已过期，请刷新 |
| 3001 | 403 | 权限不足 |
| 4001 | 400 | 参数格式错误 |
| 4002 | 400 | 缺少必要参数 |
| 5001 | 500 | 数据库异常 |
| 5002 | 500 | AI服务调用失败 |
| 5003 | 500 | 消息队列异常 |
| 42901 | 429 | 请求频率超限 |

### 12.2 认证相关错误码

| 错误码 | 说明 |
|--------|------|
| 2001 | 未提供认证Token |
| 2002 | Token已过期 |
| 2003 | Token签名验证失败 |
| 2004 | Refresh Token已失效 |
| 2005 | 账号已被冻结 |

### 12.3 权限相关错误码

| 错误码 | 说明 |
|--------|------|
| 3001 | 无操作权限 |
| 3002 | 非管理员用户 |
| 3003 | 回收点管理员仅限查看本站数据 |
