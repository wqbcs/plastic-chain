/**
 * 定位链路（CO-1 附近回收点的入口）。
 *
 * 三级降级，顺序不可颠倒：
 *   1. 微信内：`wx.getLocation({type:'gcj02'})` —— 唯一能拿到系统级定位、且已经
 *      是 GCJ-02 的通道，与高德瓦片天然对齐。
 *   2. 普通浏览器 / 微信 H5（未注入 JSSDK 时 `wx.getLocation` 不存在）：
 *      `navigator.geolocation`，拿到的是 WGS-84，必须转 GCJ-02。
 *   3. 都不可用或被用户拒绝：返回 null。**不回退到 (0,0)**——那会把「不知道」
 *      伪装成「在几内亚湾」，后端算出来的距离会变成 1 万多公里，比不显示更糟。
 *      调用方应改为「不带坐标」请求列表，并按名称/状态展示。
 */

import { wgs84ToGcj02, isValidLatLng } from './coord'

/** 兰州理工大学兰工坪校区（东门实测 GCJ-02）。仅用于地图初始视野，不用来算距离。 */
export const DEFAULT_CENTER = { lat: 36.054778, lng: 103.777496 }

/** 定位来源，用于文案与埋点区分。 */
export const LOCATION_SOURCE = {
  WECHAT: 'wechat',
  BROWSER: 'browser',
}

const GEO_TIMEOUT_MS = 8000

/**
 * 取当前坐标。
 * @returns {Promise<{lat:number,lng:number,source:string}|null>}
 */
export function locate() {
  return locateViaWechat().then((p) => p || locateViaBrowser())
}

function locateViaWechat() {
  if (typeof wx === 'undefined' || typeof wx.getLocation !== 'function') {
    return Promise.resolve(null)
  }
  return new Promise((resolve) => {
    try {
      wx.getLocation({
        type: 'gcj02',
        // 微信要求的精度开关：不开高精度时部分机型给的是基站粗定位。
        isHighAccuracy: true,
        highAccuracyExpireTime: GEO_TIMEOUT_MS,
        success: (res) => {
          const lat = Number(res && res.latitude)
          const lng = Number(res && res.longitude)
          resolve(isValidLatLng(lat, lng) ? { lat, lng, source: LOCATION_SOURCE.WECHAT } : null)
        },
        fail: () => resolve(null),
      })
    } catch (e) {
      resolve(null)
    }
  })
}

function locateViaBrowser() {
  if (typeof navigator === 'undefined' || !navigator.geolocation) {
    return Promise.resolve(null)
  }
  return new Promise((resolve) => {
    let settled = false
    const done = (v) => {
      if (settled) return
      settled = true
      resolve(v)
    }
    // 自己兜一层超时：部分浏览器在用户既不点允许也不点拒绝时永不回调。
    const timer = setTimeout(() => done(null), GEO_TIMEOUT_MS + 2000)
    try {
      navigator.geolocation.getCurrentPosition(
        (pos) => {
          clearTimeout(timer)
          const lat = Number(pos && pos.coords && pos.coords.latitude)
          const lng = Number(pos && pos.coords && pos.coords.longitude)
          if (!isValidLatLng(lat, lng)) return done(null)
          const gcj = wgs84ToGcj02(lat, lng)
          done({ lat: gcj.lat, lng: gcj.lng, source: LOCATION_SOURCE.BROWSER })
        },
        () => {
          clearTimeout(timer)
          done(null)
        },
        { enableHighAccuracy: false, timeout: GEO_TIMEOUT_MS, maximumAge: 60000 }
      )
    } catch (e) {
      clearTimeout(timer)
      done(null)
    }
  })
}
