/**
 * 启动装配链冒烟测试。
 *
 * 为什么需要它：现有 460 例几乎都是「纯逻辑/纯 API 层」用例，
 * 没有任何一条真正执行 main.js 的插件安装顺序。Pinia 晚于 installI18n
 * 安装时，installI18n 内部调用 useI18nStore() 会直接抛
 * "getActivePinia() was called but there was no active Pinia"，
 * 整页白屏——而这类装配期错误不会被那些单函数用例捕获。
 *
 * 本用例在 jsdom 里重建 #app，随后动态 import main.js（等价于真实启动），
 * 任何装配顺序错误都会让 import 直接失败。
 *
 * 说明：App.vue 与 router 在这里被最小化替身替换。原因是 Vitest 配置把
 * `van-*` 当成原生自定义元素（compilerOptions.isCustomElement），而真实页面
 * 大量使用 `v-model:show` 于 `van-popup`，该语法在原生元素上非法、编译期即报错。
 * 启动顺序问题发生在插件安装阶段（早于页面编译），因此替换页面不影响本用例
 * 的覆盖目标，也避免把「组件库未注册」的既有问题混进来。
 */

import { describe, it, expect, vi } from 'vitest'
import { nextTick } from 'vue'

vi.mock('@/App.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      name: 'SmokeApp',
      render: () => h('main', { id: 'main-content' }, 'smoke'),
    },
  }
})

vi.mock('@/router', () => ({
  // 最小替身：main.js 只调用 app.use(router)，真实页面/路由解析不在本用例范围。
  default: { install() {} },
}))

async function flushStartup() {
  await nextTick()
  await new Promise((resolve) => setTimeout(resolve, 0))
}

describe('应用启动装配链', () => {
  // 10s：这条用例要真的跑一遍 main.js 的插件安装链，机器在同时跑构建/其它测试时
  // 实测 3.9–5.1s，默认 5s 会假红（2026-12-27 全量跑过一次 5021ms 超时，单独跑通过）。
  it('main.js 先安装 Pinia 再安装依赖 Store 的插件，能够完成 mount', async () => {
    document.body.innerHTML = '<div id="app"></div>'

    // 必须重置模块：确保 main.js / i18n.js 都是全新实例，
    // 不会因为前序用例残留的 active pinia 而掩盖顺序问题。
    vi.resetModules()

    await expect(import('@/main.js')).resolves.toBeTruthy()
    await flushStartup()

    const root = document.querySelector('#app')
    expect(root).not.toBeNull()
    // mount 成功必然在 #app 下留下节点；白屏时这里是空的。
    expect(root.childNodes.length).toBeGreaterThan(0)
  }, 15000)
})
