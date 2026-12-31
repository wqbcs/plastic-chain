# after 截图

本轮浏览器截图通道降级（ScreenshotTimeout 判例，沿用上一轮），未留 after 截图。
落地改动：①竞态序号守卫，过期响应不覆盖新榜单；②下拉刷新 force=true 破缓存；③加入卡 myTeamLoaded 防闪现、非 404 不引导重复加入；④错误边界下移、筛选器移出骨架屏；⑤无 entry 不露 D 档徽章、硬编码蓝收敛主题令牌。
复验证据：`teamLeaderboardPage.test.js` 8/8、C 端全量 1062/1062、`vue-tsc` 0、demo build 0。
