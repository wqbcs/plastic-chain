/**
 * admin.ts - 管理后台通用 API
 * 后端契约：backend/internal/handler/admin_handler.go
 */
import http from '@/api/index'

/** 管理员用户 */
export interface AdminUser {
  id: number
  username: string
  role: string
  status: string
  created_at?: string
}

/** 用户状态枚举 */
export type UserStatus = 'ACTIVE' | 'INACTIVE' | 'SUSPENDED'

/** 用户列表查询参数 */
export interface UserListOpts {
  keyword?: string
  status?: UserStatus
  orderBy?: string
  orderDir?: string
}

/** 回收点 */
export interface RecoveryPoint {
  id: number
  name: string
  address: string
  // 后端 RecoveryPoint 的 JSON tag 就是 lat/lng（不是 latitude/longitude）。
  // 类型此前写反了，界面读 row.lat 才能拿到值，类型层面等于在骗人。
  lat: number
  lng: number
  status: string
  // 下面几项由后端 RecoveryPoint 模型直接给出，界面用来判断「这个点位有没有核验员」：
  // contact_phone 为空 = 没人能登录 M 端核销，闭环在这一格断掉。
  contact_phone?: string
  manager_user_id?: number
  opening_hours?: string
  capacity_per_day_kg?: number
  current_stock_kg?: number
}

/** 新建回收点的请求体（字段名与 backend CreateRecoveryPoint 对齐） */
export interface RecoveryPointPayload {
  name: string
  address: string
  lat: number
  lng: number
  contact_phone?: string
  opening_hours?: string
  capacity_per_day_kg?: number
  status?: 'ACTIVE' | 'INACTIVE'
}

/** 绑定核验员的结果；initial_password 只在本次响应里出现一次 */
export interface BindVerifierResult {
  recovery_point_id: number
  recovery_point: string
  manager_user_id: number
  phone: string
  role: string
  created: boolean
  initial_password?: string
  initial_password_notice?: string
  login_hint?: string
}

/** 供给类型（后端 parseSupplyType 仅放行前两个；SELF_OP 暂禁） */
export type SupplyType = 'PARTNER_PICKUP' | 'VIRTUAL'

/** 兑换商品 */
export interface ExchangeItem {
  id: number
  name: string
  category: string
  category_l2?: string
  required_points: number
  stock_quantity: number
  /** 后端派生：sufficient / low / out_of_stock */
  stock_status?: string
  supply_type: SupplyType
  is_active: boolean
  image_url?: string
  description?: string
}

/** 兑换商品列表查询参数 */
export interface ExchangeItemListOpts {
  keyword?: string
  category?: string
  categoryL2?: string
  isActive?: boolean
  orderBy?: string
  orderDir?: string
}

/** 商品创建/更新载荷 */
export interface ExchangeItemPayload {
  name: string
  category: string
  category_l2?: string
  required_points: number
  stock_quantity: number
  /** 必填；缺失/非法后端返回 400 */
  supply_type: SupplyType
  is_active?: boolean
  image_url?: string
  description?: string
}

/** 订单 */
export interface AdminOrder {
  id: number
  order_no?: string
  user_id: number
  /** 后端 LEFT JOIN 出来的昵称；用户已删或联表失败时为空串，前端回落到「用户 #ID」 */
  user_nickname?: string
  item_id: number
  /** 商品名；同上，缺失时回落「商品 #ID」 */
  item_name?: string
  quantity?: number
  status: string
  total_points: number
  created_at?: string
  updated_at?: string
}

/** 回收订单（核验审核用） */
export interface RecyclingOrder {
  id: number
  user_id: number
  point_id: number
  point_name?: string
  status: string
  weight_kg: number
  carbon_kg: number
  // SP-8 反作弊扫描结论：risk_level OK/WATCH/RISK，risk_score 0–100，
  // risk_flags 为规则码 JSON 文本（如 ["WEIGHT_OUTLIER"]），未扫描时缺省为 OK/0。
  risk_level?: 'OK' | 'WATCH' | 'RISK' | string
  risk_score?: number
  risk_flags?: string
  risk_scanned_at?: string
  created_at?: string
}

/** 订单列表查询参数 */
export interface OrderListOpts {
  keyword?: string
  status?: string
  orderBy?: string
  orderDir?: string
}

/** 回收订单状态枚举 */
export type RecyclingOrderStatus = 'PENDING_VERIFY' | 'VERIFIED' | 'REJECTED'

/** 配置项 */
export interface ConfigItem {
  key: string
  value: string
}

// 运营看板（极薄，仅 pending_orders + recent_orders）
export async function getDashboard(): Promise<{ pending_orders: number; recent_orders: AdminOrder[] }> {
  return http.get('/admin/dashboard')
}

// 用户列表（服务端分页 + 搜索/筛选/排序；R9 T5）
// opts: { keyword, status, orderBy, orderDir } —— 有值才加入 params
export async function listUsers(
  page = 1,
  pageSize = 20,
  opts: UserListOpts = {},
): Promise<{ items: AdminUser[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (opts.keyword) params.keyword = opts.keyword
  if (opts.status) params.status = opts.status
  if (opts.orderBy) params.order_by = opts.orderBy
  if (opts.orderDir) params.order_dir = opts.orderDir
  return http.get('/admin/users', { params })
}

// 调整用户积分
export async function adjustUserPoints(userId: number, amount: number, description: string): Promise<void> {
  return http.post(`/admin/users/${userId}/adjust-points`, { amount, description })
}

// 回收点列表（全量）
export async function listRecoveryPoints(): Promise<RecoveryPoint[]> {
  return http.get('/admin/recovery-points')
}

// 新建回收点（后端 AdminHandler.CreateRecoveryPoint 已有，界面此前没有入口）
export async function createRecoveryPoint(payload: RecoveryPointPayload): Promise<RecoveryPoint> {
  return http.post('/admin/recovery-points', payload)
}

// 停用 / 恢复一个回收点。
// 只改 status：不删历史订单、不动库存、不解除核验员绑定，所以恢复是零成本反向操作。
// 后台列表必须仍列到停用点位（后端 ListRecoveryPoints 走 AdminList 列全量），否则停用即不可逆。
export async function updateRecoveryPointStatus(
  pointId: number,
  status: 'ACTIVE' | 'INACTIVE',
): Promise<{ id: number; status: string }> {
  return http.put(`/admin/recovery-points/${pointId}/status`, { status })
}

// 给回收点配核验员账号。
// 初始口令只在「新建账号」或 resetPassword 时出现在响应里，之后无法再取（库里只有 bcrypt），
// 所以界面必须把 initial_password 当场显示一次并提示立即交给点位负责人。
export async function bindPointVerifier(
  pointId: number,
  payload: { phone: string; password?: string; reset_password?: boolean },
): Promise<BindVerifierResult> {
  return http.post(`/admin/recovery-points/${pointId}/verifier`, payload)
}

// 解除某个回收点的核验员绑定。
// 只清点位上的 manager_user_id / contact_phone：账号保留（历史订单的 verified_by 还指着他），
// 但从此登不进 M 端，剩余有效期内的旧 JWT 也会被核销中间件拦下。
// 恢复办法就是用同一个手机号重新绑定，口令不变。
export async function unbindPointVerifier(pointId: number): Promise<{
  recovery_point_id: number
  unbound: boolean
  previous_phone?: string
  notice?: string
  message?: string
}> {
  return http.delete(`/admin/recovery-points/${pointId}/verifier`)
}

// 兑换商品列表（服务端分页 + 搜索/分类/二级类目/上架态/排序；R9 T5 + CO-2）
// opts: { keyword, category, categoryL2, isActive, orderBy, orderDir } —— 有值才加入 params
export async function listExchangeItems(
  page = 1,
  pageSize = 20,
  opts: ExchangeItemListOpts = {},
): Promise<{ items: ExchangeItem[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (opts.keyword) params.keyword = opts.keyword
  if (opts.category) params.category = opts.category
  if (opts.categoryL2) params.category_l2 = opts.categoryL2
  if (opts.isActive !== undefined) params.is_active = opts.isActive
  if (opts.orderBy) params.order_by = opts.orderBy
  if (opts.orderDir) params.order_dir = opts.orderDir
  return http.get('/admin/exchange-items', { params })
}

// 新建商品
export async function createExchangeItem(payload: ExchangeItemPayload): Promise<ExchangeItem> {
  return http.post('/admin/exchange-items', payload)
}

// 编辑商品
export async function updateExchangeItem(id: number, payload: ExchangeItemPayload): Promise<ExchangeItem> {
  return http.put(`/admin/exchange-items/${id}`, payload)
}

// 删除商品（软删）
export async function deleteExchangeItem(id: number): Promise<void> {
  return http.delete(`/admin/exchange-items/${id}`)
}

// 订单列表（服务端分页 + 搜索/状态/排序；R9 T5）
// opts: { keyword, status, orderBy, orderDir } —— 有值才加入 params
export async function listOrders(
  page = 1,
  pageSize = 20,
  opts: OrderListOpts = {},
): Promise<{ items: AdminOrder[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (opts.keyword) params.keyword = opts.keyword
  if (opts.status) params.status = opts.status
  if (opts.orderBy) params.order_by = opts.orderBy
  if (opts.orderDir) params.order_dir = opts.orderDir
  return http.get('/admin/orders', { params })
}

// 回收订单列表（核验审核用），按状态过滤（PENDING_VERIFY/VERIFIED/REJECTED）
export async function listRecyclingOrders(
  status = 'PENDING_VERIFY' as RecyclingOrderStatus,
  page = 1,
  pageSize = 20,
): Promise<{ items: RecyclingOrder[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  return http.get('/admin/recycling-orders', {
    params: { status, page, page_size: pageSize },
  })
}

// SP-8 风险单列表：level 为空返回所有非 OK，RISK/WATCH 按等级过滤，按风险分倒序。
export async function listRiskOrders(
  level = '',
  page = 1,
  pageSize = 20,
): Promise<{ items: RecyclingOrder[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (level) params.level = level
  return http.get('/admin/recycling-orders/risk', { params })
}

// SP-8 风险概览：各风险等级订单计数，供后台「风险单占比」与举证包引用。
export async function getRiskOverview(): Promise<{ by_level: Record<string, number> }> {
  return http.get('/admin/recycling-orders/risk/overview')
}

// 配置列表（全量）
export async function listConfigs(): Promise<ConfigItem[]> {
  return http.get('/admin/configs')
}

// 修改单条配置
export async function updateConfig(key: string, value: string): Promise<ConfigItem> {
  return http.put(`/admin/configs/${key}`, { value })
}

// ===== FE-10 争议申诉工单 =====

/** 申诉工单状态：OPEN 待受理 / RESOLVED 已裁决 / CLOSED 已关闭。 */
export type AppealStatus = 'OPEN' | 'RESOLVED' | 'CLOSED'

/** 后台申诉工单（backend model.Appeal）。 */
export interface Appeal {
  id: number
  order_id: number
  user_id: number
  reason_code: string
  description: string
  image_urls: string
  status: AppealStatus
  handler_id: number
  resolution: string
  due_at: string | null
  resolved_at: string | null
  created_at: string
  updated_at: string
}

// 后台申诉工单列表，status 为空返回全部。
export async function listAppeals(
  status = '',
  page = 1,
  pageSize = 20,
): Promise<{ items: Appeal[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (status) params.status = status
  return http.get('/admin/appeals', { params })
}

// 后台申诉概览：按状态分组计数。
export async function getAppealOverview(): Promise<{ by_status: Record<string, number> }> {
  return http.get('/admin/appeals/overview')
}

// 后台裁决申诉：OPEN → RESOLVED / CLOSED。
export async function resolveAppeal(
  id: number,
  status: AppealStatus,
  resolution: string,
): Promise<{ id: number; status: AppealStatus }> {
  return http.post(`/admin/appeals/${id}/resolve`, { status, resolution })
}

