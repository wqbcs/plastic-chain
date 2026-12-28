/**
 * notificationLabel.test.js - 通知事件类型映射
 *
 * 实拍发现的缺陷：通知列表把 event_type 原样上屏，历史事件码
 * 「RECYCLING_ORDER_EXPIRED」直接出现在用户面前（大写英文 + 下划线）。
 * 未登记的码必须回落成「通知」，内部码不上屏。
 */
import { describe, it, expect } from 'vitest'
import { eventLabelKey, eventTagType, EVENT_LABEL_KEYS, NOTIFY_GENERIC_KEY } from '@/utils/notificationLabel'

describe('notificationLabel · 事件文案', () => {
  it('三类真实事件各自映射到词条', () => {
    expect(eventLabelKey('verify_pass')).toBe('notify.event_verify_pass')
    expect(eventLabelKey('streak_unlock')).toBe('notify.event_streak_unlock')
    expect(eventLabelKey('planet_unlock')).toBe('notify.event_planet_unlock')
  })

  it('未登记的历史事件码回落成通用文案，不上屏原始码', () => {
    const key = eventLabelKey('RECYCLING_ORDER_EXPIRED')
    expect(key).toBe(NOTIFY_GENERIC_KEY)
    expect(key).not.toContain('RECYCLING')
  })

  it('空值 / 非字符串同样回落，不抛错', () => {
    for (const bad of [null, undefined, '', 0, {}, []]) {
      expect(eventLabelKey(bad)).toBe(NOTIFY_GENERIC_KEY)
    }
  })

  it('大小写不同的码也按未登记处理（不做模糊匹配）', () => {
    expect(eventLabelKey('VERIFY_PASS')).toBe(NOTIFY_GENERIC_KEY)
  })

  it('标签配色：通过绿、徽章黄、其余主色', () => {
    expect(eventTagType('verify_pass')).toBe('success')
    expect(eventTagType('streak_unlock')).toBe('warning')
    expect(eventTagType('planet_unlock')).toBe('primary')
    expect(eventTagType('RECYCLING_ORDER_EXPIRED')).toBe('primary')
  })

  it('映射表本身只包含三类，新增事件必须同时改后端目录', () => {
    expect(Object.keys(EVENT_LABEL_KEYS)).toHaveLength(3)
  })
})
