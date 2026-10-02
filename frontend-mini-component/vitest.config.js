// 测试配置：复用 vite 的 @ 别名。
// 主体是纯 JS 模块单测；另有 .vue 组件契约测试（adminEnvelopeContract）走自建的
// createRenderer 内存渲染器，因此仍不需要引入 jsdom。
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.js'],
    // environment=node 时 vitest 默认用 SSR 模式编译 .vue，<script setup> 会被包上
    // `const ssrContext = useSSRContext()` 前缀，在非 SSR 运行时挂载必然抛
    // "Cannot read properties of undefined (reading 'modules')"。
    // 组件契约测试需要客户端（web）编译产物，这里按测试文件名精确切换，不影响其余纯 JS 单测。
    testTransformMode: {
      web: ['**/adminEnvelopeContract.test.js'],
    },
  },
  coverage: {
    provider: 'v8',
    // 仅统计被测试实际执行的文件，使覆盖率门槛（80%）具有真实意义，与 C 端策略一致
    all: false,
    reporter: ['text-summary', 'json'],
    thresholds: {
      global: {
        statements: 80,
        branches: 80,
        functions: 80,
        lines: 80
      }
    }
  },
})
