# after 截图

本轮浏览器截图通道降级（ScreenshotTimeout 判例，沿用上一轮），未留 after 截图。
落地改动：①海报 nextTick 后取组件，无图走失败提示不再误报成功；②分享团队只提示就绪（新键 share_ready）；③目标接口失败整组不渲染、notFound 重加载复位、end_at 缺失不拖尾；④三处硬编码蓝收敛 --su-primary、里程碑橙对齐 --su-accent、删除死字段 recycles；⑤头像复用共享纯函数。
复验证据：`teamDetailPage.test.js` 10/10、C 端全量 1072/1072、`vue-tsc` 0、demo build 0。
