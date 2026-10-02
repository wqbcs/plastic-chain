# 塑链 · 循环数字孪生系统 - 项目改进路线图 (Project Improvement Roadmap)

> **版本**: V1.0.0  
> **创建时间**: 2026-07-26  
> **负责人**: Qi (Delivery Director)  
> **核心理念**: 欲速则不达、不要重复造轮子、无限循环永无止境

---

## 📊 项目现状评估

### ✅ 已交付成果

| 阶段 | 状态 | 说明 |
|------|------|------|
| Step 1: Go后端单体服务 | ✅ Complete | 基础路由+JWT+DB连接，14+6+3文件全部完成 |
| Step 2: AI推理服务 | ✅ Complete | FastAPI+YOLOv8n训练+推理接口，9个源文件完成 |
| Step 3: 小程序设计文档 | ✅ Documented | 6份前端设计规格文档（HOME/AICapture/Mall/Trace/DesignSystem/API）|
| Step 4: Vue管理后台 | ✅ Documented | 8份前端设计规格文档（Dashboard/User/Product/Order/RecoveryPoints/Store）|
| Step 5: Docker联调 | ✅ Complete | docker-compose 8服务编排+Nginx反向代理+Prometheus监控 |
| Step 6: 测试框架 | ⚠️ Partial | Go单元测试（6文件）+ E2E测试计划待实施 |

### ⏳ 待办事项（Next Sprint）

- [ ] Go单元测试文件完整实现
- [ ] 生产环境安全加固（HTTPS/Secrets管理）
- [ ] CI/CD流水线配置（GitHub Actions）
- [ ] Mini-program C端页面实际代码实现
- [ ] Vue3管理后台实际代码实现
- [ ] 前后端联调完整打通
- [ ] E2E端到端测试执行

---

## 🔥 第一回合：立即行动项（Next 24 Hours）

### 功能增添（Feature Additions）

| # | 功能模块 | 具体描述 | 优先级 | 开源参考 |
|---|----------|---------|--------|----------|
| F1 | 用户等级体系 | 增加 Bronze/Silver/Gold/Platinum 四等级徽章系统，根据累计回收量自动升级 | P0 | 🌟 GitHub: `github.com/mikeyjay/loyalty-points-system` |
| F2 | 社交分享裂变 | 生成带二维码的个人循环足迹海报，支持分享至朋友圈/微信好友 | P1 | 🌟 npm: `react-share` / `weixin-jssdk` |
| F3 | 消息通知中心 | 推送订单核验状态更新、积分到账提醒、活动通知（WebSocket + 模板消息） | P2 | 🌟 GitHub: `golang.org/x/exp/pubsub` |
| F4 | 数据看板增强 | 新增"排行榜"页面（个人/团队碳减排排行榜）、"连续投放"激励徽章 | P1 | 🌟 ECharts Demo: `echarts.apache.org/examples` |

### 内容改进（Content Improvements）

| # | 改进点 | 当前问题 | 优化方案 |
|---|--------|---------|----------|
| C1 | 回收点详情 | 缺少地图展示 | 集成 Mapbox/Leaflet，显示附近回收点位置和路线导航 |
| C2 | 商品分类 | 仅三类细分 | 增加"Creative文创/环保袋/文具套装"等二级分类，提升浏览体验 |
| C3 | 溯源信息 | 缺失生产者认证 | 增加"企业认证标识"和"工厂参观视频链接"增强信任感 |

### 细节优化（UI/UX Optimization）

| # | 优化项 | 具体措施 |
|---|--------|---------|
| U1 | 加载状态 | 所有数据加载增加 Skeleton Loading，避免白屏 |
| U2 | 错误提示 | 统一 Error Toast 样式，增加重试按钮和网络离线提示 |
| U3 | 空状态 | 无订单/无商品时展示 Empty State 引导图和操作按钮 |
| U4 | 动画效果 | 卡片切换、图片加载加入微交互动画（Vant内置或 GSAP） |

### 用户体验改善（User Experience）

| # | 体验场景 | 改善方案 |
|---|----------|---------|
| X1 | 首次上手 | 新手引导弹窗：3步介绍AI拍照-投递-兑换流程 |
| X2 | 扫码效率 | 扫码前自动定位到最近回收点，减少步骤 |
| X3 | 积分获取逻辑 | 增加每日首次投放双倍积分奖励机制（运营策略） |
| X4 | 退出确认 | 关键操作（删除/确认）前弹出二次确认对话框 |

### 赛事贴合（Competition Alignment）— 基于真实评审规则调研（2026-08）

> 调研来源：挑战杯官方评审规则、互联网+（中国国际大学生创新大赛）评审规则、
> 红旅赛道评审要点、往届金奖复盘、大创/结题佐证材料要求。详见 `COMPETITION_RESEARCH.md`。

**核心评审维度与权重（通用口径，具体以当年章程为准）**

| 维度 | 参考权重 | 评委最看重 | 塑链现状 |
|------|---------|-----------|---------|
| 教育维度 | ~30% | 专创融合、育人成效、团队成长 | ✅ 育人覆盖面 + 成员投入证据(S6) |
| 创新维度 | 20–30% | 技术/模式独创、专利软著 | ✅ AI材质识别(YOLOv8)+链上存证+数字孪生 + 知识产权形式审查体检(S3) |
| 团队维度 | 15–20% | 多学科、分工、外部资源 | ✅ 团队结构 + 跨学科交叉度指数(S6) |
| 商业/实效维度 | 15–30% | 商业模式、经营数据、用户 | ✅ 订单/用户/积分数据可由系统导出 + 申报书数据页(S1) |
| 社会价值(红旅) | ~10% | 生态文明、民生福祉、可持续性 | ✅ 减碳量/SDG映射 + 区域覆盖矩阵(S2) |

**评委最反感（致命扣分项）**：数据造假/无佐证、商业模式空洞、技术"伪创新"、
路演照念PPT、财务与减碳数据对不上、只讲情怀不落地。

**已落地 ✅**
- `S-EXPORT`（原 SP-6，R14 收尾）：`GET /api/v1/admin/competition/evidence-package`
  一键导出 ZIP（6 表 Excel 工作簿 + 方法学说明.md + 区域覆盖说明.md + 佐证材料清单.md），
  数据直接映射上述评审维度，解决"佐证材料包"痛点。后端 `test ./...` 全绿。
- `S2`（红旅·实效性，见下方"S2 实现纪要"）：区域覆盖矩阵。
  证据包新增**第六页「六、区域覆盖与下沉实效」**，并开放独立 JSON 接口
  `GET /api/v1/admin/competition/coverage-matrix?start=&end=`。
  评审维度"社会价值(红旅)"由**需团队补充**翻转为**可导出**。
- `S1`（申报书数据页，见下方"S1 实现纪要"）：证据包新增
  **第七页「七、申报书数据页」+ 第八页「八、数据可信度体检」** 与
  `申报书数据页填写指引.md`，并开放独立 JSON 接口
  `GET /api/v1/admin/competition/application-sheet?start=&end=&contest=`。
  每个指标自带 **取数来源 / 计算口径 / 跨页对账目标**，
  申报书填数由**手抄看板**翻转为**可导出且可自证**。
- `S6`（育人成效与团队效能，见下方"S6 实现纪要"）：证据包新增
  **第九页「九、育人成效与团队效能」** 与 `育人成效与团队效能说明.md`，
  并开放独立 JSON 接口 `GET /api/v1/admin/competition/talent-report?start=&end=`。
  评审维度 **教育维度(~30%)** 与 **团队维度(15-20%)** 由**需团队补文档**
  翻转为**有平台物证**。
- `S3`（知识产权佐证台账，见下方"S3 实现纪要"）：证据包新增
  **第十页「十、知识产权佐证台账」** 与 `知识产权佐证说明.md`，
  并开放独立 JSON 接口 `GET /api/v1/admin/competition/ip-ledger`。
  把章程与遴选通知里的**资格及形式审查条款**变成 9 条阻断规则 + 6 条告警，
  创新维度的知识产权佐证由**赛前人工核对**翻转为**提交前机器体检**。
- `S4`（外部佐证真实性核对，见下方"S4 实现纪要"）：证据包新增
  **第十一页「十一、外部佐证核对」** 与 `外部佐证核对说明.md`，
  并开放独立 JSON 接口 `GET /api/v1/admin/competition/evidence-ledger`。
  不做第 N 个文档管理系统，而做**勾稽引擎**——把盖章材料上印的数字，
  按材料自己声称的时间与点位范围，用平台同一套聚合重算一遍并留快照。
  外部佐证由**"传了就算有"**翻转为**"数字对得上才算有"**。

**下一步 Backlog（赛事贴合专项）**

| # | 需求来源 | 适配方案 | 优先级 | 状态 |
|---|----------|---------|--------|------|
| S1 | 互联网+/挑战杯 申报书 | 在证据包基础上增加"申报书数据页"生成（自动填充核心指标到官方模板字段） | P1 | ✅ 已交付 |
| S2 | 红旅·实效性 | 回收点区域分布证明：导出按省/市/校聚合的覆盖矩阵，佐证"下沉社区/校园" | P1 | ✅ 已交付 |
| S3 | 创新维度·知识产权 | **知识产权佐证台账**：不做第 N 个专利管理系统，而做「参赛资格及形式审查」体检器（见下方"S3 实现纪要"） | P1（原 P2，调研后上调） | ✅ 已交付 |
| S4 | 评委·佐证真实性 | **外部佐证核对引擎**：不做文档柜（Paperless-ngx 已做透），只回答"材料上印的数字与平台同口径对不对得上"（见下方"S4 实现纪要"） | P1（原 P2，调研后上调） | ✅ 已交付 |
| S5 | 路演 PPT | **上台可辩护性闸门**：不重算任何指标（复用 S1 数据页），只回答"这个数字敢不敢上台、被追问答不答得上"（见下方"S5 实现纪要"） | P3 | ✅ 已交付 |
| S6 | 教育维度 + 团队维度 | 育人成效与团队效能数据页：把 `audit_logs` 变成"团队投入真实性"的物证 | P1（原 P2，调研后上调） | ✅ 已交付 |
| S7 | 对抗性审查（自查发现） | **跨页对账闸门**：S1~S6 各页各算各的，同一数字两条独立算路必须轧平，残差只能进具名调节项，无解释差额直接阻断（见下方"S7 实现纪要"） | **P0**（自查发现真实缺陷，阻断级） | ✅ 已交付 |
| S8 | 对抗性审查（S7 暴露后的根因） | **归属真源化**：订单归属哪个回收点由"谁核销"这个事实决定，而非客户端声称；顺带修掉未归属订单库存静默不记的运营级 bug（见下方"S8 实现纪要"） | **P0**（S7 只让缺陷可见，S8 才修） | ✅ 已交付 |
| S9 | 对抗性审查（S8 修好归属后，写入本身仍不可信） | **计数器原子化**：碳减排总量与点位库存两个"参赛头条数字"的加法从应用层读-改-写改为库内原子加；顺带删掉一份长着正确写法却没人调用的死代码（见下方"S9 实现纪要"） | **P0**（丢失更新，无报错无日志，静默少记） | ✅ 已交付 |
| S10 | 对抗性审查（S9 修好写入后，证明本身仍不可信） | **证书防篡改**：FE-5 碳减排证书的 `payload_hash` 是无密钥 sha256，被注释/文档/契约称作"防篡改"——但无密钥摘要的"任何人可复现"与"防篡改"互相否定。S10 不替换那枚摘要（保留透明性），另加一把只有服务端有的锁：`pkg/certseal`（HMAC + 链）+ `CertRecord` 链位置字段 + 诚实降级（见下方"S10 实现纪要"） | **P0**（过度承诺即虚假信任，路演会被当场拆穿） | ✅ 已交付 |
| S11-① | 对抗性审查（S10 修好碳证后，组织认证还是原样） | **组织认证接入同一把锁**：生产者证书（`subject_type=PRODUCER` 的 `CertRecord`）原本仍是老式的无密钥 sha256「防篡改」注释，S11-① 复用 `pkg/certseal` 给生产者证书加独立哈希链 + 带密钥印章（独立 `producer_chain_seq` 列，不污染碳链）；`VerifyOrgCert` 改为 `verified=content_match&&seal_valid`，并新增全链核验 `/org-cert/chain/verify` 与链头检查点 `/org-cert/chain/checkpoint`（见下方"S11-① 实现纪要"） | **P0**（与 S10 同一类过度承诺，只是换了个表） | ✅ 已交付 |

#### S2 实现纪要（区域覆盖矩阵 · 红旅实效性）

**1. 开源调研（不重复造轮子）**

| 项目 | 许可 | 借鉴点 | 不直接引入的原因 |
|------|------|--------|-----------------|
| `shibing624/addressparser` | Apache-2.0 | 全文最大匹配思路、省市区级联表结构 | Python 实现；README 自述两个未修复缺陷（见下） |
| `cpca`（Chinese Province City Area） | MIT | 别名表（"浙江"↔"浙江省"）、直辖市特判 | Python；依赖 pandas，Go 侧无对等物 |
| `jince-boy/address-parse` | MIT | **以 GB/T 2260 行政区划码为稳定主键**（本项目直接采用） | PHP 实现，逻辑需重写 |

**2. 刻意规避的两个已知缺陷**（addressparser 作者 Todo 中明确承认、至今未修）
- **街道名被误判为省份**：如「环河北路」→ 河北省。
  本项目对策：简称匹配加位置约束（`aliasMaxRuneOffset=2`）+ `hasStreetSuffix`
  否决（简称后紧跟 路/街/道/号/巷 一律不认省），并对同一位置取**更长的匹配面**。
- **缺少级联校验（同名省市）**：如「吉林省/吉林市」互相串味。
  本项目对策：`matchProvince` 额外返回命中的原文面（surface），
  由 `citySuffixPrefix` 判定「简称 + 市」→ 判为地级市而非省，市级匹配只在省之后的区间内扫描。

**3. 数据来源优先级（真实性优先，绝不猜）**
1. `RecoveryPoint` 新增 5 个结构化字段（`province_code/province/city/scene_type/urban_rural`，
   全部可空 + 建索引，向后兼容）为**唯一真源**；
2. 仅当结构化字段为空时，才用 `pkg/region` 解析历史自由文本地址（标记来源＝地址解析）；
3. 解析不出来的**如实计为「未识别」**，并把**识别率**一并写进报表——
   宁可暴露 80% 识别率，也不编造 100%。

**4. 交叉勾稽（防"数据对不上"致命扣分）**
- 覆盖矩阵与订单页同源同窗口，且 `LEFT JOIN` 订单表——**零订单回收点照样计入覆盖广度**
  （覆盖 ≠ 成交，混为一谈就是造假）；
- 仅统计 `VERIFIED` 订单进重量/碳减排，与第二、三页口径一致；
- 单测 `TestCoverageTotalsAreConserved` 逐项验证省维度、场景维度、城乡维度三张子表
  加总必须等于明细总和，任一页对不上即测试失败。

**5. 交付面**
- `backend/pkg/region/`：零依赖行政区划解析器（34 个省级单位表 + 场景/城乡判定），
  单测 8 组 40+ 子用例，含 addressparser 缺陷回归用例；
- `backend/internal/service/coverage_service.go`：`BuildMatrix(start,end)` 聚合；
- 证据包第六页 + `区域覆盖说明.md`（**如实披露局限性**：口语化高校简称如"浙大"不识别、
  贡献人次为按点去重后求和而非全平台去重）；
- 管理端接口 `GET /admin/competition/coverage-matrix`。

#### S1 实现纪要（申报书数据页 · 商业/实效维度）

**1. 真正要解决的痛点（不是"再导一张表"）**

翻遍互联网+/挑战杯的评审吐槽与备赛复盘，申报书数据环节被扣分集中在三件事上，
且都不是"没有数据"，而是"数据讲不清"：

| 痛点 | 现场表现 | 后果 |
|------|---------|------|
| **口径漂移** | 申报书写 30 吨，PPT 写 32 吨，答辩又说"大概 30 多吨" | 评委直接按**数据造假**处理，一票致命 |
| **无法回溯** | 评委问"这个减碳量怎么算的"，队员答"系统导出的" | 判定为**不掌握自己项目** |
| **人造痕迹** | 数字凑整（10000/50000）、月度呈等差或等比 | 官方文件明写"财务数据不要凑整数、不要等差等比" |

因此 S1 的目标不是"填数"，而是**每个数字都能当场自证**。

**2. 开源调研（不重复造轮子）**

| 项目 | 许可 | 借鉴点 | 不直接引入的原因 |
|------|------|--------|-----------------|
| `milcent/benford_py` | MIT | Benford MAD 阈值分级（源自 Nigrini《Benford's Law》2012 第 7 章）、首位数字提取的规范化写法 | Python 实现；Go 生态无对等物 |
| 审计学"数字频率检验" | 公开方法 | 凑整偏好用二项分布正态近似做 z 检验 | 属方法而非代码，直接实现 |
| GORM 多方言实践 | — | `DATE_FORMAT`(MySQL) 与 `strftime`(SQLite) 不兼容 | **改为 Go 侧分桶**，见下 |

Go 侧确实没有同时覆盖「凑整/等差/等比/Benford + 样本量守卫」的现成库，
故在 `pkg/dataintegrity` 零依赖实现，但**阈值与判据全部沿用 Nigrini 的既有标准**，
不自创玄学分数。

**3. 三道防线**

- **跨页对账（双路计算）**：月度明细表逐月重新加总，与第一页所用的 SQL 聚合逐项比对，
  差异超过 0.01 即在报表里写 `WARN` 并列出对不上的项。
  两条计算路径互为对照——**任何一条被改坏，测试当场红**
  （`TestApplicationCrossFootDetectsDrift` 表驱动覆盖各类漂移与浮点噪声）。
- **可回溯**：每个指标是 `MetricItem{取数来源, 计算口径, 跨页对账位置}`，
  第七页直接把这三列印在数字旁边——评委问什么，指着看就行。
- **可信度体检（第八页）**：凑整偏好 z 检验 / 等差 CV / 等比 CV / Benford MAD，
  **样本不足就如实返回 `INCONCLUSIVE`，绝不硬给结论**
  （Benford n<300、凑整 n<50、序列 n<4）。

**4. 刻意做的三个"反直觉"决定**

- **Benford 永不升级为 `WARN`**：业务数据有量纲上下界（单笔回收量集中在几公斤），
  本就不满足 Benford 的前提，偏离≠造假。误报一次会让团队去"修数据"，那才是灾难。
- **体检页照样打包进 ZIP，不隐藏**：自查报告被评委翻到不可怕，
  藏起来后被现场问穿才致命。
- **项目简介只出客观数据、明确标注"草稿"**：主观陈述留给团队自己写，
  系统不替人吹牛。

**5. 可移植性与隐私**

- 月度分桶在 Go 侧完成（SQL 只取 `created_at` 列），
  规避 SQLite/MySQL 日期函数不兼容，且**不把用户 PII 拖进导出链路**；
- 月份推进按"月初 + 1 月"迭代，规避 31 日跨月的经典陷阱
  （`TestMonthKeysTerminatesOnMonthEndDates` 专门守这条）；
- **无业务月份保留为 0 行**，不做静默跳过——断档本身就是要如实呈现的信息。

**6. 交付面**
- `backend/pkg/dataintegrity/`：零依赖数据可信度检查（4 类检查 + 样本量守卫），
  单测约 30 组，含 NaN/Inf/1e±300 退化输入不 panic 的鲁棒性用例；
- `backend/internal/service/application_service.go`：`BuildSheet(start,end,contest)`；
- `backend/internal/repository/user_repository.go`：新增 `RegistrationTimestamps`（只取时间列）；
- 证据包**第七页「七、申报书数据页」+ 第八页「八、数据可信度体检」**
  + `申报书数据页填写指引.md`（6 节，含可原样附进申报书的口径声明）；
- 管理端接口 `GET /admin/competition/application-sheet?start=&end=&contest=`；
- 装配级回归：`TestApplicationSheetAgreesWithOverviewSheet` 逐项断言
  **第七页填报值 == 第一页核心指标**，跨页漂移由机器守着而不是靠人肉 review。

#### S3 实现纪要（知识产权佐证台账 · 创新维度）

**1. 开源调研结论：这个轮子不用造，但缺的那半个必须造**

| 项目 | 许可 | 栈 | 它解决的问题 | 塑链是否需要重做 |
|------|------|----|--------------|------------------|
| [phpIP](https://github.com/jjdejong/phpip) | GPL-3.0 | Laravel | 律所级案卷管理：案件树、任务/期限引擎、年费续展提醒 | ❌ 不重做 |
| thinkphp_fastadmin_ipr | AGPL | ThinkPHP | 企业商标/专利/著作权台账、证书附件、到期提醒 | ❌ 不重做 |

两者把**存储、生命周期、缴费期限**做得比我们能做的好得多。
但它们都回答不了参赛团队真正要问的那句话：

> 「这一条**能不能写进申报书**？写上去会不会在形式审查被刷、在答辩被问倒？」

所以 S3 **不是第 N 个专利管理系统，而是一个「参赛资格及形式审查」体检器（linter）**，
只复用它们的阶段术语（drafting / filed / accepted / granted / rejected / withdrawn），
不复制它们的功能面。

**2. 规则来源（不是拍脑袋定的）**

- 《"挑战杯"全国大学生课外学术科技作品竞赛章程》第十八条；
- 广东省第十七届"挑战杯"遴选通知 · 资格及形式审查要求。

抽出四条硬约束：
**① 已授权须提供正式证书；② 已受理未授权须提供受理通知书 + 校内审查材料
（科研管理部门证明）或代理机构证明；③ 已转让的专利作品不得参赛；
④ 专利/论文署名第一作者须为学生（指导教师可列第二作者或通讯作者）。**

违反 ①③④ 是形式审查直接刷掉的硬伤，而这四条**没有任何开源工具在校验**。

**3. 三条不可越过的红线（每条都有测试守着）**

- **绝不输出「知识产权合计 N 项」。** 把已授权与已受理合并成一个大数字，是创新维度
  最常见的注水手法；数字一旦出现在导出物里，就会被贴进 PPT，然后在
  "这 N 项里几项拿到证书？"这句追问下当场崩掉。
  `IPTally` 结构体里**根本没有** `Total`/`Sum` 字段，
  `TestIPTallyHasNoMergedTotalField` 用反射守着这个**结构性**决定；
  导出侧另有 `TestEvidencePackageIPSheetNeverPrintsAMergedTotal` 用正则守着
  「合并口径 + 数字」的组合。
  *（这条测试第一次跑就抓到了自己的假阳性——文档里"为什么**不给**知识产权合计 N 项"
  这句解释含被禁子串。正确修法不是删断言，而是把断言收紧成"合并标签后面不许跟数字"，
  并反向要求这句解释必须存在。）*
- **第一作者是不是学生，以花名册为准，不认自填。** `buildSignatories` 优先用
  `project_members` 的事实覆盖记录里自报的 `IsStudent`，
  `TestIPRosterOverridesDeclaredStudentFlag` 专门模拟"把指导教师标成学生"的洗白操作
  并要求其失败；花名册外的署名人一律标 `DECLARED`（自填），不冒充已核验。
- **材料不齐 ≠ 不能计入。** 一条真实、合规、只是扫描件还没上传的成果，
  仍然计入 `Citable`，只是 `DocsComplete=false` 且结论写成
  "口径可计入，但材料不齐，提交前须补件"。
  只有**虚假或自相矛盾**的记录才阻断。把补件问题和造假问题混为一谈，
  会逼团队为了让台账变绿而删掉真实成果——那才是真正的损失。

**4. 规则清单（9 阻断 / 6 告警 / 2 提示）**

| 码 | 级别 | 命中条件 |
|----|------|---------|
| IP-B01 | 阻断 | 已转让（章程明令不得参赛） |
| IP-B02 | 阻断 | 声称已授权但无证书号 |
| IP-B03 | 阻断 | 声称已授权但无授权日 |
| IP-B04 | 阻断 | 已受理但无申请号/受理号 |
| IP-B05 | 阻断 | 无任何署名人 |
| IP-B06 | 阻断 | 指导教师列第一作者 |
| IP-B07 | 阻断 | 授权日早于申请日 |
| IP-B08 | 阻断 | 申请日在未来 |
| IP-B09 | 阻断 | 署名序号重复（第一作者不可判定） |
| IP-W01…W06 | 告警 | 缺受理通知书扫描件 / 缺校内审查或代理机构证明 / 权利人非高校 / 有证书号但阶段非已授权 / 未关联系统模块 / 撰写中成果被当作佐证引用 |
| IP-I01 / IP-I02 | 提示 | 已驳回或撤回（保留在台账但不计数）/ 官方核验渠道已给出 |

**5. 诚实性设计**

- **驳回/撤回的记录不删**，留在台账里但不进 `Citable`/`ByKind`——
  删掉失败申请是最容易被"你们之前不是有 X 吗"问穿的操作；
- **逐条给出官方自查渠道**（软著→中国版权保护中心，专利→国家知识产权局）
  与核验用编号，评委可以自己去查，这比任何自证都有力；
- **能力边界明写**：本页无法验证证书真伪，只校验材料自洽性与参赛资格口径。

**6. 交付面**
- `backend/internal/model/intellectual_property.go`：`IntellectualProperty`
  + `IPInventor`（`Ordinal` 字段存在的唯一理由就是让"第一作者"可被机器检查）；
- `backend/internal/repository/intellectual_property_repository.go`：
  `ListAll`（含驳回/撤回，保持可审计）、`InventorsByIPIDs`（空集合不扇出全表）、
  `ReplaceInventors`（**整表事务替换**——署名顺序是一个逻辑值，部分更新会让
  第一作者校验失去意义）；
- `ProjectMemberRepository.ListByIDs`（含 INACTIVE：离队成员当初确实签了字）；
- `backend/internal/service/ip_service.go`：`BuildLedger()`
  → 逐条结论 / 分阶段计数 / 申报书可直接引用表述 / 提交前待办 / 口径 / 边界；
- 证据包**第十页「十、知识产权佐证台账」** + `知识产权佐证说明.md`
  （结论列刻意排在第 2 列，紧跟成果名称，避免被横向滚动跳过）；
- 管理端接口 `GET /admin/competition/ip-ledger`（**不接受时间窗**——
  成果的参赛资格与统计周期无关，开放窗口参数只会诱导人把窗口调窄到
  让碍事的记录消失）；
- **30 组测试全绿**：26 组服务层规则用例 + 4 组走真实导出路径的端到端断言
  （第十页内容、合并总数正则守卫、nil 协作者时干净省略、空台账仍出页并显式写 0）。

#### S4 实现纪要（外部佐证核对 · 评委维度）

**1. 开源调研结论：文档柜这个轮子已经被造透了**

| 项目 | 许可 | 栈 | 它解决的问题 | 塑链是否需要重做 |
|------|------|----|--------------|------------------|
| [Paperless-ngx](https://github.com/paperless-ngx/paperless-ngx) | GPL-3.0 | Django | 扫描件 OCR、全文检索、标签/通信方、自动归档 | ❌ 不重做 |
| [Papra](https://github.com/papra-hq/papra) | AGPL-3.0 | TS | 轻量文档归档、组织多租户、保留策略 | ❌ 不重做 |
| [Warracker](https://github.com/sassanix/Warracker) | AGPL-3.0 | Flask | 凭证台账 + 到期提醒 + 附件 | ❌ 不重做 |

这三个把**上传、OCR、检索、留存**做到了我们不可能超过的程度。
但它们全都止步于同一个位置：**它们只关心文件在不在，不关心文件上印的数字对不对。**

而评委在意的恰恰是后者：

> 「你这份盖章证明写的 3 吨，和你系统里导出来的 30 公斤，差了一百倍，哪个是真的？」

所以 S4 **不是第 N 个文档管理系统，而是一台勾稽引擎**：
对每一份外部材料，只回答一句话——**"材料上印的数字，与平台同口径重算出来的数字，对不对得上"**。
文件存储、OCR、检索一概不做。

**2. 规则来源（不是拍脑袋定的）**

- 《"挑战杯"全国大学生课外学术科技作品竞赛章程》**第二十五条**：伪造证明材料属于取消资格情形——
  一份盖了章但数字与平台自身口径矛盾的材料，正是这条最典型的形态；
- 同章程**第二十六条**：终审决赛后设 **30 天异议期**——
  异议发生时平台的实时数字**早已不是**当初核对时的数字。
  因此每条记录都落 `PlatformValue + Formula + CrossRef + ComputedAt` **四元快照**，
  留痕的是"当时按什么口径算出什么值"，而不是一个会漂移的实时查询。

**3. 勾稽基线复用导出页，不另起炉灶**

- **点位级**声称 → 走 `CoverageService.BuildMatrix`（证据包第六页）；
- **全平台**声称 → 走 `RecyclingOrderRepository` 聚合（证据包第一页）。

刻意**不写第三套私有算法**：三个页面共用同一个真源，
所以第一页、第六页、第十一页在任何情况下都不可能自相矛盾。
如果它们打架，那是真源错了，不是三份实现不一致——后者才是评审现场最难解释的事故。

**4. 六条不可越过的红线（每条都有测试守着）**

- **绝不输出「偏差合计 N 处」。** 把高报和低报加在一起是最有害的一种"汇总"：
  高报是**取消资格风险**（第二十五条），低报只是**口径保守**，
  两者的处置方式完全相反，合并成一个数字等于把风险信号稀释掉。
  `ReconTally` 结构体里**根本没有** `Total`/`Sum`/`Deviation` 字段，
  `TestReconTallyExposesNoMergedDeviationField` 用反射守着这个**结构性**决定；
  导出侧另有 `TestReconSheetNeverPrintsAMergedDeviationCount` 用正则守着
  「合并标签 + 数字」的组合，并**反向要求**"为什么高报和低报要分开数"这段解释必须存在。
- **高报阻断，低报告警。** `EV-B01` 是 BLOCKER，`EV-W02` 是 WARN，
  且低报的结论文案明写「可提交」——口径保守不该逼团队去改材料迎合系统。
- **「无法核对」不等于「通过」，也不等于「定性佐证」。**
  三者是三个独立计数桶：`Unverifiable` 是平台算不了，`Qualitative` 是材料本来就没声称数字（**这不是缺陷**），
  把前者混进后者就等于把"我算不出来"包装成"这条没问题"。
- **未知单位不臆测。** `normalizeUnit` 遇到"车"这类无法换算的单位直接返回 false，
  不按 ×1 兜底——按默认单位猜会**造出一个假的一致结论**，比不核对更危险。
- **点位级的"参与人数"不可加总，"点位数"是循环自证。**
  各点位人数在点内已去重，跨点相加会把同一个人算两次，得出一个**比真值还大**的数字；
  而用被点位口径限定的材料去证明点位数量，是拿结论当前提。两者一律 `Unverifiable`。
- **涉密材料留条目、去路径。** 行仍然出现在第十一页，只把附件路径换成"另行提供"。
  整行删掉等于让审计看不见**最可能被质疑**的那份材料。

**5. 规则清单（6 阻断 / 7 告警 / 2 提示）**

| 码 | 级别 | 命中条件 |
|----|------|---------|
| EV-B01 | 阻断 | 高报：材料数字显著大于平台同口径值（容差 2%） |
| EV-B02 | 阻断 | 倒签：出具日期早于所声称统计区间末端 |
| EV-B03 | 阻断 | 声称了数字却无任何口径范围（时间/点位/说明全空） |
| EV-B04 | 阻断 | 媒体报道既无可访问链接也无版面扫描件 |
| EV-B05 | 阻断 | 统计区间不合法（末端早于起点） |
| EV-B06 | 阻断 | 出具日期在未来，或声称区间延伸到未来 |
| EV-W01…W07 | 告警 | 未上传扫描件 / 低报 / 单位无法识别 / 未记录出具方 / 涉密不随包分发 / **未记录出具日期** / 平台无法核算该口径 |
| EV-I01 / EV-I02 | 提示 | 定性佐证无数字可核对（非缺陷）/ 与平台同口径一致 |

**6. EV-W06 是补洞补出来的，不是设计出来的**

写纪要时清点规则码，发现 W 序列在 **W06 处缺号**。追下去发现那不是笔误，是一个真实的洗白通道：

`resolveScopeWindow` 在 `ScopeEnd`、`IssuedAt` 皆空时把区间末端**顺延到今天**，
同时 EV-B02（倒签）与 EV-B06（未来日期）两条规则都因 `IssuedAt == nil` **被整段跳过**。
而平台累计值**只增不减**——一份 3 月开具的虚高证明，只要**不填日期**，
就会被拿去和平台 8 月的累计值比较，**高报当场变成一致**。
即：**"删掉出具日期"是把高报洗白成绿行的最廉价手段**，而 S4 的全部存在意义就是堵这种事。

修法沿用 `EV-W03`（未知单位）已经确立的先例——**Warn + 无法核对**，分两种后果：

- **既无出具日期、又无区间末端** → 区间末端只能靠猜，且每一种猜法都**系统性偏向声称方**，
  故直接 `Unverifiable`，不下一致/不一致结论；
- **无出具日期但已声称区间末端** → 数字仍可比对，但必须留下 `EV-W06` 告警，
  并在文案里**明写「EV-B02 在本条上失效」**。
  一条**能被清空某个字段而静默关掉**的规则不算规则；丢掉这个校验无法避免，
  **静默地丢掉**则完全可以避免。

对抗夹具同步补了两份材料：一份**数字恰好正确**的无日期证明
（`TestUndatedOpenEndedClaimIsNotReconciledAgainstAGuessedWindow` —— 数字对得上也照样拒绝，
因为一致是巧合而非勾稽），一份是**倒签证明抹掉日期后的孪生体**
（`TestDeletingTheIssueDateDoesNotBuySilence` —— 并对照断言带日期的原件仍然触发 B02，
否则这条测试会在什么都不保护的情况下长期绿着）。

*（值得记下的是：原 14 份夹具材料**全部都填了出具日期**——
所以这个洞既没被规则覆盖，也没被测试覆盖。夹具的"齐整"本身就是一种盲区。）*

**7. 诚实性设计**

- **不声称能验公章真伪**：本页只做数字勾稽与材料自洽性检查，能力边界写在页脚"本页不能证明什么"；
- **快照留痕对抗异议期**：`ComputedAt` + `Formula` + `CrossRef` 三者同时导出，
  异议期内可复现"当时算的是什么"，而不是被迫用一个已经变化的实时值去解释历史结论；
- **低报不催改**：结论明写"口径保守可提交"，只要求能解释差异来源。

**8. 交付面**
- `backend/internal/model/external_evidence.go`：`ExternalEvidence`
  （`ScopeStart/ScopeEnd/ScopePointIDs/ScopeNote` 四个口径字段存在的唯一理由，
  就是让"这个数字说的是哪段时间、哪些点位"可被机器判定）；
- `backend/internal/repository/external_evidence_repository.go`：
  `ListAll`（`issued_at ASC, id ASC` **确定序**——导出物的行序必须可复现，
  否则两次导出 diff 全是噪声）+ CRUD；
- `backend/internal/service/external_evidence_service.go`：`BuildLedger()`
  → 逐条结论 / 分结论计数 / 申报书可直接引用表述 / 提交前待办 / 口径 / 边界；
- 证据包**第十一页「十一、外部佐证核对」** + `外部佐证核对说明.md`
  （偏差列仅在 一致/高报/低报 三种结论下打印数字，定性与无法核对一律"—"，
  避免一个 0% 被误读成"核对通过"）；
- 管理端接口 `GET /admin/competition/evidence-ledger`（**不接受时间窗**——
  每份材料自带口径，开放窗口参数只会诱导人把窗口调到让碍事的材料消失）；
- **33 组测试全绿**：30 组服务层规则用例（含 5 组走真实导出路径的端到端断言）
  + 3 组仓储层用例（确定序、无日期记录不丢、CRUD）。

#### S5 实现纪要（路演数据页 · 上台可辩护性闸门）

**1. 开源调研结论：现成工具的方向是反的**

| 项目 | 许可 | 栈 | 它解决的问题 | 塑链是否需要重做 |
|------|------|----|--------------|------------------|
| [PitchPal](https://github.com/Mattyhull76/PitchPal) | 开源 | Next.js + GPT-4 | 一句话创意 → 10 页 deck + 执行摘要 | ❌ 方向不适用 |
| [pitch-deck-generator](https://github.com/moefc32/pitch-deck-generator) | MIT | SvelteKit + Gemini | 引导式问答 → PPTX/Word/PDF | ❌ 方向不适用 |
| `draft-pitch` skill | — | Prompt + Python | 一页稿/执行摘要/幻灯文案 | ❌ 方向不适用 |

这三个都是 **LLM 文案生成器**：输入是一段无从核实的自述，输出是更好听的话。
最能说明问题的是 `draft-pitch`——它必须额外挂 `check-grounding.py` 与
`check-overpromise.py` 两个脚本来**管住自己不吹牛**。

塑链的处境正相反：**数字是真的**，风险不在"编不出好话"，而在
**把一个真实但站不住的数字投到屏幕上**。

所以 S5 不生成文案，只做一件事——对每个指标回答：

> 「这个数字**敢不敢**上台？评委追问一句，我答得上来吗？」

**2. 第一条设计约束：它是视图，不是第二套计算**

`PitchService` **不持有任何 repository**，只持有 `ApplicationService`，
所有数字经 `BuildSheet` 原样取自 S1 申报书数据页。

理由很直接：**路演页与申报材料对不上，是这个功能唯一不可接受的失败模式**，
而杜绝它最可靠的办法不是加校验，是**根本不存在第二个实现可供对不上**。
`TestPitchFiguresAreLiftedVerbatimFromTheApplicationSheet` 逐卡比对
`Headline == MetricItem.Display`，守住这条。

**3. 三道闸门（都带可执行的下一步，不只是拒绝）**

| 闸门 | 阈值 | 依据 |
|------|------|------|
| 样本过薄 | 已核证订单 < **30** | n≈30 时单条异常记录对聚合的影响约 3%；再低，一行坏数据就能肉眼可见地推动标题数字，而"这个数字有多少单支撑"是必问项 |
| 小分母占比 | 点位数 < **10** | 分母不足 10 时每个单位价值 ≥10 个百分点，"下沉占比 50%" 可能是"两个点里有一个"。不是算错，是**读起来像粉饰** |
| 零值 | `value == 0` | 0 不是成绩。把"0 条"做成标题卡，等于把全场注意力引到最不利的一格 |

被扣下的指标**不是坏数据**，它们仍完整保留在申报书数据页；
扣下的只是"把它放大投到屏幕上"这个动作——`Withheld` 逐条给出
**实际数值 + 触发原因（含真实计数）+ 改用什么表述**，
因为"样本不足"如果不带数字，是一句无法执行的建议。

**4. 一页就是一页，但裁剪必须显式**

`maxCards = 6`（五米外九十秒能读完的实际上限）。
超出的卡片进 `Omitted` 并注明「一页最多 6 张，本条排序第 N 位，未进入版面」，
与因质量被拒的 `Withheld` **分开两个列表**——
静默截断会让团队在台上才发现自己排练过的那个数字不在片子里。
`TestPageCapIsEnforcedAndEveryDropIsReported` 另外断言
**任何指标不得同时出现在两个列表**，也不得凭空消失。

**5. 每张卡都带「被追问时怎么答」**

这是这一页真正稀缺的东西，也是开源工具全都没有的。
每个 rebuttal 都指向**可核对的位置**（举证数据包第几页、《方法学说明.md》），
而不是一句安抚。`TestGatesOpenOnceTheSampleIsRealAndCardsCarryTheirRebuttal`
要求 rebuttal 必须含"举证数据包"字样——**指得出处，才叫回答**。
另有 caveat 明写「rebuttal 是给讲述人看的，不要投到屏幕上」。

**6. 禁最高级：借 draft-pitch 的思路，但断言要禁语义不是禁字符串**

页面刻意不生成"领先/首个/最大/唯一/第一/颠覆/革命性/填补空白"——
**无同业基准支撑的最高级说法在答辩现场是负资产**。

`TestPageNeverManufacturesSuperlatives` 第一版用 `strings.Contains` 黑名单，
**一跑就抓到自己的假阳性**：「明细见举证数据包**第一页**」里的"第一"是页码引用。

三个选项里只有一个是对的：删断言等于放弃保护；改文案去迎合断言等于
**让测试把产品改差**；正确做法是把断言收紧到它本来就该表达的语义——
`findSuperlative` 为每个禁词维护"中性续接词"豁免表
（`第一` + 页/章/条/作者…、`唯一` + 真源/标识…、`最大` + 值/长度/并发…），
命中禁词后检查后续字符，是计数就放行，是自述才判定。
并且**给这个检测器本身写了测试**（`TestSuperlativeDetectorSeparatesBoastsFromReferences`，
6 条自吹必须抓到 / 5 条引用必须放行），否则将来豁免表写错一个字，
这道守卫就会永久变成空转。

*（这正是 S3 已经记录过的同一条教训在 S5 的复现：**禁词类断言要禁语义，不要禁字符串**。）*

**7. 交付面**
- `backend/internal/service/pitch_service.go`：`PitchService`（**零 repository 依赖**）
  → `PitchCard`（标题/口径限定/追问应答/来源/排序）、`WithheldCard`（值+原因+建议）、
  `PitchSheet`（卡片 / 扣下 / 超版面 / 口径声明 / 能力边界）；
- 每张卡强制携带 `Qualifier` 标明**累计口径 vs 周期口径**——
  两者在 48pt 字号下长得一模一样，混淆是路演数字与材料脱钩最常见的原因
  （`TestEveryCardDeclaresWhetherItIsCumulativeOrWindowed` 守着）；
- 管理端接口 `GET /admin/competition/pitch-sheet?start=&end=&contest=`；
- **15 组测试全绿**：试点期夹具（3 单 / 2 点位，三道闸门全触发）与
  规模期夹具（40 单 / 12 点位，闸门放行）**两套并行**——
  只测其中一套等于只验证了半个功能。

#### S6 实现纪要（育人成效与团队效能 · 教育维度 + 团队维度）

**1. 为什么把它从 P2 提到 P1**

联网复核 2025/2026 评审口径后发现原先的优先级判断是错的：
「个人成长/教育维度」约 **30 分**，比商业维度还高；「团队协作」**15–25 分**。
两者相加接近总分一半，而系统侧此前**零支撑**——只能靠 PPT 自说自话。
继续加商业维度的收益已经递减，这里才是缺口。

**2. 真正能被系统回答的那道题**

团队维度里有一条 PPT 天然答不好、系统却能答的：

> 「团队与项目关系的**真实性、紧密性**；团队成员对项目的**各项投入情况**」

这是造假重灾区——成员名单常常是凑的，答辩官一句"这位同学具体做了什么"就露馅。
而平台自 R14 起在 `audit_logs` 里逐条记录了每一次管理端操作
（actor + action + 时间 + TraceID），**这批数据一直躺着没被用过**，
它恰好是"真实投入"最硬的物证。S6 就是把它变成可交付的证据表。

**3. 三条不可越过的红线（每条都有测试守着）**

- **无平台记录 ≠ 没投入。** 做线下调研、社区宣讲、答辩准备的成员在 `audit_logs`
  里是零。系统如实写「无平台操作记录 — 不代表未参与」，并原样带出团队声明的线下投入。
  `TestTalentSilentMembersAreNeverCalledUncommitted` 会扫描全部证据文案，
  命中任何裸露的指控性措辞（未投入/无贡献/不活跃…）即失败。
  *（这条测试第一次跑就抓到了自己的假阳性——「不代表未参与」含子串「未参与」，
  于是改成先剥离被认可的否定句再扫描。测试在做实事。）*
- **不排名、不打分。** 一旦排名，团队会为名次去刷操作，数据立刻失真。
  花名册严格保持仓储顺序，`TestTalentRosterIsNotRanked` 守着。
  Excel 里也刻意**不放数值型贡献列**——谁打开都会点降序排序，
  那一刻诚实的证据表就变成了没人同意公开的排行榜。
- **未登记的学科不参与多样性计算。** 把「未登记」当成一个学科类别，
  会让资料填一半的队伍看起来"跨学科程度很高"——这是最隐蔽的一种造假，
  由诚实的疏漏产生，创造它的人自己都看不见。正确做法是缩小分母 + 显式披露排除人数。

**4. 开源调研与方法选型（不重复造轮子）**

- **多样性指数**用 Gini–Simpson **无偏（有限总体）估计**
  `D = 1 − Σnᵢ(nᵢ−1)/[N(N−1)]`，出处 Simpson E.H. (1949) *Measurement of
  Diversity*, Nature 163:688。生态学/社会学通用，`scikit-bio`、`vegan`(R)、
  `pandas` 生态里都是这个式子。
  **为什么不用教科书版 `1−Σpᵢ²`**：N=5 时插入式估计量向下偏得很明显，
  而 5–15 人花名册正是本报告的工作区间；超几何形式是标准修正。
- **N<2 守卫**：分母 `N(N−1)=0`，指数数学上无定义 → 返回 `INCONCLUSIVE` 与
  哨兵值 `-1`，**绝不伪造 0**（与 S1 的 `dataintegrity` 样本量守卫同一套哲学）。
- **建模决策**：参赛核心团队 ≠ R11 的 C 端游戏化 `Team`（后者是班级/宿舍排行榜，
  几百人）。混用会导出"你们团队 300 人?"这种一眼假的数字，故另建
  `project_members` 表。

**5. 性能与隐私**

- `audit_logs.actor_id` **补了索引**（此前无索引，按成员聚合会全表扫）；
- 两个新仓储方法都**只 SELECT 三个标量列**：`AuditLog.Before/After` 是存完整
  请求/响应快照的 TEXT 大字段，拖进导出链路既炸内存又会把 payload 泄进交给评委的文档；
- **空 ID 集合返回空结果而非全表**——花名册为空时静默扇出到整张表，
  既是性能陷阱也是隐私泄漏；
- 活跃天数分桶在 Go 侧按 UTC+8 完成，规避 `DATE()`/`strftime()`/`DATE_FORMAT()`
  在 SQLite(测试) 与 MySQL(生产) 间的不兼容。

**6. 交付面**
- `backend/internal/model/project_member.go` + 仓储（`ListActive` 稳定排序，
  指导教师置后，导出物在多轮申报间可 diff）；
- `backend/internal/service/talent_service.go`：`BuildReport(start,end)`
  → 成员投入画像 / 团队结构 / 跨学科指数 / 育人覆盖面 / 口径声明 + **能力边界声明**；
- 仓储新增 `AuditLogRepository.ActivityByActors`、
  `RecyclingOrderRepository.ActivityByUsers`；
- 证据包**第九页「九、育人成效与团队效能」** + `育人成效与团队效能说明.md`；
- 管理端接口 `GET /admin/competition/talent-report?start=&end=`；
- **24 组单测全绿**，含活跃天数"并集非求和"、闭区间跨度、窗口双端过滤、
  非花名册 actor 不泄漏、多样性指数 `[0,1]` 属性检查、空白字符归一化、
  空花名册不 panic、以及两组走真实导出路径的端到端断言
  （sheet 九内容 + nil 协作者时干净省略而非空表）。

#### S7 实现纪要（跨页对账闸门 · 对抗性自查发现的真实缺陷）

**1) 这一项不是规划出来的，是审出来的**

S1~S6 交付后，按对抗性审查的路子问了一句：*"S4 的全部价值建立在『平台数字是唯一
真源』上——那平台自己两页对得上吗？"* 顺着查下去，发现一个**真缺陷**，而且是默认
路径而非边缘情况：

- `RecyclingOrder.RecoveryPointID` 是 `uint64 NOT NULL`，但**没有外键约束**；
- `RecyclingService` 下单时（`recycling_service.go:169-172`）**不校验点位存在性**，
  客户端传任意整数都落库；`RecyclingOrderCreateRequest.RecoveryPointID` 也没有
  `binding:"required"`——**用户不开定位直接投放时该字段保持 Go 零值 0**，这是
  正常业务路径；
- `RecoveryPointRepository.CoverageStats` 从 `recovery_points` 出发 **LEFT JOIN**
  订单，于是 `recovery_point_id = 0` 或悬空的订单**整条从覆盖矩阵消失**；
- 而 `VerifiedWeightCarbonByDateRange`（S1 数据页）**不看点位，全量计入**。

结论：**同一批订单，在申报书数据页里算数，在覆盖矩阵里不存在**。两页差额没有
任何地方披露。评委只要把两页各省重量加起来跟数据页对一下，就能问穿。

最讽刺的是 `recovery_point_repository.go:142-145` 的注释亲口写着"跨页数字不一致
正是评委认定数据造假的地方"——作者用 LEFT JOIN 堵住了**点位数**那一侧（零单点位
不消失），却漏了**反方向**。**护栏只装了一边，比不装更危险，因为它让人以为装了。**

**2) 开源调研（先找轮子）**

| 参考 | 迁移到本项目的点 |
|---|---|
| Google `professional-services-data-validator`（DVT） | `--grouped-columns` + `--sum` 正是"分组聚合 vs 独立总计"；关键是 **`--threshold` 默认 0.0**——容差默认为零，要放宽必须显式声明 |
| datapanda 对账方法论 | "管道跑绿了也可能悄悄丢两行……**小而合理的错误活得最久，因为它们看起来没坏**"；技术阶梯：行数 → 控制总额 → 列聚合 → 逐键比对，且"**逐键比对才给你修复清单**" |
| `erp-reconciliation-pipeline` | 四态分类 MATCHED / MISSING / **ORPHAN** / AMOUNT_DISCREPANCY + 输出**调节表**（reconciliation statement）而非布尔值 |
| 会计学 cross-footing / tie-out | **分项之和必须等于独立算出的总额；差额只能计入具名调节项，绝不允许无解释轧差（plug）——plug 本身就是造假信号** |

**3) 设计红线**

- **两条算路必须独立**：左侧走 `CoverageService.BuildMatrix`（经回收点分组），
  右侧直查订单表。若图省事让两侧复用同一条聚合，两边永远相等，闸门退化成
  自我恭维——这条写进了 `app.go` 的装配注释，防止后人"优化"掉；
- **残差只能具名**：无归属订单被单列为具名调节项（`UnattributedBucket`），
  "调节后相符"与"相符"是**两个不同结论**，答辩说法完全不同；
- **无法归因即阻断**：解释不掉的差额出 `TieBroken`，不给"接近"这种中间态；
- **容差按项数线性给**：`slackFor(n) = n*0.005`，因为每项只取整一次、最坏各贡献
  半分钱。**写死 0.01 是错的**——调节项一多，那个常数就悄悄变成藏东西的地方；
  整数指标（订单数、点位数）**零容差**；
- **修复清单要能执行**：输出无归属订单的具体单号（上限 200，命中上限由
  `RepairListMore` 如实标记，**静默截断会让人以为问题只有这么多**）；
- **不出综合评分 / 总体误差率**（延续 S4/S5 红线）：把量纲不同的几项误差揉成
  一个百分比，唯一用途就是让难看的那项被平均掉。

**4) 顺带补上的控制总额**

覆盖矩阵此前**连合计行都没有**，谁想交叉核对都得自己逐行加——而逐行加的是**已经
取整过**的数，误差随行数线性累积。本轮给 `CoverageSummary` 补了控制总额字段，
省级聚合维持"先求和后取整"（避免取整误差进位放大）。

**5) 交付面**

- `backend/internal/service/reconciliation_service.go`：`BuildStatement(start,end)`
  → 9 组 tie-out + 具名调节项 + findings + 修复清单 + 闸门结论；
- 仓储新增无归属订单探测（区分 `RecoveryPointID = 0` 与悬空 ID 两种成因，
  因为**修复动作不一样**：前者补定位，后者查点位为何消失）；
- `CoverageService` 补控制总额；
- 管理端接口 `GET /admin/competition/reconciliation?start=&end=`；
- **21 组单测全绿**，第一条测试就是让那个真实的洞现形（干净数据必轧平 /
  注入无归属订单后必须被抓且必须具名 / 零值与悬空两种成因分别可辨 /
  取整容差不吸收业务差异 / 整数指标零容差 / 修复清单截断如实标记 /
  对账器本身不得产出合成总分）。

**6) 教训复现：对标识符做子串扫描在结构上就是错的（同一个坑第三次）**

"不得产出合成总分"的断言第一版用 `strings.Contains` 扫字段名黑名单，被
`GeneratedAt` 撞上——**Gene`rate`dAt** 里含 `rate`。回顾：S3 是禁词误伤正常词，
S5 是"举证包**第一页**"误伤"第一"，这次是驼峰内部误伤。三次同源。

修法不是扩黑名单，而是**按语义**：把驼峰拆成词，整词比对，并为检测器本身补一条
测试。**护栏本身也需要被测试，否则将来一个豁免表笔误就能把它悄悄废掉。**

**7) 另一处自查：同形字（homoglyph）**

写测试时随手用了 `tо` 做变量名，事后扫了一遍 Unicode——**35 处西里尔小写 о
(U+043E)**。Go 照编不误（合法标识符），人眼 review 几乎不可能发现。这正是同形字
攻击的原理。已全量替换为 ASCII。**建议后续在 CI 里加一条非 ASCII 标识符扫描。**

#### S8 实现纪要（归属真源化 · S7 暴露缺陷后的根因）

**1) S7 只让缺陷可见，S8 才把它修掉**

S7 的对账闸门上线后，沉淀下来的具名调节项暴露出一个**结构性事实**：有一部分订单
的 `recovery_point_id` 是 0 或悬空（指向不存在的点）。S7 把它们摆在台面上，但没治本。
深挖下去，根因有两个，且后者更严重：

- **(a) 下单侧不校验点位存在性**（S7 已点名）：`RecoveryPointID` 无外键约束，客户端
  传什么整数都落库。这等于向"区域覆盖矩阵"这个参赛佐证材料**敞开了往任意省份注入
  覆盖率**的入口——任何调用方都能把订单挂到他从没去过的点位上。
- **(b) 归属以"声称"为准，而非以"事实"为准**：`VerifyOrder` 把库存加在
  `order.RecoveryPointID` 上，而那个值只是用户下单时自己填的。更糟的是——**未归属
  订单（`RecoveryPointID=0`）会静默导致 `AdjustStockKg(0)` 失败、调用方只打日志、
  库存不加**。少记的不是报表数字：派单按 `CurrentStockKg + weight > CapacityPerDayKg`
  筛容量，库存少记会让点位显得更空 → 派单持续往这儿送 → 现场爆仓。这是运营级 bug。

**2) 开源调研（不重复造轮子）**

| 参考 | 借鉴点 | 不直接引入的原因 |
|------|--------|----------------|
| **Event Sourcing 的 `Actor` 模型**（Martin Fowler, 以及 Axon / EventStore 实践） | "谁做的"是事件不可分割的一等字段；状态永远从事件重放，而事件必须带 actor | 全量事件溯源对当前 GORM 单表模型是过度设计，但 *actor 优先于声明值* 这一条直接定义了 S8 的契约 |
| **数据血缘 / Data Lineage**（OpenLineage、DataHub 的 `LineageEvent`） | 每个字段都要记录"它是怎么来的"——derived / declared / system | 不引入整套血缘平台，但 `point_attribution` 这一列就是给归属字段打的"来源标签" |
| **GORM `RowsAffected` 静默失败模式**（社区 issue 高频） | `if err != nil` 误判成功；`RowsAffected==0` 时其实没改任何行 | 本项目 `AdjustStockKg` 走 `FindByID` 报错即返，调用方只日志——S8 用"归属与状态同次写入 + 未归属就**大声记日志**"替代 |
| **审计学"职责分离 / segregation of duties"** | 操作的发起方与见证方不能是同一人，否则记录不可信 | 核销人（M 端点位管理员）正是"平台亲眼见到的见证方"，其身份天然盖过客户端声称 |

**3) 设计红线（对抗性审查得来）**

- **事实优先于声称**：核销人是 M 端点位管理员，扫码即物理签收——这是平台亲眼见到的
  事实；`order.RecoveryPointID` 在此之前只是声称。事实优先于声称。
- **`VERIFIER` 覆盖 `DECLARED`，而非拼接**：当 `ListByManagerUserID(verifierID)`
  返回**恰好一个点**时，以该点为准（即使用户声称去了别的点）；返回 0 个或 >1 个时
  **拒绝猜测**，沿用订单已有归属（已有归属在下单时已通过存在性校验，可信）。
- **歧义是客观状态，不能用排序消掉**：`manager_user_id` 无唯一索引，一人可管多点。
  仓储原 `FindByManagerUserID().First()` 会静默返回 ID 最小的那个——对 M 端首页只是
  "随便挑一个"，对归属却是**编造**（订单被记到平台从未观察到的位置）。所以 S8 新增
  `ListByManagerUserID`（返回**全部**、不 `.First()`）+ `ExistsByID`（absence 是一个
  答案而非错误）。
- **归属与"已核销"同生共死**：`recovery_point_id` + `point_attribution` 与 `VERIFIED`
  翻转写进**同一次** `UpdateStatus`，杜绝"已核销但没归属"的中间态。
- **存在性校验选硬拒绝，不静默降级**：客户端引用不存在的点位 = 400 类错误；改成 0 会把
  客户端 bug 和"真没选点位"混成一态，谁都查不出来。校验通过 `ErrRecoveryPointNotFound`
  拒绝，**原子不落库**。

**4) 交付面**

- `pkg/errcode`：`ErrRecoveryPointNotFound`（硬拒绝，不静默降级）；
- `model`：`RecyclingOrder.PointAttribution`（`varchar(16)`，可空，向后兼容）+ 三常量
  `VERIFIER / DISPATCH / DECLARED`（显式字符串，直接出现在佐证包里）；
- `repository`：`ExistsByID`、`ListByManagerUserID`（返回全部）、`AdjustStockKg` 的
  nil-repo 调用路径补 `recoveryRepo != nil` 守卫（**修掉一个真实 nil-panic**：仓库未接线
  时 `r.db` 解引用直接 500）；
- `service.recyclingService`：`SubmitOrder` 存在性校验 + `AttributionDeclared`；
  `VerifyOrder` 调 `resolveAttribution` 并把归属与状态同次写入；新增 `resolveAttribution`；
- **13 个对抗性单测全绿**（`recycling_attribution_test.go`），攻击目标故意设成
  "声称点位 ≠ 核销点位"、"一人多点"、"仓储未接线"、"悬空引用"，且**做了两轮变异测试
  证明测试在行为退化时真的会红**（mutant-1：退回 pre-S8 行为 → 3 测试红；mutant-2：
  `len==1`→`len>=1` 静默取第一个 → `TestRefusesToGuess` 精确红并打出 "fabrication" 诊断）；
- **同形字扫描器落地为真实脚本** `scripts/check_homoglyphs.py`（S7 建议的 CI 项）：手写
  状态机区分代码区/注释/字符串，注释与中文字面量零误报；关键加固——**扫到 0 个文件时
  报失败（exit 2）**，避免"路径写错导致空转却绿"；已对真实仓库全量验证（194 Go 文件
  干净）。

**5) 一句话总结**

S8 把"一笔订单属于哪个点"这个**佐证真实性的地基**，从"用户自己说"改成了"平台亲眼见"。
这不是加功能，是把一个会污染参赛材料的入口焊死。

---

#### S9 实现纪要（计数器原子化 · 丢失更新）

**1) 顺着 S8 往下挖一层：归属对了，写入本身仍然不可信**

S8 解决了"这笔订单算在哪个点头上"。但归属正确 ≠ 数字正确。`VerifyOrder`
（`recycling_service.go:363-485`）核销一笔订单要连着写三处派生账：积分、点位库存、
碳减排账户。审计这三处的实现，其中两处是同一个错误：

```go
// 旧 CreditReduction / 旧 AdjustStockKg 的共同形状
acct, _ := 读出当前值        // ① 读
newVal := acct.Total + kg   // ② 在 Go 内存里加
db.Update("total", newVal)  // ③ 写回一个绝对值
```

两笔核销同时进来，各自在 ① 读到同一个旧值，③ 后写的那笔把先写的**整个覆盖掉**。
这就是教科书里的 lost update。它最恶劣的地方不是错，而是**错得毫无声响**：
没有 error、没有日志、没有告警，只有一个悄悄变小的数字。

两个受害者恰好是本项目最要命的两个数：

- **碳减排总量** —— 路演台上的头条数字。少记多少，没有任何人能事后知道。
- **点位库存** —— 派单按 `CurrentStockKg + weight > CapacityPerDayKg` 判容量
  （`dispatch_service.go`）。库存少记会让点位**看起来更空**，于是系统继续往这里派单，
  直到现场真的堆不下。一个纯软件的竞态，最后砸在物理世界里。

**2) 审计中发现的最讽刺的一件事**

`recycling_repository.go:132` 躺着一个 `IncrementStockKg`，写法**完全正确**——
用的就是 `gorm.Expr("current_stock_kg + ?")` 库内原子加。但它**零调用方**，
是死代码；而接线在 `VerifyOrder` 上的，是那个有竞态的 `AdjustStockKg`。

所以 S9 的主体工作不是"写出正确实现"，而是**把正确的那份接上，把错的那份删掉**。
这条经验值得单列：审计时不能只看"有没有正确实现"，要看**接线的是哪一份**。
（顺带，那个死方法还是层次违规——订单仓储去写点位表——删得不亏。）

**3) 开源调研（不重复造轮子）**

| 参考 | 借鉴点 | 结论 |
|------|--------|------|
| **GORM 官方 `gorm.Expr` 原子更新**（GitHub issue + 文档 Update 章节） | `UpdateColumn("n", gorm.Expr("n + ?", d))` 把加法下推成一条 DB 执行的 UPDATE，天然原子 | **直接采用**，这就是标准答案 |
| CSDN《并发下的丢失更新》（临床试验入组计数场景） | 描述的失败与本项目一模一样：两个读者都看到 99，都写 100，实际入组了 101 | 佐证这不是理论风险，是常见生产事故 |
| GORM `clause.OnConflict{DoNothing}` 社区实践 | 并发首次插入撞唯一索引时，让输家的 INSERT 变成 no-op，而不是报错 | **采用**（见下方红线三） |
| 悲观锁 `SELECT ... FOR UPDATE` | 也能修，但要开事务、持锁、承担死锁风险 | **不采用**：单字段加法用原子表达式即可，奥卡姆剃刀 |

**4) 设计红线（对抗性审查得来）**

- **加法必须发生在数据库里，不能发生在 Go 里**。这是本轮唯一的核心判断，其余都是它的推论。
- **绝不为此把 `VerifyOrder` 包进一个大事务**。核销代表**物理签收已经发生**；
  若因积分写失败而回滚 VERIFIED，等于否认一件真实发生的事。正确模型是：
  物理事实先落地且不可回滚，其上的派生账各自做到原子。S9 修的是最底层那一格。
- **钳制必须跟着加法一起进 SQL**。旧注释担心 `GREATEST` 不跨库——顾虑对，结论错：
  `CASE WHEN current_stock_kg + ? < 0 THEN 0 ELSE current_stock_kg + ? END` 是标准 SQL，
  MySQL 与纯 Go SQLite 都吃。若只把加法原子化、把钳制留在 Go，等于换了个错法。
- **`RowsAffected == 0` 必须补回 `ErrNotFound` 契约**。旧实现经 `FindByID` 在点位不存在时
  报错；裸 UPDATE 打在已删除的行上会**影响 0 行并报告成功**。不补这一句，删掉一个点位后
  所有入库都会"成功"——正是 `MEMORY.md` 记过的 GORM 静默失败陷阱。
- **拆出 `ensureAccount` 会开一个新竞态，必须同时堵上**。`user_id` 带 `uniqueIndex`
  （`models.go:58`），两笔首次入账同时到达会撞重复键。用 `OnConflict{DoNothing}`
  让输家静默退让，随后照样能找到赢家建好的那一行。

**5) 交付面**

- `carbon_repository.go`：新增 `ensureAccount`（OnConflict DoNothing）；`CreditReduction`
  改为 `gorm.Expr("total_carbon_reduction_kg + ?")`；
- `recovery_point_repository.go`：`AdjustStockKg` 改为 CASE-WHEN 原子加 + `RowsAffected` 契约；
- `recycling_repository.go`：删除死方法 `IncrementStockKg`，留注释指明
  `RecoveryPointRepository.AdjustStockKg` 为库存写入**单一真源**；
- **8 个并发单测全绿**（`atomic_counter_test.go`）：300 并发各加 1kg 必须**精确**等于 300、
  首次入账建号、并发首次入账只留一行、混合正负增量净额、钳零、"钳零不是地板"
  （防止把钳制写成任何负数都归零）、点位不存在返回 `ErrNotFound`；
- **变异测试证明测试不是假绿**：把 `AdjustStockKg` 退回读-改-写（mutant-1），
  `SurvivesConcurrentAdjustments` 期望 300 实得 **27**、`MixedDeltasNetOut` 期望 700 实得 525，
  而钳制与契约类测试仍绿——正是期望的鉴别力；
- S8 留下的 `scripts/check_homoglyphs.py` 本轮**复用为常规闸门**：repository 包 39 个 Go 文件干净。

**6) 一句话总结**

S8 保证了数字记在正确的账上，S9 保证了这笔加法**一分不少地记进去**。
两轮加起来，"碳减排总量"这个路演头条数字才第一次经得起追问。

---

#### S10 实现纪要（证书防篡改 · 过度承诺即虚假信任）

**1) 顺着 S9 往下挖一层：数字记进去了，凭证本身仍不可信**

S9 把"碳减排总量"这个数修到了一分不少。但这个数最终要落到一张**证书**上——
`CertRecord`（FE-5 碳减排证书）带着一个 `payload_hash` 字段，注释、接口文档、契约测试
都管它叫"防篡改"。问题就在这里：

```go
// 旧实现：无密钥 sha256(规范化 JSON)
record.PayloadHash = sha256Hex(canonicalJSON(cert))
// 注释写着 "tamper-evident payload hash"
```

`payload_hash` 是**无密钥**摘要。任何人——包括拿到数据库写权限的攻击者——都能在改完
`carbon_kg` 之后**就地重算**这枚哈希。所谓"防篡改"对内能验算、对外能伪造，两个性质
恰好互斥。这枚摘要实际只做到了**透明性**（publicly recomputable），却被包装成了
**防篡改**（tamper-evident）。路演现场评委只要让第三方重算一次，整个"防伪"叙事当场坍塌。

**2) 审计中发现的最讽刺的一件事**

代码里"防篡改"这个词出现了不止一次，且都挂在同一枚无密钥摘要上。最危险的不在某一行，
而在**措辞本身制造了虚假信任**：开发者和评审都会默认"有 hash = 改不了"。S10 的
第一性原理判断是——

> 老实现把"任何人都能验算"讲成了"防篡改"。这两件事互相否定。
> 真要防篡改，钥匙不能和大家共享。

所以 S10 **不替换那枚摘要**（透明性本来就有价值，能抓传输/格式错误），而是**另加一把
只有服务端有的锁**：有密钥 HMAC。三道控制互补，但单独哪一道都不充分：

| 控制 | 有无密钥 | 谁能否定 | 防什么 | 防不了什么 |
|---|---|---|---|---|
| `payload_hash` | 无 | 所有人 | 格式/传输错 | 蓄意篡改（攻击者也能重算） |
| `integrity_seal` | 有（服务端） | 只有服务端 | 改内容 | 改字段却不动哈希（seal 盖在哈希上，不盖在原始字段上） |
| `prev_seal` 哈希链 | 无 | 所有人 | 删/插/重排 | 持密钥者重建整条链 |

**3) 开源调研（不重复造轮子，借设计不借代码）**

| 参考 | 借鉴点 | 结论 |
|------|--------|------|
| **AWS QLDB `GetDigest`**（RFC 草案 + 官方文档） | 把"链头"锚定到**平台控制之外**的地方（截图/公开帖），锚点价值不在哪条链，而在它不被本方掌控 | **采用其心智模型**：S10 的 `Checkpoint` 暴露链头，供评审方外部锚定 |
| **Git 自身的 hash chain**（Linus Torvalds, 人人都熟） | 每个对象指向前驱，改历史要重算整条链 | 直接启发 `prev_seal` 字段设计 |
| `golang.org/x/mod/sumdb/tlog`（RFC6962 Merkle） | 包含性/一致性证明是工业级标准 | **不引入**：当前证书百级，全量哈希链已够；到万级再演进为 Merkle + 包含性证明，而不是把校验偷偷改成抽样 |
| `sealchain`（AGPL-3.0 商用地雷）/ `janos/hashchain`（BSD 但**无密钥**，正是本项目要填的坑） | 二者都自己管存储（JSONL/文件/tile） | **都不引入**：会与 GORM 双写冲突；HMAC+链用 stdlib `crypto/hmac` 三行搞定 |

**4) 设计红线（对抗性审查得来，含一处被旧测试当场抓住的盲点）**

- **`verified` 必须同时要求"内容匹配 AND 印章有效"**，不能只验印章。初版写成
  `verified = sealValid`——一个**沿用了多年的对抗性测试**（`TestOpenVerifyCertTamperedCarbonKg`）
  只篡改 `carbon_kg` 而不动 `payload_hash`，于是旧印章仍验过、`verified` 误判 true、篡改**漏检**。
  改成 `verified = contentMatchesHash(r) && sealValid` 才堵上。**教训：老测试比新代码更懂坑。**
- **诚实降级**：未配置 `CERT_SEAL_KEY` 时 `Verify(in, "")` **绝不能返回 true**（那等于谎报"一切完好"）。
  `seals_valid` 与 `seals_checked` 必须是两个独立字段——没查 ≠ 查过且通过。
- **`*uint64` 而非 `uint64` 表示 `chain_seq`**：若用 `0` 表示"不在链上"，唯一索引会在
  **第二条存量记录**处直接拒绝（MySQL/SQLite 唯一索引允许多个 NULL，NULL 即"不在链上"）。
  类型选对了，问题不用解决，它不存在。
- **乐观并发追加**：唯一索引 `chain_seq` 天然串行化两笔并发签发——都读到同一链头 → 都算 seq=N+1
  → 输家 INSERT 失败 → 重试读到新链头。与 S9 同一类竞态，同一套 `OnConflict`/重试解法。
- **fail-closed 配置**：`CERT_SEAL_KEY` 生产必填 / ≥32 字节 / 不得复用 `JWT_SECRET`，三条
  任一不满足启动即报错退出，绝不带着"假防伪"上线。

**5) 交付面**

- `pkg/certseal`：HMAC-SHA256 + 8 字节大端长度前缀分帧（杜绝边界碰撞）+ `hmac.Equal`
  常数时间比较（防时序侧信道）；`AlgoNone` 显式区分"未封印"与"封印过"；
- 模型 `CertRecord` +4 字段：`chain_seq *uint64`（唯一索引）/ `prev_seal` / `integrity_seal` / `seal_algo`
  （`seal_algo` 按行持久化，支撑未来 key-id 轮换）；
- 仓储 `cert_record_repository.go`：`ChainTip` / `ListChain`（**刻意不分页**）/ `CountSealed` /
  `CountUnsealed` / `IsDuplicateChainSeq`；
- 服务 `cert_service.go`：`createSealed`（乐观并发追加）/ `VerifyCert` 重写 /
  `VerifyChain`（遍历校验 seq 连续 + prev_seal 勾连 + 内容匹配 + 印章有效）/
  `Checkpoint`（暴露链头）；
- 端点 `open_handler.go`：`GET /open/cert/chain/verify`、`GET /open/cert/chain/checkpoint`
  （`APIKeyAuth` + 限流）；
- 配置 `config.go`：`CERT_SEAL_KEY` 三条 fail-closed 校验；`docker-compose.yml` 用
  `${CERT_SEAL_KEY:?...}` 强制注入；`.env.example` 写明生成命令与轮换警告；
- **40 个新测试**（certseal 12 + service 16 + handler 7 + config 5）全绿；**2 组变异测试**
  证明关键路径承重（`chainAppendRetries` 5→1 → 并发连续性测试 3/3 红；唯一索引→普通索引
  → 并发签发出现两个 seq=1）；
- **措辞纠正**：org-cert handler 与 CO-3 契约测试两处把"可复现摘要"讲成"防篡改"的过度承诺，
  已改标为"透明性"（不改断言，只改标签——那枚摘要本就不该被叫防篡改）。

**6) 一句话总结**

S9 让数字一分不少地记进去，S10 让记进去的数字**拿得出一张改不了、且敢让第三方验算的凭证**。
透明性靠无密钥摘要，防伪靠只有服务端有的锁——两件事分开讲，才都站得住。

#### S12 实现纪要（核销效果账本 + updateUserStats 原子化）

**1) 问题：VerifyOrder 派生写 fire-and-forget + updateUserStats 丢失更新**

S9 消灭了碳账户和库存的读-改-写丢失更新，但 VerifyOrder 的三处派生写（AddEarn/AdjustStockKg/CreditReduction）仍是 log+continue 模式——瞬时失败即永久静默丢失。更糟的是，`updateUserStats` 在 SubmitOrder 时调用，用读-改-写更新 `total_recycled_kg`，这正是 S9 已消灭的同款 lost update，且污染驱动徽章等级的 `carbon_accounts.total_recycled_kg`。

**2) 修复：B1 + B2 联动**

- **B1 (P0-B)**: 新增 `verify_effects` 表 + `VerifyEffectRepository`，在每处派生写前后记录 effect 状态（PENDING/SUCCESS/FAILED），支持未来 replay 修复；幂等保证：同一 (order_id, effect_type) 的 SUCCESS 不会被覆盖。
- **B2**: `updateUserStats` 改用 `gorm.Expr("total_recycled_kg + ?", weightKg)` 原子累加，消除读-改-写；函数返回 error 不再吞错。

**3) 开源参考**

- **Outbox pattern**（Martin Fowler）：事件出队表，本方案更轻量——effect 表记录派生写结果，不引入消息队列。
- **补偿事务**（SAGA）：本方案选择「记录失败+人工replay」而非自动重试，符合奥卡姆剃刀——当前规模无需引入 SAGA 复杂度。

**4) 交付面**

- 新增 `model/verify_effect.go` + `repository/verify_effect_repository.go`
- `service/recycling_service.go`：新增字段、修改接口签名、更新 VerifyOrder/updateUserStats
- `app/app.go` + `cmd/server/main.go`：装配迁移
- 测试：`recycling_verify_effects_test.go`（4 测试），全绿

**5) 验证门禁**

`go build ./...` ✅ `go vet ./...` ✅ `go test ./...` ✅ (16 packages, all green) `check_homoglyphs.py` ✅

---

#### S13 实现纪要（B4 用户累计重量口径对齐）

**问题**：`updateUserStats` 在 `SubmitOrder` 时调用，但碳账在 `VerifyOrder` 才入账，导致用户累计重量口径与碳账不一致（已提交未核销的订单重量会先算进 `total_recycled_kg`）。

**修复**：将 `updateUserStats` 调用从 `SubmitOrder` 移到 `VerifyOrder`，与碳账同步计入。

**交付面**：
- `backend/internal/service/recycling_service.go`：移动 `updateUserStats` 调用位置
- 测试：全部 16 包通过，无需新增测试（S12 已覆盖原子累加逻辑）

**验证门禁**：build ✅ vet ✅ test ✅ homoglyph ✅

---

**S11 遗留（已登记）**：① org-cert 接入同一套印章；② `seal_algo` 带 key id（如
`HMAC-SHA256-CHAIN-V1/k2`）支持轮换而不使历史印章失效；`ListChain` 到万级演进为
RFC6962 Merkle + 包含性证明。

#### S11-① 实现纪要（组织认证接入同一把锁 · 与 S10 同类的过度承诺）

**1) S10 修好的"过度承诺"，在组织认证这边一字未动**

S10 把碳证书的「无密钥 sha256 = 防篡改」改成了真承诺（`pkg/certseal`：HMAC + 哈希链）。
但组织认证（生产者证书）仍躺在老实现上：`OrgCertOpenHandler.Verify` 返回的 `payload_hash`
被注释成「防篡改 payload hash」，而 `pkg/certseal` 的印章逻辑只接在碳证书上——生产者证书
签发时 `chain_seq / prev_seal / integrity_seal / seal_algo` 全留空。同一套「谁都能重算」的逻辑，
换张表还是会被改写成「改完数据顺手重算摘要」的攻击者绕过。

**2) 开源调研（≥3 参考，借设计不借代码）**

- **W3C Verifiable Credentials**：三步 `canonicalize → hash → proof`，proof 必须**绑定 issuer 密钥**。
  本方案 `integrity_seal`（HMAC，密钥 = `CERT_SEAL_KEY`）即「平台即 issuer」的简化版，威胁模型一致。
- **OpenBadges (IMS Global)**：证明挂在「谁能验证」上，而非「数据本身」上——可取。
- **Certificate Transparency (RFC 6962)**：哈希链 + 公开日志，S10 已用其思想，不接其日志。
- 结论：直接复用 S10 建的 `pkg/certseal`，**不引入新依赖**。

**3) 关键决策：生产者链必须独立，不能并入碳链**

三个硬约束决定了不能让生产者记录加入 S10 的碳链：
- `ChainTip/ListChain/CountSealed` 只按 `chain_seq IS NOT NULL` 全局过滤，唯一索引只锁 `chain_seq` 单列 → 生产者 `seq=1` 会与碳 `seq=1` 撞索引；
- `contentMatchesHash` 用碳证书 canonical，而生产者摘要来自**另一套** `computeProducerCertPayloadHash`（基于 `Organization` 字段）→ 混用全失配；
- 生产者凭证**可变**（每组织一条、原地重认证），碳链要求邻位 `prev_seal` 不可变咬合 → 套进去会逼出「重认证顶掉下游」的怪象。

**故**：仅新增一列 `ProducerChainSeq *uint64`（自带唯一索引 `uk_producer_chain_seq`），复用已有
`prev_seal / integrity_seal / seal_algo`。不把 Org 字段冗余落 `CertRecord`（避免双写漂移），核验时
**实时从 `Organization` 复算**摘要与记录 `PayloadHash` 比对。生产者的「链」只保证序号连续 + 每条带密钥印章，
**不**强制邻位 `prev_seal` 咬合——凭证可变使然，是有意设计，非偷懒。

**4) 实现要点（与 S10 对齐，生产者链独立且凭证可变）**

- `sealProducerRecord(isNew)`：`isNew=true` 从 `ProducerChainTip` 取 `seq=tip+1 / prev_seal=tip印章`；
  `isNew=false`（原地重认证）保留既有 `seq/prev_seal`，只重算本行印章，绝不动下游咬合。
- 并发：`ProducerChainSeq` 唯一索引让抢输者重试（同 S9/S10 乐观并发类）。
- 诚实降级：sealer 未配置 → `ProducerChainSeq=nil`、`SealAlgo=NONE`，核验如实上报 `seals_checked=false / verified=false`。
- 端点对称：`/org-cert/chain/verify`（全链核验）+ `/org-cert/chain/checkpoint`（链头），与 `/cert/chain/*` 成对，同受 APIKeyAuth + 限流。

**5) 变异测试抓住的同一盲区（S10 教训复现）**

- `TestOpenOrgVerifyCatchesUntamperedHashFieldTamper`：只改组织 `cert_type`、不动 `CertRecord.PayloadHash`
  → `content_match=false`、`seal_valid=true`、`verified=false`。这是 `/org-cert/:org_id` 端点
  `verified=content_match&&seal_valid` 这一行的变异锚点。
- 亲手变异：该行改成 `verified = sealValid`（去 contentMatch）→ 测试**变红**；`VerifyOrgChain` 的
  `verified = contentsMatch && sealsValid && seqContiguous` 同样被 `TestOpenOrgChainVerifyCatchesUntamperedHashFieldTamper`
  抓到。两处盲点都不是假绿。

**6) 交付面**

- 模型：`CertRecord.ProducerChainSeq`（+ 唯一索引）。
- 仓储：`ProducerChainTip / ProducerListChain / ProducerCountSealed / ProducerCountUnsealed`（按 `subject_type=PRODUCER` 过滤，碳链零影响）。
- 服务：`OrganizationCertService` 新增 `VerifyOrgChain / ProducerCheckpoint`；`UpdateCert` 与 `VerifyOrgCert` 走印章，`Verified = contentMatch && sealValid`。
- 端点：`/org-cert/chain/verify`、`/org-cert/chain/checkpoint`、`/org-cert/:org_id` 现返回 `seal_algo / sealed / content_match / seal_valid / verified`。
- 测试：service 层 10 个对抗性测试 + handler 层 8 个 HTTP 契约测试（含 2 处变异锚点）。
- 全门禁：gofmt / build / vet / `go test ./...`（18 包全绿）。

**7) 一句话**

> 同一把锁，第二张凭证。组织认证的「可复现」还在，但「防篡改」现在由只有平台有的密钥背书，
> 而不是一句谁都能验算的摘要自己保证自己。

---

## 📝 开源调研与组件复用清单

### 🔍 调研平台

| 平台类型 | 目标网址 | 关注重点 |
|----------|----------|---------|
| GitHub | `github.com/search?q=plastic+recycling` | 同类回收系统架构、前端UI模式 |
| NPM | `npmjs.com/search?q=vant-plugin` | Vue组件库扩展、封装好的业务组件 |
| Gitee | `gitee.com/search?keywords=碳账户` | 国内同类项目中文文档和社区 |
| 技术博客 | `juejin.cn/post/715xxxx` | 实际踩坑经验、性能优化方案 |
| 知乎专栏 | `zhihu.com/topic/196xxx` | 碳足迹计算算法讨论 |

### 🛠 推荐复用组件列表

| 模块 | 推荐组件库/框架 | 理由 | Star数/备注 |
|------|----------------|------|-----------|
| 地图定位 | `@vue-bumper/carousel` + `leaflet` | 轻量、支持自定义Marker | 🌟 GitHub 8k+ |
| 日历选择器 | `van-calendar` (Vant自带) | 成熟、主题一致 | ✅ 直接用 |
| 表单验证 | `vegas-form` | 表格驱动验证，符合SOP | 🌟 npm 10k+ |
| 图表可视化 | `ECharts` + `echarts-for-vue` | 专业度高，社区活跃 | 🌟 Apache项目 |
| 海报生成 | `html2canvas` + `canvg` | 网页转图片，可嵌入Canvas渲染 | 🌟 GitHub 30k+ |
| JWT刷新策略 | `axios-refresh-interceptor` | 集中管理Token刷新逻辑 | 🌟 npm 500k+ |
| 暗色模式 | `darkmode-switcher` | 支持CSS变量切换 | ✅ 轻量易集成 |
| 本地存储 | `idb-keyval` | IndexedDB封装，容量更大 | 🌟 npm 200k+ |

> 💡 **原则**：每个功能模块在实现前必须在上述平台搜索至少3个开源参考，优先选用有Issue活跃度、文档完善的项目。

---

## 🔄 第二回合：前端工程化升级（Next 1 Week）

### 技术栈决策树

```
用户提问：该用什么框架？
  ├─ 快速验证 → Vite + Vue3 + Vant 4 ✅（当前已选）
  ├─ 需SSR/Nuxt → Nuxt 3（暂不推荐，学习曲线陡）
  ├─ 需TS强约束 → Vue3 + TypeScript + Vite（可选）
  └─ 跨多端 → UniApp/Flutter（超出本阶段 scope）
```

### 待完成工作清单

| # | 任务 | 责任人 | 依赖 | 验收标准 |
|---|------|--------|------|---------|
| T1 | 添加 TypeScript 支持 | 工程师 | vite.config.js | tsc 无报错 |
| T2 | 配置 ESLint + Prettio 规范 | 工程师 | .eslintrc.cjs, .prettierrc | git commit 通过 lint-staged |
| T3 | 编写 Storybook 组件库 | 架构师 | storybook.vanilla.io | 所有通用组件有 Demo |
| T4 | 实现 PWA 离线缓存 | 工程师 | workbox-webpack-plugin | 支持离线访问首页 |
| T5 | 添加 Unit Test 覆盖度报告 | QA | jest/vitest | 核心模块 >80% 覆盖率 |
| T6 | 建立 Git Hook 流程 | 架构师 | husky/skyhook | commit-msg hook 触发测试 |

---

## 📈 第三回合：运营活动与增长策略（Next 2 Weeks）

### 🎯 活动策划建议

| 活动名称 | 形式 | 预期目标 | 技术需求 |
|----------|------|---------|---------|
| "七日连续投放挑战" | 连续7天登录/投放得额外积分 | 提高日活 | 统计连续天数逻辑、Badge徽章 |
| "校园回收战队赛" | 班级间碳减排PK | 校园推广 | 排行榜、Team关联关系 |
| "旧物新生兑换周" | 特定时期兑换折扣 | 促进消费 | 优惠券系统、限时促销 |
| "晒出你的循环足迹" | UGC海报分享 | 裂变传播 | 海报生成、社交分享链路 |

### 📊 数据分析埋点

| 事件类型 | Event Name | 关键字段 | 用途 |
|----------|-----------|---------|------|
| PV/UV | `page_view` | page, user_id, referrer | 流量分析 |
| 交互 | `button_click` | button_name, page | UX优化 |
| 转化 | `recycle_submit` | material_type, weight, points | 漏斗分析 |
| 分享 | `share_poster` | poster_type, source | 传播渠道分析 |
| 错误 | `api_error` | endpoint, status_code, stack | 异常监控 |

---

## 🏗️ 第四回合：性能优化与安全加固（Next Month）

### ⚡ 性能优化措施

| 级别 | 措施 | 预期收益 | 工具 |
|------|------|---------|------|
| L1 | 代码分割 (Code Splitting) | Bundle size -35% | `React.lazy` / `Vue.router` lazy-load |
| L2 | 图片懒加载 + WebP格式 | 首屏提速 1.5s | `lazy` attribute + CDN |
| L3 | 服务端渲染 (SSR) | SEO + TTFB <1s | Nuxt/Vue SSR |
| L4 | CDN加速静态资源 | 全球访问 <200ms | Cloudflare/阿里云OSS |
| L5 | 缓存策略（Cache-Control） | 资源加载 -90% | Redis + HTTP headers |

### 🔒 安全加固清单

| 风险项 | 解决方案 | 合规依据 | 状态 |
|--------|---------|---------|------|
| API Token泄露 | Split-Token：access 仅内存 + refresh 走 HttpOnly/SameSite=Lax Cookie | OWASP A02:2021 | ✅ 已完成（P0-4） |
| XSS攻击 | DOMPurify清理输入 + 三层 CSP header + v-safe-html/v-safe-link 指令 | OWASP A03:2021 | ✅ 已完成（P0-5） |
| SQL注入 | GORM参数化查询 + 权限校验 | OWASP A01:2021 | ✅ 已完成 |
| 敏感数据加密 | AES-256-GCM 存储用户手机号/身份证 | GDPR/PIPL | ✅ 已完成 |
| DDoS防护 | Nginx rate limiting + Redis IP封禁 | ISO 27001 | 部分（应用层限流已上） |
| 日志审计 | 结构化JSON日志 + 审计日志落库（TraceID + PII 脱敏） | SOC2 Type II | ✅ 已完成（OP-5） |

#### P0-4 Split-Token 落地细节（OWASP A02:2021）

调研了 5 份来源后选定业界标准的 **Split-Token** 方案，未自造轮子：

| 环节 | 实现 |
|------|------|
| Access Token | 15 min，**仅存内存**（Pinia/ref），经 `Authorization: Bearer` 发送；刷新页面即丢失 |
| Refresh Token | 7 d，`HttpOnly` + `SameSite=Lax` + `Secure`（检测到 TLS 时自动开启）Cookie；响应体**不再返回** |
| 传输 | `fetch` 统一 `credentials:'include'`；`wx.request` 加 `withCredentials` |
| 会话恢复 | 启动时 `api.bootstrap()` 用 Cookie 静默换发（幂等 + 并发去重，一次会话只打一次网络） |
| 路由守卫 | 改为 `await api.bootstrap()` + `api.isLoggedIn()`，不再读本地存储 |
| 迁移清理 | 启动时**主动擦除** `mini_program_auth` 历史明文令牌（老设备残留同样可被 XSS 读走） |
| 登出 | **无条件清 Cookie + 幂等返回 200**；优先用 Cookie 撤销服务端会话，回退 access token |

> 登出这一条是过程中发现的真实缺口：原实现在缺少/过期 Authorization 头时直接 401 返回，
> **跳过了清 Cookie**。access token 只有 15 分钟寿命，用户在闲置标签页点"退出登录"会拿到 401，
> 7 天的 refresh Cookie 原样保留，下次加载页面被静默换发重新登入 —— 共用电脑场景等同账号接管。

#### P0-5 XSS 防御落地细节（OWASP A03:2021）

调研了 5+ 份来源（OWASP XSS Prevention Cheat Sheet、DOMPurify 官方、Vue 官方 `v-html` 安全说明、
MDN CSP、`frame-ancestors` 规范）后选定业界标准 **DOMPurify + 多层 CSP** 方案，未自造轮子：

| 层 | 实现 | 位置 |
|----|------|------|
| 前端净化（构建期） | `vite.config.js` 注入 `<meta http-equiv="Content-Security-Policy">`（仅 self + 必要的 img/connect 白名单） | `frontend-mini-program` |
| 前端净化（运行时） | `src/utils/sanitize.js`：`sanitizeHtml()`（DOMPurify 默认配置 + `FORBID_TAGS`/`FORBID_ATTR` 加固）、`sanitizeUrl()`（阻断 `javascript:`）、`v-safe-html`/`v-safe-link` 指令 | `frontend-mini-program` |
| 后端 CSP 中间件 | `middleware.SecurityHeaders()`：`default-src 'self'` + `script-src 'self'`（无 `unsafe-inline` 脚本）+ `style-src 'self' 'unsafe-inline'`（Vant/Vue 运行时内联样式）+ `frame-ancestors 'none'` + `report-uri /api/v1/csp-report` | `backend` |
| 后端违规收集 | `middleware.CSPReportHandler()`：接收 CSP 违规上报（64KB 上限），PII 无关，统一记 `[csp-violation]` 并返回 204 | `backend` |
| 运维层（nginx） | `add_header Content-Security-Policy ... always` 等 5 条安全头，作为文档层最终执行点 | `nginx.conf` |

防御要点：
- Vue 文本插值 `{{ }}` 本就自动转义；风险仅在 `v-html` / `innerHTML` / `:href` 等绕过转义处。
  本项目源码当前零 `v-html`，但提供 `v-safe-html` 作为"默认安全出口"，杜绝日后随手 `v-html="userInput"`。
- 三层 CSP 互为纵深：`meta`（构建期）、Go 中间件（API 响应）、nginx（站点层）。`report-uri` 闭环收集前端实际违规。
- 测试：`security_test.go`（5 例，后端中间件头校验 + 违规上报 204）+ `sanitize.test.js`（XSS 净化 + 放宽覆盖，9 例）。
- 前端 220 测例全绿（含 XSS 单测）；后端 middleware 包 `go test` 通过。

#### UX-6 无障碍落地细节（WCAG 2.1 AA / GB/T 45395-2025）

兑现路线图长期挂账的 **UX-5「无障碍 / 适老化」**。完整调研与设计见 `docs/R15-a11y-ARCHITECTURE.md`。

**先找轮子的结论**：`focus-trap`（3.2M 周下载）、`@vue-a11y/announcer`、`vue-a11y-utils`、
`vue-a11y-directives` 全部研读并对齐其 **API 语义与算法**，但**不引入依赖**——
R14 §A1 已硬性否决「依赖 `document` 的第三方 a11y 库」（微信小程序双线程架构逻辑层无 DOM）。
因此产出的是一层 **零依赖 + `document` 可选**的薄适配层，这是任何现成库都提供不了的。

| 能力 | 实现 | 对标 |
|------|------|------|
| 屏幕阅读器播报 | `Announcer` 单例：`polite`/`assertive` 双 `aria-live` 区域，**先清空再写入**（否则读屏不会重复播报同一文本）；无 DOM 时降级为 buffer + 订阅回调（小程序可接 `wx.showToast`） | `@vue-a11y/announcer` |
| 焦点陷阱 | `createFocusTrap()`：trap 栈支持弹层嵌套、Tab/Shift+Tab 环绕、`focusin` 逃逸拉回、Escape 停用、`returnFocus` 归位、无 tabbable 时回落容器 | `focus-trap` + WAI-ARIA APG dialog |
| 可聚焦元素发现 | `getTabbables()`：过滤 `disabled`/`hidden`/`inert`/`aria-hidden`（含祖先）/负 tabindex，正 tabindex 优先排序 | `tabbable` |
| 双端 ARIA | `ariaProps()` 同时产出 W3C `role` 与微信 `aria-role`，一次书写两端生效 | 微信 `aria-component` |
| 指令 | `v-a11y-label` / `v-a11y-trap-focus` / `v-a11y-focus-return` / `v-a11y-skip-link` / `v-a11y-autofocus` | `vue-a11y-directives`（同名） |
| 组合式 | `useAnnouncer` / `useFocusTrap` / `useRouteAnnouncer`（SPA 切路由补播报，WCAG 4.1.3）/ `useId` / `prefersReducedMotion` | `vue-a11y-utils` |

**过程中发现并修复的两个真实缺陷**：

1. 🔴 **主题色对比度不达标**（用本模块的 `contrastRatio()` 实测）：
   `--van-text-secondary #757575` 在页面底 `#f5f5f5` 上只有 **4.23:1**；
   主色按钮白字 on `#4CAF50` 只有 **2.78:1**；错误色 `#f44336` on 白 **3.68:1** —— 三项均低于 WCAG 1.4.3 的 4.5:1。
   已分别提升为 `#616161`（5.68:1）、`#2E7D32`（5.13:1）、`#C62828`（5.62:1），
   并新增 `--brand-green` 保留原品牌绿供大色块使用。**这些阈值由单测锁死，改浅直接红灯。**
2. 🔴 **jsdom 的 `querySelectorAll` 对选择器列表不返回文档顺序**（按选择器分组，实测 `a[href],button`
   会把所有 `<a>` 排在所有 `<button>` 前）。焦点顺序是无障碍硬要求，不能依赖实现差异，
   已改为前序 DFS 自行遍历保证文档序。

其它改造：`App.vue` 增加「跳至主内容」跳转链接 + `<main id="main-content">` 地标 + 路由播报 + `:focus-visible` 可见焦点环；
`ErrorBoundary` 装饰图标 `aria-hidden`、重试按钮补语境化 `aria-label`、触控目标 ≥44×44px；
`RetryButton` 补 `aria-busy`/`aria-disabled` 与可覆盖的 `label`。

- 测试：`a11y.test.js`（61 例）+ `useA11y.test.js`（16 例），含「无 `document` 环境全部 API 不抛异常」的降级用例。
- **前端 33 文件 / 297 测例全绿**（原 220 + 新增 77，零回归）。

#### UX-7 适老化：字号缩放 + 减弱动效（WCAG 1.4.4 / 2.3.3）

UX-6 交付了"读屏与焦点"，UX-7 补齐"看得清、不晕眩"这另一半。完整设计见
`docs/R15-a11y-ARCHITECTURE.md` §9。

**先找轮子的结论**：读了三份成熟实现——京东 **NutUI-React `scale-f.ts`**、
掘金/博客园《h5 适老化终极方案》、Gitee **`uni-fontSync`**。三者的算法各取一段拼成本轮方案，
但同样**不引入依赖**（同 R14 §A1：小程序逻辑层无 `document`）。

| 借鉴点 | 来源 | 本项目落地 |
|--------|------|-----------|
| **档位 × 场景 二维比例表**，而非全局等比放大 | NutUI-React `scale-f.ts` | `SCENE_RATIO`：`font/control` 吃满倍率（1.25/1.5），`icon` 次之（1.2/1.4），`layout` 最少（1.125/1.25）。**等比放大会在 375px 小屏直接撑破布局**，这是照抄「整页 zoom」方案的通病 |
| 档位命名 `standard / large / elderly` | NutUI-React | 完全沿用，便于跨项目认知一致 |
| CSS 变量派发 + `canUseDom` 守卫 | NutUI-React | `applyToDOM()` 写 5 个变量并挂 `data-a11y-profile`/`data-a11y-motion`；无 `documentElement` 时返回 `false` 而不抛异常 |
| **必须留反缩放逃生舱** | 《h5 适老化终极方案》 | `.a11y-no-scale{font-size:14px!important}`——图表刻度、二维码旁注等不该跟着放大的元素用它豁免 |
| Android 拿不到系统字体倍率 | 同上 | `detectSystemFontRatio()` 在 H5/Android 一律返回 `null`，**降级为让用户自己选**，而不是猜一个错的值 |
| iOS 返回的是绝对磅值，需除以基准 | `uni-fontSync` | `wx.getSystemInfoSync().fontSizeSetting / 16`（`WX_BASE_FONT_SIZE`），再按 `1.125 / 1.375` 断点映射到档位 |

**两个容易做错、本轮特意做对的点**：

1. 🔴 **减弱动效 ≠ 删掉信息**（WCAG 2.3.3 的常见误读）。`GameFx` 在 reduced 模式下
   不再渲染 4 个飞溅粒子，但**保留积分数值文本**，并额外 `polite()` 播报「积分到账 N 分」，
   同时把展示时长从 500ms 拉长到 1500ms——动效是用来"争取注意力"的，去掉动效就得用时间和文字补偿。
2. 🔴 **全局动效闸门用 `animation-duration: 0.001ms` 而不是 `none`**。写 `none` 会导致
   `animationend` / `transitionend` 永不触发，凡是靠这两个事件推进状态机的组件会**静默卡死**。
   0.001ms 则是"瞬间完成但事件照常派发"。两条触发路径：应用内设置
   `[data-a11y-motion='reduced']`，或系统级 `@media (prefers-reduced-motion: reduce)`
   （后者用 `:root:not([data-a11y-motion='full'])` 兜底，保证用户显式选"完整动效"时能覆盖系统偏好）。

**其它实现要点**：`A11ySettings.vue` 用原生 `<fieldset>/<legend>/<input type=radio>`——
键盘方向键切换、读屏播报组名这些语义**白送**，自绘 `<div role=radiogroup>` 反而要手写一堆 ARIA；
`initA11yPrefs()` 在 `app.mount()` **之前**调用，避免首屏字号闪变（FOUC）；
优先级为 `本地持久化 > 系统探测 > standard`。

- 测试：`a11yPrefs.test.js` + `a11ySettings.test.js`，含**比例表回归护栏**
  （断言 `elderly > large > standard`、`font ≥ icon ≥ layout`、`elderly.font ≥ 1.5`）——
  日后有人手滑把倍率调小，测试直接红灯。
- **前端 35 文件 / 359 测例全绿**（原 297 + 新增 62，零回归）。

---

## ☁️ 第五回合：云原生演进与生态扩展（Quarterly Plan）

### 架构演进路线图

```
Phase 1: Monolith (已完成)
   ├─ Go backend + MySQL
   ├─ FastAPI AI service
   └─ Docker Compose
   
Phase 2: Microservices (Next Quarter)
   ├─ User Service (Gin)
   ├─ Recycling Service (Gin)
   ├─ Exchange Service (Gin)
   ├─ AI Inference Service (FastAPI)
   └─ Notification Service (Go+Redis)

Phase 3: Cloud Native (Q2-Q3)
   ├─ Kubernetes (Helm Chart)
   ├─ Service Mesh (Istio/Linkerd)
   ├─ Serverless (AI inference on Lambda)
   └─ Multi-region deployment
```

### 生态合作建议

| 方向 | 合作伙伴 | 合作方式 | 价值 |
|------|---------|---------|------|
| 硬件厂商 | 快递柜/回收箱厂商 | 硬件IoT接入，自动扫码计重 | 提升投放效率 |
| 学校/企业 | 高校/园区物业 | 批量注册机构账号，统一结算 | 规模化推广 |
| 公益组织 | 环保NGO | 积分捐赠通道，CSR联名活动 | 品牌背书 |
| 电商平台 | 二手交易平台 | 旧物以回收物置换新商品闭环 | 增强粘性 |

---

## 📋 任务依赖矩阵 & 执行顺序

```mermaid
gantt
    title 塑链项目六阶段迭代路线图
    dateFormat  YYYY-MM-DD
    section 第1轮：产品夯实
    完善PRD需求           :done,    p1, 2026-07-01, 7d
    架构系统设计          :active,  p2, after p1, 5d
    section 第2轮：核心功能
    Go后端单体开发        :done,    p3, after p2, 14d
    AI推理服务开发        :done,    p4, after p3, 10d
    section 第3轮：前端突破
    Mini-program首页      :active,  p5, now, 7d
    Mini-program AI功能   :p6, after p5, 5d
    Mini-program 商城      :p7, after p6, 5d
    section 第4轮：联调运维
    Docker编排与CI/CD     :p8, after p7, 7d
    Prometheus监控集成    :p9, after p8, 3d
    section 第5轮：测试验证
    Go单元测试            :p10, after p9, 5d
    E2E端到端测试         :p11, after p10, 5d
    section 第6轮：发布优化
    灰度发布               :p12, after p11, 3d
    性能压测与调优        :p13, after p12, 5d
```

---

## 🔄 持续改进循环机制

### Iteration Cycle Template

```markdown
## 第 {{cycle_number}} 轮迭代总结

### 回顾 (Retrospective)
✅ 完成项：...
⏳ 进行中：...
❌ 延期：...

### 回顾��议要点
👍 做得好的：...
🤔 需要改进的：...
💡 灵感火花：...

### 下一轮 Backlog
{{next_cycle_backlog_items}}

### 知识沉淀
[knowledge_base_link.md]
```

### 度量指标体系 (OKR/KPI)

| 类别 | 指标 | Target | 监测频率 |
|------|------|--------|---------|
| 业务 | DAU/MAU | MAU > 10,000/月 | 每周 |
| 业务 | 人均回收量 | ≥ 0.5kg/user/月 | 每周 |
| 业务 | 商品兑换率 | ≥ 15% | 每周 |
| 性能 | Page Load Time | < 2s (LCP) | 每日 |
| 性能 | API Response Time | P99 < 500ms | 每日 |
| 质量 | Bug Rate | < 0.5%/release | 每版本 |
| 质量 | Test Coverage | > 80% | 每次提交 |

---

## 📚 附录：参考资源链接

### 前端开发参考
- [Vant 4 官方文档](https://vant-contrib.gitee.io/vant/#/zh-CN/v4) - 微信小程序组件库首选
- [ECharts 官方示例](https://echarts.apache.org/examples/) - 数据可视化参考
- [Vue 3 Composition API](https://cn.vuejs.org/guide/introduction.html) - 响应式原理
- [微信小程序官方文档](https://developers.weixin.qq.com/miniprogram/dev/framework/) - 真机调试指南

### 后端开发参考
- [Gin 框架教程](https://gin-gonic.com/docs/) - Go Web框架
- [GORM 文档](https://gorm.io/docs/) - ORM最佳实践
- [JWT 标准化](https://jwt.io/introduction/) - 身份验证规范
- [Docker Best Practices](https://docs.docker.com/develop/develop-images/dockerfile_best-practices/) - 容器化

### 开源项目参考
- [RecycleCoin - 类似回收积分系统](https://github.com/search?q=recycling+points+system)
- [CarbonTracker - 碳排放计算库](https://github.com/search?q=carbon+tracking+library)
- [WeChat Mini App Templates](https://github.com/search?q=wechat-miniprogram+template)

### 技术博客与社区
- [掘金 - 前端专区](https://juejin.cn/frontend)
- [V2EX - 产品与设计讨论](https://www.v2ex.com/create/thread)
- [Stack Overflow - 技术问题问答](https://stackoverflow.com/questions/tagged/vue.js)
- [GitHub Trending - 最新热门项目](https://github.com/trending)

---

> **声明**：本路线图遵循"欲速则不达"原则，所有功能实现前均须进行开源调研和设计评审，禁止直接Copy-Paste代码。每次迭代产出物需经Architecture Review Board评审后方可进入开发阶段。本文档本身亦应随着项目进展持续更新，形成真正的"无限循环，不断打磨"的开发文化。

---

*© 2026 Plastic Chain Project Team | Delivering Quality Software Through Disciplined Engineering*