# 后台控制台巡检（2026-12-27）— 20 个视图的「静默坏」排查

> 结论先说：**渲染层面没有白屏，20 个视图全部能出内容；但失败态此前是错的** ——
> 接口挂掉时表格写「暂无订单」，运营拿到的是一个假结论。本轮已修，并加门禁锁死。

## 1. 为什么突然查后台

此前所有「静默坏」治理都集中在 C 端（`frontend-mini-program`）：
Vant 图标字体被 CSP 拦住导致 van-icon 空白、`/planets` 被 `endsWith` 吃掉、
商城空信封、溯源页多取一层 `.data`。后台（`frontend-mini-component`）只有
构建 + vitest 把关，**源码级约定一条都没跑过**，属于「没人踩过所以不知道有坑」。

## 2. 方法与证据

- 后台 dev server：`cd frontend-mini-component && npx vite --port 5174`
  （代理 target `http://localhost:8080`；本轮后端未启动，正好是「全失败」的理想试验场）。
- 登录态：写 `localStorage.admin_console_auth = {access_token, admin:{admin_id, role}, updated_at}`
  绕过守卫（后端 `/admin/login` 不可用时的唯一办法；`refresh_token` 走 HttpOnly Cookie，不落 LS）。
- 每个视图用 `tab.evaluate` 读：`#app` innerHTML 长度、正文文本、`el-table` 数量、
  `el-table__empty-text`、`el-icon` 里的 `<svg>` 数量（判断图标是否空白）、`canvas` 数量。
- 抓 toast 用 `MutationObserver` 监听 `.el-message` 节点（默认 3s 消失，事后读不到）。

## 3. 20 个视图逐页结论

| 视图 | 渲染 | 空态文案（修前） | 备注 |
|---|---|---|---|
| dashboard 运营看板 | 11 张卡 / 19 图标有 svg | 暂无数据 | 失败时整屏 0 是假的（本轮修） |
| users 用户管理 | 1 表 27 svg | 暂无用户 | 失败说「暂无用户」（本轮修） |
| exchange-items 兑换商品 | 1 表 | 暂无商品 | 分页曾显示「Total 0」（本轮修） |
| recovery-points 回收点 | 1 表 | 暂无回收点 | C 端地图同源 fixture |
| orders 兑换订单 | 1 表 | 暂无订单 | 首次验证点 |
| configs 系统配置 | 1 表 20 svg | 暂无配置 | 失败说「暂无配置」（本轮修） |
| team-manage 团队管理 | 2 表（列表 + 成员抽屉） | 暂无团队 / 暂无成员 | 成员加载体已抽成 `loadMembers` 供重试 |
| carbon-factors 碳因子 | 1 表 20 svg | 暂无碳因子 | `load()` 原本只有 try/finally，无 catch |
| notification-broadcast 通知群发 | 无表 | — | 纯表单页 |
| verify-review 核验审核 | 1 表 22 svg | 暂无待核验记录 | — |
| bigscreen 实时大屏 | 1 表 20 svg | **No Data**（英文） | 组件库 locale 未挂 zh-cn（本轮修） |
| organization-manage 组织管理 | 1 表 27 svg | 暂无组织 | — |
| contest-config 赛事配置 | 1 表 27 svg | 暂无赛事 | — |
| processing-shop-manage 加工坊协作 | 1 表 24 svg | 暂无批次 | 加载函数是 `loadBatches` |
| dispatch-board 调度看板 | 1 表 25 svg | 暂无回收点 | 加载函数是 `loadBoard` |
| dispatch-list 派单列表 | 1 表 23 svg | 暂无派单 | — |
| dispatch-audit 改派审计 | 1 表 23 svg | 暂无审计记录 | — |
| satisfaction 满意度调研 | 0 表，NPS/CSAT 卡 | — | 30 天节流口径 |
| login 登录页 | 2 input / 1 button | — | 未登录重定向 `?redirect=/dashboard` |
| （路由根） | — | — | `/` → `/dashboard` |

**没有一处 `brokenIcons`（`el-icon` 里缺 `<svg>`）**：`check_ep_icons.mjs` 那次
（`<Snowflake />` 不存在导致大屏空白）之后没再复发。

## 4. 三个坑（本轮真正学到的）

1. **组件库 locale 默认是 en。**项目中文界面，但 `app.use(ElementPlus)` 没传 locale，
   于是 `el-pagination` 写「Total 0」、`el-table` 默认空态写「No Data」。
   凡是显式写了 `empty-text="暂无订单"` 的页面看不出来，只有**没写**的大屏暴露。
2. **失败态与空态共用一个出口。**`catch (e) { /* 拦截器已提示 */ }` + `empty-text`
   的组合，等于让表格替接口说话。toast 3 秒后消失，之后任何人看这页都以为「业务上没有数据」。
3. **加载中也会先亮一句假话。**本机到 8080 的连接被拒，一次请求要 **2.3 秒**才失败，
   这 2.3 秒里 `v-loading` 遮罩下面已经写着「暂无订单」。所以空态插槽必须知道自己在加载。

## 5. 本轮改动（提交 `e9ce435`）

- `src/components/TableEmpty.vue`：三态（失败 / 加载中 / 真·空），失败态给「没有取到数据」
  + 说明 + 重试按钮；加载中不说话。
- 15 个视图接入（14 个列表页 + 团队管理的成员抽屉），看板页另加顶部告警条，
  并让 `dashboard` store 增加 `error` 标记（失败时整屏 0 全是占位，比空表更危险）。
- `src/main.js` 挂 `zh-cn` locale；顺带放宽 `check_ep_tags.mjs` 的「全量注册」判定
  （`app.use(ElementPlus, {…})` 不能误判成改按需注册）。
- 门禁 `scripts/check_table_empty_state.mjs`（R1 禁 `empty-text` 属性 / R2 有 v-loading
  必须用 TableEmpty / R3 必须绑 `:error`，含 4 项负向自检），进 CI 与 `make admin-static`。

## 6. 待解除阻塞（需要人给凭据，不是代码问题）

想让后台接**真实数据**再巡一遍（验字段名、分页 total、图表数值是否对得上），需要后端跑起来：

1. `Get-Service MySQL84` → Running、3306 在听（已确认）；
2. `scripts/db/bootstrap_local.sql` 需要 **root 口令**（root 现已有密码，非空）；
3. 业务账号 `plastic_app` 当前连不上：`ERROR 1045 ... using password: YES`，
   亦即 `backend/.env` 里那对口令对本机库无效（账号可能从未建过）。

在拿到 root 口令（或有人手动跑一次 bootstrap）之前，后台的一切验证都只能停在
「失败态是否正确」这一层，验不到「成功态是否正确」。这一点不要含糊过去。

## 7. 下次怎么快速复现这套巡检

```powershell
cd frontend-mini-component; npx vite --port 5174        # 后台
# 浏览器 localStorage 写入假 token 后逐页读断言：
#   页面长度 / el-table__empty-text / el-icon 内 svg 数 / .table-empty 文本
node ..\scripts\check_table_empty_state.mjs              # 源码层约定
node ..\scripts\check_ep_icons.mjs                       # 图标存在+注册+被用
node ..\scripts\check_ep_tags.mjs                        # el-* 标签存在
```
