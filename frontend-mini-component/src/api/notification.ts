/**
 * notification.ts - 后台通知 API（FE-3 群发）
 * 后端契约：backend/internal/handler/notification_handler.go
 *   POST /admin/notifications/broadcast  群发（audience/event_type/title/body）
 *   GET  /admin/notifications/stats      平台级送达/已读统计
 */
import http from '@/api/index'

/** 群发通知载荷 */
export interface BroadcastPayload {
  audience: string
  event_type: string
  title: string
  body: string
}

/** 平台级通知统计 */
export interface NotificationStats {
  total_sent: number
  total_delivered: number
  total_read: number
  delivery_rate: number
  read_rate: number
}

export async function broadcastNotification(payload: BroadcastPayload): Promise<void> {
  return http.post('/admin/notifications/broadcast', payload)
}

export async function getNotificationAdminStats(): Promise<NotificationStats> {
  return http.get('/admin/notifications/stats')
}

export default {
  broadcastNotification,
  getNotificationAdminStats,
}
