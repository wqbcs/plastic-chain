/**
 * 底图配置（不含 Leaflet，方便单测）。
 *
 * 为什么要单独一层：瓦片源是**部署侧**决定的东西（开源自建 / 高德商用 Key / 私有代理），
 * 不该写死在组件里。默认值只服务开发与演示，对外发布前换成已授权来源即可，代码不用动。
 *
 * ⚠️ VITE_ 变量在构建时静态内联，能明文出现在产物里 —— 这里只放瓦片地址与署名，
 * 放 Key 的话必须是高德那种「按域名白名单校验」的前端 Key，绝不放服务端密钥。
 */

/** 默认瓦片：高德栅格（GCJ-02，与点位坐标同坐标系）。仅限开发/演示。 */
export const DEFAULT_TILE_URL =
  'https://webrd0{s}.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}'
export const DEFAULT_TILE_ATTRIBUTION = '© 高德地图'
export const DEFAULT_TILE_SUBDOMAINS = ['1', '2', '3', '4']

/** 无定位、无点位时的兜底视野（兰州）。只在真的没有可画点时使用。 */
export const DEFAULT_VIEW = { center: [36.054778, 103.777496], zoom: 12 }

/** 逗号分隔 → 去空数组；空串要落回默认值，否则 Leaflet 拿不到子域会拼出 webrd0{s}。 */
export function parseSubdomains(raw) {
  const list = String(raw || '')
    .split(',')
    .map((s) => s.trim())
    .filter((s) => s !== '')
  return list.length ? list : DEFAULT_TILE_SUBDOMAINS
}

/**
 * 把（构建期注入的）环境变量解析成瓦片配置。空值一律回退默认值：
 * `.env` 里写了 `VITE_MAP_TILE_URL=` 这种空占位时，不该把地图搞成白屏。
 */
export function resolveTileConfig(env = {}) {
  const pick = (key, fallback) => {
    const v = env[key]
    const s = v === undefined || v === null ? '' : String(v).trim()
    return s === '' ? fallback : s
  }
  return {
    url: pick('VITE_MAP_TILE_URL', DEFAULT_TILE_URL),
    attribution: pick('VITE_MAP_ATTRIBUTION', DEFAULT_TILE_ATTRIBUTION),
    subdomains: parseSubdomains(pick('VITE_MAP_TILE_SUBDOMAINS', '')),
  }
}

export const TILE_CONFIG = resolveTileConfig(import.meta.env)
