# 塑链 R17 · C 端数字产品护照（DPP）扫码验证 — 产品规格文档（PRD）

> 文档类型：功能 PRD（背景 Why + 现状对齐 + 开源参考 + 用户故事 + 需求池 + 非目标 + 指标 + 风险 + 验收 + UI）
> 关联后端能力：S25 eIDAS 印章 / S26 OpenDPP JSON-LD / S27 OpenDPP 校验 / S29 DPP 联合验证端点
> 产出角色：产品经理（产品通）
> 语言：中文

---

## 一、背景与问题（Why）

### 1.1 外部法规驱动（已联网核实，2026-08-17）

- **EU ESPR**（`Regulation (EU) 2024/1781`）已于 **2024-07-18** 生效，取代 2009 Ecodesign Directive。DPP 是其中的旗舰工具，要求几乎所有投放欧盟市场的物理产品携带数字护照，通过数据载体（QR，委员会推荐 **GS1 Digital Link**）访问（Article 10）。
- **EU 中央注册系统（Central Registry）已于 2026-07-19 上线**，但仅作"公共索引 + 存在性证明"——只存唯一标识符、责任经济运营商、产品分类、带时间戳的哈希，不托管全量数据。这恰好与塑链"数据自托管 + 本地双签验真"的架构一致（去中心化存储 + 存在性证明）。
- **强制时间线（category-by-category）**：电池护照 **2027-02-18** 率先强制（>2kWh 工业电池、EV、LMT）；2027 纺织/服装、铝、轮胎、显示器；2028 家具、电子电气设备；2029–2030 剩余品类。
- **六项欧洲协调标准已于 2026-05 发布**：EN 18216（数据交换协议）、EN 18219（唯一标识符）、EN 18220（数据载体）、EN 18221（存储与持久性）、EN 18222（生命周期管理 API）、EN 18223（系统互操作性）；**数据完整性 EN 18246、访问控制 EN 18239 于 2026-09 发布**。
- **UNTP（联合国透明度协议）** 提供底层中立"数字管道"：W3C Verifiable Credentials 2.0 + DID + JSON-LD；**eIDAS2** 提供使护照数据具备法律有效性的信任服务。

### 1.2 内部能力闲置（核心痛点）

塑链后端已建成完整的"DPP 数据 + 双签章验真"能力：

| 能力 | 位置 | 状态 |
|---|---|---|
| DPP 查询（含 GB/T 24067 合规元数据） | `GET /cert/chain/dpp/:batch_no`（S25/S27） | ✅ 已落地 |
| DPP 联合验证（seal/eidas/content 三态） | `GET /cert/chain/dpp/:batch_no/verify`（S29） | ✅ 已落地 |
| GS1 Digital Link 解析（扫码入口） | `GET /cert/chain/dpp/gs1`（S25） | ✅ 已落地 |
| JSON-LD 语义化（机器可读） | `GET /cert/chain/dpp/:batch_no/jsonld`（S26） | ✅ 已落地 |
| eIDAS AdES + HMAC 双签章 | `pkg/eidas` + `pkg/certseal`（S23/S25） | ✅ 已落地 |

但**终端消费者没有任何界面可以使用它**。现有前端 `VerifyScan.vue` 是回收员扫码核销"用户投递码"（调用 `verifyDelivery`，与 DPP 无关），`VerifyReport.vue` 是异常上报页——两者都不展示产品数字护照。结果是：塑链手里握着评委眼里"链路最硬"的 DPP 信任能力，却无法转化为用户可感知、可验证的价值，也无助于赛事评审最看重的"落地实效"维度。

### 1.3 一句话问题

> 消费者拿到一件带码的产品，无法"扫一下就知道它是谁造的、碳足迹多少、印章真不真"。这正是 ESPR 赋予消费者的权利，也是塑链技术能力价值变现的最后一公里。

---

## 二、现状对齐（务必复用，不新建平行体系）

### 2.1 后端接口（已核查，文件:行号）

| 接口 | 位置 | 返回结构 | 本功能复用方式 |
|---|---|---|---|
| `GetDPP` | `backend/internal/handler/batch_passport_handler.go:89` | `BatchPassportView`（见下） | **护照展示数据源** |
| `VerifyDPP` | `backend/internal/handler/batch_passport_handler.go:294` | `{dpp, seal_valid, seal_algo, eidas_valid, content_valid}` | **信任徽章数据源** |
| `ResolveGS1DPP` | `batch_passport_handler.go:526`（`/cert/chain/dpp/gs1`） | GS1 URI → batch_no / product_id | **扫码入口** |
| `GetDPPJSONLD` | `batch_passport_handler.go:528`（`/cert/chain/dpp/:batch_no/jsonld`） | 内容协商 `application/ld+json` | 未来机器可读扩展（P2） |

### 2.2 `BatchPassportView` 字段（已核查，`batch_passport_service.go:73`）

基础：`batch_no`, `product_name`, `product_id`(GTIN-14), `registry_id`, `material_type`, `input_kg`, `output_kg`, `recycled_content_pct`, `carbon_footprint_kg`
认证：`certified`(*bool), `cert_no`, `cert_type`
印章：`seal_hash`, `algo`, `eidas_seal_hash`(omitempty)
状态：`status`, `created_at`, `updated_at`
GB/T 24067-2024 合规元数据（有则展示）：`boundary`, `standard_version`, `pcr_reference`, `uncertainty_note`, `cutoff_note`, `allocation_method`, `primary_data_pct`, `temporal_scope`, `geo_scope`, `biogenic_carbon_kg`

> 结论：本功能**不新增任何后端签署/存储能力**，纯前端 + 接口编排。新增一个 C 端页面（建议 `DPPScan.vue`），把已有端点编排成消费者可懂的"护照 + 验真"体验。

### 2.3 前端现有页面（已核查，`frontend-mini-program/src/pages/`）

- `VerifyScan.vue`：已有 `wx.scanCode` + 手动输入 + URL 码提取（`extractCode`）逻辑——**扫码壳可复用**，但其业务是回收员核销，不能在其内塞 DPP 展示（职责混杂）。建议**新增 `DPPScan.vue`**，复用扫码与码解析工具函数。
- `Trace.vue`：C 端溯源页（产品流转时间轴）。DPP 扫码验证可作为其"权威信任层"入口，但本 PRD 以独立扫码页为主，避免与既有溯源耦合过重。
- `VerifyReport.vue`：异常上报，**与本功能无关，不改造**。

---

## 三、开源参考与借鉴（已联网核实 2026-08-17）

1. **UNTP / OpenEPCIS（GS1 Digital Link + 内容协商）**
   - 范式：产品印 GS1 Digital Link URI（如 `https://id.gs1.org/01/09506000123457/21/ABC123`），扫码返回 URL，内容协商按 `Accept` 头返回 HTML（人读）/ JSON-LD（机读）。**零门槛**：不需 App、不需注册、不需专有读取器。
   - 借鉴：① 复用塑链已有 `ResolveGS1DPP` 做扫码入口；② 复用 `GetDPPJSONLD` 为未来机器可读扩展留口；③ 消费者体验走"扫码即看"，不强制登录。

2. **Arianee（生产级 DPP 平台，2018 起 340 万护照，50+ 品牌）**
   - 借鉴：把护照做成**品牌化、消费者友好、可浏览**的界面，而非原始数据表。塑链展示层需做"翻译"，把 `carbon_footprint_kg` 变成人话（如"相当于种植 N 棵树"的善意类比，但**不夸大**）。

3. **passportcraft 案例研究（2026）**
   - 三层访问（公开/受限/机密）、品牌化网页、互动工具（保养提示/转售链接）。
   - 借鉴：本功能聚焦**公开层**（材质/碳足迹/再生成分/合规元数据），受限层（供应链节点明细）列为后续，符合 EN 18239 RBAC 精神——不泄露商业机密。

4. **EN 18246（数据认证、可靠性与完整性，2026-09 发布）**
   - 防篡改加密验证机制。塑链 `pkg/certseal`（HMAC）+ `pkg/eidas`（AdES）双签即此标准的落地；本功能将其结果（`seal_valid`/`eidas_valid`）呈现为消费者信任信号——**这是把标准变成用户语言的关键一环**。

5. **EU 中央注册系统（2026-07-19 上线）**
   - 仅作索引（UPI + 责任运营商 + 分类 + 哈希），不存全量数据。借鉴：塑链 DPP 数据自托管、验真靠本地双签，不依赖外部注册系统——架构一致（去中心化存储 + 存在性证明），为未来 P2 锚定 EU Registry 预留位置。

---

## 四、产品目标与用户故事

### 4.1 一句话目标

**让消费者"扫一下产品上的码"，即可在微信里看到该批次数字产品护照（材料/碳足迹/合规），并实时看到 eIDAS+HMAC 双签章的验真结果——把塑链已建成的 DPP 信任能力转化为终端用户可感知、可验证的价值。**

### 4.2 量化价值（3 条，含基线/目标）

1. **信任可见**：带码产品的 DPP 扫码可验真率达到 **100%**（只要印章已签发，C 端必然呈现验真状态，不出现"有数据无验真"的半成品）。基线=0（功能未上线）。
2. **零摩擦访问**：从扫码到护照首屏渲染 **≤ 1.5s（P95，含一次 `/verify` 调用）**；支持手动输入 batch_no 兜底（无码/码损场景）。基线=无此能力。
3. **合规对齐**：C 端展示字段对齐 ESPR 公开层（材质/碳足迹/再生成分/合规声明），为 **2027 欧盟市场接入**预备前端能力。

### 4.3 用户故事（三类视角）

- **C 端消费者（普通用户 / ESG 关注者）**：As a 消费者，I want 扫一下产品上的码就看到它是谁造的、用了多少 recycled 材料、碳足迹多少、印章真不真，so that 我能判断这是不是真的环保产品、避免漂绿。
- **出口 / 品牌企业（塑链 B 端客户）**：As a 品牌方，I want 我的产品护照能被终端消费者扫码验证，so that 我的 ESG 背书能被市场直接看见，支撑欧盟市场准入。
- **平台运营**：As a 平台运营，I want C 端验真页展示的字段与后端 DPP 字段一一对应且可审计，so that 对外展示的数据与系统真源一致，经得起评委/监管追问。

---

## 五、需求池

### P0（MVP 必须）

- **FR-1 扫码入口**：支持微信 `wx.scanCode` 扫码；识别 GS1 Digital Link URI（`?batch=` 或路径参数）与塑链自有码；码损/无码时提供手动输入 `batch_no`/GTIN 兜底（复用 `VerifyScan` 既有 `extractCode` 逻辑）。
- **FR-2 护照展示**：调用 `GetDPP`，展示产品名、GTIN、材质、输入/输出重量、再生成分%、碳足迹、认证状态（`certified`/`cert_no`/`cert_type`）。
- **FR-3 信任徽章**：调用 `VerifyDPP`，将 `seal_valid`/`eidas_valid`/`content_valid` 翻译为三态徽章（✅ 来源已认证 / ✅ 未被篡改 / ✅ 内容完整），并给出 `seal_algo` 的消费者可读说明（如"eIDAS 高级电子印章 + HMAC 服务端锁"）。
- **FR-4 验真失败处理**：任一验证为 false 时，徽章转红并提示"此护照验真未通过，请勿轻信"，**不隐藏数据但明确警示**（fail-visible，对齐后端诚实降级纪律）。
- **FR-5 合规元数据展示**：当有 GB/T 24067 数据时（`boundary`/`standard_version`/`pcr_reference` 等），展示"依据 GB/T 24067-2024 碳足迹核算"标识与关键字段。
- **FR-6 加载 / 错误 / 空态**：Skeleton Loading（对齐路线图 U1）、网络错误重试（U2）、未找到护照（404）的空态引导（U3）。

### P1（增强）

- **FR-7 公开层 / 受限层分层**：按 EN 18239 精神，C 端仅展示公开层；受限数据（如供应链节点明细）加"需授权"占位，不泄露（不伪造"无数据"）。
- **FR-8 分享**：生成护照验真卡片（含印章状态），可分享至微信（参考路线图 F2 社交分享）。
- **FR-9 扫码历史**：本地缓存最近扫码的护照（`idb-keyval`，参考路线图本地存储），离线可回看。
- **FR-10 多语言**：护照关键字段中英双语（欧盟市场预备）。

### P2（后续，标注依赖）

- **FR-11 JSON-LD 视图**：调用 `GetDPPJSONLD`，提供"机器可读"开关，供第三方/监管系统核验。
- **FR-12 EU 中央注册系统对接**：将塑链 DPP 哈希锚定到 EU Registry（架构预留，依赖 ADR-023 外部 QSeal/LTV 与合规流程）。
- **FR-13 受限层角色授权**：企业/监管扫码后查看受限数据（依赖鉴权体系扩展）。

### NFR（非功能需求）

- **NFR-1 性能**：首屏 ≤ 1.5s P95；`/verify` 接口 P99 < 500ms（后端既有指标，S22 已埋点）。
- **NFR-2 安全（待确认，见 §十）**：C 端调用公开端点需解决鉴权——新建**小程序专用只读 token**（不暴露 admin key），或评估将 DPP 公开读端点改为无需 key（DPP 本就公开可读，符合 ESPR 公开层，但需限流防滥用）。
- **NFR-3 无障碍**：遵循 UX-6/UX-7（对比度 ≥ 4.5:1、字号缩放、减弱动效），扫码页按钮触控 ≥ 44×44px。
- **NFR-4 隐私**：C 端不收集用户 PII；扫码历史仅存本地。

---

## 六、非目标（Non-goals）— 明确不做什么

- ❌ **不做回收员扫码核销**：那是 `VerifyScan.vue` 现有 `verifyDelivery` 功能，本功能与其**并存不冲突**，不改造其核销逻辑。
- ❌ **不做异常上报**：那是 `VerifyReport.vue`，无关。
- ❌ **不新增后端签署/存储能力**：eIDAS QSeal、LTV、EU Trusted List（ADR-023 开放项）不在本 PRD 范围；本功能只**消费**已有双签章验真结果。
- ❌ **不做管理后台 / B 端录入**：DPP 数据由既有后台流程生成。
- ❌ **不对接 EU 中央注册系统写入**：仅消费本地数据，外部锚定列为 P2 后续。
- ❌ **不做单品级（item-level）护照**：当前 `BatchPassport` 是批次级（batch-level），与 EN 18216 批次/单品分级一致；单品级追踪为独立大功能。

---

## 七、指标体系

| 类别 | 指标 | 基线 | 目标 | 监测 |
|---|---|---|---|---|
| 北极星 | DPP 扫码验真完成次数 / 月 | 0（未上线） | ≥ 1,000/月（赛事演示期） | 埋点 `dpp_scan_verify` |
| 驱动 | 扫码 → 首屏渲染成功率 | — | ≥ 99% | 前端监控 |
| 驱动 | 验真徽章"全绿"占比（seal+eidas+content 均 true） | — | 有印章的护照 100% 全绿 | 后端 `/verify` 聚合 |
| 健康 | 接口 P95 延迟 | — | ≤ 1.5s | Prometheus（S22 已埋点） |
| 健康 | 扫码失败率（无法解析码/网络） | — | < 2% | 前端埋点 |

---

## 八、风险与缓解

| 风险 | 影响 | 缓解 |
|---|---|---|
| **R1** 公开端点需 API Key，C 端小程序难安全携带 | 阻断 MVP | 小程序专用只读 token（不暴露 admin key）；或评估公开读端点免 key + 限流（NFR-2） |
| **R2** 微信扫 GS1 Digital Link 码跳转小程序需配置 URL Scheme / 小程序码 | 体验断裂 | 优先支持塑链自有小程序码直达；GS1 码走"浏览器打开 H5 中转 → 拉起小程序"路径，手动输入兜底 |
| **R3** 印章未签发（sealer/eidas 未配置）时 C 端显示"未验真" | 信任感弱 | 如实显示"尚未签发印章"，不伪装；提示品牌方需在后台启用签章（诚实降级，对齐 S10 纪律） |
| **R4** 字段映射错误导致展示与真源不一致 | 评委/监管追问翻车 | 展示字段严格映射 `BatchPassportView`，加契约测试守卫（对齐 S7 跨页对账纪律） |
| **R5** 碳足迹数值被误读为"环保认证" | 漂绿风险 | 明确标注"数据由平台记录，非第三方认证"（除非 `certified=true` 且有 `cert_no`） |

---

## 九、验收标准

- **AC-1**：微信扫码 GS1 Digital Link 码 / 塑链码 → 正确解析到 `batch_no` 并展示护照。
- **AC-2**：手动输入 `batch_no` 可正常展示（无码兜底）。
- **AC-3**：已签发双签章的护照，C 端三态徽章全绿，并显示印章算法说明。
- **AC-4**：篡改/未签发场景，徽章明确转红/警示，**不隐藏数据**。
- **AC-5**：404（无此护照）有空态引导，不白屏。
- **AC-6**：首屏 P95 ≤ 1.5s（弱网 4G 模拟）。
- **AC-7**：契约测试——C 端展示字段与 `BatchPassportView` 一一对应，后端改字段名前端测试红。
- **AC-8**：无障碍——对比度/触控目标达标（复用 UX-6/UX-7 测试）。

---

## 十、UI 设计稿（页面结构与字段映射）

**新增页面：`frontend-mini-program/src/pages/DPPScan.vue`**

```
┌─────────────────────────────────┐
│ ← 产品数字护照                    │   (van-nav-bar, safe-area-inset-top)
├─────────────────────────────────┤
│  [扫码区]   📷 扫一扫             │   (wx.scanCode，复用 VerifyScan 逻辑)
│  或输入批次号/GTIN  __________    │   (手动兜底)
├─────────────────────────────────┤
│  🛡️ 验真徽章区（调 /verify）      │
│  [✅ 来源已认证] [✅ 未被篡改]     │   (seal_valid / eidas_valid)
│  [✅ 内容完整]  算法: eIDAS+HMAC  │   (content_valid / seal_algo)
│  — 任一 false → 红色警示 —        │   (fail-visible)
├─────────────────────────────────┤
│  📦 产品信息（调 /cert/.../dpp）   │
│  产品名 / GTIN / 材质             │
│  输入 X kg → 产出 Y kg            │
│  再生成分 Z%                      │
│  碳足迹 N kg CO₂e                 │
├─────────────────────────────────┤
│  🌱 合规（GB/T 24067 有则展示）    │
│  依据 GB/T 24067-2024 核算        │
│  标准版本 / PCR 参考 / 边界        │
├─────────────────────────────────┤
│  [分享护照卡片]  [查看机器可读]     │   (P1 / P2)
└─────────────────────────────────┘
```

**字段映射表（UI 区块 ← 接口字段）**

| UI 区块 | 数据来源 | 字段 |
|---|---|---|
| 验真徽章 | `GET /verify` | `seal_valid`, `eidas_valid`, `content_valid`, `seal_algo` |
| 产品信息 | `GET /dpp` | `product_name`, `product_id`, `material_type`, `input_kg`, `output_kg`, `recycled_content_pct`, `carbon_footprint_kg` |
| 认证状态 | `GET /dpp` | `certified`, `cert_no`, `cert_type` |
| 合规标识 | `GET /dpp` | `boundary`, `standard_version`, `pcr_reference`, `primary_data_pct`, `geo_scope`, `temporal_scope` |

---

## 十一、待确认问题

1. **C 端鉴权方案**（R1 / NFR-2）：小程序专用只读 token vs 公开读端点免 key？需安全评估后定。
2. **扫码跳转路径**：优先塑链小程序码直达，还是兼容微信扫 GS1 码（需 H5 中转）？影响开发量。
3. **页面归属**：新增 `DPPScan.vue` 还是复用 `VerifyScan.vue` 加模式分支？**建议新增**，职责单一。
4. **印章未签发时的 C 端话术**：是否提示品牌方启用签章（涉及后台引导）。
5. **EU 市场时间线**：是否需在 MVP 即支持中英双语（FR-10）以对齐 2027 强制节点？

---

> **声明**：本文档遵循"欲速则不达"原则——所有接口/字段均来自对仓库的真实核查（文件:行号可溯），所有外部法规/标准均经 2026-08-17 联网核实，禁止凭空设计。后续进入开发前须经 Architecture Review 评审。
