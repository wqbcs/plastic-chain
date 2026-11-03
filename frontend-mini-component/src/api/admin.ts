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
  latitude: number
  longitude: number
  status: string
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
  user_id: number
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

// 配置列表（全量）
export async function listConfigs(): Promise<ConfigItem[]> {
  return http.get('/admin/configs')
}

// 修改单条配置
export async function updateConfig(key: string, value: string): Promise<ConfigItem> {
  return http.put(`/admin/configs/${key}`, { value })
}
