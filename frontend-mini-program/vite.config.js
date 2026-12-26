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
    // Leaflet 只被 PointMap（异步组件）引用，必须独立成 chunk。
    // 若落进通用 vendor，它会随入口一起进主包，等于把 150KB 地图库挂在首屏。
    if (id.match(/node_modules[\\/]leaflet[\\/]/)) return 'vendor-leaflet'
    return 'vendor'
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
  plugins: [vue(), cspMetaPlugin(), enforceMainBundleSize()],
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
    },
  },
  build: {
    outDir: 'dist',
    assetsInlineLimit: 4096,
    sourcemap: true,
    reportCompressedSize: true,
    chunkSizeWarningLimit: 1500,
    rollupOptions: {
      output: {
        manualChunks,
      },
    },
  },
})
