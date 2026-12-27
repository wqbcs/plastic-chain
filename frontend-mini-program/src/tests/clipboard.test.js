/**
 * 复制地址的三路降级（P2 弱网/跨端兜底）。
 *
 * 三条路径都测，是因为真实世界里这三条都会遇到：
 *   - https/localhost → navigator.clipboard；
 *   - 微信内 → wx.setClipboardData；
 *   - 局域网 http（非安全上下文）→ execCommand 兜底。
 * 只处理第一条的实现会在手机浏览器上静默失败。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { copyText } from '@/utils/clipboard'

beforeEach(() => {
  vi.unstubAllGlobals()
  document.body.innerHTML = ''
})

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.innerHTML = ''
})

describe('copyText - navigator.clipboard 路径', () => {
  it('✓ 安全上下文下写入并返回 true', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })

    await expect(copyText('  兰州市七里河区兰工坪校区东门  ')).resolves.toBe(true)
    expect(writeText).toHaveBeenCalledWith('兰州市七里河区兰工坪校区东门')
  })

  it('✓ 权限被拒时继续降级，而不是直接失败', async () => {
    const writeText = vi.fn().mockRejectedValue(new Error('NotAllowedError'))
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    document.execCommand = vi.fn().mockReturnValue(true)

    await expect(copyText('地址')).resolves.toBe(true)
    expect(writeText).toHaveBeenCalled()
    expect(document.execCommand).toHaveBeenCalledWith('copy')
  })
})

describe('copyText - 微信路径', () => {
  it('✓ 无 clipboard 时走 wx.setClipboardData', async () => {
    vi.stubGlobal('navigator', {})
    const setClipboardData = vi.fn(({ success }) => success && success())
    vi.stubGlobal('wx', { setClipboardData })

    await expect(copyText('兰工坪校区东门')).resolves.toBe(true)
    expect(setClipboardData).toHaveBeenCalled()
  })

  it('✓ wx 回调失败时如实返回 false（不谎报成功）', async () => {
    vi.stubGlobal('navigator', {})
    vi.stubGlobal('wx', { setClipboardData: ({ fail }) => fail && fail() })

    await expect(copyText('地址')).resolves.toBe(false)
  })
})

describe('copyText - execCommand 兜底与边界', () => {
  it('✓ 非安全上下文用临时 textarea，且复制后清理 DOM', async () => {
    vi.stubGlobal('navigator', {})
    document.execCommand = vi.fn().mockReturnValue(true)

    await expect(copyText('地址A')).resolves.toBe(true)
    expect(document.body.querySelector('textarea')).toBeNull()
  })

  it('✓ execCommand 不可用时返回 false', async () => {
    vi.stubGlobal('navigator', {})
    document.execCommand = undefined

    await expect(copyText('地址A')).resolves.toBe(false)
  })

  it('✓ 空/非字符串输入直接 false，不触碰剪贴板', async () => {
    const writeText = vi.fn()
    vi.stubGlobal('navigator', { clipboard: { writeText } })

    await expect(copyText('')).resolves.toBe(false)
    await expect(copyText('   ')).resolves.toBe(false)
    await expect(copyText(null)).resolves.toBe(false)
    await expect(copyText(undefined)).resolves.toBe(false)
    expect(writeText).not.toHaveBeenCalled()
  })
})
