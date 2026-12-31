import { describe, it, expect } from 'vitest'
import { localizeMessage } from '@/utils/messages'

describe('localizeMessage · 后端报错本地化', () => {
  it('空值 / 纯空白回退通用失败提示', () => {
    expect(localizeMessage('')).toBe('操作失败，请稍后再试')
    expect(localizeMessage(null)).toBe('操作失败，请稍后再试')
    expect(localizeMessage(undefined)).toBe('操作失败，请稍后再试')
    expect(localizeMessage('   ')).toBe('操作失败，请稍后再试')
  })

  it('命中映射返回中文', () => {
    expect(localizeMessage('insufficient stock')).toBe('库存不足')
    expect(localizeMessage('insufficient points')).toBe('积分不足')
    expect(localizeMessage('access forbidden')).toBe('无操作权限')
  })

  it('匹配忽略大小写并裁剪首尾空白', () => {
    expect(localizeMessage('INSUFFICIENT STOCK')).toBe('库存不足')
    expect(localizeMessage('  insufficient stock  ')).toBe('库存不足')
  })

  it('已是中文原样透传，不二次翻译', () => {
    expect(localizeMessage('库存不足')).toBe('库存不足')
    expect(localizeMessage('当前账号尚未绑定加工坊')).toBe('当前账号尚未绑定加工坊')
  })

  it('未映射的未知英文回退通用提示', () => {
    expect(localizeMessage('some unrecoverable english error')).toBe('操作失败，请稍后再试')
  })
})
