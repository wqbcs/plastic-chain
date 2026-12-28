// 管理后台 API 契约单测：验证每个函数命中正确的 method + path + body
// 通过 vi.mock('@/api/index') 拦截 axios 实例，断言请求契约
import { describe, it, expect, vi, beforeEach } from 'vitest'
import http from '@/api/index'
import * as adminApi from '@/api/admin'

// 模拟 http（即 @/api/index 的默认导出）
vi.mock('@/api/index', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}))

const mockHttp = vi.mocked(http)

beforeEach(() => {
  vi.clearAllMocks()
  // 默认让每个方法返回带 items + pagination 的列表形态，便于同时验证返回值契约
  mockHttp.get.mockResolvedValue({ items: [], pagination: { total: 0 } })
  mockHttp.post.mockResolvedValue({ ok: true })
  mockHttp.put.mockResolvedValue({ ok: true })
  mockHttp.delete.mockResolvedValue({ ok: true })
})

describe('adjustUserPoints', () => {
  it('向 /admin/users/:id/adjust-points 发 POST，body 为 {amount, description}', async () => {
    await adminApi.adjustUserPoints('u-100', 120, '客诉补偿')

    expect(mockHttp.post).toHaveBeenCalledTimes(1)
    expect(mockHttp.post).toHaveBeenCalledWith('/admin/users/u-100/adjust-points', {
      amount: 120,
      description: '客诉补偿',
    })
  })

  it('body 不包含废弃字段 reason', async () => {
    const [url, body] = await capturePost(adminApi.adjustUserPoints, 'u-1', -50, '扣减')
    expect(url).toBe('/admin/users/u-1/adjust-points')
    expect(body).not.toHaveProperty('reason')
    expect(Object.keys(body).sort()).toEqual(['amount', 'description'])
  })
})

describe('updateConfig', () => {
  it('向 /admin/configs/:key 发 PUT，body 为 {value}', async () => {
    await adminApi.updateConfig('POINT_RULE', 'v2')

    expect(mockHttp.put).toHaveBeenCalledTimes(1)
    expect(mockHttp.put).toHaveBeenCalledWith('/admin/configs/POINT_RULE', { value: 'v2' })
  })

  it('body 不包含废弃字段 config_type，也不整体传对象', async () => {
    const [url, body] = await capturePut(adminApi.updateConfig, 'K', 'V')
    expect(url).toBe('/admin/configs/K')
    expect(body).toEqual({ value: 'V' })
    expect(body).not.toHaveProperty('config_type')
    expect(body).not.toHaveProperty('config_key')
  })
})

describe('listUsers', () => {
  it('向 /admin/users 发 GET，查询参数名为 page_size（非 pageSize）', async () => {
    await adminApi.listUsers(2, 15)

    expect(mockHttp.get).toHaveBeenCalledTimes(1)
    expect(mockHttp.get).toHaveBeenCalledWith('/admin/users', { params: { page: 2, page_size: 15 } })
  })

  it('参数名严格为 page_size，绝不出现 pageSize', async () => {
    const [url, opts] = await captureGet(adminApi.listUsers, 1, 20)
    expect(url).toBe('/admin/users')
    expect(opts.params).toHaveProperty('page_size', 20)
    expect(opts.params).not.toHaveProperty('pageSize')
  })

  it('返回值即后端 data：视图消费 data.items 与 data.pagination.total', async () => {
    const shaped = { items: [{ id: 1, points_balance: 10 }], pagination: { total: 7 } }
    mockHttp.get.mockResolvedValueOnce(shaped)

    const data = await adminApi.listUsers(1, 20)
    expect(data).toBe(shaped)
    expect(Array.isArray(data.items)).toBe(true)
    expect(data.items).toHaveLength(1)
    expect(data.pagination.total).toBe(7)
  })
})

describe('其他 list 端点返回契约（视图消费形态）', () => {
  it('listExchangeItems 命中 /admin/exchange-items?page&page_size，返回 items+pagination', async () => {
    const shaped = { items: [{ id: 9 }], pagination: { total: 4 } }
    mockHttp.get.mockResolvedValueOnce(shaped)

    const data = await adminApi.listExchangeItems(1, 10)
    expect(mockHttp.get).toHaveBeenCalledWith('/admin/exchange-items', {
      params: { page: 1, page_size: 10 },
    })
    expect(data.pagination.total).toBe(4)
    expect(data.items).toHaveLength(1)
  })

  it('listOrders 命中 /admin/orders?page&page_size，返回 items+pagination', async () => {
    const shaped = { items: [{ id: 5, total_points: 30 }], pagination: { total: 2 } }
    mockHttp.get.mockResolvedValueOnce(shaped)

    const data = await adminApi.listOrders(1, 10)
    expect(mockHttp.get).toHaveBeenCalledWith('/admin/orders', {
      params: { page: 1, page_size: 10 },
    })
    expect(data.items[0].total_points).toBe(30)
    expect(data.pagination.total).toBe(2)
  })

  it('listRecoveryPoints 命中 /admin/recovery-points，返回 recovery_points 数组', async () => {
    const shaped = { recovery_points: [{ id: 1, lat: 31.2, lng: 121.5 }] }
    mockHttp.get.mockResolvedValueOnce(shaped)

    const data = await adminApi.listRecoveryPoints()
    expect(mockHttp.get).toHaveBeenCalledWith('/admin/recovery-points')
    expect(Array.isArray(data.recovery_points)).toBe(true)
    expect(data.recovery_points[0].lat).toBe(31.2)
  })

  it('createRecoveryPoint 命中 POST /admin/recovery-points', async () => {
    mockHttp.post.mockResolvedValueOnce({ id: 9, name: '新点位' })

    const payload = { name: '新点位', address: '某某路 1 号', lat: 36.06, lng: 103.83 }
    const data = await adminApi.createRecoveryPoint(payload)
    expect(mockHttp.post).toHaveBeenCalledWith('/admin/recovery-points', payload)
    expect(data.id).toBe(9)
  })

  it('bindPointVerifier 命中 /admin/recovery-points/:id/verifier 并原样带回初始口令', async () => {
    mockHttp.post.mockResolvedValueOnce({
      recovery_point_id: 4,
      manager_user_id: 16,
      phone: '13900000001',
      role: 'manager',
      created: true,
      initial_password: 'Abc123456789',
    })

    const data = await adminApi.bindPointVerifier(4, { phone: '13900000001' })
    expect(mockHttp.post).toHaveBeenCalledWith('/admin/recovery-points/4/verifier', { phone: '13900000001' })
    // 初始口令只在这一次响应里出现，界面必须拿到才能交给点位负责人
    expect(data.initial_password).toBe('Abc123456789')
    expect(data.created).toBe(true)
  })

  it('listConfigs 命中 /admin/configs，返回 configs 数组', async () => {    const shaped = { configs: [{ config_key: 'K', config_value: 'V' }] }
    mockHttp.get.mockResolvedValueOnce(shaped)

    const data = await adminApi.listConfigs()
    expect(mockHttp.get).toHaveBeenCalledWith('/admin/configs')
    expect(Array.isArray(data.configs)).toBe(true)
    expect(data.configs[0].config_key).toBe('K')
  })
})

describe('CRUD 端点契约', () => {
  it('createExchangeItem -> POST /admin/exchange-items，原样透传 payload', async () => {
    const payload = { name: '瓶', required_points: 5 }
    await adminApi.createExchangeItem(payload)
    expect(mockHttp.post).toHaveBeenCalledWith('/admin/exchange-items', payload)
  })

  it('updateExchangeItem -> PUT /admin/exchange-items/:id', async () => {
    const payload = { required_points: 6 }
    await adminApi.updateExchangeItem(42, payload)
    expect(mockHttp.put).toHaveBeenCalledWith('/admin/exchange-items/42', payload)
  })

  it('deleteExchangeItem -> DELETE /admin/exchange-items/:id', async () => {
    await adminApi.deleteExchangeItem(42)
    expect(mockHttp.delete).toHaveBeenCalledWith('/admin/exchange-items/42')
  })

  it('getDashboard -> GET /admin/dashboard', async () => {
    await adminApi.getDashboard()
    expect(mockHttp.get).toHaveBeenCalledWith('/admin/dashboard')
  })

  // 停用 / 启用点位：只改 status 一列，恢复是零成本反向操作，
  // 因此这两个调用必须是同一路径、只差 body 里的枚举值。
  // 解除绑定与绑定是同一路径，只差 method：POST 挂、DELETE 撤。
  it('unbindPointVerifier -> DELETE /admin/recovery-points/:id/verifier', async () => {
    await adminApi.unbindPointVerifier(4)
    expect(mockHttp.delete).toHaveBeenCalledWith('/admin/recovery-points/4/verifier')
    expect(mockHttp.post).not.toHaveBeenCalled()
  })

  it('updateRecoveryPointStatus 停用 -> PUT /admin/recovery-points/:id/status {status:INACTIVE}', async () => {
    await adminApi.updateRecoveryPointStatus(4, 'INACTIVE')
    expect(mockHttp.put).toHaveBeenCalledWith('/admin/recovery-points/4/status', { status: 'INACTIVE' })
  })

  it('updateRecoveryPointStatus 启用 -> 同一路径只换枚举，不得拼出别的端点', async () => {
    await adminApi.updateRecoveryPointStatus(4, 'ACTIVE')
    expect(mockHttp.put).toHaveBeenCalledWith('/admin/recovery-points/4/status', { status: 'ACTIVE' })
    expect(mockHttp.post).not.toHaveBeenCalled()
    expect(mockHttp.delete).not.toHaveBeenCalled()
  })
})

// ---- helpers：调用异步 api 并返回 [url, body/opts] ----
async function capturePost(fn, ...args) {
  await fn(...args)
  const [url, body] = mockHttp.post.mock.calls[0]
  return [url, body]
}
async function capturePut(fn, ...args) {
  await fn(...args)
  const [url, body] = mockHttp.put.mock.calls[0]
  return [url, body]
}
async function captureGet(fn, ...args) {
  await fn(...args)
  const [url, opts] = mockHttp.get.mock.calls[0]
  return [url, opts]
}
