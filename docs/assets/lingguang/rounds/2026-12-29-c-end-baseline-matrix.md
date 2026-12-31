# C 端（H5/小程序）甄别矩阵（2026-12-29）

环境：体验站 `8099`（`tools/demo-server.mjs` 托管 `frontend-mini-program/dist`，**未实现的端点一律回空信封 `data:{}`**，不落库）；真实后端 `8080`。
甄别口径：浏览器 goto 路由后轮询 AX 稳定（≈2.2s），区分三类——**非空可评审** / **空态·守卫** / **登录门禁跳转**。空态/守卫视图不单页出美化稿，待有真实数据或补引导空态设计后再评（与 B 端矩阵同一口径）。

## 一、已闭环归档（非空，见各目录 `验收记录.md`）

| slug | 路由 / 页面 |
| --- | --- |
| c-home | `/` 首页工作台（含 r2、home-video、r3 两轮；r3 零值中性化 + 数字等宽；2026-12-30 r4 二次评审闭环，零源码增量，逐条驳回误读 / 归挂起专项，见 `2026-12-30-c-home-r4/`） |
| c-ai-capture | `/ai` AI 识别扫码（2026-12-30 续轮：识别/提交三处后端英文文案补齐 CJK 守卫，英文绑定/参数错误回退本地四语通用词，code 映射与后端 errcode 本地化归 backlog，见 `2026-12-30-c-aicapture-server-message-guard/`） |
| c-ai-submit | 回收提交链路 |
| c-mall | `/mall` 兑换商城 |
| c-trace | `/trace` 溯源查询（2026-12-30 续轮：徽章 DIAMOND 补映射 + 三处未知码回落本地化，原型链守卫归 backlog，见 `2026-12-30-c-trace/`；2026-12-30 再续轮：休眠组合式 useTraceLogic.js 补 DIAMOND 键 + 断言校准，单一源收敛/回落分叉归 backlog，见 `2026-12-30-c-trace-composable-badge/`） |
| c-share | `/share` 分享足迹 |
| c-shared-carbon | `/share/carbon/:token` 碳分享落地页 |
| c-leaderboard | `/leaderboard` 个人榜 |
| c-challenges | `/challenges` 挑战 |
| c-league | `/league` 联赛（2026-12-30 续轮：刷新成功/失败按返回值分流 + 并发拦截静默，见 `2026-12-30-c-league-refresh/`） |
| c-gamification | `/gamification` 游戏化中心（2026-12-30 续轮：刷新成功/失败按返回值分流 + 错误态不透出英文内部 message，并发守卫/401 分流归 backlog，见 `2026-12-30-c-gamification-refresh/`） |
| c-planets | `/planets` 星球解锁 |
| c-tasks | `/tasks` 任务中心 |
| c-points-ledger | `/points-ledger` 积分流水 |
| c-my-deliveries | `/my-deliveries` 我的投递 |
| c-my-impact | `/my-impact` 个人影响面板 |
| c-profile | `/profile` 我的（2026-12-29 续轮：失败提示条与 Home 同口径降级为 `--su-warn` 深琥珀小字，见 `2026-12-29-c-profile-tip/`） |
| c-certificates | `/certificates` 证书中心 |
| c-cert-detail | `/certificate/:cert_no` 证书详情 |
| c-map-nearby | `/map-nearby` 就近点位（2026-12-30 续轮：成功 toast 挂到数据加载结果上，定位成功但点位请求失败不再谎称已刷新，见 `2026-12-30-c-map-nearby-refresh/`） |
| c-dpp-scan | `/dpp-scan` DPP 护照扫码 |
| c-dashboard | `/dashboard` 实时看板（2026-12-29 二轮闭环） |
| c-carbon-method | `/carbon-method` 碳核算方法学披露页（2026-12-30 闭环：统一口径缺行背书修复 + 生效期措辞对称，见 `2026-12-30-c-carbon-method/`） |
| c-team-leaderboard | `/team-leaderboard` 团队排行榜（2026-12-30 闭环：竞态守卫 + 刷新破缓存 + 加入卡防闪现 + 令牌收敛，见 `2026-12-30-c-team-leaderboard/`） |
| c-team-detail | `/team-detail/:id` 团队详情（2026-12-30 闭环：海报时序/成败口径 + 目标空态 + 令牌收敛，见 `2026-12-30-c-team-detail/`） |
| c-notification-settings | `/notification-settings` 通知订阅设置（2026-12-30 闭环：目录默认口径 + 坏响应缓存 + 在途回滚 + 加载空态，见 `2026-12-30-c-notification-settings/`） |
| c-appeals-notify | `/appeals` 争议申诉 + `/notification` 通知中心（2026-12-30 闭环：截断提示 + 表单防重提 + 深链兜底 + 失败/空态拆分 + 重试入口 + 未知码回落中文，见 `2026-12-30-c-appeals-notify/`） |
| c-exchange-orders | `/exchange-orders` 我的兑换订单（2026-12-30 闭环：未知状态码回落 + 深链兜底 + 刷新失败守卫，见 `2026-12-30-c-exchange-orders/`） |
| c-login | `/login` 登录 |
| m-verifier | `/verifier` 核验员工作台登录入口 |
| m-verify-scan | `/verify-scan` 扫码核验 |
| m-verify-stock | `/verify-stock` 核验库存 |
| m-verify-pending | `/verify-pending` 待核验（2026-12-30 二轮闭环：首载失败边界 + 刷新/翻页竞态守卫 + 翻页 error 态 + 有效期语义，见 `2026-12-30-m-verify-pending/`） |

## 二、本轮甄别：空态 / 守卫 / 跳转（不单页出美化稿）

| 路由 | slug | 体验站实况（AX 取证） | 缺口原因 |
| --- | --- | --- | --- |
| `/exchange-orders` | c-exchange-orders | 空态「暂无兑换订单」+ CTA「去兑换好物」 | 体验站无 fixture，空信封；2026-12-30 已按源码闭环（未知码回落/深链兜底/刷新失败守卫，时间格式与并发守卫归 backlog），见 `2026-12-30-c-exchange-orders/` |
| `/notification` | c-notification | 空态「暂无通知」+ CTA「通知订阅设置」 | 通知列表端点无 fixture；2026-12-30 已按源码闭环（失败态/重试/并发与令牌项归 backlog），见 `2026-12-30-c-appeals-notify/` |
| `/appeals` | c-appeals | 空态「还没有申诉记录」 | 申诉列表端点无 fixture；2026-12-30 已按源码闭环（截断提示/防重提/未知码回落，分页入口归 backlog），见 `2026-12-30-c-appeals-notify/` |
| `/verify-report` | — | 守卫跳转 `/verifier?redirect=/verify-report`（登录门禁），落到已归档的 m-verifier 工作台 | 登录门禁，非独立非空页 |

## 三、甄别过程判例（已回流 skill）

- **体验站空包 ≠ 渲染失败**：未实现端点一律回空信封 `data:{}`，图表/列表/卡片空白先在页面上下文 fetch 同源接口、读 WS 回执核对 payload 是否下发序列（如 `month_series`），再直连真实后端对照；别据空 fixture 建议补图或改画布（已入 `lingguang/references/prompts.md` 判例 ⑦）。
- **宿主覆盖层 ≠ 项目悬浮按钮**：右下角固定悬浮的 ♿ 无障碍工具栏是宿主组件，裁决前先探针 enumerate `position:fixed/sticky` 元素（tag/class/text/rect），宿主覆盖层与鼠标光标残影不计入项目缺陷（已入 prompts.md 判例 ⑥）。
- 空态/守卫视图待有真实数据、或补引导式空态设计后再评；本轮不为空壳单页生成美化参考稿。
