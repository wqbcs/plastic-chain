# 后台（B 端）21 路由甄别矩阵（2026-12-29）

环境：后端 Go+Gin `:8080`（MySQL 3306，库 `plastic_chain`）；后台 Vue3 + Element Plus `:5174`（vite 代理 `/api → :8080`）；admin / `Admin@2026` 登录，令牌存 localStorage `admin_console_auth`。
甄别口径：每路由 `goto` 后轮询 `.el-table__row` 行数或空态块稳定（≤10×600ms）再截图，避免抓到异步表格的空白/0 行陈旧帧。

## 一、非空视图（有真实数据，基线已归档）

| 路由 | slug | 数据实况 | before 归档 | 灵光评审 |
| --- | --- | --- | --- | --- |
| `/users` | admin-users | 70 位注册用户，20 行/页；列 ID/昵称/手机号/积分/等级/注册时间/操作；动作「调整积分」；多为未绑定手机 | `2026-12-29-admin-users/before/` | **已评审**，见该目录 `验收记录.md` |
| `/exchange-items` | admin-exchange-items | 7 件商品；列 ID/名称/分类/二级类目/所需积分/库存/供给类型/排序/操作；右上「新建商品」 | `2026-12-29-admin-exchange-items/before/` | **已评审**，见该目录 `验收记录.md` |
| `/recovery-points` | admin-recovery-points | 4 个点位（1 可核销 / 3 待配核验员）；琥珀警示条；动作 重置/改绑/解除绑定/停用/配置核验员 | `2026-12-29-admin-recovery-points/before/` | **已评审**，见该目录 `验收记录.md` |
| `/orders` | admin-orders | 3 笔兑换订单；列 订单号/用户/商品/状态/消耗积分/创建时间；共 3 条 | `2026-12-29-admin-orders/before/` | **已评审**，见该目录 `验收记录.md` |
| `/team-manage` | admin-team-manage | 3 支团队；列 ID/团队名/类型/队长/人数/总碳减排(kg)/等级/赛季分/状态/操作；右上「新建团队」 | `2026-12-29-admin-team-manage/before/` | **已评审**，见该目录 `验收记录.md` |
| `/carbon-factors` | admin-carbon-factors | 7 条内置因子（PET/HDPE/PP/LDPE/PS/PVC/OTHER）；来源 未落库；「导出/新增因子」 | `2026-12-29-admin-carbon-factors/before/` | **已评审**，见该目录 `验收记录.md` |
| `/notification-broadcast` | admin-notification-broadcast | 群发表单（事件类型/标题/正文/接收范围/发送）；送达统计 50 累计 / 0 已读 / 50 未读 | `2026-12-29-admin-notification-broadcast/before/` | **已评审**，见该目录 `验收记录.md` |
| `/bigscreen` | admin-bigscreen | 参与 70、累计减排 115.5kg；团队榜 3、个人榜 8；深色大屏 | `2026-12-29-admin-bigscreen/`（before + after + 验收记录） | **已评审并修复**，见该目录 `验收记录.md` |
| `/dispatch-board` | admin-dispatch-board | 全平台隐性碳减排 1.17kg；3 点位负载率表（兰州西站 / 兰工坪校区东门 / 彭家坪校区东门） | `2026-12-29-admin-dispatch-board/before/` | **已评审**，见该目录 `验收记录.md` |
| `/dispatch-list` | admin-dispatch-list | 6 条派单；列 派单ID/关联订单/用户/回收点/距离/隐性碳减排/状态/时间/改派；ASSIGNED 可改派、MANUAL_OVERRIDE 禁用 | 无 before 图（截图通道超时，DOM 取证） | **已评审**，见 `2026-12-30-admin-dispatch-list/验收记录.md` |
| `/dispatch-audit` | admin-dispatch-audit | 6 条改派记录；列 派单ID/关联订单/用户/回收点/状态/操作员/改派备注/时间；只读留痕表 | 无 before 图（截图通道超时，DOM 取证） | **已评审**，见 `2026-12-30-admin-dispatch-audit/验收记录.md` |

此前已归档的两屏：`/dashboard`（运营看板，`2026-12-29-admin-dashboard/`）、`/verify-review`（核验审核，`2026-12-29-admin-verify-review/`）。

## 二、空态 / 守卫 / 缺参视图（不单页出美化稿，仅记矩阵）

| 路由 | slug | 空态 / 守卫实况 |
| --- | --- | --- |
| `/configs` | admin-configs | 「暂无配置」 |
| `/organization-manage` | admin-organization-manage | 共 0 家「暂无组织」 |
| `/contest-config` | admin-contest-config | 共 0 条「暂无赛事」 |
| `/processing-shop-manage` | admin-processing-shop-manage | 账号未绑定加工坊，「尚未绑定加工坊」 |
| `/passports` | admin-passports | 须先选加工坊组织（护照按组织隔离，防越权）；2026-12-31 修复校验抽屉与 VerifyDPP 扁平契约断裂（seal/eidas/content/conformance_errors 字段对齐，英文诊断不直显），见 `2026-12-31-admin-passport-verify-contract/验收记录.md`；真实渲染复核待 dev 通道恢复 |
| `/dispatch-list` | admin-dispatch-list | 2026-12-30 复核已有 6 条派单，转非空归档（见上）；不再属空态 |
| `/dispatch-audit` | admin-dispatch-audit | 2026-12-30 复核已有 6 条改派记录，转非空归档（见上）；不再属空态 |
| `/satisfaction` | admin-satisfaction | 「该场景暂无调研数据」（30 天节流口径） |
| `/appeals` | admin-appeals | 共 0 条「暂无申诉工单」 |

## 三、甄别过程记录的坑（复用到后续轮次）

- 异步表格固定等待 1.6s 会抓到空白/0 行陈旧帧；必须轮询行或空态块稳定后再截图。
- `:5174` 只走 `http://localhost:5174/`，`127.0.0.1:5174` 被拒（vite 绑 IPv6 localhost）。
- 登录态写 LS 后偶发 `router.replace` 不跳转；直 goto 目标路由即可，守卫读 LS 不读 state.admin。
- 截图里的蓝色箭头是鼠标光标残影，非 UI 元素，评审时不要当成控件。
- 空态/守卫视图不送单页美化；待有真实数据或补引导空态设计时再评。

## 四、后续待办

- 8 个基线非空视图（users / exchange-items / recovery-points / orders / team-manage / carbon-factors / notification-broadcast / dispatch-board）已按 `admin-bigscreen` 同闭环完成：挂图 → 请教式分级意见 → 回源码裁决 → 落地低风险项 → 复验归档；各页未决项见对应目录 `验收记录.md` 末节。
- 空态 / 守卫视图待有真实数据或补引导空态设计后再评。
- 大屏未决项见 `2026-12-29-admin-bigscreen/验收记录.md` 末节。
