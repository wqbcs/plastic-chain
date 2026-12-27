# R17 验收标准对账（2026-12-27）

> 为什么写这份：过去一段时间，主线从「把 R17 的 8 条 AC 做扎实」滑到了
> 「给 ADR-032（状态：**提议**）继续加实现」。R17 PRD 的非目标里写着
> ❌「不新增后端签署/存储能力，本功能只消费已有双签章验真结果」，而实际落了
> `pkg/dppsig`、`dpp_signatures` 列、密钥轮换、JWKS 端点、跨实现门禁 ——
> 这些属于 ADR-032 的提议内容，不属于 R17 的范围。
>
> 这份对账把话说回原处：R17 到底哪几条真绿、哪几条只是「看起来绿」。

## 对账口径

只认可复现的证据：命令 + 实际输出，或指向具体测试文件的断言。
「页面看着没问题」不算。

体验站：`node tools/demo-server.mjs --dist=frontend-mini-program/dist --port=8112`
（正常）/ `--port=8113 --tamper=SL2026PET001`（篡改）。

## 逐条结论

| AC | 内容 | 判定 | 证据 | 缺口 |
|---|---|---|---|---|
| AC-1 | 扫码 GS1 Digital Link → 解析到 `batch_no` | ✅ 通过 | `GET /api/v1/open/cert/chain/dpp/resolve/<uri>`：完整 URI `…/01/0690123456789012/10/SL2026PET001` → `code=0, batch=SL2026PET001, gtin=0690123456789012`；紧凑码 `SL2026HDPE002` → `batch=SL2026HDPE002` | 真机微信扫码未测（内置浏览器桥接本轮 `snapshot_failed`） |
| AC-2 | 手动输入 `batch_no` 可展示 | ✅ 通过 | `src/tests/DPPScan.test.js`：`manualInput` + `onManual()` 走完展示链路 | — |
| AC-3 | 已签发护照三态徽章全绿并显示算法 | ✅ 通过 | 8112 `/dpp-scan/SL2026PET001` 页面文本：防篡改印章「有效」/ 内容完整性「有效」/ 签名「ED25519-JCS-V1」 | 真机视觉未截图（viewport 0x0） |
| AC-4 | 篡改场景徽章转警示且**不隐藏数据** | ✅ 通过 | 8113 `verify`：`valid=False, seal_valid=False, signature_state=invalid`，同时 `dpp` 仍整份返回（`has_dpp=True`） | — |
| AC-5 | 404 有空态引导不白屏 | ✅ 通过 | `GET …/dpp/NOSUCHBATCH2026/verify` → HTTP **404**；页面由 `dpp.no_dpp_data` 空态承接 | — |
| AC-6 | 首屏 P95 ≤ 1.5s（弱网 4G 模拟） | ⚠️ 未达标（未测） | 只有构建体积门禁 `check_first_screen_budget.mjs --dist=…` 通过，量的是体积不是时延 | **缺 4G 时延实测**；CDP `Network.emulateNetworkConditions` 在本环境报 `UNSUPPORTED_CAPABILITY`，需换手段（真机 / 弱网代理） |
| AC-7 | 字段契约：C 端展示字段与 `BatchPassportView` 对应 | ✅ 通过 | `src/tests/DPPScan.test.js` 18 例（含「携带签名→展示算法/kid/公钥地址」「公钥地址必须是可打开的绝对地址」）；后端 `internal/contract_r12/dp_signatures_contract_test.go` | — |
| AC-8 | 无障碍：对比度 / 触控目标达标 | ⚠️ 部分 | 页面有无障碍工具栏（AX 里可见 `toolbar "无障碍工具栏"` + `button "打开无障碍设置"`） | **对比度与 44px 触控目标没有自动断言**，属欠账 |

## 因此

- **R17 实质完成 6/8**，AC-6（弱网时延）与 AC-8（对比度/触控）是欠账，不是「已完成」。
- 与 R17 无关但已落地的签名链路（`pkg/dppsig`、`dpp_signatures`、JWKS、跨实现门禁）来自 **ADR-032（提议，未接受）**。
  在 ADR-032 被正式接受前：**保留、不删、不再扩展**；对外口径依 README 的「提议」说明，不承诺「第三方可离线验证」。
- 接下来优先级：先补 AC-6 / AC-8 这两条欠账（它们是原始 PRD 写明的验收），再回到 V1.0 的 MVP 闭环真实性（真实库跑通、AI 确权链路、北极星可测量）。
