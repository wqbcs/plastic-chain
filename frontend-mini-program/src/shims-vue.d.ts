// 标准 Vue3 单文件组件模块声明（供 .ts/.js 侧 import '*.vue' 使用；vue-tsc 亦会自动解析 SFC）。
declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}

// 静态资源模块声明
declare module '*.svg' {
  const content: string
  export default content
}

declare module '*.png' {
  const content: string
  export default content
}

declare module '*.jpg' {
  const content: string
  export default content
}

declare module '*.scss' {
  const content: Record<string, string>
  export default content
}

// 第三方组件兜底声明（避免无类型依赖触发 vue-tsc 报错）
declare module '@ant-design/icons-vue' {
  import type { DefineComponent } from 'vue'
  const component: any
  export default component
}
