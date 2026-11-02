# R8 迭代 · 塑链 Web 管理控制台（Vue3 Admin）— 产品需求文档 (PRD)

> 产出角色：产品经理（许清楚 / Xu）
> 面向对象：架构师（高见远 / Gao）→ `docs/R8-admin-web-ARCHITECTURE.md`；工程师（寇豆码 / Kou）
> 关联文档：`docs/prd_final.md` §5.2「B 端运营管理后台」、后端 `api_spec.md`、`backend/` 实际代码
> 技术栈：Vite + Vue3 + Element Plus + Pinia + VueRouter4 + Axios + ECharts，包管理 `pnpm`

---

## 1. 产品目标

为塑链运营团队提供一套**自包含、零后顾之忧**的 Web 管理控制台，覆盖「用户 / 兑换商品 / 回收点 / 订单 / 系统配置 / 运营看板」六类核心 CRUD 与一屏运营指标。目标不是炫技，而是让运营**不依赖研发**即可完成日常配置与监控。

**成功标准**：运营人员可在 1 次登录后，3 分钟内完成「调整用户积分 / 上下架商品 / 查看实时看板」任一操作。

---

## 2. 用户故事

| # | 角色 | 作为…我希望…以便… |
|---|------|-------------------|
| US-1 | 运营管理员 | 作为运营，我希望用账号密码登录控制台，以便开始管理工作 |
| US-2 | 运营管理员 | 作为运营，我希望看板一屏展示用户数/回收量/碳减排/待处理订单等，以便快速掌握全局 |
| US-3 | 运营管理员 | 作为运营，我希望在用户列表调整某用户积分（带理由），以便处理客诉/活动奖励 |
| US-4 | 运营管理员 | 作为运营，我希望对兑换商品做增删改查与上下架，以便维护积分商城 |
| US-5 | 运营管理员 | 作为运营，我希望查看全部回收点及其库存，以便调度回收运力 |
| US-6 | 运营管理员 | 作为运营，我希望分页查看订单，以便核对兑换履约 |
| US-7 | 运营管理员 | 作为运营，我希望行内编辑系统配置（如活动开关），以便快速调整运营策略 |
| US-8 | 运营管理员 | 作为运营，我希望 token 过期时无感刷新、无需重登，以便连续作业不被打断 |

---

## 3. 需求池（P0 / P1 / P2）

### P0（必须，本迭代交付）
- [x] 登录（双 Token：access + refresh），登录失败 5 次/分限流（429 提示）
- [x] 路由守卫：无有效 token 跳 `/login`；受保护路由统一拦截
- [x] 主框架：侧边菜单 + 顶部用户信息/退出 + 内容区
- [x] 运营看板：8 统计卡 + 回收点库存排名柱状图（数据来自单接口 `getDashboard()`，见 R10）
- [x] 用户列表：分页 + 调整积分弹窗（`amount` + `description`）
- [x] 兑换商品：列表分页 + 新建/编辑抽屉 + 删除（含二次确认）
- [x] 回收点列表（非分页，全量）
- [x] 订单列表（分页）
- [x] 系统配置：列表 + 行内编辑（单值 `value`）
- [x] 请求层：Axios 单实例 + 信封解包 + 401 单飞刷新 + 请求队列重放 + 统一错误 `ElMessage`

### P1（重要，紧接迭代）
- [ ] 服务端 search / status / sort_by（当前后端仅分页，P0 为前端当前页过滤）
- [ ] 商品图片上传接口（P0 为 URL 文本输入）
- [ ] 订单 `item_name` / `pickup_point_name` 关联展示（需后端 enrich 或前端额外查询）
- [ ] 多角色 RBAC 按钮级权限（P0 仅单角色「超级管理员」）

### P2（增强，后续规划）
- [ ] 个人/团队排行榜页面（路线图 F4，移交 R11）
- [ ] 高保真设计稿（像素级）
- [ ] 操作审计日志

---

## 4. UI 设计稿（Element Plus 映射 + 布局）

> 线框依据：`prd_final.md` §5.2「B 端运营管理后台」描述 + Element Plus 组件映射。不画像素稿，给出每页结构。

### 4.1 全局框架（`AdminLayout`）
- `el-container`：`el-aside`（侧边 `el-menu` 导航）+ `el-header`（管理员名 + 退出按钮）+ `router-view` 内容区。
- 菜单项：看板 / 用户管理 / 兑换商品 / 回收点 / 订单 / 系统配置。

### 4.2 登录页（`LoginView`）
- `el-form`：账号 + 密码（`el-input` type=password）+ 登录按钮；失败 `ElMessage.error`。

### 4.3 运营看板（`DashboardView`）
- 顶部 8 张 `StatCard`（今日回收量 / 总碳减排 / 活跃积分 / 今日订单 / 总用户 / 积分流通 / 待处理订单 / 回收点总数）。
- 中部 `EChart` 柱状图：回收点库存排名（Top N）。
- 底部 `RecentOrdersTable`：`recent_orders` 近期订单表。

### 4.4 用户列表（`UserListView`）
- `el-table`：昵称 / 手机号 / 角色 / 碳等级 / 积分余额 / 总回收量 / 状态 / 创建时间。
- 操作列：「调整积分」打开 `AdjustPointsDialog`（`el-input-number` amount + `el-input` description）。

### 4.5 兑换商品（`ExchangeItemView`）
- `el-table` + 「新建商品」按钮 → `ExchangeItemDrawer`（name / required_points / stock_quantity / category 下拉 / description / image_url / sort_order）。
- 行操作：编辑（抽屉）/ 删除（`ElMessageBox.confirm` 二次确认）。

### 4.6 回收点 / 订单 / 配置
- 回收点：`el-table` 全量（名称/地址/电话/负责人/库存/kg/经纬度/状态）。
- 订单：`el-table` 分页（订单号/用户ID/商品ID/数量/总积分/状态/回收点ID/时间）。
- 配置：`el-table` + 行内 `el-input` 编辑 `config_value`，失焦 `PUT`。

---

## 5. 关键字段校准（前端类型以真实后端为准，详见 R8 架构 §0）

| 实体 | 真实返回字段（snake_case） |
|------|------|
| AdminUser | `id, open_id, nickname, avatar_url, phone, role, carbon_level, points_balance, total_recycled_kg, invite_code, status, created_at` |
| ExchangeItem | `id, name, description, required_points, stock_quantity, category, image_url, is_active, sort_order, created_at` |
| AdminOrder | `id, order_no, user_id, item_id, quantity, total_points, status, pickup_point_id, created_at` |
| RecoveryPoint | `id, name, address, contact_phone, manager_user_id, current_stock_kg, latitude, longitude, status, created_at` |
| SysConfig | `id, config_key, config_value, description` |
| 登录响应 | `{admin_id, role, access_token, refresh_token}` |
| Dashboard | 单接口聚合（见 R10）：`total_recycled_kg / total_carbon_kg / active_points / today_orders / total_users / points_circulated / recovery_points[]` |

> ⚠️ `api_spec.md` 多处为理想态（`total_items` / `mobile` / `config_type` / `reason` / overview/trends 等），凡与本表不一致，**一律以真实后端字段为准**。

---

## 6. 待确认问题（决策版 · Q1–Q8）

| # | 问题 | 决策结论（基于真实代码） | 留待 |
|---|------|------|------|
| Q1 | admin token 是否与 C 端同套 JWT？role 取值？ | **同套公用**（同一密钥 + 同一 `refresh_tokens` 表）。role 小写 `"admin"`/`"super_admin"`，`AdminAuth` 接受二者；api_spec 的 `SUPER_ADMIN` 大写会被拒 403。P0 前端仅判是否登录，不依赖 role 值 | RBAC 多角色 → P2 |
| Q2 | 分页 page 是否 1-based？ | **1-based**，`page_size` 默认 **20** | — |
| Q3 | 列表 search/status/sort_by 后端是否补齐？ | 后端当前**仅分页**。P0 前端当前页过滤/排序；服务端过滤 → R9 后端任务 | 服务端过滤 |
| Q4 | Dashboard 数据来源？ | **前端单接口聚合 `getDashboard()`**（R10 落地）；后端 enrich → R9/P1-2 | — |
| Q5 | 权限粒度？ | P0 单角色（超级管理员），守卫只判 token 有效，不做按钮级 RBAC | 多角色 → P2 |
| Q6 | UI 高保真稿？ | 采用 PRD Element Plus 映射 + `prd_final.md` §5.2 作为线框；不画像素稿 | 独立高保真 → 后续 |
| Q7 | 商品 category 枚举 / image_url 上传？ | category 前端常量枚举（`文创/环保袋/文具/其他`）；image_url P0 文本输入 | 上传接口 → 后续 |
| Q8 | `VITE_API_BASE_URL` 与 CORS？ | `.env.development` 设 `http://localhost:8080/api/v1`；后端 `middleware.CORS()` 已放行 `localhost:5173` | 生产域名 → 部署配 |

---

## 7. 参考与竞品（开源调研，≥3，不复制）

| 用途 | 参考项目 | 借鉴点 |
|------|----------|--------|
| 中后台脚手架 | `v3-admin-vite` | 布局 / 路由守卫 / Pinia 装配模式 |
| 中后台模板 | `vue-pure-admin` | 请求拦截器 / 组件组织 |
| 中后台模板 | `Geeker-Admin` | CRUD 表格/抽屉表单范式 |
| 图表 | `apache/echarts` + `echarts-for-vue` | 极薄封装 composable |
| HTTP 双 Token | 本项目 C 端 `frontend-mini-program/src/api/index.js` | single-flight 刷新 + 队列重放（最典型不重复造轮子） |

---

## 8. 验收标准

- [x] 登录 → 双 Token 持久化 → 跳看板
- [x] 守卫：未登录访问受保护路由跳 `/login`
- [x] 401 无感刷新后原请求自动重放
- [x] 看板 8 卡 + 库存排名柱状图渲染正常
- [x] 用户积分调整、商品 CRUD、配置行内编辑联通后端
- [x] `pnpm build` / `pnpm test` 绿

> 本 PRD 与 `docs/R8-admin-web-ARCHITECTURE.md` 互为补充：PRD 定义「做什么/为什么」，架构文档定义「怎么做/契约校准」。落地以真实后端响应为最终准绳。
