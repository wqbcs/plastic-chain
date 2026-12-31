# 塑链 · 文档地图（docs 索引）

> 最后更新：2026-12-29
> 这份文件只做一件事：**告诉你该读哪一份、哪一份已经失效**。
> 仓库里 R8–R20 十几轮文档并存，不是缺失，而是缺少裁决。凡与本文冲突的旧文档，以本文指向的"当前有效"为准。

---

## 1. 先读这三份（15 分钟建立正确认知）

| 顺序 | 文档 | 为什么先读它 |
| --- | --- | --- |
| 1 | `README.md`（仓库根） | 项目是什么、怎么跑起来、目录结构 |
| 2 | `docs/PROJECT_OVERVIEW_2026-10-02.md` | **事实基线**。它明确声明"以代码与可执行门禁为唯一事实来源，不继承旧文档的已完成口径"，是校正文档漂移的锚点 |
| 3 | `docs/prd_final.md` | 产品需求终稿（V3.0）。产品口径以此为准 |

## 2. 文档裁决表（哪份有效）

| 主题 | 当前有效 | 已被取代 / 仅作历史 |
| --- | --- | --- |
| 项目事实基线 | `docs/PROJECT_OVERVIEW_2026-10-02.md` | `PROJECT_SUMMARY.md`、`INTEGRATION_CHECKLIST.md`（均为 2026-07-26 六步流水线时代） |
| 产品需求（PRD） | `docs/prd_final.md`（V3.0） | 根目录 `…V1.0…（PRD）.md`、`…V2.0…md`、`《塑链・循环数字孪生系统》产品设计方案.md`（历史方案稿） |
| 改进路线图 / 需求池 | `docs/R14-improvement-roadmap.md`（外部调研 + 需求池，含负面清单与"只做三件事"结论） | `PROJECT_IMPROVEMENT_ROADMAP.md`（96KB / V1.0）、`IMPROVEMENT_ROADMAP_v2.md`（2026-08-28） |
| 当前迭代方案 | `docs/plans/` 下日期最新的一份；本轮为 `round20-refocus-and-repo-tidy-2026-12-26.md` | 更早的 roundN-*.md 视为阶段记录 |
| 架构决策 | `docs/adr/ADR-0NN-*.md`（**全部** ADR 现在都在这个目录） | 无 |
| 系统/数据/接口设计 | `docs/system_design.md`、`database_design.md`、`api_spec.md`、`security_compliance.md` | 各轮次的 `*-ARCHITECTURE.md` 只对当轮模块有效 |
| 赛事贴合与调研 | `docs/R14-improvement-roadmap.md` 第 2 章（引用了 24 个信源） | `COMPETITION_RESEARCH.md`（2026-08-10，早期） |
| 外部交付物 | `deliverables/`（方案、清单、overview 系列） | 无 |

> 历史文档**保持原样不改**：它们的价值在于记录当时的判断。裁决只发生在这张表里。

## 3. 目录地图

```
docs/
├── README.md                     ← 本索引
├── PROJECT_OVERVIEW_2026-10-02.md  事实基线（先读）
├── prd_final.md                    产品需求终稿
├── R8–R20-*.md                     各轮 PRD / ARCHITECTURE / 审计 / 调研 / 改进循环（按 R 编号递增，越新越有效）
├── ui-redesign-brief.md            C 端与后台视觉收口记录（每次视觉改动的收口清单）
├── system_design.md  database_design.md  api_spec.md  security_compliance.md   四份基础设计
├── adr/                           架构决策记录 ADR-023 … ADR-031（新决策一律加在这里）
├── audit/                         专项审计（AI 诚实性、签章、核验完整性…）
├── plans/                         逐轮改进计划与阶段报告（roundN-日期.md）
├── deployment/                    运维手册 DockerOps.md + 本机开发库 LocalDevDatabase.md + AI 推理架构/接口设计（原 deployments/ 已撤）
└── forge/                         冲刺营阶段产物（phase1-arch / pm / scout）
```

根目录还有 4 份中文方案类文档（V1.0/V2.0 PRD、产品设计方案、冲刺营正式方案），**成品属性大于过程属性**，暂不移动，以免破坏历史引用；新文档不要再往根目录放。

## 4. ADR 索引

| 编号 | 主题 | 状态 |
| --- | --- | --- |
| ADR-023 | eIDAS 高级电子印章集成 | 已采纳 |
| ADR-024 | OpenDPP 互操作性扩展 | 已采纳 |
| ADR-025 | 118 个 501 桩与「200 断言红墙」的分域处置 | 已采纳 |
| ADR-026 | 四个无引用 service 包的最终处置 | 已采纳 |
| ADR-027 | AI 识别模型路线（许可证风险裁定与选型） | 已采纳 |
| ADR-028 | C 端形态：维持 H5 单端，不做 uni-app x 迁移 | 已采纳（含重估触发条件） |
| ADR-029 | 8 类塑料识别数据策略 | 已采纳 |
| ADR-030 | 附近回收点地图渲染（Leaflet + 高德 GCJ-02 瓦片） | 已采纳（瓦片商用授权待办） |
| ADR-031 | 首屏预算：不需要的东西不下载（ECharts / 词条按需加载） | 已采纳 |

## 5. 维护规则

1. **新增文档落位**：产品/架构/审计按 `R<n>-<主题>-<类型>.md` 放 `docs/`；决策放 `docs/adr/ADR-<下一个编号>-<slug>.md`；每轮计划放 `docs/plans/round<n>-<slug>-<日期>.md`。**不再往仓库根目录新增 Markdown。**
2. **ADR 编号只增不减**，一篇一决策，写清楚"否决了什么、反转条件是什么"。
3. **事实基线随迭代更新数字口径**（端点数、页面数、测试规模、门禁基线），而不是另起一份"总结"。
4. **被取代的文档不删除、不修改**，只在第 2 节表格里标注。
5. **不要把日志、构建产物、临时脚本放进 docs/**：`dist/`、`*.log`、`.tmp` 一律进 `.gitignore`；一次性脚本放在 `scripts/` 并注明"一次性"。

## 6. 已知待处置（下一轮文档治理）

| 项 | 现状 | 计划动作 |
| --- | --- | --- |
| ~~`docs/plans/round13-go-test.log`~~ | 已隔离到 `.workbuddy/quarantine/docs-plans/`（可再生产物，不进版本库） | 已完成（Round 20 §11） |
| ~~`docs/deployment/` 与 `docs/deployments/`~~ | 已合并：AI 推理两份文档归入 `docs/deployment/`，`docs/deployments/` 撤除 | 已完成（Round 20 §11）；今后运维与 AI 设计文档统一放 `docs/deployment/` |
| 根目录 9 份 Markdown | 4 份中文方案 + 5 份英文总结/清单 | 冻结不新增；归档到 `docs/archive/` 需一次性 `git mv` + 引用修正，单独排期 |
| 根目录临时文件 | `tmp_*.log`、`coverage_out.tmp`、`pnpm_force.log`、`.r11.patch`、`_alt_index` 等（均已在 `.gitignore`） | 属本地残留，可随时 `git clean -xdf` 清理，不影响仓库 |
