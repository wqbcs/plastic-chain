/**
 * 后端分页信封的解包。
 *
 * 为什么要有这个文件：后端所有列表接口都走 `response.Paginated`，形状是
 *
 *   { code, message, data: { items: [...], pagination: { page, page_size, total, total_pages } } }
 *
 * 前端取到的是 `data`（api 层已剥掉外层）。但页面里出现过两种记错的写法：
 * 读 `data.list` / `data.total`，字段名根本不存在。后果不是「显示得不好看」，
 * 而是整页永远空：「暂无流水记录」配着余额 80 分，「暂无通知」配着红点未读。
 * 而且 `total` 取不到会退成 0，翻页组件同时还会显示「没有更多了」——
 * 两个错互相印证，看起来像真的没数据。
 *
 * 这里把「怎么从分页信封里拿列表和总数」收成一个入口，顺带兼容历史上出现过的
 * `list`/`total` 平铺形状，避免老接口或旧 mock 直接把页面打空。
 */

/**
 * @param {object|null|undefined} payload api 层已剥壳的 data
 * @returns {{items: any[], total: number, hasMore: boolean|null, page: number, pageSize: number}}
 */
export function unwrapPage(payload) {
  if (!payload || typeof payload !== 'object') {
    return { items: [], total: 0, hasMore: null, page: 1, pageSize: 20 }
  }

  const items = Array.isArray(payload.items)
    ? payload.items
    : Array.isArray(payload.list) // 历史形状
      ? payload.list
      : []

  const meta = payload.pagination && typeof payload.pagination === 'object' ? payload.pagination : {}
  const rawTotal = meta.total ?? payload.total
  const total = Number(rawTotal)
  // total 缺失时用本页条数兜底：宁可「只显示这一页」也不报 0 条
  const safeTotal = Number.isFinite(total) ? total : items.length

  const page = Number(meta.page ?? payload.page)
  const pageSize = Number(meta.page_size ?? payload.page_size ?? payload.size)

  return {
    items,
    total: safeTotal,
    hasMore: typeof meta.has_more === 'boolean' ? meta.has_more : null,
    page: Number.isFinite(page) && page > 0 ? page : 1,
    pageSize: Number.isFinite(pageSize) && pageSize > 0 ? pageSize : 20,
  }
}
