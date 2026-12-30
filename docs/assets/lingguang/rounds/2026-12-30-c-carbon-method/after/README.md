# after 截图

本轮浏览器截图通道整体超时（ScreenshotTimeout，沿用上一轮判例），未留 after 截图。
落地改动：①`uniqueValue` 全员非空才上提统一口径；②补 `until` 四语生效期措辞；③统一口径复用 `effectiveLine`。
复验证据：`CarbonMethod.test.js` 9/9、C 端全量 1054/1054、`vue-tsc` 0、i18n/静态门禁全绿。
