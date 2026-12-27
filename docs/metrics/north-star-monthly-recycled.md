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
