# 塑链 · R13 成熟度循环调研与优先级改进清单（研究模式）

> 文档类型：成熟度循环调研 / 优先级改进清单（仅研究，严禁改源码）
> 负责人：许清楚（Product Manager）
> 关联迭代：R12 余量收尾后的下一轮演进（R13）
> 技术栈：Go/Gin/GORM/MySQL 后端（零新增第三方依赖、严禁 SQL 专属函数）· 微信小程序 Vue3+Vant4+Pinia · 管理后台 Vue3+Element Plus · FastAPI+YOLOv8 AI · Docker Compose
> 调研方法：先对齐 `PROJECT_IMPROVEMENT_ROADMAP.md` 与 `docs/R12-improvement-research.md`（确认 FE-7/UX-4/UX-5/OP-4 已在 R12 规划未实施，本稿**深化**而非重复），再联网检索 GitHub/NPM/技术博客获取可验证开源参考，并补充工程化底座与 ESG 差异化机会。
> 原则：追求最顶配质量、先找开源再提方案、不重复造轮子、每条附可验证参考或真实痛点。

---

## 〇、建议下一轮实施顺序（按优先级 + 依赖）

R12 余量（FE-7 / UX-4 / UX-5 / OP-4）与工程化底座、游戏化顶配、ESG 差异化，建议分 **3 个波次**，先底座后体验、先数据后增强：

**第 1 波 · 质量与合规底座（P0 先决，零业务依赖，必须最先落地）**
1. E1 CI/CD（GitHub Actions）流水线 — 所有后续提交的门禁。
2. E2 TypeScript 全量迁移（前端双端） — 降低后续重构风险，应在大规模新功能前完成。
3. E3 测试覆盖率 ≥ 80%（Go + Vue） — 与 E1 绑定门禁。
4. E4 生产安全加固（HTTPS / Secrets / 输入净化 / 限流） — 上线前置条件。

**第 2 波 · 包容与数据驱动（独立可并行，P1）**
5. X5 无障碍 / 适老化（UX-5） — 影响所有页面，越早做越省返工。
6. X4 满意度监测（UX-4：NPS/CSAT/CSI + RFM） — 依赖已有埋点（aegis/OP-1），为迭代提供基线。
7. S-顶配 游戏化中台深化（赛事贴合，P1） — 复用既有 `GamificationService`，引入 Soulbound 徽标/段位/审计范式。
8. C-ESG 可验证可持续与防漂绿（内容改进，P1） — 复用 SourceRecord/CertRecord/CO-3，深化信任与 ESG 报告。

**第 3 波 · 体验增强（依赖前置、资源充裕时，P2）**
9. O4 海报真机适配（OP-4） — 依赖已有海报功能（R11 P1），服务端 Puppeteer 保真 + 前端 Painter。
10. F7 AR 找回收点导航（FE-7） — 依赖 CO-1 地图，增强项。

> 依赖说明：第 2 波不依赖第 1 波的业务逻辑，但依赖其门禁（CI/测试）才能安全合并；第 3 波均依赖第 2 波对应的前置功能已存在。ESG 差异化（C-ESG）可借 CO-3 认证刚上线之势快速叠加，建议与 S-顶配 同波。

---

## 一、工程化（E）— 质量与合规底座

### E1 · CI/CD 流水线（GitHub Actions） ｜ 优先级 P0 ｜ 工作量 M
- **痛点/需求来源**：roadmap 第二回合 T-系列、第四回合待办「CI/CD 流水线配置」长期未实施；无自动化门禁导致回归频发、 Secrets 易误提交。
- **方案概述**：GitHub Actions 串起 lint → 单测（带覆盖率门禁）→ 构建（前端 pnpm build / 后端 go build）→ 镜像构建推送；预提交用 gitleaks 扫描密钥；PR 卡覆盖率阈值。
- **开源参考**：
  - GitHub Actions 官方模板（https://docs.github.com/actions）
  - `gitleaks`（https://github.com/gitleaks/gitleaks）： Secrets 扫描，防误提交。
  - `reviewdog` + `golangci-lint`（https://github.com/reviewdog/reviewdog）：PR 内联静态检查。
- **是否可复用**：`gitleaks`、`golangci-lint`、`reviewdog`、`actions/checkout`、`docker/build-push-action` 等成熟 Action，直接复用，不造轮子。

### E2 · TypeScript 全量迁移（前端双端） ｜ 优先级 P0 ｜ 工作量 L
- **痛点/需求来源**：roadmap T1「添加 TypeScript 支持」未实施；当前 Vue3 项目 JS 化，类型缺失导致跨模块重构高风险，阻碍后续大规模迭代。
- **方案概述**：`frontend-mini-program/` 与 `frontend-mini-component/` 渐进迁移（Vite + `vue-tsc`）；先开 `allowJs` 灰度，再逐模块补类型；API 层先补全类型契约。
- **开源参考**：Vue3 + TypeScript 官方指南（https://cn.vuejs.org/guide/typescript/overview.html）；Vite `vue-tsc` 类型检查。
- **是否可复用**：`vue-tsc`、`vite`、`@vue/runtime-core` 类型；Vant4/Element Plus 自带完整类型定义，直接受益。

### E3 · 测试覆盖率 ≥ 80%（Go + Vue） ｜ 优先级 P0 ｜ 工作量 L
- **痛点/需求来源**：roadmap OKR「Test Coverage > 80%」、第四回合 T5 未实施；核心业务逻辑（派单、溯源、认证）缺覆盖，回归无保障。
- **方案概述**：Go 侧用 `testing` + `testify`，对 service/repository 补用例（沿用现有 `*_test.go` 范式，测试库用 glebarez/sqlite 内存库、严禁 SQL 专属函数）；前端用 `vitest` + `@vue/test-utils` 覆盖关键组件与 store。
- **开源参考**：`testify`（https://github.com/stretchr/testify）；`vitest`（https://vitest.dev）；`@vue/test-utils`（https://test-utils.vuejs.org）。
- **是否可复用**：沿用仓库既有测试范式与内存 SQLite；新增 `vitest`/`@vue/test-utils` 即可，不新建框架。

### E4 · 生产安全加固（HTTPS / Secrets / 输入净化 / 限流） ｜ 优先级 P0 ｜ 工作量 M
- **痛点/需求来源**：roadmap 第四回合安全加固清单（API Token 泄露 / XSS / SQL 注入 / 敏感加密 / DDoS）全未闭环；上线前置合规（OWASP / PIPL / GDPR）。
- **方案概述**：JWT refresh + HttpOnly Cookie；DOMPurify 净化用户输入 + CSP；GORM 参数化（已做）补权限校验；AES-256-GCM 加密手机号等敏感字段；Nginx rate limiting + Redis IP 封禁；Secrets 走环境变量/密钥管理，禁入仓库。
- **开源参考**：`DOMPurify`（https://github.com/cure53/DOMPurify）；OWASP Cheat Sheet Series（https://cheatsheetseries.owasp.org）；Nginx `limit_req`（官方模块）。
- **是否可复用**：`DOMPurify`（前端）、GORM 参数化（已用）、Nginx 限流（原生）；后端 Go 侧 AES 用标准库 `crypto/aes`，零新增依赖。

---

## 二、用户体验改善（X）

### X5 · 无障碍 / 适老化（UX-5 深化） ｜ 优先级 P1 ｜ 工作量 M
- **痛点/需求来源**：R12 已规划 UX-5（P2），但仅泛泛；真实合规与包容需求——视障/老年用户无法使用读屏、聚焦顺序错乱；WCAG 2.1 AA 是赛事与政务对接门槛。
- **方案概述**：小程序原生 `aria-component`（aria-role/aria-label）+ 自定义组件暴露无障碍属性；图片/图标必填 aria-label，装饰图 aria-hidden；弹窗焦点管理（打开移入、关闭返回）；列表播报「第 N 项/共 M 项」；开发者工具开启无障碍检测；真机 VoiceOver（iOS）/TalkBack（Android）验收；CI 接 axe-core 自动化扫描。
- **开源参考**：
  - 微信官方 aria-component（https://developers.weixin.qq.com/miniprogram/dev/component/aria-component.html）
  - 微信无障碍开发实践（https://developers.weixin.qq.com/community/develop/doc/000804096442c82ec7fdb28765b40d）
  - Vant Weapp 无障碍全流程指南（https://blog.csdn.net/gitblog_00851/article/details/159882130）
  - `axe-core`（https://github.com/dequelabs/axe-core）：自动化无障碍测试。
- **是否可复用**：微信原生 aria-component（零成本）；`axe-core` 集成 CI；`eslint-plugin-jsx-a11y` 风格规则可借鉴到小程序 lint。

### X4 · 满意度监测（UX-4：NPS / CSAT / CSI + RFM） ｜ 优先级 P1 ｜ 工作量 M
- **痛点/需求来源**：R12 已规划 UX-4（P2），缺量化满意度；roadmap 无满意度指标；需数据驱动迭代（CSI = NPS×0.3 + 留存×0.4 − 崩溃×0.3）。
- **方案概述**：埋点（V2.0 §8.3 + aegis/OP-1）采集后，在关键节点（首次投递后、兑换后、活动结束）触发轻量 NPS/CSAT 问卷；运营后台 RFM 分群（高价值/沉睡/新用户）差异化触达；结果看板聚合。
- **开源参考**：
  - `SurveyJS`（https://surveyjs.io）：MIT 核心 Form Library，JSON Schema 驱动、WCAG 合规、离线采集，Vue3 原生支持（注意：Survey Creator/Dashboard 为商业许可，仅用免费 Form Library）。
  - `Formbricks`（https://github.com/formbricks/formbricks）：AGPLv3 自托管，事件触发式 in-app 微调查（NPS/CSAT/CES），7KB SDK；**注意 AGPL 网络 copyleft——自托管未改即无负担，若改且网络分发须开源**。
  - zx.zbj CSI/RFM 公式（https://hb.zx.zbj.com/baike/19399.html）。
- **是否可复用**：问卷渲染优先 **SurveyJS Form Library（MIT）** 嵌入小程序 WebView；或自托管 **Formbricks** 做事件触发。两者均避免自研问卷引擎。

---

## 三、细节优化（O）

### O4 · 海报真机适配（OP-4 深化） ｜ 优先级 P2 ｜ 工作量 M
- **痛点/需求来源**：R12 已规划 OP-4（P2）；真机四大坑——跨域黑图、DPR 模糊、字体缺失、渲染时序空白（https://m.php.cn/faq/2359974.html）；影响分享裂变（F2/R11 P1）。
- **方案概述**：按复杂度选型——复杂营销海报走**服务端 Puppeteer/Playwright 渲染保真**（前端传数据结构，服务端出 PNG，规避小程序 DOM 限制）；简单足迹卡用 `Painter`/`wxml-to-canvas` 前端生成；统一处理跨域（CORS 头 / base64 内联）与 `pixelRatio` 动态换算；真机矩阵（刘海屏/不同分辨率）验收。
- **开源参考**：
  - 海报生成技术指南（https://besthub.dev/articles/technical-guide-to-generating-poster-images-in-h5-and-mini-programs-8c6830d8938c）：html2canvas / dom-to-image / wxml-to-canvas / Painter / 服务端 Puppeteer 横向对比。
  - `Painter`（https://github.com/Kujiale-Mobile/Painter）：小程序 JSX 式绘制，LRU 缓存网络图，复杂样式友好。
  - `wxml-to-canvas`（https://github.com/slacrey/wxml-to-canvas）：WXML→canvas 轻量方案。
  - `Puppeteer`（https://github.com/puppeteer/puppeteer）/ `Playwright`（https://playwright.dev）：服务端高保真截图。
- **是否可复用**：前端 `Painter` 或 `wxml-to-canvas`；服务端 `Puppeteer`（Node，独立服务，不违反 Go 零依赖约束）；H5 场景可用 `html2canvas` + `dom-to-image`。

---

## 四、内容改进（C）

### C-ESG · 可验证可持续与防漂绿（ESG 差异化） ｜ 优先级 P1 ｜ 工作量 M
- **痛点/需求来源**：循环/ESG 赛道核心痛点是**信任与防漂绿**——Only 9% 塑料被回收；品牌难自证、消费者抵触溢价（Plastiks/CleanHub 共识）；EU Digital Product Passport、FTC Green Guides、CSRD 收紧合规。竞品（Plastiks、CleanHub、Plastic Bank、rePurpose、GRAC、ZeLoop）共同打法：时间戳+地理+发票的可验证证据、区块链存证、公开 ESG 档案、防重复/欺诈。
- **方案概述**：复用既有 `SourceRecord`(ChainTxHash 占位) + `CertRecord`(PayloadHash 防篡改) + CO-3 生产者认证，构建「可验证可持续」叙事：① 每笔回收/再生产生成带时间戳+地理+计重的存证；② 企业 ESG 公开档案页（复用 CO-3 认证详情 + 碳减排汇总）；③ 防重复/欺诈（图像元数据+GPS 方差+时间窗+AI 物体唯一性，借鉴 CleanHub 边缘风控）；④ 导出符合 CSRD/DPP 的 ESG 报告。
- **开源参考**：
  - `Plastiks`（https://www.plastiks.io/blog/verifiable-sustainability-in-ecommerce）：区块链塑料信用（1 credit=1kg 验证回收）+ 可验证数据反漂绿范式。
  - `CleanHub`（https://www.linkedin.com/pulse/where-plastic-meets-platform-digital-race-track-our-trash-paul-hunter-hbktc）：AI 图像识别+GPS+防重复欺诈的边缘风控。
  - `GRAC`（https://rkcmpd-eria.org/news/grac-leading-the-charge-in-sustainable-waste-management）：SaaS 化 EPR 上报 + 可追溯引擎。
  - `ZeLoop`（https://thefoundersstory.com/eric-schaffner/）：游戏化+NFT 塑料信用，个人行动↔企业 ESG 闭环。
  - 复用既有：chain-badger（Soulbound 认证）、Hedera Guardian（policy-as-code + TrustChain 审计）、UNDP National Carbon Registry（审计时间线 + 只读 Open API）。
- **是否可复用**：**完全复用**现有 SourceRecord/CertRecord/CO-3 数据模型与链上占位，不新建平行体系；参考范式落地为「ESG 档案页 + 报告导出」，无新依赖。

---

## 五、功能增添（F）

### F7 · AR 找回收点导航（FE-7 深化） ｜ 优先级 P2 ｜ 工作量 M
- **痛点/需求来源**：R12 已规划 FE-7（P2）；roadmap C1 缺地图/导航；用户找不到最近回收点、到店无引导，影响投递转化（X2 扫码效率）。
- **方案概述**：C 端「附近回收点」升级为 AR 导航——摄像头叠加方向箭头 + 距离 + 桶类型 + 积分提示；优先 H5/小程序原生地图（腾讯位置服务 JS API），AR 作为增强；室内场景可选 iBeacon 蓝牙定位（需硬件，列为可选）。
- **开源参考**：
  - `WeChat-MiniProgram-AR-3D`（https://gitcode.com/gh_mirrors/we/WeChat-MiniProgram-AR-3D）：小程序适配版 threejs-miniprogram，全景/3D/指南针 AR 导航，分包架构。
  - `threejs-miniprogram`（微信小程序 Three.js 适配版）：GLTFLoader/OrbitControls，移动端手势。
  - `suharvest/BLE_ibeacon_Position`（http://github.org/suharvest/BLE_ibeacon_Position）：iBeacon 室内定位小程序（卡尔曼滤波+JSON 地图），蓝牙导航参考。
  - `Polymers` AR Wayfinder（https://github.com/PolymersNetwork/gemified-recycling-platform）：Mapbox + WebXR/Three.js AR 标记。
- **是否可复用**：`threejs-miniprogram` / `WeChat-MiniProgram-AR-3D`（前端，直接复用适配版）；AR.js（WebXR 通用）；iBeacon 方案 `BLE_ibeacon_Position` 作可选硬件增强参考。后端零依赖不受影响。

---

## 六、赛事贴合（S）— 游戏化顶配

### S-顶配 · 游戏化中台深化（徽章/段位/任务/Soulbound） ｜ 优先级 P1 ｜ 工作量 M
- **痛点/需求来源**：R12 已建 `GamificationService`（FE-8 规划）；但段位/徽章/任务体系需更顶配方案以支撑校园碳中和挑战、跨校联赛等赛事；竞品 ZeLoop 证明「竞争+排行榜+可视化影响」是留存核心杠杆。
- **方案概述**：在既有事件→规则→奖励中台上升级：① **Soulbound 式身份徽标**（借鉴 chain-badger，绑定用户/组织不可转让，用于 CO-3 生产者认证与赛事成就）；② **段位/Tier 进阶 + 连续投放 Streak + 任务(Mission)系统**（日/周/月挑战）；③ 赛事专属成就与跨校联赛积分打通；④ 成就可分享（复用 OP-4 海报）。
- **开源参考**：
  - `OASIS`（https://github.com/isuru89/oasis）：事件驱动 PBML（Points/Badges/Milestones/Leaderboards）框架，近实时更新、团队模式、乱序事件支持——中台设计范本（Java/Redis，作架构借鉴，非直接引入）。
  - `@gamify-ui/core`（https://github.com/sahilkhatiwada/gamify-ui-core）：框架无关游戏化引擎，实时榜/规则引擎/Streak/Mission/AI 特性——前端组件借鉴。
  - `chain-badger`（https://github.com/ruthlessfish/chain-badger）：ERC-1155 + Soulbound 身份徽标 + EIP-712 防重放。
  - `GamiPress`（https://gamipress.com）：Points/Achievements/Ranks 三件套 + Open Badges（Badgr/Credly）互认——成就体系设计参考。
  - `ZeLoop`（https://thefoundersstory.com/eric-schaffner/）：eco-missions 定时挑战 + 排行榜 + 影响可视化驱动留存。
- **是否可复用**：**复用**现有 `GamificationService` 与 R11 团队榜/Tier 逻辑；新增概念（Soulbound 徽标、Streak、Mission）以现有 model 扩展实现，不引入新服务；前端组件范式借鉴 `@gamify-ui/core`、Vant 既有组件。

---

## 七、开源复用总表（避免重复造轮子）

| 方向 | 推荐复用包/库 | 许可证/约束 | 适用项 |
|------|--------------|------------|--------|
| CI/CD | `gitleaks` / `golangci-lint` / `reviewdog` / 官方 Actions | MIT/Apache | E1 |
| 类型 | `vue-tsc` / Vite / Vant4·Element Plus 自带类型 | MIT | E2 |
| 测试 | `testify` / `vitest` / `@vue/test-utils` + 内存 SQLite | MIT | E3 |
| 安全 | `DOMPurify` / Nginx `limit_req` / Go `crypto/aes` | MIT/原生 | E4 |
| 问卷 | `SurveyJS` Form Library（MIT）或 `Formbricks`（AGPLv3 自托管） | 注意商业/AGPL 约束 | X4 |
| 无障碍 | 微信 `aria-component` / `axe-core` | 原生/MIT | X5 |
| 海报 | `Painter` / `wxml-to-canvas`（前端）· `Puppeteer`（服务端） | MIT | O4 |
| AR | `threejs-miniprogram` / `WeChat-MiniProgram-AR-3D` / `BLE_ibeacon_Position` | MIT | F7 |
| 游戏化 | 复用 `GamificationService` + 借鉴 `@gamify-ui-core` / `chain-badger` / `GamiPress` | MIT | S-顶配 |
| ESG | 复用 `SourceRecord`/`CertRecord`/CO-3 + 范式借鉴 Plastiks/CleanHub | 复用既有 | C-ESG |

---

## 八、风险与约束（研究视角）
- **许可证雷区**：Formbricks（AGPLv3）若修改并经网络分发须开源；SurveyJS 的 Survey Creator/Dashboard 为商业许可，仅用免费 Form Library。引入前请法务复核。
- **小程序 DOM 限制**：html2canvas 在小程序全局无 `document`，海报必须用 Painter/wxml-to-canvas 或**服务端** Puppeteer，勿在前端直引 html2canvas。
- **零新增第三方依赖铁律**：AR/海报/问卷等服务端或前端方案均不违反 Go 后端零依赖；如引入 Node 服务（Puppeteer）须独立部署，不混入 Go 单体。
- **合规**：ESG 报告/地理/敏感数据涉及 PIPL/GDPR 与 EU DPP/CSRD；存证与档案导出需法务对齐。

---

*© 塑链项目团队 · R13 成熟度循环调研（研究模式产出，不含任何实现代码）。复用约束：后端零新增第三方依赖、严禁 SQL 专属函数；前端沿用 Vant4 / Element Plus 范式。*
