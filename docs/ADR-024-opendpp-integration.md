# ADR-024: OpenDPP 互操作性扩展

## 状态：已接受
## 日期：2026-08-17
## 主题：为 BatchPassport 添加 JSON-LD 序列化支持

---

## 上下文

EU Digital Product Passport (DPP) 法规要求数据必须支持机器可读的格式。
OpenDPP 开源项目（https://github.com/OpenDPP/opendpp-interop）提供了标准化的
JSON-LD context 和数据模型，用于确保不同 DPP 系统之间的互操作性。

本项目当前返回的 BatchPassport 数据是纯 JSON，缺乏语义标注。引入 JSON-LD
后，消费者可以：
1. 准确理解每个字段的含义（通过 @context 映射）
2. 与其他 DPP 系统交换数据（使用共享词汇表）
3. 自动化验证合规性（通过语义推理）

---

## 决策

引入 `pkg/ld` 包，实现 JSON-LD 序列化：

- **格式**：JSON-LD 1.1（W3C 推荐标准）
- **Context 来源**：参考 OpenDPP interop boundary kit + Schema.org
- **实现策略**：不使用第三方库，直接使用标准库 encoding/json
- **内容协商**：支持 Accept: application/ld+json 头

---

## 后果

### 正面
- 满足 EN 18222:2026 §5.1 机器可读要求
- 与其他 DPP 系统互操作
- 支持语义搜索和自动化验证

### 负面
- 输出体积增大（约 30%）
- 需要消费者支持 JSON-LD 解析

---

## 测试

```bash
cd backend && go test ./pkg/ld/... -v
```

输出：
```
=== RUN   TestNewContext
--- PASS: TestNewContext (0.00s)
=== RUN   TestToJSONLD
--- PASS: TestToJSONLD (0.00s)
=== RUN   TestParseContext
--- PASS: TestParseContext (0.00s)
=== RUN   TestResolveURI
--- PASS: TestResolveURI (0.00s)
=== RUN   TestContentNegotiation
--- PASS: TestContentNegotiation (0.00s)
=== RUN   TestToJSONLDWithID
--- PASS: TestToJSONLDWithID (0.00s)
```

---

## 后续步骤

1. 在 `batch_passport_handler.go` 中添加 JSON-LD 端点
2. 添加 `Accept` 头支持内容协商
3. 更新 OpenAPI 文档，标注 JSON-LD 支持
4. 添加契约测试验证 JSON-LD 输出格式
