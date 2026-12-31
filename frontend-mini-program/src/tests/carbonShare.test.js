/**
 * CO-5 分享二维码地址构造 —— shareQrUrl 纯函数单测（Vitest，零网络 mock）。
 * 守住：空链接不拼 QR 地址；非空链接走统一 API 基址，内容经 encodeURIComponent 转义。
 */
import { describe, it, expect } from 'vitest'
import { API_BASE_URL } from '@/api/base'
import { shareQrUrl } from '@/api/carbon'

describe('shareQrUrl', () => {
  it('✓ 空链接返回空串，不生成 QR 地址', () => {
    expect(shareQrUrl('')).toBe('')
  })

  it('✓ 非空链接拼到统一基址的二维码端点', () => {
    const url = shareQrUrl('https://plastic.example/share/carbon/abc')
    expect(url).toBe(
      `${API_BASE_URL}/open/qr/share-link?content=${encodeURIComponent('https://plastic.example/share/carbon/abc')}`
    )
  })

  it('✓ 中文 / 查询参数 / 空格等特殊字符被转义', () => {
    const raw = 'https://plastic.example/share?to=碳普惠&x=1 2'
    const qr = shareQrUrl(raw)
    expect(qr).toContain(`content=${encodeURIComponent(raw)}`)
    expect(qr).not.toContain('&x=1 2')
    expect(qr).not.toContain('?to=碳')
  })
})
