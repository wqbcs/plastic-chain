# before（改动前）

- 页面：C 端 `/map-nearby` 就近回收点（`MapNearby.vue`）。
- 改动前行为：`onRefresh()` 定位成功后立即弹「已刷新」，之后才 `await load()`；定位成功但点位列表请求失败时，仍谎称刷新成功，错误仅由 ErrorBoundary 面板呈现；`load()` 不向回调回传成败。
- 本轮截图通道降级，未取实拍 before 帧；源码取证与评审口径见 `../reference/lingguang-review.txt`。
