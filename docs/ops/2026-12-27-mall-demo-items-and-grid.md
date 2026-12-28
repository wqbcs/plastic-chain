# 商城从「暂无商品」到能走通闭环：演示商品 + 栅格列数修正

日期：2026-12-27　范围：`backend/cmd/seeddemo`、`frontend-mini-program/src/pages/Mall.vue`

## 一、为什么做

C 端 11 页扫描里唯一「看着是坏的」就是 `/mall`：页面上写着「暂无商品」。
查库确认 `exchange_items` 计数是 0 —— 不是接口错，是真的没有商品。

这件事的问题不在于「商店没开」，而在于**产品闭环断在最后一环**：
回收 → 积分 → 兑换是塑链的主链路，商城空着等于演示时只能讲到「你会有积分」，
讲不出「积分能换到什么」。看板能看出指标，商城看不出产品。

## 二、演示商品（`backend/cmd/seeddemo/main.go`）

- 新增 `demoItems()`：7 件确定性定义的商品，覆盖 `OFFICE / HOME / ART / LIMITED`
  四个一级分类，并刻意包含三种边界：
  - **50 分的低价款**（再生塑料钥匙扣）：访客看几次回收就能兑，闭环验证得动；
  - **库存 3 的紧张款**（联名托特包）：`stock_status` 能显示「低库存」；
  - **`VIRTUAL` 虚拟款**（电子环保护照皮肤）：没有物料、不需要自提点。
- 标记与回收：商品表没有 `notes` 字段可打标，所以用名字前缀 `[演示] `，
  `--clean` 走 `name LIKE '[演示]%'`。对方括号不做转义是因为 MySQL 的 `LIKE`
  只有 `%` `_` 是通配符，`[` 按字面匹配；用前缀而不是模糊关键词，是为了
  绝不会删到真实商品。
- 幂等：按完整名字查重，已存在的跳过，**不覆盖**管理员在后台改过的库存/上下架
  状态 —— 演示数据不该反压真实运营操作。

实测（本机 dev 库）：

| 步骤 | 结果 |
| --- | --- |
| `go run ./cmd/seeddemo`（dry-run） | 打印 6 个月 × 3 笔订单、以及 7 件商品的名称/分类/积分/库存/供应方式，不写库 |
| `go run ./cmd/seeddemo --apply` | 写入 18 笔订单 + 7 件商品，重复执行显示「新增 0 件」 |
| `GET /api/v1/exchange-items`（带 C 端 token） | 返回 7 件，`stock_status` 正确（sufficient / low） |
| `POST /api/v1/exchange-orders/create`（50 分账号兑钥匙扣） | 200，积分 50→0，库存 120→119 |
| `POST /api/v1/exchange-orders/{id}/cancel` | 200，积分回到 50，库存回到 120 |

## 三、顺手挖出来的三个前端 bug

### 1. 栅格列数 prop 名字是错的（真正的「挤」）

模板原来写 `:column-count="isIOS ? 2 : 3"`，而 **Vant 4 的 Grid 列数 prop 是
`column-num`**（`node_modules/vant/es/grid/Grid.mjs`：`columnNum: makeNumericProp(4)`）。
名字写错 → 属性落到原生 attribute 上被忽略 → Vant 用默认 **4 列**。

所以「iOS 两列、其它三列」这个适配从来没生效过：所有设备都是 4 列，390 宽下
每格只有 100 出头，商品名竖着折行、「立即兑换」被压成两行。

修法：
- 列数改成按**可用宽度**算，规则抽到 `utils/mall.js` 的 `gridColumnsFor(width)`
  （一列至少 150px，2 列起、4 列封顶），页面只在 `resize` 时重算 —— 不猜机型；
- 用正确的 `:column-num`；
- 卡片自身收敛：名称 `-webkit-line-clamp: 2` 且 `min-height` 固定两行，
  积分/库存 `nowrap`，按钮 `white-space: nowrap`。

实测 390×844：列数 2，商品名一行放得下，按钮一行。

### 2. 虚拟权益根本兑不了

`Mall.vue` 里有一段旧注释写着「后端 CreateOrder 仍把 pickup_point_id 标为
`binding:"required"`」，于是 `confirmExchange` 里有一条 `if (!selectedPickupPoint)`
直接 toast 拦住 —— 虚拟权益永远走不到请求。

实际后端 `mall_handler.go:157` 是**按 `supply_type` 判定**的：
`if item.SupplyType != VIRTUAL && req.PickupPointID == 0 { 400 }`，虚拟商品传 0 合法。

修法：删掉那条 blanket 判断，改由 `pickupPointIdFor(supplyType, selectedPoint)`
决定传什么（虚拟一律 0，实物传所选点 id）。顺带删掉已无引用的 i18n 键
`mall.virtual_requires_pickup`（4 个语言包同步删，保持结构一致）。

### 3. 没有商品图时的占位也没问题，但高度是按 3 列设的

`product-image` 高度从 120px 收到 108px，配合两列宽度（约 160px）更接近「商品图」
比例，不至于在卡片里做成一张大方块。

## 四、测试与门禁

- `utils/mall.js` 新增两个纯函数，`Mall.test.js` 从 11 例扩到 **17 例**：
  - `pickupPointIdFor`：虚拟传 0、实物传 id、实物未选点传 0、`'abc'` 不产生 NaN；
  - `gridColumnsFor`：390/375→2、320/0/undefined→2、640→3、768/2000→4。
- C 端 `npx vitest run`：69 文件 / **788 例** 全绿；`npm run build` 通过。
- 16 条 `scripts/check_*.mjs` 全 PASS（含 `check_i18n_keys`、`check_vant_tags`）。

## 五、还留着的口子

- 商品仍无图（`image_url` 为空），C 端走「物料成分」占位。真图要走素材库，不在本轮。
- 后台「商品管理」可以编辑库存/上下架，但**新增商品**表单没管 `category_l2`，
  演示商品的二级类目是 seeddemo 直写的。
- 4 个探针游客账号（`demo:*`）留在 dev 库里，属探针副产物，不算演示数据。
