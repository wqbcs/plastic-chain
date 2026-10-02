# 塑链 · 项目总览（事实基线）

> 生成日期：2026-10-02
> 编写原则：**以代码与可执行门禁为唯一事实来源**，不继承旧文档的“已完成”口径。
> 本文件是对 `PROJECT_SUMMARY.md`（2026-07-26）的事实性替代文档，用于校正文档漂移。

---

## 1. 一句话定位

**塑链不是“再生塑料制品 + 管理后台”，而是“可信循环数据基础设施 + 多端业务前台”。**

- **产品层**：模块化循环单元板是**实体载体**，承载交互但不构成全部价值。
- **系统层**：AI 识别、数字产品护照（DPP）、碳核算、签章存证、一致性校验构成**信任引擎**。
- **商业层**：可变现对象是**合规披露能力、碳资产、赛事举证链路、品牌合作数据**。

---

## 2. 三层价值模型

| 层 | 命题 | 可验证结果 |
|---|---|---|
| **可信** | 每次回收、再生、减碳都可追溯、可审计、可防篡改 | 哈希链 + Merkle 证明 + eIDAS 签章 + 审计日志 |
| **可感知** | 用户看到行为转化为积分、证书、减排量、履历 | 证书中心 / 碳账户 / 排行榜 / 成长体系 |
| **可运营** | 组织者用数据做决策、举证、谈判 | 后台看板 / 证据导出 / 大屏 / SaaS 订阅 |

**判断准则**：任何新增工作若不能增强以上三者之一，则应重新评估投入必要性。

---

## 3. 代码基线（2026-10-02 实测）

| 指标 | 实测值 |
|---|---|
| Go 源文件 | 179 |
| Go 测试文件 | 188 |
| 源码行数 | 37,596 |
| 测试行数 | 51,073 |
| 测试 / 源码比 | ≈ 1.36 |

分层分布：

| 层 | 源文件 | 测试文件 |
|---|---|---|
| `internal/handler` | 28 | 36 |
| `internal/service` | 49 | 57 |
| `internal/repository` | 33 | 38 |
| `internal/model` | 22 | 1 |
| `pkg` | 25 | 25 |

其余归于 `cmd`、`internal/app`、`internal/config`、`internal/contract`、`internal/dto`、`internal/metrics`、`internal/middleware`、`internal/ws`。

---

## 4. 技术栈矩阵（每端采用该平台公认最优栈）

| 端 | 技术栈 | 说明 |
|---|---|---|
| 后端 | Go（go.mod 声明 `go 1.27`）+ Gin 1.9.1 + GORM 1.30 + MySQL 驱动 | SQLite 驱动仅用于测试隔离 |
| 认证 | `golang-jwt/jwt/v5` + `x/crypto`（bcrypt） | Access / Refresh 双令牌，中间件做角色授权 |
| AI 服务 | Python + FastAPI + YOLOv8（ultralytics）+ Pydantic | 独立进程，通过 HTTP 解耦，不污染 Go 运行时 |
| C 端 | Vue 3 + Vant + Pinia + vue-router + ECharts + DOMPurify | 小程序/移动端形态，含 ErrorBoundary、骨架屏、离线提示 |
| 管理后台 | Vue 3 + Element Plus + Pinia + vue-router + ECharts | `admin-web-console` 独立工程 |
| 测试 | Go testing + testify；前端 Vitest + jsdom + @vue/test-utils | 双端均有覆盖率门禁 |
| 可观测 | Prometheus + Grafana + `x/time` 限流 | 业务指标前缀 `plastic_chain_*` |
| 编排 | Docker Compose（7 服务）+ Nginx 网关 | `docker compose config --quiet` 为硬门禁 |

---

## 5. 业务域地图

| 域 | 关键能力 | 代表实现 |
|---|---|---|
| 身份与权限 | 注册 / 登录 / 角色授权 / 分享令牌 | `auth_service`、`internal/middleware`、JWT |
| 回收链路 | 投递订单、溯源记录、回收点地图、调度派单 | `recycling_*`、`source_*`、`dispatch_*`、`map_*` |
| AI 识别 | 塑料材质识别、批量识别、碳评分 | `ai-inference`（`/recognize`、`/carbon-score`） |
| 碳资产 | 碳账户、碳因子、方法学、碳资产结算 | `carbon_service`、`pkg/carbonhub`、碳因子后台 |
| 证书与护照 | 批次护照（BatchPassport）、DPP、组织证书中心 | `batch_passport_service`、`org_cert_*`、`pkg/opendpp` |
| 信任与合规 | 哈希链、Merkle 证明、eIDAS 签章、数据一致性、GS1 解析 | `pkg/certseal`、`pkg/eidas`、`pkg/dataintegrity`、`pkg/gs1` |
| 激励与成长 | 积分、商城兑换、徽章、挑战、排行榜、联赛 | `gamification`、`badge_*`、`leaderboard_*`、`mall_*` |
| 组织与赛事 | 组织、团队、联赛、竞赛举证、满意度 | `organization_*`、`team_*`、`competition_*`、`contest_*` |
| 运营与商业化 | 看板、WebSocket 实时、通知、SaaS 订阅计费、大屏 | `dashboard_*`、`*_ws`、`subscription_*`、`billing_*` |
| 证据与 IP | 外部证据、材料清单（BOM）、知识产权、产能验证 | `evidence_service`、`external_evidence_*`、`service/erp`、`ip_service` |

---

## 6. 信任层：本项目的差异化核心

这是与普通“回收小程序”的分水岭，按 RFC 6962 / 证书透明度模型与欧盟 ESPR 2024/1781 思路构建：

1. **叶子哈希**：`sha256(seal || cert_no)`，印章绑定内容、证书号区分同印记录。
2. **Merkle 树**：奇数叶子按 RFC 6962 复制末叶，生成确定性根； inclusion proof 为 O(log n)。
3. **链式封装**：`pkg/certseal` 提供证书链的封装与校验，支持 checkpoint。
4. **法定签章**：`pkg/eidas` 基于 CMS SignedData + RSA-PKCS#1 v1.5 + SHA-256（`digitorus/pkcs7`）。
5. **互操作**：`pkg/opendpp` / `pkg/ld` 输出 JSON-LD，`pkg/gs1` 提供 GS1 通用解析器。
6. **三态验证**：`pkg/dppval` 提供 seal / eidas / content 三态联合校验。
7. **一致性兜底**：`pkg/dataintegrity` 做跨页数据对账，抑制“合并总量”类口径污染。

**外部标准对齐**：EU ESPR（法规 (EU) 2024/1781）、UNTP/DPP 字段、GS1 Digital Link。

---

## 7. 部署拓扑

| 服务 | 角色 |
|---|---|
| `gateway` | Nginx 反向代理：`/api/`→后端，`/admin/`→后台，`/ai-api/`→推理 |
| `backend` | Go 业务服务 |
| `ai-inference` | Python 推理服务 |
| `mysql_db` | 主库 + 初始化迁移 |
| `admin-frontend` | 管理后台静态资源 |
| `prometheus` / `grafana` | 指标采集与可视化 |

数据卷：`mysql_data`、`grafana_data`、`prometheus_data`、`ai_logs`；网络：`plastic_chain_net`。

---

## 8. 质量门禁

- `make ci` / `make go-quality` / `make test-fe` / `make build-fe` 为统一入口。
- CI 包含 `go-quality`、`frontend-quality`（双前端矩阵）、`docker-build`（含 `docker compose config --quiet` 硬门禁）、`contract-audit`（`scripts/audit_contract.py --strict`）。
- 额外扫描：`scripts/check_homoglyphs.py backend`（空扫描必须报错，避免“检查通过但什么都没扫”）。

---

## 9. 诚实现状：已知风险与待办

| 类别 | 问题 | 建议处理 |
|---|---|---|
| 仓库卫生 | 根目录堆积大量 `cover_*.out` / `*.out` 覆盖率产物（数十个） | 移入 `artifacts/` 并加入 `.gitignore` |
| 版本控制 | 单分支本地仓，主索引损坏，依赖侧信道（`wb-index`）显式清单提交 | 严禁 `git add -A`；保持小步检查点 |
| 文档漂移 | 旧 `PROJECT_SUMMARY.md` 描述的是 07-26 早期六步状态 | 以本文件为事实基线 |
| 测试质量 | 存在“绿测”风险：部分负空间断言需变异测试证明会红 | 对信任层/`open` 组做变异验证 |
| AI 模型 | YOLOv8 是否完成真实微调取决于数据集体量 | 优先保证 mock fallback 行为确定、可测 |
| C 端密钥 | 部分消费者端点曾因集成者密钥导致 401（已拆分 keyless 组） | 持续以契约测试锁定 URL 不变 |

---

## 10. 演进优先级（反思后收敛）

**原则**：信任层 > 可观测层 > 体验层 > 扩展层。

- **P0**：信任层负空间测试（变异验证必须红）、契约覆盖、清理仓库卫生、稳定本地门禁。
- **P1**：DPP 消费端扫码体验加固、碳账户可视化、公平性校验、审计检索导出。
- **P2**：开放 API / 白标、多租户 SaaS、数字孪生大屏、AI 再训练闭环。

**明确不做**：新增无调用方端点、以测试数量替代质量、无备份的大规模 Git 重写、用单一框架绑架所有端。
