# after

本轮为校验抽屉字段契约对齐，无视觉美化改动，未生成 after 截图；后台真实渲染截图复核待 dev 通道（5174）恢复后补。

## 改动后

- 抽屉三行层结论改读扁平字段：
  - 印章：`layerText({ valid: verifyResult.seal_valid })`；
  - eIDAS：`layerText({ valid: verifyResult.eidas_valid, status: verifyResult.eidas_status })`；
  - 内容一致性：`layerText({ valid: verifyResult.content_valid })`。
- 规则列表改绑 `conformance_errors`；新增 `ruleLabel(rule)` 只展示稳定层与规则 ID 码 `[layer] id`，**不直显后端英文诊断 message**。
- `layerText` 由旧嵌套 `{state,result}` 重构为扁平 `{valid,status}` 契约：
  - `valid===true` → 通过 success；`valid===undefined` → 未返回 info；
  - `valid===false` + `absent` → 未应用 warning；`indeterminate` → 不可验 warning（不归绿、不当失败标红）；其余 → 不通过 danger。
- `api/passport.ts` 类型接口同步为扁平字段；旧 `VerifyLayer` 嵌套类型移除。
- 回归测试：`layerText` 扁平契约 + eIDAS absent/indeterminate 不归绿、不标红；`ruleLabel` 英文 message 不进标签、缺字段回退占位码。

## 门禁

- `vue-tsc --noEmit -p tsconfig.json`：0 错误。
- `vitest run` 聚焦 `passport.test.js` 15/15；全量套件仅一例 envelope 契约在并行负载下饥饿超时，隔离单跑 26/26 通过（环境抖动，非本次改动）。
- `vite build`：构建通过，`PassportListView` chunk 正常产出。

详见 `../验收记录.md`。
