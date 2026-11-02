# R9 管理后台联调 / 列表搜索排序 — 架构设计 + 任务分解

> **作者**：高见远（software-architect / Bob）
> **阶段**：R9 规划 — 仅研究 + 设计准备（RESEARCH + DESIGN PREP），**不写实现代码、不改任何源码**。
> **依据**：R8 验收复核结论（已通过读码核实）+ 真实后端契约审计 + gin-vue-admin / go-admin / GoAdmin 列表查询范式调研。
> **关联文档**：`R8-admin-web-ARCHITECTURE.md`、`docs/api_spec.md`、`INTEGRATION_CHECKLIST.md`。

---

## 0. 审计方法与范围

- 方法：静态读码（`Read`/`Grep`）+ 开源框架范式调研（`WebSearch`）。未运行服务、未改动任何源文件。
- 已逐行读取的关键文件：
  - `backend/cmd/server/main.go`（路由注册）
  - `backend/internal/handler/admin_handler.go`、`user_handler.go`、`auth_handler.go`、`mall_handler.go`
  - `backend/internal/model/models.go`
  - `backend/internal/repository/{user,exchange_order,exchange_item,base}_repository.go`
  - `backend/pkg/response/response.go`、`pkg/jwt/token.go`、`internal/middleware/auth.go`
  - `frontend-mini-component/src/api/admin.js`、`src/api/index.js`、`src/views/{UserListView,OrderListView,ExchangeItemView}.vue`
  - `backend/go.mod`（依赖，确认 `glebarez/sqlite` 可用）

---

## 1. 真实后端契约审计摘要（Real backend audit summary）

### 1.1 管理端路由总表（`cmd/server/main.go:164-178`）

`admin` 组挂载于 `/api/v1/admin`，统一中间件 `middleware.AdminAuth()`（`main.go:165`），要求 `role == admin | super_admin`（`middleware/auth.go:115`）。

| METHOD | PATH | Handler | 定义位置 | 分页 | 搜索/排序 |
|--------|------|---------|----------|------|-----------|
| GET | `/admin/dashboard` | `adminHandler.GetDashboard` | `admin_handler.go:43-53` | 否 | 否 |
| GET | `/admin/users` | `userHandler.ListUsers` | `user_handler.go:65-76` | ✅ page/page_size | ❌ |
| POST | `/admin/users/:id/adjust-points` | `userHandler.AdjustPoints` | `user_handler.go:79-98` | 否 | 否 |
| GET | `/admin/recovery-points` | `adminHandler.ListRecoveryPoints` | `admin_handler.go:56-64` | 全量 | 否 |
| GET | `/admin/exchange-items` | `adminHandler.ListAdminItems` | `admin_handler.go:98-109` | ✅ page/page_size | ❌ |
| POST | `/admin/exchange-items` | `adminHandler.CreateItem` | `admin_handler.go:112-143` | 否 | 否 |
| PUT | `/admin/exchange-items/:id` | `adminHandler.UpdateItem` | `admin_handler.go:146-172` | 否 | 否 |
| DELETE | `/admin/exchange-items/:id` | `adminHandler.DeleteItem` | `admin_handler.go:175-189` | 否 | 否 |
| GET | `/admin/orders` | `adminHandler.ListOrders` | `admin_handler.go:191-203` | ✅ page/page_size | ❌ |
| GET | `/admin/configs` | `adminHandler.ListConfigs` | `admin_handler.go:67-75` | 全量 | 否 |
| PUT | `/admin/configs/:key` | `adminHandler.UpdateConfig` | `admin_handler.go:78-95` | 否 | 否 |

**结论（已核实）**：三个列表端点 `GET /admin/users`、`GET /admin/orders`、`GET /admin/exchange-items` **全部只读 `page` / `page_size`，无 search、无 sort**。这与 R8 验收结论一致——管理控制台目前只能分页，搜索是前端当前页过滤（见 §1.7），跨页失效。

### 1.2 三个目标列表端点的真实实现（逐行）

**`ListUsers`**（`user_handler.go:65-76`）
```go
page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
users, total, err := h.userService.ListUsers(page, pageSize)  // → userRepo.ListAdmin
response.Paginated(c, users, total, page, pageSize)
```
链路：`UserHandler.ListUsers` → `UserService.ListUsers`（`user_service.go:81-83`）→ `UserRepository.ListAdmin`（`user_repository.go:126-134`）。**无 q/status/sort/order 参数。**

**`ListOrders`**（`admin_handler.go:191-203`）
```go
page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
orders, total, err := h.exchangeOrderRepo.ListAll(page, pageSize)  // 直接调 repo
response.Paginated(c, orders, total, page, pageSize)
```
链路直达 `ExchangeOrderRepository.ListAll`（`exchange_order_repository.go:64-72`）。**无 search/sort。**

**`ListAdminItems`**（`admin_handler.go:98-109`）
```go
page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
items, total, err := h.exchangeItemRepo.ListAdmin(page, pageSize)  // 直接调 repo
response.Paginated(c, items, total, page, pageSize)
```
链路直达 `ExchangeItemRepository.ListAdmin`（`exchange_item_repository.go:52-60`）。**无 search/sort。**

> 注意链路不一致：`users` 经 `service` 层，`orders`/`items` 在 handler 内直接调 `repo`。R9 建议统一经由一个共享查询构造 helper（见 §2.5），无论走 service 还是 repo，安全规则只在一处。

### 1.3 响应信封（已验证，无需改动）

`pkg/response/response.go:74-99`：

- `PaginatedResponse` 产出：
  ```json
  { "code": 0, "message": "success",
    "data": { "items": [ ... ],
              "pagination": { "page": 1, "page_size": 20, "total": 100, "total_pages": 5 } } }
  ```
- 关键确认：**字段名是 `total`**（不是 `total_items`），位于 `response.go:88`。`Paginated`（`response.go:97-99`）是对 `int64` 总数的薄包装。
- 前端消费侧：`src/api/index.js` 响应拦截器调用 `unwrap(envelope)` 返回 `data` 部分；故 `UserListView.vue:92-93` 用 `data.items` 与 `data.pagination.total`。**R9 保持信封不变，仅让 `total` 反映「过滤后」数量。**

### 1.4 模型权威 JSON 字段（`internal/model/models.go`）

| 模型 | 关键 JSON tag | 行号 |
|------|---------------|------|
| `User` | `id`, `open_id`, `nickname`, `avatar_url`, `phone`, `role`, `carbon_level`, `points_balance`, `total_recycled_kg`, `invite_code`, `status`, `created_at`, `updated_at` | `models.go:8-26` |
| `ExchangeItem` | `id`, `name`, `description`, `required_points`, `stock_quantity`, `category`, `image_url`, `is_active`, `sort_order`, `created_at`, `updated_at` | `models.go:142-154` |
| `RecoveryPoint` | `id`, `name`, `address`, `contact_phone`, `manager_user_id`, `current_stock_kg`, `latitude`, `longitude`, `status`(string ACTIVE/INACTIVE), `created_at`, `updated_at` | `models.go:109-121` |
| `ExchangeOrder` | `id`, `order_no`, `user_id`, `item_id`, `quantity`, `total_points`, `status`, `pickup_point_id`, `created_at`, `updated_at` | `models.go:159-170` |
| `SysConfig` | `id`, `config_key`, `config_value`, `description`, `created_at`, `updated_at` | `models.go:188-195` |

> 简报所述字段（`points_balance`、`carbon_level`、`phone`、`open_id`、`required_points`、`stock_quantity`、`image_url`、`is_active`、`sort_order`、`latitude`、`longitude`、`status`、`total_points`、`order_no`、`user_id`、`item_id`、`config_key`、`config_value`）**全部与代码一致**，已采纳。

### 1.5 仓储层可用方法（无需新表 / 迁移即可实现 search/sort）

| 方法 | 位置 | 说明 |
|------|------|------|
| `UserRepository.ListAdmin(page, pageSize)` | `user_repository.go:126-134` | `Count` 全量 + `Order(created_at DESC)` + Offset/Limit |
| `ExchangeOrderRepository.ListAll(page, pageSize)` | `exchange_order_repository.go:64-72` | 同上 |
| `ExchangeItemRepository.ListAdmin(page, pageSize)` | `exchange_item_repository.go:52-60` | `Count` + `Order(sort_order ASC, created_at DESC)` |
| `ExchangeOrderRepository.ListByUserID(userID, page, pageSize)` | `exchange_order_repository.go:53-61` | **既有 WHERE 范式**：`Where("user_id = ?", userID)` |
| `ExchangeItemRepository.ListActive(page, pageSize)` | `exchange_item_repository.go:23-31` | **既有 WHERE 范式**：`Where("is_active = ?", true)` |
| `BaseRepository.List / Count` | `base_repository.go:29-46` | 通用 `cond...` 条件 |

**结论**：所有可搜 / 可排字段都已存在为列。`search/sort` 只需在现有 `List*` 方法上追加 `Where` / `Order` 子句，**零数据库迁移（zero migration）**。其中 `LIKE` 与等值过滤可直接复用 `ListByUserID` / `ListActive` 既有的安全参数化写法。

### 1.6 审计修正（与任务简报不符之处，务必澄清）

1. 简报称端点位于 `admin_handler.go` 且名为 `ListUsers` / `ListExchangeItems`。**实际**：`ListUsers` 在 `user_handler.go`（非 admin_handler.go），商品端点真实方法名是 `ListAdminItems`（非 `ListExchangeItems`）。本设计以真实代码位置为准。
2. 简报称「三端点只读 page/page_size」——**核实为真**。
3. 响应信封 `total` 字段名——**核实为真**（非 `total_items`）。
4. **软删前提错误（重要）**：PRD §0 称「`ListAdmin`（`:27-29`）已 `Where("is_active = ?", true)` 过滤」。实测 `:27-29` 位于 `ListActive`（`:23-31`），**并非 `ListAdmin`**；`ListAdmin`（`:52-60`）**没有任何 `is_active` 过滤**，且 `admin` 组的 `ListAdminItems`（`admin_handler.go:98-109`）调用的正是 `ListAdmin`。因此当前软删（`Delete` 置 `is_active=false`，`:75-78`）后，该项**仍会出现在管理列表**（仅 `is_active=false`），并非「自动消失」。R9 须修正：`ListAdmin` 默认仅返回上架项 + 支持 `is_active` 参数 + 提供恢复能力（见 §2.4 items 与 §8 Q3/Q4）。

### 1.7 前端现状（gap 根因）

- `UserListView.vue:77-86`：`filtered` 计算属性对「当前页 `users.value`」做客户端 `filter`（注释明写「前端当前页过滤（后端未实现 search）」「过滤只在当前页生效」）——**跨页搜索失效**，是 R9 要修的核心 gap。
- `OrderListView.vue` / `ExchangeItemView.vue`：完全没有搜索框，仅分页。
- 前端 API 层 `src/api/admin.js:9-46` 的 `listUsers/listOrders/listExchangeItems` 仅传 `{ page, page_size }`，尚未支持搜索参数。

---

## 2. R9 设计：服务端 search + sort（列表端点）

### 2.1 设计原则

- 在**现有 1-based 分页 + `Paginated` 信封**上扩展，不破坏既有字段、不改响应结构。
- **零迁移**：全部在现有列上完成。
- **安全参数化**：值走 GORM 绑定参数；排序字段走白名单（防注入）。
- **复用既有范式**：`ListByUserID` / `ListActive` 的 `Where("col = ?", val)` 写法。

### 2.2 统一查询参数约定（前端发 / 后端收）

沿用的分页参数（不变）：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | `1` | 1-based 页码 |
| `page_size` | int | `20` | 每页条数（建议上限 100，后端校验） |

新增搜索 / 排序参数：

| 参数 | 类型 | 说明 | 适用端点 |
|------|------|------|----------|
| `keyword` | string | 跨字段关键字，模糊 `LIKE %keyword%`（各端点映射字段见 §2.4） | users / orders / items |
| `status` | string | 精确等值过滤（状态枚举见 §2.4） | users / orders |
| `category` | string | 商品分类精确过滤（仅 exchange-items） | items |
| `is_active` | bool | 商品上下架过滤（仅 exchange-items；默认仅返回上架项，见 §2.4） | items |
| `order_by` | string | 排序字段名，**必须在白名单内**（防 order-by 注入） | users / orders / items |
| `order_dir` | string | `asc` \| `desc`（忽略大小写，默认见 §2.4） | users / orders / items |

**命名依据（don't reinvent wheels）**：
- gin-vue-admin：统一 `PageInfo{page,pageSize}` + `OrderKey string` + `Desc bool`；模糊用 `db.Where("nick_name LIKE ?", "%"+kw+"%")`（值绑定，非拼 SQL）。
- go-admin：每个资源 `XxxPageReq`（`GetPageIndex()`/`GetPageSize()`）+ `Search` 结构体；返回 `PageOK(list, count, pageIndex, pageSize)`（1-based）。
- GoAdmin：URL 参数 `__page` / `__pageSize` / `__sort` / `__sort_type`。
- 本项目已固定 `page`/`page_size` 与 `pagination` 信封，故新增 `keyword`/`status`/`category`/`is_active`/`order_by`/`order_dir`，全链路 snake_case 与既有风格一致。

### 2.3 响应形状（不变）

仍为 `response.Paginated`：
```json
{ "code": 0, "message": "success",
  "data": { "items": [ ... ],
            "pagination": { "page": 1, "page_size": 20, "total": <过滤后总数>, "total_pages": 5 } } }
```
**唯一语义变化**：`total` / `total_pages` 反映「应用 WHERE 之后的过滤结果」（Count 必须在 WHERE 之后执行）。前端解包逻辑（`data.items` / `data.pagination.total`）无需改动。

### 2.4 各端点可搜 / 可排字段（白名单）

**users — `GET /api/v1/admin/users`**
- 可搜 `keyword` → `nickname LIKE %keyword% OR phone LIKE %keyword%`
- 精确 `status` → `User.status ∈ {ACTIVE, INACTIVE}`（模型默认 `ACTIVE`，`models.go:22`）
- 可排白名单（列名→默认方向）：`created_at`(desc)、`points_balance`(asc)、`carbon_level`(asc)、`id`(asc)
- **强制稳定序**：`ORDER BY` 末尾固定追加 `, id ASC` 作为 tiebreaker，避免排序键重复时跨页重复/丢失行。

**orders — `GET /api/v1/admin/orders`**
- 可搜 `keyword` → `order_no LIKE %keyword%`
- 精确 `status` → `ExchangeOrder.status`。后端确认枚举仅 `PENDING`（创建，`mall_handler.go:84`）、`COMPLETED`（确认提货，`mall_handler.go:128`），**无 `CANCELLED` 状态/路径**。R9 P0 `status` 白名单 = `{PENDING, COMPLETED}`（诚实反映真实域模型，不引入不存在的状态值）。`CANCELLED` 推迟至 P2/后续迭代，届时需配套补「取消接口 + 状态机迁移 + 枚举 + 前端筛选」端到端能力（见 §6 风险 #1）。
- 可排白名单：`created_at`(desc)、`total_points`(asc)、`status`(asc)、`id`(asc)
- **强制稳定序**：末尾固定追加 `, id ASC` tiebreaker。

**items — `GET /api/v1/admin/exchange-items`**
- 可搜 `keyword` → `name LIKE %keyword%`（按名称模糊）
- 精确 `category` → `ExchangeItem.category` 等值（分类为小枚举，精确匹配比模糊更实用）
- 精确 `is_active` → `bool`（默认**仅返回上架项** `is_active=true`；传 `false` 仅返回已下架；传 `all` 返回全部）。复用 `ListActive` 范式（`exchange_item_repository.go:23-31`）。
- 可排白名单：`sort_order`(asc)、`created_at`(desc)、`required_points`(asc)、`stock_quantity`(asc)、`id`(asc)
- **强制稳定序**：末尾固定追加 `, id ASC` tiebreaker。
- ⚠ 软删语义修正：详见 §1.6 第 4 条与 §8 Q3/Q4——`ListAdmin`（`:52-60`）**当前并未过滤 `is_active`**，R9 将改为「默认仅上架 + `is_active` 可选」并支持恢复。

### 2.5 GORM 查询构造草图（安全参数化，伪代码，不落地）

> 仅描述构造方式与边界，不写实现文件。

**新增统一 DTO**：`backend/internal/dto/list_query.go`
```go
type ListQuery struct {
    Page, PageSize int
    Keyword   string // 跨字段关键字（各端点映射字段见 §2.4）
    Status    string // 精确状态
    Category  string // 商品分类（仅 items）
    IsActive  *bool  // 商品上下架（仅 items，nil=默认仅上架）
    OrderBy   string // 排序字段（白名单，见 Apply 的 allowedSort）
    OrderDir  string // asc | desc
}
// ParseListQuery(c *gin.Context) ListQuery —— 用 c.DefaultQuery 解析并归一化：
//   keyword/category/status 直接取（空值跳过，兼容旧调用）
//   order_dir 转小写 trim，非 asc/desc → 空（由白名单决定默认方向）
//   page_size 越界/非正 → 20；可加硬上限（如 100）
```

**新增共享 helper**：`backend/internal/repository/list_query.go`
```go
// Apply 在已选模型的 *gorm.DB 上追加 搜索/过滤/排序/分页。
// allowedSort: 前端字段名 → 真实列名（白名单 + 列名映射/脱敏）。
func Apply(db *gorm.DB, q dto.ListQuery, allowedSort map[string]string) *gorm.DB {
    // 1) 关键字模糊（值绑定，绝不拼进 SQL 串）
    if q.Keyword != "" {
        like := "%" + q.Keyword + "%"
        db = db.Where("nickname LIKE ?", like).Or("phone LIKE ?", like) // users 例
    }
    if q.Category != "" { db = db.Where("category = ?", q.Category) }   // items 例
    // 2) 等值过滤（绑定）
    if q.Status != "" { db = db.Where("status = ?", q.Status) }
    if q.IsActive != nil { db = db.Where("is_active = ?", *q.IsActive) }
    // 3) 排序 —— 必须白名单（GORM Order() 不转义列名，直接拼用户输入即注入）
    col, ok := allowedSort[q.OrderBy]
    if !ok { col = allowedSort["__default__"] }
    dir := "ASC"
    if strings.EqualFold(q.OrderDir, "desc") { dir = "DESC" }
    db = db.Order(col + " " + dir + ", id ASC") // col 只来自白名单；dir 只取两常量；id 为稳定 tiebreaker
    // 4) 分页
    db = db.Offset((q.Page-1)*q.PageSize).Limit(q.PageSize)
    return db
}
```

**SQL 注入风险小结（重点）**：
- `LIKE` / `=` 的值用 `?` 占位绑定 → **安全**。
- `Order(col + " " + dir)`：列名 `col` 只能来自白名单 map（键=前端字段名，值=真实列名，可在白名单里做列名映射/脱敏），方向 `dir` 仅允许 `ASC`/`DESC` 两常量 → **杜绝列名注入**。
- **禁止** `fmt.Sprintf("... %s ...", userInput)` 拼任何 SQL 片段。

三个端点共用 `Apply`，差异只在 `allowedSort` 表 + 可搜字段 + 是否 `status`/`is_active`。

### 2.6 可测试性前置（供 T4 契约测试）

当前路由在 `cmd/server/main.go:103-198` 内联构建。建议抽取：
```go
// backend/internal/app 或 router.go
func BuildApp(db *gorm.DB) *gin.Engine { /* 原 main() 内 r := gin.Default()... 路由注册 */ }
```
`main()` 仅负责：加载配置 → 建 MySQL 连接 → `r := app.BuildApp(db)` → `r.Run()`。
- 好处：契约测试可用 **sqlite 内存库** 构建同一引擎，零 MySQL 依赖。
- `go.mod:7` 已含 `github.com/glebarez/sqlite v1.11.0`（纯 Go，无 cgo），CI 直接可用。

---

## 3. 联调冒烟测试设计（Integration smoke-test design）

### 3.1 方案选型

| 方案 | 说明 | 取舍 |
|------|------|------|
| **Go `httptest` 契约测试（推荐）** | 后端内建测试，sqlite 内存库 + `httptest.NewRecorder` | ✅ 与现有测试风格一致（`pkg/response/response_test.go` 已用）；✅ CI 无浏览器/无 MySQL；✅ 直接断言前端真正消费的响应形状；✅ 覆盖 login→dashboard→list→edit |
| Postman / Newman | 集合 + CI runner | ⚠ 需起真实服务，环境依赖重，断言表达弱 |
| Playwright E2E | 真浏览器走 UI | ⚠ 慢、脆、需前后端同时起，仅适合少数 golden path |

**为什么选 `httptest`**：它把「前端消费契约」固化进后端测试——断言 `data.items` / `data.pagination.total` / 字段 JSON tag，等于前后端契约的单一事实源测试；可毫秒级并行、进 CI、无需 Docker。

### 3.2 `httptest` 契约测试设计

- **位置**：`backend/internal/contract/contract_test.go`（新建 pkg）。
- **步骤**：
  1. `r := app.BuildApp(sqliteMemDB)`（复用 §2.6 抽取）。
  2. `db.AutoMigrate(&User{}, &ExchangeItem{}, &ExchangeOrder{}, ...)` + 注入种子（每类若干行，含可搜关键字，如 phone 含 `138`、order_no 含 `ORD2024`、name 含「环保」）。
  3. 生成 admin token（免登捷径，验证鉴权契约）：
     ```go
     jwt.Init("test-secret")
     tok, _ := jwt.GenerateAccessToken(1, "admin") // pkg/jwt/token.go:76-78
     // AdminAuth 要求 role=admin|super_admin（middleware/auth.go:115）
     ```
  4. 示例请求：
     ```go
     req := httptest.NewRequest("GET", "/api/v1/admin/users?page=1&page_size=5&keyword=138&order_by=points_balance&order_dir=desc", nil)
     req.Header.Set("Authorization", "Bearer "+tok)
     w := httptest.NewRecorder(); r.ServeHTTP(w, req)
     ```
  5. **断言**：
     - `w.Code == 200`；`body.code == 0`
     - `data.pagination.total == 过滤后预期数`；`page_size == 5`；`total_pages` 计算正确
     - `data.items` 为数组且 `len ≤ 5`
     - 搜索生效：`keyword=138` 时每行 `phone` 含 `138`（或 `nickname` 命中）
     - 排序生效：`order_by=points_balance&order_dir=desc` 时 `items` 按 `points_balance` 递减
     - **字段契约**：每行含 `points_balance` / `phone` / `nickname` / `created_at` 等 JSON tag（防 contract drift，见 §4）
  6. 同法覆盖 `orders`（`keyword=order_no`、`status=PENDING`）、`items`（`keyword=name`、`category`、`is_active`）。
  7. `dashboard` 契约：`GET /admin/dashboard` 返回 `{pending_orders, recent_orders}`。
  8. `edit` 契约：`POST /admin/exchange-items` 创建后出现在列表；`PUT /admin/exchange-items/:id` 返回更新后 item。
  9. **登录链路（推荐）**：先打 `POST /api/v1/admin/login` 校验返回 `{access_token, refresh_token, role, admin_id}` 形状，再带 token 访问列表；验证边界：无 token → 401（`middleware/auth.go:101`）、非 admin → 403（`:116`）。

### 3.3 轻量端到端（开发期可选，不进 CI）

项目根已有 `docker-compose.yml`。开发期可 `docker compose up` 起 MySQL + 后端 + 前端（Vite `:5173`），手动走 login→dashboard→list→edit，作为 `httptest` 之外的补充验证。

---

## 4. 契约漂移加固（Contract-drift hardening）

### 4.1 问题

前端按后端 JSON tag 取字段（`points_balance` 等）。后端若改/拼错 tag，前端静默 `undefined`。R8 已发生（见 commit `9f7805a`「对齐管理后台视图字段名与真实后端契约」），需防复发。

### 4.2 方案（务实，单一事实源为主）

**A（推荐）——反射派生 + 漂移测试（零额外 fixture 维护）**
- 在 `contract_test.go` 中用 Go 反射读取 `model.User` / `ExchangeItem` / `ExchangeOrder` 的 JSON tag 集合，作为 expected keys。
- 请求端点、解析 `data.items[0]`，断言「每个 expected key 都存在」；可选断言「无未知 key」（扩展字段走白名单豁免）。
- 好处：模型即契约，后端改 tag 时测试自动失败；无需维护独立 fixture 文件。

**B（可选，人工可读）——生成 JSON Schema**
- 提供 `make gen-contract`（小工具 `go run`）反射 models，输出 `backend/testdata/contract.json`（每端点 expected 字段 + 类型），提交入库。
- 加一个测试比对「实时响应 keys」与 `contract.json`，diff 即漂移。
- 前端可引用该 JSON 作为 TS 类型生成输入，进一步打通前后端。

**推荐 A 为主、B 为辅**，两者都跑在 `httptest` 内，CI 门槛低。

### 4.3 命名一致性约定

前后端字段名强制 = 后端 model JSON tag（snake_case）。前端 TS 接口从 `contract.json` / 反射结果生成，**禁止手写与后端不一致的字段名**（从根本上消除 §1.7 的漂移）。

---

## 5. 任务分解 T0–T6（按依赖排序，标注后端 / 前端）

| ID | 任务 | 涉及层 | 关键文件 | 依赖 | 优先级 |
|----|------|--------|----------|------|--------|
| **T0** | 前置：抽取 `BuildApp(db)` 便于测试 | 后端 | `cmd/server/main.go`（抽 `internal/app` 或 `router.go`） | — | P0 |
| **T1** | 后端：用户列表 search/sort | 后端 | `internal/dto/list_query.go`(新)、`internal/repository/list_query.go`(新 helper)、`user_repository.go`(扩 `ListAdmin`→`ListAdminFilter`)、`user_service.go`(`ListUsers` 透传)、`user_handler.go`(解析 `keyword/status/order_by/order_dir`) | T0 | P0 |
| **T2** | 后端：订单列表 search/sort | 后端 | `exchange_order_repository.go`(扩 `ListAll`→`ListAllFilter`)、`admin_handler.go`(`ListOrders` 解析) | T0 | P0 |
| **T3** | 后端：商品列表 search/sort | 后端 | `exchange_item_repository.go`(扩 `ListAdmin`→`ListAdminFilter`：`ListAdmin` 默认仅返回上架项 + `is_active`/`category` 可选)、`admin_handler.go`(`ListAdminItems` 解析 `keyword/category/is_active/order_by/order_dir`，并复用 `UpdateItem` 支持 `is_active` 恢复) | T0 | P0 |
| **T4** | 后端+测试：httptest 契约测试 + 漂移检测 | 后端 | `internal/contract/contract_test.go`(新)、`testdata/contract.json`(可选，B 方案) | T1, T2, T3 | P1 |
| **T5** | 前端：搜索 / 排序 UI 接线 | 前端 | `src/api/admin.js`(扩 `listUsers/listOrders/listExchangeItems` 支持 `keyword/status/category/is_active/order_by/order_dir`)、`src/views/UserListView.vue`(移除前端 filter，接 `keyword`+排序)、`src/views/OrderListView.vue`(加搜索框+`status`+排序)、`src/views/ExchangeItemView.vue`(加搜索框+`category`+`is_active`+排序+恢复按钮) | T1, T2, T3 | P1 |
| **T6** | 后端+前端：覆盖率 & lint & 联调文档 | 双端 | `go test` 覆盖率（handler/repository 关键路径 ≥80%）、eslint/vue-tsc、`INTEGRATION_CHECKLIST.md` / README 联调步骤更新 | T1–T5 | P2 |

### 依赖图

```mermaid
graph TD
    T0[ T0 抽取 BuildApp ] --> T1[ T1 用户 search/sort ]
    T0 --> T2[ T2 订单 search/sort ]
    T0 --> T3[ T3 商品 search/sort ]
    T1 --> T4[ T4 httptest 契约测试 ]
    T2 --> T4
    T3 --> T4
    T1 --> T5[ T5 前端搜索UI ]
    T2 --> T5
    T3 --> T5
    T4 --> T6[ T6 覆盖率/lint/文档 ]
    T5 --> T6
```

---

## 6. 风险与开放问题

1. **订单 status 枚举（已裁决：选项 (a) 不扩 scope）**：后端仅 `PENDING` / `COMPLETED`（`mall_handler.go:84,128`），订单生命周期为 `PENDING→COMPLETED`，**无取消路径/状态**。R9 P0 的 `status` 白名单锁定为 `{PENDING, COMPLETED}`，诚实反映真实域模型——不在契约中引入不存在的 `CANCELLED`（否则要么成为死配置、要么需改动 `mall_handler` 状态机，属扩 scope）。`CANCELLED` 作为独立后续能力，推迟至 P2/后续迭代：届时需端到端补「取消接口 + 状态机迁移 + 枚举 + 前端筛选」。前端 R8 若已渲染 `CANCELLED` 筛选项，属前端契约对齐债，由 R9 前端任务收敛，不回压到后端契约。
2. **`LIKE` 性能**：`nickname` / `phone` / `order_no` 目前无索引，千万级数据量会慢。当前阶段数据量小可接受；如需可加前缀索引或迁移到全文检索。列为已知限制。
3. **`is_active` 过滤**：商品端点已有 `is_active` 列与 `ListActive` 范式，直接复用即可。
4. **链路一致性**：`users` 经 service 层、`orders`/`items` 直接调 repo；R9 通过共享 `Apply` helper 收敛安全规则，避免分散实现。

---

## 8. 后端契约确认（Q1–Q8 裁决 · 回应 PRD §2.4.3）

> 以下裁决基于真实代码审计（见 §1）与 gin-vue-admin / go-admin / GoAdmin 范式，作为 P0 后端方案与前端接口契约草案的权威依据。参数命名统一 **snake_case**，对齐本项目既有 `page_size` / `is_active` / `config_key` 风格。

- **Q1 搜索字段白名单（确认 + 微调）**：
  - `users`：`keyword` → `nickname LIKE %kw% OR phone LIKE %kw%` ✅ 采纳。
  - `orders`：`keyword` → `order_no LIKE %kw%` + `status` 精确 ✅ 采纳。
  - `exchange-items`：`keyword` → `name LIKE %kw%`（名称模糊）+ **`category` 精确**（新增，分类为小枚举，精确比模糊更实用）。即把 PRD 的「`keyword`(name)/`category`」拆为一个模糊参数 + 一个精确参数，比合并模糊更可控。
- **Q2 可排序列白名单（确认 + 加固）**：采纳 PRD 建议集合，并**额外追加 `id` 作为强制稳定 tiebreaker**（每个端点 `ORDER BY ... , id ASC`）。理由：当排序键存在重复值（如大量同 `created_at`、同 `status`）时，无 tiebreaker 会导致跨页行重复/丢失，破坏分页正确性。最终白名单见 §2.4：
  - `users`：`created_at`(默认 desc)、`points_balance`、`carbon_level`、`id`
  - `orders`：`created_at`(默认 desc)、`total_points`、`status`、`id`（`status` 白名单 = `{PENDING, COMPLETED}`，`CANCELLED` 不纳入 P0，推迟 P2，见 §6）
  - `exchange-items`：`sort_order`(默认 asc)、`created_at`(默认 desc)、`required_points`、`stock_quantity`、`id`
  - **所有排序字段必须白名单校验**（GORM `Order()` 不转义列名，直接拼用户输入即注入）；方向仅取 `ASC`/`DESC` 常量。
- **Q3 排序参数命名（裁决）**：**采用 `order_by` + `order_dir`**（snake_case，对齐本项目契约），**不采用** gin-vue-admin 的 `orderKey`+`desc` camelCase。检索参数统一命名 `keyword`（非 `q`），保持全链路 snake_case 一致。
- **Q4 软删语义（裁决 + 修正前提）**：
  - 保持逻辑软删（`Delete` 置 `is_active=false`，`:75-78`），**不引入硬删**。
  - **修正 PRD 错误前提**：`ListAdmin`（`:52-60`）当前**未**过滤 `is_active`，故软删后该项**仍出现在列表**（PRD §0 的 `:27-29` 实为 `ListActive`）。R9 将 `ListAdmin` 改为**默认仅返回上架项**（`is_active=true`），并支持 `is_active` 参数：`false`→仅已下架、`all`→全部。
  - **恢复能力**：复用既有 `PUT /admin/exchange-items/:id`（`UpdateItem` 接受任意字段 map）传 `{is_active: true}` 即可恢复，**无需新端点**。前端对 `is_active=false` 行展示「已下架」徽标 +「上架/恢复」按钮。
  - 结论：默认「删除→从列表消失」（满足用户故事 #5），但运维可通过「显示已下架」找回并恢复，兼顾确定反馈与可审计。
- **Q5 信封不变（确认）**：列表响应继续 `{items, pagination{page, page_size, total, total_pages}}`，**不改**为 gin-vue-admin 的 `list/total`。`total` 反映过滤后总数。
- **Q6 冒烟测试 DB 策略（裁决）**：
  - **默认用 sqlite 内存库**（`glebarez/sqlite`，`go.mod:7`，纯 Go 无 cgo）：每测试 `gorm.Open(sqlite.Open(":memory:"), ...)` → `AutoMigrate` → 种子 → `BuildApp(db)`（§2.6 抽取）拿到带 `AdminAuth` 的同一 gin engine → `httptest.NewRecorder`/`NewServer` 断言。零 MySQL、进 CI、毫秒级、可并行。
  - **真实 Postgres 作为 opt-in 集成档**（build tag `integration` 或 `TEST_DB=postgres` + docker-compose），仅用于捕捉 sqlite↔MySQL 方言差异（如 `LIKE` 大小写、某些 `Order` 行为），**不进默认 CI gate**，避免拖慢。
  - 拿到带中间件的 engine 的机制 = `T0` 抽取 `BuildApp(db *gorm.DB) *gin.Engine`，测试用测试库构建。
- **Q7 契约 lint 形式（裁决）**：P1 先以**轻量 vitest 契约映射 lint** 起步（断言「视图字段 ⊆ 契约」），但**比对源用后端反射生成的 `contract.json`（§4 B），而非手写的 `api_spec.md`**——`api_spec.md` 本身也会漂移，不能作为真源。OpenAPI 生成类型放到 P2。
- **Q8 OpenAPI 单一真源（裁决：推迟）**：后端 handler **当前无** swaggo 注释（`go.mod` 也无 swag 依赖）。**R9 不补 swaggo**（避免注释重复负担 + 注释本身也会漂移）。R9 的契约单一真源 = **模型 JSON tag + 反射生成的 `contract.json` + httptest 断言**（§4）。若需对外发布 OpenAPI，作为**独立后续任务**，且必须 `swag init` 在 CI 生成（永不手改 `docs/docs.go`）。

---

## 7. 提交说明

- 本文件为 R9 架构设计的**权威文档**。初版仅新增 `docs/R9-integration-ARCHITECTURE.md`（提交 `0dabd6e`）；本版为**二次提交修订**，回应 PRD §2.4.3 的 Q1–Q8：参数命名统一为 `keyword`/`order_by`/`order_dir`（snake_case）、补充 `category` 过滤、修正软删前提（`ListAdmin` 当前未过滤 `is_active`）、新增 §8 Q&A。**全程未修改任何源码**；git 工作区其余未跟踪文件（`.workbuddy/memory/*`）与本次无关，不纳入提交。
- 初版提交信息：`docs(r9): 管理后台联调/列表搜索排序 架构设计 + 任务分解`
- 修订提交信息：`docs(r9): 同步 Q1-Q8 裁决（keyword/order_by/order_dir 命名、软删修正、契约 Q&A）`

---

### 附：设计摘要（给 team-lead 速览）

- **参数约定**：沿用 `page`(1-based,默认1) / `page_size`(默认20)；新增 `keyword`(跨字段模糊，snake_case)、`status`(精确)、`category`(商品分类精确)、`is_active`(商品上下架，默认仅上架)、`order_by`(白名单字段)+`order_dir`(asc|desc)。响应信封 `Paginated` 不变，仅 `total` 变为过滤后总数。
- **Top 3 任务**：`T1` 用户列表 search/sort（phone/nickname + points_balance/carbon_level 排序）、`T2` 订单列表 search/sort（order_no + status + total_points 排序）、`T3` 商品列表 search/sort（name/category + is_active + sort_order 排序）。三者在 `T0`（抽取 `BuildApp`）之后并行，统一经由 `Apply` 安全 helper（排序白名单防注入）。
