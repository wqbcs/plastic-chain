import { describe, it, expect } from 'vitest'
import { categoryLabel, categoryL2Label, roleLabel } from '@/utils/constants'

describe('categoryLabel · 一级类目中文名', () => {
  it('已知类目返回中文 label', () => {
    expect(categoryLabel('ART')).toBe('文创周边')
    expect(categoryLabel('OFFICE')).toBe('办公用品')
    expect(categoryLabel('HOME')).toBe('家居生活')
    expect(categoryLabel('LIMITED')).toBe('联名限定')
  })

  it('未知码原样回退，空值回退「未分类」', () => {
    expect(categoryLabel('UNKNOWN_CODE')).toBe('UNKNOWN_CODE')
    expect(categoryLabel('')).toBe('未分类')
    expect(categoryLabel(null)).toBe('未分类')
    expect(categoryLabel(undefined)).toBe('未分类')
  })
})

describe('categoryL2Label · 二级类目中文名', () => {
  it('已知二级类目返回中文 label', () => {
    expect(categoryL2Label('KEYCHAIN')).toBe('钥匙扣')
    expect(categoryL2Label('DESK')).toBe('桌面收纳')
    expect(categoryL2Label('GARDEN')).toBe('园艺')
    expect(categoryL2Label('BAG')).toBe('包袋')
  })

  it('空值回退「未细分」，未知码原样回退', () => {
    expect(categoryL2Label('')).toBe('未细分')
    expect(categoryL2Label(null)).toBe('未细分')
    expect(categoryL2Label(undefined)).toBe('未细分')
    expect(categoryL2Label('NOPE_L2')).toBe('NOPE_L2')
  })
})

describe('roleLabel · 角色展示名', () => {
  it('已知角色返回中文名', () => {
    expect(roleLabel('admin')).toBe('管理员')
    expect(roleLabel('SUPER_ADMIN')).toBe('超级管理员')
  })

  it('未知角色原样回退，空值回退「未知」', () => {
    expect(roleLabel('editor')).toBe('editor')
    expect(roleLabel('')).toBe('未知')
    expect(roleLabel(null)).toBe('未知')
    expect(roleLabel(undefined)).toBe('未知')
  })
})
