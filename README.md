<p align="center">
  <img src="docs/assets/readme/hero.webp" alt="塑链 Plastic Chain 主视觉：未闭合的循环带，材质由揉皱软塑过渡到冲孔纹理，单点金棕核验标记" width="100%" />
</p>

<h1 align="center">塑链 · Plastic Chain</h1>

<p align="center">校园 / 社区软塑「回收 → 再生 → 消费 → 再回收」微循环的<strong>可信数据基础设施</strong> + 多端业务前台。</p>

<p align="center">
  <img src="https://img.shields.io/badge/backend-Go%201.27-1E4D3A?logo=go&logoColor=white" alt="Backend Go 1.27" />
  <img src="https://img.shields.io/badge/frontend-Vue%203.4-3C8C5E?logo=vue.js&logoColor=white" alt="Frontend Vue 3.4" />
  <img src="https://img.shields.io/badge/C%20端-Vant%204.1-1E4D3A" alt="C 端 Vant 4.1" />
  <img src="https://img.shields.io/badge/后台-Element%20Plus%202.7-1E4D3A" alt="后台 Element Plus 2.7" />
  <img src="https://img.shields.io/badge/AI%20服务-FastAPI%200.104-D99A2B" alt="AI 服务 FastAPI 0.104" />
  <img src="https://img.shields.io/badge/CI-多端门禁矩阵-6E7A72" alt="CI 多端门禁矩阵" />
</p>

## 一句话定位

差异化核心是**信任层**：每次回收 / 再生 / 减碳都可追溯、可审计、可校验
（哈希链 + Merkle 证明 + eIDAS 签章 + 一致性校验，对齐 EU ESPR/DPP 与 GS1 数据形态）。

信任层里最硬的一条是**不必信任平台**：护照携带 Ed25519 对外签名，公钥在
`GET /api/v1/open/.well-known/dpp-keys.json` 免密钥公示，第三方可以拿公钥自己验、
不必调用我们的任何接口。仓库里有四份独立实现验同一份签名（Node 工具 / 浏览器
WebCrypto / 只用标准库的 Python / Go 后端），并交叉断言结论一致。
口径见 [`docs/adr/ADR-032-offline-verifiable-seal.md`](docs/adr/ADR-032-offline-verifiable-seal.md)
与 [`docs/verify/HowToVerifyOffline.md`](docs/verify/HowToVerifyOffline.md)。
**注意**：ADR-032 状态仍为「提议」——「是否对外承诺第三方可离线验证」是产品 / 合规决策，尚未拍板。

## 产品一览

| C 端首页 | AI 回收 |
| --- | --- |
| <img src="docs/assets/readme/shot-home.webp" width="300" alt="塑链 C 端首页：我的积分、累计减碳与功能入口" /> | <img src="docs/assets/readme/shot-ai-capture.webp" width="300" alt="AI 回收：拍照对准塑料瓶识别材质" /> |
| 排行榜 | 核验员工作台 |
| <img src="docs/assets/readme/shot-leaderboard.webp" width="300" alt="排行榜：积分榜与碳减榜" /> | <img src="docs/assets/readme/shot-verifier.jpg" width="300" alt="核验员工作台：扫码核验、登记库存、待核验队列" /> |

## 信任层：与普通回收小程序的分水岭

按 RFC 6962 / 证书透明度模型与欧盟 ESPR 2024/1781 思路构建：

- **叶子哈希**：`sha256(seal || cert_no)`，印章绑定内容、证书号区分同印记录。
- **Merkle 树**：奇数叶子按 RFC 6962 复制末叶，生成确定性根；inclusion proof 为 O(log n)。
- **链式封装**：`pkg/certseal` 提供证书链的封装与校验，支持 checkpoint。
- **法定签章**：`pkg/eidas` 基于 CMS SignedData + RSA-PKCS#1 v1.5 + SHA-256（`digitorus/pkcs7`）。
- **互操作**：`pkg/opendpp` / `pkg/ld` 输出 JSON-LD，`pkg/gs1` 提供 GS1 通用解析器。
- **三态验证**：`pkg/dppval` 提供 seal / eidas / content 三态联合校验。
- **一致性兜底**：`pkg/dataintegrity` 做跨页数据对账，抑制「合并总量」类口径污染。

外部标准对齐：EU ESPR（法规 (EU) 2024/1781）、UNTP/DPP 字段、GS1 Digital Link。

## 仓库结构

| 目录 | 说明 |
|---|---|
| `backend/` | Go 1.27 + Gin + GORM 业务服务（handler/service/repository/pkg 分层，信任层在 `pkg/certseal`、`pkg/dppsig`、`pkg/eidas`、`pkg/dataintegrity`、`pkg/gs1`、`pkg/opendpp`） |
| `ai-inference/` | Python + FastAPI + NanoDet-Plus-m 塑料识别服务（Apache-2.0，源码 vendored 在 `vendor/nanodet`；诚实性契约：无真实权重默认 503，不伪造结果） |
| `frontend-mini-program/` | C 端用户前台（Vue 3 + Vant 4 + Pinia + Vite，**当前为 H5 SPA 形态**，非原生小程序） |
| `frontend-mini-component/` | 运营管理后台（Vue 3 + Element Plus + Vite） |
| `scripts/` | 门禁脚本：契约审计 `audit_contract.py`、文档引用完整性 `check_git_refs.py`、同形字扫描 `check_homoglyphs.py`、首屏体积 `check_first_screen_budget.mjs`、Vant 组件体检 `check_vant_tags.mjs`、Vant prop 名体检 `check_vant_props.mjs`、Element Plus 组件体检 `check_ep_tags.mjs`、Element Plus 图标体检 `check_ep_icons.mjs`、后台整包回归与体积 `check_admin_bundle.mjs`、后台视觉（样式/图表真实渲染）`check_admin_visual.mjs`、词条结构 `check_i18n_structure.mjs`、路由可达性 `check_route_reachability.mjs`、变异测试台 |
| `docs/` | R8–R19 设计/审计/改进文档、ADR（全部在 `docs/adr/`）、部署与设计文档。**先读 `docs/README.md`（文档地图 + 哪份有效）** |
| `tools/` | 本地开发工具：`demo-server.mjs` 体验站（假后端 + 托管 dist，见 `docs/deployment/DemoServer.md`） |
| `deliverables/` | 调研与方案交付物 |

## 快速开始

```bash
# 1) 本地全量门禁（与 CI 一致）：后端 build/vet/test -race + 双前端测试与构建
make ci

# 2) 容器化起全栈（MySQL/后端/AI/后台/网关/Prometheus/Grafana）
cp .env.example .env   # 按文件内注释填必填项（密钥用 openssl rand -base64 48 生成）
docker compose config --quiet && docker compose up -d --build
```

单独跑某一端：

```bash
cd backend && go build ./... && go vet ./... && go test -race ./...
cd frontend-mini-program && pnpm install && pnpm exec vitest run --coverage && pnpm build
cd frontend-mini-component && pnpm install && pnpm test && pnpm build
python scripts/audit_contract.py --strict   # 前后端契约审计（硬门禁）
```

想直接看 C 端能点什么，不用等 MySQL：构建后跑 `node tools/demo-server.mjs --dist=frontend-mini-program/dist`，
打开 `http://localhost:8099/map-nearby`（`--unauth` 复现匿名态）。说明与边界见
[`docs/deployment/DemoServer.md`](docs/deployment/DemoServer.md)。

## 质量门禁（与 `.github/workflows/ci.yml` 一致）

- Go：`go build` + `go vet` + `go test -race`（原子覆盖率）+ gosec 高危扫描
- 前端：vitest（C 端带覆盖率阈值：statements/lines 80%、branches 55%、functions 65%）+ `vite build` + vue-tsc（报告态）
- 契约：`scripts/audit_contract.py --strict`（前后端路由集合差，**硬门禁**，白名单须带 reason/owner/expires）。孤儿路由走三分法：对外/系统端点、待接 UI（按域聚合）、未归类——**未归类即判负**（退出码 5），新端点必须表态是对外还是欠一个 UI，见 `docs/audit/2026-12-27-orphan-route-triage.md`
- 前端体积：`scripts/check_first_screen_budget.mjs`（C 端首屏同步资源 ≤560KB / gzip ≤200KB，见 ADR-031）+ `scripts/check_admin_bundle.mjs`（后台不许回退成整包：源码里禁 `import 'echarts'`；JS 合计 gzip ≤500KB、单 chunk raw ≤900KB / gzip ≤280KB、dist 总量 ≤2.0MB）
- 前端组件：`scripts/check_vant_tags.mjs`（C 端模板里的 van-* 必须是 Vant 真实存在的组件，且已在 `plugins/vant.js` 按需注册）+ `scripts/check_vant_props.mjs`（van-* 上的属性名必须是该组件的 prop：写错时 Vue 不报错、属性被静默忽略、组件退回默认值，2026-12-27 商城「永远 4 列」就是 `:column-count` 应为 `:column-num`）+ `scripts/check_ep_tags.mjs`（后台模板里的 el-* 必须是 Element Plus 真实存在的组件）+ `scripts/check_element_props.mjs`（el-* 上的属性名必须是 EP 真实 prop；写错同样静默失效）
- 图标：`scripts/check_ep_icons.mjs`（后台图标名必须**存在 + 已注册 + 有人用**。未知图标名不会报错，只会让那块 UI 变成空白——大屏封榜横幅的 `<Snowflake />` 就这么空了一整个版本）
- 词条：`scripts/check_i18n_keys.mjs`（键集与代码引用对齐，缺键只减不增）+ `scripts/check_i18n_structure.mjs`（同一文件内不得出现重复模块/重复键——重复键会被后者静默覆盖，前端只会渲染裸键名）
- 路由可达性：`scripts/check_route_reachability.mjs`（每条路由必须有入口，或进白名单并写清为什么允许「只可直达」）
- 宣称诚实性：`scripts/check_claim_honesty.mjs`（界面不得替架构吹牛：四语词条与页面模板里不许出现「链上存证 / 区块链 / 不可篡改 / 银行级 / 永久保存」这类会被用户当成承诺或资质的说法，注释剔除后判定）
- 验签口径单一来源：`scripts/check_sign_core_single_source.mjs`（签名字段集合、JCS、长度框定只能有一处定义；两侧各写一份迟早「签了却验不过」）
- 跨实现验签一致：`scripts/check_independent_verifier.mjs`（自家 Node 工具与只用标准库的 Python 在同一份样例上同结论）+ `scripts/check_go_verifier_parity.mjs`（Go 验 Node 签出的 fixture：正常必须过、篡改必须不过）
- 部署：`docker compose config --quiet` 静态校验为硬门禁

## 当前状态与改进路线

- **文档入口：`docs/README.md`**（阅读顺序、文档裁决表、ADR 索引、维护规则）
- 当前迭代方案：`docs/plans/round20-refocus-and-repo-tidy-2026-12-26.md`（模块定位复核 + 仓库梳理 + 批次）
- 需求池与负面清单：`docs/R14-improvement-roadmap.md`
- 项目定位与信任层设计：`docs/PROJECT_OVERVIEW_2026-10-02.md`
- 历史 R 系列文档为过程档案，口径冲突时以 `docs/README.md` 的裁决表为准。
- 根目录另有 4 份中文方案（V1.0/V2.0 PRD、产品设计方案、冲刺营正式方案）与 5 份英文总结/路线（`PROJECT_SUMMARY.md`、`COMPETITION_RESEARCH.md`、`IMPROVEMENT_ROADMAP_v2.md`、`INTEGRATION_CHECKLIST.md`、`PROJECT_IMPROVEMENT_ROADMAP.md`），**均为历史档案，不再更新**；新文档一律进 `docs/`，不要再往根目录放。

## ⚠️ 许可证与合规（先读再商用）

- **本仓库当前没有 LICENSE 文件**（开放项）：这意味着默认「保留所有权利」，外部不可合法复用；项目自身采用何种开源 / 商业许可证是**待定的商业决策**，本文件不代为选择。
- **AI 识别模型许可证**：当前使用 **NanoDet-Plus-m（Apache-2.0）**，推理源码 vendored 在 `ai-inference/vendor/nanodet`（许可证与归属见其 `LICENSE` / `NOTICE.md`）。历史上曾评估 ultralytics YOLOv8（AGPL-3.0），已按 [`docs/adr/ADR-027-ai-model-license-route.md`](docs/adr/ADR-027-ai-model-license-route.md) 迁出，当前依赖树不含 AGPL 组件；模型路线与替代选型的评估记录见该 ADR。
- 任何对外发布（含赛事交付、客户部署）都应先解决许可证选择与合规边界两项。

## 贡献约定

- 提交信息用中文、说明「为什么」；按逻辑分块提交，不用 `git add -A`。
- 任何「声称完成」必须附可执行验证（命令 + 结果）；禁止假绿（空断言、`t.Skip` 遮羞）。
- 死代码 / 501 端点要么实现要么删除，不允许「看起来有」的空壳面。
