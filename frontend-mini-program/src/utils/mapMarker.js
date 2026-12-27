/**
 * 回收点地图的纯函数层（无 DOM、无 Leaflet），便于直接单测。
 *
 * 设计要点：一个点位「能不能交投」是这个页面唯一真正影响用户决策的信息，
 * 而它必须同时用颜色和形状表达（WCAG 1.4.1：不能只靠颜色传达信息）。
 * 所以这里的 modifier 是「状态」而不是「颜色」——具体颜色由样式决定。
 */

/** 可交出状态：open 可交投 / full 已积压 / closed 暂停收。 */
export const AVAILABILITY = {
  OPEN: 'open',
  FULL: 'full',
  CLOSED: 'closed',
}

/**
 * 由既有字段派生可用性，不新增库表字段：
 *   - status 不是 ACTIVE → 停止收（管理员手动关闭/维护）
 *   - 现存库存 ≥ 日处理能力 → 今天就清不完，按「已积压」提示
 *   - 其余 → 可交投
 * 库存与日处理能力都来自 recovery_points 已有列，避免为了一个角标做迁移。
 */
export function availabilityOf(point) {
  if (!point) return AVAILABILITY.CLOSED
  const status = String(point.status || '').toUpperCase()
  if (status && status !== 'ACTIVE') return AVAILABILITY.CLOSED
  const stock = Number(point.current_stock_kg)
  const capacity = Number(point.capacity_per_day_kg)
  if (Number.isFinite(stock) && Number.isFinite(capacity) && capacity > 0 && stock >= capacity) {
    return AVAILABILITY.FULL
  }
  return AVAILABILITY.OPEN
}

/** marker 的样式修饰类（含形状差异，不只换色）。 */
export function markerModifier(point) {
  return `is-${availabilityOf(point)}`
}

/**
 * 库存摘要（PRD 4.2 线框里的「库存 86/100kg」）。
 *
 * 口径就是后端两列原值：现存 / 日处理能力。不换算百分比、不猜剩余可用量，
 * 因为「还能不能收」由 availabilityOf 判定，这里只负责把事实写清楚。
 * 容量缺失或为 0 时返回空串——「0/0 kg」是没信息量的噪声。
 */
export function stockLabel(point) {
  const stock = Number(point && point.current_stock_kg)
  const capacity = Number(point && point.capacity_per_day_kg)
  if (!Number.isFinite(stock) || !Number.isFinite(capacity) || capacity <= 0) return ''
  return `${Math.max(0, Math.round(stock))}/${Math.round(capacity)} kg`
}

/**
 * 距上次清运多少天算「该清运了」的阈值。
 *
 * 3 天不是拍脑袋：校园/社区点位的日处理能力在 80–120 kg 之间，
 * 连续三天没人清，按常见投递量就该接近满溢了。早于阈值只陈述事实
 * （「1 天前清运」），过了阈值才升级为需要用户注意的告警文案。
 */
export const CLEARANCE_STALE_DAYS = 3

/**
 * 接受材质（R14 FE-9）：把后端 `accepted_materials`（逗号分隔大写编码）
 * 解析成可展示的数组。
 *
 * 空串/缺省一律返回 [] —— 「未登记」不是「什么都收」，前端不替点位承诺。
 * 兼容中文逗号与空格分隔，管理员手填格式不稳时也不会整行消失。
 */
export function materialsOf(point) {
  const raw = point && point.accepted_materials
  if (typeof raw !== 'string' || !raw.trim()) return []
  const seen = new Set()
  const list = []
  raw
    .split(/[,，;；\s]+/)
    .forEach((token) => {
      const code = token.trim().toUpperCase()
      if (!code || seen.has(code)) return
      seen.add(code)
      list.push(code)
    })
  return list
}

/**
 * 材质文案：`PET · HDPE · PP`，超过 3 种折叠成 `PET · HDPE · 等 4 种`。
 *
 * 为什么折叠：卡片一行只放得下三四个短码，溢出会把地址挤断行，
 * 而「还收别的」这件事用一个后缀就能说清，用户点进详情能看全。
 */
export function materialsLabel(point) {
  const list = materialsOf(point)
  if (!list.length) return ''
  if (list.length <= 3) return list.join(' · ')
  return `${list.slice(0, 2).join(' · ')} · 等 ${list.length} 种`
}

/**
 * 这个点位收不收某种料。material 传空表示不筛。
 *
 * 用途是回答用户真正会问的那句话：「我手里这袋是 ABS，该去哪投」。
 * 比较忽略大小写与首尾空白 —— 管理员手填 `abs` 和 `ABS` 是同一个料，
 * 不该因为大小写让一个点位从筛选结果里消失。
 */
export function acceptsMaterial(point, material) {
  const want = String(material == null ? '' : material).trim().toUpperCase()
  if (!want) return true
  return materialsOf(point).some((m) => String(m).trim().toUpperCase() === want)
}

/**
 * 从一批点位里收集出现过的材质，用于筛选条。
 *
 * 刻意不硬编码全集（PET/PP/HDPE/ABS/…）：数据里没有的料不该出现在筛选条上，
 * 否则用户点一个「没人收的料」只会得到空列表，还以为是自己这片区域没覆盖。
 * 排序用字母序固定下来，避免每次刷新顺序跳动。
 */
export function collectMaterials(points) {
  const set = new Set()
  for (const p of Array.isArray(points) ? points : []) {
    for (const m of materialsOf(p)) {
      const code = String(m).trim().toUpperCase()
      if (code) set.add(code)
    }
  }
  return Array.from(set).sort()
}

/**
 * 清运新鲜度：`{ days, stale }`，未登记返回 null。
 *
 * 优先信任后端现算的 cleared_days_ago（Go 侧按同一时区算完整天数）；
 * 只有它会缺省（旧接口/缓存）时，才用 last_cleared_at 在前端兜底，
 * 且按整天向下取整，与后端口径一致。负数（时钟漂移）夹到 0。
 */
export function clearanceOf(point, now = Date.now()) {
  if (!point) return null
  const raw = point.cleared_days_ago
  let days = null
  if (raw !== null && raw !== undefined && Number.isFinite(Number(raw))) {
    days = Math.max(0, Math.floor(Number(raw)))
  } else if (point.last_cleared_at) {
    const ts = Date.parse(point.last_cleared_at)
    if (Number.isFinite(ts)) days = Math.max(0, Math.floor((now - ts) / 86400000))
  }
  if (days === null) return null
  return { days, stale: days >= CLEARANCE_STALE_DAYS }
}

/**
 * 距离文案。距离未知时给「—」而不是 0 m：
 * 没有定位就没有距离，写 0 m 等于告诉用户「就在你脚下」。
 */
export function formatDistance(meters) {
  const m = Number(meters)
  if (meters === null || meters === undefined || !Number.isFinite(m) || m < 0) return '—'
  if (m < 1000) return `${Math.round(m)} m`
  return `${(m / 1000).toFixed(1)} km`
}

/**
 * 列表排序：可交投优先，其次按距离（无距离时保持后端顺序）。
 *
 * 为什么可交投优先而不是纯距离优先：一个关着的点位排第一，用户走过去只会
 * 白跑——「最近」不是目的，「最近且能用」才是。
 */
export function sortPoints(points) {
  const list = Array.isArray(points) ? points.slice() : []
  const rank = { [AVAILABILITY.OPEN]: 0, [AVAILABILITY.FULL]: 1, [AVAILABILITY.CLOSED]: 2 }
  return list.sort((a, b) => {
    const ra = rank[availabilityOf(a)] ?? 3
    const rb = rank[availabilityOf(b)] ?? 3
    if (ra !== rb) return ra - rb
    const da = Number(a && a.distance_m)
    const db = Number(b && b.distance_m)
    const ha = Number.isFinite(da) && a.distance_m !== null
    const hb = Number.isFinite(db) && b.distance_m !== null
    if (ha && hb && da !== db) return da - db
    if (ha !== hb) return ha ? -1 : 1
    return 0
  })
}

/** 点位集合的视野矩形 [[south, west], [north, east]]；无可画点时返回 null。 */
export function boundsOf(points, origin) {
  const coords = []
  ;(Array.isArray(points) ? points : []).forEach((p) => {
    const lat = Number(p && p.lat)
    const lng = Number(p && p.lng)
    if (Number.isFinite(lat) && Number.isFinite(lng) && (lat !== 0 || lng !== 0)) coords.push([lat, lng])
  })
  if (origin && Number.isFinite(Number(origin.lat)) && Number.isFinite(Number(origin.lng))) {
    const oLat = Number(origin.lat)
    const oLng = Number(origin.lng)
    // (0,0) 是「没有定位」的占位，不能变成地图上几内亚湾的一个视野点。
    if (oLat !== 0 || oLng !== 0) coords.push([oLat, oLng])
  }
  if (!coords.length) return null
  let south = coords[0][0]
  let north = coords[0][0]
  let west = coords[0][1]
  let east = coords[0][1]
  coords.forEach(([lat, lng]) => {
    south = Math.min(south, lat)
    north = Math.max(north, lat)
    west = Math.min(west, lng)
    east = Math.max(east, lng)
  })
  // 单点时给一个最小跨度，否则 fitBounds 会缩到街区级把底图糊掉。
  const MIN_SPAN = 0.005
  if (north - south < MIN_SPAN) {
    const mid = (north + south) / 2
    south = mid - MIN_SPAN / 2
    north = mid + MIN_SPAN / 2
  }
  if (east - west < MIN_SPAN) {
    const mid = (east + west) / 2
    west = mid - MIN_SPAN / 2
    east = mid + MIN_SPAN / 2
  }
  return [
    [south, west],
    [north, east],
  ]
}

/**
 * 外部导航兜底：微信内用 wx.openLocation（见 api/map.ts），
 * 浏览器里没有原生地图时用高德 URI Scheme 打开网页版点位。
 */
export function amapMarkerUrl(point) {
  const lat = Number(point && point.lat)
  const lng = Number(point && point.lng)
  if (!Number.isFinite(lat) || !Number.isFinite(lng)) return ''
  // (0,0) 是「没有坐标」的占位，不是几内亚湾的一个回收点。
  if (lat === 0 && lng === 0) return ''
  const name = encodeURIComponent((point && point.name) || '回收点')
  const addr = encodeURIComponent((point && point.address) || '')
  return `https://uri.amap.com/marker?position=${lng},${lat}&name=${name}&src=plastic-chain&coordinate=gaode&callnative=1&address=${addr}`
}
