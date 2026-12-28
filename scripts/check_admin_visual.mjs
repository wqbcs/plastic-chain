// 后台「组件在、样式没引」的视觉门禁。
//
// 背景：Element Plus 从整包改成显式按需装配后，漏引一个 theme-chalk css 不会报错——
// el-table 仍然是表格，只是没有行分隔线；el-button 仍然是按钮，只是没有内边距。
// 只跑单测和类型检查都发现不了，必须用真实浏览器读计算样式。
//
// 用法（需要后端与后台 dist 静态服务都在跑）：
//   node scripts/check_admin_visual.mjs                       # 默认 http://localhost:5199
//   SL_BASE=http://localhost:5199 node scripts/check_admin_visual.mjs
//   SL_PAGES=/dashboard,/users node scripts/check_admin_visual.mjs
//   SL_CHROME="C:/Program Files/Google/Chrome/Application/chrome.exe"（可选，默认按平台找）
// 令牌自动用 dev 账号换：SL_ADMIN_USER / SL_ADMIN_PASS（默认 admin / Admin@2026）。
//
// 判据只选「EP 默认样式一定会改写的量」，避免把业务自定义样式误判成缺失：
//   - .el-table td 必须有 1px 行分隔线（EP 用 border-bottom）
//   - .el-table th 必须是加粗 600（EP 的 th 权重，浏览器默认是 bold 700）
//   - 页面不得出现「出错了」错误条
// 每一项都对应一个真实故障：漏引 el-table.css → 分隔线消失；漏引 base.css → 权重变化。
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'

const BASE = process.env.SL_BASE || 'http://localhost:5199'
const API = process.env.SL_API || 'http://127.0.0.1:8080/api/v1'
const PAGES = (process.env.SL_PAGES || '/dashboard,/users,/orders,/recovery-points,/bigscreen').split(',').filter(Boolean)
const PORT = Number(process.env.SL_CDP_PORT || 9417)
const CHROME = process.env.SL_CHROME || defaultChrome()
const PROFILE = path.join(os.tmpdir(), 'sl-admin-visual-profile')
const OUT_DIR = process.env.SL_SHOT_DIR || os.tmpdir()

function defaultChrome() {
  if (process.platform === 'win32') {
    for (const p of ['C:/Program Files/Google/Chrome/Application/chrome.exe', 'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe']) {
      if (fs.existsSync(p)) return p
    }
  }
  if (process.platform === 'darwin') return '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
  return '/usr/bin/google-chrome'
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const get = (u) => new Promise((res, rej) => {
  const r = http.get(u, { timeout: 2000 }, (x) => { let d = ''; x.on('data', (c) => (d += c)); x.on('end', () => res({ status: x.statusCode, body: d })) })
  r.on('error', rej)
})

async function login() {
  const body = JSON.stringify({ username: process.env.SL_ADMIN_USER || 'admin', password: process.env.SL_ADMIN_PASS || 'Admin@2026' })
  const res = await fetch(`${API}/admin/login`, { method: 'POST', headers: { 'content-type': 'application/json' }, body })
  if (!res.ok) throw new Error(`登录失败 ${res.status}（后端没起或口令变了）`)
  const json = await res.json()
  const token = json?.data?.access_token
  if (!token) throw new Error('登录响应里没有 access_token')
  return token
}

async function main() {
  if (!CHROME || !fs.existsSync(CHROME)) {
    console.error(`✗ 找不到 Chrome：${CHROME}（用 SL_CHROME 指定）`)
    process.exit(2)
  }
  const token = await login()

  fs.rmSync(PROFILE, { recursive: true, force: true })
  const chrome = spawn(CHROME, ['--headless=new', `--remote-debugging-port=${PORT}`, `--user-data-dir=${PROFILE}`,
    '--window-size=1440,900', '--no-first-run', '--disable-gpu', '--no-sandbox', 'about:blank'], { stdio: 'ignore' })
  const cleanup = () => { try { chrome.kill('SIGKILL') } catch {} }
  process.on('exit', cleanup)

  let ready = false
  for (let i = 0; i < 40 && !ready; i++) {
    try { ready = (await get(`http://127.0.0.1:${PORT}/json/version`)).status === 200 } catch {}
    if (!ready) await sleep(500)
  }
  if (!ready) { console.error('✗ Chrome DevTools 端口没起来'); cleanup(); process.exit(2) }

  const list = JSON.parse((await get(`http://127.0.0.1:${PORT}/json/list`)).body)
  const target = list.find((t) => t.type === 'page')
  const ws = new WebSocket(target.webSocketDebuggerUrl)
  await new Promise((r, j) => { ws.onopen = r; ws.onerror = j })

  let seq = 0
  const pending = new Map()
  const exceptions = []
  ws.onmessage = (ev) => {
    const m = JSON.parse(ev.data)
    if (m.method === 'Runtime.exceptionThrown') {
      const d = m.params.exceptionDetails
      exceptions.push(String(d.exception?.description || d.text).slice(0, 160))
    }
    if (m.id && pending.has(m.id)) {
      const p = pending.get(m.id)
      pending.delete(m.id)
      m.error ? p.reject(new Error(JSON.stringify(m.error))) : p.resolve(m.result)
    }
  }
  const send = (method, params = {}) => Promise.race([
    new Promise((res, rej) => { const my = ++seq; pending.set(my, { resolve: res, reject: rej }); ws.send(JSON.stringify({ id: my, method, params })) }),
    sleep(20000).then(() => { throw new Error('CDP 超时：' + method) }),
  ])
  const evaluate = async (expr) => {
    const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true })
    return r.exceptionDetails ? { __error: String(r.exceptionDetails.exception?.description || '').slice(0, 200) } : r.result.value
  }

  await send('Page.enable')
  await send('Runtime.enable')
  await send('Page.navigate', { url: BASE + '/' })
  await sleep(1200)
  await evaluate(`localStorage.setItem('admin_console_auth', ${JSON.stringify(JSON.stringify({ access_token: token, admin: { admin_id: 1, role: 'admin' }, updated_at: Date.now() }))}); 'ok'`)

  const problems = []
  const report = []
  for (const page of PAGES) {
    await send('Page.navigate', { url: BASE + page })
    await sleep(4000)
    const probe = await evaluate(`(() => {
      const css = (el) => el ? getComputedStyle(el) : null
      const th = document.querySelector('.el-table th')
      const td = document.querySelector('.el-table td')
      const btn = document.querySelector('.el-button')
      // canvas 有没有真的画出东西：读 alpha 通道里的非零像素数。
      // ECharts 漏登记图表类型时 canvas 依然存在（init 成功），只是全透明 —— 只查元素存在抓不到。
      let ink = null
      const cv = document.querySelector('canvas')
      if (cv && cv.width > 0 && cv.height > 0) {
        try {
          const d = cv.getContext('2d').getImageData(0, 0, cv.width, cv.height).data
          let n = 0
          for (let i = 3; i < d.length; i += 4) if (d[i] > 0) n++
          ink = n
        } catch { ink = -1 }
      }
      return {
        path: location.pathname,
        tdBorder: td ? css(td).borderBottomWidth : null,
        thWeight: th ? css(th).fontWeight : null,
        buttons: document.querySelectorAll('.el-button').length,
        buttonPad: btn ? css(btn).paddingLeft : null,
        canvas: cv ? cv.width + 'x' + cv.height : null,
        ink,
        text: document.body.innerText.replace(/\\s+/g, ' ').slice(0, 80),
      }
    })()`)
    const shot = await send('Page.captureScreenshot', { format: 'png' })
    const file = path.join(OUT_DIR, `sl-admin-visual-${page.replace(/[^a-z0-9]+/gi, '_') || 'root'}.png`)
    fs.writeFileSync(file, Buffer.from(shot.data, 'base64'))
    report.push({ ...probe, shot: file })
    if (probe.__error) problems.push(`${page}: 取值失败 ${probe.__error}`)
    if (probe.tdBorder === '0px') problems.push(`${page}: el-table 单元格没有分隔线（漏引 el-table.css）`)
    if (probe.thWeight && probe.thWeight !== '600') problems.push(`${page}: el-table 表头字重 ${probe.thWeight} ≠ 600（漏引 el-table.css）`)
    if (typeof probe.text === 'string' && probe.text.includes('出错了')) problems.push(`${page}: 页面出现错误提示条`)
    // 有 canvas 就等于这页在画图：必须是「画出来了」，不能是空画布
    if (probe.canvas && (probe.ink === 0 || probe.ink === -1)) problems.push(`${page}: canvas ${probe.canvas} 是空白（图表类型漏登记，或渲染器没引）`)
  }
  ws.close()
  cleanup()

  if (exceptions.length) problems.push(`运行期异常 ${exceptions.length} 条：${exceptions[0]}`)
  for (const r of report) console.log(`  ${r.path}  td=${r.tdBorder} th=${r.thWeight} buttons=${r.buttons} pad=${r.buttonPad} canvas=${r.canvas} ink=${r.ink}  → ${r.shot}`)
  if (problems.length) {
    console.error('\n✗ 后台视觉门禁未通过：')
    for (const p of problems) console.error('  - ' + p)
    process.exit(1)
  }
  console.log(`\n✓ 后台 ${PAGES.length} 个页面样式到位（表格分隔线、表头字重、图表有墨、无运行期异常）`)
}

main().catch((e) => { console.error('✗ ' + e.message); process.exit(1) })

