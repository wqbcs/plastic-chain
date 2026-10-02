/// <reference types="vite/client" />

// 小程序全局对象（仅类型声明，运行期由微信基础库提供）
declare const wx: any

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_APP_TITLE?: string
  readonly VITE_WS_BASE_URL?: string
  readonly VITE_ERROR_REPORT_URL?: string
  readonly VITE_RUM_ENDPOINT?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
