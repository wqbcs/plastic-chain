# after 截图

本轮浏览器截图通道降级（ScreenshotTimeout 判例，沿用上一轮），未留 after 截图。
落地改动：①坏响应不落 settings 缓存，加载失败可自愈；②偏好缺键回落目录 default_on，页面兜底对齐目录默认开关；③同类型在途串行，失败回滚只恢复受影响键、保留跨类型乐观更新；④loading 守卫消除加载期空态闪现。
复验证据：`notification.test.js` 12/12、C 端全量 1077/1077、`vue-tsc` 0、demo build 0。
