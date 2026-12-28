import { describe, it, expect } from 'vitest'
import { materialKey, materialLabel, materialsLabelList } from '@/utils/material'

// 用一份最小的假词典代替 t()：有词条返回译文，没词条原样返回键名（与 i18n.js 行为一致）
const dict = {
  'feed.material.PET': 'PET 塑料瓶',
  'feed.material.HDPE': 'HDPE 塑料桶',
}
const t = (key) => dict[key] || key

describe('materialKey', () => {
  it('拼词条键', () => {
    expect(materialKey('PET')).toBe('feed.material.PET')
  })

  it('空码给空串，不拼出 feed.material.undefined 这种键', () => {
    expect(materialKey('')).toBe('')
    expect(materialKey(undefined)).toBe('')
  })
})

describe('materialLabel', () => {
  it('有词条用词条', () => {
    expect(materialLabel('PET', t)).toBe('PET 塑料瓶')
  })

  it('没词条回落原始码，不臆造译名', () => {
    expect(materialLabel('PP', t)).toBe('PP')
  })

  it('空码用调用方给的兜底文案', () => {
    expect(materialLabel('', t, '未知材质')).toBe('未知材质')
    expect(materialLabel(null, t)).toBe('')
  })
})

describe('materialsLabelList', () => {
  it('逗号串拆成展示名列表', () => {
    expect(materialsLabelList('PET, PP', t)).toEqual(['PET 塑料瓶', 'PP'])
  })

  it('空值给空数组，不产生一个空串元素', () => {
    expect(materialsLabelList('', t)).toEqual([])
    expect(materialsLabelList(null, t)).toEqual([])
    expect(materialsLabelList(' , ', t)).toEqual([])
  })
})
