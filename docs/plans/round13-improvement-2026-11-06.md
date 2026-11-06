# Round 13 诊断与落地（2026-11-06）

> 上游：[round12-report-2026-11-06.md](./round12-report-2026-11-06.md)
> 本轮主线：**把"已实现但用户到不了"的存量能力接通**，并修复由此暴露的构建级缺陷。

---

## 1. 诊断（全部为实测证据，非推测）

| # | 现象 | 证据 | 本质 |
| --- | --- | --- | --- |
| D1 | `/feed/recent` 上一轮已改为真实聚合，但全仓无调用点 | `grep feed` 仅命中 `api/index.ts` 定义 | 功能实现 ≠ 功能可用，缺最后一公里 |
| D2 | 8 个已完成页面的路由在源码中 0 次引用：`/leaderboard`、`/challenges`、`/league`、`/certificate`、`/points-ledger`、`/team-leaderboard`、`/dpp-scan`、`/notification-settings` | 对 pages/ 全量 `router.push`/`to=` 检索为空 | 用户入口缺失，页面等于不存在 |
| D3 | `/map-nearby` 页面 + `getNearbyPoints` 完整，但无任何入口 | 同上 | 同上 |
| D4 | 积分流水点击明细跳 `/recycling-order`，该路由不存在 | `router/index.js` 无此路径；后端也无 `GET /recycling-orders/:id` | 死链被兜底路由静默吞成"回首页" |
| D5 | 路由守卫用前缀白名单，写的是 `'/notifications'`，实际路由是 `'/notification'` | 旧 `AUTH_REQUIRED` 数组 | 通知中心从未被门禁保护；前缀匹配还会误伤公开页 |
| D6 | `UserProfile.vue` 从未被路由/组件引用，因此从未进入构建 | 全仓 0 引用 | 「无人引用的代码」不会报错，一接上就连爆两个编译错误 |
| D7 | `vue-tsc --noEmit` 实测 0 报错 | `tmp/round13_vuetsc.log` | CI 仍挂 `continue-on-error`，防线处于"报告态空转" |
| D8 | `app.json` 的 pages/subpackages 与 vue-router 路由存在系统性漂移 | app.json 仅 3 个主包页面 + 9 个分包，缺 Certificate/Gamification/League 等 | 当前无微信原生构建脚本，暂不影响交付；作为清理项记录 |

---

## 2. 本轮落地（4 个提交）

| 提交 | 内容 | 验收 |
| --- | --- | --- |
| `5c66c74` | 首页接入真实 `/feed/recent`，抽出 `HomeFeed.vue`；后端补空库与跨日边界用例 | vitest `HomeFeed.test.js` 4 例；`TestMallGetRecentFeed_EmptyDB`、`_CrossDayBoundary` 通过 |
| `5033227` | 补齐二级入口（`@/config/homeMenu`）+ 修复积分流水死链（如实提示"订单详情暂未开放"，补 4 语言） | `Home.test.js` 入口-路由一致性 7 例；i18n 513 键缺 0 |
| `e50536b` | 打通 `/profile` 路由与入口，修复 `A11yPanel` 的 prop v-model、`LanguageToggle` 注释内标签字面量导致的 SFC 自定义块错误 | `pnpm build` 通过（此前这两个组件从未被编译）；vitest 512 例绿 |
| `81d8a19` | 打通 `/certificates`、`/planets`、`/share` 三个路由与抽屉入口；首页星球卡片改指 `/planets`、邀请行为改为跳转分享页；修复 `ShareCode` 具名导入报错与"统计失败兜底 0" | `pnpm build` 成功 10.28s；vitest 55 文件 **515 用例全绿** |

门禁实测：契约缺口 0 / AUTHZ 0 / 孤儿 95（仅告警）；i18n 缺键 0；vitest 55 文件 515 用例；`pnpm build` 成功；`vue-tsc` 0 报错。

### 2.1 本批暴露的三个"从未被编译"缺陷

这三个页面此前从未被任何路由引用，因此从未进入构建，缺陷一直潜伏：

| 页面 | 构建期报错 | 根因 |
| --- | --- | --- |
| `ShareCode.vue` | `"getInviteStats" is not exported by "src/api/index.ts"` | `api/index.ts` 只导出默认对象，方法挂在对象上；旧写法用具名导入 |
| `A11yPanel.vue` | `v-model cannot be used on a prop` | 自定义组件的 `show` 是 prop，不能用 `v-model:show` |
| `LanguageToggle.vue` | `type=van-button ... "default" is not exported` | 文件顶部 JSDoc 写了真实标签字面量，SFC 解析器把它当成自定义块 |

同类风险仍然存在：只要页面无人引用，`vue-tsc` 也扫不到它。这是 D7（`vue-tsc` 处于 `continue-on-error`）与"无引用页面不编译"叠加产生的系统性盲区。

---

## 3. 与清单的对抗性审查（本轮新条目）

| 提议 | 挑刺方反驳 | 裁定 |
| --- | --- | --- |
| 在抽屉里一次加 7 个入口 | "菜单越长越没人看，是不是把仓库结构直接投射给用户？" | **保留但收敛**：只放用户可理解的能力（主页/流水/证书/榜/挑战/联赛/护照），不做管理端与调试页 |
| 给 `/recycling-order` 新建详情页 | "没有后端详情接口，前端详情页只能展示列表已有字段，属于造需求" | **否决**，改为如实 Toast；待后端有详情接口再做 |
| 把 `vue-tsc` 立刻翻成硬门禁 | "CI 注释约定需连续 3 次 PR 零报错后由主理人拍板" | **降级为建议**：本地 0 报错已记录，翻硬门禁留待主理人，避免擅自改 CI 策略 |
| 删除 `app.json` | "无构建脚本引用，删了也行" | **暂不删**：可能有未入库的微信构建流程，先记录漂移，确认后再删 |

---

## 4. 遗留（按优先级）

**P0（功能性缺口）**
- 任务进度/领取仍为 501：需要 `user_task_progress` 表 + 核销事件接入 + 发奖事务。属跨表事务改造，必须单独立项。

**P1**
- `vue-tsc` 翻硬门禁（证据已备：本地 0 报错）。
- Home 页面文案仍是硬编码中文（4 语言仅覆盖部分页面）；把 `HOME_CARDS/HOME_MENU` 文案纳入 i18n。
- `/dashboard`、`/verifier` 保持"直链入口"策略：需确认是运营大屏/核验员专用，还是应该给 C 端入口；未确认前不擅自暴露。
- `app.json` 与路由漂移：确认微信构建流程后再调整。

**P2**
- `USER_PROFILE` 的徽章规则 `@/utils/badgeRules` 单测覆盖情况需复核（当前靠页面隐式覆盖）。
- 首页动态的 action 文案由后端拼接中文，ja/ko 场景不可翻译；若要真国际化需改成结构化字段（`material_code` + `verb`）。

**Backlog（阻塞）**
- 微信真机联调（无 AppID/Secret）、4 类人工标注、Linux 4 核 p95、真实 MySQL 压测。

---

## 5. 安全复核（本轮范围）

按 TRAE-security-review 口径复核 `09fadbe` / `5159af4` / 本批前端改动，结论：**未发现可证实可利用的问题**。

以下两点低于报告门槛，仅作加固记录：
- 演示登录（`demo:` + code）只在 `APP_ENV != production` 生效；若部署方漏配 `APP_ENV`，会以演示态运行。属配置信任边界，非漏洞，但建议部署脚本显式 `APP_ENV=production`。
- H5 演示身份在 `crypto.getRandomValues` 不可用时回退 `Math.random`；现网浏览器均具备 crypto，且演示态不承载真实资产，暂不处理。
