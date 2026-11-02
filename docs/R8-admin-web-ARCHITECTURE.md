# R8 迭代 · 塑链 Web 管理控制台（Vue3 Admin）— 系统架构设计 + 任务分解

> 产出角色：架构师（高见远 / Gao）
> 面向对象：工程师（寇豆码）— 用于 `frontend-mini-component/` 批量实现
> 关联文档：`R8-admin-web-PRD.md`（许清楚）、`backend/` 实际代码、`docs/prd_final.md` §5.2、`docs/api_spec.md`
> 技术栈：Vite + Vue3 + Element Plus + Pinia + VueRouter4 + Axios + ECharts，包管理 `pnpm`

---

## 0. 关键代码查证结论（设计依据，避免凭空设计）

本设计**逐项核对了后端真实代码**，下列结论与 `api_spec.md`（部分内容为"理想态"）存在偏差，前端必须按**实际后端**实现，不要被 api_spec 误导：

| 维度 | 实际后端（main.go / handler / model / response） | api_spec.md 差异 | 前端动作 |
|------|------|------|------|
| 路由挂载 | `main.go`：`/api/v1/admin/*`（`AdminAuth` 守卫）、`/api/v1/auth/*`（refresh/logout 公用）、`/api/v1/admin/login`（公开+限流） | 一致 | 登录走 `/admin/login`，刷新走公用 `/auth/refresh` |
| 响应信封 | `{code, message, data}`，**`code===0` 为成功** | 一致 | 统一按 `code===0` 判定 |
| 分页信封 | `response.Paginated`：`data.pagination = {page, page_size, total, total_pages}`，**字段是 `total`（不是 `total_items`）** | api_spec 写 `total_items`（**错误**） | 消费 `pagination.total` / `pagination.total_pages` |
| 分页参数 | `c.DefaultQuery("page","1")`、`page_size` 默认 `20`，**1-based** | 一致 | 默认 `page=1&page_size=20` |
| 列表过滤/排序 | `user_handler` / `admin_handler` **仅读 `page`/`page_size`，无 search/status/sort_by** | api_spec 文档了 filter/sort（**未实现**） | P0 仅前端当前页过滤（T 任务 P1-1） |
| 回收点/配置 | **非分页**：回收点 `data.recovery_points[]`+`total`；配置 `data.configs[]` | 一致 | 直接 el-table 渲染数组 |
| role 取值 | `pkg/jwt` 注释 `"user","admin","manager"`；`AdminAuth` 接受 `role=="admin"` **或** `"super_admin"`（**小写**） | api_spec 示例 `SUPER_ADMIN`（**大写，会被守卫拒 403**） | P0 不依赖 role 值；仅存储展示用 |
| CORS | `middleware.CORS()` 已放行 `http://localhost:5173`、`:3000`、`admin.plastic-chain.local`，且允许空 Origin | 一致 | dev 端口用 5173 即可直连；可叠 dev 代理 |
| 双 Token | `AuthHandler.RefreshToken`/`Logout` 各端**公用**（同一 JWT 密钥 `cfg.JWT.Secret` + 同一 `refresh_tokens` 表） | 一致 | 复用 C 端拦截器模式，仅改存储 key |

**关键字段名校准（前端类型必须严格对齐真实 model 的 json tag）：**

| 实体 | 真实返回字段（snake_case） | api_spec 错误/不存在字段 |
|------|------|------|
| AdminUser（`/admin/users`） | `id, open_id, nickname, avatar_url, phone, role, carbon_level, points_balance, total_recycled_kg, invite_code, status, created_at` | api_spec 的 `mobile`/`student_id`/`registered_at` **不存在** |
| ExchangeItem（`/admin/exchange-items`） | `id, name, description, required_points, stock_quantity, category, image_url, is_active, sort_order, created_at` | api_spec 的 `main_image_url`/`requiredPoints` **不存在**（C 端风格） |
| AdminOrder（`/admin/orders`） | `id, order_no, user_id, item_id, quantity, total_points, status, pickup_point_id, created_at` | **无** `item_name`/`pickup_point_name`（原生外键） |
| RecoveryPoint（`/admin/recovery-points`） | `id, name, address, contact_phone, manager_user_id, current_stock_kg, latitude, longitude, status, created_at` | — |
| SysConfig（`/admin/configs`） | `id, config_key, config_value, description` | api_spec 的 `config_type` **不存在** |
| 调整积分 body | `{amount:int, description:string}` | api_spec 的 `reason` **不存在** |
| 配置更新 body | `{value:string}`（单数） | — |
| 登录响应 | `{admin_id, role, access_token, refresh_token}` | — |
| Dashboard | `{pending_orders:int, recent_orders:ExchangeOrder[]}` | api_spec 的 overview/trends **未实现** |

> 上述差异是"不要重复造轮子"的前提：**先读真实契约，再写前端**。所有前端类型以本节校准字段为准。

---

## 1. 实现方案 + 框架选型

### 1.1 技术栈

| 层 | 选型 | 理由 | 参考（≥3，不复制） |
|----|------|------|------|
| 构建 | **Vite 5** | 极速 HMR、Vue3 一等公民 | vitejs 官方 / v3-admin-vite / vue-pure-admin |
| 框架 | **Vue 3**（`script setup`） | 组合式 API 适合中后台 | 同上 |
| UI 库 | **Element Plus 2** | CRUD 表格/表单开箱即用，PRD 已定 | v3-admin-vite / vue-pure-admin / Geeker-Admin |
| 状态 | **Pinia 2** | Vue3 官方推荐，轻量 | Pinia 官方 / vue-pure-admin |
| 路由 | **Vue Router 4** | 路由守卫做鉴权 | vue-pure-admin 的 guard 模式 |
| HTTP | **Axios 1** + 拦截器 | **直接复用 C 端 `frontend-mini-program/src/api/index.js` 的 single-flight + 队列刷新模式** | 本项目 C 端（最典型不重复造轮子） |
| 图表 | **ECharts 5**（极薄 composable 封装） | 国内中后台事实标准 | apache/echarts / echarts-for-vue |
| 包管理 | **pnpm**（本项目 npm 已损坏） | 团队约定 | — |

> **语言决策**：采用**纯 JavaScript**（Vite 默认，不引入 TS/tsconfig/vue-tsc），与 C 端保持一致、降低配置负担。本文档中的"接口/类型"以 **TypeScript 接口语法仅作契约描述**，工程师用 plain object + JSDoc 实现即可，但**字段名必须与 §0 校准结果严格一致**。

### 1.2 架构模式

- **布局模式**：`el-container` + `el-aside`（侧边菜单）+ `el-header`（用户信息/退出）+ `router-view` 内容区（参考 v3-admin-vite）。
- **请求层模式**：单 Axios 实例 + 请求/响应拦截器；响应拦截器统一解包信封、统一错误 `ElMessage`；401 触发 single-flight 刷新 + 请求队列重放（复用 C 端）。
- **状态模式**：`authStore`（双 Token + 登录态）、`dashboardStore`（看板聚合数据）；列表页本地状态用 `usePagination` composable。
- **聚合模式**：Dashboard 通过 `Promise.all` 并行调用各列表首屏接口读取 `pagination.total` + `/admin/dashboard` 拿 `pending_orders`/`recent_orders`（见 Q4）。

---

## 2. 文件列表及相对路径

> 根目录：`frontend-mini-component/`（当前为空目录，本次仅产出设计；以下为工程师落地清单）

| 相对路径 | 用途 |
|----------|------|
| `package.json` | 依赖与脚本（dev/build/preview），`type: module` |
| `vite.config.js` | Vite 配置：@vitejs/plugin-vue + unplugin-auto-import/Components（Element Plus 自动按需）+ dev server proxy |
| `index.html` | 入口 HTML，挂载 `#app` |
| `.env` | 生产环境变量（含 `VITE_API_BASE_URL`） |
| `.env.development` | 开发环境变量（`VITE_API_BASE_URL=http://localhost:8080/api/v1`） |
| `.gitignore` | 忽略 node_modules/dist |
| `src/main.js` | 创建 app、安装 Pinia、Router（T3 补）、挂载 |
| `src/App.vue` | 根组件：`el-config-provider` + `<router-view/>` |
| `src/styles/index.css` | 全局样式（布局/间距基线） |
| `src/utils/storage.js` | 双 Token 安全存储（`admin_console_auth`，localStorage JSON 封装） |
| `src/utils/constants.js` | **共享枚举常量**：商品分类枚举、状态枚举、角色枚举 |
| `src/utils/format.js` | 日期/数字格式化（ISO8601 → 展示） |
| `src/api/request.js` | **核心**：Axios 实例 + 双 Token 拦截器（single-flight 刷新 + 队列重放）+ 信封解包 + 统一错误 |
| `src/api/auth.js` | `adminLogin` / `refreshToken` / `logout` |
| `src/api/admin.js` | dashboard、users、adjustPoints、recoveryPoints、exchangeItems CRUD、orders、configs |
| `src/api/index.js` | 聚合导出 api 模块 |
| `src/store/index.js` | Pinia 装配 + 导出 stores |
| `src/store/auth.js` | `authStore`：token/role/admin_id/isAuthenticated + login/logout/setTokens/clearTokens/initFromStorage |
| `src/store/dashboard.js` | `dashboardStore`：summary/loading + fetchDashboard（聚合） |
| `src/router/index.js` | 路由表（`/login` 公开，其余需守卫）+ createRouter |
| `src/router/guard.js` | 全局前置守卫：校验 token 有效性，无效则跳 `/login` |
| `src/layouts/AdminLayout.vue` | 主框架：容器 + 侧边栏 + 头部（用户/退出）+ 内容 |
| `src/layouts/SideMenu.vue` | `el-menu` 侧边导航（菜单项见 §3） |
| `src/views/LoginView.vue` | 登录页（el-form 账号密码 + 双 Token 存储） |
| `src/views/DashboardView.vue` | 看板：数字卡 + ECharts（饼/柱）+ 近期订单表 |
| `src/views/UserListView.vue` | 用户列表 + 分页 + 调整积分入口 |
| `src/views/ExchangeItemView.vue` | 商品列表 + 分页 + 新建/编辑/删除 |
| `src/views/RecoveryPointView.vue` | 回收点列表（全量） |
| `src/views/OrderListView.vue` | 订单列表 + 分页 |
| `src/views/ConfigView.vue` | 配置列表 + 行内编辑 |
| `src/components/AdjustPointsDialog.vue` | 调整积分弹窗（amount `el-input-number` + description `el-input`） |
| `src/components/ExchangeItemDrawer.vue` | 新建/编辑商品抽屉表单 |
| `src/components/StatCard.vue` | 看板数字卡 |
| `src/components/EChart.vue` | ECharts 极薄封装（`animation:false` 等基线） |
| `src/components/RecentOrdersTable.vue` | 看板近期订单表 |
| `src/composables/usePagination.js` | 列表分页 + 当前页过滤/前端排序辅助 |
| `src/composables/useEcharts.js` | ECharts 实例管理（init/resize/dispose） |

---

## 3. 数据结构和接口

### 3.1 响应信封与分页（契约）

```ts
// Axios 响应拦截器解包后的业务数据结构
interface ApiEnvelope<T> {
  code: number      // ===0 成功；!=0 业务/错误码（见 api_spec §12）
  message: string
  data: T
}

interface Pagination {
  page: number
  page_size: number
  total: number      // 注意：后端字段是 total（非 total_items）
  total_pages: number
}

// 分页列表 data 形状：{ items: T[], pagination: Pagination }
```

### 3.2 核心业务类型（严格对齐 §0 真实字段）

```ts
interface AdminUser {
  id: number
  open_id: string
  nickname: string
  avatar_url: string
  phone: string
  role: string          // "user" | "admin" | "manager"
  carbon_level: string  // e.g. BRONZE/SILVER/GOLD
  points_balance: number
  total_recycled_kg: number
  invite_code: string
  status: string        // ACTIVE / FROZEN ...
  created_at: string    // ISO8601
}

interface ExchangeItem {
  id: number
  name: string
  description: string
  required_points: number
  stock_quantity: number
  category: string      // 见 constants.CATEGORY_OPTIONS
  image_url: string     // P0 文本输入，不接上传
  is_active: boolean
  sort_order: number
  created_at: string
}

interface RecoveryPoint {
  id: number
  name: string
  address: string
  contact_phone: string
  manager_user_id: number
  current_stock_kg: number
  latitude: number
  longitude: number
  status: string        // ACTIVE ...
  created_at: string
}

interface AdminOrder {  // 后端 ExchangeOrder
  id: number
  order_no: string
  user_id: number
  item_id: number
  quantity: number
  total_points: number
  status: string        // PENDING / COMPLETED ...
  pickup_point_id: number
  created_at: string
}

interface SysConfig {
  id: number
  config_key: string
  config_value: string  // 全为字符串，前端展示/编辑按字符串
  description: string
}

// Dashboard 前端聚合结果（前端计算，后端不直接给）
interface DashboardSummary {
  total_users: number
  total_orders: number
  total_items: number
  total_recovery_points: number
  pending_orders: number
  total_configs: number
  recent_orders: AdminOrder[]
}
```

### 3.3 双 Token 存储结构

```ts
// localStorage key = "admin_console_auth" （见 §7 共享约定）
interface AdminAuthPayload {
  access_token: string
  refresh_token: string
  role: string        // 来自登录响应，仅展示
  admin_id: number    // 来自登录响应
  updated_at: number  // Date.now()，用于判断是否过期辅助
}
```

### 3.4 Pinia Store 结构

**authStore（`src/store/auth.js`）**

| 项 | 内容 |
|----|------|
| state | `token`、`refreshToken`、`role`、`adminId`、`isAuthenticated` |
| getters | `isLoggedIn()` → `!!token` |
| actions | `setTokens(payload)`（写入 state + 持久化）、`login(username,password)`（调 `adminLogin` → `setTokens` → 返回）、`logout()`（调 `logout` 接口尽力撤销 + `clearTokens`）、`clearTokens()`（清 state + storage）、`initFromStorage()`（app 启动读取 `admin_console_auth`） |

**dashboardStore（`src/store/dashboard.js`）**

| 项 | 内容 |
|----|------|
| state | `summary: DashboardSummary | null`、`loading: boolean` |
| actions | `fetchDashboard()`：`Promise.all([listUsers(1,1), listOrders(1,1), listItems(1,1), listRecoveryPoints(), getDashboard(), listConfigs()])` → 按 `pagination.total` / `total` / `configs.length` 汇总成 `summary` |

### 3.5 前端 API 客户端接口（`src/api/*`）

| 函数 | 方法 & 路径 | 请求 | 响应 data |
|------|------|------|------|
| `adminLogin(username,password)` | POST `/admin/login` | `{username,password}` | `{admin_id,role,access_token,refresh_token}` |
| `refreshToken(refresh_token)` | POST `/auth/refresh` | `{refresh_token}` | `{access_token,refresh_token}` |
| `logout()` | POST `/auth/logout`（Header Bearer） | — | `{message}` |
| `getDashboard()` | GET `/admin/dashboard` | — | `{pending_orders, recent_orders[]}` |
| `listUsers(page,page_size)` | GET `/admin/users` | query | `{items:AdminUser[], pagination}` |
| `adjustPoints(id,amount,description)` | POST `/admin/users/:id/adjust-points` | `{amount,description}` | `{message}` |
| `listRecoveryPoints()` | GET `/admin/recovery-points` | — | `{recovery_points:RecoveryPoint[], total}` |
| `listItems(page,page_size)` | GET `/admin/exchange-items` | query | `{items:ExchangeItem[], pagination}` |
| `createItem(payload)` | POST `/admin/exchange-items` | `{name,required_points,stock_quantity,category,description,image_url,sort_order}` | `{item}` |
| `updateItem(id,patch)` | PUT `/admin/exchange-items/:id` | 部分字段 map | `{item}` |
| `deleteItem(id)` | DELETE `/admin/exchange-items/:id` | — | `{item_id,message}` |
| `listOrders(page,page_size)` | GET `/admin/orders` | query | `{items:AdminOrder[], pagination}` |
| `listConfigs()` | GET `/admin/configs` | — | `{configs:SysConfig[]}` |
| `updateConfig(key,value)` | PUT `/admin/configs/:key` | `{value}` | `{key,value}` |

> 所有函数经 `request.js` 拦截器：自动带 `Authorization: Bearer <access>`、解包信封、401 无感刷新、非 0 code 抛错（由拦截器统一 `ElMessage`）。

### 3.6 类图（mermaid）

```mermaid
classDiagram
    class ApiEnvelope {
        +number code
        +string message
        +object data
    }
    class Pagination {
        +number page
        +number page_size
        +number total
        +number total_pages
    }
    class AdminUser {
        +number id
        +string nickname
        +string avatar_url
        +string phone
        +string role
        +string carbon_level
        +number points_balance
        +number total_recycled_kg
        +string status
        +string created_at
    }
    class ExchangeItem {
        +number id
        +string name
        +number required_points
        +number stock_quantity
        +string category
        +string image_url
        +boolean is_active
        +number sort_order
    }
    class RecoveryPoint {
        +number id
        +string name
        +string address
        +string contact_phone
        +number current_stock_kg
        +string status
    }
    class AdminOrder {
        +number id
        +string order_no
        +number user_id
        +number item_id
        +number quantity
        +number total_points
        +string status
    }
    class SysConfig {
        +number id
        +string config_key
        +string config_value
        +string description
    }
    class DashboardSummary {
        +number total_users
        +number total_orders
        +number total_items
        +number total_recovery_points
        +number pending_orders
        +number total_configs
        +AdminOrder[] recent_orders
    }
    class AdminAuthPayload {
        +string access_token
        +string refresh_token
        +string role
        +number admin_id
        +number updated_at
    }
    class AuthStore {
        +state token, role, adminId, isAuthenticated
        +login(username, password)
        +logout()
        +setTokens(payload)
        +clearTokens()
        +initFromStorage()
    }
    class DashboardStore {
        +state summary, loading
        +fetchDashboard()
    }
    class ApiClient {
        +adminLogin()
        +refreshToken()
        +logout()
        +getDashboard()
        +listUsers()
        +adjustPoints()
        +listRecoveryPoints()
        +listItems()
        +createItem()
        +updateItem()
        +deleteItem()
        +listOrders()
        +listConfigs()
        +updateConfig()
    }
    ApiClient ..> ApiEnvelope : returns
    AuthStore o-- AdminAuthPayload : holds
    DashboardStore ..> DashboardSummary : builds
    ApiClient ..> AdminUser : GET /admin/users
    ApiClient ..> ExchangeItem : GET /admin/exchange-items
    ApiClient ..> RecoveryPoint : GET /admin/recovery-points
    ApiClient ..> AdminOrder : GET /admin/orders
    ApiClient ..> SysConfig : GET /admin/configs
```

---

## 4. 程序调用流程（时序图 mermaid）

```mermaid
sequenceDiagram
    autonumber
    actor U as 运营管理员
    participant LV as LoginView
    participant AS as authStore
    participant AC as ApiClient(request)
    participant BE as Backend
    participant G as RouterGuard
    participant L as AdminLayout
    participant DV as DashboardView
    participant DS as dashboardStore

    Note over U,BE: ① 登录 + 双Token存储
    U->>LV: 输入账号密码提交
    LV->>AC: adminLogin(username,password)
    AC->>BE: POST /api/v1/admin/login
    BE-->>AC: {code:0,data:{admin_id,role,access_token,refresh_token}}
    AC-->>LV: data
    LV->>AS: setTokens(payload)
    AS->>AS: storage.persist(admin_console_auth)
    AS-->>LV: isAuthenticated=true
    LV->>U: 跳转 /dashboard

    Note over U,BE: ② 路由守卫 + 无感刷新
    U->>G: 访问受保护路由
    G->>AS: isAuthenticated? token未过期?
    alt 有有效token
        G-->>L: 放行渲染
    else 请求返回401且可刷新
        AC->>BE: 原请求 GET /admin/dashboard
        BE-->>AC: 401
        AC->>AC: handleUnauthorized 单飞刷新
        AC->>BE: POST /auth/refresh {refresh_token}
        BE-->>AC: {code:0,data:{access_token,refresh_token}}
        AC->>AS: 更新token
        AC->>BE: 重放原请求
        BE-->>AC: 数据
        AC-->>L: 放行渲染
    else 刷新失败
        AC->>AS: clearTokens()
        AC->>G: 重定向 /login
    end

    Note over U,BE: ③ 看板聚合拉取（Promise.all 并行）
    L->>DV: 渲染
    DV->>DS: fetchDashboard()
    par 并行聚合
        DS->>AC: listUsers(1,1) → pagination.total
        DS->>AC: listOrders(1,1) → pagination.total
        DS->>AC: listItems(1,1) → pagination.total
        DS->>AC: listRecoveryPoints() → total
        DS->>AC: getDashboard() → pending_orders,recent_orders
        DS->>AC: listConfigs() → configs.length
    end
    AC->>BE: 上述 6 个请求
    BE-->>AC: 各接口数据
    AC-->>DS: 汇总 DashboardSummary
    DS-->>DV: 渲染数字卡 + ECharts

    Note over U,BE: ④ 调整用户积分
    U->>LV: 用户列表点"调整积分"
    LV->>AC: adjustPoints(id, amount, description)
    AC->>BE: POST /admin/users/:id/adjust-points
    BE-->>AC: {code:0,data:{message}}
    AC-->>LV: 成功
    LV->>LV: ElMessage 成功 + 刷新列表

    Note over U,BE: ⑤ 新建/编辑商品
    U->>LV: 商品页"新建商品"
    LV->>AC: createItem({name,required_points,stock_quantity,category,image_url,sort_order})
    AC->>BE: POST /admin/exchange-items
    BE-->>AC: {code:0,data:{item}}
    AC-->>LV: 成功
    LV->>LV: 关闭抽屉 + 刷新列表
```

---

## 5. 任务列表（T1–T11，有序、含依赖、按实现顺序）

> **推荐实现顺序（依依赖拓扑）**：`T1 → T2 → T4 → T3 → T5/T6/T7/T8/T9/T10 → T11`
> 说明：T3（路由守卫）依赖 T4 的 `authStore`，故 T4 应先于 T3 落地 store 部分（`src/store/auth.js` 可独立先行创建）。各列表页（T5–T10）彼此独立，可并行。

| 任务 | 名称 | 涉及文件 | 依赖 | 优先级 |
|------|------|----------|------|--------|
| **T1** | 工程脚手架与依赖声明 | `package.json`、`vite.config.js`、`index.html`、`.env`、`.env.development`、`.gitignore`、`src/main.js`、`src/App.vue`、`src/styles/index.css` | — | P0 |
| **T2** | 请求层 + 双Token拦截器 + 工具 | `src/utils/storage.js`、`src/utils/constants.js`、`src/utils/format.js`、`src/api/request.js`、`src/api/auth.js`、`src/api/admin.js`、`src/api/index.js` | T1 | P0 |
| **T4** | authStore + 登录页 | `src/store/index.js`、`src/store/auth.js`、`src/views/LoginView.vue` | T2 | P0 |
| **T3** | 路由 + 守卫 + 主框架布局 | `src/router/index.js`、`src/router/guard.js`、`src/layouts/AdminLayout.vue`、`src/layouts/SideMenu.vue`（并更新 `src/main.js` 挂载 router） | T2, **T4** | P0 |
| **T5** | Dashboard 看板（聚合 + ECharts） | `src/store/dashboard.js`、`src/views/DashboardView.vue`、`src/components/StatCard.vue`、`src/components/EChart.vue`、`src/components/RecentOrdersTable.vue`、`src/composables/useEcharts.js` | T2, T3 | P0 |
| **T6** | 用户列表 + 调整积分弹窗 | `src/views/UserListView.vue`、`src/components/AdjustPointsDialog.vue`、`src/composables/usePagination.js` | T3 | P0 |
| **T7** | 兑换商品 CRUD | `src/views/ExchangeItemView.vue`、`src/components/ExchangeItemDrawer.vue` | T3 | P0 |
| **T8** | 回收点列表 | `src/views/RecoveryPointView.vue` | T3 | P0 |
| **T9** | 订单列表 | `src/views/OrderListView.vue` | T3 | P0 |
| **T10** | 系统配置页 | `src/views/ConfigView.vue` | T3 | P0 |
| **T11** | 联调自测（启动 dev 验证登录与各列表） | 无新增文件；验证登录/守卫/各列表/Dashboard 联通 | T4,T5,T6,T7,T8,T9,T10 | P0 |

> 每个任务落地后独立 `git commit`，作为持久检查点。T11 为联调验证，不新增源码。

### 5.1 任务依赖图（mermaid）

```mermaid
graph TD
    T1[T1 脚手架] --> T2[T2 请求层+拦截器]
    T2 --> T4[T4 authStore+登录]
    T4 --> T3[T3 路由+守卫+布局]
    T3 --> T5[T5 Dashboard]
    T3 --> T6[T6 用户列表]
    T3 --> T7[T7 商品CRUD]
    T3 --> T8[T8 回收点]
    T3 --> T9[T9 订单]
    T3 --> T10[T10 配置]
    T5 --> T11[T11 联调自测]
    T6 --> T11
    T7 --> T11
    T8 --> T11
    T9 --> T11
    T10 --> T11
```

---

## 6. 依赖包列表

| 包 | 版本取向 | 用途 |
|----|----------|------|
| `vue` | ^3.4 | 框架核心 |
| `vue-router` | ^4.3 | 路由 + 守卫 |
| `pinia` | ^2.1 | 状态管理 |
| `element-plus` | ^2.7 | UI 组件库 |
| `@element-plus/icons-vue` | ^2.3 | 图标 |
| `axios` | ^1.7 | HTTP 客户端 |
| `echarts` | ^5.5 | 图表 |
| `vite` | ^5.3 | 构建工具 |
| `@vitejs/plugin-vue` | ^5.0 | Vue 单文件组件支持 |
| `unplugin-auto-import` | ^0.18 | 自动导入 API（ref 等 / Element Plus） |
| `unplugin-vue-components` | ^0.27 | Element Plus 按需组件自动注册 |

> 版本取向：与 C 端一致采用**较新稳定版**；具体 patch 由 `pnpm` 解析锁定。安装命令（环境 npm 损坏）：`C:\nvm4w\nodejs\pnpm install`，启动：`C:\nvm4w\nodejs\pnpm dev`（默认 5173，已在后端 CORS 白名单）。

---

## 7. 共享知识（跨文件约定）

1. **响应判定**：所有业务成功以 `envelope.code === 0` 判定；`code !== 0` 视为错误，由响应拦截器统一 `ElMessage.error(envelope.message || '请求失败')` 后 reject。
2. **分页消费**：分页接口 `data = { items: T[], pagination: { page, page_size, total, total_pages } }`；前端读 `data.items` 与 `data.pagination.total`。**注意字段是 `total`（非 api_spec 的 `total_items`）**。
3. **非分页列表**：回收点读 `data.recovery_points`、配置读 `data.configs`（均为数组）。
4. **错误统一提示**：拦截器集中处理 401（触发刷新）/ 其他非 0 code（ElMessage）/ 网络异常；业务组件**不再各自 try-catch 弹错**，只处理成功分支与业务逻辑。
5. **双 Token 存储**：localStorage key = **`admin_console_auth`**，存 JSON `{access_token, refresh_token, role, admin_id, updated_at}`；`src/utils/storage.js` 封装 `persist/get/clear`。
6. **无感刷新**：复用 C 端 single-flight 模式（`isRefreshing` 锁 + `subscribers` 队列 + 重放）。刷新失败 → `clearTokens()` + 跳 `/login`。
7. **枚举常量位置**：`src/utils/constants.js` 导出 `CATEGORY_OPTIONS`（商品分类）、`STATUS_TAG_TYPE`（状态→el-tag 类型映射）、`ROLE_LABELS`。**商品分类枚举 P0 采用 `文创 / 环保袋 / 文具 / 其他`**（后端 `category` 为自由字符串，前端常量仅作下拉选项，可扩展）。
8. **API base**：统一来自 `import.meta.env.VITE_API_BASE_URL`（`.env.development` 设 `http://localhost:8080/api/v1`）；`request.js` 拼接路径，组件/store 不硬编码地址。
9. **时间格式**：后端返回 ISO8601（UTC）；前端用 `src/utils/format.js` 格式化为本地展示（`YYYY-MM-DD HH:mm`）。
10. **列表过滤（P0 限制）**：后端无 search/status/sort_by，列表页用 `usePagination` composable 做**当前页前端过滤/排序**；服务端过滤列为 R9 后端任务。
11. **图片字段**：`image_url` P0 用 `el-input` 文本输入（粘贴 URL），不接上传接口；上传列为后续。
12. **限流**：登录接口有 5 次/分限流；429 → `ElMessage.warning('操作过于频繁，请稍后再试')`。

---

## 8. 待明确事项（已决策版）— Q1–Q8 决策汇总

| # | 问题 | 决策结论（基于真实代码） | 留待/备注 |
|---|------|------|------|
| **Q1** | admin token 是否与 C 端同套 JWT/刷新表？role 取值？ | **同套公用**：`auth_handler.RefreshToken/Logout` 各端共用，同一 `cfg.JWT.Secret` + `refresh_tokens` 表。role 实际取值小写 `"admin"`（或 `"super_admin"`），`AdminAuth` 守卫接受二者；api_spec 的 `SUPER_ADMIN`（大写）**会被拒 403**。**前端 P0 仅判"是否登录"，不依赖 role 值做路由**；role 仅用于头部展示。 | RBAC 多角色 → R9/P2-2 |
| **Q2** | 分页 page 是否 1-based、默认？ | **1-based**，`page_size` 默认 **20**（`c.DefaultQuery` 确认）。`total_pages` 前端用于 el-pagination。 | — |
| **Q3** | 列表 search/status/sort_by 后端是否补齐？ | **后端当前仅实现分页**（handler 仅读 page/page_size）。P0 采用**前端当前页过滤/排序**（`usePagination`）；服务端过滤标注为 **R9 后端任务**。 | 服务端过滤 → R9 |
| **Q4** | Dashboard 数据来源？ | 采用 **前端聚合**：`Promise.all` 并行调 `GET /admin/users(1,1)`、`/admin/orders(1,1)`、`/admin/exchange-items(1,1)`、`/admin/recovery-points`、`/admin/configs`、`/admin/dashboard`；统计 = 用户总数/订单总数/商品总数/回收点总数/待处理订单数（pending_orders）+ configs 数；`recent_orders` 渲染近期订单表。ECharts 渲染数字卡 + 饼图/柱状。 | 后端 enrich `/admin/dashboard` → R9/P1-2 |
| **Q5** | 权限粒度？ | **P0 单角色（超级管理员）**：路由守卫只判"有无 access_token + 未过期"，**不做按钮级 RBAC**；预留 role 字段展示。 | 多角色 RBAC → P2-2 |
| **Q6** | UI 高保真稿？ | 采用 PRD 已给 **Element Plus 组件映射** + `prd_final.md` §5.2「B 端运营管理后台」描述作为线框依据；本文档 §2/§3 给出每页布局结构（不画像素稿）。 | 独立高保真稿 → 后续设计 |
| **Q7** | 商品 category 枚举 / image_url 上传？ | `category` 前端常量枚举（`文创/环保袋/文具/其他`，写 `src/utils/constants.js`）；`image_url` P0 用**文本输入**（不接上传接口）。 | 上传接口 → 后续 |
| **Q8** | `VITE_API_BASE_URL` 与 CORS？ | `.env` 配置 `VITE_API_BASE_URL=http://localhost:8080/api/v1`；后端 `middleware.CORS()` 已放行 `localhost:5173`（Vite 默认）+ 允许空 Origin；前端 dev 代理可叠加一层。 | 生产域名 → 部署时配 |

---

## 9. 风险与假设

- **假设**：后端 `admin` 账号已 seed（登录凭据由运维提供）；本设计不负责账号创建。
- **风险**：`/admin/orders` 返回原生 `item_id`/`user_id`（无名称），P0 列表仅展示 ID；如需名称需后端 enrich 或前端额外查询（列为体验优化，非阻塞）。
- **风险**：`api_spec.md` 多处为理想态（overview/trends/material_distribution、mobile/student_id、config_type、reason、total_items 等），凡与本设计 §0 校准不一致者，**一律以真实后端字段为准**。
- **约定**：本设计只产出文档，不修改任何代码；工程师落地时若发现后端字段与 §0 不符，以**运行后端实测响应**为最终准绳并回贴 PRD/本文档。
