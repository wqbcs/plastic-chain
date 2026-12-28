import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'
import { readFileSync } from 'fs'

const root = resolve(__dirname, '.')

/**
 * 读取 src/app.json 分包清单，驱动 manualChunks（OP-1 ①：主包 ≤2MB 红线）。
 * 若清单缺失则回退为不拆分包（仅 vendor 隔离），构建不中断。
 */
function loadSubpackageManifest() {
  try {
    const raw = readFileSync(resolve(root, 'src/app.json'), 'utf-8')
    return JSON.parse(raw)
  } catch (e) {
    return { pages: [], subpackages: [] }
  }
}

const manifest = loadSubpackageManifest()

// 主包页面（不拆包，与 router 中 '/' 与 '/login' 对应）
const mainPages = new Set(manifest.pages || [])
// root -> 该分包包含的页面路径集合（用于 manualChunks 命中）
const subpackagePageSets = (manifest.subpackages || []).map((sp) => ({
  root: sp.root,
  pages: new Set(sp.pages || []),
}))

/**
 * manualChunks：将每个分包的页面聚合为独立 chunk，node_modules 拆分为 vendor 组，
 * 从而保证主包（入口 + 首屏）体积最小，达成「分包预加载 + 主包红线」。
 */
function manualChunks(id) {
  if (id.includes('node_modules')) {
    if (id.match(/node_modules[\\/](vue|vue-router|pinia|@vue)[\\/]/)) return 'vendor-vue'
    if (id.includes('node_modules/vant')) return 'vendor-vant'
    // ECharts（含 zrender）只被 Dashboard 用，而 Dashboard 是懒加载路由。
    // 不单独拆出来时它会落进通用 vendor，随后被 index.html 的 modulepreload
    // 带进首屏——地图页根本不需要图表，却要为此多下 ~400KB(gzip)。
    if (id.match(/node_modules[\\/](echarts|zrender)[\\/]/)) return 'vendor-charts'
    // Leaflet 只被 PointMap（异步组件）引用，必须独立成 chunk。
    // 若落进通用 vendor，它会随入口一起进主包，等于把 150KB 地图库挂在首屏。
    if (id.match(/node_modules[\\/]leaflet[\\/]/)) return 'vendor-leaflet'
    return 'vendor'
  }
  // 跨页面共用的「纯逻辑层」显式归到 shared，别让 Rollup 自作主张塞进某个页面 chunk。
  // 踩过的坑：AICapture.vue（sub-ai）与 MapNearby 都依赖 utils/mapMarker 这类模块，
  // Rollup 会把该模块放进 sub-ai，于是「打开地图页先下载整个 AI 识别页」——
  // 实测多下 31KB，且随页面增多会持续放大。共用的东西就该待在一个共用 chunk 里。
  if (id.match(/[\\/]src[\\/](utils|api|composables|store|locale|config)[\\/]/)) {
    // 例外：语言词条是「按需加载的独立资源」，硬塞进 shared 会一次性打回首屏
    // （shared 里那条 import('./messages/en-US') 就退化成同包引用，懒加载失效）。
    if (id.includes('locale/messages/')) return undefined
    return 'shared'
  }
  // 将页面文件按所属分包归类（按 '@/pages/<Name>.vue' 命中）
  const m = id.match(/[\\/]pages[\\/]([^\\/]+)\.vue$/)
  if (m) {
    const pageKey = `pages/${m[1]}`
    if (mainPages.has(pageKey)) return 'main' // 主包页面并入 main chunk
    for (const sp of subpackagePageSets) {
      if (sp.pages.has(pageKey)) return `sub-${sp.root}`
    }
  }
  return undefined
}

// XSS 防御（OWASP A03:2021）：构建期向 index.html 注入严格的 CSP <meta>。
// 仅在生产构建（ctx.server 不存在）时注入，开发期不注入以保持 Vite HMR 可用。
// 注意：<meta> CSP 不支持 frame-ancestors / report-uri，这两项由 nginx(文档层)
// 与 Go 中间件(API 层) 的响应头补齐，形成三层纵深。
const CSP_META =
  "default-src 'self'; " +
  "script-src 'self'; " +
  "style-src 'self' 'unsafe-inline'; " +
  "img-src 'self' data: https:; " +
  "font-src 'self' data:; " +
  "connect-src 'self' wss: https:; " +
  "object-src 'none'; " +
  "base-uri 'self'; " +
  "form-action 'self'"

function cspMetaPlugin() {
  return {
    name: 'csp-meta',
    transformIndexHtml(html, ctx) {
      // 开发服务器（含 HMR 注入的内联脚本）跳过，避免破坏热更新。
      if (ctx && ctx.server) return html
      const meta = `  <meta http-equiv="Content-Security-Policy" content="${CSP_META}" />\n`
      if (html.includes('</head>')) {
        return html.replace('</head>', `${meta}</head>`)
      }
      return meta + html
    },
  }
}

/**
 * 首屏预加载瘦身：从 index.html 的 modulepreload 里剔除「只有懒加载页面才需要」的大 chunk。
 *
 * 起因（P2-1b）：ECharts（含 zrender，gzip ~378KB）体积大且只有小程序 canvas 画图才用，
 * 绝不能出现在首屏预加载链上——地图页根本不需要图表，却要为此多下 ~1.1MB。
 *
 * 治法分两层：
 *   ① Dashboard.vue 把 `import * as echarts` 改成 initChart() 内运行时 `await import('echarts')`，
 *      让图表库在产物里只被动态 import 引用；
 *   ② 本插件兜底剔除 index.html 里可能残留的图表库 modulepreload 行。
 *
 * 只动 index.html 里那一行 <link>：分包 chunk 自己的动态预加载列表不变，
 * 真正进入 Dashboard 并需要画图时仍会按需并行拉取，不会退化成串行取数。
 */
function trimIndexPreload(patterns = [/vendor-charts-/]) {
  return {
    name: 'trim-index-preload',
    transformIndexHtml(html, ctx) {
      if (ctx && ctx.server) return html
      return html
        .split('\n')
        .filter((line) => {
          if (!line.includes('rel="modulepreload"')) return true
          return !patterns.some((re) => re.test(line))
        })
        .join('\n')
    },
  }
}

const MAIN_BUNDLE_LIMIT = 2 * 1024 * 1024 // 2MB 主包红线（OP-1 ① / Q6 卡点）

/**
 * 主包体积卡点插件：任何 isEntry 的入口 chunk 超过 2MB 即中断构建。
 * 与 CI 集成，确保发布不会突破主包红线。
 */
function enforceMainBundleSize(limitBytes = MAIN_BUNDLE_LIMIT) {
  return {
    name: 'enforce-main-bundle-size',
    generateBundle(_, bundle) {
      for (const file of Object.values(bundle)) {
        if (file.type === 'chunk' && file.isEntry && file.code && file.code.length > limitBytes) {
          this.error(
            `主包入口 chunk「${file.fileName}」体积 ${file.code.length} 字节超过红线 ${limitBytes} 字节 (≤2MB)。` +
              ` 请将其拆为独立分包或延迟加载。`
          )
        }
      }
    },
  }
}

export default defineConfig({
  plugins: [vue(), cspMetaPlugin(), trimIndexPreload(), enforceMainBundleSize()],
  resolve: {
    alias: {
      '@': resolve(root, 'src'),
    },
  },
  server: {
    port: 3000,
    open: true,
    proxy: {
      '/api': {
        target: 'http://localhost:8080/api/v1',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
      // WebSocket 路由挂在后端根路径（/ws/dashboard、/ws/leaderboard、/ws/notify），
      // 不带 /api/v1 前缀。少了这条，dev 下 buildWsUrl 推出的 ws://localhost:<dev 端口>
      // 会打到 Vite 自己身上，握手失败 → 实时看板永远停在骨架屏（首次快照是唯一的
      // loading 结束条件）。ws: true 让 Vite 真正转发 upgrade 请求。
      '/ws': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        ws: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    assetsInlineLimit: 4096,
    // 默认不出 sourcemap：demo / 体验站产物是直接对外服务的静态站点，带上 .map 等于
    // 把源码（含内部注释与接口细节）连同 3MB 额外体积一起发出去 —— 实测 dist 从 1.8MB
    // 涨到 7.9MB，其中 6MB 全是 map。需要排查线上报错时再单次打开：
    //   $env:SL_BUILD_SOURCEMAP='1'; npm run build:demo
    sourcemap: process.env.SL_BUILD_SOURCEMAP === '1',
    reportCompressedSize: true,
    chunkSizeWarningLimit: 1500,
    rollupOptions: {
      output: {
        manualChunks,
      },
    },
  },
})
