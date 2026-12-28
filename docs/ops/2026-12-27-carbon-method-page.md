# 碳核算口径页上线：C 端终于能自己核对「减碳 3.4 kg」

日期：2026-12-27
影响面：C 端新增 `/carbon-method` 页；`MyImpact` 新增入口；
后端新增免密钥只读路由 `GET /api/v1/open/carbon/methodology`

## 之前是什么样

- CO-5 方法学端点 `GET /api/v1/carbon/methodology` 要 `X-Api-Key`，C 端读不到 ——
  这条「公开披露」实际只有第三方集成方可用，被列入孤儿路由清单第 1 位。
- `carbon_coefficients` 表是空的；减排量实际按 `domain/carbon` 的 BUILTIN 表算
  （PET 3.06、HDPE 2.67 …）。对外「0 条口径」、对内按真实因子记账。
- `MyImpact` 页显示「减碳 X kg」，没有任何「怎么算的」入口。

## 现在是什么样

**后端**

- `dppPublic`（免密钥消费者组，仅 IP 限流 20/min）新增
  `GET /api/v1/open/carbon/methodology`，返回体与密钥组版本完全相同。
  该组只放读方法（同 ADR-032 的裁定）；写方法仍在密钥组。
- `CarbonService.ListMethodology` 合并 BUILTIN 表：库里配置的材质优先，
  未配置的用 `domain/carbon` 的 BUILTIN 因子补齐，并带
  `source_name / standard_version / source_url / boundary / uncertainty_note /
  effective_from=2025-01-01`。披露值与 `getCarbonFactor` 的回退值同源同包。
- 不确定度不编数字：BUILTIN 表未做量化评估，文案直说「未量化」。

**C 端**

- 新页 `/carbon-method`（免登录）：方法名 + 免责声明（在因子表之前）→
  统一核算口径（来源/边界/不确定度/生效期）→ 7 条材质因子 → 「为什么用简化法」。
- 同源事实只讲一次：7 条因子都来自 BUILTIN 时，边界与不确定度在顶部说一遍，
  卡片收成「材质 → 因子」单行；若运营给某个材质单独配了口径，该行自己带上下文。
- 因子数字只渲染接口值，不做改写；`source_url` 只放行 http(s)。
- `MyImpact` 在等价物下方加入口「碳减排怎么算的 ›」。

## 边界

- 页面不承诺「可交易碳资产」：免责声明与「为什么用简化法」两处都写明
  「不等同于 CCER」。
- 运营改因子有两条路径：改数据库（只影响已配置材质）或改 `domain/carbon` 常量
  （影响 BUILTIN 回退与披露）。后者需同时升 `BuiltinStandardVersion`。
- 7 条因子的单位在每行重复显示（`kgCO₂e/kg`），未合并到表头 —— 移动端滚动时
  脱离表头会让数字失去单位。

## 验证

- `go test ./internal/domain/carbon ./internal/service -run 'Carbon|Methodolog|MergeBuiltin'`：ok
- `go build ./...`：ok
- C 端 `npx vitest run`：74 文件 842 例全过（新增 `CarbonMethod.test.js` 7 例）
- `npm run build`：通过；`check_first_screen_budget` 首屏 518.6KB / 187.2KB gzip（预算 560/200）
- 18 条 `node scripts/check_*.mjs`：全 PASS（含 i18n 缺键 0、路由可达性）
- 接口实测：`/api/v1/open/carbon/methodology` 免密钥 200、返回 7 条；
  `/api/v1/carbon/methodology` 无 Key 仍 401
- 实拍（390×844，headless CDP）：`itemCount=7`、`factorMismatch=[]`、
  免责声明先于因子表、`overflowX=0`
