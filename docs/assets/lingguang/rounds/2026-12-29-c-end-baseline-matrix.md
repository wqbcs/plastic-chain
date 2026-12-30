# C 端（H5/小程序）甄别矩阵（2026-12-29）

环境：体验站 `8099`（`tools/demo-server.mjs` 托管 `frontend-mini-program/dist`，**未实现的端点一律回空信封 `data:{}`**，不落库）；真实后端 `8080`。
甄别口径：浏览器 goto 路由后轮询 AX 稳定（≈2.2s），区分三类——**非空可评审** / **空态·守卫** / **登录门禁跳转**。空态/守卫视图不单页出美化稿，待有真实数据或补引导空态设计后再评（与 B 端矩阵同一口径）。

## 一、已闭环归档（非空，见各目录 `验收记录.md`）

| slug | 路由 / 页面 |
| --- | --- |
| c-home | `/` 首页工作台（含 r2、home-video、r3 两轮；r3 零值中性化 + 数字等宽；2026-12-30 r4 二次评审闭环，零源码增量，逐条驳回误读 / 归挂起专项，见 `2026-12-30-c-home-r4/`） |
| c-ai-capture | `/ai` AI 识别扫码 |
| c-ai-submit | 回收提交链路 |
| c-mall | `/mall` 兑换商城 |
| c-trace | `/trace` 溯源查询 |
| c-share | `/share` 分享足迹 |
| c-shared-carbon | `/share/carbon/:token` 碳分享落地页 |
| c-leaderboard | `/leaderboard` 个人榜 |
| c-challenges | `/challenges` 挑战 |
| c-league | `/league` 联赛 |
| c-gamification | `/gamification` 游戏化中心 |
| c-planets | `/planets` 星球解锁 |
| c-tasks | `/tasks` 任务中心 |
| c-points-ledger | `/points-ledger` 积分流水 |
| c-my-deliveries | `/my-deliveries` 我的投递 |
| c-my-impact | `/my-impact` 个人影响面板 |
| c-profile | `/profile` 我的（2026-12-29 续轮：失败提示条与 Home 同口径降级为 `--su-warn` 深琥珀小字，见 `2026-12-29-c-profile-tip/`） |
| c-certificates | `/certificates` 证书中心 |
| c-cert-detail | `/certificate/:cert_no` 证书详情 |
| c-map-nearby | `/map-nearby` 就近点位 |
| c-dpp-scan | `/dpp-scan` DPP 护照扫码 |
| c-dashboard | `/dashboard` 实时看板（2026-12-29 二轮闭环） |
| c-login | `/login` 登录 |
| m-verifier | `/verifier` 核验员工作台登录入口 |
| m-verify-scan | `/verify-scan` 扫码核验 |
| m-verify-stock | `/verify-stock` 核验库存 |
| m-verify-pending | `/verify-pending` 待核验 |

## 二、本轮甄别：空态 / 守卫 / 跳转（不单页出美化稿）

| 路由 | slug | 体验站实况（AX 取证） | 缺口原因 |
| --- | --- | --- | --- |
| `/exchange-orders` | c-exchange-orders | 空态「暂无兑换订单」+ CTA「去兑换好物」 | `/exchange-orders` 无体验站 fixture，空信封 |
| `/notification` | c-notification | 空态「暂无通知」+ CTA「通知订阅设置」 | 通知列表端点无 fixture |
| `/notification-settings` | c-notification-settings | 加载失败态「订阅目录加载失败，请稍后重试」+ 两条脚注（同步 / 关闭说明） | 通知目录端点无 fixture；目录必须来自服务端，不伪造默认目录 |
| `/appeals` | c-appeals | 空态「还没有申诉记录」 | 申诉列表端点无 fixture |
| `/team-leaderboard` | c-team-leaderboard | 邀请码输入框 +「加入」+ 碳减排榜/积分榜 tab + 总榜开关在位；榜单「暂无团队排名数据」 | team leaderboard 无 fixture |
| `/team-detail/:id` | c-team-detail | 占位壳：标题「团队 #1」、排名 `#-`、0 人、碳减排 `— kg`、积分 `—`、发起 PK/分享团队；队内排名「暂无成员」、团队目标「暂未配置团队目标」 | team detail / members / goal 无 fixture |
| `/carbon-method` | c-carbon-method | 空态「暂时没有可披露的核算因子」+ 脚注「口径数据由平台运营维护，未配置前不展示任何数字」 | methodology 端点无 fixture；真实后端 8080 该端点有数据 |
| `/verify-report` | — | 守卫跳转 `/verifier?redirect=/verify-report`（登录门禁），落到已归档的 m-verifier 工作台 | 登录门禁，非独立非空页 |

## 三、甄别过程判例（已回流 skill）

- **体验站空包 ≠ 渲染失败**：未实现端点一律回空信封 `data:{}`，图表/列表/卡片空白先在页面上下文 fetch 同源接口、读 WS 回执核对 payload 是否下发序列（如 `month_series`），再直连真实后端对照；别据空 fixture 建议补图或改画布（已入 `lingguang/references/prompts.md` 判例 ⑦）。
- **宿主覆盖层 ≠ 项目悬浮按钮**：右下角固定悬浮的 ♿ 无障碍工具栏是宿主组件，裁决前先探针 enumerate `position:fixed/sticky` 元素（tag/class/text/rect），宿主覆盖层与鼠标光标残影不计入项目缺陷（已入 prompts.md 判例 ⑥）。
- 空态/守卫视图待有真实数据、或补引导式空态设计后再评；本轮不为空壳单页生成美化参考稿。
