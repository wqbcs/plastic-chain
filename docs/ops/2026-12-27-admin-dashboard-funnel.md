# 后台看板换图：从「运营概览」到「核验漏斗」

日期：2026-12-27

## 换掉的是什么

看板右下角原来那张「运营概览」柱图，横轴是 `用户 / 商品 / 回收点 / 订单 / 待处理`，把
用户数（61）、商品数（9）、回收点数（4）、订单数（1）、待处理（0）画在同一条 y 轴上。

这张图的问题不是画得不好看，而是**它无法被用来做任何判断**：

- 五根柱子不在一个量纲上。用户数一柱独大，其余四根全贴在零线上，图实际只说了「用户最多」。
- 「待处理 0」那根柱子高度为零，视觉上等于不存在 —— 而它恰恰是运营每天要确认的那个数。
- 它占了半张卡的位置，没有提供任何别的卡片和表格没给出的信息。

## 换成的是什么

「核验漏斗」：把 `recycling_orders` 按状态分布画成四段，回答**这条平台最核心的闸门漏了多少**。

一条塑料只有 `VERIFIED` 才计入碳账本，其余状态都被挡在门外：

| 状态 | 含义 | 是否入账 |
| --- | --- | --- |
| VERIFIED | 已通过 | 是 |
| PENDING_VERIFY | 待核验 | 否 |
| EXPIRED | 已关闭（超时未核销） | 否 |
| REJECTED | 已驳回 | 否 |

卡片顶部给出**核验通过率**（已通过 / 提交总量），并把漏损量写成一句人话：
「提交 55 单，入账 34 单」「21 单未入账（待核验 / 超时 / 驳回）」。

实测（本机 dev 库）：通过率 61.8%，已通过 34、待核验 0、超时 18、驳回 3。

## 为什么这些坑要专门处理

1. **缺状态要补 0 行，不能消失。** 库里当前 `PENDING_VERIFY` 一条都没有，如果按「有的状态才画」，
   待核验那行会整个消失 —— 运营就看不到「队列清空了」这句话。
2. **未知状态不进分母。** 后端将来加新状态码时，若它被算进「提交总量」却不出现在任何一段，
   四段占比加起来不等于 100%，看图的人只会以为图算错了。现在只认已知四态。
3. **取数失败显示「没取到」，不画四个 0。** 四个 0 的漏斗看起来像「平台刚上线」，
   与「接口挂了」是两件完全不同的事。后端取数失败时该字段为 `null`，前端据此显示失败态与重试。
4. **占比条有最小宽度。** 一单占总量的 2% 以下时给 2% 而不是 0，否则那行看起来像坏了。

## 改动的文件

后端：

- `internal/repository/recycling_repository.go`：新增 `CountByStatus()`，一次 `GROUP BY status`。
- `internal/handler/admin_handler.go`：接口基座 `RecyclingOrderRepo` 加该方法；`/admin/dashboard`
  输出 `order_status_counts`（取数失败为 `null`）。
- 测试：`recycling_repository_test.go` 加 2 例（真实分布 / 空库必须返回非 nil 空 map）；
  `admin_handler_test.go` 断言字段存在。

前端（`frontend-mini-component`）：

- `src/utils/verifyFunnel.ts`（新）：纯函数算 total / passRate / leaked / 四行占比。
- `src/store/dashboard.js`：透传 `order_status_counts`，并**保留 `null`**（不抹成 `{}`）。
- `src/views/DashboardView.vue`：删掉「运营概览」echarts 图，改为漏斗卡；样式与左侧排名图等高。
- `src/__tests__/verifyFunnel.test.js`（新，8 例）。

## 自检

- `go test ./...` 全绿；`go build ./...` 通过；`gofmt` 干净。
- component 端 `npx vitest run`：11 文件 124 例通过；`npm run build` 通过（index 732.27KB / 250.27KB gzip）。
- 项目根 18 条 `node scripts/check_*.mjs` 全 PASS（含 `check_admin_visual.mjs`：/dashboard 仍有墨）。
- 实拍 `/dashboard`：漏斗显示 61.8% / 提交 55 / 入账 34 / 21 单未入账 / 四行标签单行不折行。

## 已知边界

- 漏斗只覆盖 `recycling_orders`，不含兑换订单（兑换走自己的 PENDING/COMPLETED/CANCELLED 状态机）。
- 「提交总量」取的是**库内现存全部订单**，不是某个时间窗。月度漏斗（本月提交多少、通过多少）
  需要按 `created_at` 加窗口，属后续增强：要先确认运营关心的是「累计结构」还是「本月表现」。
- 超时关闭的 18 单是历史存量（`orderExpiryGrace = 2h` 的既有口径），不代表当前积压。
