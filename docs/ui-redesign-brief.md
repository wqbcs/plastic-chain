# 塑链 UI 重设计 · 设计方向与 Token 基准（v1）

> 基线截图：`.screenshots/baseline/`（C 端 `program/`、后台 `admin/`）
> 参考稿：`.screenshots/references/`（wuli-ai 生成，按页面命名）
> 本文档在 AIGC 参考稿基础上提炼共享设计语言，供后续逐页像素级复刻使用；先定系统，再铺页面，避免每页各搞一套。

## 1. 项目定位（设计必须服务的核心价值）

- 校园 / 社区软塑「回收 → 再生 → 消费 → 再回收」微循环的**可信数据基础设施**。
- 信任层：哈希链、Merkle 证明、eIDAS 签章、一致性校验 —— 界面要传达「可信、精密、可持续」，而不是廉价促销绿。
- 双端：C 端 H5（Vant 4，移动端竖屏）面向普通用户；运营管理后台（Element Plus，桌面端）面向管理员。

## 2. 基线主要问题（截图核对）

### C 端
- 配色：整屏平铺纯绿，廉价薄荷感；卡片纯白、扁平、缺层次。
- 信息层级：大数字与单位混排，标题/正文/说明字号差距不足；顶部统计卡被导航遮挡。
- 文案：中/英文混杂（`Hi, 塑链用户EDF9`、`AI Recycling`、`Take it on` 混排）。
- 组件：宫格图标全是单色描边、无色彩与渐变；空状态只有文字；按钮同色底、对比度不足。
- 结构：缺底部主导航，功能入口散落；登录页标题溢出屏幕边缘、按钮与背景同色。
- 隐患：约 24 处 `import { Toast } from 'vant'`（Vant 4 的 `Toast` 是安装器组件不可调用，错误分支才暴露，需统一改为 `showToast`）。

### 后台
- 深色 navy 侧栏 + 浅灰内容区 + 白卡，风格陈旧；面包屑与页标题重复。
- 表格/图表/空状态样式单薄，数据可读性弱；筛选项堆叠。

## 3. 设计方向（来自 home_v1 参考稿）

现代可持续科技风：暖米白底 + 深森林绿主色 + 石墨灰文字 + 少量琥珀金点缀；卡片柔和阴影与大圆角，图标为带微渐变的圆角方块；层级靠字号、字重与留白拉开，不靠堆色块。

### 3.1 颜色 Token（primitive → semantic）

| 语义 | 取值 | 用途 |
| --- | --- | --- |
| `--ground` | `#F4F1EA` 暖米白 | 页面底 |
| `--surface` | `#FFFFFF` | 卡片底 |
| `--primary` | `#1F4D33` 深森林绿 | 主按钮、主卡、选中态、品牌 |
| `--primary-deep` | `#173A26` | 主卡渐变暗部 |
| `--primary-tint` | `#E7EFE8` | 浅绿底、标签底 |
| `--accent` | `#E0A33C` 琥珀金 | 积分、奖励、强调箭头、亮点 |
| `--text-1` | `#1E2A22` 石墨黑绿 | 主标题/大数字 |
| `--text-2` | `#5C6B61` 灰绿 | 副标题/说明 |
| `--text-3` | `#9AA69D` 浅灰 | 占位/禁用 |
| `--line` | `#E6E2D8` | 分隔线、描边 |
| `--danger` | `#C62828` | 错误/撤销（沿用现有） |

> 落地时优先在 `:root` / 主题变量层统一收口，组件只引用 semantic token，不再写死色值。

### 3.2 字号 / 字重 / 间距

- 大数字（积分/碳减排）：`28–32px`，字重 700，单位 `13px` 次级。
- 卡片标题：`16–17px`，600；正文 `14px`，400；说明 `12–13px`，400，`--text-2`。
- 圆角：卡片 `20px`，按钮 `14px`，图标方块 `16px`，药丸胶囊 `999px`。
- 阴影：`0 8px 24px rgba(31,77,51,0.10)` 柔和投影；卡片内边距 `16px`，栅格间距 `12px`。

### 3.3 组件语言

- 数据卡：一张深绿主卡（大数字 + 琥珀药丸标签）+ 一张白卡（数值 + 环形/进度）。
- 功能宫格：圆角方块图标（绿/琥珀配色、微渐变）+ 主标签 + 次级说明。
- 空状态：居中插画/图标 + 一句说明 + 一个主 CTA，不再是纯文字。
- 底部主导航：胶囊式，选中项深绿药丸（首页/回收/商城/我的，按真实路由映射）。
- 按钮：主按钮深绿底白字；次级白底描边；危险操作红。触控高度 ≥44px。

### 3.4 动效方向（待参考稿补充）

- 卡片入场：轻微上浮 + 淡入；数字滚动到位；图标 hover/按压轻微缩放。
- 遵守 `prefers-reduced-motion`，现有全局闸门保留。

## 4. 复刻工作流（每页）

1. 对照基线截图与对应参考稿，确认信息项不丢。
2. 用共享 token 重构样式，先布局后细节。
3. 状态矩阵补齐：加载骨架 / 空 / 错误重试 / 离线。
4. 中文文案收口，清除残留英文占位。
5. 过单测与构建门禁后再分块提交。

## 5. 参考稿清单（持续补充）

| 页面 | 文件 | 状态 |
| --- | --- | --- |
| C 端首页 | `program/home_v1.jpg` | 已生成，作为 C 端 token 基准 |
| C 端登录 | `program/login_v1.png` | 已生成，深绿渐变 + 米白卡片，主/次按钮分层 |
| C 端商城 | `program/mall_v1.jpg` | 已生成；深绿积分卡 + 两列商品卡 + 自提点卡（复刻时去掉手机状态栏） |
| C 端我的影响 | `program/impact_v1.jpg` | 已生成；深绿主卡大数字 + 等价物列表 + 分享海报卡 |
| C 端个人中心 | `program/profile_v1.jpg` | 已生成；头部用户区 + 徽章 + 里程碑 + 四格统计 + 功能入口 |
| C 端运营看板 | `program/dashboard_v1.jpg` | 已生成；连接状态药丸 + 双线趋势图 + 六格指标 + 库存排行 |
| 后台看板 | `admin/dashboard_v1.jpg` | 已生成；深绿侧边栏 + 统计卡 + 排行/概览双栏 + 订单表（复刻时统计卡按基线 8 张：注册用户/兑换商品/活跃积分/兑换订单/总回收量/碳减排/待处理订单/近期订单） |
| C 端积分流水 | `program/points-ledger_v1.jpg` | 已生成；深绿余额卡 + 类型下拉 + 按日分组流水（类型图标/带符号金额/结余/时间）+ 回收展开公式。复刻注意：收入 + 一律绿色、支出 − 红色（稿中邀请 +300 误红）；去重重复文案「兑换 兑换」 |
| C 端排行榜 | `program/leaderboard_v1.jpg` | 已生成；汇总卡 + 双行分段 Tab（个人/团队、积分/减碳）+ 前三名奖牌 + 本人行高亮。复刻注意：顶部汇总卡（参与人数/最高积分）为模型增益项，基线无对应字段，无数据则移除；减碳榜分数单位应为「kg CO₂」 |
| C 端游戏化中心 | `program/gamification_v1.jpg` | 已生成；等级徽章卡 + 进度条 + 连续/加倍双卡 + 徽章墙（点亮/置灰）+ 里程碑。复刻注意：徽章名以真实 badge key（first_recycle/heavy_recycler/top_ten/inviter）为准，稿中「零废弃先锋」为模型拟名 |
| C 端溯源追踪 | `program/trace_v1.jpg` | 已生成；扫描输入 + 产品信息四格 + 生产者认证卡 + 工厂视频卡 + 循环时间线 + 分享/重置按钮。复刻注意：「区块链存证」标签、A+ 等级、工厂视频为模型增益项，以后端真实字段为准取舍 |
| C 端核验员登录 | `program/verifier_v1.jpg` | 已生成；深绿顶部品牌区（叶片循环标识 + 可信·精密·可持续标语）+ 白卡表单 + 琥珀分隔线 + 图标输入框 + 深绿胶囊按钮。复刻注意：忘记密码、密码可见眼睛、底部开通说明为模型增益项，以后端真实字段取舍 |
| C 端附近回收点（有数据态） | `program/map-nearby_v1.jpg` | 已生成；地图卡（绿图钉 + 琥珀中心 + 距离/开放中药丸）+ 点位白卡（回收图标块 + 名称/地址 + 琥珀距离药丸 + 状态药丸 + 导航箭头）。复刻注意：营业时间、已打烊态、导航箭头为模型增益项 |
| C 端附近回收点（空态） | `program/map-nearby-empty_v1.jpg` | 已生成；同色系空态视觉，供真实空态复用 |
| C 端邀请好友 | `program/share_v1.jpg` | 已生成；深绿邀请主卡（号召语 + 邀请码 + 琥珀复制药丸 + 循环叶片线稿）+ 三格统计 + 规则对勾清单 + 四渠道卡片 + 空态 |
| C 端通知设置 | `program/notification-settings_v1.jpg` | 已生成；标题 + 琥珀下划线 + 分组标题 + 白卡开关行（浅绿图标块 + 主色开关）+ 浅绿说明卡 |
| 后台用户管理（表格家族代表） | `admin/users-table_v1.jpg` | 已生成；深绿侧边栏 + 面包屑 + 标题/副标题 + 右对齐筛选行 + 白表格卡（浅绿表头行 + 等级琥珀药丸 + 绿色分页）。复刻注意：操作列「调整积分」为真实字段，稿中省略需保留 |

### 出图排障记录（本轮）
- 画布 react-flow 标签易占满主线程，evaluate/接口 fetch 全超时；此时不要反复绑定卡死标签，回到轻量首页标签同源 `fetch` 读 `/api/v1/canvas/project/detail` 与 `/task/query`。
- detail 节点 `nodeOutput.taskStatus` 会滞后停在 PENDING；以 `/api/v1/canvas/task/query?taskUuid=<taskId>` 的 `data.taskStatus` 为准，图片直链在 `data.taskOutput['0'].mataUrl`（宽高同层）。

## 6. 页面家族与复刻映射（剩余页面按家族复用组件参考）

> 设计语言由共享 token + 家族组件参考承载；同一家族页面复刻时复用同一套卡片/列表/按钮/空状态样式，仅替换信息项。参考稿优先覆盖各家族代表页，再向同族页面铺开。

### C 端家族

| 家族 | 代表页（参考稿） | 同族基线页面 | 复用组件 |
| --- | --- | --- | --- |
| 首页门户 | home_v1 | — | 数据双卡、功能宫格、邀请卡、底部胶囊导航 |
| 登录/授权 | login_v1 | — | 渐变主视觉、主次按钮、协议勾选 |
| 商城/订单 | mall_v1 | exchange-orders（兑换订单卡列表） | 积分卡、商品/订单卡、分类标签、自提点 |
| 个人影响 | impact_v1 | — | 大数字主卡、等价物列表、分享海报卡 |
| 个人中心 | profile_v1 | — | 用户头部、徽章墙、里程碑、四格统计、功能入口 |
| 实时看板 | dashboard_v1 | — | 状态药丸、双线面积图、指标卡、库存排行 |
| 流水/记录列表 | ✅ points-ledger_v1 | exchange-orders、notification、tasks、challenges | 余额/标题卡、筛选器、分组列表项（图标+类型+金额+时间+结余）、空状态 |
| 排行/榜单 | ✅ leaderboard_v1 | team-leaderboard、league、team-detail | 双段 Tab、排名头像行、本人高亮、进度/分数 |
| 游戏化 | ✅ gamification_v1 | planets、certificates、certificate-view | 等级进度条、徽章墙、里程碑、成就解锁 |
| 溯源/证书 | ✅ trace_v1 | certificate-center、certificate-view | 链路时间线、签章/哈希、可溯源信息行 |
| 扫码/核验流程 | ✅ verifier_v1（登录/工作站头部） | verify-scan、verify-stock、verify-report、dpp-scan、ai | 扫描框、状态步骤条、库存/报告卡、确认按钮 |
| 地图/附近 | ✅ map-nearby_v1 / map-nearby-empty_v1 | planets | 地图位、回收点卡片、距离标签 |
| 邀请/分享 | ✅ share_v1 | share-code | 邀请码卡、复制按钮、海报预览 |
| 设置/偏好 | ✅ notification-settings_v1 | notification-center | 开关行、分组设置卡 |

### 后台家族（Element Plus 桌面端）

| 家族 | 代表页（参考稿） | 同族基线页面 | 复用组件 |
| --- | --- | --- | --- |
| 看板仪表盘 | admin/dashboard_v1 | bigscreen | 统计卡、双栏图表、状态点、订单表 |
| 筛选表格列表 | ✅ users-table_v1 | users、orders、exchange-items、recovery-points、team-manage、processing-shop-manage、organization-manage、verify-review、dispatch-list、dispatch-audit、carbon-factors、configs、contest-config、satisfaction、notification-broadcast | 顶部筛选条（搜索+下拉）、数据表格（表头浅绿、行高、状态标签、操作列）、分页 |
| 调度看板 | ⏳ dispatch-board 生成卡在 Playwright 字体检查阶段未出图；复刻复用 dashboard 双栏卡 + users-table 表格样式 + 状态点 | dispatch-list、dispatch-audit | 看板列卡片、状态泳道 |

### 本轮出图状态（2026-12-24）
- 已落盘 18 张：C 端 home/login/mall/impact/profile/dashboard/points-ledger/leaderboard/gamification/trace/verifier/map-nearby(有数据)/map-nearby-empty/share/notification-settings，后台 admin/dashboard、users-table。
- dispatch-board 生成卡在 Playwright 字体路径检查阶段，未出图；其表格/看板样式由 admin/dashboard + users-table 参考稿覆盖，后续可回补。

### 复刻进度（2026-12-24）
- ✅ 设计令牌层：`App.vue` :root 收口 `--su-*` 语义令牌并接管 Vant 主色/文字/危险色；`utils/a11y.js` THEME_TOKENS 同步新色板，a11y 对比度测试通过。
- ✅ C 端 Home：双卡（深绿主卡 + 白卡）、宫格白卡、头像/文字/徽章色全部走 token。
- ✅ C 端 Login：深绿主视觉 + 米白卡片、主按钮/标题/说明走 token。
- ✅ 已按 token 收口（10 个有参考稿页面）：Home、Login、Mall、MyImpact、UserProfile、PointsLedger、Leaderboard、GamificationCenter、Trace、Dashboard。全量 529 例测试通过。
- ✅ 本轮新增整页复刻：VerifierHome（深绿品牌头部 + 白卡表单）、MapNearby（概览地图卡 + 点位白卡，含空态）、ShareCode（邀请主卡 + 统计/规则/渠道卡）、NotificationSettings（分组开关行 + 浅绿说明卡），四语言 i18n 键已补齐。
- ✅ Toast 误用迁移：Vant 4.10 中 `Toast` 为组件对象不可调用，全项目 20 个文件统一改为 `showToast/showSuccessToast/showFailToast/showLoadingToast`，DPPScan 测试桩补齐同名函数。
- ✅ 后台共享层：`PageContainer` 增加 subtitle 并重排标题/副标题/操作行；全局 `styles.css` 追加 EP 卡片/表头/行 hover/输入圆角主题收口；9 个视图的中性灰与旧绿收口到 token，图表/等级/状态色保留。
- ✅ 后台结构标准化：AdminLayout 品牌/顶栏收口到 surface/line token；`ProcessingShopManage`、`CarbonFactorView` 由自定义头部/裸表格迁入 `PageContainer` 标准结构（标题 + actions 槽 + 卡片体）。
- 后台保留自定义头部的视图（多卡大屏/认证页，不套 PageContainer）：`DashboardView`（多统计卡 + 图表 + 订单表）、`BigScreenView`（深色大屏主题，等级/段位色保留）、`SatisfactionView`（NPS/CSAT/CSI 多卡 + 自定义头部，评分段色保留）、`LoginView`（认证卡片）。
- ⏳ 待复刻（无参考稿，复用组件样式与 token 映射表）：AICapture、ExchangeOrders、TeamDetail、DPPScan、VerifyScan、PlanetUnlock、League、TeamLeaderboard、TaskCenter、Challenges、NotificationCenter、CertificateCenter、CertificateView、VerifyStock、VerifyReport 等。
- 后台：admin/dashboard、users-table 已立基准，其余 EP 表格/看板页待按复用样式落地。
- 色值映射（旧 → 新 token）：`#2E7D32/#4CAF50/#66BB6A/#1f7a4d/#2da44e` → `var(--su-primary)`；`#212121/#303133` → `var(--su-text-1)`；`#616161/#757575/#606266` → `var(--su-text-2)`；`#909399` → `var(--su-text-3)`；`#dcdfe6` → `var(--su-line)`；`#f5f5f5/#f7f8fa` → `var(--su-ground)`；`#e8f5e9` → `var(--su-primary-tint)`；琥珀金 `#E0A33C` 仅图标/亮点，不作正文。
- 保留不改的分类/状态/等级色：`#409eff/#67c23a/#e6a23c/#e74c3c/#c0392b/#ee0a24/#ff976a/#f7ba2a/#f5a623/#969799/#c0c4cc` 及各视图 TIER_COLOR / NPS 评分段色。

### 后台登录链路诊断（2026-12-24）

**现象**：后台真实点登录，`POST /api/v1/admin/login` 返回 200、LS 已写入，但路由守卫把 `/dashboard` 弹回 `/login?redirect=/dashboard`。

**根因（已由 7a846fc 修复）**：响应拦截器已 `unwrap(envelope)` 返回内层 data 本体，旧 `request()` 又多取了一层 `resp.data`。登录返回的内层对象是 `{admin_id, role, access_token}`，再取 `.data` 为 `undefined`，于是 `access_token` 落不进 LS，守卫 `isLoggedIn` 读到空令牌判为未登录。契约回归护栏见 `adminEnvelopeContract.test.js`「unwrap 语义」两条用例。

**本轮顺带对齐的 Split-Token 残留缺陷**（后端设计：refresh_token 走 HttpOnly Cookie `pc_rt`，响应体只回 access_token）：
- 后台 axios 实例缺 `withCredentials: true`，跨源 dev 下刷新 Cookie 既不落也不发。
- 旧 `doRefresh` 强依赖 LS 里的 `refresh_token`（后端从不回传），401 时直接抛 `no refresh token` → 清令牌跳登录；改为凭 Cookie 空体 POST `/auth/refresh`，解析解包后的 `{access_token}`，LS 只保留 access_token + admin。
- `api/auth.ts` 类型去掉响应体不存在的 `refresh_token`；`store/auth.js` 登录持久化不再写 `refresh_token`。
- 后端 CORS 白名单补后台 dev 源 `http://localhost:5174`（5173/C 端 3000 原有）。

**待实测验证（被 DB 阻塞）**：本机 MySQL 3306 用 `.env` 的 `plastic_app / AppDev#2026` 登录报 1045 Access denied（root 空密码同样被拒），后端起不来，登录链路未能端到端复测。门禁已离线复验：后台 typecheck 0 错误、vitest 53/53、`vite build` 通过；后端 `go build ./...`、`go vet ./internal/middleware`、`go test ./internal/middleware` 全绿。DB 凭证恢复后需补一次真实登录 + 刷新换发复测。

- 参考稿里的手机状态栏（9:41、信号/电量）属于样机外壳，H5 复刻时去除。
- 基线为空状态的页面，参考稿按理想态补样例数据；真实空态走统一空状态组件（插画/图标 + 说明 + CTA）。
- 全量中文收口，清除残留英文/韩文单位（如 개/단/인/점）。
