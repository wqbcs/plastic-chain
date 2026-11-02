# 塑链 · 技术研发方案（Phase 1 · 全栈研发师）

> 文档类型：存量系统**技术侧审计 + 演进方案**（非从零设计）
> 产出角色：全栈研发师（fullstack-engineer）
> 依据规范：`skills/forge-orchestrator/references/tech-stack-architecture.md`（十章节模板）
> 工作区：`D:/xinjian/project/塑链`　实测盘点时刻：2026-10-02（复核 HEAD = `083cd3e`）
> 上游输入：团长实测基线 + 六项病灶；`docs/forge/phase1-scout.md`（选品洞察师）；`docs/forge/phase1-pm.md`（产品主理人）
> **本轮约束：未修改任何代码与配置文件，未执行任何 git 写操作（无 add / commit / push / reset）。**

---

## 0. 一致性声明与取证口径

### 0.1 与本轮并行队友的结论一致性

- **平台形态、三端组合、数据库选型一律不变更**（采纳 `phase1-pm.md §0.1`）：C 端小程序形态 `frontend-mini-program` + 后台 Web `frontend-mini-component` + Go/Gin 单体后端 + Python FastAPI/YOLOv8 AI 服务。
- **本方案不引入任何新 Web 框架、不更换语言、不引入中间件新组件（Redis/消息队列/K8s）**。所有建议均落在「替换自研轮子为同类标准库」「消除硬编码」「收紧分层边界」三条线上。
- **唯二「新增外部依赖」的建议**（`transparency-dev/merkle`、`tenacity`）属于**同类替身替换**，而非新增中间件；其中 merkle 替换涉及对外承诺（RFC 6962），已按规范在 §11 标为**待团长裁定的冲突点**，本方案不擅自执行。

### 0.2 取证口径（本轮全部结论的可信等级）

本方案所有事实分为三档，**逐条标注**，禁止混读：

| 标记 | 含义 | 取证方式 |
|------|------|----------|
| 【实测】 | 本轮由本人执行只读命令/读取源码得出，可复现 | `Read` / `Grep` / `git check-ignore --no-index` / GitHub REST API / 网页抓取 |
| 【推断】 | 基于文件结构、命名、依赖关系的合理推断，**未取得直接证据** | 目录特征 + 分层约定 |
| 【未核实】 | 联网核实失败（GitHub 匿名 API 限流），**不足以作为决策依据** | 明确空值 |

### 0.3 外部仓库核实方法（防止编造）

开源清单（§4）中每一项均通过以下任一方式取数，**数据快照时间 2026-10-02**：

```bash
curl -s "https://api.github.com/repos/<owner>/<repo>" \
  | python -c "import sys,json;d=json.load(sys.stdin);print(d['stargazers_count'],d['pushed_at'],(d.get('license') or {}).get('spdx_id'))"
```

凡返回 `Not Found` 者，**一律如实标注不存在**，不用近似仓库替代。本轮核实中已发现**团长按问卷给出的两个候选仓库并不存在**（见 §4.6），这是硬性纠偏，不得沿用。

---

## 1. 技术选型总表（端 × 层）

> 原则引自规范 §1：**先团队技能栈 → 再业务形态 → 最后性能榜单**。塑链当前组合已在这三条上自洽，因此本轮**总体不动**，只对个别"自研轮子"做同类替换。

| 端 / 层 | 现状【实测】 | 本轮结论 | 一句选择理由 |
|---------|-------------|---------|-------------|
| **后端语言** | Go，`go.mod` 声明 `go 1.27` | **保留** | 校园/中型并发场景，单二进制部署 + 强并发，团队已具备 179 源文件 / 5.1 万行测试资产，迁移成本远大于收益 |
| **后端框架** | `gin-gonic/gin v1.9.1` | **保留（待评估升级）** | 生态成熟、团队熟；v1.9.1 已非最新，安全 patch 需按季度跟随，但不升级主版本以免破坏 middleware 契约 |
| **ORM** | `gorm v1.30` + `gorm.io/driver/mysql` | **保留，收紧使用边界** | 团队已大规模使用；问题不在 ORM 而在 service 层绕过 repository 直接持有 `*gorm.DB`（见 §6.2） |
| **数据库** | MySQL 8（docker-compose `mysql_db`） | **保留** | 规范 §1.4：订单/用户/内容类默认选择；本项目为强一致台账型业务，不适用 MongoDB |
| **测试数据库** | `glebarez/sqlite`（纯 Go SQLite） | **保留** | 免 CGO、跨平台，适合单测；需确保**仅**出现在 `_test.go` 与测试 fixture 中，不得进生产装配路径 |
| **认证** | `golang-jwt/jwt/v5` + 自研 `pkg/jwt` 薄封装 | **保留封装，修缺陷** | 封装本身价值明确（access/refresh 分离、TTL 集中）；缺陷是"算法白名单常量声明但从未使用"（见 §5 TOP10-4） |
| **WS** | `gorilla/websocket v1.5.3` | **保留** | Gin 官方无内置 WS，此库为 Go 事实标准 |
| **监控** | `prometheus/client_golang v1.24.1` + Grafana | **保留为主，OTel 仅做演进候选** | 现状已满足 MVP 观测；引入 OTel 全栈属于**过度设计**（见 §4.5 取舍） |
| **Excel** | `xuri/excelize/v2 v2.11.0` | **保留** | 后端导出能力已具备，前端无需再引 SheetJS（避免双实现） |
| **AI 服务** | Python FastAPI + `ultralytics` YOLOv8 + Pydantic + uvicorn | **保留** | 规范 §1.3：AI 生态强的场景用 Python；FastAPI 自带 OpenAPI，与后端契约策略可统一 |
| **C 端前端** | Vue 3 + Vant + Pinia + vue-router + axios + ECharts + DOMPurify | **保留** | Vant 是小程序 H5/移动 Web 的事实标准 UI 库；DOMPurify 已覆盖富文本 XSS（规范 §9.4） |
| **后台前端** | Vue 3 + Element Plus + Pinia + ECharts | **保留** | 规范 §1.1：中文生态好、后台组件丰富，国内后台首选 |
| **前端测试** | Vitest + jsdom + @vue/test-utils | **保留** | 与 Vite 工具链同源，无需切 Jest |
| **部署形态** | docker-compose 7 服务 + Nginx 网关 | **保留（模块化单体）** | 规范 §2：日活万级以内**禁止**上微服务/K8s。本项目为校园/赛事场景，模块化单体是正确形态 |
| **CI** | GitHub Actions（`go-quality` / 双前端 / `docker-build` / `contract-audit --strict`） | **保留 + 加门禁** | 已有骨架，缺的是"防复发"类门禁（见 §9 P0-6） |

**架构模式判据（规范 §2）**：本项目 DAU 量级在校园/赛事范围，远低于"拆分微服务"的日活数十万判据，且团队规模小。**结论：维持「前后端分离模块化单体」**，演进走「模块化单体 → 按需拆出高负载模块（AI 推理已天然独立）」，**禁止 MVP 直接上微服务**。当前 AI 服务已是独立进程，属于"按负载差异拆出"的合理边界，不再扩大拆分面。

---

## 2. 系统架构说明

### 2.1 部署拓扑（现状【实测：docker-compose.yml 服务清单】）

```
[消费者小程序/H5]      [回收/运营人员]        [平台管理员/评委]
   C 端 Vue3+Vant        C 端同源            后台 Vue3+Element Plus
        │                    │                      │
        └────────── HTTPS ───┴──────────────────────┘
                             │
                    ┌────────▼────────┐
                    │  gateway (Nginx)│  静态资源托管 + 反向代理 + 限流兜底
                    └────────┬────────┘
                             │ /api/v1/*
                    ┌────────▼────────────────────────┐
                    │  backend (Go/Gin 模块化单体)     │
                    │  handler(28) → service(49)      │
                    │       → repository(33) → model  │
                    │  middleware / ws / metrics      │
                    └───┬───────────┬──────────┬──────┘
                        │           │          │
              ┌─────────▼──┐  ┌─────▼──────┐  ┌▼───────────────┐
              │ MySQL 8    │  │ ai-inference│  │ prometheus     │
              │ (主库+卷)  │  │ FastAPI+YOLO│  │ → grafana      │
              └────────────┘  └────────────┘  └────────────────┘
```

数据敏感视角的**服务数核对**：7 服务（`backend` / `mysql_db` / `ai-inference` / `admin-frontend` / `gateway` / `prometheus` / `grafana`）+ 4 数据卷（`mysql_data` / `grafana_data` / `prometheus_data` / `ai_logs`）。

### 2.2 核心请求链路（写操作代表链路：批次护照签发 + 印章上链）

```
客户端 POST /api/v1/... (携带 JWT)
  → gateway(Nginx)                : TLS 终止、请求体大小限制
  → middleware.TraceID()          : 注入链路 ID
  → middleware.Auth()             : pkg/jwt 校验 access token（HS256）
  → middleware.RateLimit(...)     : per-key 令牌桶（x/time/rate）
  → handler.XxxHandler.Create()   : 参数校验、DTO 转换
  → service.XxxService.Create()   : 业务规则 / 状态机
  → repository.XxxRepo.Create()   : GORM 持久化
  → pkg/certseal.ComputeSeal()    : HMAC-SHA256 印章 + 哈希链
  → pkg/certseal.Build(leafHashes): Merkle 根（**本方案标记为待替换，§3.1**）
  → pkg/eidas.Manager.Seal()      : RSA 签名（可选，含 RFC 3161 时戳）
  → response.{data,code,message}  : 统一响应
```

**当前链路的四个架构风险点**（均在 §6.2 展开）：① service 层直连 `*gorm.DB`；② Merkle 根算法非标准；③ AI 降级无机器可读标记；④ 无可机读 API 契约。

### 2.3 AI 识别链路与降级现状【实测】

```
C 端上传图片 → backend → POST ai-inference /detect
  → app/engine.py:   尝试加载 ultralytics YOLOv8
      ├─ 成功 → 真实推理结果
      └─ 失败(except Exception) → :48 "using mock model"
                                → :59 "using mock engine"
                                → :75 return self._mock_recognition(...)
                                → 返回**与真实结果同构的伪造 DetectionResult**
```
健康接口 `app/main.py:95` 返回 `status: "healthy" if is_loaded else "degraded"`，但**单次识别响应体中没有携带引擎来源标记**——这是 §3.5 要解决的问题根因。

---

## 3. 轮子审计（本轮核心）

> 判定原则（规范 §8）：**非业务核心能力一律第三方**。反向推论：**业务核心能力 + 已有成熟密码学标准实现者，自研即负债**。
> 结论口径：**每种情况给出"必须换 / 建议换 / 必须保留"三选一，不模棱两可。**

### 3.0 结论总表

| # | 自研模块 | 结论 | 一句话理由 | 迁移优先级 |
|---|---------|------|-----------|-----------|
| 1 | `pkg/certseal` Merkle 树/包含证明 | **必须换** | 对外宣称对齐 RFC 6962，但实现对 64 字符 hex 字符串做哈希、无域分离前缀、`treeSize` 参数语义落空；这是**密码学正确性**问题，不是风格问题 | P0 / Q1 |
| 2 | `pkg/eidas` CMS SignedData 组包 | **必须换（合并到已有依赖）** | 项目**已经**依赖 `digitorus/pkcs7`，但只用于验签，签名却用自研 ASN.1 结构——同一份规范两套实现，必然漂移 | P0 / Q1 |
| 3 | 限流（`internal/middleware/ratelimit.go`） | **必须保留** | 它本身就建立在标准库伴侣 `golang.org/x/time/rate` 之上，**没有重复造轮子**；真正的问题是硬编码阈值与 goroutine 泄漏，属修复不属替换 | 修复 P1 / Q1 |
| 4 | `pkg/jwt` 薄封装 | **必须保留**（修缺陷） | 已站在 `golang-jwt/jwt/v5` 之上，封装提供 access/refresh 隔离与 TTL 集中，有真实价值 | 修复 P1 / Q1 |
| 5 | `pkg/response` / `pkg/errcode` | **必须保留**（升为契约） | 属横切通信协议而非轮子，每个项目都需要；问题在于缺"单一真相源"，应反向由 OpenAPI 生成 | 演进 P2 / Q2-Q3 |

---

### 3.1 `pkg/certseal` Merkle —— **必须换**

**候选对比（全部为 GitHub REST API 实测，快照 2026-10-02）**

| 候选 | 仓库 | Stars | 最近推送 | 许可证 | 关键能力 |
|------|------|-------|---------|--------|---------|
| A | `github.com/transparency-dev/merkle` | 41 | 2026-09-28 | Apache-2.0 | `rfc6962`（严格 RFC 6962 哈希）/`proof`（包含与一致性证明）/`compact`（增量追加）；**自带 JSON 测试向量**（`cmd/proofgen` + `testdata/`） |
| B | `golang.org/x/mod` 下的 `sumdb/tlog` | 父仓库 210 | 2026-09-08 | BSD-3-Clause | Go 模块校验数据库生产实现，API 面向 tile 化日志，抽象层次偏高 |
| C | `github.com/google/trillian` | 【未核实】API 限流 | 【未核实】 | 【未核实】 | 完整 CT 日志服务（含存储/API），重量级 |
| D | 现状自研 (`backend/pkg/certseal/merkle.go`) | — | — | — | 见下方缺陷清单 |

> 说明：A 的 star 数低（41）容易误判。判断依据不应只看 star：该仓库由 Google 透明度团队维护，
> 具备**独立的 conformance test vector 体系**（本轮经网页抓取确认其 `cmd/proofgen` 会
> "regenerate all corresponding JSON probe files under testdata/subtreeconsistency/"，
> 且 2026-07/09 仍有 `rfc6962` 性能优化与一致性证明的新提交）。**这正是我们解决"测试假绿"所需要的资产。**
> C（Trillian）本轮未取得 star/commit 数据，**不作为推荐项**。

**为何「必须换」——五条实测证据**

| # | 缺陷 | 证据（文件:行） | 严重性 |
|---|------|----------------|--------|
| 1 | **哈希输入对象错误，非 RFC 6962**。`hashPair` 对 **64 字符 hex ASCII 字符串**做 `sha256`，而 RFC 6962 规定内节点前置量 = **1 字节域分离前缀 + 2×32 字节原始摘要 = 65 字节**。上游 `transparency-dev/merkle` 的提交说明明确写着 "the preimage size is strictly fixed by the RFC6962 specification (1 prefix byte + 2 * 32-byte hashes = 65 bytes)" | `merkle.go:117-122` | 致命（与包注释的合规声明冲突） |
| 2 | **无 0x00/0x01 域分离**：叶哈希 `sha256(seal‖cert_no)` 无前缀，攻击方可将某个**内节点摘要当作叶子**提交并构造出通过校验的证明（second-preimage） | `merkle.go:109-114` | 致命 |
| 3 | **`treeSize` 参数语义落空**：注释声称"proof path depends on tree shape, which is determined by treeSize"，但函数体只用 `treeSize > 0` 做入参校验，**全程未参与路径推导**；且无 `leafIndex` 形参，验证方无法重算期望路径，只能信任证明者自报的 `Pos` | `merkle.go:179-213` | 高（验证强依赖于证明者的诚实） |
| 4 | **测试假绿**：`TestInclusionProofWrongTreeSize` 注释写"Tree built with 3 leaves, but we claim treeSize=4"，但代码实际传入的是 **3**，即该用例从未覆盖"错误 treeSize"这一负空间 | `merkle_test.go:154-172` | 高 |
| 5 | **死代码**：`uint64ToBytes` 在全仓库 Go 代码中**零引用**（仅出现在其自身定义与一个被遗忘的 `cover_s194.html` 产物里）；随之 `encoding/binary` 导入在 merkle.go 内仅服务于该死函数。另有**空 `if` 块 + 三行自否注释**（`:202-206`） | `merkle.go:256-263`；grep 全仓 `uint64ToBytes` 命中仅 2 处且均非调用 | 中（可读性/审计成本） |

**补充**：`BuildLeafHashes` 在入参长度不等时直接 `panic`——库函数 panic 会把一次数据不一致放大为进程崩溃（若在 GIN 默认无 recover 的路径上触发即 500 级故障），属设计错误。

**替换方案（不推倒重来）**

```go
// 保留 pkg/certseal 的包名与领域语义，只把「树算法」换成标准实现：
//   internal 依赖 github.com/transparency-dev/merkle/rfc6962 做叶/内节点哈希
//   internal 依赖 github.com/transparency-dev/merkle/proof  做包含/一致性证明
// 塑链自定义的「叶内容编码」(seal‖cert_no 的业务含义) 保留为 adapter，不由库决定。
```

**迁移风险与对冲（这是本轮唯一有破坏性的改动）**

| 风险 | 触发条件 | 对冲措施 |
|------|---------|---------|
| **历史 Merkle 根失效** | 换库后同一批数据算出的根哈希必然不同，已公示 checkpoint 无法复算 | 引入 **checkpoint epoch**：自切换日起记为 epoch=1；epoch=0 的历史 checkpoint 保留原算法 read-only 实现并存根。迁移期双算法并行计算 1 个数据周期后再切读路径 |
| 依赖许可 | Apache-2.0，与项目现有依赖（MIT/BSD/MPL）无冲突 | 迁移前跑一次全量依赖 license 扫描并归档结果 |
| Star 数低 → 供应链风险 | 上游停更 | 该库位于 `transparency-dev` 组织下且 2026-09 仍活跃；同时**必须 vendor 或 fork 到内网镜像**，作为断供兜底 |

**收益**：合规声明与实现一致（可直接对外承诺 RFC 6962）；获得上游 conformance test vector，把"验证会不会被假绿"变成可回归的机器判据；移除 ~260 行自研密码学代码。

---

### 3.2 `pkg/eidas` CMS 组包 —— **必须换（合并到已有依赖）**

**核心矛盾【实测】**：`backend/go.mod:6` 声明依赖 `github.com/digitorus/pkcs7`（伪版本 `v0.0.0-20230818184609-3a137a874352`），`eidas.go:21` 确实 import 了它——但**仅用于第 430/435 行的 `pkcs7.Parse` 与 `VerifyWithChain`（验签）**；而**签名侧** `buildCMSData`（`eidas.go:316-357`）是手搓的 `signedData` / `contentInfo` / `signerInfoWithTST` ASN.1 结构体。

> 一句话：**同一份 CMS 规范，验签用一个库，签名用自研结构体。** 二者对 OID、DER 编码、可选字段的处理不可能长期一致，这是结构性的双实现风险。

**候选对比（实测快照 2026-10-02）**

| 候选 | Stars | 最近推送 | 许可证 | 备注 |
|------|-------|---------|--------|------|
| `digitorus/pkcs7`（**当前已依赖**） | **2** | 2026-09-14 | MIT | star 极低的小众 fork；社区信号弱 |
| `mozilla-services/pkcs7`（其上游） | 73 | 2026-07-21 | MIT | 未归档、仍在维护，star 亦不高 |
| `fullsailor/pkcs7` | 127 | **2024-01-02** | MIT | star 最高，但已约 2 年 9 个月无提交 |
| 自研 `buildCMSData`（现状） | — | — | — | 无外部审计、无 conformance vector |

**诚实结论**：Go 的 CMS/PKCS#7 生态本身就很薄——**三个候选都不算高活跃度的成熟库**。因此决策不是"换一个更火的库"，而是：

1. **必须做的**：**消灭双实现**。签名与验签统一到同一个库的同一套 API（推荐迁移到上游 `mozilla-services/pkcs7`，MIT、仍在维护，且是 `digitorus/pkcs7` 的来源，迁移成本低）。
2. **必须补的（因为库不够强，所以要自建防线）**：用 **OpenSSL 生成的 CMS fixture（`.p7s` + 证书链）作为黄金测试向量**加入 CI，对签名输出做字节级互操作校验；并对 TSACAdES-LTV 路径同样加 vector。
3. **必须钉的**：pin 精确版本 + `go.sum` 校验 + 依赖 lock；不得跟随未打 tag 的伪版本漂移。

**同批发现的严重缺陷（不属替换范畴，但必须一并修）**

| 缺陷 | 证据 | 判定 |
|------|------|------|
| **伪验签**：`VerifySignatureOnly` 自述"we just check signature structure"，实现**只比对签名长度**等于 RSA key size 就返回 nil | `eidas.go:390-421` | **P0 安全漏洞**：任意长度正确的 256 字节垃圾数据都能"验签通过"。必须删除或改为真实验签 |
| TSA 地址以 `http://`（明文）硬编码三处 | `pkg/eidas/ltv/client.go:36-38` | P1：改 https 且下沉到配置 |
| `SealHash` 字段名与实际内容不符——存的是 **base64(RSA 签名)**，不是哈希 | `eidas.go:283` vs `:371` | P2：命名误导会让下游误用；建议更名 `SealSignature` |
| 【推断】`digitorus/pkcs7` 的 `VerifyWithChain(pool)` 是否做证书有效期校验需自查——该库另提供 `VerifyWithChainTime`，若前者不校时间则**已过期 CMS 仍会通过** | 依赖 API 形态推断 | 待验证，验证后如成立则并入 P0 |

---

### 3.3 限流 —— **必须保留**（纠偏：不建议 `gin-contrib/limiter`）

**纠偏事实【实测】**：团长按问卷给出的对比对象 `gin-contrib/limiter` **在 GitHub 上不存在**（REST API 返回 `Not Found`）；`golang-migrate/golang-migrate` 同样不存在（正确仓库名为 `golang-migrate/migrate`，18,950 stars）。此二项**不得写入任何交付物**。

保留理由：`ratelimit.go` 本身就是**在标准伴侣库 `golang.org/x/time/rate` 之上**做的一层很薄的装配（per-key `sync.Map` + 后台清理 goroutine + 429 + `Retry-After`），属于**正确使用而非重复实现**。替 CDN 化没有收益。

实际可用的候选（如实标注规模）：`JGLTechnologies/gin-rate-limit`，110 stars，MIT，最近推送 2026-08-14——**规模同样很小**，不值得替换一个能工作且已被 5 处调用点验证的实现。

**因此结论是「保留 + 修 3 个真问题」**：

| 问题 | 证据 | 修复方向 |
|------|------|---------|
| 阈值硬编码在装配层 5 处（`5.0/60.0, 2` / `10.0/60.0, 3` / `10.0/60.0, 5` / `10.0/60.0, 5` / `20.0/60.0, 10`），且**同一批数值重复出现在测试文件中** | `internal/app/app.go:360,369,374,702,772` | 抽 `ratelimit.Profile`（ Named Profile: login / refresh / carbon / dpp… ），阈值进 config，装配层只引用 Profile 名 |
| **goroutine 泄漏**：`RateLimit()` 每次调用都 `go func(){ for range ticker.C {...} }()` 起一个永不停歇的清理协程，**无 Stop 钩子**，5 个调用点 = 5 个常驻协程，且在单测中会泄漏到进程结束 | `ratelimit.go:43-63` | 改为 `http.Server` 优雅关停链路上的 `context.Context` 驱动，或返回带 `Stop()` 的类型由 `app.go` 统一注册 |
| 每个 `RateLimit()` 实例持有**独立** `sync.Map`，同一 IP 在不同 Profile 下是互不相干的桶（可能是设计，但无文档） | `ratelimit.go:39-42` | 明确文档化"per-profile 独立计数"，或改为共享 `KeyedLimiter` |

---

### 3.4 自研 JWT / response / errcode —— **保留，但各有一个必须修的点**

| 模块 | 结论 | 理由 | 必修项 |
|------|------|------|--------|
| `pkg/jwt` | **保留** | 站在 `golang-jwt/jwt/v5` 之上，封装带来真实价值：access/refresh 类型隔离（`AccessTokenType`/`RefreshTokenType` 双向 reject）、TTL 常量集中、按 RFC 7518 §3.2 做密钥长度门禁（≥32 字节） | ① `ValidJWTAlgorithms` **声明后从未使用**（全仓 grep 零引用），等于"写了安全策略但没接线" → 用 `jwt.WithValidMethods(ValidJWTAlgorithms)` 接上或删除；② 包级可变全局 `jwtSecret []byte` 改为结构体持有，避免运行时被改写且便于多租户/多密钥轮换；③ `Issuer:"plastic-chain"` 与 TTL 下沉配置 |
| `pkg/response` | **保留** | `{code,message,data}` 正是规范 §4.2 要求的统一响应结构；自研是必要而非重复造轮 | 升级为**契约产物**：由 OpenAPI 生成 client/server 类型，防止前后端手工漂移 |
| `pkg/errcode` | **保留** | 业务错误码分段（4xx/5xx）符合规范 §4.2 | 与 HTTP 状态码的映射需**单一真相源**并生成文档；禁止"200 包一切" |

---

### 3.5 AI 侧 mock fallback —— **必须改语义，不引入 ML Serving 平台**

**现状【实测】**：`except Exception` 捕获后静默切到 `_mock_recognition` 并返回**与真结果同构的伪造 DetectionResult**；只有 `/health` 表达 `degraded`，**识别响应体本身不区分真假**。下游 Go 服务与 C 端无法辨别，而该结果会进入积分/碳账——这是**数据可信性问题**，比服务可用性问题严重。

**候选对比（实测快照 2026-10-02）**

| 方案 | Stars | 最近推送 | 许可证 | 判定 |
|------|-------|---------|--------|------|
| `jd/tenacity`（Python 重试） | 8,802 | 2026-10-01 | Apache-2.0 | **采纳**：为模型加载/TSA 请求加指数退避重试，是目前唯一需要的库 |
| `bentoml/BentoML` | 8,872 | 2026-09-07 | Apache-2.0 | **暂不引入**：serving 编排层，对单模型校园项目属过度设计 |
| `triton-inference-server/server` | 11,040 | 2026-10-02 | BSD-3-Clause | **暂不引入**：GPU 调度/多模型并发编排，需配套 GPU 运维能力，当前规模用不上 |

**结论：保留 FastAPI + uvicorn（规范化一对一服务足够），做三件事**

1. **引入显式降级开关**：新增配置 `AI_ALLOW_MOCK`，**生产默认 `false`**。当模型不可用且 `AI_ALLOW_MOCK=false` 时，返回 HTTP **503 + 机器可读错误码**，`except Exception` 不再静默兜底。
2. **每个识别响应强制带溯源字段**：

```jsonc
{
  "detections": [ ... ],
  "engine": "yolov8" | "mock" | "unavailable",   // 引擎来源，强制必填
  "model_version": "yolov8n@8.1.0-<sha>",        // 模型版本，可追溯到训练产物
  "confidence_calibrated": true                   // 是否经过阈值标定
}
```
   Go 侧将 `engine != "yolov8"` 的识别结果标记为 `unverified`，**不得直接计入碳资产/积分**。
3. **用 `jd/tenacity`** 替换手写 try/except 重试，并把重试事件计入 metrics（这是引入它的唯一理由）。

---

## 4. 开源可复用组件清单（全部联网核实）

> 核实方式：GitHub REST API，快照 **2026-10-02**。"接入成本"按**人力投入**给出（人日/人周），不是金钱成本。
> **Star 数低不等于不可用**（见 `transparency-dev/merkle` 41 stars 的讨论）；本节对每项给出采纳/观望判断，避免唯 star 论。

### 4.1 Go 后端（工程化底座）

| 组件 | 仓库 | License | Stars | 最近推送 | 解决什么 | 接入成本 | 采纳判断 |
|------|------|---------|-------|---------|---------|---------|---------|
| 配置装载（带校验） | `github.com/caarlos0/env`（v11 起支持 `required`/默认值） | MIT | 6,323 | 2026-10-02 | 把散落的 `os.Getenv` 变成带必填校验的结构体（当前仅有 10 处 Getenv，规模小、改造快） | 1–2 人日 | **采纳**（Q1） |
| 配置合并 | `github.com/knadh/koanf` | MIT | 4,215 | 2026-09-24 | env/file/flag 多源合并，比 viper 轻 | 2 人日 | 观望：先 `caarlos0/env`，多源需求出现再上 |
| 配置（重量级备选） | `github.com/spf13/viper` | MIT | 30,482 | **2026-01-12** | 生态最大 | 2 人日 | **观望**：star 最高但近 9 个月无推送，且依赖重 |
| 结构化日志 | `github.com/uber-go/zap` | MIT | 24,667 | 2026-09-16 | 高性能结构化日志，替换 `middleware/logger.go` 的自研格式 | 2–3 人日 | **采纳**（Q1，配合 traceID） |
| 结构化日志（轻量） | `github.com/rs/zerolog` | MIT | 12,514 | 2026-09-28 | 链式 API、零分配 | 2 人日 | 备选 |
| DB 迁移 | `github.com/golang-migrate/migrate`（**注意仓库名，非 `golang-migrate/golang-migrate`**） | NOASSERTION（需法务确认） | 18,950 | 2026-09-09 | 版本化迁移 + 上/下回滚；当前 `migrations/` 仅 3 个文件且命名为 `002_*.up.sql` 与 `003-*.sql` **混用两种命名约定**，无工具驱动 | 2 人日 | **采纳**（Q1），但 license 显示 NOASSERTION，**引入前必须人工确认许可证** |
| DB 迁移（替代） | `github.com/pressly/goose` | NOASSERTION | 11,525 | 2026-10-01 | Go 原生/SQL 双写法 | 2 人日 | 备选，同样需确认 license |
| Schema-as-code | `github.com/ariga/atlas` | **Apache-2.0** | 8,760 | 2026-09-30 | 声明式迁移 + 自动 diff + 迁移 lint | 3–4 人日 | **推荐**：license 明确，支持从 GORM model 反推 schema，最契合本项目"model 已齐全"的现状 |
| OpenAPI 生成（注解式） | `github.com/swaggo/swag` | MIT | 13,040 | 2026-09-30 | 从 Go 注释生成 Swagger 文档 | 3–5 人日（需补注释） | **采纳**（Q2） |
| OpenAPI 生成（规范优先） | `github.com/oapi-codegen/oapi-codegen` | Apache-2.0 | 8,603 | 2026-10-02 | **由 OpenAPI 反向生成 Go server/client 类型**，契约唯一真相源 | 5–8 人日 | **战略采纳**（Q3），与 §6.3「契约唯一源」绑定 |
| OpenAPI 校验中间件 | `github.com/getkin/kin-openapi` | MIT | 3,299 | 2026-10-02 | 运行时请求/响应校验，防契约漂移 | 2 人日 | **采纳**（配合 CI 契约门禁） |
| 静态检查聚合 | `github.com/golangci/golangci-lint` | **GPL-3.0**（注意商用传染性） | 19,406 | 2026-10-01 | 开启 `unused`（含 staticcheck **U1000**）即可**自动捕获 `uint64ToBytes` 这类未使用私有函数** | 1 人日 | **采纳**（Q1，最高性价比：一行门禁永久消灭死代码复发） |
| 变异测试 | `github.com/zimmski/go-mutesting` | 677 | **2024-07-04** | 变异测试第一代工具，已约 2 年未更新 | 2 人日 | 观望 |
| 变异测试（推荐） | `github.com/go-gremlins/gremlins` | Apache-2.0 | 434 | 2026-06-26 | 现代 Go 变异测试，用于**证明负空间测试真的会红** | 2 人日 | **采纳**（Q1，专治 §3.1 缺陷 4） |
| 变异测试（备选） | `github.com/avito-tech/go-mutesting` | 274 | 2026-10-02 | 活跃的 fork | 2 人日 | 备选 |
| 密钥泄露扫描 | `github.com/gitleaks/gitleaks` | MIT | 29,613 | 2026-09-30 | CI 门禁，防止 §5 TOP10-1 的明文密钥入库 | 0.5 人日 | **采纳（最高优先级，P0）** |
| 优雅关停编排 | `github.com/oklog/run` | Apache-2.0 | 1,721 | **2025-06-27** | actor 编排；但 Go 原生 `http.Server.Shutdown` 已足够 | 0.5 人日 | 观望：优先用 stdlib + context |

### 4.2 C 端（小程序 / 移动 Web）

| 组件 | 仓库 | License | Stars | 最近推送 | 解决什么 | 接入成本 | 采纳判断 |
|------|------|---------|-------|---------|---------|---------|---------|
| 移动端图片压缩上传 | `github.com/fengyuanchen/compressorjs` | MIT | 5,772 | 2026-10-01 | 拍摄/选图前压缩（EXIF 方向校正），直接减小 §7 的上传耗时与 AI 推理成本 | 1 人日 | **采纳** |
| 条码/二维码解析 | `github.com/zxing-js/browser`（ZXing reader 的浏览器版） | MIT | 312 | 2026-07-06 | 扫码（含部分 1D 码制）；GS1 Digital Link 本质仍是 QR Code 承载 URL，可用其解码后交给 `pkg/gs1` 解析 | 1–2 人日 | **采纳**（先做 POC 验证目标机型识别率） |
| 离线队列 / 弱网重试 | `github.com/dexie/Dexie.js` | Apache-2.0 | 14,618 | 2026-09-28 | IndexedDB 封装，回收现场弱网时暂存采集数据 | 2–3 人日 | **采纳**（P1，配合 §7 弱网基线） |
| 长列表虚拟化 | `github.com/TanStack/virtual` | MIT | 7,127 | 2026-09-21 | 框架无关虚拟化内核 | 2 人日 | **采纳**（配合其 Vue adapter 使用） |
| 长列表虚拟化（Vue 专用） | `github.com/Akryum/vue-virtual-scroller` | NOASSERTION | 10,797 | 2026-09-24 | 开箱组件多 | 1.5 人日 | 备选 |
| 国际化 | `github.com/intlify/vue-i18n`（**v9+ 官方新址**） | MIT | 2,714 | 2026-10-02 | 前端文案 i18n；注意旧址 `kazupon/vue-i18n` 末次推送为 **2024-12-31**，已迁址 | 2 人日 | **采纳**（Q2） |
| 可访问性自动化 | `github.com/dequelabs/axe-core` | MPL-2.0 | 7,587 | 2026-10-02 | CI 内跑可访问性规则，补 §7 的 a11y 基线 | 1 人日 | **采纳**（Q2，作为门禁而非一次性审计） |

### 4.3 后台 Web

| 组件 | 仓库 | License | Stars | 最近推送 | 解决什么 | 接入成本 | 采纳判断 |
|------|------|---------|-------|---------|---------|---------|---------|
| 高性能虚拟表格 | `github.com/x-extends/vxe-table` | MIT | 8,632 | 2026-09-30 | 大数据量虚拟滚动表格（导出/批量提交的台账场景） | 3 人日 | **采纳**（仅在确有万行级表格需求时引入，否则 Element Plus 表格足够——**避免过度引入**） |
| 前端 Excel 二次处理 | `github.com/exceljs/exceljs` | MIT | 15,482 | **2025-01-21** | 前端生成复杂样式 xlsx | 2 人日 | 观望：**优先复用后端 excelize**，避免双实现；且该库近 1 年 9 个月未推送 |
| SheetJS | `github.com/SheetJS/sheetjs` | Apache-2.0 | 36,351 | **2024-04-18** | xlsx 解析 | 2 人日 | **不采纳**：star 虽高但已约 2.5 年无更新，且本项目已有后端 excelize |
| 权限路由 | Element Plus + vue-router 原生 `meta.roles` | — | — | — | 现有能力已够 | 0 | **不引入第三方**：本项目后台权限模型简单，自研 meta 守卫即可，引入 RBAC 库属过度设计 |

### 4.4 数据与 AI

| 组件 | 仓库 | License | Stars | 最近推送 | 解决什么 | 接入成本 | 采纳判断 |
|------|------|---------|-------|---------|---------|---------|---------|
| 图像/视频标注 | `github.com/cvat-ai/cvat` | MIT | 16,851 | 2026-10-02 | 检测框标注引擎，闭环数据源头 | 5–8 人日（含部署） | **采纳**（Q2–Q3，塑料材质类别少，可用轻量流程先起步） |
| 轻量标注平台 | `github.com/HumanSignal/label-studio` | Apache-2.0 | 28,395 | 2026-10-02 | star 与活跃度最高 | 3–5 人日 | **优先推荐**：license 明确、社区活跃、单类别任务上手快 |
| 模型/实验版本管理 | `github.com/mlflow/mlflow` | Apache-2.0 | 28,236 | 2026-10-02 | 追踪 model_version（与 §3.5 的溯源字段直接对接） | 3–5 人日 | **采纳**（Q3） |
| 检测模型基座 | `github.com/ultralytics/ultralytics` | **AGPL-3.0** | 62,160 | 2026-10-02 | YOLOv8（现状已用） | 已在用 | **已在用，但须做 license 合规评估**：AGPL-3.0 对**商用 SaaS** 有强传染性，本项目若对外提供商业服务需评估或购买商业许可 —— **这是必须在 Q1 提交法务/团长裁定的事项** |

### 4.5 可观测性取舍：OpenTelemetry 是否替代 Prometheus？

| 方案 | Stars | 最近推送 | License | 取舍结论 |
|------|-------|---------|---------|---------|
| 现状 `prometheus/client_golang`（父仓 `prometheus/prometheus`）【未核实】 | API 限流 | — | — | 指标模型已被 Grafana 消费，改造即有成本 |
| `open-telemetry/opentelemetry-go` | 6,570 | 2026-10-02 | Apache-2.0 | 活跃、标准化埋点与链路追踪 |

**取舍结论（明确不做过度设计）**：
- **现在不替换 Prometheus**。指标已通、团队已会看 Grafana，迁移收益不足以覆盖成本。
- **增量引入 OTel 做「链路追踪」而非「指标」**：当前只有 `middleware/traceid.go` 一个自研 traceID，跨 backend→ai-inference 的调用**无法串联**。Q3 引入 OTel Tracing，通过 OTLP 导出；**指标仍保留 Prometheus**，二者在 Grafana 侧按 traceID 关联。
- **禁止**"为了统一而一次性替换"。

### 4.6 本轮核实的"不存在 / 未核实"清单（防编造，必须原样保留）

| 名称 | 核实结果 | 处置 |
|------|---------|------|
| `gin-contrib/limiter` | **GitHub REST API 返回 `Not Found`，仓库不存在** | 不得引用；改用 §3.3 结论 |
| `golang-migrate/golang-migrate` | **不存在**（正确名称 `golang-migrate/migrate`） | 已在 §4.1 更正 |
| `google/trillian` | 【未核实】GitHub 匿名 API 限流（`API rate limit exceeded`） | **不作为推荐项**写入结论 |
| `DATA-DOG/go-sqlmock` | 【未核实】同上限流 | 列为待核实，不写 star |
| `testcontainers/testcontainers-go` | 【未核实】同上限流 | 同上 |
| `prometheus/prometheus` | 【未核实】同上限流 | 同上 |
| `github.com/shopspring/decimal` | 【未核实】同上限流 | 见 §5 TOP10-11 的替代方案，引入前必须补核实 |
| `agiledragon/gomonkey` | 【未核实】同上限流 | 不建议引入（monkey patch 与 `-race` 冲突） |

> 以上"未核实"项**一律不作为决策依据**。任何后续引入动作前，必须由执行人重新执行 §0.3 的核实命令并回填数据。

---

## 5. 硬编码与耦合审计

### 5.1 可执行方法（含具体命令，可直接在 CI 落地）

**第 0 层：让机器永久兜住死代码（最高性价比）**

```bash
# 一次性安装并接入 CI；staticcheck 的 U1000 规则会自动报出
# 未使用的私有函数/常量 —— uint64ToBytes 就属于这一类
cd backend && golangci-lint run \
  --enable=unused,staticcheck,gosimple,ineffassign,errcheck \
  --timeout=5m ./...
```
> 现状：本轮手工 grep 才发现 `uint64ToBytes` 与 `ValidJWTAlgorithms` 两处死代码。加这一条后，**同类问题在 CI 阶段即失败**，无需人工记忆。

**第 1 层：密钥/凭据硬编码（P0 门禁）**

```bash
# 扫整个工作区历史 + 未跟踪文件
gitleaks detect --source . --no-git --redact -v      # 未跟踪/工作树
gitleaks detect --source . --log-opts=HEAD -v        # 已跟踪历史
```
> 注意：本项目已发生历史对象损坏并重建基线（见 phase1-pm.md §0.4），**历史扫描能力受限**，因此"工作树扫描"这一路更关键。

**第 2 层：魔法字符串（状态机 / 角色）**

```bash
# 状态/角色的字符串字面量必须能被常量引用命中；下面三条为"零容忍"检查项
rg -n --glob '!*_test.go' --glob '*.go' \
   -e '(Status|status)\s*==\s*"[a-z_]+"' backend/internal
rg -n --glob '!*_test.go' --glob '*.go' -e '"(admin|manager|auditor|operator)"' backend/internal
rg -n -e '"(pending|paid|active|failed|revoked)"' frontend-mini-program/src frontend-mini-component/src
```

**第 3 层：业务阈值 / 常量漂移（跨文件重复定义检测）**

```bash
# 同一批阈值散落在装配层与测试文件中（本轮实测命中）
rg -n -e '(Tolerance|Threshold|Factor)\s*=\s*[0-9]+\.[0-9]+' -e '[0-9]+\.0/60\.0' backend/internal backend/pkg
rg -n -e '^\s*[a-zA-Z]+(Tolerance|Threshold|Factor)\s*=\s*[0-9.]+' backend/internal backend/pkg
```

**第 4 层：域名 / URL / 协议**

```bash
# 特别注意明文 http:// —— 本轮实测在 eidas TSA 客户端命中 3 处
rg -n --glob '!*_test.go' -e '"https?://[^"]+"' backend/internal backend/pkg frontend-mini-program/src frontend-mini-component/src ai-inference
```

**第 5 层：前端环境变量兜底值**

```bash
# 生产构建若未注入 env，会静默回落到 localhost —— 必须改成 fail-fast
rg -n -e "VITE_[A-Z_]*\s*\|\|" -e "import.meta.env\.[A-Z_]*\s*\|\|" frontend-mini-program/src frontend-mini-component/src
```

**第 6 层：契约漂移**

```bash
# 当前仓库无任何 openapi/swagger 产物（实测 find *.yaml 无命中），先建立再校验
find . -iname '*openapi*' -o -iname '*swagger*' | grep -v node_modules   # 现状：空
```

**执行顺序建议**：先上**第 0 层 + 第 1 层**（半天成本、收益最大且立即见效），再逐季度补齐其余。

### 5.2 TOP 10 硬编码位置（全部【实测】，非推断）

| # | 位置 | 硬编码内容 | 为何危险 | 修复方向 |
|---|------|-----------|---------|---------|
| **1** | `ai-inference/config.yaml:20,22` | `DATABASE.URL = "mysql://root:password@localhost:3306/plastic_chain"`、`JWT_SECRET_KEY = "plastic-chain-inference-service-secret-key-change-me"` | **明文凭据落在工作区**；实测 `git check-ignore -v ai-inference/config.yaml` **无任何输出 = 未被忽略**，当前只是"尚未 add"，一次 `git add -A` 即入库 | ① 改 `config.example.yaml`（占位符）+ 真实文件加入 `.gitignore`；② CI 加 gitleaks；③ 已泄露的 "-change-me" 秘钥立即轮换 |
| **2** | `backend/internal/app/app.go:360,369,374,702,772` | 5 组 rps/burst 阈值（`5.0/60.0,2`／`10.0/60.0,3`／`10.0/60.0,5`／`10.0/60.0,5`／`20.0/60.0,10`） | 安全策略不可配置、不可审计；同一批数值在测试文件中重复出现，改一处漏一处 | 抽命名 Profile 常量 + 配置注入 |
| **3** | `backend/pkg/eidas/ltv/client.go:36-38` | 3 个 TSA 地址全部为**明文 `http://`**（digicert / globalsign / comodoca） | 时戳请求可被中间人篡改 → 直接削弱 CAdES-LTV 的法律证据力 | 改 https；下沉到配置并允许按区域选择 |
| **4** | `backend/pkg/jwt/token.go:37` | `ValidJWTAlgorithms = []string{"HS256"}` — **全仓零引用** | 写了算法白名单却没接线，属"看起来安全"（实测 `rg ValidJWTAlgorithms` 仅命中定义处） | `jwt.WithValidMethods(ValidJWTAlgorithms)` 接上，或删除该变量并写明依赖库默认行为 |
| **5** | `backend/pkg/certseal/merkle.go:256-263` | 死函数 `uint64ToBytes` + 仅服务于它的 `encoding/binary` 导入；`merkle.go:202-206` 空 `if` 块 | 审计时被反复读但无语义，掩盖真正的 §3.1 缺陷 1/2/3 | 删除函数与导入、删除空块；由 golangci-lint `unused` 守卫复发 |
| **6** | `backend/pkg/jwt/token.go:68` | `Issuer: "plastic-chain"` 字面量（同值在 `token_test.go:25` 重复断言） | 多环境/多品牌部署时无法区分签发方；测试与实现双向锁死字符串 | 提升为配置项常量，测试引用同一常量 |
| **7** | `backend/internal/middleware/auth.go:22` | CORS 白名单 `"https://admin.plastic-chain.local"` | 环境绑定的域名写死在代码里，换环境必改代码 | 走配置白名单数组 + 启动时必填校验 |
| **8** | `frontend-mini-program/src/api/index.ts:159`；`frontend-mini-component/src/api/index.ts:7` | `import.meta.env.VITE_API_BASE_URL \|\| 'http://localhost:8080/api/v1'` | 生产漏配 env 时**静默打到 localhost**，表现为"页面白屏/接口 404"而非明确报错，排障成本极高 | 生产构建 fail-fast：缺失 env 直接构建失败；开发环境才允许 localhost 兜底 |
| **9** | `backend/internal/service/wechat/service.go:413,457,485,499`；`internal/service/erp/service.go:259` | 状态魔法字符串 `"paid"` / `"pending"` / `"active"`（实测 5 处） | 规范 §3.3 明确要求：状态用显式枚举 + 流转规则；字符串比较写错一个字母不会编译报错，只会静默走错分支 | 定义 `StatusXxx` 枚举类型 + iota/常量，禁止裸字符串比较 |
| **10** | `backend/internal/service/application_service.go:117`（`0.01`）、`external_evidence_service.go:88`（`0.02`）、`pkg/dataintegrity/integrity.go:321-323`（`0.006/0.012/0.015`） | 业务容差与异常判定阈值写死在源码常量 | 算法截止值无法按数据分布调参；改一次要重新发版 | 提升为配置项并纳入灰度；同时把这三类阈值集中到单一 profile 文件便于审计 |

**额外一条（第 11 条，虽未在 TOP10 但风险量级同级）**：

| # | 位置 | 问题 | 说明 |
|---|------|------|------|
| 11 | `internal/model/*.go` 全部 22 个模型 | 金额/配额/碳量字段均为 **Go `float64`**（如 `carbon_asset.go:12 CreditBalanceKg float64`，列类型虽为 MySQL `decimal(12,2)`） | 数据库存的是精确 DECIMAL，**但 Go 层用二进制浮点做加减** → 碳资产台账（有增减平衡语义）会累积误差。规范 §3.4 明确禁止浮点存钱。修缮方向：`int64` **毫克/毫单位**整数运算，或引入 decimal 库（候选 `github.com/shopspring/decimal`，**本轮未核实，引入前必须补核实**）。这是**账务正确性**问题，建议列 P1/Q2 |

### 5.3 本轮**未**确认、仅作【推断】的项（诚实标注）

| 推断项 | 依据 | 为何未证实 |
|--------|------|-----------|
| `pkg/carbonhub/methodology` 内可能还有区域碳因子/排放因子硬编码 | 该包存在 `service.go` 且实测其中已硬编码两个政府来源 URL（`:96` 北京市政府、`:112` 深圳市政府） | 本轮只 grep 到 URL，**未完整读取全文**提取数值型因子 |
| 存在"真死端点"（已注册路由但无调用方） | `app.go` 中共约 272 处路由注册，handler 28 个，规模大而未见调用方清单 | 需要全链路静态分析或运行时埋点统计才能判定，**静态 grep 无法证明** |
| `pgk/eidas` LTV 路径证书有效期校验可能缺失 | 依赖 `VerifyWithChain` 而未见 `VerifyWithChainTime` 调用 | 需拉取依赖源码确认其行为 |

> 以上三项**不作 P0 结论**，仅进入 Q2  backlog 待证实。

---

## 6. 架构可演进性评估（面向 ≥5 年生命周期）

### 6.1 总体判断

**判断：现有分层（handler → service → repository → model）方向正确，具备演进为 5 年架构的骨架；但存在 4 处「破坏点」，使得「任意端技术栈迭代不影响业务内核」这一命题目前不成立。**

达标部分【实测】：

- 分层命名与职责边界清晰，28/49/33/22 的 handler/service/repository/model 分布合理；
- 领域能力沉淀到 `pkg/`（certseal / eidas / gs1 / carbonhub / dataintegrity / retention 等 15 个），**这是最有价值的资产**——它们与 Gin 解耦，天然具备被新端复用的基础；
- 测试资产充沛（51,073 行测试 vs 37,596 行源码），任何重构都有安全网；
- `pkg/i18n`、`pkg/region` 已存在，说明多语言/多区域已在设计考虑内。

### 6.2 四个破坏点（按严重性排序）

| # | 破坏点 | 实测证据 | 为什么它阻断"端可替换" |
|---|--------|---------|----------------------|
| **B1** | **service 层直持 `*gorm.DB`，repository 边界被击穿** | `internal/service/billing_service.go:18,22`、`recycling_service.go:72,95,431`、`subscription_plan.go:65,69`、`subscription_service.go:24,28`；其中 `recycling_service.go:431` 在 service 内部直接开 `db.Transaction` | 一旦业务规则里混进 SQL/事务语法，换数据库或换 ORM 就必须改业务代码 → **业务内核未能与技术设施解耦**。这是最严重的一条 |
| **B2** | **无机器可读 API 契约** | 实测 `find . -iname '*openapi*' -o -iname '*swagger*'` **零命中**；契约仅存在于 `internal/contract`、`internal/contract_r12` 的 Go 契约测试中 | 换端（如新增鸿蒙 App）时，客户端代码只能靠读 Go 源码/抓包来对接，**没有可生成 client 的契约源** → 端侧技术栈迭代成本随 handlers 数量线性上升（现 28 个 handler、约 272 条路由） |
| **B3** | **装配层成为上帝对象** | `internal/app/app.go` **908 行**，内含路由注册、限流实例化、5 组阈值字面量、CORS 域名、WS 挂载 | 所有组件在此硬耦合；任何一处的替换都要动这个 908 行文件，回归风险集中 |
| **B4** | **领域事件缺失，写路径同步串联** |新增记录的 Sealed Merkle/印章/eIDAS 时戳均在请求主链路内同步完成（见 §2.2 链路） | 后果是：任何一个下游（AI/时戳服务）抖动都会拖垮主请求；也无法支撑未来"一个写操作 → 多个读模型"的扩展 |

### 6.3 演进目标架构（ minimal change，不推倒重来）

**原则：加 port/adapter 接缝，不加微服务。**

```
         ┌─────────────── 端（可任意替换 / 可多端并存）───────────────┐
         │  小程序/H5   后台Web   未来 iOS/鸿蒙   未来 OpenAPI 客户端  │
         └────────────────────────┬──────────────────────────────────┘
                                  │  唯一契约：OpenAPI 3.1 schema（可被 codegen）
                     ┌────────────▼─────────────┐
                     │  Delivery (handler + dto) │  ← 可被替换成 gRPC/GraphQL，不影响下层
                     └────────────┬─────────────┘
                     ┌────────────▼─────────────┐
                     │  Application (service)   │  ← 只依赖 **自己定义的 port 接口**
                     │  ┌────────────────────┐  │
                     │  │ port: Repository   │  │  ← 接口定义在 service，实现在 repository
                     │  │ port: Notifier     │  │
                     │  │ port: SealService  │  │
                     │  │ port: AIClient     │  │
                     │  └────────────────────┘  │
                     └────────────┬─────────────┘
         ┌────────────────────────▼────────────────────────┐
         │  Domain / pkg（certseal, eidas, gs1, carbonhub） │  ← 业务内核，零框架依赖
         └────────────────────────┬────────────────────────┘
                     ┌────────────▼─────────────┐
                     │  Infrastructure (adapter)│  ← GORM / MySQL / HTTP / Future Redis
                     └──────────────────────────┘
```

**三条具体建议**

1. **Port/Adapter（针对 B1）**：
   - 接口**定义在 `internal/service`**（消费方定义），实现留在 `internal/repository`；
   - 优先抽 **4 个已泄漏的 service**（billing / recycling / subscription / subscription_plan）入手——它们已是明确的边界违规点，工作量可控；
   - `recycling_service.go:431` 的 `db.Transaction` 改为由 repository 暴露 `WithTx(fn)` 接口（Unit-of-Work），service 只描述"哪些操作要同事务"，不知道 SQL。
2. **领域事件（针对 B4）**：先做**进程内同步发布**（不改可靠性模型），先把"批次签发 → 计算印章 → 更新 Merkle → 生成证据"解耦成订阅关系；只有当出现**真实**的跨进程消费者时才引入消息队列。**现在就引入 MQ = 过度设计**（规范 §6.1）。
3. **OpenAPI as single source of truth（针对 B2/B3）**：
   - Q2 起用 `swaggo/swag` 从现有注释**生成**一份 OpenAPI（存量适配，成本低）；
   - Q3 起对新接口转为 **spec-first**（`oapi-codegen` 由 schema 生成 server 骨架与 client），并用 `kin-openapi` 做 CI 契约校验；
   - `internal/app/app.go` 的 908 行按域拆成 `internal/app/route_*.go`（纯机械拆分，不改逻辑，先降认知负荷）。

### 6.4 五年演进排期（最小改动路径，按季度）

| 季度 | 主题 | 交付物 | 停机/侵入性 |
|------|------|--------|------------|
| **Q1（止血 + 底座）** | "先堵住正在流血的口子" | ① gitleaks 进 CI 并修复 TOP10-1 密钥；② golangci-lint（`unused/U1000`）进 CI，一次性清理死代码（`uint64ToBytes` 等）；③ 删除 `VerifySignatureOnly` 伪验签或改为真验签；④ `.gitignore` 补 `*.html` 覆盖率产物规则（见 §9 P0-6）；⑤ `caarlos0/env` 配置结构体化 + 必填校验；⑥ `golang-migrate/migrate`（或 atlas）驱动 `migrations/`，统一命名；⑦ 所有 hardcode TSA/CORS 改 https + 配置化 | 低（无 API 变更；③ 需一次性同步更新调用方） |
| **Q2（正确性 + 契约起点）** | "把对外声称的能力变成真的" | ① **`pkg/certseal` 迁移到 `transparency-dev/merkle`**，含 checkpoint epoch 迁移脚本 + 双算法并行期；② 引入 `gremlins` 变异测试，对 inclusion proof 的负空间用例做"必须变红"门禁；③ 引入 `atlas` schema-as-code 接管迁移；④ `swaggo/swag` 生成首版 OpenAPI；⑤ 碳资产金额字段改整数毫单位（修复 TOP10-11）；⑥ AI 响应加 `engine`/`model_version` 溯源字段 + `AI_ALLOW_MOCK` 开关 | **中**：① 涉及 checkpoint 迁移窗口，需对外公告切换点 |
| **Q3（解耦 + 观测增强）** | "让端可以换" | ① 抽 4 个泄漏 service 的 port 接口 + repository 实现迁移；② `app.go` 按域拆分；③ 新接口转 spec-first（`oapi-codegen`）+ `kin-openapi` CI 契约校验；④ 引入 OTel **Tracing**（仅 tracing，指标仍 Prometheus）；⑤ `mlflow` 接入模型版本管理（与 Q2 的 model_version 字段闭合）；⑥ 标注工具（Label Studio 优先）起步 | 中（纯重构，API 行为不变，靠 5.1 万行测试兜底） |
| **Q4（现代化 + 多端准备）** | "准备好下一个 5 年" | ① gin 小版本安全升级 + 依赖体检；② 前端 i18n（`intlify/vue-i18n`）与 a11y 门禁（axe-core）落地；③ 离线队列（Dexie）与图片压缩（compressorjs）进 C 端；④ 评估新端成本：**若**要上原生 App，此时 OpenAPI 已就位，可低成本生成客户端；⑤ 完成 float64→整数毫单位迁移（TOP10-11）的收尾清理 | 低 |

**明确的"五年内不做"清单（防过度设计，规范 §6.1）**：

- 不上微服务 / 不上 Kubernetes / 不做服务网格；
- 不引入消息队列（除非出现**真实**跨进程消费者并被记录）；
- 不上多级缓存 / 读写分离（除非监控数据显示 MySQL 成为瓶颈且 QPS 数据说话）；
- 不替换 Prometheus 指标系统；
- 不引入 Triton/BentoML（除非 GPU 利用率与 QPS 达到明确阈值）。

---

## 7. 多端适配说明（逐端核对规范 §5）

### 7.1 微信小程序（当前 C 端主形态）

| 规范要点 | 现状【实测】 | 措施 |
|---------|-------------|------|
| 主包 ≤2MB / 整包 ≤30MB | `frontend-mini-program/src` 共 **151 个文件 / 27,362 行**；依赖含 ECharts（体积大户）、Vant | **必须分包**：ECharts 与大屏页单独分包；静态资源走 CDN。建议在 CI 加**构建产物体积门禁**（主包 >1.8MB 即失败），否则超限是时间问题 |
| 域名白名单 + HTTPS + 备案 | API 基址由 `VITE_API_BASE_URL` 注入，**但缺失时回落 `http://localhost:8080`**（TOP10-8） | 生产构建 fail-fast；上线前完成 request/uploadFile/downloadFile 域名备案与后台配置 |
| 类目资质 / 虚拟支付限制 | 项目含积分商城（`internal/handler` 商城相关） | 若涉及虚拟商品交易，iOS 端小程序虚拟支付受限，须核实类目资质；**此项需产品侧确认后回填** |
| 基础库版本梯度与降级 | 未见明确的最低基础库声明【推断】 | 在 `project.config.json` 显式声明最低基础库；低版本机型走降级策略并上报埋点 |

### 7.2 Web（后台 / 移动 Web）

| 规范要点 | 措施 |
|---------|------|
| 浏览器兼容基线 | 定为 **Chrome/Edge/Safari 最近两个主版本 + 微信内置浏览器**；Vite 构建 target 显式配置，避免"开发能跑、线上白屏" |
| 首屏性能 | 见 §8 的 FCP 预算；后台大量表格按 Q4 引入虚拟滚动 |
| XSS | 现状已引入 `dompurify`（C 端），**必须确保富文本渲染路径全量覆盖**，不得有绕过 |

### 7.3 iOS（**尚未开工，作为未来预留**）

- 若未来上原生/跨端 App：**Apple 审核周期**需预留 2–5 个工作日/次；必看高发被拒点：隐私清单（`PrivacyInfo.xcprivacy`）、相机/相册/定位权限用途文案（本项目 AI 识别必须用到相机，**文案必须写明"用于塑料材质识别"**）、虚拟商品须走 IAP；
- 若接入第三方登录，**必须**同时提供 Sign in with Apple；
- 热更新受限：业务配置类走远程配置，禁止下发可执行代码。

### 7.4 鸿蒙 ArkTS（**尚未开工，作为未来预留**）

- ArkTS 基于 TS 但**禁用 `any`、限制运行时动态性**；现 C 端 `main.js` / `router/index.js` 仍为 **`.js` 而非 `.ts`**【实测】——若未来要迁移 ArkTS，**需先把这些文件 TS 化**，这是前置成本；
- 页面路由/生命周期（`UIAbility`）与 Android 差异大，工程结构需重组；
- 上架走华为 AGC，需关注隐私、权限与元服务规范；多设备形态（手机/平板/折叠屏）需断点/栅格自适应；
- **结论**：当前**不建议**启动鸿蒙端。Q3 契约（OpenAPI）就位后再评估，届时主要成本集中在 UI 层而非业务层——这正是 §6.3 的价值所在。

---

## 8. 非功能性承诺（规范 §7，写具体数值）

> 以下为**建议基线**，供质量测试官据此做验收、上线发布师据此定部署形态、运维守护师据此建容量。**需团长确认后生效。**

| 维度 | 基线数值 | 说明 / 验收方式 |
|------|---------|----------------|
| 并发 | 支持 **300 并发在线**、峰值 **500**（校园活动/赛事集中提交场景） | 高于规范 MVP 的 100–500 中位值，因存在赛事集中提交峰值 |
| 响应 | 核心读接口 **P95 ≤ 300ms**；**写接口含印章/Merkle 计算 P95 ≤ 800ms**；AI 识别端到端 **P95 ≤ 3s**（CPU）/ ≤1.5s（GPU） | 写路径因含 HMAC+Mer?kle+可选 eIDAS 签名，放宽至 800ms；AI 单独计量 |
| 首屏 | C 端 **FCP ≤ 2s（4G）**；后台 **≤ 3s** | 与 §7.1 的分包/体积门禁绑定 |
| 可用性 | 月度 **≥ 99.5%**；**AI 服务单独 SLO ≥ 99.0%**（允许其更弱的可用性，但必须显式上报 `degraded`） | AI 单独计量正是为了不被其拖累主站 SLO |
| 崩溃率 | App/小程序 JS 异常率 **≤ 0.1%** | 上线门禁项 |
| 安全 | HTTPS 全站、**弱网/过期响应禁 http**；密码 `bcrypt`（现有 `golang.org/x/crypto` 已具备条件）；JWT 密钥 ≥32 字节且 **alg 白名单在解析侧真正生效**；密钥零硬编码（gitleaks 门禁）；全部非公开接口鉴权 | 规范 §9 底线，不可妥协 |
| 数据完整性 | 碳资产/积分台账**日终平衡校验 = 0 差异**；AI mock 结果**计入积分数为 0** | 与 Q2 的整数化改造绑定 |
| 备份 | MySQL **每日自动备份 + 保留 ≥ 14 天**；关键操作审计日志（登录/签发/权限变更）**留存 ≥ 6 个月** | 规范 §9.6 要求 ≥6 个月；因是"可验证追溯"的对外承诺对象，保留期加严 |
| 测试（本仓库已远超市面） | 后端行覆盖率**不下降**为红线；新增必过 `golangci-lint` + `gremlins` 变异门禁 | 现状已有 51,073 行测试，属强项 |

---

## 9. 技术债 P0 清单（含文件/改动方向/验收方式）

> 与 §5 TOP10 的对应关系在备注中标注。

### P0-1　`ai-inference/config.yaml` 明文凭据【实测】

- **文件**：`ai-inference/config.yaml:20`（`mysql://root:password@...`）、`:22`（`JWT_SECRET_KEY: "plastic-chain-inference-service-secret-key-change-me"`）
- **附加事实**：`git check-ignore -v ai-inference/config.yaml` **无输出 = 未被忽略**，当前仅因未执行 add 而暂存于工作区，属"一次性 `git add -A` 即泄露"状态。
- **改动方向**：改名为 `config.example.yaml`（占位符 `<SET_ME>`）纳入版本管理；真实 `config.yaml` 写入 `.gitignore`；`.example` 中同步给出生成命令；**已出现在文件中的 key 视为已泄露并立即轮换**。
- **验收**：① `gitleaks detect --source . --no-git` 退出码 0；② `git check-ignore -v ai-inference/config.yaml` 命中规则；③ CI 新增 gitleaks job 且对新 PR 生效。
- **备注**：对应 TOP10-1。

### P0-2　删除/修复 `pkg/eidas` 的伪验签 `VerifySignatureOnly`【实测】

- **文件**：`backend/pkg/eidas/eidas.go:390-421`
- **问题**：函数体只校验 `len(sealBytes) == expectedSigLen`，任意长度正确的随机字节都"验签通过"；注释自称 "just check signature structure"，属于自述的安全妥协。
- **改动方向**：**删除该导出函数**（先 grep 确认调用方；若无真实调用方则直接删除；若有则改为调用真实 `rsa.VerifyPKCS1v15`）。禁止保留"降级为真"的实现。
- **验收**：① 该函数不存在；② 新增黄金向量测试：用 OpenSSL 生成的合法 CMS fixture 必须验证通过、篡改任一字节必须失败；③ CI 中该向量失败即红。
- **备注**：属 §3.2 发现，独立于 TOP10。

### P0-3　`pkg/certseal/merkle.go` 死代码 + 假绿测试 + 非标准哈希【实测】

- **文件**：`backend/pkg/certseal/merkle.go:256-263`（`uint64ToBytes` + `encoding/binary`）、`:202-206`（空 `if` 块 + 三行自否注释）、`:179-213`（`treeSize` 未参与路径推导）、`:109-122`（无域分离 + hex 字符串哈希）；`merkle_test.go:154-172`（用例名与实参不符）
- **改动方向**：
  1. **立即**删除 `uint64ToBytes` 与其专属 `encoding/binary` 导入，删除空 `if` 块与无用注释（零风险，可先于其他改动提交）；
  2. 修正 `TestInclusionProofWrongTreeSize`：**要么**改名为 `TestInclusionProofThreeLeaves`，**要么**把实参改成 4 并断言 `ok == false`（后者才是"负空间"用例）；
  3. 按 §3.1 迁移到 `transparency-dev/merkle`（Q2），届时为新算法添加 RFC 6962 conformance vector。
- **验收（关键：变异测试证明会红）**：
  ```bash
  cd backend
  go test ./pkg/certseal/...                      # 基线绿
  golangci-lint run --enable=unused ./pkg/certseal/...   # 删除后不再报 U1000
  gremlins run ./pkg/certseal/...                # 变异评分报告
  ```
  变异验收标准：对 `VerifyInclusion` 注入以下变异时**测试必须变红**——
  ① 把 `step.Pos == 0` 的比较取反；② 把 `treeSize <= 0` 的边界改成 `< 0`；③ 把 `cur == expectedRoot` 改成 `true`；④ 把 `siblingIdx >= len(nodes)` 的边界改成 `>`。**任一变异存活 = 负空间不足 = 验收不通过。**
- **备注**：对应 TOP10-5（第 1 步）+ §3.1。

### P0-4　`pkg/jwt` 算法白名单未接线【实测】

- **文件**：`backend/pkg/jwt/token.go:37`（定义）、`:99-112`（`parseClaims` 未使用）
- **改动方向**：`jwt.ParseWithClaims(tokenStr, &Claims{}, keyfunc, jwt.WithValidMethods(ValidJWTAlgorithms))`；同时把包级 `jwtSecret` 全局改为结构体持有（利于轮换与多密钥）。
- **验收**：新增用例——伪造 `alg: "none"` 与 `alg: "RS256"` 的 token 必须被拒绝且**不得 panic**；`rg ValidJWTAlgorithms` 命中 ≥2 处（定义 + 使用）。
- **备注**：对应 TOP10-4。

### P0-5　AI 静默降级：伪造结果与真实结果不可区分【实测】

- **文件**：`ai-inference/app/engine.py:48,59,75`（except → mock）；`app/main.py:95`（仅 health 表达 degraded）
- **改动方向**：① 新增 `AI_ALLOW_MOCK` 配置，生产默认 `false`，不可用时返回 **503 + 机器可读错误码**；② 所有识别响应强制携带 `engine` / `model_version`；③ Go 侧把 `engine != "yolov8"` 的结果打标 `unverified` 并**阻断计入碳/积分**；④ 用 `jd/tenacity` 管理重试与退避并埋点。
- **验收**：① 停掉模型文件时，接口返回非 2xx 且**识别列表为空**（而非伪造结果）；② 契约测试断言响应必含 `engine` 字段；③ 构造 `engine:"mock"` 的上游响应，断言 Go 侧积分流水未产生记账。
- **备注**：对应 §3.5，与 PM 方案「专项 A」同向。

### P0-6　覆盖率产物防复发机制存在漏洞【实测】

- **背景**：PM 方案（`phase1-pm.md §0.2`）记录团长已清理根目录 66 个、backend 275 个 `*.out`，且已补充 `.gitignore`。**本人复核确认该结论成立**：当前根目录 `*.out` 计数 = 0、`backend/*.out` 计数 = 0，`git check-ignore -v cover.out` 命中 `.gitignore:76:*.out`。**本条不安排重复清理，只补齐防复发漏洞。**
- **残留问题**：`*.out` 规则**管不到 HTML 格式**的覆盖率报告，实测仍有 3 个未被忽略的产物：
  - `backend/cover_html.html`
  - `backend/cover_s194.html`（**1.9 MB**）
  - `eidas_ltv_cover.html`
  
  三者的 `git check-ignore` 均**无输出 = 未被忽略**。这与历史上"1.9MB 二进制混入工作树"是同一个机制的另一条漏口。
- **改动方向**：`.gitignore` 追加 `cover_*.html`、`*_cover.html`、`coverage/`（部分已有）；同时在 CI 增加"工作树洁净度"门禁：`git status --porcelain` 输出行数在流水线起点与终点必须一致且不含产物模式。
- **验收**：① `git check-ignore -v backend/cover_s194.html` 命中规则；② `git status --short` 无产物残留；③ CI 门禁 job 失败时能明确指出产物文件名。
- **备注**：对 PM 的 D-02 做**增量补充**，非推翻其结论。

### P0-7　工作时产生的游离文件（同属洁净度）【实测】

- `backend/debug_dpp.go`：**`package main`** 且位于 Go module 根目录（与 `cmd/server` 并列的第二个 main 包），内含 debug 脚本逻辑；它会被 `go build ./...` 视为一个可构建目标，并且长期携带 `gorm/logger`、`certseal`、`eidas` 等引用，是潜在的构建污染与误执行源。
- 根目录游离文件：`.r11.patch`（54 KB）、`_alt_index`（49 KB）、`_tmp_clean_lock.yaml`（114 KB）、以及目录 `.recovered-r11/`、`deliverables/`、`tmp/`、`塑链_ci/`（带全角/日文表记，跨平台易出问题）。
- **改动方向**：`debug_dpp.go` 移入 `backend/cmd/debug-dpp/`（若确需保留）或删除；临时文件一次性归档/删除；**目录名改为纯 ASCII**（避免Windows/Unix 与 CI runner 间的编码差异）。
- **验收**：`cd backend && go build ./...` 构建目标仅一个 main（`cmd/server`）；根目录 `ls -a` 无 `_`-前缀临时文件。

---

## 10. 技术风险 Top3（含触发条件与预案）

### 风险 1　Merkle 算法迁移导致历史公示 checkpoint 不可复算

- **触发条件**：Q2 执行 §3.1 替换后，同一批 epoch=0 的数据用新算法算出的根与已对外公示的根不一致。
- **影响**：对外宣称"可验证、可追溯"的承诺出现断点；在赛事/尽调场景下可能是致命的信任事件。
- **预案**：① 强制**双算法并行期 ≥1 个数据周期**，并行期内两套根都算、都存、都校验；② 引入 `checkpoint_epoch` 字段并对外公告切换点与原因；③ epoch=0 的旧算法实现以 `read-only` 归档并附 sha256 自校验，永久保留可复算能力；④ **迁移前必须先完成 51,073 行测试的回归绿 + §9 P0-3 的变异测试门禁**，否则不得切换。

### 风险 2　AI 伪造结果已进入历史碳账/积分账（存量污染）

- **触发条件**：历史上 AI 服务降级期间产生的识别结果，可能已被计入碳资产/积分，但响应体未留 `engine` 标记，**无法事后区分**。
- **影响**：这是"数据可信性"问题；一旦被评委/审计抽查发现，影响的是整个系统的可信度，且**不可通过改代码修复**。
- **预案**：① 立即审计 `ai-inference` 日志中 "using mock engine" 的出现时间窗；② 以该时间窗反查数据库识别记录，评估受影响条目数量级；③ 若无足够日志留存，则以"置信度分布异常聚类"作为替代识别方法（mock 结果的置信度分布通常与真模型显著不同）；④ 明确处理口径（重算/标注降级/作废），并将结果**如实写入交付文档**；⑤ 长期靠 Q2 的 `engine` 字段杜绝复发。

### 风险 3　Ultralytics 的 AGPL-3.0 许可与商用冲突

- **触发条件**：项目将 AI 识别能力作为**对外商业服务**（而非内部/评奖展示）提供。
- **影响**：AGPL-3.0 具有强网络传染性，商用可能构成侵权或触发开源义务（实测 `ultralytics/ultralytics`，62,160 stars，License = **AGPL-3.0**）。
- **预案**：① Q1 内完成使用场景定性并由**团长/法务裁定**；② 若判定为商用：评估购买 Ultralytics 商业许可，或迁移到 Apache-2.0/MIT 许可的替代检测器（候选需在本轮之后另行核实，不得沿用本方案未核实项）；③ **在裁定前不得对外提供商业化 AI 识别服务**。

---

## 11. 冲突点与待裁定事项（上报团长，不擅自变更上游结论）

| # | 事项 | 涉及上游 | 我的技术结论 | 请求裁定 |
|---|------|---------|------------|---------|
| **C1** | PM 方案 `phase1-pm.md §0.1` 声明"**不引入新框架、不迁移端、不更换数据库**" | 产品主理人 | 我**完全认同**该声明。但 §3.1 建议以外部库**替换自研 Merkle 核心算法**（非引入框架），这会改变对外公示的根哈希。**方向冲突性低但影响面大** | 请确认：能否将"自研密码学算法 → 对等开源标准实现"的替换视为该声明的**例外**？若否，则降级为"保留自研 + 自行补齐 RFC 6962 conformance vector + 修 TOP10-5"，但合规声明需相应弱化 |
| **C2** | AI 降级开关取值 | 产品主理人（专项 A 要求"不撒谎"） | 技术侧：`AI_ALLOW_MOCK` 生产必须为 `false`，降级时返回 503 而非伪造结果 | 请确认：产品侧能否接受"AI 不可用时功能不可用"（降级为明确不可用状态），而非"给出结果但标注"?这直接决定 PM 专项 A 的交互形态 |
| **C3** | 覆盖率产物：PM 记为 D-02 「已完成 · 待 CI 化」 | 产品主理人 | **我确认已完成属实**；但发现**遗漏项**：3 个 `*.html` 覆盖率产物（含 1.9MB）未被 `*.out` 规则覆盖（详见 P0-6） | 请确认是否由我（研发）在 Q1 承接补漏，或仍归 D-02 由团长处理——我不擅自改 `.gitignore` |
| **C4** | 版本基线引用安全性 | 产品主理人 §0.4（禁止引用不可 checkout 的历史 tag） | **实测当前 HEAD = `083cd3e`**（"S204: handler coverage 87.1%…"），与 PM 记录的基线 `62dd564` / tag `r20-true-baseline` **已不一致**（期间又有新提交）。所有文档若引用 `62dd564` 作为"当前基线"已不准确 | 请统一口径：是以 `r20-true-baseline` 作为**信任起点**还是以实时 HEAD？我建议：**任何交付物引用提交号时，必须同时给出执行 `git rev-parse HEAD` 的实测时间戳** |
| **C5** | 许可证待确认后才能引入 | — | `golang-migrate/migrate` 与 `pressly/goose` 的 GitHub license 字段均为 **NOASSERTION**；`ultralytics` 为 **AGPL-3.0**；`golangci-lint` 为 **GPL-3.0**（工具链使用通常不触发传染，但需知悉） | 引入前请指派一次集中的**依赖 license 合规评审**，不要逐个口头决定 |
| **C6** | 「真死端点」清单 | 团长基线病灶 3 | 我**无法**用静态 grep 证伪（详见 §5.3），为避免假阳性，**不写出具体端点名** | 建议改由运行时埋点（采集 30 天路由调用频次）来判定，我可在 Q2 提供埋点方案 |

---

## 12. 附：本轮只读核查的证据快照

| 指标 | 实测值 | 命令 |
|------|--------|------|
| Go 源文件 / 测试文件数 | **179 / 188**（与团长基线完全一致） | `find -name '*.go' [-not -name '*_test.go'] \| wc -l` |
| Go 源码行 / 测试行 | **37,596 / 51,073**（与团长基线完全一致） | `find -name '*.go' -exec cat {} + \| wc -l` |
| `app.go` 行数 / 路由注册数 | **908 / 272** | `wc -l` + `grep -cE '\.(GET\|POST\|...)\('` |
| service 直持 `*gorm.DB` | **4 个文件**，含 1 处 service 内开事务 | `rg '\*gorm.DB' internal/service` |
| 模型 CreatedAt 覆盖 | **22/22 均具备** | 逐文件 `grep CreatedAt` |
| 模型软删除覆盖 | **1/22**（仅 `share_token.go` 用 `gorm.Model`） | `rg 'DeletedAt' internal/model` |
| `uint64ToBytes` 全仓引用 | **0 处调用** | `rg uint64ToBytes` |
| `ValidJWTAlgorithms` 全仓引用 | **0 处调用** | `rg ValidJWTAlgorithms` |
| OpenAPI/Swagger 产物 | **0 个** | `find -iname '*openapi*' -o -iname '*swagger*'` |
| 根目录 / backend `*.out` | **0 / 0**（PM 的 D-02 结论属实） | `ls *.out \| wc -l` |
| 未忽略的 HTML 覆盖率产物 | **3 个**（含 1.9MB） | `git check-ignore -v`（无输出即未忽略） |
| `ai-inference/config.yaml` 忽略状态 | **未忽略**（危险） | `git check-ignore -v` 无输出 |
| 当前 HEAD | **`083cd3e`** | `git rev-parse HEAD` |
| 外部仓库核实 | **25 个**取数成功，**2 个**证实不存在，**7 个**因 API 限流未核实 | GitHub REST API，快照 2026-10-02 |

---

*本方案所有源码级结论均可通过上表命令在只读前提下复现；所有【推断】项已标注且未参与 P0 判定；所有【未核实】项明确不作为推荐依据。*

[技术研发方案]
