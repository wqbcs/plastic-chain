import { describe, it, expect } from 'vitest'
import { unwrapPage } from '@/utils/page'

describe('unwrapPage', () => {
  it('读后端真实形状 items + pagination.total', () => {
    const r = unwrapPage({
      items: [{ id: 1 }, { id: 2 }],
      pagination: { page: 1, page_size: 20, total: 57, total_pages: 3 },
    })
    expect(r.items).toHaveLength(2)
    expect(r.total).toBe(57)
    expect(r.page).toBe(1)
    expect(r.pageSize).toBe(20)
  })

  it('兼容历史上的 list / total 平铺形状', () => {
    const r = unwrapPage({ list: [{ id: 9 }], total: 9 })
    expect(r.items).toHaveLength(1)
    expect(r.total).toBe(9)
  })

  it('没有 total 时用本页条数兜底，不报 0 条', () => {
    // total 报 0 会让「暂无记录」和「没有更多了」同时出现
    const r = unwrapPage({ items: [{ id: 1 }, { id: 2 }, { id: 3 }] })
    expect(r.total).toBe(3)
  })

  it('真的空列表就是空列表', () => {
    const r = unwrapPage({ items: [], pagination: { total: 0 } })
    expect(r.items).toEqual([])
    expect(r.total).toBe(0)
  })

  it('空入参不抛错', () => {
    for (const bad of [null, undefined, 0, 'x']) {
      const r = unwrapPage(bad)
      expect(r.items).toEqual([])
      expect(r.total).toBe(0)
    }
  })

  it('透传 has_more（有就给，没有为 null）', () => {
    expect(unwrapPage({ items: [], pagination: { has_more: true } }).hasMore).toBe(true)
    expect(unwrapPage({ items: [] }).hasMore).toBe(null)
  })
})
