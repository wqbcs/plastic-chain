# ADR-023: eIDAS 高级电子印章集成

## 状态：已接受
## 日期：2026-08-17
## 主题：为 BatchPassport 添加 eIDAS 高级电子印章支持

---

## 上下文

EU Digital Product Passport (DPP) 法规要求产品在进入欧盟市场时必须携带数字护照。
eIDAS 条例（Regulation (EU) No 910/2014）规定了电子印章的法律框架，要求：

1. **数据完整性**：签署后任何篡改可检测
2. **来源认证**：印章创建者的法律实体身份
3. **不可否认性**：创建者事后无法否认签署行为

现有实现（`pkg/certseal`）使用 HMAC-SHA256 提供 #1 和 #3，但缺少 #2——印章与法律实体的绑定。
eIDAS 的解决方案是基于 PKI 证书的高级/合格电子印章。

---

## 决策

引入 `pkg/eidas` 包，实现 eIDAS Advanced Electronic Seal（AdES）格式：

- **签名算法**：RSA-PKCS#1 v1.5 + SHA-256（兼容主流 eIDAS 验证工具）
- **数据结构**：简化版 CMS SignedData（RFC 5652），存储签名、哈希、证书 DER
- **密钥管理**：支持多密钥轮换（每个 Manager 有唯一 keyID 和证书）
- **降级策略**：未配置 eIDAS 密钥时，回退到现有 HMAC 密封

---

## 后果

### 正面
- DPP 满足 eIDAS 法律要求，可进入欧盟市场
- 支持密钥轮换，符合企业级安全要求
- 测试覆盖：8 个单元测试验证密封、验证、篡改检测、密钥轮换

### 负面
- 生产环境需要外部 QSeal 服务（本实现为测试/开发模式）
- 简化版 CMS 结构，不完全符合 RFC 5652

### 开放问题
- [ ] 集成外部 QSeal 服务（REST API 模式）
- [ ] 添加长期验证数据（LTV）支持
- [ ] 集成 EU Trusted List 验证

---

## 测试

```bash
cd backend && go test ./pkg/eidas/... -v
```

输出：
```
=== RUN   TestNewTestManager
--- PASS: TestNewTestManager (0.04s)
=== RUN   TestSealAndVerify
--- PASS: TestSealAndVerify (0.05s)
=== RUN   TestVerifyTamperedInput
--- PASS: TestVerifyTamperedInput (0.02s)
=== RUN   TestVerifyTamperedSeal
--- PASS: TestVerifyTamperedSeal (0.07s)
=== RUN   TestNewManagerWithPEM
--- PASS: TestNewManagerWithPEM (0.02s)
=== RUN   TestSealDisabledManager
--- PASS: TestSealDisabledManager (0.00s)
=== RUN   TestVerifyDisabledManager
--- PASS: TestVerifyDisabledManager (0.00s)
=== RUN   TestKeyRotation
--- PASS: TestKeyRotation (2.00s)
```

---

## 后续步骤

1. 在 `batch_passport_service.go` 中集成 eIDAS 密封
2. 添加环境变量支持（`EIDAS_ENABLED`, `EIDAS_CERT_PATH`, `EIDAS_KEY_PATH`）
3. 更新 OpenAPI 文档，标注 seal_algo 为 `eIDAS-AdES-V1` 或 `eIDAS-QSeal-V1`
4. 添加契约测试验证 eIDAS 密封的完整性
