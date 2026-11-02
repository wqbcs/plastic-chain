# 项目完整度与进度检查

> 检查时间：2026-08-09 21:25 GMT+8
> 检查人：齐活林（Qi）· 交付总监
> 关联文档：`docs/R14-improvement-roadmap.md`、`.workbuddy/memory/MEMORY.md`

---

## 一、门禁状态

| 门禁 | 状态 | 详情 |
|------|------|------|
| 后端 build/vet | ✅ | 通过 |
| 后端 test | ❌ | 2 个 PoC 测试失败（SEC-6 P0 未修复） |
| C 端前端 test | ✅ | 200/200 全绿 |
| 后台前端 test | ✅ | 51/51 全绿 |
| 契约扫描器 | ⚠️ | 2 条契约缺口（P0-D/P0-F 待闭环） |

---

## 二、当前分支状态

**活跃分支**：`feat/r13-t7-api-ts`
**落后 master**：1 commit（`aa7345e fix(r13/t7): 修复 notification/verifier 误用 api.get/post`）
**未并入 master 的分支**：仅本分支

**未提交变更**：32 个文件
- 架构师批次：docker-compose.yml、backend/Dockerfile、app.go、config.go、CI 回归修复
- 工程师批次：T7 TS 迁移（C 端 9 个 api/*.ts）
- QA 批次：5 个后台视图文件修复
- 主理人批次：2 个 PoC 测试 + 6 份审计文档

---

## 三、阻塞项（P0）

### SEC-6 P0-1：refreshRateKey 无请求体上限
- **位置**：`backend/internal/app/app.go:refreshRateKey()`
- **风险**：攻击者可发送 8 MiB 请求体，中间件完整读入内存后才返回 fallback，造成内存耗尽
- **合法载荷**：refresh_token 约 300 字节
- **修复**：`http.MaxBytesReader(c.Request, 4096)` 或 `io.LimitReader(c.Request.Body, 4096)`
- **PoC 测试**：`backend/internal/app/refreshratekey_bodylimit_poc_test.go`（故意写红）

### SEC-6 P0-2：Gin 未配置可信代理，限流器可被 XFF 头绕过
- **位置**：`backend/internal/app/app.go`（缺 `SetTrustedProxies` 调用）
- **风险**：`c.ClientIP()` 直接采信客户端 `X-Forwarded-For` 头，攻击者旋转伪造 IP 可完全绕过限流
- **PoC 实测**：50 次攻击 50 次通过（对照组 6 次拦 4 次）
- **修复**：`r.SetTrustedProxies([]string{"127.0.0.1", "::1"})` 或内网 CIDR 白名单
- **PoC 测试**：`backend/internal/middleware/ratelimit_bypass_poc_test.go`（故意写红）

---

## 四、测试覆盖缺口

| 包 | 测试文件 | 源文件 | 覆盖率 |
|----|---------|--------|--------|
| `pkg/jwt` | 0 | 1 | **0%** |
| `pkg/crypto` | 0 | 2 | **0%** |
| `internal/handler` | 2 | 26 | **5.5%** |

**建议补全范围**：
- `pkg/jwt`：GenerateAccessToken/RefreshToken 签发与解析、Claims 校验、JTI 唯一性
- `pkg/crypto`：AES-256-GCM 加解密、MaskPhone/MaskStudentID/MaskName/MaskAddress 脱敏
- `internal/handler`：auth_handler（register/login/wechat-login/refresh）、recycling_handler（submit/verify）、team_handler（排行榜聚合）

---

## 五、R14 路线图 P0 清单（6 条）

| ID | 需求 | 描述 | 状态 |
|----|------|------|------|
| UX-8 | 回收预估与规则展示 | 提交前展示预估积分/碳减排，拒绝理由结构化下发 | 未开始 |
| FE-11 | 积分流水明细 | GET /points/ledger，含符号金额/balance_after/碳流水字段 | 未开始 |
| CO-5 | 碳普惠对接 | 对接地方政府碳普惠平台 API | 未开始 |
| OP-6 | 性能监控加固 | pprof/metrics 生产环境收敛 | 未开始 |
| OP-5 | 错误处理完善 | 统一错误码 + 用户友好提示 | 未开始 |
| SP-6 | 赛事数据一键导出 | 一键生成挑战杯评审材料 | 未开始 |

**来源**：`docs/R14-improvement-roadmap.md`（许清楚，2026-08-03）

---

## 六、待迁移文件

### 后台 API 层（10 个 .js 文件）
```
frontend-mini-component/src/api/
├── admin.js
├── auth.js
├── carbon.js
├── contest.js
├── dispatch.js
├���─ index.js
├── notification.js
├── organization.js
├── processingShop.js
└── team.js
```

**协同建议**：与 FE-11 积分流水合并，统一 Envelope<T> 泛型契约类型系统防线。

---

## 七、下一步行动

### 立即执行（阻塞 master 合并）
1. **架构师**：修复 SEC-6 P0-1/P0-2，改绿 2 个 PoC 测试
2. **主理人**：验收后串行提交 feat/r13-t7-api-ts 并入 master，打 tag

### 下一轮推进
3. **QA 工程师**：补全 handler/jwt/crypto 测试到 80%
4. **工程师**：后台 API 层 TS 迁移（10 个 .js → .ts）
5. **产品经理**：R14 P0 需求细化（UX-8 / FE-11 / CO-5 / OP-6 / OP-5 / SP-6）
6. **主理人**：按 SOP 推进 R14 第一波（建议从 UX-8 或 FE-11 启动，用户痛点最明确）

---

## 八、方法论沉淀

### 「PoC 测试红蓝策略」
本轮首次使用「故意写红的 PoC 测试」作为安全漏洞的永久回归护栏：
- **红**：漏洞存在时测试失败（显式告警）
- **蓝**：漏洞修复后测试通过（永久防护）

相比传统「修复后删除 PoC」，红蓝策略确保同类漏洞不再逃逸。

### 「断言类检查自证纪律」
契约扫描器、鉴权断言器等机器化检查必须证明**不是恒真的**：
- 方法：临时移除白名单/注释规则 → 预期违规数增加
- 本次验证：移除 `/api/v1/auth/logout` 白名单 → 违规数 2→3

### 「端到端验证闸门」（R14 §1.5）
任何功能标记「已交付」前，必须满足：
1. 后端 handler+路由确已注册
2. 前端有真实调用方（非死函数/mock-only）
3. 契约路径与格式对齐
4. **一次真实贯通证明三者同时满足**

未提供第 4 项证据的功能，台账只能标「代码已合入（待连通验证）」。

---

**检查完成时间**：2026-08-09 21:25 GMT+8
**下次检查触发**：feat/r13-t7-api-ts 并入 master 后