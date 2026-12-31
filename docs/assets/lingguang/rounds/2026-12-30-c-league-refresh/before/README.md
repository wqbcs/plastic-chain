# before（改动前）

- 页面：C 端 `/league` 跨校联赛（`League.vue`）。
- 改动前行为：`onRefresh()` `await load()` 后无条件弹「已刷新」；`load()` 内部 catch 把分类兜底文案写进 error，不向回调回传成败；并发在途再次下拉被守卫拦截时也照常弹成功。
- 本轮截图通道降级，未取实拍 before 帧；源码取证与评审口径见 `../reference/lingguang-review.txt`。
