/**
 * 星球解锁：API 纯函数 + store 归一化。
 *
 * 这几条不是补覆盖率，是因为线上真的白屏过一次：
 * /planets 后端回了个空信封，页面把 state.planets（undefined）塞进 ref，
 * computed 里立刻 getNextPlanet(undefined).find 抛错，整页只剩一句
 * 「页面出现错误」。所以两个防线都要有测试：
 *   1) getNextPlanet / calculatePlanetProgress 对空输入不抛；
 *   2) store.setPlanetState 把缺字段归一成可渲染的值。
 */

import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { getNextPlanet, calculatePlanetProgress, planetGapKg } from '../api/planet'
import { useGamificationStore } from '../store/gamification'

describe('getNextPlanet', () => {
  it('全部解锁时返回 null（不抛、不返回 undefined）', () => {
    const all = [{ is_unlocked: true, code: 'A' }, { is_unlocked: true, code: 'B' }]
    expect(getNextPlanet(all)).toBeNull()
  })

  it('返回第一个未解锁的星球', () => {
    const list = [{ is_unlocked: true, code: 'A' }, { is_unlocked: false, code: 'B' }, { is_unlocked: false, code: 'C' }]
    expect(getNextPlanet(list).code).toBe('B')
  })

  it('空数组返回 null —— 后端没数据时不能把 undefined 交给渲染', () => {
    expect(getNextPlanet([])).toBeNull()
  })

  it('非数组（null / undefined / 对象）也不抛，直接返回 null', () => {
    // 这次白屏的直接触发点就是这里收到 undefined。
    expect(getNextPlanet(undefined)).toBeNull()
    expect(getNextPlanet(null)).toBeNull()
    expect(getNextPlanet({ planets: [] })).toBeNull()
  })
})

describe('calculatePlanetProgress', () => {
  it('门槛为 0 或负数时视为已完成，不除零', () => {
    expect(calculatePlanetProgress(0, 0)).toBe(100)
    expect(calculatePlanetProgress(3, -1)).toBe(100)
  })

  it('已超过门槛按 100 封顶', () => {
    expect(calculatePlanetProgress(30, 20)).toBe(100)
  })

  it('常规进度四舍五入', () => {
    expect(calculatePlanetProgress(5, 20)).toBe(25)
    expect(calculatePlanetProgress(6.4, 20)).toBe(32)
  })
})

describe('planetGapKg - 还差多少 kg 解锁', () => {
  it('正常差值保留一位小数（0.4 kg 也是要投一次的，不能取整成 0）', () => {
    expect(planetGapKg(6.4, 10)).toBe(3.6)
    expect(planetGapKg(9.6, 10)).toBe(0.4)
    expect(planetGapKg(0, 10)).toBe(10)
  })

  it('已达标/超额/负数一律归零，不出现「还差 -2 kg」', () => {
    expect(planetGapKg(10, 10)).toBe(0)
    expect(planetGapKg(12, 10)).toBe(0)
    expect(planetGapKg(5, 0)).toBe(0)
    expect(planetGapKg(5, -3)).toBe(0)
  })

  it('脏输入（undefined / NaN / 字符串数字）不产出 NaN', () => {
    expect(planetGapKg(undefined, undefined)).toBe(0)
    expect(planetGapKg(NaN, 10)).toBe(10)
    expect(planetGapKg('4.2', '10')).toBe(5.8)
  })
})

describe('gamification store - setPlanetState 归一化', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('planets 缺失时变成空数组，而不是 undefined', () => {
    const store = useGamificationStore()
    const out = store.setPlanetState({ next_planet_kg: '20', current_planet: 'SPROUT' })
    expect(Array.isArray(out.planets)).toBe(true)
    expect(out.planets.length).toBe(0)
    expect(out.next_planet_kg).toBe(20)
    expect(out.current_planet).toBe('SPROUT')
  })

  it('null / 非对象输入也安全', () => {
    const store = useGamificationStore()
    expect(store.setPlanetState(null).planets).toEqual([])
    expect(store.setPlanetState(undefined).total_unlocked).toBe(0)
  })

  it('正常输入原样保留，数字字段被规整成 number', () => {
    const store = useGamificationStore()
    const planets = [{ code: 'EARTH', is_unlocked: true }]
    const out = store.setPlanetState({ user_id: 7, planets, current_planet: 'EARTH', next_planet_kg: 5, total_unlocked: 1 })
    expect(out.planets).toEqual(planets)
    expect(out.user_id).toBe(7)
    expect(store.planetState.current_planet).toBe('EARTH')
  })

  it('current_carbon_kg 缺失时是 null，不是 0 —— 0 会被当成「真的减碳 0」', () => {
    const store = useGamificationStore()
    expect(store.setPlanetState({ planets: [] }).current_carbon_kg).toBeNull()
    expect(store.setPlanetState({ planets: [], current_carbon_kg: 0 }).current_carbon_kg).toBe(0)
  })
})
