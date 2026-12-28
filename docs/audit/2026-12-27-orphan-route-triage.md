# 孤儿路由三分法：94 条到底该怎么看

> 2026-12-27 · 对应提交「contract: 孤儿路由三分法，未归类即判负」

## 一句话结论

94 条孤儿路由里，**只有 80 条是真待办，而且没有一条属于主链**：14 条是开放平台与运维探针端点（本端本就不该有前端 UI），80 条是「后端先行、UI 后置」的 B 端重后台与少量 C 端内容缺口。把这些混在一个「94」里数，比不数更糟——数字越来越大、越来越没人看，最后连告警都失效。

## 三段拆解

| 分类 | 条数 | 判断 | 门禁态度 |
| --- | --- | --- | --- |
| 对外 / 系统端点 | 14 | 开放平台 API、CSP 上报、Prometheus 抓取——消费方是**别的系统**，不是本端页面 | 正常，不阻断 |
| 业务端点：待接 UI | 80 | 后端已实现、后台/C 端还没接页面，属真实待办但排在主链之后 | 存量告警，按域排期 |
| 未归类 | 0 | 新加的后端端点没人调用、也没人表态 | **判负**，必须当场归类 |

## 为什么以前那个数字没有信号价值

1. **两种完全不同的东西被同一个数字吞掉了**。开放平台的 `/api/v1/open/cert/chain/*` 是给第三方核验方调的，做后台页面毫无意义；但它在报表里和「SaaS 订阅还没做 UI」长得一模一样。一个永远降不下去的分子，没人会追。
2. **没有表态机制，只有堆积机制**。旧口径下，任何人加一个后端端点、前端不接，什么都不发生——报表加一，仅此而已。契约缺口有 `--strict` 硬门禁、AUTHZ 存在即判负，唯独孤儿路由是「仅告警」。同一份脚本里三种纪律，最松的那条自然积灰。
3. **数字本身不可用于排期**。「94」不能回答「下一步先接哪个」。按域拆开之后答案立刻出来：C 端 6 条里 2 条是内容页、SaaS 24 条是商业化线，都不该排在地图/核销这类主链前面。

## 门禁怎么改的

`scripts/audit_contract.py` 新增 `ORPHAN_CLASSES` 前缀规则表（每条规则必须带 `reason` / `owner` / `expires` / `role` / `domain`）：

- **三分法**：`external`（对外/系统）、`ui_pending`（业务待接 UI）、未匹配即 `unclassified`。
- **未归类即判负**（新退出码 `EXIT_ORPHAN = 5`）：新端点必须表态——是对外的，还是欠一个 UI。这条不进配额，因为要求的是表态不是消灭。
- **零匹配规则也判负**：某条规则一条都没匹配上，说明前端已经接上或路由已删，规则留着只会让归类表骗人，必须删掉或收窄。
- **元数据纪律对齐**：与 `FE_WAIVERS` / `BE_WAIVERS` 完全同一套校验（`reason` 非空、`owner` 不能是无主体词、`expires` 未过期），正则还要能编译——正则写错会让「未归类」凭空变多，看起来像产品问题，实际是门禁自己坏了。

与 `BE_WAIVERS` 的分工：单条豁免写清「为什么这一条合理」；`ORPHAN_CLASSES` 按前缀成组归类「一个域为什么整体不用接」。查表时先查 `BE_WAIVERS`。

## 各域判断与落点

| 域 | 条数 | 角色 | 现在该不该有 UI | 落点 |
| --- | --- | --- | --- | --- |
| 产业协同 / 数字护照数据 | 31 | 待接 | 不是现在 | BOM 结构、供应商质量分、模板与校验规则、批次护照、数据请求/提交、共享令牌、审计日志、碳系数、碳枢纽——都是 B 端客户才用得上的重后台，等首个产业客户签约后按域逐个接 |
| SaaS 多租户商业化 | 24 | 待接 | 先做产品决策 | 租户/套餐/订阅/账单/伙伴全链路后端已就绪。这一版是否对外售卖能力，是产品判断，不是工程判断 |
| ERP 供应链集成 | 11 | 待接 | 不该 | 没有真实 ERP 对接方时，页面做出来也没人配；等首个合作方落地再接 |
| 赛事申报材料 | 8 | 待接 | 不该 | 路演稿、证据包、覆盖矩阵、对账表都是一次性导出，按需 GET 拿文件即可，做后台页面没有复用价值 |
| 开放平台对外 API | 12 | 对外 | 永远不该 | 供第三方 / 碳普惠平台 / 外部核验方调用 |
| C 端未接 | 4 | 待接 | 部分该 | 碳方法论说明页与碳分享落地页已于 2026-12-27 接上（ADR-034 / ADR-035）；星球进度、任务进度续报、SaaS key 校验属游戏化延展，跟排期 |
| 运维 / 安全 | 2 | 对外 | 永远不该 | `/metrics` 由监控系统抓取；`/api/v1/csp-report` 由浏览器按 report-uri 协议投递 |

## 复现命令

```bash
python scripts/audit_contract.py --strict
```

输出里每个孤儿都带 `[EXT]` 或 `[TODO]` 标记并按域聚合；`[UNCLASSIFIED]` 一旦出现即判负（退出码 5）。

## 完整明细


### 开放平台对外 API（对外/系统，12 条）

| 方法 | 路由 |
| --- | --- |
| `GET` | `/api/v1/open/cert/chain/checkpoint` |
| `GET` | `/api/v1/open/cert/chain/dpp/:p/jsonld` |
| `POST` | `/api/v1/open/cert/chain/dpp/:p/qr/item` |
| `GET` | `/api/v1/open/cert/chain/dpp/:p/verify-eidas` |
| `GET` | `/api/v1/open/cert/chain/dpp/gs1` |
| `GET` | `/api/v1/open/cert/chain/dpp/product/:p` |
| `POST` | `/api/v1/open/cert/chain/dpp/register/:p` |
| `GET` | `/api/v1/open/cert/chain/dpp/search` |
| `GET` | `/api/v1/open/cert/chain/merkle` |
| `GET` | `/api/v1/open/cert/chain/verify` |
| `GET` | `/api/v1/open/org-cert/chain/checkpoint` |
| `GET` | `/api/v1/open/org-cert/chain/verify` |

### 安全管理（对外/系统，1 条）

| 方法 | 路由 |
| --- | --- |
| `POST` | `/api/v1/csp-report` |

### 运维可观测性（对外/系统，1 条）

| 方法 | 路由 |
| --- | --- |
| `GET` | `/metrics` |

### 产业协同 / 数字护照数据（待接 UI，31 条）

| 方法 | 路由 |
| --- | --- |
| `GET` | `/api/v1/admin/audit-logs` |
| `GET` | `/api/v1/admin/batch-passports` |
| `GET` | `/api/v1/admin/batch-passports/:p` |
| `POST` | `/api/v1/admin/batch-passports/:p/compliance` |
| `POST` | `/api/v1/admin/bom/parse/csv` |
| `POST` | `/api/v1/admin/bom/parse/json` |
| `POST` | `/api/v1/admin/bom/save` |
| `POST` | `/api/v1/admin/bom/validate-items` |
| `GET` | `/api/v1/admin/boms` |
| `DELETE,GET` | `/api/v1/admin/boms/:p` |
| `POST` | `/api/v1/admin/boms/:p/compose` |
| `PUT` | `/api/v1/admin/carbon-coefficients/:p` |
| `GET` | `/api/v1/admin/carbon-hub/methodology` |
| `GET` | `/api/v1/admin/carbon-hub/platforms` |
| `GET` | `/api/v1/admin/compositions` |
| `GET,POST` | `/api/v1/admin/data-requests` |
| `GET` | `/api/v1/admin/data-requests/:p` |
| `POST` | `/api/v1/admin/data-requests/expire-old` |
| `GET,POST` | `/api/v1/admin/data-submissions` |
| `POST` | `/api/v1/admin/data-submissions/:p/reject` |
| `POST` | `/api/v1/admin/data-submissions/:p/validate` |
| `GET` | `/api/v1/admin/data-submissions/request/:p` |
| `POST` | `/api/v1/admin/share-tokens` |
| `DELETE` | `/api/v1/admin/share-tokens/:p` |
| `GET` | `/api/v1/admin/supplier-stats` |
| `GET,POST` | `/api/v1/admin/suppliers` |
| `DELETE,GET,PUT` | `/api/v1/admin/suppliers/:p` |
| `GET` | `/api/v1/admin/suppliers/:p/quality-score` |
| `GET,POST` | `/api/v1/admin/templates` |
| `POST` | `/api/v1/admin/templates/:p/default` |
| `GET,POST` | `/api/v1/admin/validation-rules` |

### SaaS 多租户商业化（待接 UI，24 条）

| 方法 | 路由 |
| --- | --- |
| `POST` | `/api/v1/admin/saas/billing/snapshot` |
| `GET` | `/api/v1/admin/saas/billing/snapshots` |
| `GET,POST` | `/api/v1/admin/saas/partnerships` |
| `GET,PUT` | `/api/v1/admin/saas/partnerships/:p` |
| `POST` | `/api/v1/admin/saas/partnerships/:p/referrals` |
| `GET,POST` | `/api/v1/admin/saas/plans` |
| `DELETE,GET,PUT` | `/api/v1/admin/saas/plans/:p` |
| `GET` | `/api/v1/admin/saas/subscription` |
| `POST` | `/api/v1/admin/saas/subscription/cancel` |
| `GET` | `/api/v1/admin/saas/subscription/quota` |
| `POST` | `/api/v1/admin/saas/subscription/subscribe` |
| `POST` | `/api/v1/admin/saas/subscription/upgrade` |
| `GET,POST` | `/api/v1/admin/saas/tenants` |
| `GET,PUT` | `/api/v1/admin/saas/tenants/:p` |
| `GET` | `/api/v1/admin/saas/tenants/:p/analytics` |
| `GET,POST` | `/api/v1/admin/saas/tenants/:p/api-keys` |
| `DELETE` | `/api/v1/admin/saas/tenants/:p/api-keys/:p` |
| `GET` | `/api/v1/admin/saas/tenants/:p/dashboard` |
| `POST` | `/api/v1/admin/saas/tenants/:p/reactivate` |
| `GET,POST` | `/api/v1/admin/saas/tenants/:p/reports` |
| `POST` | `/api/v1/admin/saas/tenants/:p/reports/:p/publish` |
| `POST` | `/api/v1/admin/saas/tenants/:p/suspend` |
| `GET` | `/api/v1/admin/saas/tenants/:p/usage` |
| `GET` | `/api/v1/admin/saas/tenants/:p/widgets` |

### ERP 供应链集成（待接 UI，11 条）

| 方法 | 路由 |
| --- | --- |
| `GET,POST` | `/api/v1/admin/erp/configs` |
| `DELETE,GET,PUT` | `/api/v1/admin/erp/configs/:p` |
| `GET` | `/api/v1/admin/erp/configs/:p/fetch/boms` |
| `GET` | `/api/v1/admin/erp/configs/:p/fetch/suppliers` |
| `GET` | `/api/v1/admin/erp/configs/:p/sync-history` |
| `POST` | `/api/v1/admin/erp/configs/:p/sync/boms` |
| `POST` | `/api/v1/admin/erp/configs/:p/sync/certifications` |
| `POST` | `/api/v1/admin/erp/configs/:p/sync/suppliers` |
| `POST` | `/api/v1/admin/erp/configs/:p/test` |
| `GET` | `/api/v1/admin/erp/sync-results` |
| `GET` | `/api/v1/admin/erp/sync-results/:p` |

### 赛事申报材料（待接 UI，8 条）

| 方法 | 路由 |
| --- | --- |
| `GET` | `/api/v1/admin/competition/application-sheet` |
| `GET` | `/api/v1/admin/competition/coverage-matrix` |
| `GET` | `/api/v1/admin/competition/evidence-ledger` |
| `GET` | `/api/v1/admin/competition/evidence-package` |
| `GET` | `/api/v1/admin/competition/ip-ledger` |
| `GET` | `/api/v1/admin/competition/pitch-sheet` |
| `GET` | `/api/v1/admin/competition/reconciliation` |
| `GET` | `/api/v1/admin/competition/talent-report` |

### C 端未接（待接 UI，4 条）

| 方法 | 路由 |
| --- | --- |
| `GET` | `/api/v1/planets/next` |
| `GET` | `/api/v1/planets/progress` |
| `POST` | `/api/v1/saas/validate-key` |
| `GET,POST` | `/api/v1/tasks/:p/progress` |

已接（2026-12-27）：`GET /api/v1/carbon/methodology` → C 端 `/carbon-method` 页经
免密钥镜像 `GET /api/v1/open/carbon/methodology` 读取（见 ADR-034）。密钥组原路由保留，
供第三方集成使用。

已接（2026-12-27）：`GET /api/v1/share/carbon/:p` → C 端 `/share/carbon/:token` 只读落地页，
签发口为 `POST /api/v1/carbon-accounts/me/share-token`（见 ADR-035）。


## 下一步排序（按「主链价值 / 成本」排）

1. ~~**碳方法论页**~~、~~**碳分享落地页**~~（2026-12-27 均已接）→ 下一目标转向 SaaS 售卖决策与星球/任务进度续报的留存前提。
2. **SaaS 是否对外售卖的产品决策**——决定 24 条是接 UI 还是长期挂在 `ui_pending` 里；决策前不动。
3. **星球进度与任务进度续报（3 条）**——游戏化延展，需先确认留存目标，否则又是「做了没人用」。
4. **产业协同按域逐个接（31 条）**——等首个 B 端客户，一次只接一个域，接一个删一条规则。
5. **ERP（11 条）与赛事材料（8 条）**——近期不做，规则到期（2027-06-30）前复核。

判定原则：孤儿路由的减少必须来自「接上」，不能来自「把规则加上」。规则表只用于**已想清楚为什么不做**的部分，任何新域进来都必须先回答一遍上面那张表里的三个问题：有没有真实消费方、是不是现在、接了会不会没人用。