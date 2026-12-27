/**
 * 本机验签（ADR-032 闭环）—— 与 Node 侧 tools/dpp-sign.mjs 的**交叉一致**测试。
 *
 * 这条链路最怕的不是「验证失败」，而是「两边各算一套，永远对不上却都自称通过」。
 * 所以这里不写死期望值，而是：Node 用演示私钥签一份 → 前端实现用公钥验，
 * 结论必须与 Node 侧 verifyOffline 一致；改一个字节，两边都必须是 invalid。
 */
import { describe, it, expect } from 'vitest'
import { createHash, createPrivateKey, sign as edSign, webcrypto } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { signingMessageBytes, SIG_ALGO } from '../../../shared/dpp-sign-core.mjs'
import { verifyOffline, signableFields } from '../../../tools/dpp-sign.mjs'
import { verifySignatureLocal, resolveJwksUrl, fetchJwks, __clearJwksCache, LOCAL_SIG_STATUS } from '@/utils/dppVerifyClient'

const KEY_PATH = resolve(process.cwd(), '../tools/dpp-demo-key.json')
const DEMO = JSON.parse(readFileSync(KEY_PATH, 'utf8'))
const SIGNED_AT = '2026-12-27T00:00:00Z'
const SUBTLE = webcrypto.subtle

const VIEW = {
  batch_no: 'SL2026PET001',
  product_name: '再生 PET 切片（rPET）',
  carbon_footprint_kg: 192.4,
  produced_at: '2026-11',
  seal_hash: '64692b94', // 内部印章字段：不参与对外签名
  algo: 'HMAC-SHA256-CHAIN-V1',
  payload_hash: '0b22aa82',
}

const JWKS = {
  keys: [{ kty: 'OKP', crv: 'Ed25519', kid: DEMO.kid, x: DEMO.public_key_raw_b64url }],
}

function realSignature(view = VIEW, kid = DEMO.kid, signedAt = SIGNED_AT) {
  const priv = createPrivateKey({ key: Buffer.from(DEMO.private_key_pkcs8_b64, 'base64'), format: 'der', type: 'pkcs8' })
  const msg = signingMessageBytes(signableFields(view), signedAt, kid)
  const digest = createHash('sha256').update(Buffer.from(msg)).digest()
  return {
    algo: SIG_ALGO,
    kid,
    signed_at: signedAt,
    sig: edSign(null, digest, priv).toString('base64url'),
    public_key_url: '/open/.well-known/dpp-keys.json',
  }
}

describe('verifySignatureLocal - 在本机算出结论，而不是相信平台的结论', () => {
  it('正常态：Node 签的签名，浏览器实现验得通过（两侧口径一致）', async () => {
    const signature = realSignature()
    const local = await verifySignatureLocal(VIEW, signature, JWKS, { subtle: SUBTLE })
    expect(local.status).toBe(LOCAL_SIG_STATUS.VALID)
    // 交叉验证：Node 侧独立实现必须同结论
    expect(verifyOffline(signableFields(VIEW), signature, JWKS).valid).toBe(true)
  })

  it('改一字节（碳足迹 192.4 → 192.5）：本机必须判不通过', async () => {
    const signature = realSignature()
    const tampered = { ...VIEW, carbon_footprint_kg: 192.5 }
    const local = await verifySignatureLocal(tampered, signature, JWKS, { subtle: SUBTLE })
    expect(local.status).toBe(LOCAL_SIG_STATUS.INVALID)
    expect(verifyOffline(signableFields(tampered), signature, JWKS).valid).toBe(false)
  })

  it('改 signed_at：必须不通过（签名绑定时间点）', async () => {
    const signature = { ...realSignature(), signed_at: '2026-12-28T00:00:00Z' }
    const local = await verifySignatureLocal(VIEW, signature, JWKS, { subtle: SUBTLE })
    expect(local.status).toBe(LOCAL_SIG_STATUS.INVALID)
  })

  it('换 kid：判「无法验证」，而不是「有效」也不是「无效」', async () => {
    const signature = { ...realSignature(), kid: 'demo-2099-01' }
    const local = await verifySignatureLocal(VIEW, signature, JWKS, { subtle: SUBTLE })
    expect(local.status).toBe(LOCAL_SIG_STATUS.UNKNOWN_KID)
    expect(verifyOffline(signableFields(VIEW), signature, JWKS).reason).toBe('unknown_kid')
  })

  it('没有 WebCrypto：如实说「这台设备验不了」，不能冒充通过', async () => {
    const local = await verifySignatureLocal(VIEW, realSignature(), JWKS, { subtle: null })
    expect(local.status).toBe(LOCAL_SIG_STATUS.UNSUPPORTED_ENV)
  })

  it('没有签名 / 算法不认识：各自成状态，不混成「无效」', async () => {
    expect((await verifySignatureLocal(VIEW, null, JWKS, { subtle: SUBTLE })).status).toBe(LOCAL_SIG_STATUS.NO_SIGNATURE)
    expect((await verifySignatureLocal(VIEW, undefined, JWKS, { subtle: SUBTLE })).status).toBe(LOCAL_SIG_STATUS.NO_SIGNATURE)
    const bad = await verifySignatureLocal(VIEW, { ...realSignature(), algo: 'RSA-PKCS1' }, JWKS, { subtle: SUBTLE })
    expect(bad.status).toBe(LOCAL_SIG_STATUS.UNSUPPORTED_ALGO)
  })

  it('签名被改成乱码：判不通过且不抛错（页面不能因为验签崩掉）', async () => {
    const signature = { ...realSignature(), sig: 'AAAA' }
    const local = await verifySignatureLocal(VIEW, signature, JWKS, { subtle: SUBTLE })
    expect(local.status).toBe(LOCAL_SIG_STATUS.INVALID)
  })

  it('公钥长度不对：判 bad_key（缺材料 ≠ 被篡改）', async () => {
    const jwks = { keys: [{ kty: 'OKP', crv: 'Ed25519', kid: DEMO.kid, x: 'AAAA' }] }
    const local = await verifySignatureLocal(VIEW, realSignature(), jwks, { subtle: SUBTLE })
    expect(local.status).toBe(LOCAL_SIG_STATUS.BAD_KEY)
  })

  it('同一个签名验两次结论稳定（幂等，不做副作用缓存）', async () => {
    const signature = realSignature()
    const a = await verifySignatureLocal(VIEW, signature, JWKS, { subtle: SUBTLE })
    const b = await verifySignatureLocal(VIEW, signature, JWKS, { subtle: SUBTLE })
    expect(a.status).toBe(b.status)
    expect(a.status).toBe(LOCAL_SIG_STATUS.VALID)
  })
})

describe('JWKS 取用', () => {
  it('地址 = API 根 + core 里的固定路径（不把 /api/v1 写死在别处）', () => {
    expect(resolveJwksUrl('/api/v1')).toBe('/api/v1/open/.well-known/dpp-keys.json')
    expect(resolveJwksUrl('http://localhost:8080/api/v1/')).toBe('http://localhost:8080/api/v1/open/.well-known/dpp-keys.json')
  })

  it('取到公钥集后缓存；裸 JWKS 与信封两种形状都能读', async () => {
    __clearJwksCache()
    let calls = 0
    const fakeFetch = async () => {
      calls += 1
      return { ok: true, json: async () => ({ keys: [{ kid: 'a', x: 'b' }] }) }
    }
    const orig = globalThis.fetch
    globalThis.fetch = fakeFetch
    try {
      const first = await fetchJwks({ url: '/x', force: true })
      const second = await fetchJwks({ url: '/x' })
      expect(first.keys).toHaveLength(1)
      expect(second).toBe(first)
      expect(calls).toBe(1)
    } finally {
      globalThis.fetch = orig
      __clearJwksCache()
    }
  })

  it('公钥集取不到时报错，不返回空 keys 冒充「没有公钥」', async () => {
    __clearJwksCache()
    const orig = globalThis.fetch
    globalThis.fetch = async () => ({ ok: false, status: 503, json: async () => ({}) })
    try {
      await expect(fetchJwks({ url: '/x', force: true })).rejects.toThrow(/503/)
    } finally {
      globalThis.fetch = orig
      __clearJwksCache()
    }
  })
})
