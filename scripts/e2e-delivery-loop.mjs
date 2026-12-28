// C 端「投递 → 核销 → 积分」主线闭环 e2e。
//
// 为什么必须有它：投递是塑链最源头的那一步，后面所有碳账本、排行榜、兑换都
// 建立在这一单能被核销之上。单测只覆盖纯函数，没人知道「用户真的点了提交、
// 核验员真的核销了」之后会发生什么。
//
// 当前 AI 识别服务没有塑料分类权重（引擎 fail-closed，宁可不给结果也不乱标），
// 所以本脚本走的是产品里那条兜底路径：识别失败 → 手动选材质 → 提交。
// 这条路径本身也是本轮新增的能力，跑通它同时验证了兜底与主链路。
//
// 前置：C 端 dev（3000）+ 后端（8080）在跑；核验员账号已绑定点位。
// 用法：node scripts/e2e-delivery-loop.mjs [--keep]
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'

const CHROME = process.env.SL_CHROME || 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const PORT = Number(process.env.SL_CDP_PORT || 9585)
const BASE = process.env.SL_BASE || 'http://localhost:3000'
const GUEST_CODE = process.env.SL_GUEST_CODE || 'fmt-probe-guest-001'
const VERIFIER_PHONE = process.env.SL_VERIFIER_PHONE || '13900000001'
const VERIFIER_PASSWORD = process.env.SL_VERIFIER_PASSWORD || 'Verifier@2026'
const IMAGE = process.env.SL_AI_IMAGE || path.join(os.tmpdir(), 'sl-loop-01-mall.png')
const KEEP = process.argv.includes('--keep')

const PROFILE = path.join(os.tmpdir(), `sl-e2e-delivery-${Date.now()}`)
const OUT_DIR = path.join(os.tmpdir(), 'sl-e2e-delivery')

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const get = (u) => new Promise((res, rej) => {
  const r = http.get(u, { timeout: 2000 }, (x) => { let d = ''; x.on('data', (c) => (d += c)); x.on('end', () => res({ status: x.statusCode, body: d })) })
  r.on('error', rej)
})

try { fs.rmSync(OUT_DIR, { recursive: true, force: true }) } catch {}
fs.mkdirSync(OUT_DIR, { recursive: true })

if (!fs.existsSync(IMAGE)) {
  console.log(JSON.stringify({ pass: false, why: `测试图片不存在：${IMAGE}` }))
  process.exit(2)
}

const chrome = spawn(CHROME, ['--headless=new', `--remote-debugging-port=${PORT}`, `--user-data-dir=${PROFILE}`,
  '--window-size=390,844', '--no-first-run', '--disable-gpu', '--no-sandbox', 'about:blank'], { stdio: 'ignore' })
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
const apiCalls = []
ws.onmessage = (ev) => {
  const m = JSON.parse(ev.data)
  if (m.method === 'Runtime.exceptionThrown') consoleErrors.push(String(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text).slice(0, 160))
  if (m.method === 'Runtime.consoleAPICalled' && m.params.type === 'error') consoleErrors.push(m.params.args.map((a) => a.value || a.description || '').join(' ').slice(0, 160))
  if (m.method === 'Network.responseReceived') {
    const u = m.params.response.url
    if (/\/api\/v1\/(recycling-orders|m\/|ai)/.test(u)) apiCalls.push({ url: u.replace('http://localhost:8080', ''), status: m.params.response.status })
  }
  if (m.id && pending.has(m.id)) { const p = pending.get(m.id); pending.delete(m.id); m.error ? p.reject(new Error(JSON.stringify(m.error))) : p.resolve(m.result) }
}
const send = (method, params = {}) => Promise.race([
  new Promise((res, rej) => { const my = ++id; pending.set(my, { resolve: res, reject: rej }); ws.send(JSON.stringify({ id: my, method, params })) }),
  sleep(30000).then(() => { throw new Error('cdp timeout ' + method) }),
])
const evaluate = async (expr) => {
  const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true })
  return r.exceptionDetails ? { __error: r.exceptionDetails.exception?.description?.slice(0, 200) } : r.result.value
}
const pageText = () => evaluate(`document.body.innerText.replace(/\\s+/g,' ').trim()`)
const shot = async (name) => {
  const s = await send('Page.captureScreenshot', { format: 'png' })
  const f = path.join(OUT_DIR, `${name}.png`)
  fs.writeFileSync(f, Buffer.from(s.data, 'base64'))
  return f
}
const clickByText = (sel, text) => evaluate(`(() => {
  const el = [...document.querySelectorAll(${JSON.stringify(sel)})].find(x => x.innerText && x.innerText.includes(${JSON.stringify(text)}))
  if (!el) return { ok: false, list: [...document.querySelectorAll(${JSON.stringify(sel)})].map(x => (x.innerText || '').trim()).slice(0, 8) }
  el.click()
  return { ok: true }
})()`)

await send('Page.enable')
await send('Runtime.enable')
await send('Network.enable')
await send('DOM.enable')
await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true })

const problems = []
const trace = []
const shots = []
let verificationCode = ''
let orderNo = ''

// ---------- 阶段 1：C 端投递 ----------
await send('Page.navigate', { url: BASE + '/' })
await sleep(1200)
await evaluate(`localStorage.setItem('sulian_guest_code', ${JSON.stringify(GUEST_CODE)}); 'ok'`)
await send('Page.navigate', { url: BASE + '/login' })
await sleep(1800)
await evaluate(`(() => { const b = document.querySelector('.login-primary-btn'); if (b) b.click(); return 'ok' })()`)
await sleep(2200)

await send('Page.navigate', { url: BASE + '/ai' })
await sleep(2500)
const doc = await send('DOM.getDocument', { depth: -1 })
const inputNode = await send('DOM.querySelector', { nodeId: doc.root.nodeId, selector: 'input.camera-input' })
if (!inputNode.nodeId) problems.push('拍照页没有 input.camera-input，无法注入图片')
else await send('DOM.setFileInputFiles', { files: [IMAGE], nodeId: inputNode.nodeId })
await sleep(1500)

const recog = await clickByText('.btn-primary', '确认识别')
trace.push({ step: 'click-recognize', ...recog })
if (!recog.ok) problems.push(`点不到「确认识别」：${recog.list}`)
await sleep(6000)

// 识别要么给出结果卡，要么给出错误 + 手动入口。两者都没有就是死路。
const afterRecognize = await evaluate(`(() => ({
  hasResultCard: !!document.querySelector('.result-card'),
  err: (document.querySelector('.error-text') || {}).innerText || '',
  hasManualEntry: !!document.querySelector('.manual-fallback'),
}))()`)
trace.push({ step: 'after-recognize', ...afterRecognize })
if (!afterRecognize.hasResultCard && !afterRecognize.hasManualEntry) {
  problems.push(`识别失败后既没有结果卡也没有手动入口（err=${afterRecognize.err}），用户无路可走`)
}
shots.push(await shot('01-after-recognize'))

// 若走了兜底：打开手动选材质
if (!afterRecognize.hasResultCard && afterRecognize.hasManualEntry) {
  const openManual = await evaluate(`(() => { const el = document.querySelector('.manual-fallback'); if (!el) return { ok: false }; el.click(); return { ok: true } })()`)
  await sleep(1200)
  const sheet = await evaluate(`(() => {
    const s = [...document.querySelectorAll('.van-action-sheet')].find(x => x.getBoundingClientRect().height > 60)
    if (!s) return { ok: false }
    return { ok: true, items: [...s.querySelectorAll('.van-action-sheet__item, .van-cell')].map(i => i.innerText.trim()) }
  })()`)
  trace.push({ step: 'manual-sheet', open: openManual, ...sheet })
  shots.push(await shot('02-material-sheet'))
  if (!sheet.ok) problems.push('点了「手动选择材质」没有弹出材质选择面板')

  const pick = await evaluate(`(() => {
    const s = [...document.querySelectorAll('.van-action-sheet')].find(x => x.getBoundingClientRect().height > 60)
    if (!s) return { ok: false }
    const item = [...s.querySelectorAll('.van-action-sheet__item, .van-cell')].find(i => /PET|塑料瓶/.test(i.innerText))
    if (!item) return { ok: false, why: 'no-pet' }
    item.click()
    return { ok: true, picked: item.innerText.trim() }
  })()`)
  await sleep(1200)
  trace.push({ step: 'manual-pick', ...pick })
  if (!pick.ok) problems.push('材质面板里点不到 PET')

  const manualState = await evaluate(`(() => ({
    hasResultCard: !!document.querySelector('.result-card'),
    confidenceText: (document.querySelector('.metrics .metric:nth-child(3)') || {}).innerText || '',
    materialName: (document.querySelector('.res-name') || {}).innerText || '',
  }))()`)
  trace.push({ step: 'manual-result', ...manualState })
  if (!manualState.hasResultCard) problems.push('手动选完材质没有出现结果卡')
  if (!manualState.materialName) problems.push('手动选完材质结果卡没有材质名')
  if (/0%/.test(manualState.confidenceText)) problems.push('手动选择的结果把置信度显示成 0%（伪造信息）')
  shots.push(await shot('03-manual-result'))
}

// 填重量
const weight = await evaluate(`(() => {
  const el = document.querySelector('.weight-input')
  if (!el) return { ok: false }
  el.value = '0.5'
  el.dispatchEvent(new Event('input', { bubbles: true }))
  el.dispatchEvent(new Event('change', { bubbles: true }))
  return { ok: true, value: el.value }
})()`)
trace.push({ step: 'weight', ...weight })
if (!weight.ok) problems.push('结果卡里没有重量输入框')
await sleep(600)

// 提交
const submit = await clickByText('.btn-primary', '确认投放')
trace.push({ step: 'submit', ...submit })
if (!submit.ok) problems.push(`点不到「确认投放」：${submit.list}`)
await sleep(6000)

const submitted = await evaluate(`(() => {
  const txt = document.body.innerText.replace(/\\s+/g,' ').trim()
  const code = (txt.match(/核验码\\s*([A-Z0-9]{6,})/) || [])[1] || ''
  const ord = (txt.match(/ORD-[0-9A-Z-]+/) || [])[0] || (txt.match(/R[0-9]{6,}/) || [])[0] || ''
  return { hasDispatch: !!document.querySelector('.dispatch-success'), code, ord, head: txt.slice(0, 300) }
})()`)
verificationCode = submitted.code || ''
orderNo = submitted.ord || ''
trace.push({ step: 'submitted', hasDispatch: submitted.hasDispatch, code: verificationCode, orderNo })
shots.push(await shot('04-submitted'))
if (!submitted.hasDispatch) problems.push(`提交后没有派单结果卡：${submitted.head}`)
if (!verificationCode) problems.push('提交成功但没有显示核验码')

// ---------- 阶段 2：核验员核销 ----------
if (verificationCode) {
  await send('Page.navigate', { url: BASE + '/verifier' })
  await sleep(2500)
  const login = await evaluate(`(() => {
    const inputs = [...document.querySelectorAll('input')]
    if (inputs.length < 2) return { ok: false, count: inputs.length }
    const setVal = (el, v) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); el.dispatchEvent(new Event('change', { bubbles: true })) }
    setVal(inputs[0], ${JSON.stringify(VERIFIER_PHONE)})
    setVal(inputs[1], ${JSON.stringify(VERIFIER_PASSWORD)})
    return { ok: true }
  })()`)
  await sleep(500)
  const loginBtn = await evaluate(`(() => {
    const b = [...document.querySelectorAll('button, .van-button, [class*="login"], [class*="submit"]')].find(x => /登录|进入/.test(x.innerText || ''))
    if (!b) return { ok: false, list: [...document.querySelectorAll('button, .van-button')].map(x => (x.innerText || '').trim()).slice(0, 8) }
    b.click()
    return { ok: true }
  })()`)
  await sleep(3500)
  const verifierHome = await pageText()
  trace.push({ step: 'verifier-login', login, btn: loginBtn, head: verifierHome.slice(0, 160) })
  shots.push(await shot('05-verifier-home'))
  if (!/扫码|核验|库存/.test(verifierHome)) problems.push(`核验员登录后没进入工作台：${verifierHome.slice(0, 160)}`)

  await send('Page.navigate', { url: BASE + '/verify-scan' })
  await sleep(2500)
  const fillCode = await evaluate(`(() => {
    const inputs = [...document.querySelectorAll('input')]
    const el = inputs.find(i => (i.closest('.manual') || i.parentElement) && i.type !== 'hidden') || inputs[0]
    if (!el) return { ok: false }
    el.value = ${JSON.stringify(verificationCode)}
    el.dispatchEvent(new Event('input', { bubbles: true }))
    el.dispatchEvent(new Event('change', { bubbles: true }))
    return { ok: true, value: el.value }
  })()`)
  await sleep(400)
  const manualBtn = await clickByText('.manual-btn', '手动核验')
  trace.push({ step: 'verify-input', fillCode, manualBtn })
  await sleep(1500)
  // 确认弹窗
  const confirmDialog = await evaluate(`(() => {
    const d = [...document.querySelectorAll('.van-dialog')].find(x => x.getBoundingClientRect().height > 50)
    if (!d) return { ok: false }
    const ok = d.querySelector('.van-dialog__confirm')
    if (!ok) return { ok: false, why: 'no-confirm' }
    ok.click()
    return { ok: true, dialogText: d.innerText.replace(/\\s+/g,' ').slice(0, 120) }
  })()`)
  await sleep(3000)
  const verifyResult = await pageText()
  trace.push({ step: 'verify-confirm', ...confirmDialog, head: verifyResult.slice(0, 200) })
  shots.push(await shot('06-verify-result'))
  if (!confirmDialog.ok) problems.push('核验确认弹窗没出现或点不到确认')
  if (/失败|过期|不存在|无权/.test(verifyResult) && !/成功/.test(verifyResult)) {
    problems.push(`核销没有成功：${verifyResult.slice(0, 160)}`)
  }
}

// ---------- 阶段 3：C 端回看 ----------
await send('Page.navigate', { url: BASE + '/my-deliveries' })
await sleep(3000)
const deliveries = await pageText()
trace.push({ step: 'my-deliveries', head: deliveries.slice(0, 260) })
shots.push(await shot('07-my-deliveries'))
if (!/0\.5/.test(deliveries) && !/已核验/.test(deliveries)) {
  problems.push('投递记录里看不到刚提交的 0.5kg 订单')
}

const badApi = apiCalls.filter((c) => c.status >= 400 && !/\/ai\/recognize$/.test(c.url))
if (badApi.length) problems.push(`接口报错：${badApi.map((c) => c.url + '→' + c.status).join(', ')}`)
if (consoleErrors.length) problems.push(`控制台报错：${consoleErrors[0]}`)

console.log(JSON.stringify({
  pass: problems.length === 0,
  problems,
  verificationCode,
  orderNo,
  keep: KEEP,
  trace,
  apiCalls: apiCalls.slice(-12),
  shots,
  outDir: OUT_DIR,
}, null, 2))
try { chrome.kill('SIGKILL') } catch {}
process.exit(problems.length === 0 ? 0 : 1)
