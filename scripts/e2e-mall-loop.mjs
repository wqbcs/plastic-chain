// C 端商城兑换闭环 e2e：点「立即兑换」→ 选自提点 → 确认 → 成功弹层 →
// 「查看详情」跳兑换单页 → 点「取消兑换」把积分退回来。
//
// 为什么要有这个脚本：兑换是塑链唯一「花掉积分」的出口，也是整套激励的终点。
// 这条链路的每一步（弹层、自提点必填、积分扣减、订单落库、退积分）都散在
// 页面与后端里，单测只能覆盖纯函数，谁也不知道用户真的点下去会发生什么。
// 脚本自带回滚（结尾主动取消兑换），所以可以反复跑，不会把 dev 库的积分和
// 库存越跑越乱。
//
// 前置：C 端 dev server（默认 http://localhost:3000）+ 后端 8080 都在跑，
// 且 guest 账号 sulian_guest_code 已存在（仓库里 guest 登录靠这个 localStorage）。
// 用法：node scripts/e2e-mall-loop.mjs [--keep]   --keep 保留订单不做回滚
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'

const CHROME = process.env.SL_CHROME || 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const PORT = Number(process.env.SL_CDP_PORT || 9575)
const BASE = process.env.SL_BASE || 'http://localhost:3000'
const GUEST_CODE = process.env.SL_GUEST_CODE || 'fmt-probe-guest-001'
const TARGET_KEYWORD = process.env.SL_TARGET_KEYWORD || '钥匙扣'
const KEEP = process.argv.includes('--keep')
// 每次用独立 profile：上一轮的 chrome 若还没退干净，共享 profile 会被
// 词典文件（*.bdic）锁住，rmSync 直接 EBUSY 把脚本掀翻。
const PROFILE = path.join(os.tmpdir(), `sl-e2e-mall-loop-profile-${Date.now()}`)
const OUT_DIR = path.join(os.tmpdir(), 'sl-e2e-mall-loop')

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const get = (u) =>
  new Promise((res, rej) => {
    const r = http.get(u, { timeout: 2000 }, (x) => {
      let d = ''
      x.on('data', (c) => (d += c))
      x.on('end', () => res({ status: x.statusCode, body: d }))
    })
    r.on('error', rej)
  })

try { fs.rmSync(OUT_DIR, { recursive: true, force: true }) } catch {}
fs.mkdirSync(OUT_DIR, { recursive: true })

const chrome = spawn(
  CHROME,
  ['--headless=new', `--remote-debugging-port=${PORT}`, `--user-data-dir=${PROFILE}`,
   '--window-size=390,844', '--no-first-run', '--disable-gpu', '--no-sandbox', 'about:blank'],
  { stdio: 'ignore' },
)
process.on('exit', () => { try { chrome.kill('SIGKILL') } catch {} })

let ready = false
for (let i = 0; i < 40 && !ready; i++) {
  try { ready = (await get(`http://127.0.0.1:${PORT}/json/version`)).status === 200 } catch {}
  if (!ready) await sleep(500)
}
if (!ready) { console.log(JSON.stringify({ pass: false, why: 'devtools 未就绪' })); process.exit(2) }

const list = JSON.parse((await get(`http://127.0.0.1:${PORT}/json/list`)).body)
const page = list.find((t) => t.type === 'page')
const ws = new WebSocket(page.webSocketDebuggerUrl)
await new Promise((r, j) => { ws.onopen = r; ws.onerror = j })

let id = 0
const pending = new Map()
const consoleErrors = []
ws.onmessage = (ev) => {
  const m = JSON.parse(ev.data)
  if (m.method === 'Runtime.exceptionThrown') {
    consoleErrors.push(String(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text).slice(0, 160))
  }
  if (m.method === 'Runtime.consoleAPICalled' && m.params.type === 'error') {
    consoleErrors.push(m.params.args.map((a) => a.value || a.description || '').join(' ').slice(0, 160))
  }
  if (m.id && pending.has(m.id)) {
    const p = pending.get(m.id)
    pending.delete(m.id)
    m.error ? p.reject(new Error(JSON.stringify(m.error))) : p.resolve(m.result)
  }
}
const send = (method, params = {}) =>
  Promise.race([
    new Promise((res, rej) => { const my = ++id; pending.set(my, { resolve: res, reject: rej }); ws.send(JSON.stringify({ id: my, method, params })) }),
    sleep(20000).then(() => { throw new Error('cdp timeout ' + method) }),
  ])
const evaluate = async (expr) => {
  const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true })
  return r.exceptionDetails ? { __error: r.exceptionDetails.exception?.description?.slice(0, 200) } : r.result.value
}
const pageText = () => evaluate(`document.body.innerText.replace(/\\s+/g,' ').trim()`)
const shot = async (name) => {
  const s = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: true })
  const f = path.join(OUT_DIR, `${name}.png`)
  fs.writeFileSync(f, Buffer.from(s.data, 'base64'))
  return f
}
const calm = (s) => (s || '').replace(/\s+/g, ' ')

await send('Page.enable')
await send('Runtime.enable')
await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true })

// —— 登录：guest code 写进 localStorage 再走登录页主按钮 ——
await send('Page.navigate', { url: BASE + '/' })
await sleep(1500)
await evaluate(`localStorage.setItem('sulian_guest_code', ${JSON.stringify(GUEST_CODE)}); 'ok'`)
await send('Page.navigate', { url: BASE + '/login' })
await sleep(2000)
await evaluate(`(() => { const b = document.querySelector('.login-primary-btn'); if (b) { b.click(); return 'clicked' } return 'no-btn' })()`)
await sleep(2500)

const trace = []
const shots = []
const problems = []
let orderNo = ''
let selfPickupCode = ''
let beforePoints = ''
let refundedPoints = ''

// —— 第 1 步：商城首页，记录兑换前积分 ——
await send('Page.navigate', { url: BASE + '/mall' })
await sleep(3500)
const mallBefore = await pageText()
beforePoints = (mallBefore.match(/(\d+)\s*分(?!钟)/) || [])[1] || ''
shots.push(await shot('01-mall-before'))

// —— 第 2 步：点目标商品的「立即兑换」 ——
const clicked = await evaluate(`(() => {
  const cells = [...document.querySelectorAll('.product-cell')]
  const cell = cells.find(c => c.innerText.includes(${JSON.stringify(TARGET_KEYWORD)}))
  if (!cell) return { ok: false, why: '列表里没有目标商品', names: cells.map(c => c.innerText.split('\\n')[0]) }
  const btn = cell.querySelector('.redeem-btn')
  if (!btn) return { ok: false, why: '卡片上没有兑换按钮' }
  btn.click()
  return { ok: true, cell: cell.innerText.replace(/\\s+/g,' ').trim() }
})()`)
trace.push({ step: 'open-detail', ...clicked })
if (!clicked.ok) problems.push(`点不到目标商品：${clicked.why}`)
await sleep(1200)

// —— 第 3 步：详情抽屉里必须出现「选择自提点」（实物）——
const drawerTxt = await evaluate(`(() => {
  const pops = [...document.querySelectorAll('.van-popup')].filter(x => x.getBoundingClientRect().height > 100)
  return pops.map(x => x.innerText.replace(/\\s+/g,' ').trim()).join(' | ')
})()`)
trace.push({ step: 'drawer', drawerTxt: calm(drawerTxt).slice(0, 200) })
shots.push(await shot('02-detail-drawer'))
if (!/自提点/.test(drawerTxt)) problems.push('详情抽屉里没有自提点一栏，实物兑换会被后端拒绝')

// —— 第 4 步：选自提点 ——
await evaluate(`(() => {
  const c = [...document.querySelectorAll('.van-cell')].find(x => /选择自提点/.test(x.innerText))
  if (c) c.click()
  return 'ok'
})()`)
await sleep(1200)
const picked = await evaluate(`(() => {
  const pops = [...document.querySelectorAll('.van-popup')].filter(x => x.getBoundingClientRect().height > 100)
  for (const p of pops.slice().reverse()) {
    const cells = [...p.querySelectorAll('.van-cell')]
    if (cells.length) { const name = cells[0].innerText.replace(/\\s+/g,' ').trim(); cells[0].click(); return { ok: true, name } }
  }
  return { ok: false, why: '点位弹层里没有可选点位' }
})()`)
trace.push({ step: 'pickup-select', ...picked })
if (!picked.ok) problems.push(`选不到自提点：${picked.why}`)
await sleep(1000)

// —— 第 5 步：确认兑换 ——
const confirmed = await evaluate(`(() => {
  const b = [...document.querySelectorAll('.drawer-cta, .van-button')].find(x => x.innerText.trim() === '确认兑换')
  if (!b) return { ok: false, why: '抽屉里找不到「确认兑换」' }
  b.click()
  return { ok: true }
})()`)
trace.push({ step: 'confirm', ...confirmed })
if (!confirmed.ok) problems.push(`确认兑换按钮不可点：${confirmed.why}`)
await sleep(3000)

// —— 第 6 步：成功弹层必须有订单号 + 自提码 ——
const success = await evaluate(`(() => {
  const pop = [...document.querySelectorAll('.success-popup')].find(x => x.getBoundingClientRect().height > 50)
  if (!pop) return { ok: false, why: '没有成功弹层' }
  const t = pop.innerText.replace(/\\s+/g,' ').trim()
  const orderNo = (t.match(/ORD-[0-9A-Z-]+/) || [])[0] || ''
  const code = (t.match(/自提码\\s*([A-Z0-9]{6,})/) || [])[1] || ''
  return { ok: true, text: t.slice(0, 160), orderNo, code }
})()`)
trace.push({ step: 'success', ...success })
orderNo = success.orderNo || ''
selfPickupCode = success.code || ''
shots.push(await shot('03-success-popup'))
if (!success.ok) problems.push(`兑换后没有成功反馈：${success.why}`)
if (!orderNo) problems.push('成功弹层没显示订单号')
if (!selfPickupCode) problems.push('成功弹层没显示自提码')

// —— 第 7 步：「查看详情」必须真的把人带到兑换单页 ——
await evaluate(`(() => { const b = document.querySelector('.success-popup .van-button'); if (b) b.click(); return 'ok' })()`)
await sleep(2500)
const afterClosePath = await evaluate(`location.pathname`)
trace.push({ step: 'close-success', path: afterClosePath })
const ordersTxt = await pageText()
shots.push(await shot('04-exchange-orders'))
if (afterClosePath !== '/exchange-orders') problems.push(`「查看详情」落在 ${afterClosePath}，应为 /exchange-orders`)
if (orderNo && !ordersTxt.includes(orderNo)) problems.push(`兑换单页没有刚下的订单 ${orderNo}`)
if (selfPickupCode && !ordersTxt.includes(selfPickupCode)) problems.push('兑换单页没有显示自提码')

// —— 第 8 步：回商城确认积分已扣减 ——
await send('Page.navigate', { url: BASE + '/mall' })
await sleep(3000)
const mallAfter = await pageText()
const afterPoints = (mallAfter.match(/(\d+)\s*分(?!钟)/) || [])[1] || ''
trace.push({ step: 'points-after', beforePoints, afterPoints })
shots.push(await shot('05-mall-after'))
if (beforePoints && afterPoints === beforePoints) problems.push(`兑换前后积分都是 ${beforePoints}，余额可能没刷`)

// —— 第 9 步：回滚——取消兑换，积分必须退回来 ——
if (!KEEP) {
  await send('Page.navigate', { url: BASE + '/exchange-orders' })
  await sleep(3000)
  await evaluate(`(() => {
    const btns = [...document.querySelectorAll('.van-button')].filter(b => b.innerText.trim() === '取消兑换' && !b.closest('.van-dialog'))
    if (btns.length) btns[0].click()
    return 'ok'
  })()`)
  await sleep(1200)
  const dialogTxt = await evaluate(`(() => { const d = [...document.querySelectorAll('.van-dialog')].find(x => x.getBoundingClientRect().height > 50); return d ? d.innerText.replace(/\\s+/g,' ').trim() : '' })()`)
  trace.push({ step: 'cancel-dialog', dialogTxt: calm(dialogTxt).slice(0, 160) })
  const dialogOk = await evaluate(`(() => { const b = document.querySelector('.van-dialog__confirm'); if (!b) return { ok: false }; b.click(); return { ok: true } })()`)
  await sleep(3000)
  const refundTxt = await pageText()
  shots.push(await shot('06-after-cancel'))
  const canceled = /已取消/.test(refundTxt)
  trace.push({ step: 'cancel-done', dialogOk, canceled })
  if (!dialogOk.ok) problems.push('取消弹窗里点不到确认按钮')
  if (!canceled) problems.push('取消兑换后订单状态没有变成「已取消」')

  await send('Page.navigate', { url: BASE + '/mall' })
  await sleep(3000)
  const refundMall = await pageText()
  refundedPoints = (refundMall.match(/(\d+)\s*分(?!钟)/) || [])[1] || ''
  trace.push({ step: 'points-refunded', refundedPoints })
  if (beforePoints && refundedPoints !== beforePoints) {
    problems.push(`取消兑换后积分回到 ${refundedPoints}，应为 ${beforePoints}`)
  }
}

if (consoleErrors.length) problems.push(`控制台报错：${consoleErrors[0]}`)

console.log(JSON.stringify({
  pass: problems.length === 0,
  problems,
  orderNo,
  selfPickupCode,
  beforePoints,
  refundedPoints,
  trace,
  shots,
  outDir: OUT_DIR,
}, null, 2))
process.exit(problems.length === 0 ? 0 : 1)
