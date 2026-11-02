# 塑链 · R14 改进路线图调研

> 文档类型：外部调研 + 改进需求池（研究模式，不含实现代码）
> 负责人：许清楚（Xu）· 产品经理
> 撰写日期：2026-08-03
> 关联上游：`docs/R13-project-audit-2026-08-03.md`（实测审计）、`docs/R12-improvement-research.md`、`docs/OPEN_SOURCE_RESEARCH.md`、`PROJECT_IMPROVEMENT_ROADMAP.md`
> 适用范围：C 端小程序 `frontend-mini-program/`（Vue3 + Vant4，微信小程序环境）、管理后台 `frontend-mini-component/`（Vue3 + Element Plus + ECharts）、Go 后端 `backend/`（Gin + GORM + MySQL）、AI 服务 `ai-inference/`（FastAPI + YOLOv8）

---

## 一、调研方法与信息源

### 1.1 方法

本轮调研分四步执行，全部结论可追溯到具体来源，不采信记忆与推测：

1. **代码基线对齐**：直接读 `backend/internal/app/app.go`（414 行路由装配）、`internal/handler|service|model` 目录、`frontend-mini-program/src/{pages,components,api,store}`、`frontend-mini-component/src/views`，确定**真实已交付面**，避免把已有功能当新需求提。
2. **关键词分组检索**：按六个方向各构造 3–4 组中英文关键词（赛事运营 / 碳核算与 ESG / 游戏化留存 / 回收类产品真实痛点 / 数字孪生大屏 / 无障碍），每组取前若干条结果去重后精读。
3. **开源成熟度硬核验**：对 28 个候选仓库调用 **GitHub REST API `/repos/{owner}/{repo}`**（2026-08-03 实测），逐一取回 `stargazers_count` / `spdx_id` / `pushed_at`，**不采用搜索结果里的自述星数**。本节第 1.3 小节列出实测原始数据。
4. **约束过滤**：所有候选方案先过四道硬约束闸门——① C 端无完整 DOM（微信小程序）② DB 可移植（禁数据库专有聚合函数）③ 零新增运行时依赖倾向 ④ MySQL 生产 / 内存 sqlite 测试。过不了的直接降级为"仅参考设计"。

### 1.2 实际访问的信息源

访问日期均为 **2026-08-03**（除注明外）。

| # | 来源 | 类型 | 关键取用 |
|---|------|------|---------|
| 1 | [挑战杯官网 tiaozhanbei.net](https://www.tiaozhanbei.net/) | 赛事官方 | 赛制与赛道设置 |
| 2 | [“挑战杯”中国大学生创业计划竞赛5大组别评审标准（东华理工）](https://tw.ecut.edu.cn/14/9b/c9525a136347/page.htm) | 赛事官方细则 | 五维分值：创新意义 30 / 实践过程 25 / 社会价值 20 / 发展前景 15 / 团队协作 10；「生态文明建设和绿色低碳发展」组别定义 |
| 3 | [教育部《中国国际大学生创新大赛(2024)评审规则》PDF](https://www.hziee.edu.cn/_upload/article/files/c0/17/8b49b75240e3990bf55e0e2accfc/50bc7cc8-e881-4dc7-8b2b-a57623145838.pdf) | 部委文件 | 教育/创新/团队/商业/社会价值五维；社会价值维度明确要求"对生态文明的积极推动作用" |
| 4 | [2026“挑战杯”备赛指南（贵州民族大学人文科技学院）](https://www.gzmdrw.cn/jigoushezhi001/jiguanbumen001/tuanwei/tongzhigonggaotw/783391003660357.shtml) | 高校官方 | 五维评审细则文字口径 |
| 5 | [2026 挑战杯评审规则解析](https://www.snm0516.aisee.tv/video/BV1dnwqznEqN/) | 自媒体解析 | **「无试点、无数据、无用户 → 直接低分」「未创业项目需 ≥3 个月试点运营数据」「初审重点核查数据真实性，淘汰约 80%」「社会价值强调可量化贡献」「盲审 + 公示 ≥3 工作日」** |
| 6 | [开源中国杯·中国人民大学开源创新大赛](https://www.oschina.net/ruc-open-source/) | 赛事官方 | 开源合规要求：需明确开源协议、须说明基于哪个开源项目做了哪些改动、不得存在知识产权纠纷 |
| 7 | [github.com/Oracynx/Contest-Server](https://github.com/Oracynx/Contest-Server) | 开源项目 | 实时评分 + 大屏榜单 + FLIP 名次动画 + API Key 鉴权的赛事系统范式 |
| 8 | [github.com/tingfeng3616/evaluation-scoring-system](https://ithub.global.ssl.fastly.net/tingfeng3616/evaluation-scoring-system) | 开源项目 | 多身份评分（评委/成员/观众按权重）、分类排名（按赛道分别排名而非强制总榜）、现场流程控制 |
| 9 | [github.com/Upstream-Creatives/eodsa-production](https://github.com/Upstream-Creatives/eodsa-production) | 开源项目 | 评委账号 + 赛事指派 + 三维打分（technical/artistic/overall）+ 自动排名 |
| 10 | [github.com/api-evangelist/climatiq](https://github.com/api-evangelist/climatiq) | API 目录 | Climatiq 商业 API：`/data/v1/search` + `/estimate`，返回 kg CO2e 及 factor 与 gas 明细，对齐 GHG Protocol |
| 11 | [github.com/gaiaaiagent/ghg-calculator](https://github.com/gaiaaiagent/ghg-calculator) | 开源项目 | 967 个因子、三 Scope、每次计算输出 factor + source database + per-gas breakdown 的**披露结构** |
| 12 | [github.com/virbahu/ghg-protocol-toolkit](https://github.com/virbahu/ghg-protocol-toolkit) | 开源项目 | Scope2 market-based/location-based 双算法、Monte Carlo 不确定性分析、CDP/TCFD/CSRD 披露模板 |
| 13 | [pypi.org/project/scope3track](https://pypi.org/project/scope3track/1.0.1) | PyPI 包 | Scope 3 全 15 类目建模、自定义因子注册接口设计 |
| 14 | [ghg-calculator MCP 说明页（lobehub）](https://lobehub.com/de/mcp/starrybodies-ghg-calculator) | 文档 | CLI 输出「factor 来源 + 每种气体拆解」的交互范式 |
| 15 | [github.com/isuru89/oasis](http://patch-diff.githubusercontent.com/isuru89/oasis) | 开源项目 | PBML（Points/Badges/Milestones/Leaderboards）事件驱动引擎；YAML 定义游戏规则；可嵌入式引擎 |
| 16 | [github.com/franverona/questlog](https://github.com/franverona/questlog) | 开源项目 | Gamification-as-a-Service：achievements / streaks / leaderboards API + 仪表盘 |
| 17 | [github.com/sahilkhatiwada/-gamify-ui-core](https://patch-diff.githubusercontent.com/sahilkhatiwada/-gamify-ui-core) | 开源项目 | 前端侧规则引擎 JSON schema、StreakManager 分层奖励（daily/weekly/monthly + multiplier） |
| 18 | [Aftertone: Gamification Risks](https://www.aftertone.io/science/gamification-risks) | 研究综述 | **Deci/Koestner/Ryan (1999) 128 项研究元分析：有形且可预期的奖励削弱内在动机 d = −0.28 ~ −0.40，而正向言语反馈 d = +0.33；Lepper (1973) 过度理由效应；Hanus & Fox (2015) 16 周纵向研究中游戏化课程动机、满意度、期末成绩均更低；Sailer & Homner (2020) g = 0.25–0.49 且不稳定** |
| 19 | [Points and the Delivery of Gameful Experiences（ScienceDirect）](https://www.sciencedirect.com/science/article/pii/S2291927922000915) | 学术论文 | "pointsification"与过度理由效应两类积分设计失败模式；积分随累积而边际效用递减 |
| 20 | [StudyPulse: Gamification in Education—What Research Says](https://studypulse.education/blog/gamification-in-education-what-research-says/) | 研究综述 | 自决理论三需求（自主/胜任/归属）；「信息性反馈」优于「控制性奖励」；竞争 + 协作组合优于纯竞争 |
| 21 | [Taalhammer: Gamification in language learning apps](https://www.taalhammer.com/gamification-in-language-learning-apps) | 行业分析 | Mogavi (2022) 记录 Duolingo 上的 "gamification misuse"：为保连胜刷简单任务 |
| 22 | [Evelyn Learning: 游戏化为何失效](https://www.evelynlearning.com/blog/the-gamification-revolution-why-points-badges-and-leaderboards-are-failing-students-and-what-actually-motivates-learning) | 行业分析 | 前两周参与度 +23%，第六周跌破基线，长期留存 −15%（"motivation displacement"） |
| 23 | [紫牛头条/扬子晚报：智能回收箱“吞”40斤衣物](https://so.html5.qq.com/page/real/search_news?docid=70000021_9886a0f067212352) | 新闻调查 | **箱体与小程序都标"回收废弃衣服"，投递后判"不可回收"；5 元以上需人工审核；提现卡"审核中"两周；客服留言无回复；最终"半额补偿"** |
| 24 | [腾讯新闻：“沪尚回收”投放上海阿姨遭“三连拒”](https://new.qq.com/rain/a/20250804A07GCU00?refer=cp_1009)（2025-08-04 报道） | 新闻调查 | **点位大门紧锁无进入说明；开门二维码藏在柱侧；纸类/塑料/织物三口满溢且上次清运是 9 天前；地图点位不标注是否具备"交售"功能，仅靠一个无解释的深蓝图标区分；12345 单月投诉 > 30 件** |
| 25 | [黑猫投诉 17369800491](https://tousu.sina.com.cn/complaint/view/17369800491/) | 消费者投诉 | 积分攒到 60 余元无法提现，客服电话关机；投诉人自述"还不如叫收废品卖掉" |
| 26 | [杭州垃圾分类，为何越“智能”越麻烦](https://www.whbaitui.com/news/140968.html) | 行业博客 | 三阶段演进（信息公示 → 积分激励 → 硬件互联）；**"积分激励把环保变成需要经营的任务，增加心理负担"；"技术越来越重，用户核心诉求始终是轻"；主张 LBS 情景感知 + 图像识别即扫即得** |
| 27 | [微信开放社区：小程序无障碍，使用更有爱](https://developers.weixin.qq.com/community/develop/doc/000804096442c82ec7fdb28765b40d) | 官方 | 基础库 **2.7.1** 起支持部分 ARIA 标签；三类典型缺陷：无法聚焦（icon/image）、聚焦顺序错误（浮动元素未按文档流）、层级聚焦错误（弹层需 `aria-hidden` 屏蔽底层）；开发者工具「无障碍访问模式插件」 |
| 28 | [微信官方文档 aria-component](https://developers.weixin.qq.com/miniprogram/dev/component/aria-component.html) | 官方文档 | `aria-role` / `aria-label` 支持范围；Skyline 与 WebView 均支持 |
| 29 | [小程序无障碍开发：让每个人都能顺畅使用](http://www.cdzfhd.net/hyzx/258.html) | 技术博客 | 国标信息无障碍**基本级 19 项**指标清单；四级适配优先级（role → 图标 aria-label → 字体缩放 → 自定义组件状态同步） |
| 30 | [微信官方：小程序订阅消息开发指南](https://developers.weixin.qq.com/miniprogram/dev/framework/open-ability/subscribe-message.html) | 官方文档（WebFetch 精读） | 一次性 / 长期订阅需 `wx.requestSubscribeMessage` 用户授权；服务端 `subscribeMessage.send` 日上限 1kw（未开通支付）；三类回调事件 `subscribe_msg_popup_event` / `change_event` / `sent_event`；长期订阅仅限特定类目 |
| 31 | [DataV 官网](http://datav.jiaminghi.com/) + [腾讯云社区大屏项目盘点](https://tencentcloud.csdn.net/69e9b02854b52172bc6c04ce.html) + [语雀：9 个数据可视化大屏项目](https://www.yuque.com/fcant/sys/ago1uy) | 开源生态 | 大屏通用做法：固定设计稿 + 等比缩放容器、SVG 边框装饰、屏幕自适应；DataEase 为 GPL-3.0（传染性许可证） |
| 32 | [github.com/signintech/gopdf](https://github.com/signintech/gopdf) + [Go PDF 库概览](https://progerlib.com/zh/library-theme627) | 开源项目 | 纯 Go、无外部二进制；TTF 嵌入支持 CJK；表格布局 API；对比 wkhtmltopdf 需系统级依赖 |
| 33 | [Casbin 官方介绍](https://www.golangdev.cn/pkgs/auth/casbin.html) + [PERM 模型与 Casbin](https://www.fanyamin.com/perm-casbin.html) + [gitee.com/fbwlan/go-admin 多租户版](https://gitee.com/fbwlan/go-admin) | 开源项目 / 实践 | PERM 模型把授权语义收敛到配置层；RBAC with domains 支持多租户；GORM 钩子实现租户数据隔离；中间件式访问日志 + Trace ID |
| 34 | [github.com/shxroi/EMOT](https://github.com/shxroi/EMOT)、[yashgargdev/WasteWise](https://github.com/yashgargdev/WasteWise)、[JewelArimattom/EcoLoop](https://patch-diff.githubusercontent.com/JewelArimattom/EcoLoop)、[cavaliero-art/SmartSort-Secure](https://gh.nn.ci/cavaliero-art/SmartSort-Secure)、[imamaaa/trash-to-treasure](https://redirect.github.com/imamaaa/trash-to-treasure-client-web-app) | 开源同类项目 | 校园/社区回收平台的角色划分与交互范式；SmartSort 的 "Is It Recyclable? AI Check" 独立入口；**全部为个人 / 毕设 / 黑客松项目，星数 0–1** |
| 35 | [Digital Product Passport 反漂绿系列](https://myproductpassport.eu/blog/building-consumer-trust-with-digital-product-passports)（另见 [digiproductpass.com](https://www.digiproductpass.com/blog/how-dpp-exposes-greenwashing)、[eproductpassport.eu](https://eproductpassport.eu/how-the-digital-product-passport-helps-prevent-greenwashing/)） | 行业分析 | **「分层透明」设计原则：明确 scope（覆盖/不覆盖什么）→ 方法与出处 → 版本与日期 → 摘要先行、细节可下钻**；主张用"可核验数据"替代"环保形容词" |
| 36 | GitHub REST API `/repos/{owner}/{repo}` | 一手数据 | 28 个仓库的 star / license / 最后推送时间实测（见 1.3） |

### 1.3 开源成熟度实测原始数据（GitHub API，2026-08-03）

| 仓库 | Stars | License | 最后推送 |
|------|------:|---------|---------|
| vitejs/vite | 82,179 | MIT | 2026-08-03 |
| apache/echarts | 66,969 | Apache-2.0 | 2026-07-29 |
| colinhacks/zod | 43,393 | MIT | 2026-07-30 |
| element-plus/element-plus | 27,653 | MIT | 2026-08-02 |
| youzan/vant | 24,361 | MIT | 2026-08-03 |
| dataease/dataease | 24,293 | **GPL-3.0** | 2026-08-03 |
| vueuse/vueuse | 22,318 | MIT | 2026-07-30 |
| qax-os/excelize | 20,827 | BSD-3-Clause | 2026-08-03 |
| casbin/casbin | 20,304 | Apache-2.0 | 2026-08-03 |
| golang-migrate/migrate | 18,777 | NOASSERTION | 2026-07-05 |
| vant-ui/vant-weapp | 18,421 | MIT | 2026-05-09 |
| unocss/unocss | 18,898 | NOASSERTION | 2026-07-29 |
| Tencent/vConsole | 17,502 | NOASSERTION | 2026-03-27 |
| robfig/cron | 14,166 | MIT | 2024-07-08 |
| swaggo/swag | 12,965 | MIT | 2026-07-10 |
| DataV-Team/DataV | 9,691 | MIT | **2024-06-14（停更）** |
| go-echarts/go-echarts | 7,630 | MIT | 2026-07-20 |
| ecomfe/echarts-for-weixin | 7,503 | BSD-3-Clause | 2024-06-09 |
| dequelabs/axe-core | 7,364 | MPL-2.0 | 2026-08-03 |
| pa11y/pa11y | 4,483 | LGPL-3.0 | 2026-08-03 |
| signintech/gopdf | 2,924 | MIT | 2026-07-26 |
| Tencent/tdesign-miniprogram | 1,720 | MIT | 2026-08-03 |
| DataV-Team/DataV-React | 990 | MIT | 2022-07-14（停更） |
| brightway-lca/brightway2 | 134 | BSD-3-Clause | 2025-04-10 |
| isuru89/oasis | **76** | Apache-2.0 | 2024-08-10（停更，README 自述 "still under development"） |
| GreenDelta/olca-modules | 54 | MPL-2.0 | 2026-07-24 |
| gaiaaiagent/ghg-calculator | **3** | 未声明 | 2026-02-17 |
| virbahu/ghg-protocol-toolkit / franverona/questlog / Oracynx/Contest-Server / tingfeng3616/evaluation-scoring-system | **0** | 部分 MIT | 2026-02 ~ 2026-07 |

> **本表是本文档最重要的一张表。** 它揭示了一个结构性事实，直接决定了第三节的复用策略。

### 1.4 台账勘误（现状盘点修正，2026-08-03 经 team-lead 双手段复核确认）

**结论：路线图台账过期，以代码实测为准。** team-lead 用两种独立手段复核了本项目的「未做项」台账，确认 **FE-4 / FE-6 / SP-4 / CO-3 四项确已交付**，原台账记录为「仍未做」是错误：

1. **grep `backend/internal/app/app.go` 路由装配**：FE-4 智能派单路由在 `app.go:310-315`、FE-6/SP-4 开放 API 在 `app.go:336-345`、CO-3 溯源生产者认证在 `app.go:345`，三者均已注册。
2. **`git merge-base --is-ancestor` 分支祖先验证**：`feat/r12-fe4-dispatch`、`feat/r12-openapi`、`feat/r12-co3-producer-cert` 三个分支**全部是 master 的祖先**，即已合入主干。

| 编号 | 台账原状态 | 代码实测结论（分支已合入） | 端到端可达性（R13 第三轮新增判据） | 证据 |
|------|-----------|------------------------|-------------------------------|------|
| FE-4 智能派单 | 未做 | **已交付**（`/admin/dispatch/*` 5 端点 + 调度看板） | 路由已注册；未在本轮 disconnect 清单中点名，建议纳入契约 CI 常态复核 | app.go:310-315 |
| FE-6 开放 API 平台 | 未做 | **已交付**（`/api/v1/open/*` 6 端点 + APIKeyAuth） | 路由已注册；同上 | app.go:336-345 |
| SP-4 开放 API 平台 | 未做 | **已交付**（同 FE-6 开放 API 端点群） | 路由已注册；同上 | app.go:336-345 |
| CO-3 溯源生产者认证 | 未做 | **已交付**（`/open/org-cert/:org_id` + 审计日志） | 路由已注册；同上 | app.go:345 |

**判据升级（R13 第三轮审计教训）**：本 §1.4 原判据（`grep app.go` + 分支祖先验证）只能证明「代码已合入 master」，**不能证明「链路通了」**。第三轮审计对后端 110 条注册路由与两端前端 93 个调用端点做了完整集合差，发现多条「四层齐备、中间空心」的契约幻觉（P0-D 积分流水、P0-F 满意度聚合、P1-A 碳系数 PUT 等）。故台账判据须补「端到端可达性」一列：**路由已注册 ∧ 前端有调用方 ∧ 契约路径/格式对齐**，三者同时满足才算「真交付」。详见 §四 SEC-5 / FE-15 / UX-11 / CO-8 与 §5.5。

**对 R14 的影响**：
- 这四项**不列为 R14 新需求**（本路线图 §四 自始即按代码实测未列）。
- **真实未交付的历史项仅剩三项**：`FE-7` AR 导航、`UX-5` 无障碍（其技术路径细化已转为 UX-6/UX-7）、`OP-4` 海报真机适配。后续排期与路线图台账以此为准。
- **方法学教训（已写入团队 MEMORY.md）**：排期前必须 `grep app.go` 实测路由装配与分支祖先，**勿信文档台账**。下一轮改进调研应直接以本 §1.4 为现状基线，避免重复被过期台账误导。

---

### 1.5 团队流程约束：「已交付」的硬性验收闸门（端到端验证证据）

> **这是本轮最重要的流程约束，优先级高于功能数量堆叠。** 任何功能（含本轮对历史已交付项的重新核账——见 §1.4）在标记「已交付」之前，**必须有一条端到端的跨层验证证据**；"各层单测都绿"不构成交付证据。

**闸门定义（缺一不可）**：
1. 后端 handler 与路由确已注册（不是仅 `model`/`repository` 存在）；
2. 前端存在真实调用方（页面/组件实际发起了请求，不是死函数、不是 mock-only 测试）；
3. 契约路径与响应格式前后端对齐（不是"差一个 `/admin` 前缀"的幻觉）；
4. 且用**一次真实贯通**证明三者同时满足——构造真实请求，从前端调用走到后端 handler 再回到前端渲染，整条链返 200 且结构匹配。

**执行机制**：契约一致性 CI（§5.5）常态化断言第 1–3 项；第 4 项由交付人在 PR 描述里附一段端到端验证记录（含请求路径、返回结构、调用页面）。未提供端到端证据的功能，台账不得标记「已交付」，只能标记「代码已合入（待连通验证）」。

**本轮三个产品裁决（均按此闸门复核后拍板）**：

| 裁决项 | 产品经理裁定 | 闸门复核结论 |
|--------|------------|------------|
| **P0-D 积分流水（points-transactions）** | **补齐**（决策 A 落地）：用户确有积分明细高频需求（源 25 投诉核心即"积分说没就没"）；仓储层已就绪仅缺 handler；新增 C 端流水页，路径对齐 FE-11 `GET /points/ledger`；页面设计与筛选/分页维度见 FE-15 卡「PM 页面设计裁定」 | 补齐后须满足闸门 1–4：handler 补注册 + C 端"我的"流水页真实调用 + 路径对齐 + 端到端贯通测试 |
| **auth/login + auth/register 死端点** | **删除**（决策落在 SEC-6）：两端前端零调用、C 端走微信登录、后台走 `/admin/login`，属静默攻击面。保留须与微信登录链同等安全水位（限流/验证码/密码强度），当前均无 | 删除即消除闸门违反项；若未来保留须在 R14+ 立专项并补齐安全水位，不得静默保留 |
| **SEC-5 pprof/metrics 生产裸奔** | **已在文档（P0，批次 1）**；team-lead 已直接派高见远"不排队直接做"。PM 复核：**与 R14 优先级不冲突**——本项本属批次 1 安全清障，派专人提前并行启动只是把已排定的安全 P0 提前，不改排序、不挤占其他 P0 | 实现后仍须过闸门：收敛后契约 CI 须断言"生产环境无匿名可达的诊断/指标端点" |

---

## 二、外部洞察：痛点与机会

### 2.1 主题一：回收 / 环保类产品的真实用户痛点（信任崩塌是第一死因）

| # | 洞察 | 证据来源 | 对塑链的含义 |
|---|------|---------|-------------|
| P1 | **"隐形规则"是头号信任杀手**：箱体与小程序均标注"回收废弃衣服"，投递后被判"不可回收"；5 元以上订单需人工审核这一规则事前完全不可见 | 源 23（紫牛头条/扬子晚报） | 塑链当前 `POST /recycling-orders/submit` **提交前无任何预估与规则展示**，`RejectOrder` 的拒绝理由也未结构化下发到 C 端。这是可以低成本消除的高危信任缺口 → **UX-8 / FE-12** |
| P2 | **拒绝之后无处申诉 + 客服失联 = 上升为公开投诉**：多次交涉才拿到"半额补偿"；另一案例中客服电话直接关机，用户攒了 60 元无法提现 | 源 23、源 25（黑猫投诉） | 塑链有 `RejectOrder`、有满意度调研（UX-4），但**没有任何用户侧申诉/工单通道**。校园场景一旦出现"扣了分没说法"，会在校内社群迅速扩散 → **FE-10** |
| P3 | **点位信息失真是最前端的流失点**：大门紧锁、开门码藏在柱侧、三个投放口满溢且 9 天未清运、地图不标注哪些点具备"交售"功能（仅靠一个无解释的深蓝图标区分）；12345 单月投诉 > 30 件 | 源 24（腾讯新闻/上海报道） | 塑链 `GET /recovery-points` 与 `/recovery-points/near` 只返回静态点位。用户白跑一趟的成本极高，而这类流失在漏斗里完全不可见 → **FE-9** |
| P4 | **"越智能越麻烦"：功能叠加陷阱**。规则说明、积分任务、预约时段层层叠加，制造信息过载；"积分激励把环保变成需要经营的任务，增加心理负担"；用户核心诉求始终是"轻" | 源 26（杭州行业博客） | 对塑链是一记警钟：项目已有 119 端点 / 55 页面，**再往上加功能的边际收益递减**。R14 应以"减法 + 信任 + 举证"为主线，而非继续堆功能 |
| P5 | **积分不透明 = 积分不可信**：用户不清楚积分怎么来的、为什么少了、什么时候到账 | 源 25、源 23 | 塑链有积分仓储但 **C 端无流水明细页**，余额是个"黑盒数字" → **FE-11** |

### 2.2 主题二：赛事运营与竞赛贴合（评审规则已经把答案写在明面上）

| # | 洞察 | 证据来源 | 对塑链的含义 |
|---|------|---------|-------------|
| S1 | **评审五维与分值是公开的**：挑战杯创业计划竞赛为 创新意义 30 / 实践过程 25 / 社会价值 20 / 发展前景 15 / 团队协作 10；国创赛为 教育 / 创新 / 团队 / 商业 / 社会价值 五维 | 源 2、源 3、源 4 | 可以把评审维度**直接产品化**为后台的自评看板，让每一次迭代都知道自己在给哪个维度加分 → **SP-7** |
| S2 | **"落地为王"是刚性门槛**：无试点、无数据、无用户直接低分；未创业项目需具备 **≥3 个月试点运营数据**；初审重点核查**数据真实性**，淘汰约 80% | 源 5 | 塑链的最大资产恰恰是**真实运营数据**（119 端点、订单、碳账户、回收点、团队）。但目前**没有任何一键把这些数据变成评审材料的能力**。这是投入产出比最高的一条 → **SP-6** |
| S3 | **社会价值维度强调"可量化贡献"**（服务人数、就业带动、节能减排） | 源 3、源 5 | 需要的不是更多功能，而是把已有数据聚合成"服务 N 人 / 减排 X 吨 / 覆盖 M 校"的**可举证口径** → **SP-6 / SP-7 / CO-7** |
| S4 | **数据真实性会被质疑，且存在盲审与公示机制** | 源 5 | 平台需要自证清白的机制：审计留痕 + 反作弊结论 + 可独立核验的锚点。塑链已有 `/open/cert/verify/:cert_no` 这个绝佳锚点，但**没有审计日志、没有反作弊** → **OP-5 / SP-8** |
| S5 | **开源合规是硬要求**：需明确开源协议、须说明基于哪个开源项目做了哪些改动、不得存在知识产权纠纷 | 源 6 | 需要一份可交付的依赖与许可证清单（尤其若引入 excelize / gopdf）→ **OP-10** |
| S6 | **开源赛事系统的可借鉴设计**：多身份加权评分、**按赛道分类排名而非强制总榜**、现场流程控制（管理员统一切换当前评审对象）、FLIP 名次变更动画、大屏投影专用视图 | 源 7、源 8、源 9 | 塑链已有 SP-1 大屏 / SP-3 联赛 / SP-5 模板，缺的是**大屏在真实投影环境下的健壮性** → **SP-10** |

### 2.3 主题三：碳普惠与 ESG 披露（缺方法学 = 典型漂绿特征）

| # | 洞察 | 证据来源 | 对塑链的含义 |
|---|------|---------|-------------|
| C1 | **主流方法学范式统一**：`活动数据 × 排放因子 = 排放量`，且每次计算须能回答"用了哪个因子、来自哪个数据库、什么版本、覆盖哪些气体" | 源 10、源 11、源 14 | 塑链 CO-4 已有系数表与热更新，**但系数没有 source / version / 边界声明，对外零披露** → **CO-5** |
| C2 | **完整 LCA 方案过重**：brightway2（134★）、openLCA（54★）依赖 GB 级 ecoinvent 数据库 + Python 运行时 | 源 1.3 实测、延续 `OPEN_SOURCE_RESEARCH.md` 既有结论 | 维持"简化因子法"的务实决策**是正确的**，但必须**在产品里明说这是简化法**，不能让用户/评委误以为是完整 LCA 或可交易碳资产 → CO-5 验收标准中的合规底线 |
| C3 | **反漂绿的"分层透明"设计原则**：明确 scope（覆盖/不覆盖什么）→ 方法与出处 → 版本与日期 → 摘要先行、细节可下钻；用可核验数据替代环保形容词 | 源 35（DPP 系列） | 这套结构可以**一模一样地**套到塑链的碳数据披露页、证书页、举证数据包上 → **CO-5 / SP-6** |
| C4 | **抽象数字对普通用户无意义**，需要等价物换算，但换算系数本身也必须可溯源（否则又是新的漂绿点） | 源 35 + 常识性行业做法 | → **CO-6** |
| C5 | 开源碳核算库（ghg-calculator 3★ / ghg-protocol-toolkit 0★ / scope3track）**成熟度不足以作为依赖**，但其**输出结构**值得抄 | 源 1.3 实测 | 复用方式定为"仅参考"，不引入 |

### 2.4 主题四：游戏化留存（研究结论与直觉相反，塑链已在风险区）

| # | 洞察 | 证据来源 | 对塑链的含义 |
|---|------|---------|-------------|
| G1 | **过度理由效应有强证据**：Deci/Koestner/Ryan (1999) 对 128 项研究元分析，有形且可预期的奖励削弱内在动机 **d = −0.28 ~ −0.40**；而正向言语反馈**提升** d = +0.33 | 源 18 | 塑链已交付 FE-8 游戏化中台 + 等级 + 徽章 + 连续投放 + 多个排行榜。**继续加积分/加徽章大概率是负收益** |
| G2 | **游戏化衰减曲线**：前两周参与度 +23%，第六周跌破基线，长期留存 −15%；Hanus & Fox (2015) 16 周纵向研究中游戏化组动机、满意度、期末成绩三项**全面更低** | 源 18、源 22 | 塑链尚无对抗衰减的机制（无补签、无奖励衰减上限、无任务多样性、无退出机制） → **FE-12（反疲劳）** |
| G3 | **"信息性反馈" ≫ "控制性奖励"**："你完成了 5 项中的 4 项"不损害内在动机，"你获得了一枚金星"会 | 源 18、源 20 | 这是一条**几乎零成本**的改造：把现有徽章/积分文案从评价式改为信息式，把"个人排名"改为"个人进度 + 团队协作" |
| G4 | **纯竞争排行榜伤害多数人**：约 40% 学习者在竞争压力下表现更差；分类排名优于强制总榜；竞争+协作组合优于纯竞争 | 源 20、源 22、源 8 | 塑链有个人榜 / 团队榜 / 联赛三层。**团队榜（R11）是正确方向**；应弱化个人总榜的默认曝光 |
| G5 | **"gamification misuse"**：为保连胜刷简单任务（Duolingo 实证） | 源 21 | 对塑链的直接映射是**刷单**：小重量高频投放刷连胜/刷榜。既是动机问题也是数据真实性问题 → **SP-8** |
| G6 | 开源游戏化引擎生态薄弱：OASIS 76★ 且 2024-08 后停更、README 自述仍在开发中；questlog 0★ | 源 1.3 实测 | 塑链自研的 FE-8 中台**已经比这些开源项目更成熟**，不应替换，只需补反疲劳机制 |

### 2.5 主题五：数字孪生 / 可视化大屏

| # | 洞察 | 证据来源 | 对塑链的含义 |
|---|------|---------|-------------|
| V1 | 大屏生态的通用解法是**固定设计稿（通常 1920×1080）+ 等比 `transform: scale` 缩放容器 + SVG 边框装饰**，而非响应式布局 | 源 31 | 塑链 `BigScreenView.vue` 需要按此加固，否则不同投影仪分辨率下会裁切 → **SP-10** |
| V2 | DataV（9.7k★ MIT）**最后推送 2024-06，已停更**；DataV-React 停更于 2022；DataEase 虽 24k★ 但为 **GPL-3.0 传染性许可证** | 源 1.3 实测 | 三者**均不建议作为运行时依赖**。DataV 的自适应容器实现值得借鉴（几十行），GPL 项目在赛事知识产权审查下更是风险 |
| V3 | 实时大屏的稳定性基线（延续既有调研）：`animation:false`、`sampling:'lttb'`、心跳 + 指数退避重连、内存水位降级 | `OPEN_SOURCE_RESEARCH.md` §4 + 源 31 | 既有调研已给出结论但**未落地为验收项** → SP-10 中明确化 |
| V4 | 3D / 真数字孪生（three.js / Cesium）是重量级引入 | — | 本轮**不建议**。项目名虽含"数字孪生"，但赛事评审看的是数据真实性与社会价值，不是 3D 炫技。建议单独立项评估 |

### 2.6 主题六：无障碍与包容性设计（关键技术否决 + 替代路径）

| # | 洞察 | 证据来源 | 对塑链的含义 |
|---|------|---------|-------------|
| A1 | **🔴 硬性否决：a11y overlay 方案在 C 端不可用。** Sienna / a11y-control / a11ize 等 widget 的实现机制是"在根 DOM 元素挂 CSS 类 + localStorage 持久化"，**全部依赖 `document`**。微信小程序为双线程架构、逻辑层无完整 DOM，`document` 不存在 | team-lead 上游调研 + 微信小程序架构常识 | 这批方案对塑链 C 端**一行都用不了**。必须换路径 → **UX-6 / UX-7** |
| A2 | **替代路径存在且是官方支持的**：微信基础库 **≥2.7.1** 起支持 `aria-role` / `aria-label` / `aria-hidden`；Skyline 与 WebView 双渲染框架均支持；微信开发者工具提供「无障碍访问模式插件」可直接查看每个组件的读屏内容 | 源 27、源 28 | 这是唯一正确的 C 端路径：**原生 ARIA 属性 + 结构化改造**，而非覆盖层 |
| A3 | **三类高频缺陷已被官方总结**：① 无法聚焦（icon / image 缺 `aria-label`）② 聚焦顺序错误（浮动/固定元素未按正常文档流书写）③ 层级聚焦错误（弹层弹出后底层仍可聚焦，需 `aria-hidden`） | 源 27 | 直接转化为 UX-6 的验收清单，无需自己摸索 |
| A4 | **国标"基本级 19 项"**给出了可验收的合格线（控件可聚焦、非文本内容有替代说明、不依赖颜色传达信息、避免闪烁、焦点不陷入、页面有标题、验证码有替代形式等）；测试方法是"开启旁白/TalkBack，闭眼走完核心流程" | 源 29 | 比 WCAG 全量更适合作为本轮的验收基线 |
| A5 | **覆盖层不能替代结构性改造**（业界共识）；反过来说，管理后台**有真实 DOM**，可以用 axe-core（7.4k★ MPL-2.0）/ pa11y（4.5k★ LGPL-3.0）做自动化检查 | team-lead 上游调研 + 源 1.3 | 分端策略：C 端手工 + 开发者工具插件验收；后台自动化（axe-core 仅作 devDependency，**不进运行时包**，规避 MPL 传染性） |
| A6 | WCAG 对应准则：1.4.4 文本缩放 200%、1.4.6 增强对比、1.4.11 非文本对比、1.4.1 不依赖颜色、1.4.8 视觉呈现、2.3.3 交互动效、1.4.3 最低对比 4.5:1；触控目标 ≥ 44×44px | team-lead 上游调研 + 源 30(CSDN 验收标准表) | 转化为 UX-6 / UX-7 的量化验收项 |
| A7 | 小程序可读取 `wx.getSystemInfoSync().fontSizeSetting` 跟随微信全局字号 | 源 29（"第三优先级：适配字体缩放"） | 给了"大字号模式"一个**符合用户既有预期的默认值来源**，而不是让用户再设一遍 → UX-7 |

### 2.7 跨主题结论

> **结论 A（复用策略分层）**：垂直领域（赛事 / 碳核算 / 游戏化 / 校园回收）的开源生态**极度薄弱**——本轮实测的 9 个垂直项目星数区间为 **0–76**，多数为个人毕设或黑客松产物，且半数已停更。而通用基础设施（excelize 20.8k / casbin 20.3k / ECharts 67k / Vant 24.4k）**高度成熟**。因此正确策略是：**通用层大胆复用，垂直层只借鉴设计、坚决自研**。塑链自研的 FE-8 游戏化中台、SP-5 赛事模板实际上**已经超过同类开源项目的成熟度**。
>
> **结论 B（R14 的主线不是加功能）**：源 26 的"功能叠加陷阱"、源 18–22 的游戏化衰减证据、以及项目自身 119 端点 / 55 页面的体量，共同指向同一个判断——**R14 应该做"信任层"和"举证层"，而不是第 120 个端点**。已有数据资产的变现（SP-6）与已有数据可信度的自证（OP-5 / SP-8 / CO-5）才是杠杆最大的方向。

---

## 三、可复用开源资产清单

图例：复用方式 = **直接依赖**（引入运行时/开发时依赖）/ **借鉴设计**（读源码学实现，自己写）/ **仅参考**（读文档取范式）。

| 名称 | 类型 | 许可证 | 成熟度证据（2026-08-03 GitHub API 实测） | 可复用到本项目的模块 | 复用方式 | 风险 |
|------|------|--------|------------------------------------|--------------------|---------|------|
| [qax-os/excelize](https://github.com/qax-os/excelize) | Go 库 · xlsx 读写 | BSD-3-Clause | 20,827★，最后推送 2026-08-03（当日活跃） | OP-8 后台导出、SP-6 举证数据包 Excel 部分 | **直接依赖**（本轮采纳的唯一新增运行时依赖；team-lead 实测 `go list -m -versions` 可达 v2.11.0，goproxy.cn 通） | 纯 Go 无 CGO，风险低；需在 OP-10 SBOM 中登记；BSD-3 需保留版权声明 |
| [signintech/gopdf](https://github.com/signintech/gopdf) | Go 库 · PDF 生成 | MIT | 2,924★，最后推送 2026-07-26 | OP-8 / SP-6 / 证书 PDF | **❌ 本轮不采纳（改前端打印）** | team-lead 裁决：gopdf 渲染中文须内嵌 CJK TTF（数 MB 资产 + 字体授权审查），而浏览器原生打印生成的 PDF 能 1:1 还原后台已渲染视图、**保真度优于**服务端重排版；故 PDF 导出改走 `@media print` 前端打印方案，**零依赖、零字体授权风险**。gopdf 仅保留为备选，不进依赖 |
| [casbin/casbin](https://github.com/casbin/casbin) | Go 库 · 授权 | Apache-2.0 | 20,304★，最后推送 2026-08-03（当日活跃） | OP-7 细粒度 RBAC | **借鉴设计**（PERM 模型：把授权语义收敛到配置层，业务代码只调一行 `Enforce`）；**本轮不引入** | 本项目角色数 ≤ 6、无多级继承，引入 casbin 的抽象成本 > 收益。若未来出现多校区 domain 隔离，反转为"直接依赖"更划算（见待确认问题 8） |
| [gitee.com/fbwlan/go-admin（多租户版）](https://gitee.com/fbwlan/go-admin) | Go 脚手架 | 开源（Gitee） | 活跃项目，含完整多租户 + Casbin + GORM 钩子数据隔离 | OP-5 审计日志中间件、OP-7 角色模型、多租户数据隔离思路 | **借鉴设计** | 整体引入会与既有架构冲突；只取"中间件式访问日志 + Trace ID"与"GORM 钩子隔离"两个模式 |
| [dequelabs/axe-core](https://github.com/dequelabs/axe-core) | JS 库 · a11y 检测 | MPL-2.0 | 7,364★，最后推送 2026-08-03 | UX-6 **管理后台**自动化无障碍检查 | **直接依赖（仅 devDependency）** | MPL-2.0 为文件级弱传染，**不得打包进运行时产物**；C 端不可用（无 DOM） |
| [pa11y/pa11y](https://github.com/pa11y/pa11y) | CLI · a11y 检测 | LGPL-3.0 | 4,483★，最后推送 2026-08-03 | UX-6 后台 CI 环节可选 | **仅参考**（axe-core 已够用） | LGPL-3.0；需 headless 浏览器，CI 成本高 |
| 微信 `aria-component` + 「无障碍访问模式插件」 | 平台原生能力 | 平台自带 | 官方文档，基础库 ≥2.7.1，Skyline/WebView 双支持 | UX-6 C 端无障碍 | **直接使用（零依赖）** | 需确认目标用户基础库版本覆盖率；低版本需优雅降级 |
| Sienna / a11y-control / a11ize 等 a11y overlay | 浏览器 widget | 各异 | — | **无** | **❌ 明确否决** | 依赖 `document`，微信小程序无完整 DOM；且覆盖层本就不能替代结构性改造 |
| [DataV-Team/DataV](https://github.com/DataV-Team/DataV) | Vue 大屏组件库 | MIT | 9,691★，但**最后推送 2024-06-14，已停更 14 个月**；DataV-React 停更于 2022 | SP-10 大屏自适应容器、边框装饰 | **借鉴设计**（`dv-full-screen-container` 的等比缩放实现约几十行，自己写更可控） | 停更 + 主要面向 Vue2；引入会与既有 Element Plus + ECharts 栈重叠 |
| [dataease/dataease](https://github.com/dataease/dataease) | BI 平台 | **GPL-3.0** | 24,293★，2026-08-03 活跃 | — | **❌ 不建议引入** | GPL-3.0 强传染性，与赛事知识产权审查（源 6）冲突；仅可作为独立部署的外部工具，不得链接进本项目 |
| [apache/echarts](https://github.com/apache/echarts) | 图表库 | Apache-2.0 | 66,969★，2026-07-29 | 已在用（大屏 / 看板） | **已直接依赖** | 无新增风险；SP-10 需按 `animation:false` + `sampling:'lttb'` 加固配置 |
| [ecomfe/echarts-for-weixin](https://github.com/ecomfe/echarts-for-weixin) | 小程序图表 | BSD-3-Clause | 7,503★，2024-06 停更 | C 端图表（如个人碳曲线） | **仅参考** | 已停更；C 端目前无强图表需求，不为此引入 |
| [isuru89/oasis](https://github.com/isuru89/oasis) | 游戏化引擎 | Apache-2.0 | **76★**，2024-08 停更，README 自述 "still under development" | FE-12 反疲劳规则建模 | **仅参考**（YAML 声明式游戏规则的建模方式） | 成熟度远低于本项目已交付的 FE-8；引入是倒退 |
| [franverona/questlog](https://github.com/franverona/questlog) | 游戏化 SaaS | 未声明 | **0★** | FE-12 | **仅参考** | 无社区、无许可证声明，不可依赖 |
| [gamify-ui/core](https://patch-diff.githubusercontent.com/sahilkhatiwada/-gamify-ui-core) | 前端游戏化引擎 | 见仓库 | 3 commits，极早期 | FE-12 StreakManager 的分层奖励与 multiplier 结构 | **仅参考** | 极早期项目 |
| [gaiaaiagent/ghg-calculator](https://github.com/gaiaaiagent/ghg-calculator) | 碳核算 CLI/MCP | 未声明（自述 MIT） | **3★**，2026-02 | CO-5 方法学披露的**输出结构**（factor + source + version + per-gas） | **仅参考** | 星数 3、许可证字段为空，不可依赖 |
| [virbahu/ghg-protocol-toolkit](https://github.com/virbahu/ghg-protocol-toolkit) | 碳核算 Python | 未声明 | **0★** | CO-5 不确定性声明字段设计、CDP/TCFD/CSRD 披露模板结构 | **仅参考** | 同上 |
| [Climatiq API](https://www.climatiq.io/docs/api-reference) | 商业 API | 商业 | 成熟商业服务，40,000+ 因子 | CO-5 因子检索与估算的 API 契约设计 | **仅参考** | 付费（约 $0.01/次调用）+ 外部网络依赖 + 数据出境；校园赛事场景不适用 |
| [brightway2](https://github.com/brightway-lca/brightway2) / [openLCA](https://github.com/GreenDelta/olca-modules) | LCA 框架 | BSD-3 / MPL-2.0 | 134★ / 54★ | — | **❌ 不引入** | 依赖 GB 级 ecoinvent 商业数据库 + Python/Java 运行时；与"简化因子法"的既定决策冲突（延续 `OPEN_SOURCE_RESEARCH.md` §2 结论） |
| [Oracynx/Contest-Server](https://github.com/Oracynx/Contest-Server) | 赛事评分系统 | MIT | **0★**，2026-05 | SP-10 大屏名次变更 FLIP 动画；API Key 鉴权评分端 | **仅参考** | Bun + ElysiaJS + MongoDB，技术栈完全不同 |
| [tingfeng3616/evaluation-scoring-system](https://ithub.global.ssl.fastly.net/tingfeng3616/evaluation-scoring-system) | 评审评分系统 | MIT | **0★**，2026-06 | SP-7：**多身份加权评分**、**按赛道分类排名而非强制总榜**、现场流程控制 | **仅参考** | 星数 0；但其"分类排名"设计与源 20/22 的研究结论互相印证，值得采纳 |
| [Upstream-Creatives/eodsa-production](https://github.com/Upstream-Creatives/eodsa-production) | 赛事管理 | MIT | 少量 star | SP-7 评委指派 + 多维打分模型 | **仅参考** | Next.js 栈 |
| EMOT / WasteWise / EcoLoop / SmartSort-Secure / trash-to-treasure | 同类回收平台 | MIT / GPL-3.0 / 各异 | **0–1★**，均为个人毕设或黑客松 | FE-12 的 "Is It Recyclable? AI Check" 独立入口范式；多角色划分 | **仅参考** | 无一具备生产成熟度；SmartSort 为 GPL 相关，代码不可拷贝 |
| [微信订阅消息官方能力](https://developers.weixin.qq.com/miniprogram/dev/framework/open-ability/subscribe-message.html) | 平台原生能力 | 平台自带 | 官方文档，含三类回调事件 | FE-13 离线触达 | **直接使用（用 Go 标准库 `net/http` 调用，零 SDK）** | 长期订阅有类目限制；一次性订阅需每次用户点击授权（见待确认问题 6） |
| Digital Product Passport「分层透明」范式 | 设计范式 | — | 欧盟 ESPR 法规驱动的行业实践 | CO-5 方法学页、SP-6 举证包、UX-8 预估卡片的**信息架构** | **仅参考** | 无技术风险；采纳其结构即可 |
| Stripe 风格 Idempotency-Key | 设计范式 | — | 业界通行 | OP-6 幂等中间件 | **仅参考**（自研约 100 行） | 无 |

---

## 四、R14 改进需求池

编号沿用现有前缀体系并从各前缀现有最大编号往后排：`FE-` 从 9 起、`OP-` 从 5 起、`UX-` 从 6 起、`SP-` 从 6 起、`CO-` 从 5 起；本轮新增 `SEC-` 安全/正确性前缀（SEC-1 起，承接 team-lead 实测探针发现的 4 项 P0 缺陷）。

**通用验收前提（以下每条需求均隐含，不再逐条重复）**：
- C 端为微信小程序环境，**禁止引入依赖 `document` / `window` / `navigator` 的浏览器库**；
- 后端**禁止使用数据库专有 SQL 聚合函数**（如 `DATEDIFF`、`GROUP_CONCAT`、窗口函数、`JSON_EXTRACT`），聚合逻辑一律在 Go 层完成；
- 每条需求必须在 **MySQL（生产）与内存 sqlite（测试）双环境**下通过测试；
- 除 OP-8 明确论证的 excelize（单一）新增运行时依赖外，**其余需求一律零新增运行时依赖**（gopdf 已否决，PDF 改走前端打印）；
- 新增/变更端点必须沿用既有响应信封与错误码约定，且不得破坏现有 119 端点的契约测试。

| 编号 | 类别 | 需求名称 | 用户故事 | 优先级 | 价值 | 预估复杂度 | 依赖的开源参考 | 验收标准 |
|------|------|---------|---------|--------|------|-----------|--------------|---------|
| **UX-8** | 体验 | 投放前规则透明与积分预估 | 作为准备投放的学生，我希望在点击提交之前就看到预计积分/碳减排、计算公式、以及可能被拒的情形，以便我对结果有预期、不会事后感到被欺骗 | **P0** | 直接对抗行业头号信任杀手"隐形规则"（源 23：箱体标着回收却判不可回收、5 元以上需人工审核这条规则事前不可见）。成本极低、信任收益极高，且是 CO-5 与 FE-11 的前端落点 | **S**（2–3 人日） | DPP「分层透明」范式（摘要先行→方法与出处→版本日期→可下钻）；ghg-calculator 的 factor+source 输出结构 | 新增 `POST /recycling-orders/preview`（**不落库、不发分**），返回 `estimated_points`、`estimated_carbon_kg`、`factor_value`、`factor_version`、`formula_text`、`review_rule`（例："单笔 > 5kg 需人工核验，预计 2 小时内完成"）、`possible_reject_reasons[]`；<br>AICapture 提交按钮上方渲染该卡片，用户必须看到后方可提交；<br>实际结果与预估不一致时，订单详情页显式标注差异及原因；<br>复用既有 `carbon_service` 计算逻辑，**预估与实发必须走同一函数**（提供一致性单测）；<br>预估接口不写库、不计入限流配额之外的额外成本 |
| **FE-11** | 功能增强 | 积分与碳流水账本 | 作为用户，我希望看到每一笔积分和碳减排的来源、时间、关联订单和计算依据，以便我相信这个数字不是拍脑袋来的 | **P0** | 源 25 的投诉核心就是"积分说没就没、客服失联"；当前 C 端余额是个黑盒数字。同时这是 SP-6 举证数据包的**最小可核验单元** | **S–M**（3–5 人日） | ghg-calculator：每次计算返回 factor + source database + 版本的披露结构 | 新增 `GET /points/ledger?page&size&type`，每条返回 `amount`、`balance_after`、`source_type`（投放/核验/兑换/管理员调整/邀请/挑战）、`ref_id`、`created_at`；<br>碳流水额外返回 `weight_kg`、`factor_value`、`factor_version`、`formula_text`；<br>C 端"我的"新增流水页，支持按类型筛选与下拉分页；<br>提供 `余额 == 流水累加` 的一致性自检测试（含管理员调分场景）；<br>分页与求和在 Go 层完成，不使用窗口函数；<br>管理员调分（`AdjustPoints`）必须写入流水且带操作人与原因 |
| **CO-5** | 内容/碳 | 碳核算方法学披露页 | 作为评委/学校/关心真实性的用户，我希望看到这些碳减排数字是怎么算出来的、系数来自哪里、边界是什么、有什么不确定性，以便判断这不是漂绿 | **P0** | CO-4 已有系数表与热更新但**对外零披露**——缺方法学说明是最典型的漂绿特征（源 35）。同时是 SP-6、UX-8、CO-6、CO-7 四项的共同依赖 | **S**（2–3 人日） | GHG Protocol「活动数据 × 排放因子」范式；ISO 14067 产品碳足迹概念；ghg-protocol-toolkit 的不确定性声明字段（仅参考，0★ 不可依赖）；DPP 分层透明 | `carbon_coefficients` 表扩展：`source_name`、`source_url`、`version`、`valid_from`、`boundary`（例："仅计入材料替代减排，不含运输与分拣能耗"）、`uncertainty_note`；<br>新增 `GET /carbon/methodology` 只读接口，返回全部在用系数及其溯源信息与生效时间；<br>C 端个人碳页、证书页、UX-8 预估卡片均提供入口链接；<br>**页面必须明示合规底线**："本平台采用简化排放因子法，非完整生命周期评价（LCA），所得数值不等同于 CCER 等可交易碳资产"；<br>系数变更历史可查（不覆盖写，追加版本）；<br>后台系数编辑时 `source_url` 与 `version` 为必填 |
| **OP-6** | 运营/工程 | 关键写接口幂等与防重复提交 | 作为系统维护者，我希望同一次投放提交或核验在网络重试、用户连点的情况下只生效一次，以便积分不会被重复发放 | **P0** | 弱网重试是小程序常态；重复发分既是资损，也是赛事场景下的作弊面。同时是 OP-9 离线队列安全重放的**前置条件** | **S–M**（3–4 人日） | Stripe 风格 Idempotency-Key 范式（仅参考，自研约 100 行中间件） | `POST /recycling-orders/submit`、`/m/verify-delivery`、`/exchange-orders/create`、`/certificates/issue` 四个端点支持 `Idempotency-Key` 请求头；<br>新增 `idempotency_records`（`key` 唯一索引 + `endpoint` + `user_id` + `response_snapshot` + `status_code` + `created_at`）；<br>重复键返回**首次的响应体与 HTTP 状态码**，且不重复执行副作用；<br>并发同键请求测试（sqlite 内存 + MySQL 各一轮）必须只产生一条业务记录；<br>过期清理用标准库 `time.Ticker`，**不引入 cron 依赖**；<br>缺失该头时保持原有行为（向后兼容） |
| **OP-5** | 运营/工程 | 全局操作审计日志 | 作为运营/赛事组委，我希望所有管理端写操作（调分、改配置、改系数、核验、驳回、申诉裁决）都有留痕，以便发生争议时可回溯，并向评委证明数据未被人为篡改 | **P0** | 当前仅 `org_cert_audit_log` 一处有审计，而 `AdjustPoints` / `UpdateConfig` / 系数导入 等最高危写操作**零留痕**。源 5 明确"初审重点核查数据真实性"——无审计等于无法自证 | **M**（4–6 人日） | go-admin 的中间件式访问日志 + Trace ID 设计（借鉴，不引入）；已交付 `StructuredLogger` 中间件可扩展 | 新增 `audit_logs`（`actor_type`/`actor_id`/`action`/`resource`/`resource_id`/`before`/`after`/`ip`/`trace_id`/`created_at`）；<br>以 Gin 中间件形式对 `/api/v1/admin/**` 与 `/api/v1/m/**` 的**全部非 GET 请求**自动落库；<br>`before`/`after` 存为 JSON **字符串**（列类型 TEXT，规避 MySQL/sqlite 的 JSON 类型差异），序列化用标准库 `encoding/json`；<br>敏感字段（密码、token、手机号）写入前脱敏，提供脱敏单测；<br>后台新增只读审计查询页（按 actor / action / 资源 / 时间范围筛选 + 分页）；<br>**写审计失败不得阻断主业务流程**，但必须计入 `/metrics` 的 `plastic_chain_audit_write_failed_total`；<br>审计记录仅追加、不提供删除/修改接口 |
| **OP-8** | 运营/工程 | 后台数据导出（ZIP 证据包 + XLSX + CSV，PDF 走前端打印） | 作为运营，我希望把订单、用户、碳数据、赛事榜单按时间范围导出为可核验的证据包，以便做线下汇报与赛事材料提交 | **P1** | CO-4 系数导出已有先例但主业务数据无导出能力；是 SP-6、CO-7 的**硬前置**。依赖决策已由 team-lead 实测拍板（见 §六 决策二）：**采纳 excelize（XLSX），否决 gopdf（PDF 改前端打印），证据包本体用标准库零依赖** | **M**（5–7 人日） | **qax-os/excelize/v2 v2.11.0**（BSD-3，纯 Go 无 CGO，`go list -m -versions` 实测可达 v2.11.0、goproxy.cn 通）+ 标准库 `archive/zip` / `crypto/sha256` / `encoding/csv`（零依赖）；PDF 改走浏览器原生 `@media print` | **依赖论证（team-lead 决策，2026-08-03）**：① **XLSX 采纳 excelize**——xlsx 是 OOXML+ZIP 复合格式，手写等于重造轮子，直接违反「不要重复造轮子」；excelize 纯 Go、无 CGO、MIT、事实标准，正是该用的地方；② **PDF 否决 gopdf**——渲染中文须内嵌 CJK TTF（数 MB 资产 + 字体授权审查），而浏览器打印生成的 PDF 能 1:1 还原后台已渲染视图、保真度更优，故 PDF 改走 `@media print` 前端打印，零依赖零字体风险；③ **证据包本体用标准库**——`archive/zip` + `crypto/sha256` 生成 ZIP + manifest 校验清单，零依赖；SP-6 核心价值在「可验真」，manifest 的 sha256 才是关键，不是文件格式；<br>新增 `GET /admin/export/{orders,users,carbon,leaderboard}?format=zip&from&to`；<br>导出包结构：**ZIP（stdlib）内含 XLSX（excelize）+ CSV（stdlib `encoding/csv`）+ 证据图（后台已渲染截图/图表）+ manifest.json（含每个文件的 `sha256` 与生成时间）**；PDF 由前端 `@media print` 打印产出，不进后端依赖；<br>ZIP 流式写出，10 万行数据峰值内存 < 200MB（提供压测记录）；<br>导出动作写入 OP-5 审计；导出端点受 OP-7 权限点保护；<br>excelize 单一依赖登记进 OP-10 的 SBOM；<br>导出数据的 PII 默认脱敏 |
| **SP-6** | 赛事 | 赛事举证数据包一键导出 | 作为准备参加"挑战杯 / 中国国际大学生创新大赛"的项目负责人，我希望一键导出带时间范围的运营举证数据包（ZIP 证据包 + 可核验链接），以便直接作为评审材料证明本项目有试点、有数据、有用户、有量化贡献 | **P0** | **本轮最高价值项。** 评审规则实测（源 5）：「无试点、无数据、无用户 → 直接低分」「需 ≥3 个月试点运营数据」「社会价值强调可量化贡献」「初审核查数据真实性，淘汰约 80%」。塑链已有 119 端点的真实运营数据，**却完全没有把它变成评审材料的能力**——这是把既有资产直接转化为赛事竞争力的最短路径 | **M**（6–8 人日，依赖 OP-8） | DPP「分层透明 + 方法学 + 可核验链接」信息架构；已交付 SP-4 `/open/cert/verify/:cert_no` 作为第三方可独立核验锚点 | `POST /admin/contest-packages`（入参：时间范围、组织/团队范围、赛事模板 ID）异步生成，`GET /admin/contest-packages/:id` 查状态与下载；<br>包内必须包含 5 部分：<br>① **运营概览视图（前端 `@media print` 导出 PDF）**：注册数、活跃数、投放单量、总重量、总碳减排、覆盖回收点数、参与团队数、覆盖学校数，附时间序列图；<br>② **明细 Excel**：脱敏后的订单级数据（保留可核验的订单号与时间）；<br>③ **方法学说明**：引用 CO-5 内容，含"简化因子法、非 LCA"的声明；<br>④ **可核验清单**：每份证书的 `cert_no` + 公开核验 URL，评委可自行抽查；<br>⑤ **数据完整性声明**：生成时间、数据截止时间、覆盖天数、审计日志条数、风险单占比（来自 SP-8）、全包文件的 SHA-256 摘要；<br>所有聚合在 Go 层完成；<br>生成动作写入 OP-5 审计；<br>PII 脱敏规则本身写在包内可核验；<br>提供一次端到端集成测试（构造 3 个月模拟数据 → 生成包 → 校验五部分齐全且摘要可复现） |
| **SP-8** | 赛事 | 数据可信度与反作弊评分 | 作为赛事组委/评委，我希望看到平台自带的异常检测结论（刷单、异常重量、同一核验员集中核验等），以便我相信榜单与碳数据没有被刷 | **P0** | 源 5 强调数据真实性且存在盲审；源 21 记录了 Duolingo 上"为保连胜刷简单任务"的 gamification misuse——映射到塑链就是**小重量高频投放刷榜**。当前零反作弊机制，一旦被质疑将直接失分 | **M**（5–7 人日） | 无可直接依赖的开源方案（垂直生态薄弱，见 §2.7 结论 A）；采用规则引擎式自研，维度借鉴通用风控实践 | 新增 `risk_flags`（`order_id`/`rule_code`/`severity`/`detail`/`reviewed_by`/`review_result`/`created_at`）；<br>**至少实现 5 条规则**：① 同用户 T 分钟内订单数 > N；② 单笔重量超该材质历史 P99 阈值；③ 同一核验员对同一用户的核验占比 > X%；④ 同一设备指纹/IP 关联多账号；⑤ 上报重量与 AI 识别材质的合理区间不匹配；<br>阈值全部走 `sys_config` 热配置，**不硬编码**；<br>命中订单在后台列表高亮，支持人工"确认作弊 / 标记误报"，结果回写并可用于阈值调优；<br>SP-6 数据包输出"风险单占比"指标；<br>P99 等统计量在 Go 层计算（禁用数据库百分位函数）；<br>提供针对每条规则的构造性单测（正例 + 反例 + 边界） |
| **FE-9** | 功能增强 | 回收点实时状态与可交投能力标识 | 作为想去投递的学生，我希望在地图和列表上直接看到某个回收点现在能不能收、收哪些材质、是否已满溢、上次清运时间、营业时间，以便我不会白跑一趟 | **P1**（信任侧接近 P0，但改造面比 UX-8 大） | 源 24 记录的"三连拒"是最前端的流失点：大门紧锁、满溢 9 天未清运、地图不标注哪些点具备交售功能。这类流失在现有漏斗埋点里**完全不可见** | **M**（4–6 人日） | ECOVERSE / SmartBins 的"填充度预警"模型（仅参考）；地图能力沿用已交付 CO-1 | `RecoveryPoint` 扩展：`status`（open/full/closed/maintenance）、`accepted_materials`（逗号分隔字符串或关联表，**不用 JSON 列**）、`business_hours`、`last_cleared_at`、`capacity_hint`；<br>`GET /recovery-points` 与 `GET /recovery-points/near` 返回上述字段；<br>C 端地图 Marker 按状态着色**且同时用图标形状区分**（不依赖颜色单独传达信息，对齐 UX-6 国标要求）；<br>列表项显示"可交投材质"标签与"距上次清运 N 天"；<br>`status != open` 的点位默认置底，且**不参与"最近可用点"推荐**；<br>"N 天前"在 Go 层用 `time` 包计算，**不使用 `DATEDIFF` / `julianday`**；<br>后台回收点管理页可维护上述字段并写审计（OP-5） |
| **FE-10** | 功能增强 | 争议申诉与工单闭环 | 作为订单被拒绝或积分未到账的用户，我希望能在订单详情里一键发起申诉并看到处理进度与最终结论，以便我不用跑去黑猫投诉 | **P1**（信任侧接近 P0） | 源 23 + 源 25 显示"拒收无解释 + 客服失联"是行业口碑崩塌的直接诱因；校园场景中负面口碑扩散速度更快。同时申诉闭环数据本身就是赛事"治理机制与用户满意度"的举证素材 | **M**（5–7 人日） | 无需外部依赖；状态机模式复用本仓已交付 FE-2 加工坊批次状态机 | 新增 `Appeal` 模型（`order_id`/`user_id`/`reason_code`/`description`/`image_urls`/`status`/`handler_id`/`resolution`/`due_at`/时间戳）；<br>C 端：`POST /appeals`、`GET /appeals`、`GET /appeals/:id`；后台：`GET /admin/appeals`、`POST /admin/appeals/:id/resolve`；<br>**`RejectOrder` 必须写入结构化 `reject_reason_code` 并在 C 端订单详情可见**（这是本条的前置改造）；<br>申诉状态每次变更触发 FE-3 站内通知（若 FE-13 已上线则同时发订阅消息）；<br>`due_at` 超时在后台列表高亮，超时率进入 `/metrics`；<br>状态机非法迁移必须被拒绝并有单测覆盖；<br>裁决动作写入 OP-5 审计 |
| **UX-6** | 体验 | 小程序原生无障碍适配（替代 overlay 路线） | 作为使用读屏软件的视障学生，我希望能独立完成"拍照识别 → 提交投放 → 查看积分"全流程，以便我也能参与校园碳普惠 | **P1**（既有路线图 UX-5 的技术路径细化，**标注：已在既有路线图中**） | 既有 UX-5 长期未启动。**本轮的关键贡献是否决了错误路线并给出正确路径**：Sienna / a11y-control / a11ize 等 overlay 全部依赖 `document`，在微信小程序双线程架构下**一行都用不了**；正确解法是官方 ARIA 属性 + 结构化改造 | **M**（6–8 人日） | 微信官方 `aria-component`（基础库 ≥2.7.1，Skyline/WebView 双支持）+ 开发者工具「无障碍访问模式插件」；国标信息无障碍**基本级 19 项**；**dequelabs/axe-core**（MPL-2.0，7,364★）仅用于**管理后台**（有真实 DOM） | **C 端（零依赖）**：<br>① 全部 `image` / `icon` / 纯图标按钮补 `aria-label`，交互元素补 `aria-role`；<br>② 弹层展开时底层容器设 `aria-hidden="true"`（修复层级聚焦错误）；<br>③ 浮动/固定元素按正常文档流书写（修复聚焦顺序错误）；<br>④ 触控目标 ≥ 44×44px；<br>⑤ **不以颜色单独传达状态**（状态色 + 文字或图标双编码）；<br>⑥ 文本对比度 ≥ 4.5:1（WCAG 1.4.3）；<br>⑦ 用开发者工具无障碍插件逐页验收，并**开启 VoiceOver/TalkBack 闭眼走通核心三流程**；<br>⑧ **明令禁止引入任何依赖 `document` 的第三方 a11y 库**；<br>**后台**：axe-core 接入 vitest（**devDependency，不得进运行时产物**，规避 MPL-2.0 传染），核心 5 页 0 个 critical 违规；<br>低基础库版本需优雅降级（ARIA 属性缺失不影响功能） |
| **UX-7** | 体验 | 适老 / 大字号 / 减弱动效模式 | 作为视力不佳或对动效敏感的用户，我希望开启"大字号 + 减弱动效"模式，以便我看得清，也不会晕 | **P1** | a11y widget 的共识功能集（字号 80–200% 缩放 / 高对比 / 减少动效 / 焦点可见）在小程序内需以**主题变量**方式重做而非 overlay。已交付 OP-3 的微交互动画目前**没有关闭开关**，对前庭敏感用户是伤害 | **M**（4–6 人日） | 小程序 `wx.getSystemInfoSync().fontSizeSetting`（跟随微信全局字号，作为默认值来源）；WCAG 1.4.4 / 1.4.6 / 2.3.3 | 定义全局 CSS 变量 `--fs-scale`（1.0 / 1.25 / 1.5）与 `--motion`（full / reduced），挂在页面根容器 class 上；<br>首次进入读取 `fontSizeSetting` 作为 `--fs-scale` 默认值（**尊重用户在微信里已有的设置，不让他再设一遍**）；<br>用户手动选择持久化到 `wx.setStorageSync`，在 `App.onLaunch` 恢复；<br>`--motion: reduced` 时，`GameFx` 与页面转场降级为无动画（OP-3 需提供该开关）；<br>在 Home / AICapture / Mall / GamificationCenter 四页验证 150% 字号下**不截断、不重叠、不横向溢出**；<br>零新增依赖 |
| **FE-13** | 功能增强 | 微信订阅消息离线触达 | 作为投递后等待核验的用户，我希望核验结果通过微信服务通知推送给我，以便我不必反复打开小程序查看 | **P1** | 已交付 FE-3 只解决站内消息与 WebSocket 在线推送，**离线用户零触达**——而回收场景的等待期正是用户不会主动打开小程序的时候（源 23 中用户等了两周才发现被拒） | **M**（5–7 人日） | 微信官方《小程序订阅消息开发指南》（含 `subscribe_msg_popup_event` / `change_event` / `sent_event` 三类回调） | C 端在"提交投放"按钮的**点击上下文内**调用 `wx.requestSubscribeMessage`（平台要求必须由用户点击触发）；<br>后端调用 `subscribeMessage.send` 使用 **Go 标准库 `net/http`，不引入任何微信 SDK**；<br>新增 `user_subscribe_grants`（`user_id`/`template_id`/`status`/`granted_at`/`revoked_at`），依据三类回调事件更新；<br>未授权或已拒收的用户**自动降级为站内通知**，不得报错；<br>发送失败写入 OP-5 审计并进入有上限的重试队列；<br>提供 mock 微信服务端的单测（覆盖 accept / reject / send 成功 / send 失败四条路径）；<br>模板类目与长期订阅可行性需先确认（见待确认问题 6） |
| **OP-9** | 运营/工程 | 弱网请求队列与断线重放 | 作为在地下车库、宿舍等弱网环境投递的用户，我希望提交失败的操作被暂存并在网络恢复后自动重发，以便我不用从头再来一遍 | **P1** | 已有 `OfflineTip` 组件**只提示不兜底**。配合 OP-6 幂等键后重放才是安全的——这也是 OP-6 优先于本条的原因 | **M**（4–6 人日） | Service Worker Background Sync 的**语义**（小程序无此 API，需自研等价物）；小程序 `wx.setStorageSync` + `wx.onNetworkStatusChange` | `frontend-mini-program/src/utils/` 新增 `offlineQueue.ts`；<br>**仅允许幂等安全的 POST 入队**（白名单机制，与 OP-6 支持的端点一致）；<br>队列持久化到 storage，容量上限与过期时长可配置，超限按 FIFO 丢弃并告知用户；<br>`wx.onNetworkStatusChange` 恢复后按 FIFO 重放，**携带原始 `Idempotency-Key`**；<br>重放结果通过站内通知告知用户成功/失败；<br>vitest 覆盖入队 / 重放 / 幂等去重 / 超限丢弃 / 过期清理五条路径；<br>**禁止引入依赖 `window` / `navigator` 的浏览器库** |
| **SP-10** | 赛事 | 大屏投影自适应与断网兜底 | 作为赛事现场运维，我希望大屏在任意分辨率的投影仪上都不裁切，断网时显示最后一次快照而不是白屏，以便现场演示不翻车 | **P1** | 已交付 SP-1 实时大屏是项目对外**曝光度最高**的界面，一次白屏就是演示事故。`OPEN_SOURCE_RESEARCH.md` §4 已给出稳定性基线但**从未转化为验收项** | **S–M**（3–5 人日） | **DataV-Team/DataV**（MIT，9,691★，但 2024-06 已停更）的 `dv-full-screen-container` 等比缩放实现——**借鉴设计，不引入依赖**（几十行代码，自己写更可控且避开停更风险） | 大屏以 **1920×1080 为固定设计稿**，用 `transform: scale` 等比缩放并居中，**留黑边不裁切**；<br>用 `ResizeObserver` 驱动重算（后台有真实 DOM，可用）；<br>WebSocket 断开时展示最后一次快照数据 + "数据更新于 HH:mm:ss（连接已中断）"角标，**不得白屏**；<br>重连按 1s→2s→4s→8s 指数退避，上限 30s；<br>ECharts 配置 `animation: false`；数据点超阈值时启用 `sampling: 'lttb'`；<br>快照持久化到 `localStorage`，刷新后仍可兜底；<br>提供"断网 → 刷新 → 恢复"的手工验收脚本；<br>零新增运行时依赖 |
| **SP-7** | 赛事 | 五维自评看板（对标评审维度） | 作为项目负责人，我希望在后台看到项目在「社会价值 / 实践过程 / 创新意义 / 发展前景 / 团队协作」五个维度上的当前数据支撑度与缺口，以便我知道下一步该补什么材料 | **P1** | 把公开的评审维度直接产品化，使每次迭代都能回答"这在给哪个维度加分"。挑战杯分值 30/25/20/15/10、国创赛五维（源 2/3/4）均已公开 | **S–M**（4–6 人日，依赖 SP-6 的聚合口径） | 挑战杯与国创赛官方评审规则；tingfeng3616/evaluation-scoring-system 的**分类排名与多身份加权**设计（仅参考，0★） | 后台新增"赛事自评"页；<br>每个维度配置两类指标：**自动取数指标**（社会价值 ← 累计碳减排/服务人数/覆盖学校数；实践过程 ← 试点天数/真实订单数/回收点数/连续运行天数）与**人工证据槽**（专利、合作协议、媒体报道、用户访谈）；<br>显示"已满足 / 待补充"清单与完成度百分比；<br>**维度权重可配置**（不同赛事权重不同，走 `sys_config`）；<br>每个自动指标旁可展开查看**口径说明与计算公式**（避免自己也变成黑盒）；<br>所有聚合在 Go 层；<br>"试点天数 ≥ 90 天"作为显式门槛项高亮（对应源 5 的硬要求） |
| **FE-12** | 功能增强 | 游戏化反疲劳与动机重构 | 作为已经参与两个月的用户，我希望即使某天忘了投放也不会前功尽弃，并且系统告诉我的是"我做到了什么"而不是"我得了几分"，以便我的参与热情不会在第六周掉到基线以下 | **P1** | 研究证据明确（源 18/19/20/21/22）：可预期的有形奖励削弱内在动机 d=−0.28~−0.40；游戏化参与度第六周跌破基线、长期留存 −15%；纯竞争排行榜使约 40% 的人表现更差。**塑链已交付 FE-8 + 等级 + 徽章 + 连续投放 + 三层排行榜，正处在风险区** | **M**（5–7 人日） | isuru89/oasis 的 YAML 声明式规则建模（仅参考，76★ 已停更）；gamify-ui/core 的 StreakManager 分层奖励结构（仅参考）；自决理论（自主/胜任/归属） | ① **连胜保护**：新增"补签卡"（每月 N 张，可配置），断签后可补，避免损失厌恶带来的焦虑与弃坑；<br>② **奖励衰减与上限**：同一行为的重复奖励按配置曲线递减并设日/周上限，写入 `sys_config`（同时抑制 SP-8 关注的刷单动机）；<br>③ **文案从评价式改为信息式**：徽章与进度文案统一改写为"你完成了 5 项中的 4 项""本月你的投放覆盖了 3 种材质"，去除纯评价性表述（这是**近乎零成本、证据支持最强**的一项）；<br>④ **降低个人总榜默认曝光**：个人榜改为可选入口，首页默认展示"个人进度 + 团队协作进度"（对应竞争+协作优于纯竞争的结论）；<br>⑤ 所有阈值/曲线走配置，不硬编码；<br>⑥ 上线后以既有 UX-4（NPS·CSI）与留存曲线做前后对比，**在 R15 复盘中给出数据结论**；<br>零新增依赖 |
| **CO-6** | 内容/碳 | 环境效益等价物换算 | 作为普通学生，我希望知道"我减排的 3.2 kg CO₂e 相当于什么"，以便这个数字对我有实际意义 | **P1** | 抽象数字无法驱动行为；等价物是环保产品的通用转化手段。同时是分享海报（OP-4）与证书页的核心素材。**但换算系数本身必须可溯源，否则是新的漂绿点** | **S**（2–3 人日，依赖 CO-5） | DPP 分层透明原则（每条声明都要能点开看出处） | 新增 `equivalence_factors` 配置表（`name` / `unit` / `factor` / `source_name` / `source_url` / `version`）；<br>`GET /carbon/equivalents?carbon_kg=` 返回 3 条换算结果（如：≈ 少开 N 公里私家车 / ≈ N 棵树一天的固碳量 / ≈ N 个 500ml 塑料瓶）；<br>C 端个人碳页与证书页展示，**每条换算旁必须有 ⓘ 可查看来源与版本**；<br>后台可维护，`source_url` 与 `version` 为必填；<br>换算在 Go 层计算；<br>零新增依赖 |
| **UX-9** | 体验 | 首屏性能预算与分包治理 | 作为首次打开小程序的用户，我希望首页在 2 秒内可交互，以便我不会在等待中直接退出 | **P1** | C 端已有 20 个页面 / 33 个组件且仍在增长。**微信小程序主包有 2MB 硬上限，越界将直接无法发布**——这是会突然阻断发版的工程债 | **M**（4–6 人日） | 微信官方分包加载与分包预下载机制；已交付 OP-1 性能监控作为度量口 | 建立分包结构：将 `Verify*`（M 端四页）、`League` / `TeamLeaderboard`、`GamificationCenter` / `Challenges` 等低频页移入分包；<br>**主包体积 ≤ 1.5MB，并在 CI 中断言**（超限则构建失败）；<br>首页 `onLoad` 到首屏渲染完成 P75 ≤ 2s（用 OP-1 既有埋点度量，给出上线前后对比）；<br>图片统一走 CDN 且提供 WebP 与降级格式；<br>常驻小组件按需引入，去除未使用的 Vant 组件；<br>零新增依赖 |
| **OP-7** | 运营/工程 | 细粒度 RBAC 角色模型 | 作为平台管理员，我希望能给"回收点管理员 / 加工坊 / 学校管理员 / 赛事组委 / 只读评委"分配不同权限，以便对外开放系统而不必发放超级管理员账号 | **P2**（若确认多校区部署则升 P1） | 当前只有 `AdminAuth` / `MAdminAuth` 二元模型。SP-6 的"评委只读账号"、FE-2 加工坊、SP-3 跨校联赛都需要角色隔离；给评委发超管账号在赛事场景下是明显失分项 | **M–L**（7–10 人日） | **casbin/casbin**（Apache-2.0，20,304★，2026-08-03 活跃）的 PERM 模型 —— **借鉴设计，本轮不引入**；go-admin 多租户版的 GORM 钩子数据隔离（借鉴） | **决策论证（须写入设计文档）**：本项目角色数 ≤ 6、无多级角色继承、无跨服务权限传播，引入 casbin 的抽象与学习成本 > 收益；建议自研约 60–100 行的 `role → permission set` 映射 + 中间件。**若后续出现多校区 domain 隔离或 3 层以上继承，则应反转决策引入 casbin，并在届时单独论证**；<br>新增 `roles` / `user_roles` / `role_permissions` 三表；<br>权限点以 `resource:action` 字符串集中登记（如 `order:verify`、`config:write`、`export:read`）；<br>中间件 `RequirePerm("order:verify")`；<br>**现有 `AdminAuth` 映射为 `role=super_admin` 以保持向后兼容，既有 119 端点契约测试零回归**；<br>新增"评委只读"角色，**对抗测试证明其无法触达任何非 GET 端点**；<br>角色变更写入 OP-5 审计 |
| **OP-10** | 运营/工程 | 依赖许可证与 SBOM 合规清单 | 作为参赛与交付负责人，我希望有一份自动生成的依赖与许可证清单，以便回应赛事的知识产权合规质询 | **P2** | 源 6 明确要求"需符合基本开源规范、明确开源协议、不得存在知识产权纠纷、须说明基于哪个开源项目做了哪些改动"。OP-8 本轮采纳 excelize（纯 Go、BSD-3）单一新增依赖，更需要此清单兜底；gopdf 已否决不进依赖，无字体授权登记负担 | **S**（2 人日） | `go list -m -json all` + `npm ls --json`（标准工具链，零依赖）；CycloneDX 格式规范（仅参考字段命名） | 新增 `make sbom`，生成 `docs/SBOM.md`：模块名 / 版本 / 许可证 / 用途 / 直接或间接依赖 / 引入理由；<br>CI 中扫描到 **GPL / AGPL / SSPL 等强传染性许可证时告警**（本项目当前无，但 DataEase 为 GPL-3.0，若未来有人引入需拦截）；<br>**axe-core（MPL-2.0）须明确标注为 devDependency 且不进运行时产物**；<br>清单中单列一节"本项目借鉴但未依赖的开源项目及借鉴点"（直接回应源 6 的"须说明改动与贡献点"）；<br>清单纳入 R14 交付物与 SP-6 数据包 |
| **UX-10** | 体验 | 关键操作二次确认与可撤销 | 作为用户，我希望在兑换、取消等不可逆操作前得到确认，且下单后短时间内可撤销，以便误触不会造成实际损失 | **P2** | 原 roadmap X4（退出确认）从未落地；兑换扣分不可逆是投诉高发点（源 25 的情绪根源正是"积分没了且不可逆"） | **S**（2–3 人日） | 无需依赖，Vant `Dialog` 已具备 | 兑换 / 取消 / 删除统一走 `confirmAction()` 封装（含操作摘要与后果说明，不是泛泛的"确定吗"）；<br>`exchange_orders` 增 `cancellable_until`（下单后 N 分钟，N 走 `sys_config`）；<br>`POST /exchange-orders/:id/cancel` 在窗口内可退分并写审计（OP-5）与流水（FE-11）；<br>超窗返回明确错误码与文案；<br>时间比较在 Go 层完成；<br>零新增依赖 |
| **FE-14** | 功能增强 | 商城与订单的搜索筛选 | 作为商品或订单较多的用户，我希望能按关键词与条件筛选，以便快速找到目标 | **P2** | 当前 `ListItems` / `ListOrders` 为无条件列表；随内容增长会成为体验瓶颈。优先级低是因为当前数据量尚未构成实际痛点 | **S**（2–3 人日） | 无需搜索引擎；GORM `LIKE` + 索引足够（**明确否决 Elasticsearch 等重型方案**） | `GET /exchange-items?keyword&category&min_points&max_points&sort`；<br>`GET /recycling-orders?status&from&to&material`；<br>`LIKE` 查询必须转义 `%` 与 `_`（防通配符注入），提供对抗测试；<br>**不使用 MySQL 全文索引**（sqlite 不兼容，违反 DB 可移植约束）；<br>分页沿用统一信封；<br>零新增依赖 |
| **SP-9** | 赛事 | 双语（中 / 英）展示层 | 作为国际赛道的评委或外籍交换生，我希望以英文查看大屏、证书与首页，以便我能理解这个项目 | **P2** | 中国国际大学生创新大赛设国际赛道（源 3）；大屏与证书是对外展示面。低优先级是因为**收益取决于是否真的走国际赛道**（见待确认问题） | **M**（4–6 人日） | `vue-i18n`（成熟但需评估小程序编译兼容性）—— **本轮不引入**，改用自研轻量方案 | `src/locales/{zh,en}.ts` 字典 + 自研 `useI18n()` composable（< 50 行）；<br>**明确限定 scope：仅覆盖大屏、证书页、首页三处**，不做全站覆盖（避免为低确定性收益付出全站改造成本）；<br>语言可切换并持久化；<br>字典缺 key 时回退中文而非报错；<br>若后续确需全站国际化，再单独评估 `vue-i18n`；<br>本轮零新增依赖 |
| **CO-7** | 内容/碳 | 机构侧 ESG 数据摘要 | 作为合作学校或企业的管理者，我希望导出本机构师生在平台上的可持续贡献摘要，以便写进学校社会责任报告 | **P2** | `organizations` 与跨校联赛已具备数据基础；是 B 端合作与赛事"社会价值"举证的自然延伸。依赖 OP-8 与 SP-6，故排在其后 | **S–M**（3–5 人日） | GRI 305 / CDP 的披露字段命名（仅参考字段结构，不引入工具）；ghg-protocol-toolkit 的披露模板结构（仅参考） | `GET /admin/organizations/:id/esg-summary?from&to` 返回：参与人数、投放单量、总重量、分材质回收量、总碳减排、环比/同比；<br>可导出 PDF（依赖 OP-8）；<br>口径与 CO-5 方法学**完全一致**，文末必须附方法学链接；<br>**明确标注"本摘要为平台自报数据，非第三方鉴证报告"**；<br>聚合在 Go 层；<br>受 OP-7 权限点保护并写审计 |

| **SEC-1** | 安全/工程 | 脱敏函数 UTF-8 安全修复 | 作为在隐私展示场景（证书、榜单、ESG 摘要）调用脱敏函数的开发者，我希望 `MaskName`/`MaskAddress` 对中文不破坏 UTF-8 编码，以便脱敏结果在 JSON 与前端渲染中不是乱码方块 | **P0** | team-lead 探针实测 `MaskName("张三")` 输出 `"\xe5*"`，JSON 序列化为 `{"name":"\ufffd*"}`，前端渲染成乱码方块。`MaskPhone`/`MaskStudentID` 因纯 ASCII 侥幸安全。**当前这 4 个函数全库无调用**——是埋着的地雷，一旦有人在隐私展示场景调用就爆 | **S**（1–2 人日） | Go 官方 `unicode/utf8` 包：用 `utf8.RuneCountInString` 计字符数、`utf8.DecodeRuneInString` 取首/尾 rune，按 rune 而非 byte 遍历与切片；`golang.org/x/text/width` 处理全角（仅参考） | 脱敏改用 **rune 切片**：保留首 1 个可见字符 + `*` 掩码 + 尾部（如"张三"→"张*"，"北京市朝阳区…"→"北京***区"）；`MaskName("张三")` 输出合法 UTF-8 且 `utf8.ValidString` 为 true；序列化 JSON 无 `\ufffd`；`MaskPhone`/`MaskStudentID` 维持纯 ASCII 掩码但统一到同一 rune 安全实现；为 4 个函数补**首个单元测试**（含中文、emoji、混合串正例 + 边界）；并将调用点接入至少一处真实隐私展示（如 CO-7 / SP-6 脱敏字段）以暴露回归 |
| **SEC-2** | 安全/工程 | JWT 最小密钥长度与算法白名单校验 | 作为系统安全负责人，我希望 `jwt.Init` 拒绝过短或空密钥并强制 HS256 算法白名单，以便没有人能用空密钥签发 admin token | **P0** | team-lead 三探针实测：`alg=none` 被库层拒 ✅、`refresh` 冒充 `access` 被拒 ✅、但 **`jwt.Init("")` 后能成功签发并校验 `Role=admin` 的 token 🔴**。`config.go:50-53` 仅判 `JWT_SECRET != ""`，不校验长度；RFC 7518 §3.2 要求 HS256 密钥 ≥ 32 字节。若配置为空/短密钥即存在提权面 | **S**（1–2 人日） | `golang-jwt/jwt/v5` 的 `jwt.WithValidMethods([]string{"HS256"})` 最佳实践（显式算法白名单，防 alg 混淆）；RFC 7518 §3.2（HS256 密钥 ≥ 32 字节）；`crypto/rand` 生成合规密钥 | `jwt.Init(secret)` 增加**长度校验**——`len(secret) < 32` 直接返回错误并阻断启动（fail-fast），`config.go` 启动期断言；签发与解析均通过 `jwt.WithValidMethods([]string{"HS256"})` 强制算法白名单；补 3 个探针单测并保持绿：`alg=none` 拒、`refresh` 冒充 `access` 拒、`Init("")` 及 `Init("short")` 拒（无法签发 admin token）；密钥长度阈值走常量/配置，不硬编码魔法数于调用点 |
| **SEC-3** | 安全/体验 | C 端路由守卫与未登录态引导 | 作为未登录用户，我希望访问需登录的页面时被引导去登录，而不是进到页面看着接口报错，以便我不会困惑或以为功能坏了 | **P0** | team-lead 探针：`frontend-mini-program` 20 个页面零路由守卫，全库无 `beforeEach`。后端 `MAdminAuth()` 中间件守住了数据层，**非越权漏洞**，但未登录用户能进到页面再看着接口报错，是 UX 缺陷且会暴露内部错误文案 | **S–M**（2–4 人日） | vue-router 官方「导航守卫（Navigation Guards）」`router.beforeEach` 模式；微信 `wx.login`/`wx.checkSession` 会话态判定；与已交付 FE-3 登录态 store 联动 | 在 `router.beforeEach` 中对需登录页面（个人中心、投放、积分、商城、申诉等）增加 `meta.requiresAuth` 判定；未登录时跳转登录页并携带 `redirect`（登录后回跳），**不渲染报错页**；数据接口 401 也被前端拦截并触发登录引导（不暴露原始错误文案）；M 端（核验等）沿用既有后端 `MAdminAuth()`，前端增加对应 `requiresM` 守卫；为守卫逻辑补 vitest（覆盖已登录/未登录/会话过期三种路径）；改 `beforeEach` 不得影响 OP-9 离线队列的 storage 写入 |
| **SEC-4** | 工程/质量 | 核心盲区包测试覆盖补盲 | 作为维护者，我希望 `cmd/server`、`internal/app`、`internal/config`、`internal/dto`、`internal/model`、`pkg/crypto`、`pkg/errcode`、`pkg/jwt` 八个包有基础测试，以便缺陷（如 SEC-1/SEC-2）在合入前就被拦住，而不是躺在零覆盖盲区里 | **P0** | team-lead 探针指出这 8 个包零测试覆盖，且 SEC-1 与 SEC-2 两个真实缺陷正是从这片盲区探出——证明零覆盖不是"没必要测"而是"缺陷藏在这里"。与 §批次 0 的 `api.get` 崩坏、Dockerfile 断裂同属"地基缺陷"，须一并清障 | **M–L**（8–12 人日，与 SEC-1/SEC-2 修复同步落地） | Go 官方 `testing` + `testing/quick`（表驱动/属性测试）；`net/http/httptest` 测 handler；`stretchr/testify` 或标准库 `cmp`；覆盖率基线用 `go test -coverprofile` 设门禁 | 为上述 8 个包补齐**最小可用测试集**，至少覆盖：配置加载与校验（`internal/config`）、路由装配冒烟（`internal/app` 启动不崩、关键端点 200）、DTO 校验（`internal/dto`）、模型 CRUD 在 sqlite 内存跑通（`internal/model`）、错误码映射（`pkg/errcode`）、**`pkg/crypto` 4 函数 + `pkg/jwt` 算法白名单/长度校验（即 SEC-1/SEC-2 的回归测试）**；CI 增加 `go test -coverprofile` 并对这 8 个包设**增量覆盖率门禁**（新代码 ≥ 60%）；所有测试在 MySQL + 内存 sqlite 双环境通过；不要求 100% 覆盖，但须把已知盲区变成已知安全区 |

| **FE-15** | 功能增强 | 积分流水后端接通（消除契约幻觉） | 作为准备查看积分来源的用户，我希望积分流水的后端接口真实存在且能被 C端流水页调用，以便"积分从哪来"不是空话、也不是四层齐备中间空心的幻觉 | **P0** | R13 第三轮审计 P0-D（证据 `docs/R13-contract-audit-round3.md` §3）：model(models.go:85)+repository(points_repository.go)+前端 `api/index.ts:566` `listPointsTransactions()`+前端测试(`api.test.js:223`) 四层齐备，但 backend handler 与路由注册为零、C端无页面调用。当前不产生 404，产生"契约幻觉"——`api.test.js:223` 测的正是后端不存在的接口。产品经理拍板 **A（补齐而非删除）**：积分"从哪来"是真实高频需求（赛事场景尤甚），仓储层已就绪只缺 handler | **S–M**（2–4 人日） | 复用既有 `points_transactions` model + `points_repository`；与 FE-11 同源，实现时合并交付 | 新增后端 handler + 路由注册，路径**对齐 FE-11 契约 `GET /points/ledger`**（单一规范路径，避免与既有 `/points-transactions` 命名分裂）；<br>复用既有 model+repo，不重建；<br>前端 `listPointsTransactions()` 作为 FE-11 C端流水页的客户端；<br>删除/改写 `api.test.js:223` 那条"测不存在接口"的伪测试，改为对真实 handler 的契约测试（含"余额==流水累加"）；<br>聚合在 Go 层（禁用 DB 专有聚合）；<br>MySQL+sqlite 双跑；<br>本条与 FE-11 视为同一交付，验收时一次性串通<br><br>**PM 页面设计裁定（决策 A 落地，供工程师直接照做）**：① 入口——"我的"积分余额卡片下加「积分明细 / 我的碳」入口，与 FE-11 同页（建议合并为一页、按 type 分组）；② 列表项——按时间分组（今天/昨天/更早），每笔含 `[图标+文字双编码的 source_type（对齐 UX-6，不以颜色单独传达)] + 来源描述（"回收投放 · 订单 #1234"）+ 带符号金额（+/− 用符号与文案，不纯红绿）+ 该笔后余额 balance_after + created_at`；碳流水行额外展 `weight_kg / factor_value / factor_version / formula_text`（可下钻）；③ 交互——点击 ref_id 跳订单详情（衔接 FE-10 异议闭环）；④ 筛选——按 type（投放/核验/兑换/管理员调整/邀请/挑战）多选 + 可选 from&to；⑤ 分页——下拉分页（page&size），默认 created_at 倒序，聚合/求和在 Go 层、禁用窗口函数（对齐 DB 可移植）；⑥ 一致性——页顶余额 == 流水累加（含管理员调分），AdjustPoints 须写入流水且带操作人与原因；⑦ 契约——GET /points/ledger（对齐 FE-11），listPointsTransactions() 作客户端，api.test.js:223 伪测试改为真实契约测试 |
| **SEC-5** | 安全/工程 | pprof / metrics 生产裸奔收敛 | 作为安全负责人，我希望生产环境的诊断与指标端点受保护，以便进程内存快照与经营指标不会对任意匿名请求敞开 | **P0** | R13 第三轮审计 P0-E：`app.go:379-387` 把 `/debug/pprof/*` 6 端点直接挂根 engine，**无 env 判断、无鉴权中间件、无 IP 白名单、无独立端口**；注释自称 internal 但代码无任何隔离。`/debug/pprof/heap` 含 JWT/密码/DB 连接串/PII；`/profile` 可被反复调用做 DoS；`/metrics`(app.go:389) 同样无鉴权泄露经营指标。一条 `curl host/debug/pprof/heap` 即可搬走全进程内存 | **S**（1–3 人日） | Go 官方 `net/http/pprof` 生产部署惯例：独立 debug 端口 + 仅内网/IP 白名单 + 或编译期 tag 剥离；Prometheus `client_golang` 的 `/metrics` 应置于认证代理后或限制来源 | 将 pprof 路由移至**独立 debug engine**，仅监听内网/localhost 或仅当 `PPROF_ENABLED=true` 且来源 IP 在白名单时挂载；<br>`/metrics` 加鉴权中间件或来源 IP 限制，不得对公网匿名开放；<br>生产构建默认不挂载 pprof（build tag 或 env 双重闸门）；<br>补"未授权访问被拒"冒烟测试；<br>零新增依赖（既有 gin 中间件 + 标准库 `net/http`）；<br>与 SEC-1~4 同批（批次 1）；<br>**派工状态（2026-08-03 产品经理复核）**：team-lead 已直接派软件工程师高见远"不排队直接做"。PM 复核与 R14 优先级**不冲突**——本项本属批次 1 安全清障，派专人提前并行只是把已排定的安全 P0 提前启动，不改排序、不挤占其他 P0；实现仍须过 §1.5 验收闸门（契约 CI 断言生产环境无匿名可达的诊断/指标端点） |
| **UX-11** | 体验 | 满意度调研聚合端点路径修复（UX-4 整页 404） | 作为查看满意度看板的管理员，我希望满意度聚合接口能正常返回，以便 UX-4（NPS·CSI）调研结果真正可见而不是整页 404 | **P0** | R13 第三轮审计 P0-F：`frontend-mini-component/src/api/satisfaction.ts:25` 写 `api.get('/satisfaction/aggregate')` **缺 `/admin` 前缀**（baseURL `/api/v1`，后端仅注册 `/api/v1/admin/satisfaction/aggregate`）；同文件第 7 行注释写的是正确路径——代码与自身上方注释直接矛盾。router/菜单/视图/后端 handler 全就绪，整条链断在这一行。台账已标 UX-4"交付"，实为"交付但断链" | **S**（<0.5 人日，team-lead 已派工程师修） | 与 §1.4 教训一致：路由已注册 ≠ 链路通；此即"差一个前缀"的典型契约幻觉 | 修复 `satisfaction.ts:25` 路径为 `/admin/satisfaction/aggregate`（与同文件注释及后端注册一致）；<br>补"聚合接口 200 且返回结构匹配"的契约测试，纳入 §5.5 契约 CI；<br>回归校验 UX-4 满意度看板全链路可达；<br>此缺陷印证 §1.4 须补"端到端可达性"判据 |
| **CO-8** | 内容/碳 | 碳系数按路径更新端点前端接入 | 作为维护碳系数的运营，我希望能直接更新某材质系数而不必先删后增，以便系数热更新更顺手 | **P1** | R13 第三轮审计 P1-A：后端已实现 `PUT /admin/carbon-coefficients/:material`，但 `src/api/carbon.js:6` 注释列了它、文件只实现 get/post/import/export，**前端从未接入**。同源"契约幻觉"，等级低于 P0 | **S**（1–2 人日） | 复用既有 carbon API 模块与 CO-5 系数表扩展 | 在 `src/api/carbon.js` 实现 `updateCarbonCoefficient(material, payload)` 调 `PUT /admin/carbon-coefficients/:material`；<br>后台对应视图增加"按材质编辑"入口；<br>契约路径/字段与后端一致（对齐 CO-5 的 `version`/`source_url` 必填）；<br>补契约测试纳入 §5.5 CI；<br>复用既有响应信封 |
| **OP-11** | 运营/工程 | 已跟踪 .env 退出版本控制 | 作为维护者，我希望含配置的 .env 不留在 git 历史里，以便将来不会因"已补 .gitignore 但已跟踪文件不受约束"而遗留泄露隐患 | **P2** | R13 第三轮审计 P2-A：4 个 .env 已被跟踪（`frontend-mini-component/.env`、`.env.development`；`frontend-mini-program/.env.development`、`.env.production`）。高见远已补 `.gitignore` 的 `.env`，但**已跟踪文件不受 .gitignore 约束**。当前内容仅 `VITE_API_BASE_URL`、无密钥、暂不构成泄露——但属定时炸弹：现在处理是 4 条 `git rm --cached`，将来是重写历史+轮换密钥 | **S**（<0.5 人日） | `.gitignore` 已覆盖；`git rm --cached` 退出跟踪 + `.env.example` 模板 | `git rm --cached` 退出 4 个 .env 跟踪（不删本地文件）；<br>提供 `.env.example` 模板（仅占位、无真实值）；<br>在 OP-10 的 SBOM/安全清单登记"配置不入库"策略；<br>CI 增"无 .env 被跟踪"断言（与 §5.5 契约 CI 同源思路） |
| **SEC-6** | 安全/工程 | 未调用认证端点处置（删除旁路） | 作为安全负责人，我希望不存在"无人调用却敞开"的认证端点，以便攻击面不被白送、也不绕过微信登录风控 | **P1** | 后端注册 `POST /api/v1/auth/login` 与 `POST /api/v1/auth/register`，但**两端前端零调用**（C端只用微信登录、后台走 `/admin/login`）。无人调用的认证端点是纯攻击面：可绕过微信登录风控的旁路，其密码强度/速率限制是否与正式入口同级未知 | **S**（1–2 人日） | 最小攻击面原则（OWASP）：无调用方的能力默认移除；若保留须与正式入口同安全水位 | **决策（产品经理拍板）：删除**这两个未调用认证端点及其 handler——当前无任何调用方，属静默攻击面；<br>若确有近期规划用途（如未来 Web 门户账号体系），须在 R14+ 立专项并补强密码强度 + 速率限制 + 风控，且**不得静默保留**；<br>删除后契约 CI（§5.5）应断言"无路由对应零前端调用的认证端点"；<br>零新增依赖 |

**需求池小计：35 条**（FE- 7 条 / OP- 7 条 / UX- 6 条 / SP- 5 条 / CO- 4 条 / SEC- 6 条）；其中 P0 14 条、P1 14 条、P2 7 条。

---

## 五、优先级排序与实施建议

### 5.1 排序逻辑（四个权重，按序应用）

1. **信任优先（Trust-first）** —— 外部调研的最强信号是：回收类产品的死因是**信任崩塌**而非功能缺失（源 23/24/25/26）。凡是修复"用户不知道规则 / 不知道钱去哪了 / 出了事没人管"的需求，一律前置。这类需求的共同特征是**成本低、收益高、且不增加系统复杂度**（正好回应源 26 的"功能叠加陷阱"警告）。
2. **赛事得分杠杆（Competition leverage）** —— 评审规则已经公开（源 2/3/4/5），能把**既有数据资产**直接转化为评审得分的需求排在新增能力之前。塑链的问题不是数据不够，而是数据无法举证。
3. **依赖拓扑（Dependency）** —— 被多项依赖的基础设施先行：`CO-5 → {UX-8, CO-6, CO-7, SP-6}`；`OP-8 → {SP-6, CO-7}`；`OP-6 → OP-9`；`OP-5 → {FE-10, SP-6, OP-7, UX-10}`；`FE-11 → {UX-10, SP-6}`。
4. **零依赖可行性与成本** —— 同等价值下，零新增依赖、复杂度 S 的先做。

### 5.2 建议实施批次

> **批次 0（前置清障，不属于本文档需求池，但必须先做）**
>
> `docs/R13-project-audit-2026-08-03.md` 已实测出**两个已交付功能的 API 层运行期必崩**（`api.get is not a function`，影响 FE-3 消息通知中心与 FE-1 M 端核验），以及 `backend/Dockerfile` 的 `config/` 引用断裂。**在这两项修复前启动 R14 任何新需求都是在流沙上盖楼**——尤其 FE-10、FE-13 都要往通知模块上叠功能。建议与 T7（API 层 TS 化）合并处理，用类型系统一次性建立长效防线。

| 批次 | 主题 | 条目 | 为什么是这个顺序 |
|------|------|------|-----------------|
| **批次 1** | **信任地基 + 安全清障** | UX-8、FE-11、CO-5、OP-6、OP-5、SEC-1、SEC-2、SEC-3、SEC-4、SEC-5、SEC-6、UX-11、FE-15 | 前半（UX-8/FE-11/CO-5/OP-6/OP-5）低成本高信任收益且是批次 2 数据前置；后半（SEC-1~6、UX-11、FE-15）是 team-lead 实测/审计挖出的 P0 安全·正确性·连通性缺陷，与 §批次 0 的 `api.get` 崩坏、Dockerfile 断裂同属"地基缺陷"，须一并清障。SEC-5/SEC-6 为生产裸奔的 pprof/metrics 与未调用认证端点（安全）；UX-11 为 UX-4 整页 404（连通性）；FE-15 为积分流水"四层空心"接通（连通性，与 FE-11 合并交付）；SEC-1/SEC-2 的回归测试直接落入 SEC-4 的覆盖补盲。做完这一批，"数据可信""地基安全""链路连通"才同时成立 |
| **批次 2** | **赛事举证** | OP-8、SP-6、SP-8、SP-7 | 批次 1 的数据一旦可信，这一批就是**把它变现为评审得分**。OP-8 必须先于 SP-6（导出能力是硬前置）；SP-8 的"风险单占比"是 SP-6 数据包的一个字段，可并行开发但需在 SP-6 收口前合入；SP-7 最后做，因为它的指标口径要沿用 SP-6 已经定义好的聚合逻辑 |
| **批次 3** | **触达与现场健壮性** | FE-9、FE-10、FE-13、OP-9、SP-10 | 修复用户旅程上剩余的三个断点（找不到能用的点位 / 被拒了没处说 / 结果通知不到人）+ 弱网兜底 + 大屏不翻车。OP-9 必须在 OP-6 之后。SP-10 建议**卡在任何一次现场演示之前完成**，它是唯一一条"不做就可能当众出事故"的需求 |
| **批次 4** | **包容与体验** | UX-6、UX-7、UX-9、FE-12、CO-6、CO-8 | UX-6/UX-7 是既有路线图 UX-5 的兑现，本轮已把技术路径从"不可行的 overlay"纠正为"官方 ARIA + 主题变量"，可以直接开工。UX-9 的分包治理有**发版阻断风险**，若主包体积逼近 1.5MB 应立即提前到批次 2。FE-12 建议与 UX-4（NPS·CSI）联动，上线后做前后对比。CO-8 补齐碳系数按路径更新端点的前端接入（同源契约幻觉，P1） |
| **批次 5** | **治理与长尾** | OP-7、OP-10、UX-10、FE-14、SP-9、CO-7、OP-11 | 收尾项。OP-7 若确认多校区部署则应提前至批次 3 并改为直接引入 casbin。OP-10 建议**在 OP-8 引入 excelize 单一新依赖的同一个 PR 里顺手完成**，成本几乎为零。SP-9 取决于是否真走国际赛道。OP-11 退出已跟踪 .env（定时炸弹，成本极低） |

### 5.3 明确不建议做的事（负面清单）

同样重要的是**说清楚哪些方向被调研否决了**，避免后续重复讨论：

| 不做 | 理由与证据 |
|------|-----------|
| ❌ 引入任何 a11y overlay（Sienna / a11y-control / a11ize） | C 端无 `document`，一行都跑不了；且覆盖层本就不能替代结构性改造。正确路径见 UX-6 |
| ❌ 引入 DataV / DataV-React 作为运行时依赖 | 分别停更于 2024-06 与 2022-07；主要面向 Vue2；与既有 Element Plus + ECharts 栈重叠。借鉴其缩放实现即可（几十行） |
| ❌ 引入 DataEase | GPL-3.0 强传染性，与赛事知识产权合规要求（源 6）直接冲突 |
| ❌ 引入 brightway2 / openLCA 做完整 LCA | GB 级商业数据库 + 额外运行时；与"简化因子法"既定决策冲突。正确做法是**把简化说清楚**（CO-5），而不是硬上重型方案 |
| ❌ 引入 OASIS / questlog 替换自研游戏化中台 | 76★ 停更 / 0★ 无许可证；**本项目已交付的 FE-8 成熟度高于它们**，替换是倒退 |
| ❌ 本轮引入 casbin | 角色 ≤ 6、无多级继承，抽象成本 > 收益。但**保留反转条件**：多校区 domain 隔离出现时立即重估 |
| ❌ 引入 Elasticsearch 等搜索引擎（FE-14） | 数据量远未到需要倒排索引的规模；GORM `LIKE` + 索引足够 |
| ❌ 本轮上 three.js / Cesium 做 3D 数字孪生 | 重量级引入；赛事评审看的是数据真实性与社会价值（源 3/5），不是 3D 炫技。建议单独立项评估 |
| ❌ **继续增加积分、徽章、排行榜的数量** | 这是本轮最反直觉但证据最硬的结论：Deci/Koestner/Ryan (1999) d=−0.28~−0.40、Hanus & Fox (2015) 三项指标全面更低、第六周跌破基线（源 18/22）。**FE-12 是做减法和重构文案，不是加法** |

### 5.4 三条最高价值需求（如果只能做三件事）

1. **SP-6 赛事举证数据包** —— 唯一一条能把已投入的 119 个端点、55 个页面**直接换算成赛事得分**的需求。评审规则白纸黑字写着"无数据直接低分、初审淘汰 80%、社会价值要可量化"，而塑链手里正好有这些数据、却没有交付它们的能力。投入 6–8 人日，撬动的是整个项目的对外价值。
2. **UX-8 投放前规则透明与积分预估** —— 2–3 人日，消除行业头号信任杀手。三个独立信源（紫牛头条、黑猫投诉、沪尚回收报道）都指向同一件事：用户被伤害的不是"被拒绝"，而是"事前不知道会被拒绝"。这是全池投入产出比最高的一条。
3. **CO-5 碳核算方法学披露页** —— 2–3 人日，同时解决三个问题：对用户是信任、对评委是可核验、对项目自身是**反漂绿的合规底线**（明示"简化因子法、非 LCA、非可交易碳资产"）。并且它是 UX-8 / CO-6 / CO-7 / SP-6 四条需求的共同前置。

---

### 5.5 工程化：契约一致性 CI 检查（方法论固化）

**问题本质**：第三轮审计（R13-round3）暴露的缺陷——AI 识别请求体错位、满意度聚合差一个 `/admin` 前缀、积分流水四层齐备中间空心——有一个共同特征：**单元测试抓不到（各层内部自洽）、代码评审抓不到（评审只看单个 PR）、人工目测抓不到（要同时记住后端 110 条路由与前端 93 个调用端点）**。只有机械化跨层集合差能抓。

**固化方案**：将契约比对固化为 **CI 检查项**。脚本（team-lead 已写，当前 `.audit_contract.py`，将挪至正式位置）做三件事：① 解析后端所有注册路由（gin engine 路由表 / `app.go`）；② 解析两端前端所有 `api.get` / `http.get` / `request(...)` 调用点（**不能只匹配一种导入名**）；③ 对两者做集合差，输出「后端有前端无调用 / 前端调后端无路由 / 路径或格式不匹配」三类报告，任一非空则 CI 红。

**纳入范围**：SEC-5 / FE-15 / UX-11 / CO-8 等「契约幻觉」类缺陷的回归防护，均依赖此 CI；建议与 OP-10 的 SBOM 检查、OP-11 的「无 .env 被跟踪」断言同批接入流水线。

**方法论教训（必须记档，避免重蹈覆辙）**：team-lead 本轮**第一版脚本只匹配 `http.get(`，漏掉了 `api.get(`**，一度得出「后台 40 个端点全部命中」的错误零缺陷结论。而全项目**唯一一个用 `api.` 导入名的文件，恰好就是唯一一个路径写错的文件**（`satisfaction.ts`）——因为新功能由不同人在不同时间加入，绕开了既有写法，也就同时绕开了既有的一致性约束。**结论：任何「扫描得出零缺陷」的结论，必须先自证扫描器覆盖面（覆盖了几种调用写法、是否漏匹配），否则零缺陷本身不可信。** 这与 §1.4「merged ≠ connected」互为表里：不仅要证明链路通，还要证明「通」是被真实验证过的，而非被一个覆盖面不足的扫描器假阳性地判定为通。

---

## 六、待确认问题

1. **✅ 路线图台账与代码实测不符（已确认：台账过期，以代码实测为准）。** 任务书中列为"仍未做的已知项"的 **FE-4 智能派单**、**FE-6 / SP-4 开放 API 平台**、**CO-3 溯源生产者认证** 三项，经 **team-lead 双手段复核（`grep app.go` 路由装配 + `git merge-base --is-ancestor` 分支祖先验证）确认均已交付**。结论已回写 **§1.4 台账勘误**。真实未交付的历史项仅剩 **FE-7 AR 导航、UX-5 无障碍（已转为 UX-6/UX-7）、OP-4 海报真机适配**。教训「排期前必须 grep app.go 实测，勿信文档台账」已写入团队 MEMORY.md。
2. **CO-5 方法学页的开放级别？** 完全公开（无鉴权）最有利于评委独立核验与反漂绿可信度，但会暴露完整系数表。折中方案是公开方法学与系数来源、但系数数值需 API Key。倾向哪一种？
3. **SP-6 数据包的 PII 脱敏级别与对外授权？** 建议默认脱敏到"学院 + 脱敏学号"粒度。若学校或组委需要更细颗粒度，是否需要先签署数据使用协议？现有 `security_compliance.md` 是否已覆盖此场景？
4. **✅ OP-8 依赖决策（已拍板：部分采纳）。** team-lead 实测 `go list -m -versions github.com/xuri/excelize/v2` 可达 **v2.11.0**、goproxy.cn 通。**采纳 excelize**（xlsx 是 OOXML+ZIP 复合格式，手写等于重造轮子，违反「不要重复造轮子」；纯 Go 无 CGO、MIT、事实标准）。**否决 gopdf**（渲染中文须内嵌 CJK TTF，数 MB 资产 + 字体授权审查；浏览器 `@media print` 打印 PDF 保真度更优、零依赖零字体风险）。**证据包本体用标准库** `archive/zip` + `crypto/sha256` 零依赖。OP-8 最终形态：ZIP（stdlib）内含 XLSX（excelize）+ CSV（stdlib）+ 证据图 + manifest.json（含 sha256），PDF 走前端打印。详见 §四 OP-8 卡与 §三 资产清单。
5. **✅ PDF 中文字体许可证（已随 gopdf 否决而消解）。** gopdf 本轮不引入，PDF 改走前端浏览器打印，无内嵌字体资产、无字体授权风险。原待确认项关闭。
6. **FE-13 订阅消息的模板类目。** 长期订阅仅对特定类目开放（官方文档），"回收核验结果通知"能否申请到长期订阅模板需实际提交后才知道。若只能拿到一次性订阅，则每次投放都需用户点一次授权——**这会显著改变 UX-8 提交流程的交互设计**（两个弹窗叠加）。是否接受？还是先只做"核验结果"单一场景？
7. **SP-8 反作弊阈值需要与学校侧对齐吗？** 校园场景常有"班级集体投放活动"，会天然触发"同用户短时多单""同核验员集中核验"两条规则。建议增加"活动白名单时段"配置，但需要学校侧配合报备。是否可行？
8. **是否会有多校区 / 多租户部署？** 这是 OP-7 的决策分水岭：单租户 → 自研 60 行足够；多租户带 domain 隔离 → casbin 的 `RBAC with domains` 性价比反转，应直接引入。跨校联赛（SP-3）已存在，但当前是"同一实例内的组织维度"还是"独立部署"？
9. **大屏是否需要 3D / 真数字孪生视觉？** 项目名含"数字孪生"，若答辩现场对此有预期，需提前立项（three.js / Cesium 属重量级引入，不适合塞进 R14）。本轮 SP-10 只保证"现在这块屏不翻车"。
10. **FE-12 的游戏化改造是否需要 A/B 验证？** 研究证据支持"信息式文案优于评价式"，但塑链的具体用户群未必符合平均规律。若接受灰度，建议按学院分组做 4 周对照；若不接受，则直接全量并用 UX-4 的 NPS·CSI 做前后对比。倾向哪一种？

---

> **文档立场声明**：本文档全部外部结论均标注了可点击来源与访问日期；全部开源成熟度数据来自 2026-08-03 对 GitHub REST API 的实测调用，未采信搜索结果中的自述星数；全部需求均已通过"小程序无 DOM / DB 可移植 / 零新增依赖倾向 / MySQL+sqlite 双跑"四道约束闸门，未通过的方案已在第三节与 §5.3 负面清单中明确否决并说明理由。
>
> **核心判断**：塑链已经不缺功能。R14 应该做的，是让已有的 119 个端点所产生的数据**变得可信、可解释、可举证**——这既是用户信任的来源，也是赛事得分的来源，而且两者恰好是同一件事。
