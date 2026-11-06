/**
 * notification.ts - 通知中心 API（FE-3）
 * 后端契约：backend/internal/handler/notification_handler.go
 *   GET  /notifications           列表（page/page_size）
 *   GET  /notifications/stats     红点计数（unread/total）
 *   GET  /notifications/settings  可订阅事件类型目录
 *   POST /notifications/:id/read  标记单条已读
 *   POST /notifications/read-all  全部已读
 *
 * 所有端点返回服务端信封 { code, message, data }，这里统一解包为 data。
 */
import api from '@/api'

/** 单条通知（backend model.Notification）。 */
export interface NotificationItem {
  id: number
  user_id: number
  event_type: string
  title: string
  body: string
  ref_type: string
  ref_id: number
  is_read: boolean
  /** 已读时间；未读时为 null。 */
  read_at: string | null
  created_at: string
  updated_at: string
}

/** 分页游标（backend response.PaginatedResponse 的 pagination 块）。 */
export interface Pagination {
  page: number
  page_size: number
  total: number
  total_pages: number
}

/** 通知列表分页载荷（backend response.Paginated 的 data 块）。 */
export interface NotificationPage {
  items: NotificationItem[]
  pagination: Pagination
}

/** 红点统计（backend service.NotificationStats）。 */
export interface NotificationStats {
  unread: number
  total: number
}

/** 可订阅事件类型。 */
export interface NotificationTypeOption {
  event_type: string
  label: string
}

/** 事件类型目录（含默认开关）。 */
export interface NotificationSettings {
  types: NotificationTypeOption[]
  default_on: boolean
}

/** 标记单条已读的返回。 */
export interface MarkReadResult {
  ok: boolean
}

/** 标记全部已读的返回（受影响条数）。 */
export interface MarkAllReadResult {
  count: number
}

/** 当前用户显式设置过的订阅开关（未出现的键 = 默认开启）。 */
export interface NotificationPreferencesResult {
  preferences: Record<string, boolean>
}

/**
 * 拉取当前用户通知列表（分页，最新优先）。
 * 后端 response.Paginated 返回 { items, pagination: { page, page_size, total, total_pages } }。
 */
export async function getNotifications(
  page: number = 1,
  pageSize: number = 20
): Promise<NotificationPage> {
  const res = await api.request<NotificationPage>({
    url: '/notifications',
    params: { page, page_size: pageSize },
  })
  return res.data
}

/** 拉取红点统计（未读 + 总数） */
export async function getNotificationStats(): Promise<NotificationStats> {
  const res = await api.request<NotificationStats>({ url: '/notifications/stats' })
  return res.data
}

/** 拉取可订阅事件类型目录（含默认开关） */
export async function getNotificationSettings(): Promise<NotificationSettings> {
  const res = await api.request<NotificationSettings>({ url: '/notifications/settings' })
  return res.data
}

/** 拉取当前用户已保存的订阅开关（未出现的键按默认开启处理） */
export async function getNotificationPreferences(): Promise<NotificationPreferencesResult> {
  const res = await api.request<NotificationPreferencesResult>({ url: '/notifications/preferences' })
  return res.data
}

/** 保存单个事件的订阅开关；只接受后端目录内的 event_type */
export async function updateNotificationPreference(
  eventType: string,
  enabled: boolean
): Promise<MarkReadResult> {
  const res = await api.request<MarkReadResult>({
    url: '/notifications/preferences',
    method: 'PUT',
    data: { event_type: eventType, enabled },
  })
  return res.data
}

/** 标记单条通知已读 */
export async function markNotificationRead(id: number | string): Promise<MarkReadResult> {
  const res = await api.request<MarkReadResult>({
    url: `/notifications/${id}/read`,
    method: 'POST',
  })
  return res.data
}

/** 标记全部通知已读，返回受影响条数 */
export async function markAllNotificationsRead(): Promise<MarkAllReadResult> {
  const res = await api.request<MarkAllReadResult>({
    url: '/notifications/read-all',
    method: 'POST',
  })
  return res.data
}

export default {
  getNotifications,
  getNotificationStats,
  getNotificationSettings,
  getNotificationPreferences,
  updateNotificationPreference,
  markNotificationRead,
  markAllNotificationsRead,
}
