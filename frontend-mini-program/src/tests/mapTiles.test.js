/**
 * 底图配置解析（config/mapTiles.js）。
 *
 * 守的是「换底图不改代码」这条：商用换 Key / 换自建瓦片时只改 .env，
 * 解析必须对空值、缺子域、带空格这些脏输入都落回默认值，否则地图直接白屏。
 */
import { describe, it, expect } from 'vitest'
import {
  DEFAULT_TILE_ATTRIBUTION,
  DEFAULT_TILE_SUBDOMAINS,
  DEFAULT_TILE_URL,
  parseSubdomains,
  resolveTileConfig,
} from '@/config/mapTiles'

describe('mapTiles - 底图配置', () => {
  it('没配任何环境变量时用高德栅格默认值（GCJ-02）', () => {
    const cfg = resolveTileConfig({})
    expect(cfg.url).toBe(DEFAULT_TILE_URL)
    expect(cfg.attribution).toBe(DEFAULT_TILE_ATTRIBUTION)
    expect(cfg.subdomains).toEqual(DEFAULT_TILE_SUBDOMAINS)
  })

  it('换商用来源只改环境变量：URL / 署名 / 子域都跟着走', () => {
    const cfg = resolveTileConfig({
      VITE_MAP_TILE_URL: 'https://tiles.example.com/{z}/{x}/{y}.png',
      VITE_MAP_ATTRIBUTION: '© Example Maps',
      VITE_MAP_TILE_SUBDOMAINS: 'a, b',
    })
    expect(cfg.url).toBe('https://tiles.example.com/{z}/{x}/{y}.png')
    expect(cfg.attribution).toBe('© Example Maps')
    expect(cfg.subdomains).toEqual(['a', 'b'])
  })

  it('空占位不能把地图搞白：空串 / 纯空格都回退默认', () => {
    const cfg = resolveTileConfig({
      VITE_MAP_TILE_URL: '   ',
      VITE_MAP_ATTRIBUTION: '',
      VITE_MAP_TILE_SUBDOMAINS: ' , ',
    })
    expect(cfg.url).toBe(DEFAULT_TILE_URL)
    expect(cfg.attribution).toBe(DEFAULT_TILE_ATTRIBUTION)
    expect(cfg.subdomains).toEqual(DEFAULT_TILE_SUBDOMAINS)
  })

  it('子域解析：去空项、去空格，全空则为空数组（交给上层回退）', () => {
    expect(parseSubdomains('1,,2, 3 ')).toEqual(['1', '2', '3'])
    expect(parseSubdomains('')).toEqual(DEFAULT_TILE_SUBDOMAINS)
    expect(parseSubdomains(null)).toEqual(DEFAULT_TILE_SUBDOMAINS)
  })
})
