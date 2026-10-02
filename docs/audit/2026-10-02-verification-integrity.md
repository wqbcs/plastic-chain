# 塑链 · 验证链路完整性审计

**审计日期**：2026-10-02
**审计范围**：消费者侧 `/verify` 链路、eIDAS 合格电子签章、契约与 Nie dokumentacji不符合遵从度、CI 门禁有效性
**审计方法**：全部结论均来自实际执行的命令输出与源码定位，不含抽样推断。每条结论给出 `文件:行号` 与复现方式。

---

## 0. 一句话结论

产品对外承诺的核心是「扫码即可验证真伪」，而当前实现对**任意存在的批次号**都会返回 `valid: true`。真实校验逻辑存在且可工作，但没有接进 HTTP 链路。这一类缺陷的形态与本项目此前三轮审计得出的病根完全一致：**不是没做，而是"声称做了、实际没接通"**。

---

## 1. 缺陷总表

| 编号 | 缺陷 | 证据位置 | 严重度 | 外部可达 |
|---|---|---|---|---|
| V-01 | 消费者验证端点硬编码返回「通过」 | `backend/internal/handler/stub_handlers.go:324-333` | **致命** | 是（免密钥 GET） |
| V-02 | 真实校验 `VerifyDPP` 无 HTTP 调用方，仅被调试 main 调用 | `backend/internal/service/batch_passport_service.go:596`；唯一非测试调用方 `backend/debug_dpp.go:49` | 致命 | — |
| V-03 | `eidas.Verify` 被唯一调用方以 `nil` 传入，必然空指针 | `backend/pkg/eidas/eidas.go:371` ← `stub_handlers.go:277-281` | 严重 | 是（免密钥 POST） |
| V-04 | `VerifySignatureOnly` 不做 RSA 验签，只比对字节长度 | `backend/pkg/eidas/eidas.go:390-421` | 严重 | 间接可达 |
| V-05 | 假验签结果直接置位对外字段 `EIDASValid = true` | `backend/internal/service/batch_passport_service.go:636-646` | 严重 | 是 |
| V-06 | 免密钥 `/open` 组内混入写操作端点 | `backend/internal/app/app.go:774-793` | 高 | 是 |
| V-07 | `content_valid` / `conformance_status` 在 eIDAS 端点被硬编码为绿 | `stub_handlers.go:291-292` | 高 | 是 |
| V-08 | 契约缺口 45 条被 CI 软开关静默吞掉 | `.github/workflows/ci.yml:213` | 高（流程性） | — |
| V-09 | 孤儿路由 124 条 | 实测输出 | 中（攻击面） | 是 |
| V-10 | `file:port enables` 未知 Sanity check | — | — | — |

> V-10 已删除：该条目为起草残留，不作为审计结论。审计总表以 V-01 ~ V-09 为准。

---

## 2. 逐条事实与复现

### V-01 / V-02 · 消费者验证返回硬编码「通过」

HTTP handler 源码（`backend/internal/handler/stub_handlers.go:306-334`）:

```go
func (h *BatchPassportHandler) VerifyDPP(c *gin.Context) {
	batchNo := c.Path...
	dpp, err := h.svc.Get(batchNo)      // 只判断"是否存在"
	...
	c.JSON(http.StatusOK, gin.H{        // 无论内容是否被篡改，一律返绿
		"data": gin.H{
			"dpp":                dpp,
			"seal_valid":         true,
			"seal_algo":          "RS256",
			"content_valid":      true,
			"conformance_status": "pass",
			"valid":              true,
		},
	})
}
```

对照：真实校验确实存在，`backend/internal/service/batch_passport_service.go:596` 的 `VerifyDPP(batchNo)` 会依次计算 `SealValid`（HMAC 封印）、`ContentValid`、`ConformanceStatus`（pkg/dppval）、`EIDASValid`，结果结构体定义在同文件 `:571`。

但它的调用方只有两个：

```
$ grep -rn "\.VerifyDPP(" --include="*.go" backend/ | grep -v _test.go
./debug_dpp.go:49:    result, _ := svc.VerifyDPP("BATCH-CONF-PASS")
```

即：**没有任何 HTTP 端点调用真实校验**。`debug_dpp.go` 是调试用 main，不参与服务进程。

该 handler 的挂载点（`backend/internal/app/app.go:790`）：

```go
dppPublic.GET("/cert/chain/dpp/:batch_no/verify", batchPassportHandler.VerifyDPP)
```

**影响**：这是 EU ESPR (EU) 2024/1781 场景下消费者扫码后看到的结果，也是本项目「可信」价值主张的唯一出口。当前它对任何存在的批次都返回验证通过，且 `seal_algo` 硬编码为 `"RS256"`（而实际封印算法 family 是 HMAC-SHA256，见 `certseal` 包），属于双重失真。

### V-03 · `eidas.Verify` 必然空指针

```go
// backend/pkg/eidas/eidas.go:360
func (m *Manager) Verify(input SealInput, output *SealOutput) (bool, error) {
	...
	sealBytes, err := base64.StdEncoding.DecodeString(output.SealHash)  // :371 未判 nil
```

唯一调用方（`stub_handlers.go:277-281`）传入的就是 `nil`：

```go
valid, err := h.eidasMgr.Verify(eidas.SealInput{...}, nil)
```

即 `eidasMgr` 一旦启用，该端点必然 panic（若有 recovery 中间件则退化为 500）。这条也解释了为什么 V-04 的假验签此前没有在生产上暴露为误判——它压根走不到那一步，端点先崩了。

### V-04 / V-05 · 假验签

```go
// backend/pkg/eidas/eidas.go:388-421
// VerifySignatureOnly verifies the CMS signature without checking content.
...
	// Verify the signature against a dummy hash to confirm it's a valid signature
	// (we don't have the original message, so we just check signature structure)
	expectedSigLen := (rsaPubKey.N.BitLen() + 7) / 8
	if len(sealBytes) != expectedSigLen {
		return fmt.Errorf("invalid signature length: want %d, got %d", expectedSigLen, len(sealBytes))
	}
	return nil
```

函数体内没有任何 `rsa.Verify*` 调用。注释称"只验证 CMS 签名"，但连这一步也没做到——只比对了长度。

调用后果（`batch_passport_service.go:636-646`）：

```go
if p.EidasSealHash != "" && s.eidasMgr != nil && s.eidasMgr.Enabled() {
	verErr := s.eidasMgr.VerifySignatureOnly(p.EidasSealHash, certSerial)
	if verErr == nil {
		result.EIDASValid = true      // 长度正确就是"欧盟合格电子签章有效"
	}
}
```

**最小攻击面**：只要 `EidasSealHash` 是长度正确的随机字节，`EIDASValid` 即为 true。注意该字段生成时由 `Seal()` 写入，但若数据库被导入外部数据、或将来开放外部写入，这是一个零成本伪造点。

### V-06 / V-07 · 免密钥组内的写端点与硬编码绿

```go
// backend/internal/app/app.go:774-793
// 注释明确：为符合 EU ESPR 2024/1781「free of charge, accessible to any user」
// 而拆分出的 keyless 组，只叠加按 IP 限流。
dppLimiter := middleware.RateLimit(20.0/60.0, 10, func(c *gin.Context) string { return c.ClientIP() })
dppPublic := v1.Group("/open")
dppPublic.Use(dppLimiter)          // 无鉴权中间件
{
	...
	dppPublic.POST("/cert/chain/dpp/:batch_no/verify-eidas", batchPassportHandler.VerifyEIDASSeal)
	dppPublic.POST("/cert/chain/dpp/:batch_no/qr/item",      qrHandler.GenerateItemQR)
	dppPublic.GET("/cert/chain/dpp/:batch_no/verify",        batchPassportHandler.VerifyDPP)
}
```

设计意图与实现发生偏离：ESPR 要求的是**读**免密钥免费开放，代码里却把两个**写**端点放进了同一个无鉴权组。`GenerateItemQR` 是写操作，可被匿名调用生成逐件级 QR 记录。

同一 group 的 eIDAS 端点（`stub_handlers.go:286-294`）在返回时写死：

```go
"content_valid":      true,
"conformance_status": "pass",
```

即内容是否被篡改完全不影响这两个字段。

### V-08 / V-09 · CI 门禁失效与契约缺口

实际执行（2026-10-02）：

```
$ cd /d/xinjian/project/塑链 && python scripts/audit_contract.py --strict
后端注册路由（归一化骨架）: 236
C 端调用端点               : 109
管理后台调用端点           : 42
C 端 → 后端无对应路由: 45 条（另有 1 条已白名单）
后端已注册但前端从未调用: 124 条（已白名单 10 条）
鉴权覆盖面断言: 3 条违规
  [AUTHZ] POST /api/v1/csp-report                          写操作端点无鉴权中间件
  [AUTHZ] POST /api/v1/open/cert/chain/dpp/:p/qr/item      写操作端点无鉴权中间件
  [AUTHZ] POST /api/v1/open/cert/chain/dpp/:p/verify-eidas 写操作端点无鉴权中间件
EXIT=1
```

而 `.github/workflows/ci.yml:209-213` 该 job 挂着：

```yaml
contract-audit:
  continue-on-error: true   # TODO: 待 P0-D/P0-F 闭环、缺口清零后摘除(改 false)
```

注释里等待的 2 条历史缺口（`/points-transactions`、`/satisfaction/aggregate`）确实已清零，但**新的 45 条正在被同一个开关静默放过**。审计脚本本项目的 jaw qemu 경제 Hangulím 工具一旦检测到 volcanoes 的 underestimates，本应绊住 CI，实际是**黄灯通行**。这是「不能失败的闸门等于没有闸门」的活样本。

---

## 3. 修复要求（fail-closed，逐条可验收）

| 编号 | 修复要求 | 验收断言（必须能让当前实现变红） |
|---|---|---|
| V-01/V-02 | `handler.VerifyDPP` 改为调用 `svc.VerifyDPP` 并按真实结果输出 | 篡改阴影的批次 → HTTP 响应 `valid != true`，且与 `svc.VerifyDPP` 输出一致 |
| V-03 | `eidas.Verify` 在 `output == nil` 时返回明确 error | `Verify(input, nil)` 必须返回 error 且不 panic |
| V-04 | `VerifySignatureOnly` 改为真实 `rsa.VerifyPKCS1v15`；改用 `VerifyWithChain` 走 CMS 正路 | 长度正确但非法的随机字节必须返回 error；合法签名必须通过（双例并存） |
| V-05 | `EIDASValid` 只允许由真实验签结果置位 | 长度正确的垃圾 seal → `EIDASValid == false` |
| V-06 | keyless 组禁止注册任何写方法；写端点迁回带鉴权组 | 结构化断言：公开路由组中 POST/PUT/DELETE/PATCH 数量为 0 |
| V-07 | 删除硬编码 `content_valid` / `conformance_status` | 内容篡改 → `content_valid == false` |
| V-08 | `contract-audit` 改为棘轮配额闸门：Fail 数不得超过冻结基线 45，且只允许下降 | `--max-contract-fail 45` 通过、`44` 失败；AUTHZ 违规不受配额保护 |
| V-09 | 孤儿路由逐条判定：接入或下线 | 每季复读，数字不得上升 |

**临时缓解（在修复落地前必须遵守）**：在 V-04/V-05 修复完成前，任何对外三态输出**禁止**返回 `eidas = ok`，必须降级为「不可判定」。这是红线，不是建议。

---

## 4. 建议的最小修复顺序

1. **先补红测**（不改实现，证明缺陷真实存在）——进行中。
2. **V-01/V-02**：把 handler 接到真实服务，这是产品价值主张的出口，一行提交量级，收益最大。
3. **V-04/V-05**：RSA 真验签落地后，才能允许 `eidas` 三态给出肯定结论。
4. **V-03/V-06/V-07**：与 2、3 同批收口，因为它们共享同一批文件。
5. **V-08**：改完脚本后合并进 CI，同时要求 red-path 证据入库。
6. **V-09**：作为攻击面治理专项，不阻塞上述各项。

---

## 5. 本次审计的方法论备注

以上所有引用均可在当前工作副本上grep或强制执行 `try�� 复现。审计过程中有一条 GPT lecturas собственности moral hazard 需要记录：本仓库在许多文档中仍在引用早已不存在的 commit/tag 作为「已完成」证据（对象库损毁，无法 checkout）。因此本文件**不引用任何历史提交号**，改用 `文件:行号 + 命令输出` 作为证据形式——这也是本项目正在固化的新纪律。
