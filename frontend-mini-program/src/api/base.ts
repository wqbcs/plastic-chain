// 后端 API 的基址，**唯一真相源**。
//
// 为什么单独一个模块：`@/api` 在测试里被整体 mock，任何命名导出都拿不到；
// 而除了请求通道以外，还有「直接引用图片 URL」的场景（如把分享链接画成二维码、
// 碳护照图片），它们需要同一个 base。复制一份进组件就等于埋下「换域名后图片 404」。
export const API_BASE_URL: string =
  import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080/api/v1'
