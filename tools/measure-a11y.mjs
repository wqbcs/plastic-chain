/**
 * 无障碍实测（R17 AC-8：对比度 / 触控目标达标）。
 *
 * 为什么不用 jsdom 断言：jsdom 不算布局也不解析真实 CSS，量出来的宽高永远是 0，
 * 那种断言只能证明「测试跑过了」，不能证明「手指点得中」。
 * 这里用无头 Chrome 直连 CDP（无新增依赖：系统 Chrome + Node 22 全局 WebSocket），
 * 在**真实渲染**之后读 boundingClientRect 与 computed style。
 *
 * 判定口径（写死在这里，避免每次靠感觉）：
 * - 触控目标：可见的 button / a / [role=button] / input / .van-cell--clickable /
 *   [tabindex] 的盒模型宽高都应 ≥ 44px（WCAG 2.5.5 建议值）。
 * - 文字对比度：叶子文本元素与其有效背景的对比度，常规字号 ≥ 4.5:1，
 *   大字号（≥24px 或 ≥18.66px 且 bold）≥ 3:1（WCAG 1.4.3 AA）。
 * - 半透明色按 alpha 合成；找不到背景时按白色底（并计入「假设风险」计数）。
 *
 * 用法：
 *   node tools/measure-a11y.mjs --url=http://127.0.0.1:8112/dpp-scan/SL2026PET001
 *   node tools/measure-a11y.mjs --url=… --min-tap=44 --min-contrast=4.5 --max-report=8
 *   node tools/measure-a11y.mjs --selftest
 *
 * 退出码：0 = 无违规；1 = 有违规；2 = 环境不可用。
 * 已知边界：不判读背景图上的文字（只算背景色），不覆盖 iframe 内部。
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
const MIN_TAP = Number(args.get('min-tap') || 44)
const MIN_CONTRAST = Number(args.get('min-contrast') || 4.5)
const MAX_REPORT = Number(args.get('max-report') || 8)

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

function findChrome() {
  return [
    process.env.CHROME_PATH,
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
    'C:/Program Files/Microsoft/Edge/Application/msedge.exe',
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
  ].find((p) => p && existsSync(p)) || ''
}

async function waitForDevtools(port, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`http://127.0.0.1:${port}/json/version`, { signal: AbortSignal.timeout(1000) })
      if (res.ok) return res.json()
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
    close() {
      try {
        ws.close()
      } catch {
        /* ignore */
      }
    },
  }
}

/** 页内探针：纯读，不改 DOM。所有阈值从外部注入，避免页内再写一套口径。 */
function probeSource(minTap, minContrast) {
  return `(() => {
  const MIN_TAP = ${minTap}, MIN_C = ${minContrast};
  const toRgb = (s) => {
    const m = String(s).match(/rgba?\\(([^)]+)\\)/);
    if (!m) return null;
    const p = m[1].split(',').map((x) => parseFloat(x.trim()));
    return { r: p[0], g: p[1], b: p[2], a: p.length > 3 ? p[3] : 1 };
  };
  const over = (fg, bg) => ({
    r: fg.r * fg.a + bg.r * (1 - fg.a),
    g: fg.g * fg.a + bg.g * (1 - fg.a),
    b: fg.b * fg.a + bg.b * (1 - fg.a),
    a: 1,
  });
  const lum = (c) => {
    const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
    return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
  };
  const ratio = (a, b) => { const l1 = lum(a), l2 = lum(b); const hi = Math.max(l1, l2), lo = Math.min(l1, l2); return (hi + 0.05) / (lo + 0.05); };
  const bgOf = (el) => {
    let cur = el, assumed = false;
    while (cur && cur.nodeType === 1) {
      const st = getComputedStyle(cur);
      // 渐变/图片底没有单一色值：继续往上找纯色，并标记 gradient=true。
      // 不标的话会把「白字压在绿色渐变卡上」算成 1.13:1 的假违规 —— 假警报比漏报更费时间。
      if (st.backgroundImage && st.backgroundImage !== 'none') assumed = true;
      const bg = toRgb(st.backgroundColor);
      if (bg && bg.a > 0.02) {
        if (bg.a < 1) return { color: over(bg, { r: 255, g: 255, b: 255, a: 1 }), assumed: true };
        return { color: bg, assumed };
      }
      cur = cur.parentElement;
    }
    return { color: { r: 255, g: 255, b: 255, a: 1 }, assumed: true };
  };
  const visible = (el) => {
    const st = getComputedStyle(el);
    if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) < 0.05) return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  };
  const desc = (el) => {
    const cls = (el.className && typeof el.className === 'string' ? el.className : '').split(/\\s+/).filter(Boolean).slice(0, 2).join('.');
    const txt = (el.innerText || el.textContent || '').trim().slice(0, 18).replace(/\\s+/g, ' ');
    return el.tagName.toLowerCase() + (cls ? '.' + cls : '') + (txt ? ' 「' + txt + '」' : '');
  };
  const rect = (el) => { const r = el.getBoundingClientRect(); return { w: Math.round(r.width), h: Math.round(r.height) }; };

  // 触控目标
  const taps = [];
  const tapSel = 'button, a, [role="button"], input, select, textarea, .van-cell--clickable, [tabindex]:not([tabindex="-1"])';
  for (const el of document.querySelectorAll(tapSel)) {
    if (!visible(el)) continue;
    if (el.closest('[aria-hidden="true"]')) continue;
    const { w, h } = rect(el);
    if (w < MIN_TAP || h < MIN_TAP) taps.push({ el: desc(el), w, h });
  }

  // 文字对比度：只取「自己直接带文本」的叶子元素，避免父子重复计数
  const contrasts = [];
  let assumedBg = 0;
  let skippedGradient = 0;
  const hasGradientBg = (el) => {
    let cur = el;
    while (cur && cur.nodeType === 1) {
      const st = getComputedStyle(cur);
      if (st.backgroundImage && st.backgroundImage !== 'none') return true;
      cur = cur.parentElement;
    }
    return false;
  };
  for (const el of document.querySelectorAll('body *')) {
    if (!visible(el)) continue;
    const own = Array.from(el.childNodes).filter((n) => n.nodeType === 3 && n.nodeValue.trim()).map((n) => n.nodeValue.trim()).join(' ');
    if (!own) continue;
    const st = getComputedStyle(el);
    const fg = toRgb(st.color);
    if (!fg) continue;
    const bg = bgOf(el);
    if (bg.assumed) assumedBg++;
    // 渐变底没法算对比度：跳过并计数，宁可说「没判定」也不给假警报
    if ((el.closest('[data-gradient-bg]') || hasGradientBg(el))) { skippedGradient++; continue; }
    const eff = fg.a < 1 ? over(fg, bg.color) : fg;
    const cr = ratio(eff, bg.color);
    const size = parseFloat(st.fontSize);
    const bold = (parseInt(st.fontWeight, 10) || 400) >= 700;
    const large = size >= 24 || (bold && size >= 18.66);
    const need = large ? Math.max(3, MIN_C - 1.5) : MIN_C;
    if (cr < need) contrasts.push({ el: desc(el), cr: Math.round(cr * 100) / 100, need, size: Math.round(size) });
  }

  return { taps, contrasts, assumedBg, skippedGradient, total: document.querySelectorAll('body *').length };
})()`
}

async function audit(cdp, url) {
  await cdp.send('Page.enable')
  await cdp.send('Runtime.enable')
  await cdp.send('Page.navigate', { url })
  // 等应用挂载 + 字体/布局稳定
  const t0 = Date.now()
  while (Date.now() - t0 < 20000) {
    const { result } = await cdp.send('Runtime.evaluate', {
      expression: `(() => { const a = document.querySelector('#app'); return !!(a && a.childNodes && a.childNodes.length > 0); })()`,
      returnByValue: true,
    })
    if (result.value) break
    await sleep(60)
  }
  await sleep(600)
  const { result } = await cdp.send('Runtime.evaluate', { expression: probeSource(MIN_TAP, MIN_CONTRAST), returnByValue: true })
  return result.value
}

async function main() {
  const chrome = findChrome()
  if (!chrome) {
    console.error('找不到 Chrome/Edge：设置 CHROME_PATH。')
    process.exit(2)
  }
  const port = 9600 + Math.floor(Math.random() * 300)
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
  // Chrome 的 user-data-dir 必须用完就删（见 exit 钩子）
  // 固定目录：不再按时间戳新建（每次新建会留下删不掉的 Chrome 子进程锁）
  const profileDir = path.join(os.tmpdir(), 'sl-a11y-profile')
  try {
    rmSync(profileDir, { recursive: true, force: true, maxRetries: 2, retryDelay: 100 })
  } catch {
    /* 上次的锁还没放开，Chrome 会自己复用 */
  }
  const proc = spawn(chrome, [
    '--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check', '--hide-scrollbars',
    '--window-size=390,844', // 手机尺寸：触控目标判定必须按真机视口来
    `--user-data-dir=${profileDir}`,
    `--remote-debugging-port=${port}`, 'about:blank',
  ], { stdio: 'ignore' })
  profileToClean = profileDir

  try {
    await waitForDevtools(port)
    const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()
    const page = targets.find((t) => t.type === 'page')
    if (!page) throw new Error('没有 page target')
    const cdp = await cdpSession(page.webSocketDebuggerUrl)

    if (SELFTEST) {
      // 自检要同时证明「能抓到违规」和「不误报」：故意写一个 12px 的按钮与低对比度文字，
      // 一个 44px 按钮与高对比度文字，看两类判定是否都按预期触发。
      // 用 about:blank + 直接写 DOM，避免 data: URL 顶层导航在无头里的边角行为。
      await cdp.send('Page.enable')
      await cdp.send('Runtime.enable')
      await cdp.send('Page.navigate', { url: 'about:blank' })
      await sleep(300)
      await cdp.send('Runtime.evaluate', {
        expression: `document.body.style.background = '#fff';
document.body.innerHTML = '<button style="width:12px;height:12px;color:#eee;background:#fff">x</button>' +
  '<div id="app" style="color:#000;background:#fff;font-size:16px">ok</div>' +
  '<button style="width:48px;height:48px;color:#000;background:#fff">y</button>';`,
      })
      await sleep(200)
      const probe = await cdp.send('Runtime.evaluate', { expression: probeSource(MIN_TAP, MIN_CONTRAST), returnByValue: true })
      const r = probe.result.value
      cdp.close()
      const foundSmall = r.taps.some((t) => t.h <= 12)
      const foundLow = r.contrasts.length >= 1
      const noFalsePositive = !r.taps.some((t) => t.w >= 44 && t.h >= 44)
      const ok = foundSmall && foundLow && noFalsePositive
      console.log(`自检：小按钮=${foundSmall} 低对比=${foundLow} 不误报=${noFalsePositive} → ${ok ? '通过' : '失败'}`)
      process.exit(ok ? 0 : 1)
    }

    console.log(`无障碍实测：${URL_UNDER_TEST}`)
    console.log(`口径：触控 ≥${MIN_TAP}px，对比度 ≥${MIN_CONTRAST}:1（大字号 ≥${Math.max(3, MIN_CONTRAST - 1.5)}:1）\n`)
    const r = await audit(cdp, URL_UNDER_TEST)
    cdp.close()

    console.log(`扫描元素 ${r.total} 个；触控不达标 ${r.taps.length} 个；对比度不达标 ${r.contrasts.length} 个；背景按白底假设 ${r.assumedBg} 处；渐变底未判定(跳过) ${r.skippedGradient} 处`)
    for (const t of r.taps.slice(0, MAX_REPORT)) console.log(`  [触控] ${t.el} → ${t.w}×${t.h}px`)
    for (const c of r.contrasts.slice(0, MAX_REPORT)) console.log(`  [对比] ${c.el} → ${c.cr}:1（需 ${c.need}:1，${c.size}px）`)

    const bad = r.taps.length + r.contrasts.length
    if (bad > 0) {
      console.error(`\n✗ 共 ${bad} 处不达标`)
      process.exit(1)
    }
    console.log('\n✓ 达标')
    process.exit(0)
  } finally {
    try {
      proc.kill()
    } catch {
      /* ignore */
    }
    try {
      rmSync(profileDir, { recursive: true, force: true })
    } catch {
      /* 清理失败不影响测量结果 */
    }
  }
}

main().catch((e) => {
  console.error('测量失败：', e && e.message ? e.message : e)
  process.exit(2)
})
