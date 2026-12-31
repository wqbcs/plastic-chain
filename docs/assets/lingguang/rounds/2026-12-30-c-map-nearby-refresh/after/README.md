# after（改动后）

- `load()` 返回布尔：成功 `true` / 失败（catch、401、序号早退）`false`。
- `onRefresh()`：先记定位结果 `locateOk`，再 `await load()`；仅 `ok && locateOk` 弹 `mapNearby.refreshed`（已刷新）；`!locateOk` 仍弹定位失败原因 `tipSub`；点位请求失败不补弹 toast，错误面板承担失败反馈。
- 401 路径保持现有无 toast 行为；错误态仍走 ErrorBoundary + `userFacingError` 分类兜底，不透出英文内部 message。
- 本轮截图通道降级，未取实拍 after 帧；门禁复验见 `../验收记录.md`。
