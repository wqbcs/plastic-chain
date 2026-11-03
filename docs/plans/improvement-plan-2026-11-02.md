# 塑链 · 项目改进方案（阶段一：现状体检 + 外部调研 + 可执行清单）

> 生成日期：2026-11-02
> 棒次定位：长期推进第 1 棒——只负责「看清家底 + 找到外部可复用资源 + 产出可执行清单」，**本阶段不改业务代码**。
> 方法：全部结论以「实跑命令输出 / 代码事实 / 真实 URL」为证据；区分「已核实」与「推断」；先查后做，不重复造轮子。
> 重要现场事实：本阶段开始时，工作区已存在**上一棒次遗留的大量未提交改动**（100+ 文件，已暂存与未暂存混合，含 F7 海报 variant、archetype、i18n、`internal/domain` 目录重构等在制品）。本方案全程未触碰这些改动；文末 P0-01 专门处理这个烂尾现场。

---

## 0. 结论（TL;DR）

**项目当前水平**：骨架是「准生产级」的——Go 后端 90.5% 测试覆盖率、CI 五道门禁、契约审计/同形字扫描/变异测试工具链齐全、信任层（certseal/eidas/dataintegrity/GS1/opendpp）设计在同类校园项目中属于高配。但**当前实际处于「多项门禁同时亮红、且谁都没在盯」的失修状态**：CI 口径与现实已严重漂移。

**最致命的 3 个问题**（按杀伤力排序）：

1. **基线不可构建、不可测试**：`internal/ws` 存在数据竞争致 `go test -race` 红（HEAD 状态即如此）；C 端 `pnpm install` 因 lockfile 说明符失配直接失败；C 端 `vite build` 因未提交改动里的 `import type` 语法错误失败；C 端 vitest 22 个用例红。**四项硬门禁同时红，意味着 CI 早已不是有效防线，后续一切改动都在裸奔。**
2. **上一棒次烂尾在制品堆积**：工作区 100+ 文件的暂存/未暂存混合改动处于「不可构建的中间态」，其中既有新功能（SharePoster variant、archetype 推荐卡）也有目录级重构（`internal/domain` 删除/重建）。不收尾，任何后续棒次都无法基于干净基线工作，也无法判定哪些红是「历史欠账」哪些是「在制品引入」。
3. **表面面积与真实闭环严重失衡**：238 条后端路由中 124 条孤儿（前端从未调用）；`stub_handlers.go` 142 个方法 118 个（82%）返回 501；C 端前端调用着 45 条后端不存在的端点（SaaS/碳资产/微信支付整组页面是死页面）——而 CI 注释里还写着「当前仍有 2 条真实缺口」。**门禁口径漂移比缺口本身更危险：它让所有人以为防线还在。**

---

## 1. 现状盘点（先读后写，全部为实跑/实读证据）

### 1.1 技术栈与依赖（事实）

| 端 | 栈 | 关键依赖与版本 | 证据 |
|---|---|---|---|
| 后端 | Go 1.27 + Gin 1.9.1 + GORM 1.30 | MySQL 驱动、sqlite(测试隔离)、jwt/v5、gorilla/websocket 1.5.3、prometheus client、excelize、digitorus/pkcs7、skip2/go-qrcode | `backend/go.mod` |
| AI 推理 | Python 3.12 + FastAPI 0.104.1 + ultralytics 8.1.0 (YOLOv8) + torch 2.1.2 | requirements.txt 含 `base64==1.4.0`、`io==0.0.1`、`logging==0.5.1.0` 三个 **PyPI 伪包**（同名 stdlib 的远古占位包，现代 Python 上无必要且可能污染环境） | `ai-inference/requirements.txt` |
| C 端 | Vue 3.4 + Vant 4 + Pinia + vite 5.4 + vitest 2.1 | **实质是 H5 SPA**（vue-router + nginx 托管 + CSP meta），不是真微信小程序；但组件里残留 uni-app API 调用（`uni.createSelectorQuery`） | `frontend-mini-program/vite.config.js`、`src/components/charts/RecyclePieChart.vue:59` |
| 管理后台 | Vue 3 + Element Plus 2.7 + vite 5 | 独立工程 `admin-web-console` | `frontend-mini-component/package.json` |
| 编排 | Docker Compose 7 服务（backend/mysql5.7/ai-inference/admin/gateway/prometheus/grafana） | MySQL **5.7（2023-10 已 EOL，compose 内已自知）**；建表 100% 依赖 GORM AutoMigrate（`backend/sql/migrations` 只有一个 `//go:build ignore` 的 seed.go，无任何 .sql） | `docker-compose.yml`、`.env.example` |
| CI | GitHub Actions 5 job：go-quality(build/vet/test-race/gosec)、双前端矩阵、docker-build(compose config 硬门禁)、contract-audit(**continue-on-error: true**)、required 聚合 | vue-tsc 为报告态（不阻断） | `.github/workflows/ci.yml` |
| 工具链 | Makefile 统一入口；`scripts/` 含 audit_contract.py、check_git_refs.py、check_homoglyphs.py、mutation_go.py + mutation_specs | docs-integrity 门禁存在但未并入 ci（历史引用不可验证） | `Makefile`、`scripts/` |

### 1.2 规模与功能清单（事实）

- git 跟踪文件 648 个；其中 `backend/` Go 文件 367 个；**`docs/` 下仅 1 个文件被 git 跟踪**——R8–R19 全部设计/审计/改进文档、ADR、PRD 目前**都不在版本控制内**（untracked），属于知识资产裸奔。
- 后端注册路由 **238 条**（`python scripts/audit_contract.py` 实测）；前端调用点 C 端 111 处、后台 42 处。
- C 端页面 31 个（20 个 `.vue` + 11 个页面目录），覆盖回收投递、AI 识别、溯源履历、DPP 扫码、证书、碳账户、积分商城、团队/联赛/排行榜、地图、通知、SaaS 看板、订阅、支付等；管理后台 19 个视图。
- 功能完成度分层（代码事实）：
  - **真闭环**：回收投递/核验/派单、溯源履历、证书签发+哈希链+Merkle+eIDAS 签章、碳系数管理（TIANGONG/BUILTIN 因子库+方法学）、排行榜、团队目标、分享海报、开放验证接口（keyless 组）、管理后台 CRUD。
  - **半闭环**：AI 识别（诚实性契约已落地——无真实权重默认 503 不造假，但见 §1.3 部署矛盾）、DPP UPI/结构化 BOM（数据形态已建模，消费端展示初步接入）、**积分-兑换**（获取侧真闭环，兑换侧不扣分/不扣库存/无自提码，7 个断点见 `docs/plans/p1-03-points-exchange-closure-2026-11-03.md`）。
  - **死面/501**：`stub_handlers.go` 142 个 handler 方法中 **118 个（82%）返回 `response.NotImplemented`**（grep 实测），集中在 DPP EU 注册、SaaS、marketplace、supplier、ERP、scenario、carbon-asset、tree-project 等企业级/次级功能；C 端 SaaSDashboard/Subscription/Payment/CarbonHub 等页面调用的 45 条端点在后端不存在。

### 1.3 工程健康度（2026-11-02 本机实跑，工作区含未提交改动）

| 门禁 | 命令 | 结果 | 关键证据 |
|---|---|---|---|
| Go 构建 | `cd backend && go build ./...` | ✅ 通过（exit 0） | — |
| Go 静态检查 | `go vet ./...` | ✅ 通过（exit 0） | — |
| Go 测试(race) | `go test -count=1 -race -coverprofile=coverage.out -covermode=atomic ./...` | ❌ **FAIL**：`internal/ws` 数据竞争 | `Hub.GetRoom`(`hub.go:318`，map 读) 与 `Hub.RemoveFromRoom`(`hub.go:265`，map 删) 在 `Hub.Run` 中并发；`TestHubSubscribeUnsubscribeEmptyRoom` race detected。`hub.go`/`hub_test.go` **不在**未提交改动清单中 → HEAD 状态即红，CI go-quality 必挂 |
| Go 总覆盖率 | `go tool cover -func=coverage.out` | **90.5%**（pkg 层 72%–100%） | 覆盖率本身很健康 |
| C 端单测 | `vitest run --coverage`（node 直连） | ❌ **438 过 / 22 败（460）**，5 个文件败 | 两类：① `useI18nStore`/`_ctx.t is not a function`（i18n.js 未提交改动未闭环，Dashboard/DPPScan 等）；② `RecyclePieChart.vue` 调用 `uni.createSelectorQuery` → `uni is not defined`（uni-app API 混入 H5 工程） |
| C 端构建 | `vite build`（node 直连） | ❌ **FAIL** | `TeamDetail.vue:146` 在 `<script setup>`（无 `lang="ts"`）中写入 `import type { TeamGoalView }`，babel 解析失败——由未提交改动引入，属在制品烂尾 |
| C 端依赖安装 | `pnpm install` | ❌ **FAIL** | lockfile 记录 vite 说明符 `^5.0.0`，package.json 为 `^5.4.21`，pnpm 12 严格比对说明符判失配。**HEAD 提交态即失配** → CI 前端 job 红 |
| 后台单测 | `vitest run` | ✅ 51/51 通过 | 4 个文件全绿 |
| 后台构建 | `vite build` | ✅ 通过（20.75s） | 两个 index chunk ~1MB，未超 1.5MB 告警线 |
| 契约审计 | `python scripts/audit_contract.py --strict` | ❌ **45 条契约缺口 + 124 条孤儿路由**（AUTHZ 违规 0） | 缺口分布：SaaS 系 19、carbon-assets/hub 13、competition 5、wechat 支付/积分 5、DPP resolve 1。**ci.yml 注释仍写「当前仍有 2 条真实缺口」——口径与现实漂移 23 倍** |
| Python 语法 | `python -m compileall ai-inference/app` | ✅ 通过 | — |
| AI 部署自洽性 | 实读 `config.yaml`/`config.py`/compose | ❌ 矛盾 | `config.yaml` 写 `DEVICE: "cuda"`，compose 未申请 GPU 且 `AI_DEVICE=cpu` 环境变量**config.py 根本不读**（只读 `AI_ALLOW_MOCK`）→ 容器内模型必加载失败。幸而 `AI_ALLOW_MOCK: false` + `EngineUnavailable` 契约兜底，表现为「诚实 503」而非伪造结果——但 **AI 识别在 compose 部署下事实上不可用**。另：`config.yaml` 硬编码 `mysql://root:password` 与默认 JWT secret（`plastic-chain-inference-service-secret-key-change-me`）入库 |

### 1.4 数据层、密钥与配置管理（事实）

- 数据层：MySQL 5.7（EOL）；无正式迁移方案，建表完全依赖 AutoMigrate，且 `APP_ENV` 必须保持 `development` 否则得到空库（`.env.example` 内自书警告）。
- 密钥：`JWT_SECRET`/`CERT_SEAL_KEY` 走 compose `${VAR:?}` 强制注入，设计正确；但 `config.go` 只校验 JWT_SECRET 非空不校验长度（`.env.example` 注明「代码层加固由另一位成员负责」）；AI 服务 config.yaml 含入库的默认密钥（见上）。
- git 现状：`master` 单分支本地仓；最近一次大提交 `62dd564 R20: rebuild a REAL version-control baseline (history was unrecoverable)`——**历史曾被重建**；近期提交为 F1–F7 功能序列（成长引擎/即时反馈/团队目标/影响面板/分享海报/archetype）。**当前工作区有 100+ 文件未提交改动（已暂存+未暂存混合+未跟踪），为上一棒次在制品，本方案未触碰。**
- 仓库卫生：根目录 `coverage_out.tmp`、`_alt_index`、`pnpm_force.log`、`.recovered-r11`、`.r11.patch`、`_tmp_clean_lock.yaml` 等杂物已被 .gitignore 覆盖（未入库，仅污染本地目录）；`tmp/`、`deliverables/`、几乎全部 `docs/` 未跟踪；**无 README.md**（新人零入口）。

### 1.5 文档现状与缺口

- 已有（盘上存在但基本未入 git）：R8–R19 系列 PRD/架构/审计、`PROJECT_OVERVIEW_2026-10-02.md`（最新事实基线）、`deliverables/塑链・改进方案与开源调研_v3.md`（2026-10-04/05，含 DPP/游戏化/溯源调研，质量高）、ADR-023/024。
- 缺口：① 无 README（构建/测试/部署入口只在 Makefile 注释和 R13 文档里）；② ci.yml 注释口径（2 条缺口）与现实（45 条）漂移；③ `PROJECT_SUMMARY.md`（07-26）等旧文档口径过期；④ 文档不入 git = 所有知识资产无版本保护、无评审痕迹。

---

## 2. 外部调研（2026-11-02 真实检索，附链接；区分已核实/推断）

### 2.1 合规与标准：DPP/ESPR（全部已核实）

- **EN 18219:2026（DPP 唯一标识符）已正式发布**（BSI 2026-05-31 上架）；CEN-CENELEC 六项横向标准（EN 18216/18219/18220/18221/18222/18223）均带 2026 年号发布并已被 Official Journal 引用；两项安全标准（prEN）2026-08-17 批准、09-16 发布定稿。
  - https://knowledge.bsigroup.com/products/digital-product-passport-unique-identifiers
  - https://www.eudigitalproductpassport.org/updates/dpp-standards-official-journal
  - https://www.eudigitalproductpassport.org/updates/cencenelec-dpp-standards
- **DPP Registry 已于 2026-07-20 起 operational**（欧委会官方时间线；ESPR 授权法案后经济运营者有 ≥18 个月过渡期）。
  - https://single-market-economy.ec.europa.eu/single-market/digital-product-passport_en
- **含义**：项目既有「UPI 对齐 EN 18219 + GS1 Digital Link linkset + 结构化 BOM、只建模不接 registry」的路线**仍然正确且未过时**；下一步是把实现与已发布版标准复核对齐，而非另起炉灶。

### 2.2 竞品与用户痛点（已核实）

- **爱回收（万物新生，NYSE:RERE）**：北京一地智能回收机 6000+ 台，但黑猫投诉累计 2.4 万条，集中于「线上虚高估价、线下到手刀、验机报告造假」；曾被网安通报违规收集个人信息。
  - https://www.aihuishou.com/about-us/ 、https://imgs-b2b.100ec.cn/detail--6663199.html
- **北京三品牌智能回收机实测（2026-03，北晚在线）**：爱回收 6000+、京环分类 700+、e惠收 区域分布——**硬件回收终端已高度普及**，纯「投递-返现」模式无差异化空间。
  - https://m.takefoto.cn/news/2026/03/30/11659642.shtml
- **拾尚回收（睿斯科）**：微信/支付宝双平台小程序，多品类上门回收。
  - https://www.shrsk.com/
- **结论**：行业级痛点是**信任赤字**（估价造假、数据造假、隐私违规）。塑链「可验证履历 + 存证签章」的信任层定位恰好对冲该痛点——这是差异化护城河，不是锦上添花。

### 2.3 留存、游戏化与碳普惠（已核实）

- **碳普惠「叫好不叫座」根因是价值闭环未打通**（中华环保联合会陶岚）：用户需要「行为被记录→被认可→真实生活可兑换」的闭环。
  - http://m.toutiao.com/group/7644043328870285867/
- **山东省直机关碳普惠试点研究（2025-09）**：消纳渠道单一（仅商城积分）、单向流动弱、**物质激励边际效用递减**、方法学数据质量参差影响核算可靠性。
  - https://www.ggj.gov.cn/qx/qxllyj/202509/t20250909_48361.htm
- **蚂蚁森林研究**：78% 用户关注任务完成度而非环保理念内化（动机异化/伪环保）；十年复盘指出「小游戏+广告冲淡公益纯粹感」导致老用户流失。
  - https://pdf.hanspub.org/ecl_2314508.pdf 、http://m.toutiao.com/group/7696185972198883876/
- **游戏化留存通识**：游戏化无法拯救破碎的核心体验；徽章通胀（每个动作都发徽章）会使激励失效。
  - https://crackandreveal.com/en/blog/gamification-customer-retention-8-techniques-that-cut-churn 、https://techround.co.uk/other/product-tricks-keep-users-coming-back/
- **含义**：塑链 F1–F7（streak/团队目标/archetype 自适应挑战）方向与研究一致；但前提是**核心闭环（投递→核验→履历→兑换）必须先无短板**，否则游戏化只是噪声。

### 2.4 AI 识别（已核实）

- **YOLO 已迭代至 YOLO26**（2026 年 TACO 基准论文：YOLO26 vs YOLOv11 在增强 TACO 上做少数类废物检测）；工业分拣出现 SortWaste 稠密标注数据集（2026-01，arXiv）。项目钉在 ultralytics 8.1.0/YOLOv8n，**已落后两代**。
  - https://pdfs.semanticscholar.org/26f5/7436972a02b653c49e2b4fec7afd8bae673d.pdf 、http://tacodataset.org/ 、https://arxiv.org/html/2601.02299v1

### 2.5 可复用开源资源（已核实，许可证已标）

| 需求 | 选型 | 许可证/活跃度 | 链接 |
|---|---|---|---|
| DPP/EPCIS 数据形态与 resolver | **OpenEPCIS DPP-Ready**（GS1 合规、ESPR 映射层、Battery DPP 参考实现） | Apache-2.0，活跃 | https://openepcis.io/docs/digital-product-passport/ 、https://openepcis.io/blog/dpp-stack-for-agents/ |
| DB 迁移（替代 AutoMigrate） | **pressly/goose**（可 embed 进 Go 二进制，SQL/Go 迁移） | 11.3k stars，v3.27.3（2026-07），BSD 系；备选 golang-migrate/migrate 18k stars | https://www.bytebase.com/blog/top-database-schema-change-tool-evolution/ 、https://joestump.github.io/claude-ops/docs/adrs/adr-0021/ |
| WebSocket 库（gorilla 维护态） | **coder/websocket**（context-first、零依赖） | ISC，1,844 被引，活跃维护；gorilla/websocket 已 maintenance-only（健康度 24/100） | https://pkg.go.dev/github.com/coder/websocket 、https://ross.abutalabs.com/products/websocket |
| 真小程序化（若决策要做） | **uni-app x**（Vue 语法、编译微信/支付宝小程序，与现有 Vue3 代码亲和度最高） | DCloud，活跃 | https://doc.dcloud.net.cn/uni-app-x/mp/ |

### 2.6 商业化路径（标注：推断）

- **推断**：对标碳普惠研究与竞品，塑链可变现点优先级应为 ① 赛事/活动举证服务（B 端按场付费，已有 competition 证据包雏形）② 品牌方 ESG 数据合作（匿名化聚合数据）③ 校园/园区 SaaS 订阅（后台看板+审计导出）。**未见直接对标的公开定价页，此项为推断，需真实客户访谈验证后再投入。**
- **已核实**：碳普惠消纳渠道单一是行业共性瓶颈（§2.3 山东研究）——**积分商城兑换闭环是留存与商业化的共同前提，比新增付费功能更优先。**

---

## 3. 改进清单（编号 / 类别 / 做什么 / 为什么 / 复用来源 / 优先级 / 工作量 / 依赖 / 可验收标准）

> 工作量标尺：S < 0.5 人日；M ≈ 1–2 人日；L > 2 人日。

### P0 — 止血与地基（不做这些，一切后续裸奔）

| 编号 | 类别 | 做什么 | 为什么（证据） | 复用来源 | 工作量 | 依赖 | 可验收标准 |
|---|---|---|---|---|---|---|---|
| P0-01 | 工程 | **上一棒在制品收尾**：与主理人确认后，对 100+ 未提交改动按逻辑分块提交或回滚；最低要求是修掉 `TeamDetail.vue` 的 `import type`（删该行或 `<script setup lang="ts">`）并让 i18n 相关 22 个红测转绿，使工作区回到「可构建可测试」 | §1.3 工作区不可构建；在制品不收尾则所有门禁红无法归因 | 沿用仓库 F 系列提交风格（中文、说明为什么） | M | 无（**全清单第一前置**） | `vite build` exit 0；`vitest run` 0 失败；`git status` 无混合在制品 |
| P0-02 | 工程/质量 | **修 `internal/ws` Hub 数据竞争**：`GetRoom` 读与 `RemoveFromRoom` 写并发，最小修复为在 Hub 互斥锁内完成读-删或删除无调用方的 `GetRoom`；顺手评估 gorilla→coder/websocket 迁移（若改动面 ≤1 文件则顺带，否则拆 P1） | §1.3 race 实测；`make go-quality` 红 = CI 核心门禁红 | coder/websocket（ISC，§2.5） | S–M | P0-01 | `go test -race ./internal/ws/...` 通过；`make go-quality` 全绿 |
| P0-03 | 工程 | **修复 C 端 lockfile 失配**：`pnpm install --lockfile-only` 重新生成 `frontend-mini-program/pnpm-lock.yaml` 并提交 | §1.3 pnpm install 失败，CI 前端 job 红，HEAD 态即如此 | pnpm 官方工作流 | S | P0-01 | 干净目录下 `pnpm install --frozen-lockfile` exit 0 |
| P0-04 | 工程/质量 | **契约缺口清零 + 门禁诚实化**：45 条缺口逐条处置——C 端死页面（SaaSDashboard/Subscription/Payment/CarbonHub 等）要么接真后端要么下线页面，前缀接错的改对；清零后摘掉 ci.yml `contract-audit` 的 `continue-on-error: true`，并修正注释口径（2→45 的漂移本身要写进提交说明） | §1.3 契约审计；门禁口径漂移 23 倍 | 复用现有 `scripts/audit_contract.py` 与白名单台账机制，不新造工具 | M–L | P0-01（死页面处置依赖 P1-02 决策的可先白名单并记 owner/expires） | `python scripts/audit_contract.py --strict` exit 0；CI 中 contract-audit 无 continue-on-error |
| P0-05 | 安全/工程 | **ai-inference 排毒三件套**：① requirements.txt 删 `base64`/`io`/`logging` 三个伪包；② config.yaml 移除硬编码 `root:password` 与默认 JWT secret（改必填注入）；③ `DEVICE` 与部署对齐（config.py 读 `AI_DEVICE` 环境变量，compose 已传 cpu） | §1.3 AI 部署矛盾；入库默认密钥；伪包污染 | .env.example 既有注入模式 | S | 无 | `pip install -r requirements.txt` 干净环境成功；`docker compose up ai-inference` 健康且 `/api/v1/inference/recognize` 不再恒定 503（有权重时） |
| P0-06 | 工程 | **数据库迁移落地**：引入 pressly/goose（embed 进 backend 二进制），把现有 GORM AutoMigrate 的 schema 导出为 V1 基线迁移，之后 schema 变更只走迁移文件；解除「APP_ENV 必须 development」反模式 | §1.4 AutoMigrate 依赖；MySQL 5.7 EOL 升级前置 | goose（§2.5，11.3k stars，可 embed） | M–L | P0-01 | `APP_ENV=production docker compose up backend` 后核心接口 200；`goose status` 可见版本 |
| P0-07 | 内容/工程 | **文档资产入库 + README 补建**：把 docs/（R8–R19、ADR、overview）与 deliverables/ 分批 git add 纳入版本控制；新建根 README.md（项目定位、四端结构、`make ci` 入口、环境准备、门禁说明），并在 README 修正与实际不符的口径 | §1.2/§1.5：docs 仅 1 文件被跟踪；无 README | 无（纯工程动作） | S | 无 | 新克隆者按 README 能跑通 `make go-quality`；`git ls-files docs` ≥ 50 |

### P1 — 闭环与体验（核心价值链无短板）

| 编号 | 类别 | 做什么 | 为什么 | 复用来源 | 工作量 | 依赖 | 可验收标准 |
|---|---|---|---|---|---|---|---|
| P1-01 | 功能/工程 | **C 端形态决策（ADR）**：H5 继续 vs uni-app x 真小程序化，输出 ADR 记录取舍（分发场景、微信内分享链路、维护成本、现有代码迁移量）；决策前**不修** `uni.createSelectorQuery` 类残留，只标记 | §1.1「假小程序」事实；§2.5 uni-app x 已核实 | uni-app x（§2.5） | S（仅决策） | 无 | `docs/ADR-025-*.md` 入库，含明确的「做/不做+理由」 |
| P1-02 | 功能 | **501 死面战略处置**：118 个 NotImplemented 逐域定生死——SaaS/marketplace/tree/scenario/EU registry 维持 v3「砍掉」结论并**删代码删路由**（而非留着 501）；保留域（ERP/supplier 等确有 B 端前景的）降级为「不注册路由 + 文档标注」 | §1.2 stub 实测；v3 方案 §3 砍掉结论；死面 = 攻击面 + 评审信任损耗 | v3 调研结论（盘上 deliverables/） | M | P0-01 | `stub_handlers.go` 删除或瘦身为 0 个 501；契约审计孤儿路由数下降 ≥50% |
| P1-03 | 功能/增长 | **积分-兑换价值闭环补强**：打通「投递→核验→碳/积分→商城兑换/权益」全链路的最短路径短板（先修通，不谈新增）；把碳当量对照与因子版本披露上 C 端（防漂绿信任赤字的差异化表达） | §2.3 价值闭环/消纳渠道是行业共性瓶颈；§2.2 信任赤字 = 差异化机会 | 现有 mall/carbon 域代码 | M–L | P0-04（死面清完才知道真实闭环边界） | 从投递到兑换的 e2e 路径在测试环境可手工走通；因子来源/版本在履历页可见。**诊断已完成：7 个断点 + 3 点最小闭环（M1 扣分/扣库存、M2 自提码/归属、M3 供给显式化），见 `docs/plans/p1-03-points-exchange-closure-2026-11-03.md`** |
| P1-04 | 质量 | **i18n 收口**：把在制品 i18n store 改动闭环（store 契约 + 页面调用 + 测试三方对齐），并将「新增页面键」纳入 CI 缺键检查（现有 i18n.test.js 模式复用） | §1.3 22 个红测主因 | 现有 i18n.js/i18n.test.js | S | P0-01 | `vitest run` 0 失败；新增页面不再引入 store 契约漂移 |
| P1-05 | 功能 | **AI 识别可用性路线**：短期保证 503 诚实契约的测试覆盖（test_ai_honesty_red.py 已存在，纳入 CI）；中期 YOLOv8n→YOLO11s/26 升级评估 + 校园领域数据采集微调 + 低置信人工复核样本回流 | §1.3 部署矛盾；§2.4 YOLO 代际差 | ultralytics 官方升级路径 + TACO/SortWaste（§2.4） | L | P0-05 | AI 诚实性测试进 CI；升级评估结论入库（做/不做+数据量门槛） |
| P1-06 | 合规/功能 | **DPP 实现与已发布 EN 18219:2026 复核对齐**：逐条比对 `internal/domain/dpp` UPI 实现与正式标准（5 种载体、自签发条款），差异出报告；参考 OpenEPCIS DPP-Ready 映射层校准 JSON-LD 输出 | §2.1 标准已正式发布，项目实现基于预发布理解 | OpenEPCIS DPP-Ready（Apache-2.0，§2.5） | M | 无 | 复核报告入库；`pkg/dppval` 三态验证对标准字段无缺口 |
| P1-07 | UX | **核心链路 UX 无短板**：投递→核验→反馈延迟 <1.2s（校园实证阈值），履历页 EPCIS 式时间轴 + 碳当量可视化 + 一键分享海报（F6/F7 在制品收口后验收）；徽章/积分不做通胀式发放 | §2.3 实证；v3 §2.4 校园游戏化实证 | 现有 SharePoster/echarts | M | P0-01、P1-04 | 真机走查：关键反馈可感知延迟达标；分享海报可生成可保存 |

### P2 — 扩展（前两层稳定后才动）

| 编号 | 类别 | 做什么 | 为什么 | 复用来源 | 工作量 | 依赖 | 可验收标准 |
|---|---|---|---|---|---|---|---|
| P2-01 | 功能 | 真小程序化实施（若 P1-01 ADR 结论为「做」） | 分发与微信生态分享链路 | uni-app x（§2.5） | L | P1-01 | 微信小程序开发者工具可运行核心三页 |
| P2-02 | 工程 | MySQL 5.7→8.0 升级（dump→换镜像→restore） | 5.7 EOL（compose 内自书） | 官方升级路径 + P0-06 迁移体系 | M | P0-06 | `MYSQL_IMAGE=mysql:8.0` 起栈后核心接口 200 |
| P2-03 | 工程 | vue-tsc 从报告态转硬门禁（先清零存量报错） | CI 已铺垫（continue-on-error: true） | 现有 CI 配置 | M | P1-04 | CI 中 typecheck 无 continue-on-error 且绿 |
| P2-04 | 商业化 | 商业化最小验证：选 1 个真实校园/赛事客户跑通「举证服务」付费闭环（先有 1 个付费事实，再谈 SaaS 定价页） | §2.6 推断需验证；先验证再建设 | 现有 competition 证据包 | L | P1-03 | 1 份真实交付物 + 客户反馈记录入库 |
| P2-05 | 工程/可观测 | Grafana 看板入库（dashboards 目录 provisioning）+ 核心告警规则（5xx 率、race 相关崩溃、AI 503 率） | 监控面板目前靠手工配置，不入库即漂移 | prometheus/grafana 官方 provisioning | S–M | 无 | `docker compose up grafana` 后看板自动出现 |

---

## 4. 第一批落地建议（为什么是这些）

**第一批 = P0-01 + P0-02 + P0-03 + P0-04 + P0-07**（5 项）。

理由（第一性原理 + 奥卡姆剃刀）：

1. **P0-01（在制品收尾）是万有引力前置**：工作区 100+ 文件不可构建的烂尾不收，任何后续改动都无法验证、无法归因。它不是「最值钱的事」，但它是让其他所有事变得可做的一件事。
2. **P0-02（race）+ P0-03（lockfile）= 恢复 CI 最小可信防线**：两个都是 S/M 级小改动，直接把「四道门禁同时红」恢复为「核心门禁可绿」。没有绿基线，「质量」二字在本项目就是修辞。
3. **P0-04（契约缺口清零+摘 continue-on-error）是「诚实化」的最高杠杆**：45 vs 2 的口径漂移说明门禁早已形同虚设；清零缺口 + 摘掉豁免，是把「看起来有工程纪律」变成「真的有」的一步。同时它强制处理 C 端死页面，直接砍掉最大的「表面面积泡沫」。
4. **P0-07（docs 入库 + README）成本最低、风险敞口最大**：R8–R19 全部知识资产不在版本控制里，一次误删/一次磁盘故障就是不可逆损失；README 是新成员（含后续 AI 棒次）的唯一入口。
5. **刻意不放进第一批的**：goose 迁移（P0-06，重要但 L 级，且依赖干净基线）、AI 升级（P1-05，数据门槛未到）、真小程序化（P2-01，先决策后实施）。**先把地基打实，再谈价值增量——顺序错了全是白干。**

---

## 5. 对抗性审查（自我反驳）

1. **「再写一份改进方案」本身就有自嗨嫌疑**：仓库已有 R10/R14/R18/R19 四轮改进方案 + v3 调研，而 118 个 501 一个没少、CI 缺口从 2 漂到 45。**本方案的对策：第一批 5 项全是修复/收尾/入库，零新功能；本方案的成功标准不是文档被夸，而是下一棒次 git log 里出现 P0-01~P0-04 的提交。**
2. **可能砍掉/推迟的伪需求**：真小程序化（P2-01）可能是伪需求——若实际使用场景就是「活动现场扫码 + 微信内打开」，H5 足够；故先 ADR 决策（P1-01）而非直接投入。SaaS 多租户/marketplace/tree-project 维持 v3「砍掉」结论，本方案不翻案。
3. **会引入维护负担的项**：uni-app x 迁移 = 双端构建链维护（故 P2 + ADR 前置）；goose = 引入 DBA 纪律成本（但 AutoMigrate 的隐性成本已更高，值）；OpenEPCIS 全量集成过重——**只做映射层参考，不自建平台、不接 registry**。
4. **明确不做**（本轮重申）：不新增无调用方端点；不接 EU registry；不上 Redis（无场景，compose 已删过一次）；不以测试数量替代测试质量；不在本阶段改业务代码。
5. **本方案的局限（诚实声明）**：① 健康度实测基于含未提交改动的工作区，HEAD 纯净态的 race/lockfile 两项已确认为 HEAD 缺陷，其余红测归属在制品（P0-01 后需复测校准）；② 商业化路径（§2.6）为推断，未做客户访谈；③ 竞品调研以公开报道为限，未做一手用户访谈。

---

## 6. 外部来源清单（均于 2026-11-02 访问）

已核实（正文已引用）：
- https://knowledge.bsigroup.com/products/digital-product-passport-unique-identifiers
- https://www.eudigitalproductpassport.org/updates/dpp-standards-official-journal
- https://www.eudigitalproductpassport.org/updates/cencenelec-dpp-standards
- https://single-market-economy.ec.europa.eu/single-market/digital-product-passport_en
- https://openepcis.io/docs/digital-product-passport/ 、https://openepcis.io/blog/dpp-stack-for-agents/
- https://www.aihuishou.com/about-us/ 、https://imgs-b2b.100ec.cn/detail--6663199.html 、https://m.takefoto.cn/news/2026/03/30/11659642.shtml 、https://www.shrsk.com/
- http://m.toutiao.com/group/7644043328870285867/ 、https://www.ggj.gov.cn/qx/qxllyj/202509/t20250909_48361.htm
- https://pdf.hanspub.org/ecl_2314508.pdf 、http://m.toutiao.com/group/7696185972198883876/
- https://crackandreveal.com/en/blog/gamification-customer-retention-8-techniques-that-cut-churn 、https://techround.co.uk/other/product-tricks-keep-users-coming-back/
- https://pdfs.semanticscholar.org/26f5/7436972a02b653c49e2b4fec7afd8bae673d.pdf 、http://tacodataset.org/ 、https://arxiv.org/html/2601.02299v1
- https://www.bytebase.com/blog/top-database-schema-change-tool-evolution/ 、https://joestump.github.io/claude-ops/docs/adrs/adr-0021/
- https://pkg.go.dev/github.com/coder/websocket 、https://ross.abutalabs.com/products/websocket
- https://doc.dcloud.net.cn/uni-app-x/mp/

推断项已在 §2.6 单独标注。

---

*棒次交接说明：本方案基于的工作区现场（未提交在制品）保持原样未动；下一棒次请从 P0-01 开始，并复测 §1.3 全部门禁以校准基线。*

---

## 7. 实施轮进度回写（2026-11-02，第一实施轮）

本轮按固定顺序执行 P0-01 → P0-02 → P0-03 → P0-04 → P0-07。门禁实测，未臆测。

| 子项 | 状态 | 提交 | 关键证据 |
|---|---|---|---|
| P0-01 在制品收尾 | ✅ 完成 | `cb6c744`（前端修复）`070816d`（backend）`d65a3cf`（ai-inference）`770f774`（infra+误提交清理） | vitest 22 红→460/460 绿；覆盖率 92.8/80.9/86/92.8 过门禁；vite build 恢复。重要发现：273 项「未提交改动」大部分是**陈旧索引与 HEAD 背离**（磁盘实况≈HEAD），真实增量远小于表象；两次误提交产物（`backend/coverage`、`__pycache__`）已在 770f774 移除并补 .gitignore |
| P0-02 ws 数据竞争 | ✅ 完成 | `8132e5f` | `go test -race ./internal/ws/...` ok（92.0% 覆盖）；修复 = sync.RWMutex + 无锁内部版拆复用，持锁期间只做非阻塞操作 |
| P0-03 lockfile 失配 | ✅ 完成 | `ab33ad6` | `pnpm install --frozen-lockfile` exit 0；diff 仅 1 行（vite 说明符 ^5.0.0→^5.4.21） |
| P0-04 契约清零+摘豁免 | ✅ 完成 | `59109cc` | `audit_contract.py --strict` exit 0（45→0：44 条 C 端死面整组删除 −3088 行；1 条 Gin 通配符扫描器口径修正）；ci.yml contract-audit 摘除 continue-on-error |
| P0-07 docs 入库+README | ✅ 完成 | `d6da3d7` + 本提交 | 77 个文档/交付物入库；新建 README.md（唯一事实入口） |

### 本轮结束后基线状态（实测）

| 门禁 | 状态 | 备注 |
|---|---|---|
| `go build` / `go vet` | ✅ 绿 | — |
| `go test -race ./...` | ❌ **仍红**（非 race） | `internal/handler` 的 `stub_handlers_test.go` 约 40 例断言 200 撞上 501 桩、`internal/contract_r12` 2 例 JSON-LD 期望 200 撞 501——**HEAD 遗留（f1c4f01 即红），与 118×501 桩体同源**，处置=P1-02（按 `internal/qagate` 裁定③：逐条实现或 501，且禁止为桩写契约测试刷覆盖率——该测试文件本身即待裁定对象） |
| C 端 install/vitest/build | ✅ 绿 | 460/460；frozen-lockfile 可装 |
| 后台 vitest/build | ✅ 绿 | 51/51 |
| `audit_contract.py --strict` | ✅ 绿 | 0 缺口，123 孤儿（告警） |
| AI 服务 | ⚠️ 未动 | P0-05（伪包/默认密钥/DEVICE）留待下一轮 |

### 下一轮起手项（建议顺序）

1. **P1-02 501 桩体处置**（含 stub_handlers_test.go 与 contract_r12 红例的裁定）——这是 `go test -race` 转绿的唯一剩余障碍。
2. **P0-05 ai-inference 排毒三件套**（requirements 伪包、config.yaml 默认密钥、DEVICE 与 compose 对齐）。
3. **P0-06 goose 迁移**（解除「APP_ENV 必须 development」反模式）。
4. P1-04 i18n 收口复核（本轮已修 store/测试，缺键 CI 检查未做）。

---

## 8. 第二实施轮进度回写（2026-11-02，P0-05 → P0-06 → P1-02）

| 子项 | 状态 | 提交 | 关键证据 |
|---|---|---|---|
| P0-05 ai-inference 排毒 | ✅ 完成 | `f42493f` | pytest 10/10；临时脚本断言 env 覆盖与 device 解析全对；无 GPU 无权重冒烟 readiness 明确 503 degraded。顺带修 `operationId`→`operation_id`（fastapi 0.141 启动即崩的跨版本地雷） |
| P0-06 goose 迁移 | ✅ 完成 | `91678df` | baseline 00001 包裹原 AutoMigrate 43 模型（goose Go migration）；sqlite 实测空库建表 + 版本表记录 + 二次执行幂等；全量 go test 无新增失败（goose 顺带升级 modernc.org/sqlite 已复验） |
| P1-02 ADR + 首批切片 | ✅ 完成 | `f6747ab`（ADR）`6e333aa`（实现）`cf7b881`（断言更正） | ADR-025 三通道裁定 13 域；切片 = DPP 验证链 3 端点；全量 race 实测：无 DATA RACE，红例 120→115（contract_r12 全绿，handler 118→115，只减不增） |

### 第二轮回结束后基线状态（实测）

| 门禁 | 状态 | 备注 |
|---|---|---|
| `go build` / `go vet` | ✅ 绿 | — |
| `go test -race ./...` | ❌ 红 115 例（声明式遗留） | 全部位于 `internal/handler` 的 stub 红墙；**contract_r12 已转绿**；无 DATA RACE；归属 ADR-025 §3 后续批次（BatchPassport CRUD 5、Task/Planet 9、CarbonHub 2、Scenario 5、CarbonAsset 10、Marketplace 15、SaaS 17、Supplier 19、ERP 14、BOM 9、TreeProject 7、ShareToken 3） |
| C 端 install/vitest/build | ✅ 绿 | 本轮未触碰前端（460/460 状态沿用） |
| 后台 vitest/build | ✅ 绿 | 同上 |
| `audit_contract.py --strict` | ✅ 绿 | 本轮后端路由未增删（实现的是已注册桩），契约面不变 |
| AI 服务 | ✅ 可启动且明确降级 | P0-05 验收达成；权重/领域数据微调仍是 P1-05 |

### 第三轮起手项（建议顺序）

1. **P1-02 批次二**：BatchPassport admin CRUD（5 例）+ Task/Planet（9 例）——服务层已就绪，同为 A 通道。
2. **B 通道四域**（CarbonHub 2、SaaS 17、Supplier 19、ERP 14）断言更正为 501+机器可读码（单提交，引 ADR-025 §4）。
3. **C 通道四域**（Scenario 5、CarbonAsset 10、Marketplace 15、TreeProject 7）删除路由+handler+桩测试（单提交，引 ADR-025 §3）。
4. P1-04 i18n 缺键 CI 检查。

---

## 9. 第三实施轮进度回写（2026-11-02，P1-02 清账）

红例曲线（全量 `go test -race ./...` 实测）：**115 → 101 → 47 → 12 → 0**。

| 批次 | 提交 | 结果 |
|---|---|---|
| A 批次二（BatchPassport CRUD 5 + Task/Planet 9 接线） | `b3baa63` | 115→101；Planet/ShareToken 引入 carbonOf 函数值注入模式（诚实数据源） |
| B 通道（CarbonHub/SaaS/Supplier/ERP 52 例断言更正） | `7e1f463` | 101→47；统一 `assertNotImplemented501`（501+5100+端点自报），未删测试 |
| C 通道（Scenario/CarbonAsset/Marketplace/TreeProject 删除） | `bdf1964` | 47→12；删前核查三证齐全（前端零引用/跨包零依赖/脚本无引用）；−561 行；孤儿路由 123→93 |
| A 批次三（ShareToken 3 + BOM 9 接线） | `dcbc8ab` | **12→0，红墙清零**；ShareToken 用 sqlite 内存库+真实仓储，BOM 用真实内存服务，均含 404 负空间断言 |
| ADR-025 执行记录同步 | 本提交 | 状态改「全部落地」；计数勘误（Marketplace 14/CarbonAsset 9/C 35）；遗留事项三条 |

**被改判的域**：无。C 通道四域核查均成立，无一需要由 C 改判 A/B。

### 本轮结束后基线状态（全部门禁实测）

| 门禁 | 状态 | 备注 |
|---|---|---|
| `go build` / `go vet` | ✅ 绿 | — |
| `go test -race ./...` | ✅ **全绿（EXIT=0）** | 覆盖率 89.1%，无 DATA RACE；自 R20 基线以来首次 |
| C 端 install/vitest/build | ✅ 绿 | 本轮未触碰前端 |
| 后台 vitest/build | ✅ 绿 | 同上 |
| `audit_contract.py --strict` | ✅ 绿 | 0 缺口；孤儿路由 93（123→93） |
| AI 服务 | ✅ 可启动且明确降级 | — |

### 第四轮起手项（建议顺序）

1. **i18n 缺键 CI 检查**（P1-04，本轮明确推迟）。
2. 四个无引用 service 包（scenario/carbon_asset/marketplace/treeproject）最终处置 ADR。
3. `stub_handlers.go` 重命名/拆分（名称已不符实；结构性整理，非功能）。
4. P1-05 AI 模型路线（YOLOv8n→新代际评估 + 领域数据）。

---

## 10. 第四实施轮进度回写（2026-11-03，收口 + 决策）

| 子项 | 提交 | 关键证据 |
|---|---|---|
| P1-04 i18n 缺键 CI | `e469d26` | 门禁脚本（node 零依赖，检查代码引用键×四语言 + 语言间平整）；存量 **61 条**（41 dpp.*@zh-CN + 15 points_ledger + 4 trace + 1 saas，en/ja/ko 侧缺失）入棘轮基线只减不增；负空间自证（删基线一条→exit 1 指认该键）；CI C 端矩阵硬门禁；未动 fallback 与任何文案 |
| 四孤儿包 ADR-026 + 删除 | `d804238` + `7e171b5` | 判据：P1/P2 零依赖条目 + 2766 行死代码 + 维护成本；三证核查（跨包/前端/脚本引用均零）；−3140 行；race 保持 EXIT=0 |
| stub_handlers.go 拆分 | `21dac31` | 拆为 10 文件：7 个真实现域文件 + `pending_handlers.go`（501 正名「声明式未开放」）+ 测试同拆；函数数对账 93=93；qagate 扫描口径随迁移（stubFile 常量）；race EXIT=0 保持 |
| P1-05 ADR-027 AI 路线 | `87f7ddd` | 许可证核心事实：Ultralytics 官方页明示训练代码与产出模型（含自训练）默认 AGPL-3.0，SaaS/API 需企业版；ONNX 导出不构成豁免；裁定「评估期双轨迁移 RT-DETR(Apache-2.0)，不达标评估企业版」，迁移面仅 engine.py 两函数 |

### 本轮结束后基线状态（全部门禁实测）

| 门禁 | 状态 |
|---|---|
| `go build` / `go vet` | ✅ 绿 |
| `go test -race ./...` | ✅ 全绿（EXIT=0，拆分/删包后复跑确认） |
| C 端 install/vitest/build | ✅ 绿 |
| 后台 vitest/build | ✅ 绿 |
| `audit_contract.py --strict` | ✅ 0 缺口 |
| `check_i18n_keys.mjs` | ✅ 新增第六道门禁：存量 61 基线内零新增 |

### 第五轮起手项（建议顺序）

1. README 增补 AI 组件 AGPL 状态说明（ADR-027 §3.1，把风险显性化到入口文档）。
2. rfdetr 环境评估 + TACO 基准对比脚本（ADR-027 §4）。
3. i18n 存量缺键修复批次（61 条基线收敛，可优先 dpp.title——唯一直接用户可见）。
4. P1-01 C 端形态 ADR（H5 vs uni-app x，最后一项未决路线决策）。

---

## 11. 第五实施轮进度回写（2026-11-03，收口 + 决策）

| 子项 | 提交 | 关键证据 |
|---|---|---|
| README 风险显性化 | `cd42359` | AGPL 三事实（自训练权重也算/SaaS 需企业版/ONNX 不豁免）+「无 LICENSE 文件」开放项写入 README；不代选许可证 |
| rfdetr 评估 | `802ff1a` | 隔离 venv 实测（未污染主依赖）：能装（59 包/venv 1.1GB/权重 355MB）但 **RFDETRBase CPU 单张 16.6–41.6s、Nano 3.4–54.2s 不稳** → 超 <1.2s 阈值出局；ADR-027 §7 修订目标栈为 NanoDet/PicoDet 优先；交付 `ai-inference/benchmarks/taco_benchmark.py` 同口径基准脚本 |
| i18n 收敛批次一 | `207565b` + `da2df93` | 补 zh-CN `dpp.*` 41 键（唯一直接用户可见缺键），基线 61→20；vitest 460/460 保持；剩余 20（15 points_ledger + 4 trace + 1 saas）属批次二 |
| P1-01 ADR-028 | `857a26c` | 量化裁定：68 vue-router 点 + 26 vant 文件 + 460 例 jsdom 测试基建 vs 未验证的小程序渠道需求 → **维持 H5 单端**，写明 3 条重估触发条件与适配层纪律 |

### 本轮结束后基线状态（全部门禁实测）

| 门禁 | 状态 |
|---|---|
| `go build` / `go vet` / `go test -race ./...` | ✅ 全绿（EXIT=0） |
| C 端 install/vitest/build | ✅ 460/460 |
| 后台 vitest/build | ✅ 51/51 |
| `audit_contract.py --strict` | ✅ 0 缺口 |
| `check_i18n_keys.mjs` | ✅ 基线 20 内零新增 |

### 第六轮起手项（建议顺序）

1. NanoDet/PicoDet 评估（复用 `taco_benchmark.py`，先过延迟关 <0.5s 再过 mAP 关）。
2. i18n 基线收敛批次二（points_ledger/trace/saas 共 20 条，en/ja/ko 补译或裁定命名空间归属）。
3. `frontend-mini-program/package.json` 的「微信小程序」不实描述更正（ADR-028 §4）。
4. LICENSE 选型议题提交主理人决策（README 开放项，属商业决策）。

## 12. 第六实施轮进度回写（2026-11-03，模型评估 + i18n 批次二 + 形态描述）

| 子项 | 提交 | 关键证据 |
|---|---|---|
| 模型评估（NanoDet/PicoDet） | 见本轮 ADR 提交 | 隔离 venv 同口径 301 图：NanoDet 均值 1.101s/p95 4.359s/中位 0.373s；PicoDet 均值 0.613s/p95 0.808s/中位 0.575s → **两者均未过 <0.5s 延迟关**（PicoDet 稳定超标 98%，NanoDet 稳态达标但 36% 尖峰）。mAP@0.5 参考值 0.1302 vs 0.1001。详见 ADR-027 §8 |
| i18n 批次二 | `aea6d8f` | 6 键补译 en/ja/ko + 14 条零引用死键删除（`trace.share_feature_developing`、`points_ledger` 12 键，grep 证据在提交说明）；**基线 20→0**，vitest 460/460 |
| 形态描述更正 | `da8cdd8` | `frontend-mini-program/package.json` description 改为「C 端 H5（微信内可用）」；name/构建配置未动 |
| 注释层同类不实表述 | 见本轮 docs 提交 | `.github/workflows/ci.yml`、`.github/dependabot.yml`、`backend/Dockerfile` 三处「微信小程序」注释口径统一为 H5；历史 PRD/forge 档案按 README 口径优先条款保留 |

### 模型评估的处理原则（重要）

- 不写迁移方案：两个候选都停在延迟关，按 ADR-027 §3.4「不达标不勉强换」执行，
  `engine.py` 未改、主项目依赖零改动（`ai-inference/requirements.txt` 无 diff）。
- 不调低标准：阈值仍为「均值 <0.5s 且 p95 <0.5s」，未改图集、未裁慢样本、未换输入尺寸。
- 环境噪声如实标注：NanoDet 的尖峰经实测定位为 Windows 混合架构调度惩罚（紧循环 0.21–0.27s
  vs 空闲后 10–500 倍），故其数据只作「待 Linux 独占核复测」记录，不当作结论。
- 下一候选排序：NanoDet-Plus-m @416（最可行）→ PicoDet 变体（低可行性）→
  ultralytics 企业版采购（兜底）。NanoDet-Plus-m-1.5x 明确不可行。

### 本轮结束后基线状态（门禁实测）

（见下方收尾实测记录；四项保持全绿）

### 第七轮起手项（建议顺序）

1. NanoDet-Plus-m **@416** 同机复测（延迟 + mAP），作为独立口径记录；仍不过则落
   「Apache-2.0 CPU 候选在本机均未达标」结论，转入企业版采购评估。
2. LICENSE 选型议题提交主理人决策（商业决策，非工程可自决）。
3. AI 侧「无权重 → 诚实 503」现状在生产部署前的灰度验证清单（ADR-027 §5 后果项）。
