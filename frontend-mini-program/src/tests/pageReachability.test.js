/**
 * 页面可达性结构测试。
 *
 * 历史问题：多个页面（邀请、星球、证书中心、任务中心…）实现完整、接口也通，
 * 但从未被 router 引用——用户永远无法进入，等于没做。R18 逐个补了路由，
 * 但没有任何机制防止下一次再出现同样的「孤儿页面」。
 *
 * 本测试用静态检查替代人工巡检：
 *   1. src/pages 下每个 .vue 必须被 router 的懒加载 import 引用；
 *   2. router 引用的每个页面文件必须真实存在（防止改名后路由 404）。
 * 允许清单只用于「确实不该挂路由」的页面（例如纯组件），新增时必须写明理由。
 */
import { describe, it, expect } from 'vitest'
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { join, sep } from 'node:path'

// vitest 的 jsdom 环境下 import.meta.url 可能不是 file: 协议；测试进程的
// cwd 即前端工程根目录，直接据此定位 src 更稳定。
const SRC_DIR = join(process.cwd(), 'src')
const PAGES_DIR = join(SRC_DIR, 'pages')
const ROUTER_FILE = join(SRC_DIR, 'router', 'index.js')

// 允许「不挂路由」的页面：必须写明原因，避免变成默认豁免。
const ALLOWED_UNROUTED = new Set([])

function toPosix(p) {
  return p.split(sep).join('/')
}

function walkVueFiles(dir) {
  const out = []
  for (const name of readdirSync(dir)) {
    const full = join(dir, name)
    if (statSync(full).isDirectory()) {
      out.push(...walkVueFiles(full))
    } else if (name.endsWith('.vue')) {
      out.push(full)
    }
  }
  return out
}

describe('页面可达性', () => {
  const routerSrc = readFileSync(ROUTER_FILE, 'utf8')

  it('src/pages 下每个页面都必须被 router 懒加载引用', () => {
    const pages = walkVueFiles(PAGES_DIR).map((full) => {
      const rel = toPosix(full.slice(SRC_DIR.length + 1)) // 例如 pages/TaskCenter/TaskCenter.vue
      return { rel, alias: `@/${rel}` }
    })

    const missing = pages
      .filter((p) => !ALLOWED_UNROUTED.has(p.rel))
      .filter((p) => !routerSrc.includes(p.alias))
      .map((p) => p.rel)

    expect(missing, `以下页面未被 src/router/index.js 引用，用户无法进入：\n${missing.join('\n')}`).toEqual([])
  })

  it('router 引用的页面路径必须真实存在', () => {
    const imported = [...routerSrc.matchAll(/import\(['"]@\/([^'"]+)['"]\)/g)]
      .map((m) => m[1])
      // 只看页面引用：router 里也会懒加载 utils/api 之类（如核验员令牌读取口），
      // 它们不带 .vue 也不在 pages 下，不该被这条「页面可达性」规则审。
      .filter((rel) => rel.startsWith('pages/'))
    expect(imported.length).toBeGreaterThan(0)

    // 允许省略扩展名（utils 里常见），因此逐候选后缀解析。
    const exists = (rel) =>
      ['', '.vue', '.js', '.ts'].some((ext) => existsSync(join(SRC_DIR, rel + ext)))

    const missingFiles = imported.filter((rel) => !exists(rel))
    expect(missingFiles, `以下 router 引用的文件不存在：\n${missingFiles.join('\n')}`).toEqual([])
  })

  // app.json 驱动 vite manualChunks（分包体积红线）。历史上它登记过
  // pages/CarbonHub/CarbonHub 等根本不存在的页面，导致「分包预加载」指向前提
  // 不成立。这里要求每条登记都能对应到真实 .vue 文件。
  it('app.json 登记的主包/分包页面必须真实存在', () => {
    const manifest = JSON.parse(readFileSync(join(SRC_DIR, 'app.json'), 'utf8'))
    const declared = [
      ...(manifest.pages || []),
      ...(manifest.subpackages || []).flatMap((sp) => sp.pages || []),
    ]
    expect(declared.length).toBeGreaterThan(0)

    const missingFiles = declared.filter((rel) => !existsSync(join(SRC_DIR, `${rel}.vue`)))
    expect(missingFiles, `app.json 登记但源码中不存在的页面：\n${missingFiles.join('\n')}`).toEqual([])
  })
})
