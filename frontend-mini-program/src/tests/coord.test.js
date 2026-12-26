/**
 * 坐标系工具单测。
 *
 * 这些常量的意义：GCJ-02 与 WGS-84 在国内相差 300–700 米。转换写错不会抛异常，
 * 只会让 marker 稳定偏到隔壁街区——这类 bug 只能靠数值断言拦下来。
 */
import { describe, it, expect } from 'vitest'
import {
  outOfChina,
  isValidLatLng,
  wgs84ToGcj02,
  gcj02ToWgs84,
  haversineMeters,
  bd09ToGcj02,
} from '@/utils/coord'

const LANZHOU = { lat: 36.05, lng: 103.77 }

describe('outOfChina', () => {
  it('国内坐标不视为境外', () => {
    expect(outOfChina(LANZHOU.lat, LANZHOU.lng)).toBe(false)
    expect(outOfChina(39.9, 116.4)).toBe(false)
  })

  it('伦敦/东京以东之外的坐标视为境外', () => {
    expect(outOfChina(51.5, -0.12)).toBe(true)
    expect(outOfChina(35.68, 139.69)).toBe(true)
  })
})

describe('isValidLatLng', () => {
  it('拒绝 (0,0)：业务上它永远代表「没有定位」', () => {
    expect(isValidLatLng(0, 0)).toBe(false)
  })

  it('拒绝 NaN / 越界 / 非数值', () => {
    expect(isValidLatLng(NaN, 103.7)).toBe(false)
    expect(isValidLatLng(36, undefined)).toBe(false)
    expect(isValidLatLng('36', 103.7)).toBe(false)
    expect(isValidLatLng(91, 103.7)).toBe(false)
    expect(isValidLatLng(36, 181)).toBe(false)
  })

  it('接受兰州坐标', () => {
    expect(isValidLatLng(LANZHOU.lat, LANZHOU.lng)).toBe(true)
  })
})

describe('wgs84ToGcj02', () => {
  it('兰州一带偏移量落在 100–800 米区间', () => {
    const gcj = wgs84ToGcj02(LANZHOU.lat, LANZHOU.lng)
    const drift = haversineMeters(LANZHOU.lat, LANZHOU.lng, gcj.lat, gcj.lng)
    expect(drift).toBeGreaterThan(100)
    expect(drift).toBeLessThan(800)
  })

  it('偏移量级合理（各分量都在一个街区内）', () => {
    const gcj = wgs84ToGcj02(LANZHOU.lat, LANZHOU.lng)
    // 方向与分量大小随地区而变（兰州一带纬度分量只有约 0.0002 度），
    // 所以这里只断言「确实偏了、且不超过 0.01 度」；总位移由上面的 haversine 断言把关。
    expect(Math.abs(gcj.lat - LANZHOU.lat)).toBeGreaterThan(0.0001)
    expect(Math.abs(gcj.lat - LANZHOU.lat)).toBeLessThan(0.01)
    expect(Math.abs(gcj.lng - LANZHOU.lng)).toBeGreaterThan(0.0001)
    expect(Math.abs(gcj.lng - LANZHOU.lng)).toBeLessThan(0.01)
  })

  it('境外坐标原样返回', () => {
    const out = wgs84ToGcj02(51.5, -0.12)
    expect(out.lat).toBe(51.5)
    expect(out.lng).toBe(-0.12)
  })

  it('非法坐标原样返回，不制造 NaN', () => {
    const out = wgs84ToGcj02(0, 0)
    expect(out).toEqual({ lat: 0, lng: 0 })
  })
})

describe('gcj02ToWgs84', () => {
  it('与正向转换可往返（误差 < 2 米）', () => {
    const gcj = wgs84ToGcj02(LANZHOU.lat, LANZHOU.lng)
    const back = gcj02ToWgs84(gcj.lat, gcj.lng)
    const err = haversineMeters(LANZHOU.lat, LANZHOU.lng, back.lat, back.lng)
    expect(err).toBeLessThan(2)
  })
})

describe('haversineMeters', () => {
  it('同点为 0', () => {
    expect(haversineMeters(36.05, 103.77, 36.05, 103.77)).toBe(0)
  })

  it('纬度差 1 度约 111 公里', () => {
    expect(haversineMeters(36, 103.77, 37, 103.77)).toBeCloseTo(111194, -3)
  })
})

describe('bd09ToGcj02', () => {
  it('百度坐标偏移后仍在合理量级（数百米内）', () => {
    const gcj = bd09ToGcj02(36.05, 103.77)
    const drift = haversineMeters(36.05, 103.77, gcj.lat, gcj.lng)
    expect(drift).toBeGreaterThan(10)
    expect(drift).toBeLessThan(2000)
  })
})
