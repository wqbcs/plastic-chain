import { describe, it, expect } from 'vitest'
import { fmtDateTime, fmtDate } from '@/utils/format'

const DATETIME_RE = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/

describe('fmtDateTime · ISO 转本地可读时间', () => {
  it('空值返回空串', () => {
    expect(fmtDateTime('')).toBe('')
    expect(fmtDateTime(null)).toBe('')
    expect(fmtDateTime(undefined)).toBe('')
  })

  it('合法时间按 YYYY-MM-DD HH:mm 成形', () => {
    expect(fmtDateTime('2026-06-15T12:30:45Z')).toMatch(DATETIME_RE)
  })

  it('非法时间原样返回占位串，不渲染 Invalid Date', () => {
    expect(fmtDateTime('not-a-date')).toBe('not-a-date')
  })
})

describe('fmtDate · ISO 转本地日期', () => {
  it('空值返回空串', () => {
    expect(fmtDate('')).toBe('')
    expect(fmtDate(null)).toBe('')
    expect(fmtDate(undefined)).toBe('')
  })

  it('合法时间按 YYYY-MM-DD 成形', () => {
    expect(fmtDate('2026-06-15T12:30:45Z')).toMatch(DATE_RE)
  })

  it('非法时间原样返回占位串', () => {
    expect(fmtDate('not-a-date')).toBe('not-a-date')
  })
})
