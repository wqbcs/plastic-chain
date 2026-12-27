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
| AC-6 | 首屏 P95 ≤ 1.5s（弱网 4G 模拟） | ❌ **实测不达标** | `node tools/measure-first-screen.mjs --url=http://127.0.0.1:8112/ --runs=5`（无头 Chrome 直连 CDP，注入 RTT 150ms / 1.6Mbps / 禁缓存）：挂载 **P95 ≈ 2809ms**、FCP P95 ≈ 3200ms，超预算 1309ms | 首屏 9 个文件共 501.9KB raw / **183.0KB gzip**，1.6Mbps ≈ 200KB/s → 纯传输下限就 ~0.92s，加 RTT 与解析约 2.8s。达标需要架构级手段（骨架屏内联 / 预渲染 / 首屏 JS 压到 ~100KB gzip 以内），不是调样式能解决的 |
| AC-7 | 字段契约：C 端展示字段与 `BatchPassportView` 对应 | ✅ 通过 | `src/tests/DPPScan.test.js` 18 例（含「携带签名→展示算法/kid/公钥地址」「公钥地址必须是可打开的绝对地址」）；后端 `internal/contract_r12/dp_signatures_contract_test.go` | — |
| AC-8 | 无障碍：对比度 / 触控目标达标 | ⚠️ **部分达标（已实测）** | `node tools/measure-a11y.mjs --url=…`（无头 Chrome + CDP，真渲染后读 boundingClientRect 与 computed style；390×844 视口）：护照页 30→**0**、首页 7→**0**；地图页触控 24→15、商城对比 4、核验页输入框 3 仍在 | 修复已落地：Vant 二级/三级文字色（`--van-text-color-2/3`，#969799 白底仅 2.85:1 → #4e5969）、`--su-text-3`（#9AA69D→#565D66）、small 按钮 36→44px、Leaflet 缩放 30→44、点位热区 28→44（锚点不变）、引导「跳过」26×17→44×44、`#4caf50` 亮绿底白字（2.78:1）改主色深绿 |

## 因此

- **R17 实质完成 6/8**，AC-6（弱网时延实测不达标）与 AC-8（对比度/触控无断言）是欠账，不是「已完成」。

### AC-6 实测明细（2026-12-27）

```
条件：RTT 150ms / 1.6Mbps（慢 4G）/ 禁用缓存 / 5 次
第 1 次：挂载 2809ms   第 2 次：2767ms   第 3 次：2729ms
第 4 次：2724ms        第 5 次：2707ms
挂载 P95 ≈ 2809ms（预算 1500ms）   FCP P95 ≈ 3200ms
```

结论不是「再调一下」能解决的：首屏 183KB gzip 在 200KB/s 带宽下传输下限约 0.92s，
剩下的 1.9s 是往返与解析。要把 P95 压到 1.5s，可选项只有三条，都属架构改动：

1. 首屏骨架内联进 HTML（FCP 能降到 ~0.4s，但要在 HTML 里维护一份首屏文案副本，与单一来源冲突，需先解决同步机制）
2. 预渲染首屏（构建期出静态 HTML，成本在构建链）
3. 首屏 JS 从 183KB gzip 砍到 ~100KB（Vue runtime 42KB + Vant 71KB 是硬骨头，属于换技术栈级别）

在这三条里选哪条，是产品/架构决定，先记账，不擅自开工。

- 与 R17 无关但已落地的签名链路（`pkg/dppsig`、`dpp_signatures`、JWKS、跨实现门禁）来自 **ADR-032（提议，未接受）**。
  在 ADR-032 被正式接受前：**保留、不删、不再扩展**；对外口径依 README 的「提议」说明，不承诺「第三方可离线验证」。
- 接下来优先级：先补 AC-6 / AC-8 这两条欠账（它们是原始 PRD 写明的验收），再回到 V1.0 的 MVP 闭环真实性（真实库跑通、AI 确权链路、北极星可测量）。

### AC-8 修复前后（同一工具同一口径）

| 页面 | 修前（触控 / 对比） | 修后 |
|---|---|---|
| `/dpp-scan/SL2026PET001` | 0 / 30 | **0 / 0** |
| `/` | 1 / 6 | **0 / 0** |
| `/map-nearby` | 24 / 3 | 15 / 3（剩：材质筛选 chip 26px、Leaflet 版权链接、地图工具条已 44） |
| `/mall` | 0 / 4 | 0 / 4（剩：`points-required` 12px #999 类灰，2.22:1） |
| `/verifier` | 3 / 0 | 3 / 0（剩：输入框高 22px，需 44） |

工具的两条已知边界（写在这里，免得下次又怀疑数据）：
- **渐变底不判**：`background-image` 非 none 时跳过并计数，否则「白字压绿色渐变卡」会被算成 1.13:1 的假违规。
- **不覆盖 iframe 内部**，也不判读背景图上的文字。
