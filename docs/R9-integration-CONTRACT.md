# R9 管理后台列表端点 · 接口契约草案（Interface Contract Draft）

> **作者**：许清楚（software-product-manager / Xu）
> **阶段**：R9 规划 — 接口契约细化（DESIGN PREP），**不写实现代码、不改任何源码**。
> **依据**：架构师裁决 `docs/R9-integration-ARCHITECTURE.md` §8（commit `a091088`）+ §2.2/§2.4；本仓库 `docs/api_spec.md`、`R8-admin-web-PRD.md`；真实后端读码审计（§1.6 软删前提修正）。
> **作用**：把 P0 后端方案（T1/T2/T3）落为**可直接实现**的接口契约，供 software-engineer 实现、供 httptest 契约测试（T4）断言、供前端（T5）接线。
> **关联**：`R9-integration-PRD.md`（产品目标/需求池）、`R9-integration-ARCHITECTURE.md`（设计/任务分解）。

---

## 0. 范围与前提

- **覆盖**：三个列表端点（`GET /admin/users` / `GET /admin/orders` / `GET /admin/exchange-items`）+ 商品软删恢复（`PUT /admin/exchange-items/:id`）的**查询契约**。
- **不覆盖**：CRUD 创建/更新的字段契约（沿用 R8 `api_spec.md`，R8 PRD 已逐字段对齐后端，commit `9f7805a`）；本草案只定义**查询参数**与**响应字段集**。
- **信封不变**：`{ code, message, data:{ items, pagination:{ page, page_size, total, total_pages } } }`；`total` = 应用 `WHERE` 之后的过滤总数，`total_pages` 据此计算。前端解包逻辑（`data.items` / `data.pagination.total`）无需改动。
- **风格**：全链路 `snake_case`，对齐本项目既有 `page_size` / `is_active` / `config_key`。
- **安全基元**：搜索/过滤值走 GORM 绑定参数（`?`）；排序字段**必须**在白名单内（GORM `Order()` 不转义列名，直接拼用户输入即注入）；每个端点强制 `, id ASC` 稳定 tiebreaker。
- ⚠ **前提修正（来自架构审计 §1.6-4，已核对源码）**：`ExchangeItemRepository.ListAdmin`（`exchange_item_repository.go:52-60`）**当前未**过滤 `is_active`；`is_active` 过滤属于 `ListActive`（`:23-31`）。故软删（`Delete` 置 `is_active=false`，`:75-78`）后项**仍出现在管理列表**。本草案据此将 items 列表改为「默认仅上架 + `is_active` 可选」，**不沿用「软删即自动隐藏」假设**。

---

## 1. 统一查询参数约定

### 1.1 分页（沿用，不变）

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | `1` | 1-based 页码 |
| `page_size` | int | `20` | 每页条数；后端硬上限建议 `100`，越界/非正 → `20` |

### 1.2 搜索 / 排序（新增）

| 参数 | 类型 | 适用端点 | 说明 |
|------|------|----------|------|
| `keyword` | string | users / orders / items | 跨字段模糊 `LIKE %kw%`（各端点映射字段见 §2）；空值跳过（兼容旧调用） |
| `status` | string | users / orders | 精确等值；枚举见 §2 |
| `category` | string | items | 商品分类精确等值（分类为小枚举，精确优于模糊） |
| `is_active` | bool/enum | items | 商品上下架；默认仅上架 `true`；`false`=仅已下架；`all`=全部 |
| `order_by` | string | 全部 | 排序字段，**必须 ∈ 白名单**，否则回退该端点默认方向 |
| `order_dir` | string | 全部 | `asc` \| `desc`（忽略大小写；非法/空 → 该端点默认方向） |

### 1.3 排序安全规则（强制，防 order-by 注入 + 分页稳定）

- `order_by` 值只允许出现在该端点白名单（前端字段名 → 真实列名映射，列名只来自白名单常量，可在白名单里做列名映射/脱敏）。
- `order_dir` 仅允许 `ASC` / `DESC` 两常量（大小写归一）。
- 最终 `ORDER BY <白名单列> <方向>, id ASC`（`id` 为强制稳定 tiebreaker，杜绝排序键重复导致跨页行重复/丢失）。
- **禁止** `fmt.Sprintf("... %s ...", userInput)` 拼任何 SQL 片段；`LIKE`/`=` 值一律 `?` 绑定。

---

## 2. 端点契约

### 2.1 `GET /api/v1/admin/users`

**Query**：`page` `page_size` `[keyword]` `[status]` `[order_by]` `[order_dir]`

- **搜索**：
  - `keyword` → `nickname LIKE %kw% OR phone LIKE %kw%`
  - `status` → `User.status` 精确，枚举 `{ ACTIVE, INACTIVE }`（模型默认 `ACTIVE`，`models.go:22`）
- **排序白名单**（字段 → 默认方向）：
  - `created_at` (desc) · `points_balance` (asc) · `carbon_level` (asc) · `id` (asc)
  - 最终：`ORDER BY <选定列> <方向>, id ASC`
- **响应 `data.items` 字段集**（User JSON tag，架构 §1.4，亦为契约漂移检测真源）：
  `id` `open_id` `nickname` `avatar_url` `phone` `role` `carbon_level` `points_balance` `total_recycled_kg` `invite_code` `status` `created_at` `updated_at`
- **边界**：`keyword` 空 → 跳过；`order_by` 不在白名单 → 用 `created_at desc`；`order_dir` 非法 → 用白名单默认方向；`status` 非法值 → 视为不过滤（或 400，由工程师在 T1 定，建议「非法枚举忽略」）。

### 2.2 `GET /api/v1/admin/orders`

**Query**：`page` `page_size` `[keyword]` `[status]` `[order_by]` `[order_dir]`

- **搜索**：
  - `keyword` → `order_no LIKE %kw%`
  - `status` → `ExchangeOrder.status` 精确
- **排序白名单**：
  - `created_at` (desc) · `total_points` (asc) · `status` (asc) · `id` (asc)
  - 最终：`ORDER BY <选定列> <方向>, id ASC`
- **响应 `data.items` 字段集**：
  `id` `order_no` `user_id` `item_id` `quantity` `total_points` `status` `pickup_point_id` `created_at` `updated_at`
- ⚠ **状态枚举裁决点（见 §4）**：后端当前生命周期仅 `PENDING`（创建，`mall_handler.go:84`）→ `COMPLETED`（确认提货，`mall_handler.go:128`）。本草案白名单先锁定 **`{ PENDING, COMPLETED }`**；`CANCELLED` 是否纳入 R9 见 §4 待架构师裁决。
- **边界**：同 §2.1。

### 2.3 `GET /api/v1/admin/exchange-items`

**Query**：`page` `page_size` `[keyword]` `[category]` `[is_active]` `[order_by]` `[order_dir]`

- **搜索**：
  - `keyword` → `name LIKE %kw%`（名称模糊）
  - `category` → `ExchangeItem.category` 精确
  - `is_active` → 默认 `true`（仅上架）；`false` = 仅已下架；`all` = 全部（含已下架）。复用 `ListActive` 范式（`exchange_item_repository.go:23-31`）。
- **排序白名单**：
  - `sort_order` (asc) · `created_at` (desc) · `required_points` (asc) · `stock_quantity` (asc) · `id` (asc)
  - 最终：`ORDER BY <选定列> <方向>, id ASC`
- **响应 `data.items` 字段集**：
  `id` `name` `description` `required_points` `stock_quantity` `category` `image_url` `is_active` `sort_order` `created_at` `updated_at`
- **软删恢复**：复用既有 `PUT /admin/exchange-items/:id`（`UpdateItem` 接受任意字段 map）传 `{ "is_active": true }` 即恢复，**无需新端点**。软删本身 = `DELETE /admin/exchange-items/:id` 置 `is_active=false`（保持逻辑软删，不引入硬删）。
- **边界**：`is_active` 非 `true/false/all` → 视为 `true`（默认仅上架）；其余同 §2.1。

---

## 3. 鉴权与错误边界

- 所有 `/admin/*` 端点需 `Authorization: Bearer <access_token>`，角色 `admin | super_admin`（`middleware/auth.go:115`）。
- 无 token → `401`；非 admin 角色 → `403`。
- 查询参数非法（如 `page_size` 超上限）→ 归一到安全默认值，**不**返回 SQL 错误细节；结构错误（如类型无法解析）由工程师在 T1/T2/T3 决定 400 或忽略。
- 响应信封统一 `code === 0` 成功；非 0 为业务/错误码（沿用 `pkg/response`）。

---

## 4. 待架构师裁决点（白名单枚举）

- **`orders.status` 是否纳入 `CANCELLED`**：后端当前订单生命周期为 `PENDING → COMPLETED`，**无取消路径/状态**。两个选项：
  - **(a) 草案白名单锁定 `{ PENDING, COMPLETED }`**——**本人推荐**：P0 只搜「真实存在」的状态，契约诚实、不引入不存在的状态值；`CANCELLED` 作为独立后续（补取消接口 + 状态枚举），可放 R9 P2 或后续迭代，避免 scope 扩张触及 `mall_handler` 订单生命周期。
  - **(b) R9 范围内顺手补 `CANCELLED` 状态 + 取消接口**：需改 `mall_handler`/订单状态机，超出「列表搜索排序」P0 核心，风险与工作量上升。
  - 请架构师在架构层面确认选 (a) 或 (b)；契约草案已按 (a) 落地，若选 (b) 我同步更新本草案 §2.2 与 §4。
- 其余白名单（users/items 的 `status`/`category`、各端点排序字段）均按架构 §2.4/§8 裁定，无需再议。

---

## 5. 契约测试断言要点（供 T4 `httptest` 实现）

> 依据架构 §3.2。所有断言在 `app.BuildApp(sqliteMemDB)`（T0 抽取）+ 种子数据上跑。

1. **登录链路**：`POST /api/v1/admin/login` 返回 `{ access_token, refresh_token, role, admin_id }` 形状；无 token → 401；非 admin → 403。
2. **列表通用**：各端点断言 `code===0`、`data.pagination.total` 为过滤后预期数、`page_size` 生效、`total_pages` 计算正确；`data.items` 为数组且 `len ≤ page_size`。
3. **搜索生效**：`users?keyword=138` → 每行 `phone` 含 `138`（或 `nickname` 命中）；`orders?keyword=ORD2024` → `order_no` 命中；`items?keyword=环保` → `name` 命中；`items?category=X` → 仅该分类。
4. **排序生效**：`order_by=points_balance&order_dir=desc` → `items` 按 `points_balance` 单调递减；`order_by=created_at&order_dir=asc` → 单调递增。
5. **字段契约（防 drift）**：`data.items[0]` 含 §2 该端点字段集全部 JSON tag（可用 Go 反射读 model JSON tag 作 expected，或比对 `contract.json`，见架构 §4）。
6. **tiebreaker**：构造同排序键多行，翻页无重复/丢失。
7. **items 上下架语义**：默认 `is_active=true` → 软删项不出现；`is_active=all` → 软删项出现；`PUT /admin/exchange-items/:id` 传 `{is_active:true}` 后该项重新出现在默认列表。
8. **dashboard 契约**：`GET /admin/dashboard` 返回 `{ pending_orders, recent_orders }`（既有，供冒烟串联）。

---

## 6. 与 R9 PRD 需求池映射

| 本草案覆盖 | PRD 条目 |
|------------|----------|
| §2 三端点服务端搜索/排序（白名单 + tiebreaker） | P0-1 |
| §2 前端接服务端参数（移除伪造过滤） | P0-2（前端 T5 接线依据） |
| §5 断言即契约，供 httptest 覆盖 login→list→edit 黄金链路 | P0-3 |
| §2 字段集 = 契约真源，供 vitest/反射 lint 比对 | P1-2 |
| §2.3 is_active 语义 + 恢复 | PRD Q3 / 架构 §8 Q4 |
| §1.3 排序安全规则 | PRD Q2（防 order-by 注入） |

---

### 附：给 team-lead 速览

- **统一参数**：`page`(默认1) / `page_size`(默认20) + `keyword`(模糊) / `status`(精确) / `category`(商品精确) / `is_active`(商品默认上架) / `order_by`+`order_dir`(白名单+`id ASC` tiebreaker)。
- **三端点白名单已锁**：users(nickname|phone + ACTIVE/INACTIVE；排 created_at/points_balance/carbon_level/id)、orders(order_no + status；排 created_at/total_points/status/id)、items(name+category+is_active；排 sort_order/created_at/required_points/stock_quantity/id)。
- **信封不变**，仅 `total` 为过滤后总数。
- **唯一待裁决**：orders 是否加 `CANCELLED`（草案先锁 PENDING/COMPLETED，推荐不扩 scope）。
- **软删前提已修正**：ListAdmin 当前不过滤 is_active，R9 改为默认仅上架 + 可选，恢复复用 PUT。
