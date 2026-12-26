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
 *
 * # 为什么还要带 reason
 *
 * 「定位没成功」是一族完全不同的故障，用户能采取的动作也完全不同：
 *   - denied：浏览器/系统里点过「阻止」，再点多少次都不会弹窗，必须去权限里改；
 *   - timeout / unavailable：定位开关没开、室内无信号，等一下或换个地方就好；
 *   - unsupported：这个环境根本没有定位能力（老 WebView），只能手动选点。
 * 只回 null 会让页面只能显示一句含糊的「定位失败」，用户点按钮像是没反应。
 */

import { wgs84ToGcj02, isValidLatLng } from './coord'

/** 兰州理工大学兰工坪校区（东门实测 GCJ-02）。仅用于地图初始视野，不用来算距离。 */
export const DEFAULT_CENTER = { lat: 36.054778, lng: 103.777496 }

/** 定位来源，用于文案与埋点区分。 */
export const LOCATION_SOURCE = {
  WECHAT: 'wechat',
  BROWSER: 'browser',
  /** 用户在图上自己点的位置：不是 GPS，但确实是用户认定的「我在哪」。 */
  MANUAL: 'manual',
}

/** 定位失败原因。文案由页面按此分流，不要把它们合并成一句「失败」。 */
export const LOCATION_REASON = {
  OK: 'ok',
  UNSUPPORTED: 'unsupported',
  DENIED: 'denied',
  UNAVAILABLE: 'unavailable',
  TIMEOUT: 'timeout',
  INVALID: 'invalid',
}

const GEO_TIMEOUT_MS = 8000

/** Permissions API 的三种状态；不支持的浏览器统一报 unknown。 */
export const PERMISSION_STATE = {
  GRANTED: 'granted',
  PROMPT: 'prompt',
  DENIED: 'denied',
  UNKNOWN: 'unknown',
}

/**
 * 查询浏览器对这个源的定位授权状态。
 *
 * 为什么必须查：`getCurrentPosition` 的 code=1 把三件事混成一个错误码——
 *   1. 站点被明确阻止（地址栏里能改）；
 *   2. 浏览器根本没弹过框（内嵌浏览器、无痕模式、企业策略）；
 *   3. 浏览器权限是「允许」，但操作系统定位服务是关的（Windows 常见）。
 * 三者的处置完全不同，只报「已阻止」会让用户在地址栏里找不到任何东西。
 */
export async function permissionState() {
  try {
    if (typeof navigator === 'undefined' || !navigator.permissions || !navigator.permissions.query) {
      return PERMISSION_STATE.UNKNOWN
    }
    const status = await navigator.permissions.query({ name: 'geolocation' })
    return (status && status.state) || PERMISSION_STATE.UNKNOWN
  } catch (e) {
    return PERMISSION_STATE.UNKNOWN
  }
}

/**
 * 取当前坐标（只要坐标，失败即 null）。
 * @returns {Promise<{lat:number,lng:number,source:string}|null>}
 */
export function locate() {
  return locateWithReason().then((r) => r.point)
}

/**
 * 取当前坐标，并把失败原因一并带出。
 * @returns {Promise<{point:{lat:number,lng:number,source:string}|null, reason:string}>}
 */
export function locateWithReason() {
  return locateViaWechat().then((r) => (r.point ? r : locateViaBrowser()))
}

/** 微信 fail 的 errMsg 五花八门，归一到四个可行动的原因。 */
function reasonFromWxError(err) {
  const msg = String((err && (err.errMsg || err.message)) || '').toLowerCase()
  if (msg.includes('auth deny') || msg.includes('auth denied') || msg.includes('permission')) {
    return LOCATION_REASON.DENIED
  }
  if (msg.includes('timeout') || msg.includes('time out')) return LOCATION_REASON.TIMEOUT
  return LOCATION_REASON.UNAVAILABLE
}

/** W3C GeolocationPositionError：1 拒绝、2 不可用、3 超时。 */
function reasonFromGeoError(err) {
  const code = Number(err && err.code)
  if (code === 1) return LOCATION_REASON.DENIED
  if (code === 3) return LOCATION_REASON.TIMEOUT
  return LOCATION_REASON.UNAVAILABLE
}

function locateViaWechat() {
  if (typeof wx === 'undefined' || typeof wx.getLocation !== 'function') {
    return Promise.resolve({ point: null, reason: LOCATION_REASON.UNSUPPORTED })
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
          resolve(
            isValidLatLng(lat, lng)
              ? { point: { lat, lng, source: LOCATION_SOURCE.WECHAT }, reason: LOCATION_REASON.OK }
              : { point: null, reason: LOCATION_REASON.INVALID }
          )
        },
        fail: (err) => resolve({ point: null, reason: reasonFromWxError(err) }),
      })
    } catch (e) {
      resolve({ point: null, reason: LOCATION_REASON.UNAVAILABLE })
    }
  })
}

function locateViaBrowser() {
  if (typeof navigator === 'undefined' || !navigator.geolocation) {
    return Promise.resolve({ point: null, reason: LOCATION_REASON.UNSUPPORTED })
  }
  return new Promise((resolve) => {
    let settled = false
    const done = (v) => {
      if (settled) return
      settled = true
      resolve(v)
    }
    // 自己兜一层超时：部分浏览器在用户既不点允许也不点拒绝时永不回调。
    const timer = setTimeout(() => done({ point: null, reason: LOCATION_REASON.TIMEOUT }), GEO_TIMEOUT_MS + 2000)
    try {
      navigator.geolocation.getCurrentPosition(
        (pos) => {
          clearTimeout(timer)
          const lat = Number(pos && pos.coords && pos.coords.latitude)
          const lng = Number(pos && pos.coords && pos.coords.longitude)
          if (!isValidLatLng(lat, lng)) return done({ point: null, reason: LOCATION_REASON.INVALID })
          const gcj = wgs84ToGcj02(lat, lng)
          done({ point: { lat: gcj.lat, lng: gcj.lng, source: LOCATION_SOURCE.BROWSER }, reason: LOCATION_REASON.OK })
        },
        (err) => {
          clearTimeout(timer)
          done({ point: null, reason: reasonFromGeoError(err) })
        },
        { enableHighAccuracy: false, timeout: GEO_TIMEOUT_MS, maximumAge: 60000 }
      )
    } catch (e) {
      clearTimeout(timer)
      done({ point: null, reason: LOCATION_REASON.UNAVAILABLE })
    }
  })
}
