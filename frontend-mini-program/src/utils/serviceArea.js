/**
 * 服务圈与步行可达性：把「高德千舆实测的 15 分钟步行等时圈」变成能画、能算的东西。
 *
 * # 数据从哪来（不许编）
 *
 * 2026-12-26 用千舆对三个示例点位跑了 15 分钟步行等时圈（按真实路网批量测距），
 * 返回的是**覆盖面积**：兰工坪东门 1.14 km²、彭家坪东门 1.83 km²、兰州西站 0.91 km²，
 * 三圈两两交集为 0，合计 3.89 km²。等时圈边界顶点属付费字段（890 个顶点走文件交付），
 * 所以：
 *   - 落库的是**等面积圆半径** r=√(A/π)（602 / 763 / 538 米，见后端 isoAreaRadius）；
 *   - 图上画的是等面积圆，并在图例里明写「等面积近似」——它不是真实边界，
 *     真实等时圈在站场、快速路处会被切掉一角。
 *
 * # 步行时长只能给估算
 *
 * 千舆顺带实测了兰工坪东门 ↔ 彭家坪东门：步行 4.36 km / 约 58 分钟，而两点直线
 * 3.2 km —— 路网绕行系数 1.36。所以「步行约 N 分钟 = 直线距离 × 1.36 ÷ 80 米/分」
 * 是有实测依据的估算，不是拍脑袋的常数。界面上一律写「约」，不做「分钟级精确」的承诺。
 */

/** 服务圈口径（改口径必须同时改这里与后端注释，避免两处漂移）。 */
export const SERVICE_AREA = {
  provider: '高德千舆',
  measuredAt: '2026-12-26',
  windowMinutes: 15,
  /** 千舆实测的三圈面积（km²），仅用于文案与自检，不参与画图。 */
  measuredKm2: { total: 3.89, lgp: 1.14, pjp: 1.83, westStation: 0.91 },
}

/** 步行估算参数（来源见文件头注释）。 */
export const WALK = {
  metersPerMinute: 80, // 4.8 km/h，成人平地常速
  detourFactor: 1.3625, // 千舆实测：步行 4.36 km / 直线 3.2 km
}

/** 走廊盲区结论（千舆实测，用于「覆盖洞察」文案）。 */
export const COVERAGE = {
  corridorKm2: 11.48,
  coveredKm2: 2.55,
  coveredPct: 22.2,
  blindPct: 77.8,
  overlaps: 0,
  suggestLngRange: [103.758, 103.763],
}

/** 屏幕上有多少个圈可画：没测算过（radius 为空）的点位一律不画。 */
export function serviceRingsOf(points) {
  const list = Array.isArray(points) ? points : []
  const rings = []
  list.forEach((p) => {
    const radius = Number(p && p.service_radius_m)
    if (!Number.isFinite(radius) || radius <= 0) return
    const lat = Number(p && p.lat)
    const lng = Number(p && p.lng)
    if (!Number.isFinite(lat) || !Number.isFinite(lng) || (lat === 0 && lng === 0)) return
    rings.push({ id: p.id, lat, lng, radius })
  })
  return rings
}

/** 直线距离（米）→ 步行分钟数估算；拿不到距离就返回 null，绝不回一个 0。 */
export function walkMinutes(distanceM) {
  const d = Number(distanceM)
  if (!Number.isFinite(d) || d <= 0) return null
  const minutes = (d * WALK.detourFactor) / WALK.metersPerMinute
  return Math.max(1, Math.round(minutes))
}

/** 该点是否在 15 分钟步行覆盖内（用同一套估算口径，供 UI 打标）。 */
export function withinWalkWindow(distanceM, minutes = SERVICE_AREA.windowMinutes) {
  const d = Number(distanceM)
  if (!Number.isFinite(d) || d <= 0) return false
  // 这里用未取整的分钟数比较：先 round 再比会把 15.3 分钟判成「15 分钟内」，
  // 边界上正好差一点点就变成「超出范围却说可达」。
  return (d * WALK.detourFactor) / WALK.metersPerMinute <= minutes
}

/**
 * 服务圈的经纬度包围盒 [[south,west],[north,east]]，用于把视野撑到圈外。
 *
 * 为什么不用 L.circle(...).getBounds()：那个方法依赖图层已经挂到地图上
 * （内部读 this._map / this._point），拿一个游离的圆去问边界会直接抛
 * `Cannot read properties of undefined (reading '_leaflet_pos')`，把整页打进
 * 错误态——这个坑真踩过（见 ADR-030 §5.3）。纯球面换算没有副作用，也方便单测。
 */
export function ringBounds(ring) {
  const radius = Number(ring && ring.radius)
  const lat = Number(ring && ring.lat)
  const lng = Number(ring && ring.lng)
  if (!Number.isFinite(radius) || radius <= 0) return null
  if (!Number.isFinite(lat) || !Number.isFinite(lng)) return null
  const dLat = radius / 111320
  const cos = Math.cos((lat * Math.PI) / 180)
  // 高纬度经度圈会变窄，除以 cos 才是正确的米→度换算；cos 接近 0 时钳住，别除出 Infinity。
  const dLng = radius / (111320 * Math.max(Math.abs(cos), 1e-6))
  return [
    [lat - dLat, lng - dLng],
    [lat + dLat, lng + dLng],
  ]
}
