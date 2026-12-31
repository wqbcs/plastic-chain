# before（改动前）

截图通道降级（本轮未取改动前实拍帧）。
评审以源码分段投喂灵光，基线为 HEAD 的 `GamificationCenter.vue`、`store/gamification.js`。
改动前 `onRefresh` 无条件弹「已刷新」；store catch 把英文内部 `e.message` 写进错误态。
