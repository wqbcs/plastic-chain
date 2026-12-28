/**
 * notificationLabel.test.js - 通知事件类型映射
 *
 * 实拍发现的缺陷：通知列表把 event_type 原样上屏，历史事件码
 * 「RECYCLING_ORDER_EXPIRED」直接出现在用户面前（大写英文 + 下划线）。
 * 未登记的码必须回落成「通知」，内部码不上屏。
 *
 * 后续核查发现另一个方向的问题：库里 40 条通知里 20 条是
 * RECYCLING_ORDER_EXPIRED、19 条 verify_pass，映射表只登记了 3 类且区分大小写
 * ——那 20 条全部退化成笼统的「通知」，用户看不出是「订单过期了」。
 * 现在按小写归一再查表，历史大写码也能命中同一文案。
 */
import { describe, it, expect } from 'vitest'
import { eventLabelKey, eventTagType, EVENT_LABEL_KEYS, NOTIFY_GENERIC_KEY } from '@/utils/notificationLabel'

describe('notificationLabel · 事件文案', () => {
  it('真实事件各自映射到词条', () => {
    expect(eventLabelKey('verify_pass')).toBe('notify.event_verify_pass')
    expect(eventLabelKey('streak_unlock')).toBe('notify.event_streak_unlock')
    expect(eventLabelKey('planet_unlock')).toBe('notify.event_planet_unlock')
    expect(eventLabelKey('recycling_order_expired')).toBe('notify.event_recycling_order_expired')
    expect(eventLabelKey('issue_reported')).toBe('notify.event_issue_reported')
  })

  it('历史全大写事件码归一后同样命中，不退化成一概「通知」', () => {
    // 库里的 20 条存量记录就是这种写法。
    expect(eventLabelKey('RECYCLING_ORDER_EXPIRED')).toBe('notify.event_recycling_order_expired')
    expect(eventLabelKey(' Verify_Pass ')).toBe('notify.event_verify_pass')
  })

  it('未登记的码回落成通用文案，不上屏原始码', () => {
    const key = eventLabelKey('SOMETHING_UNKNOWN')
    expect(key).toBe(NOTIFY_GENERIC_KEY)
    expect(key).not.toContain('SOMETHING')
  })

  it('空值 / 非字符串同样回落，不抛错', () => {
    for (const bad of [null, undefined, '', 0, {}, []]) {
      expect(eventLabelKey(bad)).toBe(NOTIFY_GENERIC_KEY)
    }
  })

  it('标签配色：通过绿、过期/徽章黄、其余主色', () => {
    expect(eventTagType('verify_pass')).toBe('success')
    expect(eventTagType('streak_unlock')).toBe('warning')
    expect(eventTagType('recycling_order_expired')).toBe('warning')
    expect(eventTagType('RECYCLING_ORDER_EXPIRED')).toBe('warning')
    expect(eventTagType('planet_unlock')).toBe('primary')
    expect(eventTagType('issue_reported')).toBe('primary')
  })

  it('映射表覆盖后端目录全部事件 + 管理员侧 issue_reported', () => {
    // 后端 NotificationEventCatalog 现为 4 类；这里多一个 issue_reported
    // （Broadcast 给管理员，不在用户订阅目录，但管理员会在 C 端读到）。
    expect(Object.keys(EVENT_LABEL_KEYS).sort()).toEqual(
      ['issue_reported', 'planet_unlock', 'recycling_order_expired', 'streak_unlock', 'verify_pass'],
    )
  })
})
