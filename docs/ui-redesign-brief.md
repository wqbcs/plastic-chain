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
- ✅ C 端 Home：双卡（深绿主卡 + 白卡）、宫格白卡、头像/文字/徽章色全部走 token；功能宫格图标块（三 tone）+ 深绿邀请卡已按 home_v1 复刻（2026-12-25）。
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

### 数据库恢复与端到端复测（2026-12-24 晚）

**根因**：塑链库真实落在项目内便携目录 `tmp/mysql-data/plastic_chain`（48 表齐全）；系统服务 MySQL84（3306，另一数据目录）不含该库。为绕开中文路径编码问题，整份数据目录 robocopy 到 ASCII 路径 `D:\xinjian\plastic-mysql-data`，选项文件 `D:\xinjian\plastic-mysql.ini`（port 3307，mysqlx=0，utf8mb4，lower_case_table_names=1），用 `--defaults-file` 拉起便携实例（pid 50692）。原 `tmp/mysql-data` 为陈旧原件，运行库以副本为准。

**端到端复测通过**：后端 `DB_PORT=3307` 环境变量启动（godotenv 不覆盖已存在 env）；`GET /health`（根路径，非 `/api/v1/health`）200；`POST /api/v1/admin/login`（`admin / Admin@2026`）200，信封 `{code:0,data:{access_token,admin_id,role}}`，refresh Cookie `pc_rt` 下发；`POST /api/v1/auth/refresh` 凭 Cookie 200 轮换；C 端 `POST /api/v1/auth/wechat-login` 200。CORS 放行 3000/5173/5174/5175 与 admin 域名。

**截图限流坑**：后端 refreshLimiter 按 user_id 计数 burst=3（硬编码安全控制，提交代码里不放宽）。整页 reload 守卫 `bootstrap()` 每次打一次 refresh，几秒内翻页触发 429 → 守卫判未登录弹回。处置：截图脚本走 SPA 内跳转复用内存 access token；进程重启即清空内存限流器。无头 Chromium 默认 `navigator.language=en-US` 覆盖 `zh-CN` 默认值，Playwright context 显式 `locale:'zh-CN'` 后重跑，中文正常。

**基线刷新**：`.screenshots/baseline/program/` 27 张、`admin/` 18 张；旧态备份 `.screenshots/baseline-pre-recovery/`（47 文件）。跑批脚本 `tmp/shots/shoot-live.mjs`（`TARGET=program|admin`，base 走 localhost，dev server 仅绑 `::1`，用 127.0.0.1 会被拒）。

**库内数据量**：users 7、points_transactions 6、challenges 2；商城/订单/团队/回收点/证书/通知/碳因子/问卷/组织/商品/批次等均为空表，绝大多数页面为真实空态。

### 本轮差距盘点（对照既有参考稿，待复刻）

**C 端**
- 首页（宫格图标块 + 邀请卡已落地 2026-12-25）：功能宫格由裸线性绿图标改为带底色圆角方块图标块（primary/accent/neutral 三 tone，配置在 `config/homeCards.js`）；邀请码卡由白 cell 改为深绿渐变整宽卡 + 琥珀票据图标 + 琥珀圆箭头。剩余：顶部固定导航与双卡间距、今日动态空态居中图标 + CTA、底部胶囊主导航、右下无障碍 FAB z-index 待复核。
- AI 回收：当前布局已完好（取景框卡 + 拍照/相册双操作卡，深绿主卡 + 白卡）；扫描线/装饰绿仍有少量硬编码品牌绿，后续 token 收口时一并处理。
- 兑换订单：空态仅一行灰字，无统一空态组件（图标/说明/CTA）。
- 回收挑战（已落地 2026-12-25）：已按 challenges-duck-v1 moodboard 改为左浅绿图标块 + 标题/描述/奖励行（金币+琥珀积分）+ 细进度条 + 右主次按钮；按钮回到卡片内垂直居中。第二、三张数据重复为种子数据问题，非视觉缺陷。
- 任务中心：已对齐 gamification 家族——分组白卡、浅绿图标块、进度条、琥珀奖励/领取按钮齐备；仅剩全局无障碍 FAB 偶压「分享给好友」行右侧，按 IMP 卡复核底部安全距。
- 证书中心（顶部裁切已修复 2026-12-25）：统计卡顶部留白提到 56px，不再被固定导航裁切；已有空态插画（合格），证书卡列表复用 gamification/trace 家族样式，暂不另出 moodboard。
- 异常上报（按钮色已修复 2026-12-25）：提交按钮由 Vant warning 橙改为 primary 深绿；表单仍为 cell-group 标签左置，与登记库存同族，后续可统一升级为标签上置的卡片表单。
- 扫码核验（占位符已修复 2026-12-25）：核验码输入框占位符四语言内原本泄漏英文键 `verification_code`，已改为本地化验码提示；`batch_no` 为真实字段标识，保留在 DPP 批次占位符中。
- 后台用户表：标题重复（面包屑「用户管理」+ 页标题「用户管理」）；段位 BRONZE 为纯文本（参考稿琥珀药丸）；注册时间裸 ISO 时间戳；表格表头浅绿行已对齐参考稿。

**待补新参考稿家族**：AI 识别录入（拍照/相册入口 + 识别结果卡）、任务/挑战进度卡、核验流程页（扫码/上传/报告）、证书中心列表卡、后台调度看板、后台表单/配置页。其余兄弟页复用既有家族参考稿。

- 参考稿里的手机状态栏（9:41、信号/电量）属于样机外壳，H5 复刻时去除。
- 基线为空状态的页面，参考稿按理想态补样例数据；真实空态走统一空状态组件（插画/图标 + 说明 + CTA）。
- 全量中文收口，清除残留英文/韩文单位（如 개/단/인/점）。

### 工程层缺陷修复记录（本轮）

- **原生 `<view>/<text>` 塌缩收口**：项目未在 main.js 全局注册 `view/text`，浏览器按未知内联元素渲染，块级卡片/分组容器宽度塌缩到内容尺寸。已在 `App.vue` 全局样式补 `view{display:block}`、`text{display:inline}`，等价 uni-app 语义；新写页面 HTML 层容器直接用 `div`、内联文本用 `span`（SVG 内部 `<text x=...>` 必须保留）。
- **rpx 残留单位清零**：Vite H5 无 rpx 转换插件，浏览器 CSSOM 丢弃整条 `N rpx` 声明，导致扫描页/核验页/问卷弹层的内边距、按钮高度、图标尺寸塌缩。已把 `frontend-mini-program/src` 下剩余 rpx 按 uni-app 标准（750rpx=375px，1rpx=0.5px）换算为 px；图表组件内联 `height + 'rpx'` 后缀改为 `'px'`。
- **`<image>` 标签替换**：Trace 证书 Logo、DPPScan/核验页 QR 图的 uni-app `<image mode="aspectFit">` 改为 `<img>` + `object-fit:contain`。
- **兑换订单空态**：由一行灰字升级为 `van-empty` 家族空态（图标 + 说明 + 深绿「去兑换好物」CTA，路由 `/mall`）；卡片圆角/阴影/图标块收口到 token，状态药丸与错误提示改用 token 透明度底。
- **扫描/核验页家族化**：DPPScan、VerifyScan、VerifyStock、VerifyReport 卡片圆角 `--su-radius-card`、阴影 `--su-shadow`、按钮高 44px、圆角 `--su-radius-btn`，与 AI 回收页家族一致。
- 门禁基线：C 端 vue-tsc 通过、vitest 58 文件 529 例全绿、vite build 成功。
- **缺迁移导致后台调度汇总 500（已修复 2026-12-25）**：`DispatchTask`、`BatchPassport` 两个模型在仓储/服务层被生产代码落库，却既不在 00001 baseline 清单，也无 00002–00006 迁移；旧库早已把 00001 标记已应用、不会重跑 baseline，便携库上 `dispatch_tasks`/`batch_passports` 缺失，后台碳减排汇总 `SumSavedCarbon` SELECT 时直接 500（board 接口逐点 COUNT 吞错，只表现为空表）。新增 `00007_dispatch_passport_metering.go`，以 AutoMigrate 补齐两表；`metering_events` 归 baseline 地板、不在本迁移重复 AutoMigrate（对既有表再跑 AutoMigrate 会触发 GORM 在 MySQL 上误删唯一索引的 Error 1091）。后端 go vet/build/test 全绿；重启后 `/admin/dispatch/board` 与 `/carbon-summary` 均 code 0。

### 后台 EP 视图收口（2026-12-25 轮）

- **顶栏面包屑**：`AdminLayout.vue` 顶栏由与页内 `PageContainer` 大标题重复的 16px 标题，改为「运营后台 / 当前页」三段小面包屑（`--su-text-3` 根级、`--su-line` 分隔符、`--su-text-2` 当前页 500）；页内大标题保留在内容区。
- **内部工程标签清理**：视图标题移除 `CO-4 / SP-5 / FE-3 / FE-2` 等内部编号与开发备注；赛事配置占位符、核验/审计/碳因子提示条去掉枚举值与配置键（`leaderboard.freeze.*`、`MANUAL_OVERRIDE/ASSIGNED`、`BUILTIN`）。
- **时间格式化**：新增 `utils/format.ts`（`fmtDateTime`/`fmtDate`，RFC3339 → 本地 `YYYY-MM-DD HH:mm`），替换用户/订单/派单/核验/加工坊/看板各表裸 ISO 时间戳。
- **枚举中文标签化**：订单/核验/团队/组织/看板状态与团队/组织类型枚举在表格与下拉内映射中文标签 + `el-tag` 徽章；碳因子来源枚举映射可读名称。
- **中文空态**：6 张缺 `empty-text` 的表格补中文空态，替换 EP 默认英文 `No Data`。
- **错误提示本地化**：新增 `utils/messages.ts`（`localizeMessage`），响应拦截器与信封解包错误统一经映射；errcode 与后台处理器常见英文报错命中中文，未知英文回退通用中文，不再直曝内部英文。
- 门禁基线：后台 vue-tsc 干净、vitest 4 文件 53 例全绿、vite build 成功；提交 `fdb722f` / `821195a` / `9af485b`。
- 保留不改：BigScreen 深色大屏、Satisfaction NPS 段色、TeamManage TIER_COLOR、Dashboard 图表主色。

### C 端组件 token 收口与段位译名（2026-12-25 轮二）

- **主色硬编码收口**：A11yToolbar / A11yPanel / LanguageToggle / LanguageSelector 内 `#2E7D32 / #1b5e20 / #f0f9f4` 改为 `--su-primary / --su-primary-deep / --su-primary-tint`，阴影改 `--su-shadow`，不再在组件内写死品牌绿。提交 `ffbb2f5`。
- **头像兜底可见化**：个人中心未上传头像时，旧样式为白圈 + 白色 user-o 图标（在深绿头部上不可见）；改为 `--su-primary-tint` 底 + `--su-primary` 图标。
- **段位码中文译名抽离复用**：`utils/badgeRules.js` 新增 `tierLabelKey(code)`（BRONZE/SILVER/GOLD → 复用 `trace.badge_*` 四语言键，未知返回 null 由调用方回退原值）；GamificationCenter、MyImpact 等级卡/徽章位不再直出裸 `BRONZE`。补 2 例纯函数单测。提交 `808623a`。
- 门禁基线：C 端 vue-tsc 干净、vitest 58 文件 531 例全绿、vite build 成功。

### 遗留 IMP 卡（非样式，按优先级跟进）

- **`/my-impact` 错误态（已收口 2026-12-25）**：无头浏览器整页落 ErrorBoundary「出错了，请点击重试」。先前猜测为 401 竞态，实测排除——后端 `/carbon-accounts/me/impact` 返回 200 且数据完整，无 pageerror。真实根因：`SharePoster.onMounted → draw()` 直调 `uni.createSelectorQuery()` 且未做运行时守卫，H5 浏览器无 `uni` 全局，抛 ReferenceError，被子组件 `onErrorCaptured` 捕获进错误边界。已在 SharePoster 及同类未守卫的 ActivityHeatmap / RecycleBarChart / TrendChart 统一加 `typeof uni === 'undefined' || !uni.createSelectorQuery` 早退（与 RecyclePieChart / CarbonTrendChart / Dashboard 既有范式一致），H5 画布留空但不崩。遗留：这些小程序 canvas 图表在 H5 浏览器仍无法绘制（见 Dashboard H5 图表初始化缺口），待补原生 DOM canvas 分支。
- **后台双 toast 叠加（已收口）**：拦截器负责后端错误提示，视图层 catch 不再重复 `ElMessage.error('…失败')`，仅保留本地校验 warning 与成功提示；SatisfactionView 死导入已清。
- **后台核验详情对话框（已收口）**：原 raw JSON `<pre>` 改为 `el-descriptions` 标签列表；加工坊分配/推进/成品录入对话框已是表单，无 JSON 泄漏。
- **PageContainer 副标题（已收口，2026-12-25 轮三）**：订单/团队/商品/组织/加工坊/核验/派单/改派/赛事配置 9 个列表页均补实时 `total` 副标题（共 N 笔/支/件/家…），与用户表「共 N 位注册用户」范式一致；提交 `734137b`。回收点为全量数组无分页 total，本轮按 `points.length` 补「共 N 个回收点」副标题。
- **无障碍 FAB 遮挡**：全局 `.a11y-toolbar` 固定 `bottom:80 right:20`，密集列表/统计卡下缘可能被压；按需在页面预留底部安全距，或评估 FAB 折叠态。任务中心 `.task-content` 已补 28px 底部安全距（2026-12-25 轮三）；其余密集页按需复核。
- **待补 AIGC 参考稿**：AI 识别录入家族、任务/挑战进度卡、核验流程页、证书中心列表卡、后台调度看板、后台表单/配置页；动效视频尚未启动（旗舰页优先）。**阻塞（2026-12-25）**：试用团队「12.19体验」积分仅余 1，单次出图约耗 5 积分，暂不可生成；待额度恢复后按 wuli-ai 流程逐族补图与动效视频，在此之前不做凭空臆造的新视觉方向。
- **duck.ai 备用通道（2026-12-25 晚）**：聊天/文本模式可用；图像后端在生成中途会掉线（"已离线/网络连接出现问题·再试一次"），但可在后续轮次自行恢复——本轮恢复后成功产出挑战页锚定 moodboard（program/challenges-duck-v1.jpg，已落地复刻）。注意离线横幅可能与已完成成图并存，取图前先读最后一张 data-URL 图，不要见横幅即判失败；浏览器渲染进程偶发整站卡死，冷却 20–30s 再单次轻探。排障经验已沉淀到 `D:\xinjian\prompt\duckUSE` Skill。
- **后台用户表缺真实碳减排 kg 列**：当前「等级」列绑定的是 `carbon_level`（段位徽章码，已本地化为青铜/白银/黄金）；后端用户列表未联表碳账户，真实人均碳减排 kg（`total_carbon_reduction_kg`）暂未下发。若运营需要按碳减排排序/展示，需后端在 ListAdminFilter 联表碳账户聚合后再补列，属后端缺口，前端不臆造数值。
- **休眠模型未入迁移（待路由落地再补）**：ADR-025 已砍扩展面（scenario / carbon_asset / marketplace / treeproject：`ScenarioActivity`、`UserScenarioProgress`、`ScenarioLeaderboard`、`EnterpriseCarbonAccount`、`CarbonQuotaTransaction`、`CarbonCredit`、`CarbonTrade`、`CarbonFootprintReport`、`TreeProject`、`UserTreePlanting`、`CarbonCreditTransaction`）与纯内存目录（`Planet`、`UserPlanet`、`Task`、`UserTaskProgress`）在生产代码中无落库方，故 00007 未建表；一旦其 handler/仓储重新接线，需同步补对应 goose 迁移，避免重蹈本次缺表 500。
- **Dashboard H5 传输与图表初始化（部分收口 2026-12-25）**：C 端 `/dashboard` 在浏览器 H5 整页落错误态，根因有二：① 默认 WS_URL 写死 `wss://localhost/ws/dashboard`（scheme/host 均错，dev 应连 `ws://localhost:8080/ws/dashboard`）；② `DashboardSocket` 仅封装 `wx.connectSocket`，H5 无全局 wx 时 `connect()` 直接抛 `wx runtime not available`。已修：WS 基址按 `VITE_WS_BASE_URL`（剥离 `/api/v1`）推导，与 Home.vue 通知通道一致；运行时择传输——有 wx 走 `DashboardSocket`，否则走原生 `RealtimeSocket`（同样的重连/心跳回调）。H5 已能进「实时连接中」并渲染 6 指标卡与排行空态。**遗留**：趋势折线图 `initChart` 仍只走 `wx.createSelectorQuery`，H5 浏览器画布不初始化（与 Competition/Recycle/CarbonTrend/Heatmap 等 uni 图表组件共性限制一致），需补浏览器原生 DOM canvas 的 echarts.init 分支，未在 Dashboard 单点破例。
- **TeamDetail 404 降级（已收口 2026-12-25）**：空团队库下访问 `/team-detail/:不存在id`，`GET /teams/:id/members` 返回 404，Promise.all 里成员端点 reject 把整页抛进 ErrorBoundary（「出错了，请点击重试」）。已修：成员端点 404 置 `notFound=true` 并回退空成员列表，其余榜单/目标端点各自 catch 兜底；404 时渲染 `van-empty`「团队不存在或已解散」而非错误边界，非 404 仍上抛走 ErrorBoundary。四语言补 `teamGoal.team_not_found`。
- **CertificateView 错误文案 prop 错配（已收口 2026-12-25）**：`ErrorState` 的文案 prop 名为 `description`，CertificateView 误写成 `:message="error"`，导致真实错误文案被丢弃、恒回退默认「加载失败，请稍后重试」（无证书编号时本应显示「缺少证书编号」）。已改为 `:description="error"`；DPPScan 等其他调用方本就用 description，无此问题。
- **大屏个人榜段位徽章契约缺口**：`GET /admin/bigscreen/snapshot` 的 `personal` 条目（`LeaderboardEntry`）只下发 rank/user_id/nickname/avatar_url/score，**不带 tier**；前端 `BigScreenView.vue` 个人榜原直出 `row.tier`，空值渲染成无文字空徽章框。已加空值守卫（无 tier 显示「—」）避免空框；后端若要展示段位，需在 `LeaderboardEntry` 补段位字段，并注意前端 `tierTag/tierColor` 现用 S/A/B/C/D 团队段位码，而用户段位码为 BRONZE/SILVER/GOLD，两套词表需统一映射。属后端契约 + 词表对齐缺口，前端不臆造徽章。
- **临时钩子（已收口 2026-12-25）**：`frontend-mini-program/src/main.js` 的 `window.__router` DEV 截图钩子已随 `8563567` 删除；全仓库检索（除 `dist` 产物）无任何脚本引用它，删除后小程序 61 files / 576 tests 与 typecheck 复测仍全绿。
- **附近回收点地图（已收口 2026-12-25，决策见 ADR-030）**：`/map-nearby` 此前没有地图（只有渐变卡 + location 图标），无定位时用 (0,0) 兜底把兰州点位算成 1.1 万公里并排首位，且库里无点位导致恒空态。已接 Leaflet + 高德 GCJ-02 瓦片、三级降级定位（失败返回 null，绝不造坐标）、`distance_m` 改可空（前端显示「—」）、`cmd/seedpoints` 幂等播种三条高德实测坐标；后台 `RecoveryPointView` 的 lat/lng 列名对齐后端。真实渲染已核验：8 张高德瓦片加载、3 个 marker、无定位时显示「不显示距离」。**二次修（同日）**：真机反馈「点了没反映」——geolocation 被阻止时 error 回调秒回 null，页面重渲染成同样的提示条，等于零反馈。已把失败原因分成 denied/timeout/unsupported/unavailable 四类各给可行动文案、重试改为按钮转圈 + toast（不再整页 loading 闪屏），并补「在地图上选点」兜底（手动点用琥珀虚线圈与 GPS 蓝点区分，明写不是系统定位）。**遗留**：高德栅格瓦片是无 Key 抓取，正式对外发布前需换自购 Key 的 JS API 或已授权瓦片（ADR-030 后果节）；「有定位→距离排序」仅有单测覆盖，未取真机截图。**三轮修（2026-12-26）**：①「没申请权限」实为 `permissions` 状态 `denied`（浏览器记住拒绝后永不再弹框），改为按 `denied/prompt/granted` 三态分流文案，`127.0.0.1` 与 `localhost` 不同源可作为「重获一次询问」的快捷路；②用高德千舆跑通三点的 15 分钟步行等时圈（1.14 / 1.83 / 0.91 km²，两两不重叠、合计 3.89 km²，两校区走廊 77.8% 在圈外，缺口在龚家湾一带），据此新增 `recovery_points.service_radius_m`（等面积半径 602/763/538 米）、地图「服务圈」可开关图层 + 图例、页面「覆盖洞察」卡片与列表「步行约 N 分钟」估算；③修掉 `L.circle().getBounds()` 在游离圆上抛 `_leaflet_pos` 的整页错误态，改为纯球面 `ringBounds()`，并在每次改视野/销毁前 `map.stop()`。门禁：C 端 63 文件 618 例全绿、vue-tsc 干净、i18n 0 缺键（1061 键）。**四轮修（2026-12-26 晚）**：复核 PRD 认定服务圈/覆盖洞察属运营口径，C 端默认态已越界——两项合并到一个默认关闭的「运营视角」开关（卡内首行标明「不影响正常投放」），同时补齐 PRD 4.2 线框原该有的三件事：徽标「最近：点名 · 距离」、卡片「库存 现存/日处理能力」、[去投放]（带点位坐标进 `/ai`，以该坐标为 `origin` 让派单落回本点，不引入 `recovery_point_id`）。门禁：63 文件 636 例全绿、vue-tsc 干净、i18n 1069 键 0 缺键。

### C 端全路由复核（2026-12-25 轮四）

- **全量 32 条路由无头截图复核**：按 `router/index.js` 清单逐页 Playwright 截图（390×844 @2x），覆盖 Home / AI 回收 / 商城 / 兑换订单 / 邀请分享 / 溯源 / 排行榜 / 挑战 / 团队榜 / 团队详情 / 游戏化 / 星球解锁 / 证书中心 / 证书详情 / 附近回收点 / 跨校联赛 / Dashboard / 通知中心 / 通知设置 / 核验员工作台 / 扫码核验 / 登记库存 / 异常上报 / 积分流水 / 个人主页 / DPP 扫码 / 我的影响 / 任务中心。除已收口的五处外，**无页面再落 ErrorBoundary**，空态/分组/标签/按钮均正常渲染。
- **次要观察（未改动，记录在案）**：
  - 兑换订单空态：深绿「去兑换好物」CTA 与上方灰字「暂无兑换订单」间距偏紧，按钮贴在文案下缘，后续可给空态卡片补纵向间距。
  - 无头截图中部分 Vant 图标字形显示为占位方块（AI 回收页操作卡图标块、页脚 label-o）；图标 CSS 内 `label-o` 等类名在 Vant 字体表中存在，疑为无头环境下图标字体（base64/远端 woff）加载问题，真实浏览器待复核，非本轮新引入缺陷。
- 门禁基线：C 端 vue-tsc 干净、vitest 58 文件 531 例全绿、vite build 成功（30.12s）；后台 vue-tsc 干净、vitest 4 文件 53 例全绿、vite build 成功（1m24s）。

### i18n 残留硬编码收口（2026-12-25 轮五，§3.5 复核）

- **问题**：按 dev-workflows §3.5 清单复扫 C 端 `.vue`（剥离注释后逐行查 CJK），定位到四处绕过 i18n 的渲染态硬编码中文：
  - 语言选择器切换成功提示 `已切换至 {name}` 写死在 `LanguageSelector.vue`，en/ja/ko 下仍弹中文；
  - 挑战 / 游戏化中心 / 我的影响三页导航栏 `left-text="返回"` 写死；
  - `LazyLoad.vue` 图片占位 `加载中...` 写死。
- **已收口**：新增 `profile.language_switched`（zh-CN/en-US/ja-JP/ko-KR 四语言，`{name}` 插值）；导航返回统一绑 `common.back`；占位改 `common.loading`。其余 `.vue` 经剥离注释复扫无渲染态中文。
- **遗留（不动契约）**：`VerifyScan.vue` 拒绝回调 `rejectOrder(code, '核验员拒绝')` 的 reason 为后端留存审计字段，当前后台核验审核表不回显该理由；前端未做理由选项本地化。待后端若在审核详情展示理由时，再走「稳定理由码 + 前端词表」方案。
- 门禁基线：C 端 vue-tsc 干净、vitest 58 文件 531 例全绿、vite build 成功（33.12s）。

### 后台分页接线复核（2026-12-25 轮六，§3.6）

- 复核 10 个后台 `el-pagination`：7 个走 `v-model:current-page`（页码由 v-model 回写，`@current-change="load"` 安全）；3 个单向 `:current-page`（DispatchAudit / DispatchList / ProcessingShop）均有 `onPageChange(p)` 先写 `page.value` 再 `load()`，无受控分页只读旧闭包页码的 stale-closure 缺陷。
- C 端渲染器无硬编码 `slice(0, N)` 导航切片；命中的均为哈希 / 昵称首字符截断，非分页切片。本轮未发现需改动的列表边界缺陷。

### feed 动态流后端中文预合成收口（2026-12-25 轮七，§3.5 / §3.10）

- **问题**：`GET /feed/recent` 后端在 `recentActivities` 里预合成中文 `action`（"投放了PET 塑料瓶" / "兑换了…"）与 `time_ago`（"3分钟前"），`HomeFeed.vue` 直接渲染 `a.action` / `a.time_ago`；en/ja/ko 环境下动态行仍泄漏中文。属 §3.5「渲染串绕过 i18n」在后端预合成侧的同类缺陷。
- **已收口（结构化契约，非后端改译）**：后端只回事实字段——`kind`（`recycle` / `exchange`）、`material_type`（原始材质码）、`item_name`（查不到为空串）、`anonymous`、`acted_at`（RFC3339）；前端 `HomeFeed` 按当前语言走 `t()` 合成动词 + 材质译名 + 相对时间。未知材质码回退原始码（不臆造译名），空商品名回退默认词。四语言补 `feed.action_recycle/action_exchange/exchange_default/material/*` 与相对时间桶词条。
- **归属复核结论（无 IDOR）**：兑换订单 `ConfirmPickup` / `CancelOrder` 均在条件更新 WHERE 带 `user_id`（`CompletePendingForUser` / `CancelPendingForUser`），跨账号或不存在订单回 404（不泄露存在性）；取消回补积分 / 库存 / 写 RETURN 流水与状态迁移同事务，任一步失败整笔回滚。本轮未发现归属或事务一致性缺陷。
- **门禁基线**：后端 `go vet` / `go build` / `go test ./...` 0 FAIL；C 端 vue-tsc 干净、vitest 58 文件 532 例全绿、vite build 成功。

### 回收下单重量下限守卫（2026-12-25 轮八，§3.3 输入校验 / §3.10 服务边界）

- **问题**：`RecyclingOrderCreateRequest` 模型契约已声明 `WeightKg` 绑定 `gt=0`，但 `SubmitOrder` handler 绑定的是本地匿名结构体，`EstWeightKg` 只写 `binding:"required"`，`gt=0` 标签从未被 gin 校验生效；服务边界也未兜底。于是零 / 负重量可落进 PENDING 订单，污染碳分、派单容量与待领估算。PreviewOrder 同资源已绑 `gt=0`，两个入口口径不一致。
- **已收口（双层守卫，最小改动）**：handler 本地结构体补 `gt=0`（早期 400 拦截）；service `SubmitOrder` 在用户校验后补 `WeightKg <= 0 → ErrInvalidParam` 兜底（绕过绑定也守得住），handler 把 `ErrInvalidParam` 映射为 400（不再落 500）。材质码沿用既有 OTHER 回退，本轮不新增白名单拒绝。
- **测试**：service 层补 0 / -1 / -0.5 三例 `ErrInvalidParam` 且不持久化订单；handler 层补非正重量绑定 400、`ErrInvalidParam` → 400 两例。
- **遗留观察（未改动）**：M 端 `RegisterStock` / `IncrementStockKg` 未限重量下限，属核验员对账操作的库存调整，非 C 端自服务；后续若放开给运营自助，再补非负校验。
- **门禁基线**：后端 `go vet` / `go build` / `go test ./...` 0 FAIL（48 包）；本轮未改前端，C 端 / 后台门禁不复跑。

### 兑换下单与通知归属复核（2026-12-25 轮九，§3.3 / §3.8）

- **兑换下单（CreateOrder）无缺陷**：数量 `min=1` 绑定；服务端计价 `单价 × 数量`，`total<=0` 拒绝；扣积分 `DeductPoints` 条件更新 `points_balance >= total`、扣库存 `DecrementStock` 条件更新 `stock_quantity >= quantity`，均为原子条件 UPDATE（非读—算—写），任一失败整笔事务回滚；积分不足 / 库存不足分别回 409。自提点按 supply_type 判定，传点位必校验存在且 ACTIVE。
- **通知已读归属无缺陷**：`MarkRead` 仓储条件 `id = ? AND user_id = ?`，跨账号影响 0 行（已有归属测试覆盖）；`MarkAllRead` / 未读数 / 列表均按 user_id 过滤。归属失败静默 0 行、不回显存在性，符合最小泄露。
- 本轮未发现需改动的真实缺陷，无代码提交；后端全量测试仍 48 包 0 FAIL。

### 邀请奖励链路复核（2026-12-25 轮十，§3.3 / §3.8 / 并发一致性）

- **发现并修复三处一致性缺陷**（`f2df5b7`）：
  1. **奖励非单事务**：关系翻牌、余额加分、流水写库原为三次独立写入，流水写失败后会留下「余额已加但无流水」或「关系已翻但未加分」的半截状态。现已收敛到一个 `db.Transaction`，三者同提交。
  2. **并发双发守卫不闭环**：`MarkRewarded` 原为普通 UPDATE 且未回传 RowsAffected，服务端忽略受影响行数；两个并发首单回调都读到 PENDING 时，第二个也会再加分。改为 `MarkRewardedTx` 条件更新 `status='PENDING'` 并回传 RowsAffected，0 行即按已奖励 no-op 处理。
  3. **余额先读后写（读—算—写丢失更新）**：原先 `FindByID` 取余额、本地 `+50` 再写回标量，并发扣减/入账会覆盖对方写入。改为复用 `CreditPoints` 的原子表达式 `points_balance + ?`，事务内再 `BalanceTx` 回读流水余额。
- 自邀请防护、绑定幂等、`invitee_id` 唯一索引、未绑定 no-op、已奖励幂等等既有行为复核通过，测试未改断言口径。
- 遗留观察（未放开自助运营，暂不补）：M 端库存调整 `IncrementStockKg`/`AdjustStockKg` 未限非负；并发重复 `BindInvite` 在唯一索引下第二笔会抛 DB 错误而非幂等 no-op，窄边界，未在本轮扩大范围。
- **测试环境注意**：跑 `go test` 前不要导出 `DB_PORT=3307`——`internal/config` 的 `TestLoad_Success` 断言默认端口 3306，部署用的 env 覆盖泄漏进测试进程会误判失败；后端测试在干净 env 下复跑即通过。
