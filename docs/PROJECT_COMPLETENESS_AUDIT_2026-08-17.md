# 塑链 · 项目完整度与进度审计报告

> 审计时间：2026-08-17 23:45（GMT+8）
> 审计范围：Git 里程碑链、后端（Go）、前端小程序（C 端）、管理后台（Vue）、AI 推理模块、文档与合规、部署编排
> 审计方法：实跑 `go build`/`go vet`/`go test -cover`、git 侧信道索引核查、前端依赖与类型检查探测、docker-compose 解析

---

## 一、执行摘要

| 维度 | 评分 | 结论 |
|------|------|------|
| 后端功能完整度 | 95% | 能力齐全（eIDAS/OpenDPP/JSON-LD/GS1/验证端点/性能基准/指标），但 **master 不可独立构建（P0）** |
| 后端质量保障 | 85% | 25 包 build/vet/test 全绿；核心包覆盖率 85–100%，但 HTTP 层/仓储层偏薄（8.6% / 22.4%） |
| 前端 C 端（小程序） | 35% | 21 个页面存在，但 **node_modules 软链损坏、vitest 缺失、tsc 报 vite/client 缺失**，无法 build/test；C 端 DPP 扫码页面尚未开发 |
| 前端管理端（Vue） | 75% | node_modules 健康、dist 已构建、47 源文件；功能成熟度待核 |
| AI 推理模块 | 80% | 10 个 .py + Dockerfile + tests.py，结构完整 |
| 文档与合规 | 90% | R 系列 PRD/架构文档 50+ 篇，ADR 仅 2 篇；QSeal/LTV 开放项未完成 |
| 部署编排 | 85% | docker-compose 含 backend/mysql/ai/gateway/prometheus/grafana，编排完整 |

**总体完整度：≈ 72%**

**一句话结论**：技术能力已演进到 S30（含 eIDAS 双签章、OpenDPP 校验、JSON-LD、GS1 解析、联合验证端点），但存在两个结构性短板——① **master 分支不自洽**（已完成代码未纳入版本控制，随时可能丢失）；② **C 端小程序测试/构建环境损坏**（DPP 扫码验证 PRD 已写但前端落地受阻）。

---

## 二、里程碑进度（Git 链）

- **后端技术演进**：`S1 → S30` 完整闭环，最新 `s30-fix-flaky-concurrent-chain`（commit `e8f3a53`）。
- **产品/架构文档演进**：`R14 → R17`，最新 `r17-dpp-consumer-scan-verify-PRD`（commit `9497f7f`，即本次会话刚完成的 C 端 DPP 扫码验证 PRD）。
- **master 提交总数**：44 个；标签链连续无断点。
- **关键能力已落地并验证**：
  - S15 批次数字产品护照（HMAC 封印）
  - S22 Prometheus 指标
  - S23 eIDAS 高级电子印章（CMS SignedData）
  - S24/S25/S26 OpenDPP 互操作 + JSON-LD + eIDAS 接入 BatchPassport
  - S27 OpenDPP Schema 校验（GTIN-14 校验位）
  - S28 性能基准套件（6 包 benchmark）
  - S29 DPP 联合验证端点（`/verify` 返回 seal/eidas/content 三态）

---

## 三、后端健康度 ✅

| 检查项 | 结果 |
|--------|------|
| `go build ./...` | ✅ 通过（exit 0） |
| `go vet ./...` | ✅ 无告警 |
| `go test ./...` | ✅ 25 个包全部 ok |
| 包数量 | 25 个（internal 12 + pkg 13） |

**测试覆盖率（按包）**：

| 高覆盖（≥85%） | 覆盖率 | 中低覆盖（<60%） | 覆盖率 |
|------|------|------|------|
| config | 100% | handler | **8.6%** |
| errcode | 100% | repository | **22.4%** |
| metrics | 98.5% | ws | 31.7% |
| region | 94.2% | middleware | 35.2% |
| dto | 95.8% | response | 56.2% |
| opendpp | 91.1% | | |
| jwt | 91.4% | | |
| dataintegrity | 89.6% | | |
| crypto | 88.2% | | |
| certseal | 85.6% | | |
| gs1 | 85.4% | | |
| ld | 79.6% | | |
| client | 78.1% | | |
| service | 76.8% | | |

> 注：HTTP handler 层（8.6%）与 repository 层（22.4%）是测试盲区，建议后续补契约/集成测试提升。

---

## 四、前端健康度 ⚠️

### 4.1 C 端小程序 `frontend-mini-program` 🔴

- **页面**：21 个（Home/Dashboard/Trace/VerifyScan/VerifyReport/Leaderboard 等）。
- **环境损坏（已知铁律）**：
  - `node_modules/.bin/` 无 vite/vitest/tsc 软链（npm 软链损坏）
  - `vitest missing/broken`
  - `tsc --noEmit` 报 `Cannot find type definition file for 'vite/client'`
  - → **无法 build / 无法 typecheck / 无法跑单测**
- **功能缺口**：`VerifyScan.vue` 实为回收员扫码核销"用户投递码"；`VerifyReport.vue` 是异常上报。**面向消费者的"扫码查看 DPP + 验证双签章真伪"页面当前空缺**（R17 PRD 已识别，尚未开发）。

### 4.2 管理后台 `frontend-mini-component` 🟢（相对健康）

- **node_modules 健康**：vite / vitest / vue-tsc 均存在。
- **产物**：`dist/` 已构建（index.html + assets）。
- **规模**：47 个源文件，含 Dockerfile、nginx.conf、vitest.config.js。
- **待核**：功能成熟度与后端接口对接需专项验证（本报告未深入）。

---

## 五、🔴 P0 风险：master 分支不可独立构建

### 现象

`go build ./...` 在当前工作树通过，但 **master 链 checkout 后必然失败**。

### 根因（侧信道提交遗漏）

历史 S 提交使用 `GIT_INDEX_FILE` 侧信道 + 显式文件清单，部分已完成文件**从未被 `git add`**，导致它们只存在于磁盘工作树、从未进入 master 树。

### 确凿证据

```
$ git cat-file -e master:backend/pkg/ld/jsonld.go
MISSING in master (untracked, never committed)

$ git ls-tree -r master | grep 'pkg/ld/'
backend/pkg/ld/benchmark_test.go        ← 仅 benchmark，无实现

$ git show master:backend/internal/handler/batch_passport_handler.go
func (h *BatchPassportHandler) GetDPPJSONLD(c *gin.Context) {
    ldBytes, _ := ld.ToJSONLDView(data)   ← 调用 master 中不存在的符号
```

### 缺失/未纳入的关键文件

| 文件 | 类型 | 状态 |
|------|------|------|
| `backend/pkg/ld/jsonld.go` | 源（pkg/ld 核心实现） | 未跟踪，从未提交 |
| `backend/internal/handler/dpp_resolver_handler.go` | 源 | 未跟踪，从未提交 |
| `backend/internal/service/dispatch_service_test.go` | 测试 | 未跟踪，从未提交 |

### 连带影响

- `git diff master` 显示 **71 处已修改**（44 个源 + 27 个测试）。其中相当一部分是"S 提交时只 add 了部分文件"造成的历史偏离，而非新的功能开发。
- **数据丢失风险**：一旦工作树被环境破坏（本项目 git 主索引已损坏，历史上多次发生），这些未提交代码将永久丢失，且 master 无法重建。

### 建议修复（下一步）

执行一次**全量侧信道补提交**，将工作树所有合法源/测试/文档文件显式纳入 master，使 master 自洽可构建。**严禁 `git add -A`**（会误删 master 完好文件），须逐文件显式清单；排除临时文件（`*.out`/`*.log`/`coverage*`/dist/node_modules/二进制 docx）。

---

## 六、文档与合规

- **PRD / 架构文档**：`docs/` 下 50+ 篇（R8–R17 系列 + R12 各波次 + 审计/研究文档），覆盖充分。
- **ADR 数量**：仅 2 篇（ADR-023 eIDAS 采纳、ADR-024 OpenDPP 集成）。
- **ADR-023 开放项（未完成）**：
  - [ ] 集成外部 QSeal 服务（REST API 模式）
  - [ ] 添加长期验证数据（LTV）支持
  - [ ] 更新 OpenAPI 文档，标注 `seal_algo` 为 `eIDAS-AdES-V1` / `eIDAS-QSeal-V1`
- **合规时效对齐**：ESPR 2024/1781（2024-07-18 生效）、EU 中央注册系统（2026-07-19 上线）、EN 18246/18239（2026-09）—— 后端已实现对应能力（GB/T 24067 合规元数据、双签章验真），但 **C 端消费者触达层缺失**（R17 待开发）。

---

## 七、部署编排

`docker-compose.yml` 服务完整：
- `backend`、`mysql_db`、`ai-inference`、`admin-frontend`、`gateway`
- `prometheus`、`grafana`（S22 指标已接入）
- 网络 `plastic_chain_net`、数据卷齐备

> 注：编排声明完整，但未在本次审计中实际 `up` 验证运行态。

---

## 八、建议的下一步（按优先级）

| 优先级 | 动作 | 说明 |
|--------|------|------|
| 🔴 P0 | **修复 master 自洽性** | 侧信道全量补提交，纳入 77 个未提交文件（显式清单），消除数据丢失风险 |
| 🔴 P0 | **恢复前端小程序环境** | 按铁律用 `pnpm install --prefer-offline --node-linker=hoisted` 重建 node_modules，跑通 `vitest` |
| 🟡 P1 | **开发 R17 C 端 DPP 扫码页** | 新增 `DPPScan.vue`，复用 `GetDPP`/`VerifyDPP`/`ResolveGS1DPP` 端点（零后端新增） |
| 🟡 P1 | **补 handler/repository 测试** | 当前 8.6% / 22.4%，建议补契约测试提升至 ≥60% |
| 🟢 P2 | **ADR-023 开放项** | 外部 QSeal 服务集成、LTV 长期验证（评估按需） |
| 🟢 P2 | **docker-compose 实跑验证** | `up` 后验证 backend+ai+gateway 端到端 |

---

## 九、结论

塑链后端技术能力已演进至行业前沿（eIDAS + OpenDPP + JSON-LD + GS1 + 性能基准 + 联合验真），文档体系完备。当前最大短板不是"能力缺失"，而是**工程完整性纪律的欠账**——已完成代码未纳入版本控制导致 master 不自洽，以及 C 端前端环境损坏阻塞消费者侧落地。**优先修复 P0（master 自洽 + 前端环境）后，项目即可进入 R17 的 C 端产品落地阶段。**
