// 数字展示口径测试。
// 守的是一个反复出现的坑：后端 decimal 转 float 后带尾巴（1.1000000000000001），
// 而页面直接 {{ o.weight_kg }} 就把尾巴印上屏了；再叠加「缺值时显示 0」，
// 用户看到的是「0 kg」——他会以为自己交的塑料被吞了。
import { describe, it, expect } from 'vitest'
import { toFixed, fmtKg, fmtInt, fmtSigned, fmtTrim } from '@/utils/number'

describe('toFixed', () => {
  it('保留指定小数位', () => {
    expect(toFixed(1.1, 2)).toBe('1.10')
    expect(toFixed(2.345, 2)).toBe('2.35')
    expect(toFixed(3, 0)).toBe('3')
  })

  it('浮点尾巴被削掉，不会印成 1.1000000000000001', () => {
    expect(toFixed(1.1000000000000001, 2)).toBe('1.10')
    expect(toFixed(0.1 + 0.2, 2)).toBe('0.30')
  })

  it('千位加分隔符，方便一眼读数', () => {
    expect(toFixed(1234.5, 1)).toBe('1,234.5')
    expect(toFixed(1234567, 0)).toBe('1,234,567')
  })

  it('取不到值给「—」，不给 0：0 是有业务含义的数', () => {
    expect(toFixed(undefined)).toBe('—')
    expect(toFixed(null)).toBe('—')
    expect(toFixed('')).toBe('—')
    expect(toFixed(Number.NaN)).toBe('—')
    expect(toFixed('abc')).toBe('—')
  })

  it('传进来真的是 0 就显示 0', () => {
    expect(toFixed(0, 2)).toBe('0.00')
    expect(toFixed('0', 1)).toBe('0.0')
  })
})

describe('fmtKg', () => {
  it('公斤数固定两位小数', () => {
    expect(fmtKg(1)).toBe('1.00')
    expect(fmtKg(0.8)).toBe('0.80')
    expect(fmtKg(22.65)).toBe('22.65')
    expect(fmtKg(41.7)).toBe('41.70')
  })

  it('缺值给「—」', () => {
    expect(fmtKg(undefined)).toBe('—')
    expect(fmtKg(null)).toBe('—')
  })
})

describe('fmtInt', () => {
  it('计数取整并加千分位', () => {
    expect(fmtInt(61)).toBe('61')
    expect(fmtInt(1234)).toBe('1,234')
    // 计数出现小数是数据问题，展示上不编精度
    expect(fmtInt(61.9)).toBe('61')
  })

  it('缺值给「—」', () => {
    expect(fmtInt(undefined)).toBe('—')
    expect(fmtInt(null)).toBe('—')
  })
})

describe('fmtSigned', () => {
  it('正数补 +，负数保留 -', () => {
    expect(fmtSigned(5)).toBe('+5')
    expect(fmtSigned(-3)).toBe('-3')
    expect(fmtSigned(2.5, 1)).toBe('+2.5')
  })

  it('缺值返回「—」而不是「+—」', () => {
    // 老写法 '+' + toFixed(x) 在 x 缺失时会印出「+—」
    expect(fmtSigned(null)).toBe('—')
    expect(fmtSigned(undefined)).toBe('—')
    expect(fmtSigned('')).toBe('—')
  })
})

describe('fmtTrim', () => {
  it('最多保留指定位数并去尾零', () => {
    expect(fmtTrim(1)).toBe('1')
    expect(fmtTrim(1.2)).toBe('1.2')
    expect(fmtTrim(1.25, 1)).toBe('1.3')
    expect(fmtTrim(21.2, 2)).toBe('21.2')
    expect(fmtTrim(64, 2)).toBe('64')
  })

  it('削掉浮点尾巴，不印 0.30000000000000004', () => {
    expect(fmtTrim(0.1 + 0.2, 2)).toBe('0.3')
  })

  it('缺值给「—」', () => {
    expect(fmtTrim(null)).toBe('—')
    expect(fmtTrim(undefined)).toBe('—')
    expect(fmtTrim('')).toBe('—')
  })
})
