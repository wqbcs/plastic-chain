/**
 * 定位链路（utils/geo.js）测试。
 *
 * 这里守的是「失败要能说清原因」这件事：页面要靠 reason 决定给用户看
 * 「去权限里允许」还是「开定位」还是「在地图上选点」。全归成 null
 * 会让重试按钮看起来没反应。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import {
  locate,
  locateWithReason,
  permissionState,
  LOCATION_REASON,
  LOCATION_SOURCE,
  PERMISSION_STATE,
  DEFAULT_CENTER,
} from '@/utils/geo'

const realGeo = navigator.geolocation

function stubGeo(impl) {
  Object.defineProperty(navigator, 'geolocation', { value: impl, configurable: true })
}

beforeEach(() => {
  global.wx = undefined
})

afterEach(() => {
  Object.defineProperty(navigator, 'geolocation', { value: realGeo, configurable: true })
  Object.defineProperty(navigator, 'permissions', { value: undefined, configurable: true })
  vi.useRealTimers()
})

describe('geo - 环境能力', () => {
  it('既没有 wx 也没有 navigator.geolocation 时返回 unsupported', async () => {
    stubGeo(undefined)
    const res = await locateWithReason()
    expect(res.point).toBeNull()
    expect(res.reason).toBe(LOCATION_REASON.UNSUPPORTED)
  })

  it('locate() 是 locateWithReason() 的薄封装：失败只回 null', async () => {
    stubGeo(undefined)
    await expect(locate()).resolves.toBeNull()
  })

  it('默认视野是兰工坪校区东门，且是有效坐标', () => {
    expect(DEFAULT_CENTER.lat).toBeCloseTo(36.054778, 6)
    expect(DEFAULT_CENTER.lng).toBeCloseTo(103.777496, 6)
  })
})

describe('geo - 浏览器定位', () => {
  it('成功时把 WGS-84 转成 GCJ-02，并标记来源为 browser', async () => {
    stubGeo({
      getCurrentPosition: (ok) => ok({ coords: { latitude: 36.05, longitude: 103.77 } }),
    })
    const res = await locateWithReason()
    expect(res.reason).toBe(LOCATION_REASON.OK)
    expect(res.point.source).toBe(LOCATION_SOURCE.BROWSER)
    // GCJ-02 与 WGS-84 在兰州差几百米，换算后坐标必须变了
    expect(res.point.lat).not.toBe(36.05)
    expect(Math.abs(res.point.lat - 36.05)).toBeLessThan(0.01)
  })

  it('用户拒绝（code=1）→ denied', async () => {
    stubGeo({ getCurrentPosition: (_ok, fail) => fail({ code: 1 }) })
    expect((await locateWithReason()).reason).toBe(LOCATION_REASON.DENIED)
  })

  it('定位不可用（code=2）→ unavailable', async () => {
    stubGeo({ getCurrentPosition: (_ok, fail) => fail({ code: 2 }) })
    expect((await locateWithReason()).reason).toBe(LOCATION_REASON.UNAVAILABLE)
  })

  it('浏览器自己超时（code=3）→ timeout', async () => {
    stubGeo({ getCurrentPosition: (_ok, fail) => fail({ code: 3 }) })
    expect((await locateWithReason()).reason).toBe(LOCATION_REASON.TIMEOUT)
  })

  it('坐标非法（0,0）不当作定位成功', async () => {
    stubGeo({ getCurrentPosition: (ok) => ok({ coords: { latitude: 0, longitude: 0 } }) })
    const res = await locateWithReason()
    expect(res.point).toBeNull()
    expect(res.reason).toBe(LOCATION_REASON.INVALID)
  })

  it('用户既不点允许也不点拒绝（永不回调）时自己兜超时', async () => {
    vi.useFakeTimers()
    stubGeo({ getCurrentPosition: () => {} })
    const pending = locateWithReason()
    // 用 async 版本推进：先让微任务把 setTimeout 注册上，再跳过 10s
    await vi.advanceTimersByTimeAsync(10001)
    const res = await pending
    expect(res.point).toBeNull()
    expect(res.reason).toBe(LOCATION_REASON.TIMEOUT)
  })
})

describe('geo - 授权状态查询', () => {
  it('没有 Permissions API 时返回 unknown', async () => {
    Object.defineProperty(navigator, 'permissions', { value: undefined, configurable: true })
    await expect(permissionState()).resolves.toBe(PERMISSION_STATE.UNKNOWN)
  })

  it('把浏览器返回的状态原样透出（denied / prompt / granted）', async () => {
    Object.defineProperty(navigator, 'permissions', {
      value: { query: async () => ({ state: 'prompt' }) },
      configurable: true,
    })
    await expect(permissionState()).resolves.toBe(PERMISSION_STATE.PROMPT)
  })

  it('query 抛错时不炸，降级成 unknown', async () => {
    Object.defineProperty(navigator, 'permissions', {
      value: {
        query: async () => {
          throw new Error('unsupported name')
        },
      },
      configurable: true,
    })
    await expect(permissionState()).resolves.toBe(PERMISSION_STATE.UNKNOWN)
  })
})

describe('geo - 微信定位优先', () => {
  it('微信可用时直接用它，且坐标已是 GCJ-02（不再转换）', async () => {
    const browserSpy = vi.fn()
    stubGeo({ getCurrentPosition: browserSpy })
    global.wx = {
      getLocation: ({ success }) => success({ latitude: 36.054778, longitude: 103.777496 }),
    }
    const res = await locateWithReason()
    expect(res.point).toMatchObject({ lat: 36.054778, lng: 103.777496, source: LOCATION_SOURCE.WECHAT })
    expect(browserSpy).not.toHaveBeenCalled()
  })

  it('微信拒绝后降级到浏览器', async () => {
    stubGeo({ getCurrentPosition: (ok) => ok({ coords: { latitude: 36.05, longitude: 103.77 } }) })
    global.wx = {
      getLocation: ({ fail }) => fail({ errMsg: 'getLocation:fail auth deny' }),
    }
    const res = await locateWithReason()
    expect(res.point.source).toBe(LOCATION_SOURCE.BROWSER)
  })

  it('微信返回非法坐标时也降级，不把 (0,0) 当结果', async () => {
    stubGeo(undefined)
    global.wx = {
      getLocation: ({ success }) => success({ latitude: 0, longitude: 0 }),
    }
    const res = await locateWithReason()
    expect(res.point).toBeNull()
    expect(res.reason).toBe(LOCATION_REASON.UNSUPPORTED)
  })
})
