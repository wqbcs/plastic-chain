import { defineConfig } from 'vitest/config'
import path from 'path'
import vue from '@vitejs/plugin-vue'

/**
 * Vite 插件：将 <view> 标签转换为 <div>，解决 Vue 编译器对小程序标签的处理问题。
 * 原因：@vitejs/plugin-vue@5.2.4 在传递 isCustomElement 函数时会丢失，导致 view 标签
 * 被当作 Vue 组件而非自定义元素处理，v-if/v-for 指令无法正确生成 codegenNode。
 */
function viewToDivPlugin() {
  return {
    name: 'view-to-div',
    enforce: 'pre',
    transform(code, id) {
      if (!id.endsWith('.vue')) return
      const transformed = code
        .replace(/<view(\s[^>]*)?>/g, '<div$1>')
        .replace(/<\/view>/g, '</div>')
      return transformed !== code ? { code: transformed } : null
    }
  }
}

export default defineConfig({
  plugins: [
    viewToDivPlugin(),
    vue({
      template: {
        compilerOptions: {
          isCustomElement: (tag) => tag.startsWith('van-')
        }
      }
    })
  ],
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: './tests/setup.js',
    // Vant 已改成按需注册（src/plugins/vant.js 里逐个 `import 'vant/es/x/style/index'`）。
    // 那些入口是 .mjs 直接 import .css，被 Node 当外部依赖加载时会报
    // "Unknown file extension .css"；inline 之后交给 Vite 处理，CSS 在测试里变成空操作。
    server: {
      deps: {
        inline: ['vant'],
      },
    },
    coverage: {
      provider: 'v8',
      all: false,
      reporter: ['text-summary', 'json'],
      thresholds: {
        global: {
          statements: 80,
          branches: 55,
          functions: 65,
          lines: 80
        }
      }
    }
  },
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src')
    }
  }
})
