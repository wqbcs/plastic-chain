import { describe, it, expect } from 'vitest'
import {
  verifyFailureKey,
  verifyErrorCode,
  isSessionExpired,
  VERIFY_ERR_EXPIRED,
} from '@/utils/verifyErrors'

/** 构造一个和后端信封同形的请求异常。 */
function errWithCode(code) {
  return { response: { status: 400, data: { code, message: 'x', data: null } } }
}

describe('verifyErrorCode', () => {
  it('读取后端信封里的业务码', () => {
    expect(verifyErrorCode(errWithCode(4006))).toBe(4006)
  })

  it('字符串码也能归一成数字（wx.request 的 data 可能被序列化）', () => {
    expect(verifyErrorCode(errWithCode('4007'))).toBe(4007)
  })

  it('拿不到码时返回 0，不猜原因', () => {
    expect(verifyErrorCode(new Error('network'))).toBe(0)
    expect(verifyErrorCode(null)).toBe(0)
    expect(verifyErrorCode({ response: { status: 500, data: null } })).toBe(0)
    expect(verifyErrorCode(errWithCode('not-a-code'))).toBe(0)
  })
})

describe('verifyFailureKey', () => {
  it('码过期指向「让用户重新生成」而不是笼统失败', () => {
    expect(verifyFailureKey(errWithCode(VERIFY_ERR_EXPIRED))).toBe('verifyScan.err_expired')
  })

  it('已核销与码无效分开归因', () => {
    expect(verifyFailureKey(errWithCode(4007))).toBe('verifyScan.err_already')
    expect(verifyFailureKey(errWithCode(4008))).toBe('verifyScan.err_invalid')
  })

  it('未知失败保留通用文案', () => {
    expect(verifyFailureKey(new Error('boom'))).toBe('verifyScan.verify_invalid')
    expect(verifyFailureKey(errWithCode(9999))).toBe('verifyScan.verify_invalid')
  })

  it('调用方可以换掉兜底文案（拒绝接口用自己的失败提示）', () => {
    expect(verifyFailureKey(new Error('boom'), 'verifyScan.reject_failed')).toBe('verifyScan.reject_failed')
    // 已知原因仍然优先于兜底文案
    expect(verifyFailureKey(errWithCode(4006), 'verifyScan.reject_failed')).toBe('verifyScan.err_expired')
  })

  it('登录过期是独立原因，且能被页面识别出来去清会话', () => {
    expect(verifyFailureKey(errWithCode(40101))).toBe('verifyScan.err_session')
    expect(isSessionExpired(errWithCode(40101))).toBe(true)
    expect(isSessionExpired(errWithCode(4006))).toBe(false)
    expect(isSessionExpired(new Error('boom'))).toBe(false)
  })
})
