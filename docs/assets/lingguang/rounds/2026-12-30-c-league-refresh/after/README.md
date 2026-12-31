# after（改动后）

- `load()` 返回三态：成功 `true` / 失败 `false` / 守卫早退 `'busy'`。
- `onRefresh()` 分流：`true` 弹 `league.refreshed`（已刷新）；`false` 弹 `league.load_failed`（加载失败）；`'busy'` 不重复提示。
- 错误态仍走 ErrorBoundary + `userFacingError` 分类兜底，不透出英文内部 message。
- 本轮截图通道降级，未取实拍 after 帧；门禁复验见 `../验收记录.md`。
