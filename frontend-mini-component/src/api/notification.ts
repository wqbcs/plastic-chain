/**
 * notification.ts - 后台通知 API（FE-3 群发）
 * 后端契约：backend/internal/handler/notification_handler.go
 *   POST /admin/notifications/broadcast  群发（audience/event_type/title/body）
 *   GET  /admin/notifications/stats      平台级送达/已读统计
 */
import http from '@/api/index'

/** 群发通知载荷（audience 为空数组表示全体用户；ref_type/ref_id 可选关联） */
export interface BroadcastPayload {
  audience: number[]
  event_type: string
  title: string
  body: string
  ref_type?: string
  ref_id?: number
}

/** 平台级通知统计（对齐后端 NotificationGlobalStats：total 累计送达 / read 已读） */
export interface NotificationAdminStats {
  total: number
  read: number
}

/** 群发响应信封 */
export interface BroadcastResult {
  count: number
}

export async function broadcastNotification(payload: BroadcastPayload): Promise<BroadcastResult> {
  return http.post('/admin/notifications/broadcast', payload)
}

export async function getNotificationAdminStats(): Promise<NotificationAdminStats> {
  return http.get('/admin/notifications/stats')
}

export default {
  broadcastNotification,
  getNotificationAdminStats,
}
