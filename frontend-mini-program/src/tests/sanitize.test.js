import { describe, it, expect } from 'vitest'
import { sanitizeHtml, sanitizeUrl } from '@/utils/sanitize'

// OWASP A03:2021 XSS 防御单测：确保净化器在无 DOMPurify 误配时仍能剥离危险内容。

describe('sanitizeHtml', () => {
  it('剥离 <script> 标签', () => {
    const out = sanitizeHtml('<p>hi</p><script>alert(1)</script>')
    expect(out).not.toContain('<script')
    expect(out).toContain('<p>hi</p>')
  })

  it('剥离 onerror 等事件处理器', () => {
    const out = sanitizeHtml('<img src=x onerror=alert(1)>')
    expect(out).not.toContain('onerror')
  })

  it('保留安全的排版标签', () => {
    expect(sanitizeHtml('<b>bold</b>')).toContain('<b>bold</b>')
    expect(sanitizeHtml('<ul><li>项</li></ul>')).toContain('<li>项</li>')
  })

  it('禁止 iframe 嵌套', () => {
    const out = sanitizeHtml('<iframe src="https://evil.example"></iframe>点击')
    expect(out).not.toContain('<iframe')
    expect(out).toContain('点击')
  })

  it('禁止 javascript: 伪协议（位于 href）', () => {
    const out = sanitizeHtml('<a href="javascript:alert(1)">x</a>')
    expect(out).not.toContain('javascript:')
  })

  it('非字符串输入返回空串，不抛异常', () => {
    expect(sanitizeHtml(null)).toBe('')
    expect(sanitizeHtml(undefined)).toBe('')
    expect(sanitizeHtml(42)).toBe('')
  })

  it('允许通过覆盖 FORBID_TAGS 放宽（如恢复被禁用的 form）', () => {
    // 默认配置禁止 form（DOMPurify 默认却允许，这里证明覆盖机制生效）
    expect(sanitizeHtml('<form></form>')).not.toContain('<form')
    // 覆盖 FORBID_TAGS 为空后恢复（DOMPurify 默认允许 form）
    const out = sanitizeHtml('<form></form>', { FORBID_TAGS: [] })
    expect(out).toContain('<form')
    // 但事件处理器等危险属性仍受 FORBID_ATTR 约束，不被放宽带出
    const out2 = sanitizeHtml('<form onload="x()"></form>', { FORBID_TAGS: [] })
    expect(out2).toContain('<form')
    expect(out2).not.toContain('onload')
  })
})

describe('sanitizeUrl', () => {
  it('允许 http/https', () => {
    expect(sanitizeUrl('https://example.com/p')).toBe('https://example.com/p')
    expect(sanitizeUrl('http://example.com')).toBe('http://example.com')
  })

  it('允许 mailto / tel / 锚点 / 相对路径', () => {
    expect(sanitizeUrl('mailto:a@b.com')).toBe('mailto:a@b.com')
    expect(sanitizeUrl('tel:12345')).toBe('tel:12345')
    expect(sanitizeUrl('#section')).toBe('#section')
    expect(sanitizeUrl('/path/to')).toBe('/path/to')
  })

  it('阻断 javascript: 协议', () => {
    expect(sanitizeUrl('javascript:alert(1)')).toBe('')
  })

  it('非字符串返回空串', () => {
    expect(sanitizeUrl(null)).toBe('')
    expect(sanitizeUrl(undefined)).toBe('')
  })
})
