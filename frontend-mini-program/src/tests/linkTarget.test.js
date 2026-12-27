/**
 * linkTarget.test.js — 「验证来源批次」跳转判别
 *
 * 这条判别决定用户点下去会不会撞到一个不存在的站内路由。三类必须分清：
 *   1. 站内路径 → router.push（保住 SPA）
 *   2. 绝对地址 / 协议相对地址 → 整页跳转（不塞给 vue-router）
 *   3. 空值 → none，页面不渲染入口；相对路径与伪协议 → invalid，宁可不动不猜
 */
import { describe, it, expect } from 'vitest'
import { resolveLinkTarget } from '@/utils/linkTarget'

describe('resolveLinkTarget', () => {
  it('✓ 站内路由 → internal，交给 vue-router', () => {
    expect(resolveLinkTarget('/dpp-scan?batch=SL2026PET001')).toEqual({
      kind: 'internal',
      href: '/dpp-scan?batch=SL2026PET001',
    })
  })

  it('✓ 绝对地址 → external，整页跳转', () => {
    expect(resolveLinkTarget('https://dpp.example.com/01/0690/254/SL2026PET001')).toEqual({
      kind: 'external',
      href: 'https://dpp.example.com/01/0690/254/SL2026PET001',
    })
    expect(resolveLinkTarget('HTTP://EXAMPLE.com/x').kind).toBe('external')
    // 协议相对：浏览器会补当前协议，仍属站外
    expect(resolveLinkTarget('//cdn.example.com/a').kind).toBe('external')
  })

  it('✓ 空值 / 空白 → none（页面不该出现入口）', () => {
    expect(resolveLinkTarget('').kind).toBe('none')
    expect(resolveLinkTarget('   ').kind).toBe('none')
    expect(resolveLinkTarget(null).kind).toBe('none')
    expect(resolveLinkTarget(undefined).kind).toBe('none')
  })

  it('✓ 相对路径与伪协议 → invalid，不跳（不猜目的地）', () => {
    expect(resolveLinkTarget('dpp-scan?batch=X')).toEqual({ kind: 'invalid', href: '' })
    expect(resolveLinkTarget('javascript:alert(1)')).toEqual({ kind: 'invalid', href: '' })
    expect(resolveLinkTarget('data:text/html,<h1>x</h1>')).toEqual({ kind: 'invalid', href: '' })
  })

  it('✓ 去掉首尾空白后判定（后端拼串时容易多空格）', () => {
    expect(resolveLinkTarget('  /dpp-scan  ')).toEqual({ kind: 'internal', href: '/dpp-scan' })
  })
})
