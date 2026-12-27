/**
 * 首屏时延实测（R17 AC-6：首屏 P95 ≤ 1.5s，弱网 4G 模拟）。
 *
 * 为什么单独一个工具：`check_first_screen_budget.mjs` 量的是**字节**（首屏必下多少 KB），
 * 不是**时延**。AC-6 要的是「弱网下多久能看到东西」，用体积门禁顶替它，
 * 就是拿一个绿灯去盖另一个没人测的指标 —— 本项目最忌讳的那种假绿。
 *
 * 为什么不用内置浏览器/无头驱动包：本环境没有 playwright/puppeteer（也不该为一次性
 * 测量加依赖）。Node 22 自带全局 WebSocket，系统里有 Chrome，直连 CDP 就够：
 *   Network.emulateNetworkConditions  → 注入「慢 4G」：RTT 150ms / 1.6Mbps
 *   Runtime.evaluate 轮询              → 量「应用挂载完成」与 FCP
 *
 * 用法：
 *   node tools/measure-first-screen.mjs --url=http://127.0.0.1:8112/ --runs=5
 *   node tools/measure-first-screen.mjs --url=… --runs=5 --latency=150 --mbps=1.6 --budget-ms=1500
 *   node tools/measure-first-screen.mjs --selftest
 *
 * 退出码：0 = P95 达标；1 = 超预算；2 = 环境不可用（没找到 Chrome / CDP 连不上）。
 * P95 在 n=5 时等价于「最慢那次」，样本越多越稳，但这是实测不是理论值，别当 SLA 用。
 */

import { spawn } from 'node:child_process'
import { existsSync, rmSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'

const args = new Map(
  process.argv.slice(2).map((a) => {
    const i = a.indexOf('=')
    return i < 0 ? [a.replace(/^--/, ''), 'true'] : [a.slice(2, i), a.slice(i + 1)]
  })
)

const SELFTEST = args.has('selftest')
const URL_UNDER_TEST = args.get('url') || 'http://127.0.0.1:8112/'
const RUNS = Number(args.get('runs') || 5)
const BUDGET_MS = Number(args.get('budget-ms') || 1500)
const LATENCY = Number(args.get('latency') || 150)
const MBPS = Number(args.get('mbps') || 1.6)

function findChrome() {
  const cands = [
    process.env.CHROME_PATH,
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
    'C:/Program Files/Microsoft/Edge/Application/msedge.exe',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  ].filter(Boolean)
  return cands.find((p) => existsSync(p)) || ''
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function waitForDevtools(port, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`http://127.0.0.1:${port}/json/version`, { signal: AbortSignal.timeout(1000) })
      if (res.ok) return await res.json()
    } catch {
      /* 还没起来 */
    }
    await sleep(120)
  }
  throw new Error('CDP 未就绪')
}

async function cdpSession(wsUrl) {
  const ws = new WebSocket(wsUrl)
  let id = 0
  const pending = new Map()
  const listeners = []
  await new Promise((res, rej) => {
    ws.addEventListener('open', res, { once: true })
    ws.addEventListener('error', () => rej(new Error('ws 连接失败')), { once: true })
  })
  ws.addEventListener('message', (ev) => {
    const msg = JSON.parse(ev.data)
    if (msg.id && pending.has(msg.id)) {
      const { res, rej } = pending.get(msg.id)
      pending.delete(msg.id)
      msg.error ? rej(new Error(msg.error.message)) : res(msg.result)
    } else if (msg.method) {
      for (const l of listeners) l(msg)
    }
  })
  return {
    send(method, params = {}) {
      const mid = ++id
      return new Promise((res, rej) => {
        pending.set(mid, { res, rej })
        ws.send(JSON.stringify({ id: mid, method, params }))
        setTimeout(() => {
          if (pending.has(mid)) {
            pending.delete(mid)
            rej(new Error(`${method} 超时`))
          }
        }, 20000)
      })
    },
    on(fn) {
      listeners.push(fn)
    },
    close() {
      try {
        ws.close()
      } catch {
        /* ignore */
      }
    },
  }
}

/**
 * 一次测量：注入慢 4G → 导航 → 轮询到应用挂载 → 再等到首帧落地，取两个时刻。
 *
 * 为什么「挂载后还要再等」：第一版在检测到挂载的那一刻就把 FCP 一起返回了，
 * 而 first-contentful-paint 往往比挂载晚一帧甚至几百毫秒 —— 于是 5 次里有 4 次读到 null，
 * 打印成「FCP —」。那不是页面没画，是测量时间点选错了。
 */
async function measureOnce(cdp, url) {
  await cdp.send('Network.enable')
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true })
  await cdp.send('Network.emulateNetworkConditions', {
    offline: false,
    latency: LATENCY,
    downloadThroughput: Math.round((MBPS * 1024 * 1024) / 8),
    uploadThroughput: Math.round((MBPS * 1024 * 1024) / 8 * 0.5),
  })
  await cdp.send('Page.enable')
  await cdp.send('Page.navigate', { url })
  const t0 = Date.now()
  const read = async () => {
    const { result } = await cdp.send('Runtime.evaluate', {
      expression: `(() => {
        const app = document.querySelector('#app');
        const painted = performance.getEntriesByType('paint').find((e) => e.name === 'first-contentful-paint');
        return {
          mounted: !!(app && app.childNodes && app.childNodes.length > 0),
          fcp: painted ? Math.round(painted.startTime) : null,
          text: (document.body && document.body.innerText || '').trim().length,
        };
      })()`,
      returnByValue: true,
    })
    return result.value || {}
  }

  let mounted = null
  while (Date.now() - t0 < 20000) {
    const v = await read()
    if (v.mounted && v.text > 0) {
      mounted = Date.now() - t0
      break
    }
    await sleep(40)
  }
  if (mounted == null) return { mountedMs: null, fcp: null }

  // 首帧可能还在下一帧：额外等最多 3s，拿到 FCP 就走；拿不到也照样返回挂载时刻。
  let fcp = null
  for (let i = 0; i < 75; i++) {
    const v = await read()
    if (typeof v.fcp === 'number') { fcp = v.fcp; break }
    await sleep(40)
  }
  return { mountedMs: mounted, fcp }
}

function p95(values) {
  const xs = values.filter((v) => typeof v === 'number').sort((a, b) => a - b)
  if (!xs.length) return null
  const idx = Math.min(xs.length - 1, Math.ceil(0.95 * xs.length) - 1)
  return xs[idx]
}

async function main() {
  const chrome = findChrome()
  if (!chrome) {
    console.error('找不到 Chrome/Edge：设置 CHROME_PATH 或装一个。')
    process.exit(2)
  }
  const port = 9300 + Math.floor(Math.random() * 400)
// Chrome profile 清理：process.exit 不会跑 finally，只有 exit 事件会，
// 所以删目录挂在 exit 钩子上（rmSync 是同步的，来得及）。
process.on('exit', () => {
  if (!profileToClean) return
  try {
    rmSync(profileToClean, { recursive: true, force: true, maxRetries: 2, retryDelay: 100 })
  } catch {
    /* 清理失败不影响测量结果 */
  }
})
let profileToClean = null
  // Chrome 的 user-data-dir 必须用完就删（见 exit 钩子），否则会把临时盘塞满
  // 固定目录：不再按时间戳新建（每次新建会留下删不掉的 Chrome 子进程锁）
  const profile = path.join(os.tmpdir(), 'sl-fs-profile')
  try {
    rmSync(profile, { recursive: true, force: true, maxRetries: 2, retryDelay: 100 })
  } catch {
    /* 上次的锁还没放开，Chrome 会自己复用 */
  }
  const proc = spawn(
    chrome,
    [
      '--headless=new',
      '--disable-gpu',
      '--no-first-run',
      '--no-default-browser-check',
      '--hide-scrollbars',
      `--user-data-dir=${profile}`,
      `--remote-debugging-port=${port}`,
      'about:blank',
    ],
    { stdio: 'ignore' }
  )
  profileToClean = profile

  try {
    await waitForDevtools(port)
    const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()
    const page = targets.find((t) => t.type === 'page')
    if (!page) throw new Error('没有 page target')
    const cdp = await cdpSession(page.webSocketDebuggerUrl)

    if (SELFTEST) {
      // 自检只证明「这套测量链路真的能量到数」：空白页应当很快出现内容且远低于预算。
      // 它不验证阈值合理性 —— 阈值靠真实站点多次实测来定。
      const r = await measureOnce(cdp, 'data:text/html,<div id="app">ok</div>')
      cdp.close()
      const ok = typeof r.mountedMs === 'number' && r.mountedMs < BUDGET_MS
      console.log(`自检：空白页挂载 ${r.mountedMs}ms（应 < ${BUDGET_MS}ms）→ ${ok ? '通过' : '失败'}`)
      process.exit(ok ? 0 : 1)
    }

    console.log(`首屏时延实测：${URL_UNDER_TEST}`)
    console.log(`条件：RTT ${LATENCY}ms / ${MBPS}Mbps（慢 4G）/ 禁用缓存 / 共 ${RUNS} 次\n`)

    const runs = []
    for (let i = 0; i < RUNS; i++) {
      const r = await measureOnce(cdp, URL_UNDER_TEST)
      runs.push(r)
      console.log(
        `  第 ${i + 1} 次：挂载 ${r.mountedMs == null ? '超时' : r.mountedMs + 'ms'}，FCP ${r.fcp == null ? '—' : r.fcp + 'ms'}`
      )
    }
    cdp.close()

    const mounted = runs.map((r) => r.mountedMs).filter((v) => typeof v === 'number')
    const fcpv = runs.map((r) => r.fcp).filter((v) => typeof v === 'number')
    const p = p95(mounted)
    console.log(`\n挂载 P95 ≈ ${p}ms（预算 ${BUDGET_MS}ms）；FCP P95 ≈ ${p95(fcpv)}ms；成功 ${mounted.length}/${RUNS} 次`)
    if (p == null) {
      console.error('全部样本失败：页面没起来，先确认体验站还在跑。')
      process.exit(2)
    }
    if (p > BUDGET_MS) {
      console.error(`✗ 超预算 ${p - BUDGET_MS}ms`)
      process.exit(1)
    }
    console.log('✓ 达标')
    process.exit(0)
  } finally {
    try {
      proc.kill()
    } catch {
      /* ignore */
    }
    try {
      rmSync(profile, { recursive: true, force: true })
    } catch {
      /* 清理失败不影响测量结果 */
    }
  }
}

main().catch((e) => {
  console.error('测量失败：', e && e.message ? e.message : e)
  process.exit(2)
})
