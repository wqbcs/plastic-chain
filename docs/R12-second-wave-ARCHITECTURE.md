# 塑链 · R12 第二波（增长 + 游戏化 + 地图 + 赛事）系统架构设计 + 任务分解

> 文档类型：架构设计 + 任务分解（SOP 架构阶段产出，不含实现代码）
> 架构师：高见远（Gao）· 角色 software-architect
> 输入：`docs/R12-second-wave-PRD.md`（许清楚）、`docs/R12-first-wave-ARCHITECTURE.md`、`docs/R11-team-leaderboard-ARCHITECTURE.md`、`docs/R12-improvement-research.md` §4、既有后端代码（已逐文件核实）
> 关联迭代：R12 第二波（8 项：FE-8 / UX-3 / UX-2 / CO-1 / SP-3 / SP-5 / OP-3 / CO-2）
> 技术栈（硬约束，沿用不变）：Go/Gin/GORM/MySQL（测试 `github.com/glebarez/sqlite`，**后端零新增依赖**）· C 端小程序（Vue3+Vant4+Pinia）· 管理后台（Vue3+Element Plus+Pinia，前端可用依赖仅 `echarts`，**禁止 AGPL/GPL**）· Python FastAPI+YOLOv8 AI（本波不改）
> 红线（用户）：**禁止重复造轮子**——必须在 R11 聚合 SQL 单一真源、R11 `BadgeService`、第一波 `ws.Hub`/`NotificationService`/`bigscreen_service`/`RecyclingService.VerifyOrder` 之上增量。

---

## §0 决策裁决表（Q1–Q5，本波拍板）

> 以下结论为**最终裁决**，工程实现以本表为准。Q1–Q5 的推荐方案（PRD §5）全部采纳，理由见下表。

| # | 问题 | **裁决结论** | 理由 | 影响文件 / 端 |
|---|------|--------------|------|----------------|
| **Q1** | `Organization` 与 `Team` 从属 + 旧数据迁移 | **`organization_id` 可空 + 兼容未归属**：`Team` 加 `organization_id *uint64`（可空，默认 NULL）；现有 CLASS/DORM/FREE 团队保持 NULL → 归入「未分组」视图；运营在 SP-5 按场景批量绑定组织；**不做全量强制迁移**，新建团队可选填。 | ① 可空外键零迁移风险，旧数据开箱即用；② 联赛榜对 NULL 组织单独归桶（`OrgID=-1`「未分组」），逻辑简单；③ 符合「不重复造轮子 + 不破坏既有」原则；④ `Team.Type=ORG` 已是 R11 预留值，本波正式启用。 | `model/team.go`【改】、`model/organization.go`【新】、`team_service.go`【改】、`team_repository.go`【改】 |
| **Q2** | 地图 SDK 引入与合规 | **小程序原生 `wx.getLocation` + `wx.openLocation` 调起腾讯地图 App/原生地图，零额外 SDK**：地图渲染用原生组件/自绘 marker，导航用 `wx.openLocation`；「前端依赖仅 echarts」指 npm 依赖，原生 API 不冲突；腾讯地图小程序插件列入备选（需类目资质 + 域名白名单，本波不引入）。 | ① 合规最简、零新增 npm 依赖（守住红线）；② 仅 UX-2/CO-1 前端使用，不触后端；③ 弱网降级为列表 + 地址复制，体验有兜底。 | `frontend-mini-program/`（MapNearby.vue / api/map.js）；后端仅新增 `/recovery-points/near` 距离计算（Go 端 haversine）。 |
| **Q3** | 游戏化事件总线 + streak 存储 + 时区 | **进程内事件总线（`Emit` → 内存规则匹配 → 写库/广播）+ streak 落 `User.StreakDays`/`User.StreakLastDate` 单表 O(1) + 服务器时区（UTC+8）自然日**。不建独立事件表/队列；不引 Redis。 | ① 进程内 + 配置驱动零新依赖（对齐 R11 「无新依赖」）；② streak 单表避免 JOIN，O(1) 读写；③ 服务器时区防客户端篡改；④ 复用 `ws.Hub` 推送，FE-8 与 OP-3 解耦。 | `service/gamification_service.go`【新】、`model/models.go`【改 User】 |
| **Q4** | 每日首投倍数 / 连续 N 天是否可配置 | **全部走 SysConfig 热配置**：`gamification.daily_bonus_multiplier`（默认 2）、`gamification.streak_threshold_days`（默认 7）、`gamification.milestone.carbon_kg`（里程碑阈值 JSON）、等级阈值复用 `CarbonAccount.badge_level`。运营可调不发版。 | 对齐 R11 「配置驱动」原则；倍数/阈值写死会丧失运营弹性，热配置零成本。 | `service/gamification_service.go`（读 `sysConfigRepo`）、`sys_config_repository.go`（复用） |
| **Q5** | 联赛榜聚合性能 | **在 R11 聚合 SQL 单一真源上扩展**：`TeamAggRows` 增 `organization_id` 维度 + 组织级 `GROUP BY`（`OrgAggRows`），复用 Tier/metric/确定性排序 + 进程内 stale-cache（缓存 key 带 org 维度）；**不新建聚合链**。 | ① 双真源会导致口径不一致；② 复用 stale-cache 与 `JoinByInviteCode`/`InvalidateLeaderboards`，改动最小；③ R11 `TeamAggRow` 已声明为「单一真源」，本波在其上扩展最稳。 | `team_repository.go`【改 OrgAggRows】、`team_service.go`【改 GetLeagueLeaderboard + 缓存 key】 |

---

## §1 实现方案 + 框架选型

### 1.1 框架选型（沿用既有栈，新增依赖 = 0）

| 层 | 选型 | 新增依赖 | 许可证 | 说明 |
|----|------|----------|--------|------|
| 后端游戏化 | 进程内事件总线（Go channel/同步分发）+ 规则结构体 + SysConfig | **0** | — | 零新依赖 |
| 后端就近 | Go 端 haversine（避免 SQL 函数，保 DB 可移植） | **0** | — | 复用 `RecoveryPointRepo.ListActive()` |
| 后端联赛 | 扩展 R11 聚合 SQL + 进程内 stale-cache（key 带 org） | **0** | — | 复用 `teamCache` |
| C 端地图 | 原生 `wx.getLocation`/`wx.openLocation` | **0（npm）** | — | 不引地图 SDK（Q2） |
| C 端动画 | Vant 组件 + CSS3 transition/keyframes | **0** | MIT | OP-3 不引动画库 |
| 后台可视化 | `echarts`（第一波已引入） | **0（本波）** | Apache-2.0 | SP-5 大屏复用 first-wave 大屏 |

> **结论**：后端零新增第三方依赖；前端零新增 npm 依赖。AGPL/GPL 项目一律「思路借鉴、源码不依赖」（延续第一波红线）。

### 1.2 模块划分

**后端（Go，增量）**
- `model`：`User` 加 `StreakDays`/`StreakLastDate`；`Team` 加 `OrganizationID`；新增 `Organization`、`ContestTemplate`、`ContestTemplateOrg`；`ExchangeItem` 加 `CategoryL2`。
- `repository`：新增 `organization_repository`、`contest_template_repository`；`team_repository` 增 `OrgAggRows`/`ListByOrganization`；`exchange_item_repository` 增 `category_l2` 过滤；`recovery_point_repository` 复用 `ListActive`。
- `service`：新增 `gamification_service`（FE-8 事件总线 + 规则引擎 + streak + 每日加倍 + 等级/里程碑）、`location_service`（CO-1/UX-2 就近）；`team_service` 增 `GetLeagueLeaderboard` + org 维度缓存；`recycling_service` 在 `VerifyOrder` 落库后挂接 `GamificationService.OnRecycleVerified`；`badge_service` 不改动（streak 徽章由 gamification 合并）。
- `handler`：新增 `gamification_handler`（中心页）、`league_handler`、`map_handler`（`/recovery-points/near`）、`organization_handler`、`contest_handler`；`mall_handler.ListItems` 增 `category_l2`；`app/app.go` 接线新服务与路由。
- `cmd/server/main.go`：`AutoMigrate` 追加 `Organization`/`ContestTemplate`/`ContestTemplateOrg`（列级增量由 GORM 自动完成）。

**前端 C 端（Vue3+Vant，增量）**
- FE-8：`GamificationCenter.vue` + `store/gamification.js` + `api/gamification.js`；
- CO-1/UX-2：`MapNearby.vue` + `api/map.js` + `AICapture.vue`【改】预选最近点；
- SP-3：`League.vue` + `api/league.js`；
- OP-3：`components/GameFx.vue`（烟花/徽章微光/位移动画）+ `utils/ws.js`【改】订阅 `game_event`；
- `router/index.js`【改】新增路由。

**前端后台（Vue3+Element Plus，增量）**
- SP-5：`views/ContestConfig.vue` + `api/contest.js`；
- SP-3：`views/OrganizationManage.vue` + `api/organization.js`；
- CO-2：`views/ExchangeItemView.vue`【改】二级类目 `el-cascader` + `api/mall.js`【改】；
- `router/index.js`【改】新增路由与菜单。

### 1.3 工程化难点与对策

| 难点 | 对策（已核实代码可行） |
|------|------------------------|
| **DB 可移植**（禁 GREATEST/NOW()/窗口函数） | ① 就近距离用 **Go 端 haversine**（读活跃点全量后在内存排序），不写 SQL 距离函数；② 库存 clamp 沿用既有 `AdjustStockKg` 的 read-modify-write 模式；③ 积分加倍用「先记基础分 + 补发 `DAILY_BONUS` 差额」，不依赖 `ON CONFLICT`（`SysConfig.config_key` 才有 uniqueIndex，仅 `SetSeason` 用）。 |
| **游戏化事件总线零依赖** | `Emit` 同步分发到内存规则表（数组），每条规则 `(EventType, Match, Apply)`；结算后写 `PointsTransaction`/`User.streak` 并 `ws.Hub.PublishToUser` 广播 `game_event`。无 goroutine 池、无消息队列。 |
| **streak 跨日计算** | `User.StreakLastDate` 存 UTC+8 自然日字符串 `"2006-01-02"`；`OnRecycleVerified` 读旧值：≠今日→首投日（昨日则 `streak_days+1`，否则重置 1）且发加倍；=今日→当日后续，不重复计数。断签自动归零。 |
| **联赛聚合扩展（Q5）** | `OrgAggRows` 复用 `buildAggQuery` 的 JOIN/score 逻辑，仅把 `GROUP BY` 换成 `organization_id`（NULL 归桶 `-1`）；`GetLeagueLeaderboard` 在 `teamCache` 中以 `league:<scope>:<metric>` / `orgteam:<orgID>:<scope>:<metric>` 为 key 缓存，沿用 5min TTL + `InvalidateLeaderboards` 失效。 |
| **动画与业务解耦（OP-3）** | FE-8 只负责产生 `game_event`（points_credited/badge_unlocked/level_up/rank_up）；C 端 `utils/ws.js` 收到后在 `GameFx.vue` 渲染，时长 300–500ms，可降级关闭。 |
| **SP-5 一键大屏（零新大屏代码）** | 模板「生成大屏」= 写入 `leaderboard.freeze.enabled=true` + `.label=模板名` + `.at=赛季结束`，直接复用 first-wave `bigscreen_service` 封榜 memoize；大屏端无需改动。 |

---

## §2 文件列表及相对路径

> 图例：**【新】** 新增文件；**【改】** 修改既有文件。模型迁移由 GORM AutoMigrate 自动完成，无需手写 migration。

### 2.1 后端 Go

| 文件 | 状态 | 说明 |
|------|------|------|
| `backend/internal/model/organization.go` | 【新】 | `Organization`（组织）、`ContestTemplate`（赛事模板）、`ContestTemplateOrg`（模板↔组织多对多） |
| `backend/internal/model/team.go` | 【改】 | `Team` 增 `OrganizationID *uint64`（可空外键，Q1） |
| `backend/internal/model/models.go` | 【改】 | `User` 增 `StreakDays int` / `StreakLastDate *string`；`ExchangeItem` 增 `CategoryL2 string` |
| `backend/internal/repository/organization_repository.go` | 【新】 | `Organization` CRUD + `ListAdminFilter`（复用 `Apply`）+ `ListByIDs` |
| `backend/internal/repository/contest_template_repository.go` | 【新】 | 模板 CRUD + `BindOrgs`/`ListOrgs`/`ListActive`（C 端活跃列表）+ `GetWithOrgs` |
| `backend/internal/repository/team_repository.go` | 【改】 | 增 `OrgAggRows`（组织级 `GROUP BY organization_id`）、`TeamAggRows`/`AggregateForTeams` 增 `organization_id` 列与 `WHERE organization_id=?`、`ListByOrganization(orgID)` |
| `backend/internal/repository/exchange_item_repository.go` | 【改】 | `ListActive(page,pageSize,category,categoryL2,keyword)` 过滤二级类目；`ListAdminFilter` 增 `category_l2` |
| `backend/internal/repository/recovery_point_repository.go` | 【改】（轻） | 复用 `ListActive()`；新增 `ListActiveLight()` 仅取地图所需字段（可选，性能） |
| `backend/internal/service/gamification_service.go` | 【新】 | `GamificationService`：事件总线 `Emit`/`OnRecycleVerified`/`ListForUser`/`RegisterRule`；规则引擎；streak + 每日加倍 + 等级/里程碑；读 SysConfig |
| `backend/internal/service/location_service.go` | 【新】 | `LocationService.Nearest(lat,lng,limit)` + `HaversineKm`（Go 端计算，DB 可移植） |
| `backend/internal/service/team_service.go` | 【改】 | 增 `GetLeagueLeaderboard(orgID,scope,metric,limit,force)`；缓存 key 带 org 维度；`invalidateAll` 覆盖 league/orgteam 前缀 |
| `backend/internal/service/recycling_service.go` | 【改】 | `VerifyOrder` 落库后调用 `gamificationSvc.OnRecycleVerified(...)`（保持基础分发放不变） |
| `backend/internal/handler/gamification_handler.go` | 【新】 | `GET /gamification/center`（FE-8 中心）、`GET /gamification/achievements`（成就动态） |
| `backend/internal/handler/league_handler.go` | 【新】 | `GET /leaderboard/league?organization_id=&scope=&metric=&limit=` |
| `backend/internal/handler/map_handler.go` | 【新】 | `GET /recovery-points/near?lat=&lng=&limit=` |
| `backend/internal/handler/organization_handler.go` | 【新】 | C 端 `GET /organizations/mine`；后台 `GET/POST/PUT/DELETE /admin/organizations` |
| `backend/internal/handler/contest_handler.go` | 【新】 | C 端 `GET /contest-templates`（活跃）；后台 `GET/POST/PUT/DELETE /admin/contest-templates` + `POST /:id/generate-bigscreen` + `POST /:id/clone` |
| `backend/internal/handler/mall_handler.go` | 【改】 | `ListItems` 读 `category_l2` 并调用新过滤方法 |
| `backend/internal/app/app.go` | 【改】 | 装配 orgRepo/contestRepo/gamificationSvc/locationSvc/leagueHandler/...；注册新路由 |
| `backend/cmd/server/main.go` | 【改】 | `AutoMigrate` 追加 `&model.Organization{}`/`&model.ContestTemplate{}`/`&model.ContestTemplateOrg{}` |
| `backend/pkg/errcode/errcode.go` | 【改】 | 增 `ErrOrgNotFound`/`ErrContestNotFound`/`ErrContestOrgTaken`（可选） |

### 2.2 前端 C 端 `frontend-mini-program/`

| 文件 | 状态 | 说明 |
|------|------|------|
| `src/pages/GamificationCenter.vue` | 【新】 | FE-8 中心：等级卡 + 连续天数 +「今日已加倍」+ 徽章墙 + 里程碑 + 成就动态 |
| `src/pages/MapNearby.vue` | 【新】 | CO-1 地图 marker + 距离/状态/容量 + 导航（`wx.openLocation`）+ 弱网降级列表 |
| `src/pages/League.vue` | 【新】 | SP-3 联赛榜：组织 Top + 钻取团队榜 + scope 下拉 |
| `src/components/GameFx.vue` | 【新】 | OP-3 动画层：积分烟花 / 徽章微光 / 榜单位移动画（Vant+CSS3，300–500ms，可降级） |
| `src/api/gamification.js` | 【新】 | `getCenter()` / `getAchievements()` |
| `src/api/map.js` | 【新】 | `getNearby(lat,lng,limit)` / `openNavigation(point)` |
| `src/api/league.js` | 【新】 | `getLeague(orgID,scope,metric,limit)` |
| `src/store/gamification.js` | 【新】 | 中心数据 + `game_event` 订阅驱动 GameFx |
| `src/pages/AICapture.vue` | 【改】 | UX-2：进入流程按定位预选最近点置顶（复用 `api/map.getNearby`） |
| `src/store/index.js` | 【改】 | 持久化预选 `recovery_point_id` |
| `src/utils/ws.js` | 【改】 | 处理 `type=game_event` → 触发 `GameFx` |
| `src/router/index.js` | 【改】 | 新增 `gamification`/`map-nearby`/`league` 路由 |

### 2.3 前端管理后台 `frontend-mini-component/`

| 文件 | 状态 | 说明 |
|------|------|------|
| `src/views/ContestConfig.vue` | 【新】 | SP-5 赛事配置中心：列表 + 新建/编辑 dialog（场景/metric/参赛组织多选/赛季/奖励/证书引用）+ 生成大屏 + 克隆 |
| `src/views/OrganizationManage.vue` | 【新】 | SP-3 组织管理：表格 + 新建/编辑 + 绑定团队 |
| `src/views/ExchangeItemView.vue` | 【改】 | CO-2 商品表单 `category` 改 `el-cascader`（一级+二级）；列表增二级类目筛选 |
| `src/api/contest.js` | 【新】 | 模板 CRUD + generate-bigscreen + clone + 活跃列表 |
| `src/api/organization.js` | 【新】 | 组织 CRUD + 我的组织 |
| `src/api/mall.js` | 【改】 | 商品列表/表单增 `category_l2` 参数 |
| `src/router/index.js` | 【改】 | 新增 `/contest-config`/`/organization-manage` 路由 + 菜单项 |

### 2.4 测试

| 文件 | 状态 | 说明 |
|------|------|------|
| `backend/internal/service/gamification_service_test.go` | 【新】 | Emit 规则命中、每日加倍首投/续投、streak 续算/断签、等级/里程碑、徽章合并 |
| `backend/internal/service/location_service_test.go` | 【新】 | haversine 精度 + 排序 + limit |
| `backend/internal/repository/organization_repository_test.go` | 【新】 | CRUD + 多对多绑定（sqlite 内存） |
| `backend/internal/repository/contest_template_repository_test.go` | 【新】 | 模板 CRUD + `ListActive` + 组织绑定 |
| `backend/internal/repository/team_repository_test.go` | 【改】 | `OrgAggRows` 聚合 + `organization_id` 过滤 + NULL 归桶 |
| `backend/internal/contract/contract_test.go` | 【改】 | 新端点契约断言（信封 + 字段） |
| `backend/internal/service/r12_qa_test.go` | 【改】 | 扩展第二波端到端 QA |

### 2.5 文档 / 图（本波产出）

| 文件 | 状态 |
|------|------|
| `docs/R12-second-wave-ARCHITECTURE.md` | 【新】（本文件） |
| `docs/R12-second-wave-class-diagram.mermaid` | 【新】 |
| `docs/R12-second-wave-sequence-diagram.mermaid` | 【新】 |

---

## §3 数据结构与接口

### 3.1 Mermaid 类图

完整图见 `docs/R12-second-wave-class-diagram.mermaid`，要点：
- `User`：新增 `StreakDays int` / `StreakLastDate *string`（UTC+8 自然日）。
- `Team`：新增 `OrganizationID *uint64`（可空）。
- `Organization`【新】、`ContestTemplate`【新】、`ContestTemplateOrg`【新】（模板↔组织多对多）。
- `ExchangeItem`：新增 `CategoryL2 string`（二级类目）。
- `GamificationService`【新】：`Emit`/`OnRecycleVerified`/`ListForUser`/`RegisterRule`，依赖 `UserRepo`/`CarbonAccount`/`PointsRepo`/`BadgeService`/`NotificationService`/`ws.Hub`。
- `LocationService`【新】：`Nearest` + `HaversineKm`，复用 `RecoveryPointRepo.ListActive`。
- `TeamService`【改】：新增 `GetLeagueLeaderboard`，复用 `OrgAggRows`/`OrgLeaderboardEntry`。

### 3.2 关键模型定义（Go 片段，仅示意字段 + GORM tag）

```go
// === model/team.go（增量）===
type Team struct {
    // ...既有字段保持不变...
    OrganizationID *uint64 `gorm:"column:organization_id;type:bigint unsigned;index" json:"organization_id"` // Q1 可空
}

// === model/models.go（User 增量）===
type User struct {
    // ...既有字段保持不变...
    StreakDays     int     `gorm:"column:streak_days;type:int;not null;default:0" json:"streak_days"`
    StreakLastDate *string `gorm:"column:streak_last_date;type:varchar(10)" json:"streak_last_date"` // "2006-01-02" UTC+8
}

// === model/models.go（ExchangeItem 增量）===
type ExchangeItem struct {
    // ...既有字段保持不变...
    CategoryL2 string `gorm:"column:category_l2;type:varchar(32);default:''" json:"category_l2"` // 二级类目（CO-2）
}

// === model/organization.go（新文件，同 package model）===
package model

import "time"

// Organization 组织实体（school/org/enterprise/社区/政府），支撑 SP-3 联赛层级。
type Organization struct {
    ID     uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    Name   string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
    Type   string    `gorm:"column:type;type:varchar(16);not null;default:'SCHOOL'" json:"type"` // SCHOOL/ORG/ENTERPRISE/COMMUNITY/GOVERNMENT
    Status string    `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"` // ACTIVE/INACTIVE
    CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
    UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}
func (Organization) TableName() string { return "organizations" }

// ContestTemplate 赛事模板（SP-5 配置中心）。赛季窗存本行（多模板并存，不复用全局 team:season）。
type ContestTemplate struct {
    ID              uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    Name            string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
    Scene           string    `gorm:"column:scene;type:varchar(32);not null" json:"scene"` // CAMPUS_CARBON/CLASS_DORM/ENTERPRISE_ESG/GOV_CARBON
    Metric          string    `gorm:"column:metric;type:varchar(16);not null;default:'carbon'" json:"metric"` // points/carbon
    SeasonStart     time.Time `gorm:"column:season_start;not null" json:"season_start"`
    SeasonEnd       time.Time `gorm:"column:season_end;not null" json:"season_end"`
    RewardPoints    int       `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
    RewardType      string    `gorm:"column:reward_type;type:varchar(16);default:'POINTS'" json:"reward_type"` // POINTS/PRODUCT
    CertificateRef  string    `gorm:"column:certificate_ref;type:varchar(128);default:''" json:"certificate_ref"` // 复用 SP-2 证书导出引用
    Status          string    `gorm:"column:status;type:varchar(16);not null;default:'DRAFT'" json:"status"` // DRAFT/ACTIVE
    CreatedAt       time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
    UpdatedAt       time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}
func (ContestTemplate) TableName() string { return "contest_templates" }

// ContestTemplateOrg 模板↔组织多对多（SP-5 参赛组织范围）。
type ContestTemplateOrg struct {
    ID          uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
    TemplateID  uint64 `gorm:"column:template_id;type:bigint unsigned;not null;index" json:"template_id"`
    OrganizationID uint64 `gorm:"column:organization_id;type:bigint unsigned;not null;index" json:"organization_id"`
}
func (ContestTemplateOrg) TableName() string { return "contest_template_orgs" }
```

### 3.3 关键服务方法签名

```go
// ===== GamificationService（FE-8 游戏化中台）=====
type GamificationService interface {
    // Emit 统一事件入口：RECYCLE/INVITE/EXCHANGE/DAILY_BONUS/STREAK/LEVEL_UP ...
    Emit(eventType string, userID uint64, payload map[string]interface{}) error
    // OnRecycleVerified 由 RecyclingService.VerifyOrder 落库后调用：
    // ① 计算 streak（UTC+8 自然日）② 首投加倍（补发 DAILY_BONUS 差额）
    // ③ 命中规则→解锁徽章/里程碑/等级 ④ Notify + ws.Hub 广播 game_event
    OnRecycleVerified(userID, orderID uint64, basePoints int, at time.Time) error
    // ListForUser 供「游戏化中心页」渲染
    ListForUser(userID uint64) (*GamificationCenter, error)
    // RegisterRule 允许测试/未来扩展注入规则（内存规则表）
    RegisterRule(r Rule)
}

// ===== LocationService（CO-1 / UX-2 就近）=====
type LocationService interface {
    // Nearest 返回按 haversine 距离升序的活跃回收点（DB 可移植：距离在 Go 端算）
    Nearest(lat, lng float64, limit int) ([]RecoveryPointWithDist, error)
    HaversineKm(aLat, aLng, bLat, bLng float64) float64
}

// ===== TeamService（SP-3 联赛榜，R11 接口增量）=====
type TeamService interface {
    // ...R11 既有接口保持不变...
    // GetLeagueLeaderboard：orgID=nil → 组织级联赛（OrgAggRows）；orgID 给定 → 该组织内团队榜钻取
    GetLeagueLeaderboard(orgID *uint64, scope, metric string, limit int, force bool) (*LeagueResult, error)
}
```

### 3.4 SysConfig 热配置 key 规范（Q4）

| key | 类型 | 默认 | 说明 |
|-----|------|------|------|
| `gamification.daily_bonus_multiplier` | int | `2` | 每日首投倍数（UX-3） |
| `gamification.streak_threshold_days` | int | `7` | 连续投放解锁徽章阈值（新增 key `streak_recycler`） |
| `gamification.milestone.carbon_kg` | JSON | `[50,100,500,1000]` | 里程碑碳量阈值（FE-8 进度条） |
| `gamification.level.map` | JSON | 见下 | 等级名 ↔ 累计碳量阈值（复用 `CarbonAccount.badge_level`） |
| `leaderboard.freeze.enabled` / `.at` / `.label` | string | — | **复用 first-wave**，SP-5 一键大屏写此处 |

> `gamification.level.map` 默认示例：`[{"name":"L1 减塑新星","min_kg":0},{"name":"L2 环保卫士","min_kg":50},{"name":"L3 减碳先锋","min_kg":200},{"name":"L4 循环达人","min_kg":500},{"name":"L5 零碳领袖","min_kg":1000}]`。读取统一走 `sysConfigRepo.GetByKey(key)` 后 `json.Unmarshal`，缺失 key 用默认值（保证 DB 可移植 + 容错）。

### 3.5 WebSocket `game_event` 协议（OP-3 驱动，FE-8 解耦）

复用 first-wave `user:{id}` 房间（非零新依赖）。`GamificationService` 在规则命中后推送：

```json
{
  "type": "game_event",
  "sub": "points_credited | badge_unlocked | level_up | rank_up",
  "ts": 1690000000000,
  "data": { "amount": 24, "badge_key": "streak_recycler", "level": "L3 减碳先锋", "order_id": 1024 }
}
```

C 端 `utils/ws.js` 收到 `type=game_event` → 写 `store/gamification.js` → `GameFx.vue` 渲染对应动画（300–500ms，设置项可关闭）。

---

## §4 程序调用流程（时序图）

> 完整 Mermaid 见 `docs/R12-second-wave-sequence-diagram.mermaid`，以下为五张核心图：① FE-8 游戏化事件流 ② UX-3 每日首投加倍 ③ CO-1/UX-2 就近预选 ④ SP-3 联赛榜聚合 ⑤ SP-5 赛事模板→大屏。

（图见上文 §0 引用的 sequence 文件，要点复述如下）

- **① FE-8**：`VerifyOrder` → `AddEarn(RECYCLE_VERIFY)` → `OnRecycleVerified` → `Emit(EVENT_RECYCLE)` → 内存规则匹配 → 写 `DAILY_BONUS`/`STREAK`/解锁徽章/等级 → `Notify` + `ws.Hub.PublishToUser(game_event)` → C 端 `GameFx` 动画。
- **② UX-3**：`OnRecycleVerified` 读 `StreakLastDate`；≠今日→补发 `DAILY_BONUS` 差额（=base×(mult-1)）、续算 streak、Notify「今日已加倍 ×N」；=今日→不重复；断签→`streak_days=1`。
- **③ CO-1/UX-2**：`GET /recovery-points/near` → `LocationService.Nearest` → `RecoveryPointRepo.ListActive()` → Go 端 haversine 排序 → 返回 `distance_m`；CO-1 渲染 marker + `wx.openLocation` 导航；UX-2 取 `[0]` 预选置顶并持久化（同函数复用）。
- **④ SP-3**：`GET /leaderboard/league` → `GetLeagueLeaderboard`；orgID 空→`OrgAggRows`（GROUP BY organization_id，NULL 归桶 -1）；给定→`TeamAggRows` + `WHERE organization_id=?`；均走 teamCache（key 带 org 维度）+ Tier/metric/确定性排序复用。
- **⑤ SP-5**：后台建模板 + 绑组织 → `POST /:id/generate-bigscreen` 写 `leaderboard.freeze.*` → 复用 `bigscreen_service` 封榜 memoize → 大屏快照 frozen + label=赛事名。

---

## §5 任务列表（T14–T20，按实现顺序分组）

> 依赖关系：后端自底向上（模型→仓储→服务→Handler/路由）；前端任务依赖对应后端 API 就绪（T17）后可并行；测试（T20）收口全波。
> 分组：G1 游戏化中台（FE-8+UX-3+OP-3）· G2 地图（CO-1+UX-2）· G3 商城（CO-2）· G4 赛事（SP-3+SP-5）· 跨模块联调/QA。

| ID | 分组 | 任务 | 涉及文件（关键） | 依赖 | 优先级 |
|----|------|------|------------------|------|--------|
| **T14** | 全模块 | 后端数据模型与迁移 | `model/organization.go`【新】、`model/team.go`【改】、`model/models.go`【改】、`cmd/server/main.go`【改】、`pkg/errcode/errcode.go`【改】 | — | P0 |
| **T15** | G2/G3/G4 | 后端仓储层 | `repository/organization_repository.go`【新】、`contest_template_repository.go`【新】、`team_repository.go`【改】、`exchange_item_repository.go`【改】、`recovery_point_repository.go`【改】 | T14 | P0 |
| **T16** | G1/G2/G4 | 后端服务层 | `service/gamification_service.go`【新】、`location_service.go`【新】、`team_service.go`【改】、`recycling_service.go`【改】 | T15 | P0 |
| **T17** | 全模块 | 后端 Handler + 路由 + 接线 | `handler/gamification_handler.go`【新】、`league_handler.go`【新】、`map_handler.go`【新】、`organization_handler.go`【新】、`contest_handler.go`【新】、`mall_handler.go`【改】、`app/app.go`【改】 | T16 | P0 |
| **T18** | G1/G2 | 前端 C 端（游戏化中心 + 地图 + 就近 + 联赛 + OP-3 动画） | `pages/GamificationCenter.vue`【新】、`MapNearby.vue`【新】、`League.vue`【新】、`components/GameFx.vue`【新】、`api/gamification.js`【新】、`api/map.js`【新】、`api/league.js`【新】、`store/gamification.js`【新】、`pages/AICapture.vue`【改】、`store/index.js`【改】、`utils/ws.js`【改】、`router/index.js`【改】 | T17 | P0/P1 |
| **T19** | G3/G4 | 前端后台（赛事配置中心 + 组织管理 + 商品二级类目） | `views/ContestConfig.vue`【新】、`OrganizationManage.vue`【新】、`ExchangeItemView.vue`【改】、`api/contest.js`【新】、`api/organization.js`【新】、`api/mall.js`【改】、`router/index.js`【改】 | T17 | P1 |
| **T20** | QA | 测试与跨模块集成校验 | `gamification_service_test.go`【新】、`location_service_test.go`【新】、`organization_repository_test.go`【新】、`contest_template_repository_test.go`【新】、`team_repository_test.go`【改】、`contract_test.go`【改】、`r12_qa_test.go`【改】 | T14–T19 | P0 |

### 验收要点（逐任务）

- **T14**：`go build` 通过；`AutoMigrate` 追加三表且 `Team.organization_id`/`User.streak_*`/`ExchangeItem.category_l2` 列生成（可空/默认值正确）；errcode 新增。
- **T15**：`OrgAggRows` 在 sqlite 内存库验证组织级聚合 + NULL 归桶；`ListByOrganization` 过滤正确；`exchange_item` 二级类目过滤生效；`ListActive` 复用无误。
- **T16**：`OnRecycleVerified` 首投加倍 = base×(mult-1)、续投不加；streak 跨日续算/断签归零；`ListForUser` 返回等级/徽章（含 `streak_recycler`）/里程碑/连续天数；`LocationService.HaversineKm` 精度 + `Nearest` 排序；`GetLeagueLeaderboard` org 维度缓存 key 正确；`VerifyOrder` 挂接不破坏基础分发放。
- **T17**：5 类新端点契约（`response.Success` 信封 + 字段）通过；`app.go` 路由挂载正确；`mall_handler.ListItems` 透传 `category_l2`；`SysConfig` 热配置读取容错。
- **T18**：游戏化中心页渲染等级/连续天数/「今日已加倍」/徽章墙/里程碑；地图页 marker+距离+导航+弱网降级；AI 回收流程预选最近点置顶并持久化；联赛页组织 Top+钻取；`game_event` 触发 OP-3 动画（300–500ms）。
- **T19**：赛事配置中心新建/克隆/启停/生成大屏（写 freeze 配置）+ 绑定组织；组织管理 CRUD；商品表单二级类目 `el-cascader` + 列表筛选；路由/菜单挂载。
- **T20**：单测全绿（sqlite 内存）；契约测试新端点；前端冒烟（中心/地图/联赛/商城筛选/动画）；迁移校验；许可证扫描（后端零新增依赖、前端禁 AGPL/GPL）。

### 任务依赖图（Mermaid）

```mermaid
graph TD
    T14[T14 模型+迁移 P0] --> T15[T15 仓储层 P0]
    T15 --> T16[T16 服务层 P0]
    T16 --> T17[T17 Handler+路由 P0]
    T17 --> T18[T18 C端 UI P0/P1]
    T17 --> T19[T19 后台 UI P1]
    T14 --> T20[T20 测试+QA P0]
    T15 --> T20
    T16 --> T20
    T17 --> T20
    T18 --> T20
    T19 --> T20
```

> 说明：G1（T14→T15→T16→T17→T18）、G2（T15→T16→T17→T18 地图/就近）、G3（T14→T15→T17→T19 二级类目）、G4（T14→T15→T16→T17→T18 联赛 / T19 赛事配置）；T20 收口全波。`gaming`/`organization` 等仅注释用词，无既有 `GamificationService` 类型（已核实 `app.go`/`social_handler.go` 仅注释含 “gamification”）。

---

## §6 依赖包列表

### 6.1 后端新增依赖

**0（零新增）**。全部使用既有栈：`gin-gonic/gin`、`gorm.io/gorm` + `gorm.io/driver/mysql`、`github.com/glebarez/sqlite`（测试）、`stretchr/testify`（测试）、`gorilla/websocket`（已依赖）、`google/uuid`（已依赖）。事件总线/缓存/就近计算均用标准库 `sync`/`time`/`math`。

### 6.2 前端新增依赖

**0（零新增 npm）**。C 端复用 `vant`；后台复用 `element-plus` + 已引入 `echarts`；地图用原生 `wx.getLocation`/`wx.openLocation`（非 npm 依赖）；动画用 Vant + CSS3（不引动画库）。

> 红线结论：本波**后端零新增第三方依赖**、**前端零新增 npm 依赖**；任何 AGPL/GPL 项目一律「逻辑借鉴、源码不依赖」（延续第一波）。

---

## §7 共享知识（跨文件约定）

### 7.1 游戏化事件类型枚举（FE-8）

- 统一事件入口 `GamificationService.Emit(eventType, userID, payload)`。
- 事件类型（字符串常量，集中定义于 `gamification_service.go`）：
  `EVENT_RECYCLE`（来自 `VerifyOrder.VERIFIED`）、`EVENT_INVITE`（邀请成功）、`EVENT_EXCHANGE`（商城兑换）、`EVENT_DAILY_BONUS`（每日首投）、`EVENT_STREAK`（连续投放）、`EVENT_LEVEL_UP`、`EVENT_BADGE_UNLOCK`、`EVENT_MILESTONE`。
- 既有积分发放点（`RecyclingService.VerifyOrder`、`InviteService`、`MallHandler.CreateOrder`）调用该入口；不另起发放通道。

### 7.2 SysConfig key 命名规范（Q4）

- 前缀 `gamification.*` 为游戏化域；`leaderboard.freeze.*` 复用 first-wave（SP-5 大屏）。
- 读取统一 `sysConfigRepo.GetByKey(key)` → `json.Unmarshal`；key 缺失/解析失败一律回退默认值（保证 DB 可移植 + 容错，绝不 panic）。
- 写入走后台 `PUT /admin/configs/:key`（first-wave 已存在），运营可调不发版。

### 7.3 Tier / metric 复用约定（SP-3，Q5）

- 联赛榜**复用 R11 `TeamService.TierOf(rank,total)`** 与 metric 口径（points/carbon）；不另起分级。
- 组织级联赛用 `OrgAggRows`（组织维度 `GROUP BY organization_id`）；团队榜钻取复用 `TeamAggRows`（`WHERE organization_id=?`）。两路**同源**于 `buildAggQuery` 的 JOIN/score 逻辑，保证口径一致。
- 确定性排序：组织级 `ORDER BY score DESC, org_name ASC, org_id ASC`；团队级沿用 R11 `score DESC, created_at ASC, id ASC`。

### 7.4 streak 计算口径（Q3）

- 存储：`User.StreakDays int` + `User.StreakLastDate *string`（格式 `"2006-01-02"`，**服务器时区 UTC+8**）。
- 续算（在 `OnRecycleVerified`，以「首次 VERIFIED 当日」为触发）：读旧 `streak_last_date` →
  - ≠今日 且 =昨日 → `streak_days+1`；
  - ≠今日 且（空/更早）→ `streak_days=1`；
  - =今日 → 不变（当日已计）。
  - 写回 `streak_last_date=今日`。
- 断签（跨自然日无投放）下次自动归零（走「空/更早」分支）。
- 倍数/阈值读 SysConfig（`daily_bonus_multiplier`/`streak_threshold_days`）。

### 7.5 就近 haversine 复用函数位置（CO-1/UX-2，Q2）

- **唯一实现**：`service/location_service.go` 的 `HaversineKm(aLat,aLng,bLat,bLng float64) float64` + `Nearest(lat,lng,limit)`。
- CO-1 地图页与 UX-2 预选**共用** `LocationService.Nearest`（同一函数/服务，不重复实现距离算法）。
- 距离计算**必须在 Go 端**（DB 可移植，禁 SQL 距离函数）；前端展示距离由后端 `distance_m` 字段给出（客户端亦可复算但以后端为准）。

### 7.6 缓存 key 规范（Q5 / 复用 R11）

- 联赛榜缓存沿用 R11 `teamCache`（进程内 `sync.RWMutex` + map，TTL 5min）。
- key 命名：`league:<scope>:<metric>`（组织级）、`orgteam:<orgID>:<scope>:<metric>`（组织内钻取）；前缀 `league:` / `orgteam:` 纳入 `invalidateAll` 失效范围（`InvalidateLeaderboards` 触发）。
- `?force=1` 强制失效（对齐 R11 下拉刷新语义）。

### 7.7 其他复用约定

- 通知：`GamificationService` 经 `NotificationService.Notify` + `ws.Hub.PublishToUser(userID)` 推送（复用 first-wave）。
- 大屏封榜：SP-5 「生成大屏」仅写 `leaderboard.freeze.*`，复用 `bigscreen_service` memoize（不新增大屏代码）。
- 响应信封：`response.Success/SuccessPaginated/InternalError/BadRequest/Unauthorized/NotFound`（见 `pkg/response`）；错误优先 `pkg/errcode`。
- 鉴权中间件：C 端 `middleware.AuthRequired()`，后台 `middleware.AdminAuth()`；新端点严格挂对应路由组（对齐 `app.go` L135–242）。

---

## §8 待明确事项（本阶段确实无法确定者）

> Q1–Q5 已在 §0 裁决，不再列入。以下为仍需工程侧/用户拍板的少量点（均给出推荐默认，不阻塞实现）。

1. **证书模板实体归属（SP-5）**：本波 `ContestTemplate.CertificateRef` 仅存「证书模板引用字符串」，直接复用 SP-2 证书导出通道；若 SP-2 在后台已有独立证书模板表，建议后续将其 ID 接入 `CertificateRef`（而非新建表）。推荐默认：先以字符串引用落地，P2 再与 SP-2 证书模型对齐。
2. **联赛榜「我的组织」置顶范围**：C 端联赛页「我的组织卡片」默认取当前用户所属团队（`team_members`）→ 团队 `organization_id` → 组织；若用户未在任何组织，则不展示置顶卡。推荐默认：按此链路取首个组织，缺失则隐藏。
3. **`game_event` 历史成就动态保留窗口**：`GamificationCenter` 的「近期成就动态」默认读 `notifications` 表（`event_type∈{level_up,badge_unlocked,...}`）最近 20 条，不新建动态表。推荐默认：复用通知表，避免双写。

---

*© 塑链项目团队 · R12 第二波架构设计（高见远/Gao）。所有集成点均经既有代码（`models.go`/`team.go`/`team_service.go`/`badge_service.go`/`recycling_service.go`/`notification_service.go`/`bigscreen_service.go`/`hub.go`/`app.go` 等）逐文件核实；硬约束已守住：后端零新增依赖、前端零新增 npm 依赖、DB 可移植、复用 R11 聚合 SQL 单一真源与 first-wave 实时推送/封榜资产。*
