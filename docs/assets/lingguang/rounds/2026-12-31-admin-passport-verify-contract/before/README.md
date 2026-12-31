# before

本轮为后台「批次护照校验抽屉」前后端契约对齐，无页面视觉美化改动，未实拍截图（后台 dev 通道 5174 渲染复核列入挂起）。

## 改动前源码事实

- 后台视图 `frontend-mini-component/src/views/PassportListView.vue` 校验抽屉按**嵌套形状**读响应：
  - `layerText(verifyResult.seal)` / `verifyResult.eidas` / `verifyResult.content`（后端无此嵌套对象）；
  - 规则列表 `verifyResult.rules`（后端字段名为 `conformance_errors`）；
  - 仅 `verifyResult.valid` 与 `verifyResult.signature?.state` 与后端对齐。
- 后端 `VerifyDPP`（`backend/internal/handler/batch_passport_handler.go` L506-530）下发**扁平形状**：
  `dpp / seal_valid / seal_algo / eidas_valid / eidas_status / content_valid / conformance_status / conformance_errors / signature?.state / valid`。
- 后果：`layerText(undefined)` 兜底「未返回」info 色，印章 / eIDAS / 内容三层结论恒显「未返回」；规则列表因 `rules` 为空不渲染。
- 类型接口 `src/api/passport.ts` 的 `PassportVerifyResult` 同样按错误嵌套形状声明（`seal/eidas/content/rules` + `VerifyLayer`）。
- 消费者侧参照：C 端 `DPPScan.vue` 正确读取扁平字段 `seal_valid / eidas_valid / content_valid / eidas_status / signature_state / dpp`，证明扁平是真实契约、后台视图为分叉侧。
- 后端 dppval 规则 `message` 为英文诊断文案（`missing required field %q` / `field %q is not numeric` …），当前因字段名不匹配未上屏；若仅改字段名直显 `message`，会把英文诊断漏到中文后台。

对照源码见 `../reference/lingguang-review.txt`。
