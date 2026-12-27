#!/usr/bin/env node
/**
 * 图标字体门禁：Vant 的 vant-icon 字体必须从本机静态资源加载，
 * 不能落到任何外部域名（CSP font-src 'self' data: 会把它拦掉，图标全变空白）。
 *
 * 为什么需要这条门禁：Vant 4 的 icon 样式自带两个 src —— 内嵌 base64 + at.alicdn.com 回退。
 * 只要构建产物里「最后一条 vant-icon 的 @font-face」指向 http(s)，体验站的图标就会静默消失：
 * 没有报错页面、没有占位方块，只是图标不画了。这种坏法靠肉眼 review 抓不住，
 * 必须由脚本锁住"最后声明是本地文件"这一事实。
 *
 * 判定：
 *   1) dist 的 CSS 里存在 family 含 vant-icon 的 @font-face；
 *   2) 最后一条该声明的 src 指向本地 /assets/ 下的 .woff2（不是 http/data）；
 *   3) 该 .woff2 文件真的在 dist 里，且 > 5KB（防 0 字节占位）。
 *
 * 用法：node scripts/check_icon_font.mjs [--dist=frontend-mini-program/dist] [--selftest]
 */
import { existsSync, readFileSync, statSync, readdirSync } from 'node:fs'
import { join, resolve } from 'node:path'

function parseArgs(argv) {
  const out = { dist: 'frontend-mini-program/dist', selftest: false }
  for (const a of argv.slice(2)) {
    if (a === '--selftest') out.selftest = true
    else if (a.startsWith('--dist=')) out.dist = a.slice('--dist='.length)
  }
  return out
}

/** 从一段 CSS 里抽出所有 @font-face 块（朴素实现：@font-face{ ... } 内不含嵌套花括号）。 */
export function extractFontFaces(css) {
  const faces = []
  const re = /@font-face\s*\{([^}]*)\}/g
  let m
  while ((m = re.exec(css)) !== null) faces.push(m[1])
  return faces
}

/** 取一个 @font-face 块里的 family 与 src。 */
export function parseFace(block) {
  const fam = /font-family\s*:\s*["']?([^;"'}]+)["']?/.exec(block)
  const src = /src\s*:\s*([^;}]+)/.exec(block)
  return {
    family: fam ? fam[1].trim() : '',
    src: src ? src[1].trim() : '',
  }
}

/** 返回该 face 的 src 列表里的 URL。 */
export function srcUrls(src) {
  const urls = []
  const re = /url\(\s*['"]?([^'")]+)['"]?\s*\)/g
  let m
  while ((m = re.exec(src)) !== null) urls.push(m[1])
  return urls
}

/**
 * 核心判定：最后一条 vant-icon 的 @font-face 的 src 是否本地化。
 * @returns {{ok:boolean, reason:string, url?:string}}
 */
export function judgeLastVantIcon(css) {
  const faces = extractFontFaces(css).map(parseFace).filter((f) => /vant-icon/.test(f.family))
  if (faces.length === 0) return { ok: false, reason: '产物里没有 vant-icon 的 @font-face（图标字体整体丢了）' }
  const last = faces[faces.length - 1]
  const urls = srcUrls(last.src)
  if (urls.length === 0) return { ok: false, reason: '最后一条 vant-icon 的 @font-face 没有可用的 src' }
  const firstUrl = urls[0]
  if (/^data:/i.test(firstUrl)) {
    return { ok: false, reason: '最后一条 vant-icon 仍用内嵌 data: 字体，没有落到本机文件（CSP 下不可靠）', url: firstUrl.slice(0, 40) }
  }
  if (/^https?:/i.test(firstUrl) || firstUrl.startsWith('//')) {
    return { ok: false, reason: `最后一条 vant-icon 指向外部域名：${firstUrl}（CSP font-src 会拦掉）`, url: firstUrl }
  }
  if (!/\.woff2($|\?)/i.test(firstUrl)) {
    return { ok: false, reason: `最后一条 vant-icon 不是 woff2 本地文件：${firstUrl}`, url: firstUrl }
  }
  return { ok: true, reason: '最后一条 vant-icon 指向本地 woff2', url: firstUrl }
}

function collectCss(distDir) {
  const assets = join(distDir, 'assets')
  if (!existsSync(assets)) return []
  return readdirSync(assets)
    .filter((f) => f.endsWith('.css'))
    .map((f) => ({ file: join(assets, f), css: readFileSync(join(assets, f), 'utf8') }))
}

function run(distDir) {
  const files = collectCss(distDir)
  if (files.length === 0) return { ok: false, reason: `没有找到任何 CSS：${distDir}` }

  let verdict = null
  for (const { file, css } of files) {
    const v = judgeLastVantIcon(css)
    // 只看真正声明了 vant-icon 的文件，避免被别的 CSS 干扰
    if (/vant-icon/.test(css) && (!verdict || v.ok)) verdict = { ...v, file }
  }
  if (!verdict) return { ok: false, reason: '所有 CSS 里都没有 vant-icon 的 @font-face' }
  if (!verdict.ok) return { ok: false, reason: `${verdict.file}: ${verdict.reason}` }

  const url = verdict.url.split('?')[0]
  const fontPath = join(distDir, url.replace(/^\//, ''))
  if (!existsSync(fontPath)) return { ok: false, reason: `CSS 指向的字体文件不存在：${fontPath}` }
  const size = statSync(fontPath).size
  if (size < 5 * 1024) return { ok: false, reason: `字体文件过小（${size}B），疑似 0 字节占位：${fontPath}` }
  const head = readFileSync(fontPath).subarray(0, 4).toString('ascii')
  if (head !== 'wOF2') return { ok: false, reason: `字体文件 magic 不是 wOF2（${JSON.stringify(head)}）：${fontPath}` }

  return { ok: true, reason: `${verdict.file} → ${url}（${(size / 1024).toFixed(1)}KB, wOF2）` }
}

function selftest() {
  const cases = [
    {
      name: '本机 woff2 收尾（应通过）',
      css: '@font-face{font-family:vant-icon;src:url(data:font/woff2;base64,AAA) format("woff2"),url(//at.alicdn.com/x.woff) format("woff")}@font-face{font-family:"vant-icon";src:url(/assets/vant-icon-abc.woff2) format("woff2")}',
      expect: true,
    },
    {
      name: '只有 Vant 原始双 src（应失败：最后一条是 CDN）',
      css: '@font-face{font-family:vant-icon;src:url(data:font/woff2;base64,AAA) format("woff2"),url(//at.alicdn.com/x.woff) format("woff")}',
      expect: false,
    },
    {
      name: '最后一条仍是 data URI（应失败）',
      css: '@font-face{font-family:vant-icon;src:url(data:font/woff2;base64,AAA) format("woff2")}',
      expect: false,
    },
    {
      name: '完全没有字体声明（应失败）',
      css: 'body{color:red}',
      expect: false,
    },
    {
      name: '本地但非 woff2（应失败）',
      css: '@font-face{font-family:vant-icon;src:url(/assets/vant-icon.woff) format("woff")}',
      expect: false,
    },
  ]
  let fail = 0
  for (const c of cases) {
    const got = judgeLastVantIcon(c.css).ok
    const pass = got === c.expect
    if (!pass) fail++
    console.log(`${pass ? '✓' : '✗'} ${c.name} → ok=${got}（期望 ${c.expect}）`)
  }
  console.log(fail === 0 ? '自检全部通过' : `自检失败 ${fail} 项`)
  process.exit(fail === 0 ? 0 : 1)
}

const args = parseArgs(process.argv)
if (args.selftest) selftest()
else {
  const r = run(resolve(args.dist))
  console.log(r.ok ? `✓ 图标字体本地化：${r.reason}` : `✗ 图标字体门禁失败：${r.reason}`)
  process.exit(r.ok ? 0 : 1)
}
