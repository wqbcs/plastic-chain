#!/usr/bin/env node
// 路由可达性门禁：C 端每条路由都必须有「从别的代码跳过来」的入口。
//
// 为什么需要：这个仓库历史上反复出现同一类问题——页面早就实现、测试也过，
// 但没有任何入口，用户只能手输地址（/planets、/certificates、/share、/profile、
// /tasks 都是这么补回来的）。2026-12-27 又抓到一例：/verifier 自己是
// /verify-scan、/verify-stock、/verify-report 的唯一入口，而 /verifier 没有入口，
// 于是整条核验链路在 C 端完全不可达，且没有任何测试或门禁能发现。
//
// 判定口径：在 router/index.js 与测试之外，任意源码里出现该路径的字面量
// （参数路由按前缀判定，如 /team-detail/ 命中 `/team-detail/${id}`），
// 或按路由名跳转（name: 'x' / name === 'x'），即视为有入口。
//
// 允许「只可直达」的页面必须进 WHITELIST 并写清原因；白名单里的条目一旦重新有入口，
// 门禁会要求把它删掉，避免白名单越积越多。
import { readFileSync, readdirSync, statSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const SRC = path.join(ROOT, 'frontend-mini-program', 'src')
const ROUTER = path.join(SRC, 'router', 'index.js')

// 只可直达、不进任何界面的路由。每条都要写清「为什么允许」和「谁能到」。
const WHITELIST = {
  '/dashboard': 'C 端实时看板仅作演示直达；正式入口在 PC 后台（frontend-mini-component），不在用户抽屉里加运营入口',
}

function routerRoutes() {
  const lines = readFileSync(ROUTER, 'utf8').split(/\r?\n/)
  const routes = []
  let block = null
  for (const line of lines) {
    if (/^\s{2}\{\s*$/.test(line)) {
      block = []
      continue
    }
    if (block) {
      if (/^\s{2}\},?\s*$/.test(line)) {
        const text = block.join('\n')
        const p = text.match(/path:\s*'([^']+)'/)
        if (p) {
          const n = text.match(/name:\s*'([^']+)'/)
          routes.push({ path: p[1], name: n ? n[1] : null })
        }
        block = null
      } else {
        block.push(line)
      }
    }
  }
  return routes
}

function walk(dir, out = []) {
  for (const e of readdirSync(dir)) {
    const full = path.join(dir, e)
    const s = statSync(full)
    if (s.isDirectory()) {
      if (e === 'node_modules' || e === 'tests') continue
      walk(full, out)
    } else if (/\.(vue|js|ts)$/.test(e) && !/\.(test|spec)\./.test(e)) {
      out.push(full)
    }
  }
  return out
}

const routeFile = ROUTER
const sources = walk(SRC)
  .filter((f) => f !== routeFile)
  .map((f) => ({ file: path.relative(ROOT, f), text: readFileSync(f, 'utf8') }))

function inbound(route) {
  const probes = []
  // 可选参数（`/dpp-scan/:batch?`）的合法入口就是不带参数的那个地址：
  // 入口代码里写 '/dpp-scan' 是完全正确的，不能因为它不带参数就判成「用户到不了」。
  const opt = route.path.match(/\/:[^/]+\?$/)
  const bare = opt ? route.path.slice(0, -opt[0].length) : ''
  if (bare) probes.push(`'${bare}'`, `"${bare}"`, '`' + bare + '`')
  if (route.path.includes(':')) {
    const prefix = route.path.slice(0, route.path.indexOf(':'))
    probes.push(`'${prefix}'`, `"${prefix}"`, `\`${prefix}\``, `"${prefix}\``, `'${prefix}\``)
    // 模板字符串开头即前缀：`/team-detail/${id}`
    probes.push('`' + prefix)
  } else {
    probes.push(`'${route.path}'`, `"${route.path}"`, '`' + route.path + '`')
  }
  if (route.name) probes.push(`name: '${route.name}'`, `"${route.name}"`, `name === '${route.name}'`)

  const hits = []
  for (const s of sources) {
    if (probes.some((p) => s.text.includes(p))) hits.push(s.file)
  }
  return hits
}

const routes = routerRoutes()
// 去重（同名同路径只判一次），并保证兜底路由不参与判定
const seen = new Set()
const unique = []
for (const r of routes) {
  const key = r.path + '|' + (r.name || '')
  if (seen.has(key)) continue
  seen.add(key)
  unique.push(r)
}
routes.length = 0
routes.push(...unique)

if (!routes.length) {
  console.error('✘ 路由解析到 0 条 —— 解析器坏了，结论不可用')
  process.exit(1)
}

let failed = 0
for (const route of routes) {
  if (route.path.includes('pathMatch')) continue
  // '/' 是整个应用的落地页，不存在「到不了」的问题
  if (route.path === '/') {
    console.log("✓ / ← 落地页")
    continue
  }
  const hits = inbound(route)
  const waiver = WHITELIST[route.path]
  if (hits.length && waiver) {
    failed++
    console.error(`✘ ${route.path} 已有入口（${hits[0]}），请把它从 WHITELIST 里删掉`)
  } else if (!hits.length && !waiver) {
    failed++
    console.error(`✘ ${route.path} 没有任何入口（页面实现了但用户到不了）`)
  } else if (!hits.length) {
    console.log(`· ${route.path} 仅可直达（白名单：${waiver}）`)
  } else {
    console.log(`✓ ${route.path} ← ${hits.slice(0, 2).join(', ')}${hits.length > 2 ? ' …' : ''}`)
  }
}

for (const p of Object.keys(WHITELIST)) {
  if (!routes.some((r) => r.path === p)) {
    failed++
    console.error(`✘ 白名单里的 ${p} 在路由表里不存在，删掉这条`)
  }
}

if (failed) {
  console.error(`\n✘ 路由可达性门禁未通过（${failed} 条问题）`)
  process.exit(1)
}
console.log('\n✓ 路由可达性门禁通过：每条路由都有入口，或已在白名单里写明原因')
