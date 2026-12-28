# 北极星指标：月度循环塑料总重量

> 定义、口径、落点与已知缺口。写这份文档的直接原因：2026-12-27 复盘时发现
> PRD 里写得很清楚的北极星，在系统里**只有累计量**（`total_recycled_kg`），
> 没有「本月」这个数。累计数只增不减，看板上很漂亮，但它回答不了
> 「这个月做得怎么样」——而这正是北极星存在的唯一理由。

## 一、定义

**月度循环塑料总重量（kg）** = 在**当前自然月**内投递、且**已核验通过**的
回收订单的 `weight_kg` 之和。

三个限定词都要单独说清楚，因为它们各自对应一类容易犯的错：

| 限定 | 取值 | 为什么不能放宽 |
| --- | --- | --- |
| 自然月 | 服务器本地时区的 `[月初00:00, 下月初00:00)` 半开区间 | 用 UTC 切月，兰州与洛杉矶的月初差 15 小时，月底那几小时会落到错的月份；用闭区间，月初零点那条订单会被两个月各算一次 |
| 已核验 | `status = VERIFIED` | 把 `PENDING_VERIFY` 算进来，北极星会随「有人乱投」虚高；`REJECTED` 同理 |
| 投递时间 | `created_at` | 与 `VerifiedOrderStatsForUser` 同口径。用 `verified_at` 会让一批订单被核验时间拆到两个月里，用户看到的「本月投了多少」就和系统对不上 |

历史累计量（`SumVerified()` → `total_recycled_kg`）继续保留：两个数必须同时在场。
只给月度会被「基期太差」误导（同比翻十倍，实际只有 20kg）；只给累计会被
「只增不减」误导（曲线永远向上，看不出这个月停摆了）。

## 二、代码落点

单一真源是 `backend/internal/repository/recycling_repository.go` 的
`SumVerifiedInWindow(start, end)`；窗口规则由 `backend/internal/period` 提供
（`period.Month(now)` → `start, end, "2006-01"`）。这三处共用同一个窗口函数：

1. **后台看板接口** `GET /admin/dashboard`
   → `month_recycled_kg` + `month_label` + `month_series`（近 12 个自然月走势，
   升序、含当月、空月补 0）；实现在 `internal/service/dashboard_service.go`
   的 `buildMonthSeries`
2. **Prometheus** `plastic_chain_north_star_monthly_kg`（`internal/metrics/metrics.go`，每次 `/metrics` 抓取时刷新）
3. 赛事申报数据页（`ApplicationService.buildMonthly`）—— 它的月份枚举已改为
   调用同一个 `period.MonthsBetween`，两处不会再各写一遍「哪些月份必须出现」
4. 将来可能的周报/月报导出

**为什么让 period 单独成包**：如果三处各写一遍 `time.Date(y, m, 1, ...)`，
早晚有一处忘了 `AddDate`，造成跨月双计或少算一天。这种错在数字上只差零点几个
百分点，没有人的肉眼能发现，但对外口径就不成立了。

指标是 gauge 而不是 counter，因为它在月初会**回落**——这不是 bug，是
「按月重算」的定义。监控上看到回落即代表跨月，反过来可以当时区的看门狗。

## 三、界面

后台看板（`frontend-mini-component/src/views/DashboardView.vue`）首屏第一块卡
就是它：大字号 + `kg` + 月份标签 + 历史累计并列。接口失败时显示 `—` 而不是 `0`
——「这个月真的没有回收」和「接口挂了」必须长得不一样。

## 四、已知缺口（诚实清单）

1. **没有真实库数据**：MySQL `3306` 能连但认证失败（`ERROR 1045`），当前跑的是
   seed 数据。北极星口径已经写对、测试已经钉住，但数字本身还不是真实业务量。
2. **月度序列是现算的，没有预聚合**：`month_series` 每次请求都拉一次窗口内的
   已核验重量点（`ListVerifiedWeightSince`），在 Go 里分桶。校园规模（万级订单）
   够用；到百万级要加按天预聚合表。刻意**没有**在 SQL 里按月 `GROUP BY` ——
   `DATE_FORMAT`（MySQL）与 `strftime`（测试用的 sqlite）写法不同，两套代码
   等于两套口径。分桶留在 Go 与既有 `buildMonthly` 一致。
   另外：序列只有 12 个月，跨年同比（今年 8 月 vs 去年 8 月）还看不了。
3. **无人值守监控告警未接**：gauge 已暴露，但还没有「本月重量低于阈值就报警」
   的规则。项目里没有 Prometheus server，接告警属部署阶段的事。
4. **测试里用 `time.Local`**：仓库层测试验证了半开区间与跨月，但时区相关用例
   只在固定偏移上跑过，没跑过真正的夏令时切换点（如 `America/Los_Angeles` 3 月
   第二个周日）。若将来部署在夏令时区，需要补一条显式用例。

## 五、验收（本次已达成）

- [x] `SumVerifiedInWindow` 只算 `VERIFIED`，窗口半开（`recycling_repository_test.go: TestRecyclingOrder_SumVerifiedInWindow`）
- [x] 空窗口返回 0 而不是 NULL/报错
- [x] `period.Month` 覆盖月末 23:30、次月零点、闰年二月、调用方时区（`period_test.go`）
- [x] 看板快照 `month_recycled_kg` 与累计量并存且互不顶替（`dashboard_service_test.go`）
- [x] gauge `plastic_chain_north_star_monthly_kg` 值与看板同口径（`metrics_test.go`）
- [x] 前端 `fmtKg`：取不到值显示 `—`，千位分隔，非整数两位（`northStar.test.js`）
- [x] 近 12 个月序列：升序、以当月结尾、空月为 0、当月点与北极星标量一致
      （`dashboard_service_test.go: TestDashboardMonthSeriesBucketsByCardinality`）
- [x] 月份枚举单一实现：月末锚点（3 月 31 日回推不出两个三月）、反序区间、
      `count<=0` 返回 nil（`period_test.go`）

## 六、空月与「尚未开始」：序列里的两种 0

月度序列固定 12 个桶，平台还没跑起来的月份也是 0。折线图上「0」和「还没有业务」
长得一模一样，运营会把「未开始」读成「零产出」，把断档追错方向。

因此快照多给一个字段：

```
series_started_month: "2006-01"   // 全表最早一条已核验订单所在的自然月；无数据时为空串
```

- 口径：`MIN(created_at) WHERE status='VERIFIED'`，与 `month_series` 完全同一张表、
  同一个 `created_at` 口径，不引入新概念。
- 实现细节：不用 `SELECT MIN(created_at)`。sqlite（测试库）会把 MIN 的结果当字符串回，
  扫进 `time.Time` 直接报 `unsupported Scan`；改成「取最早那一行」在两种库上一致，
  走 `created_at` 索引，代价可忽略（`recycling_repository.go: EarliestVerifiedAt`）。
- 取它失败不拖垮整帧：该字段只用来加一句注解，取不到就留空串，图上仍是 12 个桶。
- 前端只在「起点晚于序列第一个月」时显示注解：
  `折线从 2026-07 起才有已核验记录；此前的 0 表示「尚未开始」，不是零回收。`
  判定是纯函数 `frontend-mini-component/src/utils/seriesStartNote.js`，边界有单测
  （没有起点 / 起点等于第一桶 / 起点早于窗口 / 起点不在窗口里 / 空序列）。

验收：

- [x] `POST /api/v1/admin/login` 后 `GET /api/v1/admin/dashboard` 返回 `series_started_month=2026-07`
      （真实 MySQL，演示数据 6 个月）
- [x] 无已核验订单时为空串；有更早订单时精确等于那个自然月；更新的订单不改变起点
      （`dashboard_service_test.go: TestDashboardSnapshotSeriesStartedMonth`）
- [x] 后台 store 三处 summary（初始 / 成功 / 失败回退）形状一致，新字段不会只加在一处
      （`__tests__/dashboard.test.js`）
- [x] 真实 dist + 真实后端 + 无头 Chrome：`.series-card__note` 文本命中，页面无错误条
补充（2026-12-27，图上不再只靠一句注解）：

注释在图表下方，而运营看图时眼睛在线上。只要前段还是实线，它读起来就和「回收量掉到 0」
一模一样。所以折线本身也分段：

- 前段（尚未开始）：灰色虚线 + 空心点，`connectNulls:false`；
- 正式段（已核验）：品牌色实线 + 面积填充，交界处与虚线**断开**，不画「从 0 平滑爬升」的假象；
- 顶部加图例（只在真的分段时出现），两段名字分别是「尚未开始」「已核验回收量」。

拆分逻辑同样是纯函数：`utils/seriesStartNote.js: splitSeriesAtStart(startedMonth, series)`
（返回 `{ cut, before, live }`；起点等于第一桶 / 早起于窗口 / 不在窗口里 / 空序列一律
`cut=-1` 不分段，避免把线画丢），`__tests__/seriesStartNote.test.js` 现有 11 例覆盖
「交界处不重叠不留洞」「脏数据按 0」「起点那一桶属于正式段」。

验收：真实 dist + 真实后端 + 无头 Chrome（`scripts/check_admin_visual.mjs`），
`/dashboard` 折线墨量 56,612，图例两段可见，无运行期异常。
