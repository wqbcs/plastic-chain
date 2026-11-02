# 塑链 · R11 迭代 PRD · 团队碳减排排行榜（Team Leaderboard）

> 文档类型：简单 PRD（产品目标 + 用户故事 + 需求池 P0/P1/P2 + UI 设计稿 + 待确认问题）
> 负责人：许清楚（Product Manager）
> 关联迭代：R11 · 团队排行榜
> 关联既有模块：P2 社交传播 + 个人/碳排行榜（`/leaderboard`、`LeaderboardService`）、季节碳挑战（`/challenges`）、管理后台（`frontend-mini-component/`）、C 端小程序（`frontend-mini-program/`）

---

## 0. 契约基线（必须与现有后端一致）

本文档所有新增字段/接口均沿用既有后端约定，确保「不重复造轮子」：

- **命名**：数据库列 `snake_case`；JSON 字段保持 `snake_case`（与 `models.go` 一致）。
- **聚合口径来源**（既有模型）：
  - `CarbonAccount`（`carbon_accounts`）：`user_id`、`total_carbon_reduction_kg`（用户累计碳减排，kg）、`total_recycled_kg`、`badge_level`（BRONZE/SILVER/GOLD/PLATINUM）、`level_progress`。
  - `PointsTransaction`（`points_transactions`）：`user_id`、`amount`、`balance_after`、`type`（EARN/SPEND/RETURN/ADJUST/VOID）、`source_type`、`source_id`、`created_at` —— 用于积分聚合与按时间窗过滤。
  - `RecyclingOrder`（`recycling_orders`）：`user_id`、`weight_kg`、`carbon_reduction_kg`、`status`（PENDING_VERIFY…VERIFIED）、`created_at`、`verified_at` —— 时间窗碳量也可从此表按 `carbon_reduction_kg` 汇总。
  - `User`（`users`）：`id`、`nickname`、`avatar_url`、`carbon_level`、`points_balance`、`total_recycled_kg`、`invite_code`、`role`、`created_at`。
  - `LeaderboardService`：现有 `GetTop(metric, limit)`（metric=`points`|`carbon`）、`GetRank(userID, metric)`；常量 `MetricPoints="points"`、`MetricCarbon="carbon"`。团队榜须**复用同一 service 接口签名风格**，扩展 `scope=team`。
  - `Challenge`（`challenges`）：`metric`（points/carbon）、`target`、`reward_points`、`start_at`、`end_at`、`status` —— 赛季/挑战周期可直接复用其时间窗模式。
  - `InviteRelation`（`invite_relations`）：`inviter_id`、`invitee_id`、`invite_code`、`status` —— 团队邀请码机制可对齐此表语义。

> 凡下方标注「待架构确认」者，表示 PRD 不臆造具体字段，需架构师在实现阶段最终落库。

---

## 1. 产品目标（为什么做团队榜）

**Why**：个人排行榜已验证增长与留存价值，但校园/企业赛事场景天然以「组织」为单位（班级、宿舍、部门）竞争。引入 team 维度可把个人的回收行为转化为团队荣誉感，贴合「校园碳中和挑战 / 班级宿舍排行」赛事需求，放大社交裂变与留存。

- **G1 · 赛事贴合（贴合度）**：提供周/月/赛季三层团队排名 + 团队内个人排名 + 团队间 PK，可直接支撑校园/企业碳中和挑战赛，使塑链成为赛事官方看板。
- **G2 · 增长（拉新）**：以「邀请同学组队」为钩子，复用邀请码机制，提升新用户注册与首单回收转化（团队归属感驱动）。
- **G3 · 留存（活跃）**：团队荣誉 + 进步徽章（most improved）+ 赛季累计 standings，制造长期回归动机，降低个人掉队后的流失。

> 三目标彼此正交：G1 是场景入口，G2 是拉新手段，G3 是留存结果。

---

## 2. 用户故事

- **US1（运营/赛事组织者）**：作为运营，我要能创建赛事赛季、配置团队类型与排名周期，并在管理后台查看团队榜与导出数据，以便举办校园碳中和挑战赛并对外展示战况。
- **US2（普通用户）**：作为普通用户，我要能用邀请码加入一个团队（班级/宿舍），并在「团队榜」看到自己团队在周/月/赛季的排名与距上一名的差距，以便和朋友一起冲榜获得荣誉。
- **US3（团队队长）**：作为团队队长，我要能管理队员（审核入队/移除）、查看团队内个人排名、生成分享海报发起团队间 PK，以便拉动队员活跃并对外招募。
- **US4（普通用户·个人）**：作为团队成员，我要能在团队详情页看到「我在队内的排名」与我的碳减排贡献占比，以便了解自己的贡献。
- **US5（运营·激励）**：作为运营，我要能标记「进步最快团队/个人」并发放赛季奖励，以便形成正反馈闭环（P2）。

---

## 3. 需求池

### P0（Must have · 本迭代核心）

| 编号 | 需求 | 验收标准（可执行） |
|------|------|--------------------|
| P0-1 | **团队归属**：用户可归属唯一团队 | 新增 `Team` 实体（`teams` 表）+ `User.team_id`（或 `team_members` 关联表，二选一，**待架构确认**）。支持「邀请码加入」与「管理员/队长创建」。一人同一时刻仅属一个团队。 |
| P0-2 | **团队榜（总/周/月/赛季）** | `GET /leaderboard/team?scope=all\|week\|month\|season&metric=carbon\|points&limit=50` 返回团队排名；聚合口径默认 `SUM(members.total_carbon_reduction_kg)`（carbon）/ `SUM(members.points_balance)` 或 `SUM(points_transactions.amount WHERE type=EARN)`（points）。**待架构确认**用哪个积分源。 |
| P0-3 | **确定性排序** | 同分时按 `total_carbon_reduction_kg DESC` 后，**tie-break** 按团队「最早达标时间 / `created_at` 升序」保证稳定可复现（借鉴 naman79820/leaderboard）。 |
| P0-4 | **团队内个人排名** | `GET /teams/:id/members` 返回该团队成员按个人碳减排/积分降序列表，标注当前用户与队长。 |
| P0-5 | **Tier 分级（S/A/B/C/D）** | 团队榜按排名百分位映射 Tier（参照 GitPool：Top 5%=S, 5–20%=A, 20–50%=B, 50–80%=C, 其余 D），随榜单动态计算。 |
| P0-6 | **C 端团队榜页** | 在现有 `Leaderboard.vue` 增加「个人/团队」tab 与「周/月/赛季/总」筛选，展示团队卡片榜（见 §4）。 |
| P0-7 | **管理后台团队管理页** | 新增「团队管理」菜单，表格展示团队并支持创建/编辑/停用（见 §4）。 |

### P1（Should have）

| 编号 | 需求 | 验收标准 |
|------|------|----------|
| P1-1 | **团队 PK + 分享海报** | 团队详情页「发起 PK」生成分享海报（含双方排名/碳量对比），海报图可保存/转发（复用小程序分享 + 海报生成能力）。 |
| P1-2 | **队长管理台** | 队长可在小程序内审核入队申请、移除队员、查看邀请码；`role` 维度新增 `captain`（**待架构确认**是否在 `User.role` 或 `team_members.role`）。 |
| P1-3 | **进步徽章（most improved）** | 对比上一周期，碳减排增量最高的团队/个人获「进步最快」标记（借鉴 WISE_Energy 月度+赛季累计 standings）。 |
| P1-4 | **赛季累计 standings** | 跨周/月累加赛季总分（`season_score`），赛季结束定榜并可归档（复用 `Challenge` 时间窗模式）。 |

### P2（Nice to have）

| 编号 | 需求 | 验收标准 |
|------|------|----------|
| P2-1 | **跨校/跨组织联赛** | 团队可归属上级组织（school/org），支持组织间联赛榜（需 `Organization` 实体，**待架构确认**）。 |
| P2-2 | **奖励下发** | 赛季结束按排名自动发放积分/实物奖励，复用 `ExchangeOrder`/`PointsTransaction` 发奖通道。 |
| P2-3 | **实时看板大屏** | 赛事现场 ECharts + WebSocket 实时团队榜（复用 `dashboard` 实时看板基线，P5 赛事看板）。 |

---

## 4. UI 设计稿

### 4.1 C 端小程序「团队榜」页（Vant，Vue3 + Vant）

**入口**：现有 `src/pages/Leaderboard.vue` 增加团队维度；路由沿用 `/leaderboard`，新增团队 tab。

**线框结构**：
```
┌─────────────────────────────────────┐
│  <van-nav-bar title="排行榜">          │
├─────────────────────────────────────┤
│  <van-tabs>                           │
│    [个人榜]  [团队榜]                  │  ← 新增团队维度
│  </van-tabs>                          │
│  <van-dropdown-menu>                  │
│    [周 ▾] [月 ▾] [赛季 ▾] [总 ▾]       │  ← scope 筛选（对齐 P0-2）
│  </van-dropdown-menu>                 │
│  ┌─ 我的团队卡片（置顶高亮）─────────┐ │
│  │ #3 计算机2301班  [Tier A]          │ │
│  │ 碳减排 1280.5kg · 32人 · 距前一名 ▲ │ │
│  │ [邀请好友] [查看队内排名]           │ │
│  └──────────────────────────────────┘ │
│  <van-list>                           │
│   ┌─ #1 环保先锋社 [S] 2100kg 45人 ─┐ │
│   │ #2 绿动宿舍楼 [A] 1650kg 28人    │ │
│   │ #3 计算机2301班 [A] 1280kg 32人 ★│ │  ← 我的团队高亮
│   │ #4 ……                             │ │
│   └──────────────────────────────────┘ │
│  <van-empty v-if="!list.length">       │
│  </van-list>                          │
└─────────────────────────────────────┘

团队详情（点击卡片进入）：
┌─────────────────────────────────────┐
│ 计算机2301班  [Tier A]  #3            │
│ 赛季累计 1280.5kg · 本周 +86kg ▲      │
│ [发起PK] [分享海报]                    │
│ ── 队内个人排名 ──                    │
│ <van-list>                            │
│  #1 张三 320kg [队长]                 │
│  #2 我  210kg ★                      │
│  #3 李四 180kg [进步↑]                │
│ </van-list>                          │
└─────────────────────────────────────┘
```

**Vant 组件映射**：`van-nav-bar` / `van-tabs`(个人|团队) / `van-dropdown-menu`+`van-dropdown-item`(scope) / `van-list`+`van-cell`(榜单行，复用现有 `Leaderboard.vue` 渲染) / `van-image`(团队头像) / `van-tag`(Tier 徽章 S/A/B/C/D) / `van-button`(邀请/分享/PK) / `van-empty` / 复用现有 `SkeletonLoader` + `ErrorBoundary`（见 OPEN_SOURCE_RESEARCH §1/§3）。

**数据契约（前端→后端）**：`GET /leaderboard/team?scope=week&metric=carbon&limit=50` → `{ scope, metric, entries:[{ rank, team_id, team_name, avatar_url, tier, total_carbon_reduction_kg, member_count, delta_vs_prev }] }`。`GET /teams/:id/members` → `{ team_id, members:[{ rank, user_id, nickname, avatar_url, carbon_reduction_kg, is_captain, is_current_user, improved }] }`。

### 4.2 管理后台「团队管理」页（Element Plus，Vue3）

**入口**：`frontend-mini-component/` 新增菜单「团队管理」（与现有用户/商品/回收点/订单/配置/看板并列）。

**线框结构**：
```
┌──────────────────────────────────────────────────────┐
│ 团队管理                                                │
│ [+ 新建团队]  类型:<el-select>  状态:<el-select>  搜索:<el-input> │
├──────────────────────────────────────────────────────┤
│ <el-table :data="teams">                               │
│  | 团队名 | 类型 | 队长 | 人数 | 碳减排(kg) | Tier | 赛季分 | 状态 | 操作 | │
│  | 计算机2301班 | 班级 | 张三 | 32 | 1280.5 | A | 1280.5 | ACTIVE |[成员][编辑][停用]| │
│  | 绿动宿舍楼 | 宿舍 | 李四 | 28 | 1650.0 | A | 1650.0 | ACTIVE | ... | │
│ </el-table>                                            │
│ <el-pagination>                                        │
└──────────────────────────────────────────────────────┘

新建/编辑（<el-dialog> + <el-form>）：
  团队名称 <el-input>
  团队类型 <el-select>(班级/宿舍/自由)        ← 对齐 P0-1 type
  队长     <el-select>(从 users 选)           ← captain_user_id
  邀请码   <el-input>(默认自动生成，可改)      ← 复用 invite_code 语义
  [确定][取消]

成员管理（<el-drawer>）：
  <el-table> 队员列表(user_id/nickname/个人碳量/入队时间/[移除])
  当前人数 / 上限
```

**Element Plus 组件映射**：`el-table`+`el-table-column`(列表) / `el-select`(类型·状态·队长筛选) / `el-input`(搜索·名称·邀请码) / `el-button`(新建·操作) / `el-dialog`+`el-form`+`el-form-item`(新建编辑) / `el-drawer`(成员管理) / `el-pagination` / `el-tag`(Tier/状态)。

**数据契约（后台→后端）**：`GET /admin/teams?type=&status=&keyword=&page=&size=` → `{ total, teams:[{ id, name, type, captain_user_id, captain_name, member_count, total_carbon_reduction_kg, tier, season_score, status }] }`；`POST /admin/teams`、`PUT /admin/teams/:id`、`POST /admin/teams/:id/deactivate`、`GET /admin/teams/:id/members`。

---

## 5. 待确认问题（决策版 + 建议结论）

| # | 问题 | 建议结论（推荐方案） |
|---|------|----------------------|
| Q1 | **团队归属方式** | 双通道：普通用户用**邀请码加入**（`invite_code`，对齐 `InviteRelation` 语义）；运营/老师在后台**创建并指定队长**。避免纯管理员创建导致裂变弱、纯邀请码导致无法管控。 |
| Q2 | **团队类型** | 枚举 `CLASS`(班级)/`DORM`(宿舍)/`FREE`(自由)。R11 先支持这三种，跨校联赛（P2-1）后续扩 `ORG`。 |
| Q3 | **碳量聚合口径** | **推荐 `CarbonAccount.total_carbon_reduction_kg`** 作为团队累计碳量权威源（已校验、含系数）；时间窗（周/月/赛季）从 `RecyclingOrder.carbon_reduction_kg` 按 `verified_at`/`created_at` 汇总。积分同理：`points_balance`（总）或 `PointsTransaction` 按时间窗 EARN 求和。**待架构确认**最终字段与是否仅统计已 VERIFIED 订单。 |
| Q4 | **赛季周期** | 复用 `Challenge` 时间窗模式：赛季由运营在后台配置 `start_at`/`end_at`（默认一学期）；周/月由日历自动派生（借鉴 naman79820/leaderboard 的 week/month/year 窗口）。赛季配置存 `SysConfig` 或独立 `seasons` 表，**待架构确认**。 |
| Q5 | **排行榜刷新频率** | 榜单**读时实时聚合**（SQLite/MySQL 聚合查询，数据量可控）；另加**后台 stale-cache 定时刷新**（借鉴 naman79820 的 stale cache 模式），缓存 TTL 建议 5 分钟，保证赛事大屏与列表性能。下拉刷新可强制失效。 |
| Q6 | **一人多队 / 队长角色存储** | R11 限制**一人一队**（简化聚合）；队长身份存于 `team_members.role='captain'` 或 `Team.captain_user_id`（**待架构确认**）。 |
| Q7 | **团队头像/展示名** | 团队无真实头像时回退首字母色块（对齐现有 `LeaderboardEntry` 缺头像回退 `用户#id` 的处理）。 |

---

## 6. 开源参考小节（已调研，须借鉴，不重复造轮子）

| 开源项目 | 借鉴点（落地到本 PRD） |
|----------|------------------------|
| **GitPool**（ISOLATEDMAN/GitPool） | 游戏化团队积分 + **相对顶尖 Tier 分级（S/A/B/C/D）** → 落地 P0-5 Tier 动态计算；实时看板思路 → 支撑 P2-3。 |
| **WISE_Energy**（ahanbose/WISE_Energy） | 按 group/location **分组排名** + **月度评分 + 赛季累计 standings（跨月累加）** + **进步徽章（most improved）** → 落地 P0-2 时间窗、P1-4 赛季累计、P1-3 进步徽章。 |
| **naman79820/leaderboard** | **周/月/年时间窗排行榜** + **确定性排序（total_points DESC）** + **stale cache 后台刷新** → 落地 P0-2 scope、P0-3 tie-break、Q5 刷新策略。 |
| **leafresh-eco-platform** | 个人 + **团队(group) 挑战** + 排行榜 + **分布式锁保证交易完整** → 团队聚合与发奖（P2-2）需加锁防并发；团队挑战复用 `Challenge`。 |
| **EcoTrack** | 绿色积分 + 排行榜 + **里程碑** → 团队里程碑/目标进度条，可结合 `Challenge.target` 展示团队距目标完成度。 |

> 设计原则（延续 OPEN_SOURCE_RESEARCH.md）：不重复造轮子、按最顶配落地、git 独立分支提交。本迭代团队榜**全部能力均可由上述开源范式组合推导**，无原创风险点。

---

## 附录 A · 拟新增数据模型（草案，最终以架构师落库为准）

```go
// Team 团队实体（teams 表）
type Team struct {
    ID                     uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    Name                   string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
    Type                   string    `gorm:"column:type;type:varchar(16);not null;default:'FREE'" json:"type"` // CLASS/DORM/FREE
    CaptainUserID          uint64    `gorm:"column:captain_user_id;type:bigint unsigned;not null" json:"captain_user_id"`
    InviteCode             string    `gorm:"column:invite_code;type:varchar(32);uniqueIndex" json:"invite_code"`
    MemberCount            int       `gorm:"column:member_count;type:int;not null;default:0" json:"member_count"`
    TotalCarbonReductionKg float64   `gorm:"column:total_carbon_reduction_kg;type:decimal(12,2);not null;default:0" json:"total_carbon_reduction_kg"`
    TotalPoints            int       `gorm:"column:total_points;type:int;not null;default:0" json:"total_points"`
    Tier                   string    `gorm:"column:tier;type:varchar(8);not null;default:'D'" json:"tier"` // S/A/B/C/D
    SeasonScore            float64   `gorm:"column:season_score;type:decimal(12,2);not null;default:0" json:"season_score"`
    Status                 string    `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"`
    CreatedAt              time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
    UpdatedAt              time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}
// 团队归属：方案A 在 User 增加 team_id *uint64；方案B 独立 team_members 关联表（user_id, team_id, role, joined_at）。
// 二选一，由架构师按 Q1/Q6 决策落库（本文档不强制）。
```

> 注：附录 A 仅为 PRD 视角的字段草案，便于架构师直接复用命名；**禁止在 PRD 阶段编写实现代码**。
