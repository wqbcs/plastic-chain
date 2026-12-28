# ADR-034：碳核算口径对消费者公开 —— 披露必须与「实际在算的因子」同源

- 状态：已采纳（2026-12-27）
- 影响范围：`backend/internal/app/app.go`（免密钥消费者组新增一条只读路由）、
  `backend/internal/{domain/carbon,service}/`（BUILTIN 披露元数据 + 合并逻辑）、
  `frontend-mini-program/src/{api/carbon.ts,pages/CarbonMethod.vue,pages/MyImpact.vue,router/index.js}`、
  四语 `carbonMethod.*` 与 `route.carbon_method`
- 相关：`docs/audit/2026-12-27-orphan-route-triage.md`（本轮清掉其自排优先级第 1 位的孤儿路由）

## 1. 问题

平台对用户承诺「减碳可核对」，但三处互相矛盾：

1. `GET /api/v1/carbon/methodology`（CO-5 方法学披露）挂在 `v1.Group("/carbon")` 下，
   带 `middleware.APIKeyAuth` + `carbonLimiter`。C 端用户手机里没有 `X-Api-Key`，
   于是这条「公开披露」实际只有第三方集成方能读 —— 对最终用户等于不披露，
   也就成了孤儿路由清单里的第一条。
2. `carbon_coefficients` 表在生产/开发库里都是**空的**；而 `carbon_score` 的计算
   在 `recyclingService.getCarbonFactor` 里回退到 `domain/carbon.builtinReductionFactors`。
   于是「对外 0 条口径」与「对内按 PET 3.06 kgCO₂e/kg 记账」同时成立。
   一个用户可以要求核对，但核对不到任何数字。
3. 用户在 `MyImpact` 页看到「减碳 3.4 kg CO₂e」，页面上没有任何入口告诉他这个数怎么来的。

## 2. 可选方案

| 方案 | 代价 | 否决理由 |
| --- | --- | --- |
| A. C 端硬编码一份因子表 | 0 后端改动 | 同一批数字出现在前端与后端两处，任何一次运营改因子都会漂移；这正是「避免硬编码」要挡的东西 |
| B. 让 C 端带 API Key | 小 | 把密钥发到浏览器/client = 密钥不再是密钥，任何人可提取后无限刷 |
| C. 把方法学端点镜像到免密钥消费者组，并让披露回退到 BUILTIN（采纳） | 1 条路由 + 1 个合并函数 | — |
| D. 只做页面，表空时显示「暂无口径」 | 最小 | 如实但无价值：用户仍然核不到正在生效的数字；等于把「披露」做成一个空壳 |

## 3. 裁定

1. **鉴权分流**：`GET /api/v1/open/carbon/methodology` 新增在既有的免密钥消费者组
   （`dppPublic`，仅 `dppLimiter` 按 IP 限流 20/min）。返回体与 `/carbon/methodology`
   完全相同 —— 同一份数据、两种鉴权：第三方集成走 Key，消费者走 IP 限流。
   CO-5 披露内容只有因子、来源、标准版本、边界、不确定度，不含任何用户隐私。
2. **披露与计算同源**：`CarbonService.ListMethodology` 在返回前合并 BUILTIN 表
   （`mergeBuiltinDisclosures`）。已在库里配置的材质以运营为准（可能是天工/IPCC 导入），
   未配置的用 BUILTIN 补齐，并带上固定的 `source_name / standard_version / source_url /
   boundary / uncertainty_note` 与 `effective_from = 2025-01-01`。
   披露的因子就是 `getCarbonFactor` 回退用的那个数 —— 改表必改披露，二者在同一个包里，
   由 `TestMergeBuiltinDisclosures` 锁住「披露值 == 计算值」。
3. **不确定度不编数字**：BUILTIN 表没有做量化不确定度评估，所以 `uncertainty_note`
   写的是「未量化：本表为平台内置简化因子，未涵盖上游树脂工艺差异与下游再生工艺差异；
   仅供个人激励与趋势比较」，而不是一个看起来专业的「±20%」。
4. **页面不复制数字**：`CarbonMethod.vue` 只渲染接口返回值，不做四舍五入之外的改写；
   后端没给的字段整条不渲染。

## 4. 为什么这一页值得做（而不是又一个文档页）

用户看到「减碳 3.4 kg」时的下一个动作不是「读文档」，而是「这数怎么来的」。
页面把回答压缩成三屏：方法名 + 免责声明 → 统一口径（来源/边界/不确定度/生效期）→
7 条材质因子 + 「为什么用简化法」的取舍说明。
其中最关键的一句是：**你用回收重量乘上对应材质的因子，就能自己算出这页上的数字**。
能自己算，才叫可核对。

## 5. 后果

正面：

- 孤儿路由 `GET /api/v1/carbon/methodology` 有了真实使用方（C 端经 `/open` 镜像），
  审计文档里的「C 端未接 6 条」减 1。
- 因子数字只有一个来源：Go 包常量 → 接口 → 页面，不存在第二份表。
- 空库不再等于「无可披露」：开发库、教学演示、冷启动环境都能立刻看到真实生效的因子。

代价与约束：

- `dppPublic` 组多了一条路由，需注意该组只放**读**方法（写方法一律留在密钥组，
  见 ADR-032 的同类裁定）。
- 运营若要改 BUILTIN 口径，必须同时改 `domain/carbon/carbon.go` 的常量与披露文案，
  并升 `BuiltinStandardVersion`；单改数据库不会影响 BUILTIN 回退路径。
- 页面依赖 `source_url` 为 http(s)；运营填错协议时该链接不渲染（前端白名单），
  不会变成可点脚本。

## 6. 验证

- Go：`go test ./internal/domain/carbon ./internal/service -run 'Carbon|Methodolog|MergeBuiltin'`
  （含新增 `carbon_methodology_builtin_test.go` 三例：空库补齐字段完整 / 运营行优先不重复 /
  材质大小写容错）。
- 前端：`src/tests/CarbonMethod.test.js` 7 例（披露四要素上屏、因子 ≤0 不渲染、
  同源只讲一次、差异行各自带上下文、`javascript:` 不外链、空态、错误态可重试）。
- 实拍（390×844，headless CDP）：7 条因子与接口逐条一致（`factorMismatch: []`）、
  免责声明在因子表之前、`overflowX = 0`、无错误面板。
- 接口：`GET /api/v1/open/carbon/methodology` 免密钥 200，返回 7 条；
  `GET /api/v1/carbon/methodology` 无 Key 仍 401（密钥组语义未被削弱）。
