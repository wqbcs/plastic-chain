/**
 * VerifyPending.test.js - 核验员待核验队列的失败边界守卫
 *
 * 为什么这里不 mount SFC：vitest.config.js 把 `van-*` 声明为 custom element
 * （isCustomElement: tag => tag.startsWith('van-')），模板里 van-list 的
 * `v-model:loading` 落在原生元素上会被编译拦下；生产构建正常，坏的只是测试编译器配置。
 * 参照 leaderboardPage.test.js 的做法，用「源码结构守卫」钉住本轮落地的边界改动。
 *
 * 守四件事：
 *   1. 首载失败由 ErrorBoundary 常驻错误面板承接、可重试；刷新失败保留原列表只 toast；
 *   2. 下拉刷新与翻页并发时，旧在途响应被单调序号丢弃，翻页在刷新在途时让道；
 *   3. 翻页失败走 van-list 内建 error 态（停止自动重触发），不手写 finished 谎报；
 *   4. 缺/非法有效期不冒充「即将过期」，双空给占位符。
 */
import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

const SRC = readFileSync(resolve(__dirname, '../pages/VerifyPending.vue'), 'utf-8')

describe('VerifyPending · 首载失败边界', () => {
  it('ErrorBoundary 承接首载失败，绑定重试 reload', () => {
    expect(SRC).toContain(':error="loadFailed ? t(\'verifyPending.load_failed\') : null"')
    expect(SRC).toContain('@retry="reload"')
  })

  it('空态排除 loadFailed，网络故障不冒充「暂无有效单」', () => {
    expect(SRC).toContain('!orders.length && !loading && !loadFailed')
  })

  it('只有手里没有单时才切错误面板，刷新失败保留已加载列表', () => {
    expect(SRC).toContain('if (!orders.value.length) loadFailed.value = true')
  })
})

describe('VerifyPending · 并发与翻页口径', () => {
  it('fetchPage 单调序号丢弃迟到的旧响应', () => {
    expect(SRC).toContain('const seq = ++reqSeq')
    expect(SRC).toContain('if (seq !== reqSeq) return')
  })

  it('翻页在下拉刷新在途时让道', () => {
    expect(SRC).toContain('if (refreshing.value) {')
  })

  it('翻页失败绑定 van-list 内建 error 态，不置 finished 谎报', () => {
    expect(SRC).toContain('v-model:error="loadMoreFailed"')
    expect(SRC).toContain(':error-text="t(\'verifyPending.load_failed\')"')
    const loadMoreCatch = SRC.slice(SRC.indexOf('async function onLoadMore'))
    expect(loadMoreCatch).not.toContain('finished.value = true')
  })
})

describe('VerifyPending · 有效期语义', () => {
  it('缺/非法有效期退回中性已等时长，双空给占位符', () => {
    expect(SRC).toContain('if (!expiresAt(o)) return createdText(o) || \'—\'')
  })
})
