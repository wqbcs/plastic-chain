/**
 * 坐标系工具（GCJ-02 / WGS-84）。
 *
 * 为什么需要它：微信 `wx.getLocation({type:'gcj02'})` 直接给 GCJ-02（高德/腾讯
 * 用的火星坐标）；而浏览器 `navigator.geolocation` 给的是 WGS-84（GPS 原始值）。
 * 两者在国内相差 300–700 米。地图底图用高德瓦片（GCJ-02），如果把 WGS-84 直接
 * 打上去，marker 会稳定偏到隔壁街区——用户按点位走过去会找不到。
 *
 * 算法为业界通行的公开偏移模型（国测局 GCJ-02 的工程近似），只做坐标纠偏，
 * 不含任何业务逻辑，便于单测。
 */

const A = 6378245.0 // 克拉索夫斯基椭球长半轴
const EE = 0.00669342162296594323 // 第一偏心率平方
const PI = Math.PI
const X_PI = (PI * 3000.0) / 180.0

/** 中国大陆粗略外包框；框外不施加偏移（港澳台/境外使用真实 WGS-84）。 */
export function outOfChina(lat, lng) {
  return lng < 72.004 || lng > 137.8347 || lat < 0.8293 || lat > 55.8271
}

/** 经纬度是否是一对可用数值（排除 NaN、越界、0,0 占位）。 */
export function isValidLatLng(lat, lng) {
  if (typeof lat !== 'number' || typeof lng !== 'number') return false
  if (!Number.isFinite(lat) || !Number.isFinite(lng)) return false
  if (lat < -90 || lat > 90 || lng < -180 || lng > 180) return false
  // (0,0) 在几内亚湾，业务上永远是「没有定位」，不是有效坐标。
  return !(lat === 0 && lng === 0)
}

function transformLat(x, y) {
  let ret = -100.0 + 2.0 * x + 3.0 * y + 0.2 * y * y + 0.1 * x * y + 0.2 * Math.sqrt(Math.abs(x))
  ret += ((20.0 * Math.sin(6.0 * x * PI) + 20.0 * Math.sin(2.0 * x * PI)) * 2.0) / 3.0
  ret += ((20.0 * Math.sin(y * PI) + 40.0 * Math.sin((y / 3.0) * PI)) * 2.0) / 3.0
  ret += ((160.0 * Math.sin((y / 12.0) * PI) + 320 * Math.sin((y * PI) / 30.0)) * 2.0) / 3.0
  return ret
}

function transformLng(x, y) {
  let ret = 300.0 + x + 2.0 * y + 0.1 * x * x + 0.1 * x * y + 0.1 * Math.sqrt(Math.abs(x))
  ret += ((20.0 * Math.sin(6.0 * x * PI) + 20.0 * Math.sin(2.0 * x * PI)) * 2.0) / 3.0
  ret += ((20.0 * Math.sin(x * PI) + 40.0 * Math.sin((x / 3.0) * PI)) * 2.0) / 3.0
  ret += ((150.0 * Math.sin((x / 12.0) * PI) + 300.0 * Math.sin((x / 30.0) * PI)) * 2.0) / 3.0
  return ret
}

/** WGS-84 → GCJ-02。境外原样返回。 */
export function wgs84ToGcj02(lat, lng) {
  if (!isValidLatLng(lat, lng)) return { lat, lng }
  if (outOfChina(lat, lng)) return { lat, lng }
  let dLat = transformLat(lng - 105.0, lat - 35.0)
  let dLng = transformLng(lng - 105.0, lat - 35.0)
  const radLat = (lat / 180.0) * PI
  let magic = Math.sin(radLat)
  magic = 1 - EE * magic * magic
  const sqrtMagic = Math.sqrt(magic)
  dLat = (dLat * 180.0) / (((A * (1 - EE)) / (magic * sqrtMagic)) * PI)
  dLng = (dLng * 180.0) / ((A / sqrtMagic) * Math.cos(radLat) * PI)
  return { lat: lat + dLat, lng: lng + dLng }
}

/**
 * GCJ-02 → WGS-84（一步反向近似）。
 *
 * 精确反解需要迭代；这里用「正向偏移量做一次减法」，国内误差约 1–2 米，
 * 远小于 GPS 本身误差，也远小于「几百米错位」的问题。刻意不做迭代：
 * 这段代码只在把高德坐标回写给需要 WGS-84 的下游时用，多一次迭代没有收益。
 */
export function gcj02ToWgs84(lat, lng) {
  if (!isValidLatLng(lat, lng) || outOfChina(lat, lng)) return { lat, lng }
  const gcj = wgs84ToGcj02(lat, lng)
  return { lat: lat - (gcj.lat - lat), lng: lng - (gcj.lng - lng) }
}

/** 两点球面距离（米）。定位缺失时的判空由调用方负责。 */
export function haversineMeters(aLat, aLng, bLat, bLng) {
  const R = 6371000
  const dLat = ((bLat - aLat) * PI) / 180
  const dLng = ((bLng - aLng) * PI) / 180
  const s =
    Math.sin(dLat / 2) * Math.sin(dLat / 2) +
    Math.cos((aLat * PI) / 180) * Math.cos((bLat * PI) / 180) * Math.sin(dLng / 2) * Math.sin(dLng / 2)
  return 2 * R * Math.atan2(Math.sqrt(s), Math.sqrt(1 - s))
}

/** BD-09 → GCJ-02（仅在对接百度坐标时使用，保持与 gcj 家族一致）。 */
export function bd09ToGcj02(lat, lng) {
  const x = lng - 0.0065
  const y = lat - 0.006
  const z = Math.sqrt(x * x + y * y) - 0.00002 * Math.sin(y * X_PI)
  const theta = Math.atan2(y, x) - 0.000003 * Math.cos(x * X_PI)
  return { lat: z * Math.sin(theta), lng: z * Math.cos(theta) }
}
