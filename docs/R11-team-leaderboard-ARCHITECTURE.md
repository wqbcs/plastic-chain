# 塑链 · R11 迭代架构设计 · 团队碳减排排行榜（Team Leaderboard）

> 文档类型：架构设计 + 任务分解（驱动 `go build/vet/test` 与 `pnpm test`）
> 架构师：高见远（software-architect）
> 关联：《R11-team-leaderboard-PRD.md》
> 设计原则：沿用既有栈与范式（Gin/GORM/MySQL、Apply/ListQuery/ListAdminFilter、response 信封、AuthRequired/AdminAuth 中间件），不重复造轮子；读时实时聚合 + 进程内 stale-cache。

---

## 0. 开放决策裁决（PRD §5 Q1–Q7，由架构师拍板）

| # | 决策点 | 裁决 | 理由 |
|---|--------|------|------|
| **Q1** | 团队归属存储 | **采用 `team_members` 关联表** `{user_id(唯一索引→强制一人一队), team_id, role, joined_at}`，并**冗余** `Team.captain_user_id` | ① `team_members.user_id` 唯一索引从 DB 层强制「一人一队」，零应用层校验负担；② 队长角色落在 `team_members.role='captain'`（每队恰好一行），冗余 `Team.captain_user_id` 供 O(1) 直查、避免列表 JOIN；③ `joined_at` 支撑确定性 tie-break 与成员时间线；④ 团队聚合必须 `JOIN team_members`，关联表是聚合的天然入口；⑤ 不改动 `User`（无 `team_id` 列），**无需二次迁移**即可支撑 P2-1（日后给 `Team` 加 `org_id` 即可升级为跨组织联赛）；⑥ 对比 `User.team_id *uint64`：该方案意味着「一对多→一对一」的语义转换与后期 P2-1 扩展需再次迁移，且无法保留 `joined_at`/历史。故选关联表。 |
| **Q2** | 类型枚举 | `Team.Type` ∈ `CLASS`(班级) / `DORM`(宿舍) / `FREE`(自由)；**预留 `ORG`**（P2-1 跨校联赛使用，R11 不启用） | 对齐 PRD §3/P0-1；预留 ORG 不增加迁移成本（只是枚举值）。 |
| **Q3** | 团队分数聚合口径 | **碳总量** = `SUM(members.carbon_accounts.total_carbon_reduction_kg)`；**碳时间窗(周/月/赛季)** = `SUM(recycling_orders.carbon_reduction_kg WHERE status='VERIFIED' AND verified_at IN 窗)`；**积分总量** = `SUM(members.users.points_balance)`；**积分时间窗** = `SUM(points_transactions.amount WHERE type='EARN' AND created_at IN 窗)`。时间窗**仅计 VERIFIED 订单**（碳）/ **仅计 EARN**（积分），保证口径与既有 `TopUsersByCarbon`/`TopUsersByPoints` 一致。 | 复用已校验、含系数的 `carbon_accounts` 作为累计权威源（对齐 PRD Q3 推荐）；时间窗从 `recycling_orders` 取「已核验」减排量，避免未审核数据污染榜单；积分口径对齐既有个人榜 `SUM(amount)` 语义。确切 GORM/SQL 见 §3。 |
| **Q4** | 赛季窗 | 复用 `Challenge` 时间窗**模式**（start_at/end_at），但**赛季配置存 `SysConfig`**（key `team:season`，JSON `{name,start_at,end_at,metric}`），**不新建 `seasons` 表** | R11 仅需一个当前生效赛季，SysConfig 零迁移、运营后台直接读写即可；若 P1-4 需多赛季归档，后续再升 `seasons` 表（已在待明确 §8 标注）。周/月由日历派生（周一 00:00 / 月初 00:00）。 |
| **Q5** | 缓存 | 读时**实时聚合** + 进程内 **stale-cache TTL=5min**（无新依赖，用 `sync.RWMutex` 守护 `map[string]*cacheItem`）；cache key = `scope + ":" + metric`（如 `all:carbon`、`week:points`、`season:carbon`）；下拉刷新 `?force=1` 强制失效重算 | 团队数可控（数百级），实时聚合足够快；stale-cache 吸收高频刷新/赛事大屏压力（借鉴 naman79820）。单进程 + 单实例部署假设（R11 不引入 Redis，避免新依赖）。 |
| **Q6** | 一人多队 / 队长角色 | 一人一队由 `team_members.user_id` 唯一索引强制；队长身份**双写**：`team_members.role='captain'`（真相源）+ `Team.captain_user_id`（冗余直查） | 见 Q1；`SetCaptain` 同时更新两处保证一致。 |
| **Q7** | 团队头像/展示名 | `Team.avatar_url` 可空（`*string`，默认空）；**缺失时回退首字母色块**：前端依据 `team_name` 首字符 + 由 `team_id` 派生的稳定色相渲染色块，对齐 `LeaderboardEntry` 缺头像回退 `用户#id` 的容错风格 | 团队无真实头像时保证榜单不空白；后端 `avatar_url` 留空字符串，前端做色块兜底。 |

---

## 1. 实现方案 + 框架选型

- **沿用技术栈**：Go 1.22 + Gin + GORM + MySQL（与个人/碳榜完全一致）；前端 C 端 `frontend-mini-program`（Vue3 + Vant），后台 `frontend-mini-component`（Vue3 + Element Plus）。**无新框架依赖**。
- **核心难点与对策**：
  1. *团队级分组聚合*：必须通过 `JOIN team_members` 把成员的个人碳账户/积分/订单按 `team_id` 分组求和（见 §3 确切 SQL）。用一条带 `LEFT JOIN` + `GROUP BY` 的聚合查询完成排名，避免 N+1。
  2. *确定性排序（P0-3）*：同分先按 `score DESC`，再按 `teams.created_at ASC`，再按 `teams.id ASC`（id 升序为最终稳定 tie-break），保证每次结果可复现（借鉴 naman79820）。
  3. *Tier 动态分级（P0-5）*：`TierOf(rank, total)` 按百分位映射 S/A/B/C/D，榜单全量排名后统一计算。
  4. *一人一队强约束*：`team_members.user_id` 唯一索引 + 入库前 `FindMember(userID)` 校验，违反返回 `409/已在该队`。
  5. *缓存一致性*：进程内 mutex map，key=`scope:metric`，TTL 5min，`force=1` 失效；缓存存**全量排名**（供 Tier/Delta/MyTeam 复用），handler 再做 `limit` 切片。
- **架构模式**：延续既有「Repository → Service → Handler」分层；团队榜 Entry 复用 `LeaderboardEntry` 风格；团队列表 search/sort/paginate 复用 `Apply`/`ListQuery`/`ListAdminFilter` 范式；赛季窗复用 `Challenge` 时间窗模式；邀请码语义对齐 `InviteRelation`。
- **新依赖**：**无**。缓存用标准库 `sync`；若后续需要分布式锁（P2-2 发奖并发），再引入（见 §8）。

---

## 2. 文件列表及相对路径

### 后端（新增 / 改动）

| 操作 | 路径 | 说明 |
|------|------|------|
| 新增 | `backend/internal/model/team.go` | `Team`、`TeamMember` 模型（`model` 包新规，与 `models.go` 同包，无需 import） |
| 新增 | `backend/internal/repository/team_repository.go` | `TeamRepository`：CRUD + `ListAdminFilter`（复用 `Apply`）+ 成员管理 + `TeamAggRows`/`AggregateForTeams` 聚合 + `GetSeason`/`SetSeason` |
| 改动 | `backend/internal/repository/list_query.go` | 新增 `teamAllowedSort` 白名单（name/created_at/member_count/score…） |
| 新增 | `backend/internal/service/team_service.go` | `TeamService` 接口 + 实现（聚合、窗口解析、Tier、Delta、缓存、入队、管理） |
| 新增 | `backend/internal/handler/team_handler.go` | `TeamHandler`：C 端 + 后台端点 |
| 改动 | `backend/internal/app/app.go` | 装配 `teamRepo/teamService/teamHandler`；注册 C 端 `leaderboard/team`、`teams/*` 与管理组 `admin/teams/*` 路由（L41–52 仓库、L63 附近 service、L74 附近 handler、L136/L148–162 路由组） |
| 改动 | `backend/cmd/server/main.go` | `db.AutoMigrate` 追加 `&model.Team{}`、`&model.TeamMember{}`（L30–47 dev 迁移块） |
| 改动 | `backend/internal/service/auth_service_test.go` | `setupTestDB` 的 `AutoMigrate` 追加 `Team`/`TeamMember`（T1 测试可编译必需） |
| 改动 | `backend/internal/contract/contract_test.go` | 同上，契约测试种子需含团队/成员行 |

### 前端（C 端小程序）

| 操作 | 路径 | 说明 |
|------|------|------|
| 改动 | `frontend-mini-program/src/pages/Leaderboard.vue` | 新增「个人/团队」tab + 「周/月/赛季/总」scope 下拉（P0-6） |
| 新增 | `frontend-mini-program/src/pages/TeamLeaderboard.vue` | 团队榜列表 + 我的团队卡片 + 团队详情（队内个人排名） |
| 新增 | `frontend-mini-program/src/pages/TeamDetail.vue` | 团队详情：队内个人排名 + 发起 PK/分享（P1-1 占位） |
| 新增/改动 | `frontend-mini-program/src/api/team.js` | `getTeamLeaderboard(scope,metric,limit,force)`、`getMyTeam()`、`joinTeam(code)`、`getTeamMembers(id)` |

### 前端（管理后台）

| 操作 | 路径 | 说明 |
|------|------|------|
| 新增 | `frontend-mini-component/src/views/TeamManage.vue` | 团队管理页：表格 + 新建/编辑 dialog + 成员 drawer（P0-7，P1-2 队长管理） |
| 新增/改动 | `frontend-mini-component/src/api/team.js` | `listTeams`、`createTeam`、`updateTeam`、`deactivateTeam`、`getTeamMembers` |
| 改动 | `frontend-mini-component/src/router/index.js` | 注册 `/team-manage` 路由（与用户/商品/订单/配置/看板并列） |

### 测试

| 操作 | 路径 | 说明 |
|------|------|------|
| 新增 | `backend/internal/repository/team_repository_test.go` | 聚合 SQL、成员管理、ListAdminFilter、一人一队约束（sqlite 内存库） |
| 新增 | `backend/internal/service/team_service_test.go` | Tier/DeltavsPrev/窗口解析/缓存/入队 |
| 新增/改动 | `backend/internal/contract/contract_test.go` | 新端点契约断言（response 信封 + 字段） |

---

## 3. 数据结构与接口（Mermaid 类图）

```mermaid
classDiagram
    %% ===== 模型 =====
    class Team {
        +uint64 ID
        +string Name
        +string Type   %% CLASS/DORM/FREE/ORG
        +uint64 CaptainUserID   %% 冗余直查
        +string InviteCode      %% uniqueIndex
        +*string AvatarURL      %% 可空，缺省回退色块
        +string Status           %% ACTIVE/INACTIVE
        +time.Time CreatedAt
        +time.Time UpdatedAt
        +TableName() string
    }

    class TeamMember {
        +uint64 ID
        +uint64 TeamID   %% index
        +uint64 UserID   %% uniqueIndex → 一人一队
        +string Role      %% captain/member
        +time.Time JoinedAt
        +time.Time CreatedAt
        +time.Time UpdatedAt
        +TableName() string
    }

    Team "1" --> "*" TeamMember : team_id

    %% ===== 聚合结果（仓库层） =====
    class TeamAggRow {
        +uint64 TeamID
        +string TeamName
        +string AvatarURL
        +string Type
        +float64 Score
        +int MemberCount
    }

    %% ===== 响应 DTO =====
    class TeamLeaderboardEntry {
        +int Rank
        +uint64 TeamID
        +string TeamName
        +string AvatarURL
        +string Tier          %% S/A/B/C/D
        +float64 TotalCarbonReductionKg
        +float64 TotalPoints
        +int MemberCount
        +float64 DeltaVsPrev
    }

    class TeamMemberEntry {
        +int Rank
        +uint64 UserID
        +string Nickname
        +string AvatarURL
        +float64 CarbonReductionKg
        +bool IsCaptain
        +bool IsCurrentUser
        +bool Improved      %% P1-3，P0 默认 false
    }

    class TeamAdminRow {
        +uint64 ID
        +string Name
        +string Type
        +uint64 CaptainUserID
        +string CaptainName
        +int MemberCount
        +float64 TotalCarbonReductionKg
        +string Tier
        +float64 SeasonScore
        +string Status
    }

    class TeamCreateRequest {
        +string Name
        +string Type
        +uint64 CaptainUserID
        +string InviteCode
    }
    class TeamUpdateRequest {
        +string Name
        +string Type
        +uint64 CaptainUserID
        +string InviteCode
        +string Status
    }
    class JoinTeamRequest {
        +string InviteCode
    }

    %% ===== 仓库接口 =====
    class TeamRepository {
        <<interface>>
        +Create(team *Team) error
        +Update(id uint64, changes map) error
        +FindByID(id uint64) (*Team, error)
        +FindByInviteCode(code string) (*Team, error)
        +ListAdminFilter(q dto.ListQuery) ([]Team, int64, error)
        +AddMember(teamID, userID uint64, role string) error
        +RemoveMember(userID uint64) error
        +FindMember(userID uint64) (*TeamMember, error)
        +SetCaptain(teamID, userID uint64) error
        +CountMembers(teamID uint64) (int, error)
        +TeamAggRows(scope, metric string, start, end time.Time, limit int) ([]TeamAggRow, error)
        +AggregateForTeams(ids []uint64, scope, metric string, start, end time.Time) (map~uint64~TeamAggRow, error)
        +GetSeason() (*TeamSeason, error)
        +SetSeason(s *TeamSeason) error
    }

    %% ===== 服务接口 =====
    class TeamService {
        <<interface>>
        +GetTeamLeaderboard(scope, metric string, limit int, force bool) ([]TeamLeaderboardEntry, error)
        +GetMyTeam(userID uint64) (*MyTeamResponse, error)
        +GetTeamMembers(teamID, currentUserID uint64) (*TeamMemberList, error)
        +JoinByInviteCode(userID uint64, code string) (*Team, error)
        +CreateTeam(name, typ string, captainUserID uint64, inviteCode string) (*Team, error)
        +UpdateTeam(id uint64, changes map) error
        +DeactivateTeam(id uint64) error
        +SetCaptain(teamID, userID uint64) error
        +RemoveMember(teamID, userID uint64) error
        +ListAdminTeams(q dto.ListQuery) ([]TeamAdminRow, int64, error)
        +TierOf(rank, total int) string
    }

    %% ===== Handler =====
    class TeamHandler {
        -svc TeamService
        +TeamLeaderboard(c *gin.Context)
        +MyTeam(c *gin.Context)
        +JoinTeam(c *gin.Context)
        +TeamMembers(c *gin.Context)
        +ListTeams(c *gin.Context)
        +CreateTeam(c *gin.Context)
        +UpdateTeam(c *gin.Context)
        +DeactivateTeam(c *gin.Context)
        +AdminTeamMembers(c *gin.Context)
    }

    TeamRepository ..|> TeamService : 依赖
    TeamService ..> TeamHandler : 依赖
    TeamService ..> TeamAggRow : 组装
    TeamService ..> TeamLeaderboardEntry : 组装
    TeamService ..> TeamMemberEntry : 组装
    TeamService ..> TeamAdminRow : 组装
```

### 3.1 模型（GORM 落库，snake_case 列）

```go
// backend/internal/model/team.go  （与 models.go 同 package model）
package model

import "time"

// Team 团队实体（teams 表）。聚合口径（碳/积分/人数/Tier）不在本表冗余存储，
// 一律读时实时聚合（见 TeamRepository.TeamAggRows），避免写路径同步负担。
type Team struct {
    ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    Name          string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
    Type          string    `gorm:"column:type;type:varchar(16);not null;default:'FREE'" json:"type"` // CLASS/DORM/FREE/ORG
    CaptainUserID uint64    `gorm:"column:captain_user_id;type:bigint unsigned;not null;default:0" json:"captain_user_id"` // 冗余直查
    InviteCode    string    `gorm:"column:invite_code;type:varchar(32);uniqueIndex" json:"invite_code"`
    AvatarURL     *string   `gorm:"column:avatar_url;type:varchar(255)" json:"avatar_url"` // 可空，缺省回退色块(Q7)
    Status        string    `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"` // ACTIVE/INACTIVE
    CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
    UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}
func (Team) TableName() string { return "teams" }

// TeamMember 团队归属关联表（team_members）。user_id 唯一索引强制一人一队(Q1/Q6)。
type TeamMember struct {
    ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    TeamID    uint64    `gorm:"column:team_id;type:bigint unsigned;not null;index" json:"team_id"`
    UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;uniqueIndex" json:"user_id"`
    Role      string    `gorm:"column:role;type:varchar(16);not null;default:'member'" json:"role"` // captain/member
    JoinedAt  time.Time `gorm:"column:joined_at;autoCreateTime" json:"joined_at"`
    CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
    UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}
func (TeamMember) TableName() string { return "team_members" }

// TeamSeason 当前生效赛季（存 SysConfig key=team:season 的 JSON 值）。
type TeamSeason struct {
    Name    string    `json:"name"`
    StartAt time.Time `json:"start_at"`
    EndAt   time.Time `json:"end_at"`
    Metric  string    `json:"metric"` // carbon/points
}
```

### 3.2 聚合 SQL（核心，Q3 裁决落库）

仓库方法 `TeamAggRows(scope, metric string, start, end time.Time, limit int) ([]TeamAggRow, error)`：

- **碳总量（scope=all, metric=carbon）**
  ```sql
  SELECT t.id AS team_id, t.name AS team_name, t.avatar_url, t.type,
         COALESCE(SUM(ca.total_carbon_reduction_kg), 0) AS score,
         COUNT(DISTINCT tm.user_id) AS member_count
  FROM teams t
  LEFT JOIN team_members tm ON tm.team_id = t.id
  LEFT JOIN carbon_accounts ca ON ca.user_id = tm.user_id
  WHERE t.status = 'ACTIVE'
  GROUP BY t.id, t.name, t.avatar_url, t.type
  ORDER BY score DESC, t.created_at ASC, t.id ASC
  LIMIT ?
  ```
- **碳时间窗（scope=week|month|season, metric=carbon）**：把上面 `ca` 的 JOIN 换为已核验订单窗
  ```sql
  LEFT JOIN recycling_orders ro
    ON ro.user_id = tm.user_id
   AND ro.status = 'VERIFIED'
   AND ro.verified_at >= ? AND ro.verified_at <= ?
  -- Select: COALESCE(SUM(ro.carbon_reduction_kg), 0) AS score
  ```
- **积分总量（metric=points, scope=all）**：`LEFT JOIN users u ON u.id = tm.user_id`，`COALESCE(SUM(u.points_balance), 0) AS score`
- **积分时间窗（metric=points, 有窗）**：`LEFT JOIN points_transactions pt ON pt.user_id = tm.user_id AND pt.type='EARN' AND pt.created_at >= ? AND pt.created_at <= ?`，`COALESCE(SUM(pt.amount), 0) AS score`

> GORM 写法：以 `r.db.Table("teams t").Select(...).Joins(...).Where("t.status = ?","ACTIVE").Group("t.id, t.name, t.avatar_url, t.type").Order("score DESC, t.created_at ASC, t.id ASC").Limit(limit).Scan(&rows)` 实现；窗条件用 `Joins` 的 `?` 占位参数注入（**严禁** `fmt.Sprintf` 拼接列名/值）。`AggregateForTeams(ids, ...)` 仅在 WHERE 加 `t.id IN (?)` 复用同一聚合，供管理列表按页聚合。

### 3.3 服务层关键算法

- **窗口解析** `resolveWindow(scope) (start, end time.Time, err)`：
  - `all` → `start=end=零值`（不套窗）
  - `week` → `start = 本周一 00:00(local)`，`end = now`
  - `month` → `start = 本月1日 00:00`，`end = now`
  - `season` → 读 `SysConfig team:season` → `start/end`；未配置则降级为 `all`
- **Tier 计算** `TierOf(rank, total int) string`（GitPool 百分位，P0-5）：
  - `rank <= ceil(0.05*total)` → `S`；`<= ceil(0.20*total)` → `A`；`<= ceil(0.50*total)` → `B`；`<= ceil(0.80*total)` → `C`；否则 `D`。（total=0 时全 D）
- **DeltaVsPrev**：排序后 `entries[i].DeltaVsPrev = entries[i-1].Score - entries[i].Score`（i=0 时为 0）。
- **字段填充**：carbon 指标 → 填 `TotalCarbonReductionKg`；points 指标 → 填 `TotalPoints`（另一字段保持 0）；前端依响应 `metric` 取值（严格满足 PRD §4.1 契约）。

### 3.4 缓存（Q5，进程内，无依赖）

```go
// team_service.go 内联极简缓存
type cacheItem struct { val []TeamLeaderboardEntry; expireAt time.Time }
type teamCache struct {
    mu sync.RWMutex
    m  map[string]*cacheItem
}
func (c *teamCache) GetOrCompute(key string, ttl time.Duration, force bool, compute func() ([]TeamLeaderboardEntry, error)) ([]TeamLeaderboardEntry, error) {
    if !force {
        c.mu.RLock(); it, ok := c.m[key]; c.mu.RUnlock()
        if ok && time.Now().Before(it.expireAt) { return it.val, nil }
    }
    // 写锁保护重算，避免惊群
    c.mu.Lock(); defer c.mu.Unlock()
    if it, ok := c.m[key]; ok && !force && time.Now().Before(it.expireAt) { return it.val, nil }
    v, err := compute(); if err != nil { return nil, err }
    c.m[key] = &cacheItem{val: v, expireAt: time.Now().Add(ttl)}
    return v, nil
}
// key = scope + ":" + metric；TTL = 5*time.Minute；handler 透传 ?force=1。
```

### 3.5 请求/响应契约（严格对齐 PRD §4.1 / §4.2）

- `GET /leaderboard/team?scope=all|week|month|season&metric=carbon|points&limit=50&force=0|1`
  → `{ "scope":"...", "metric":"...", "entries":[ TeamLeaderboardEntry... ] }`
- `GET /teams/mine` → `{ "team_id":N, "entry":TeamLeaderboardEntry, "captain_user_id":N }`（未入队 → `code` 空数组/404）
- `POST /teams/join` body `{ "invite_code":"..." }` → `{ "team":{...}, "role":"member" }`
- `GET /teams/:id/members` → `{ "team_id":N, "members":[ TeamMemberEntry... ] }`
- 后台 `GET /admin/teams?type=&status=&keyword=&page=&page_size=&order_by=&order_dir=` → `{ "total":N, "teams":[ TeamAdminRow... ] }`
- 后台 `POST /admin/teams` body `TeamCreateRequest` → `{ "team":{...} }`
- 后台 `PUT /admin/teams/:id` body `TeamUpdateRequest` → `{ "team":{...} }`
- 后台 `POST /admin/teams/:id/deactivate` → `{ "ok":true }`
- 后台 `GET /admin/teams/:id/members` → 同 C 端成员结构（额外含 `joined_at`）

---

## 4. 程序调用流程（Mermaid 时序图）

### 4.1 `GET /leaderboard/team`（C 端，含缓存命中/未命中）

```mermaid
sequenceDiagram
    autonumber
    participant U as 小程序
    participant H as TeamHandler
    participant S as TeamService
    participant C as teamCache
    participant R as TeamRepository
    participant DB as MySQL

    U->>H: GET /leaderboard/team?scope=week&metric=carbon&limit=50&force=0
    H->>H: 解析 scope/metric/limit/force（requireUserID 可选）
    H->>S: GetTeamLeaderboard(scope,metric,limit,force)
    S->>C: GetOrCompute("week:carbon", 5min, force, compute)
    alt 缓存命中且未过期
        C-->>S: 返回全量排名 []TeamLeaderboardEntry
    else 缓存未命中 / force=1
        S->>S: resolveWindow(scope) → start,end
        S->>R: TeamAggRows(scope,metric,start,end, LIMIT大)
        R->>DB: SELECT ... JOIN team_members ... GROUP BY ... ORDER BY score DESC,created_at,id
        DB-->>R: []TeamAggRow
        R-->>S: rows
        S->>S: 赋 Rank / TierOf(rank,total) / DeltaVsPrev
        S->>S: 填充 TotalCarbonReductionKg 或 TotalPoints
        S-->>C: 存全量排名（带 expireAt）
        C-->>S: 返回全量排名
    end
    S-->>H: 按 limit 切片后的 []TeamLeaderboardEntry
    H->>H: response.Success({scope,metric,entries})
    H-->>U: 200 JSON
```

### 4.2 `GET /admin/teams`（后台，复用聚合 + Apply 范式）

```mermaid
sequenceDiagram
    autonumber
    participant A as 后台
    participant H as TeamHandler
    participant S as TeamService
    participant R as TeamRepository
    participant C as teamCache
    participant DB as MySQL

    A->>H: GET /admin/teams?type=CLASS&keyword=计算机&page=1&page_size=20
    H->>H: dto.ParseListQuery(c) + requireAdmin
    H->>S: ListAdminTeams(q)
    S->>C: GetOrCompute("all:carbon",5min,false,compute)  %% 全局碳排名(拿 Tier/人数/总量)
    C-->>S: map[teamID]→{rank,tier,score,memberCount}
    S->>C: GetOrCompute("season:carbon",5min,false,compute) %% 赛季分
    C-->>S: map[teamID]→seasonScore
    S->>R: ListAdminFilter(q)  %% 复用 Apply：type/status/keyword 过滤+排序+分页
    R->>DB: SELECT * FROM teams WHERE ... ORDER BY <白名单> , id ASC LIMIT/OFFSET
    DB-->>R: []Team (本页)
    R-->>S: teams, total
    S->>R: AggregateForTeams(pageTeamIDs,"all","carbon",零,零)
    R->>DB: SELECT ... WHERE t.id IN (?) GROUP BY ...  %% 本页人数/碳量
    DB-->>R: map[teamID]TeamAggRow
    R-->>S: aggMap
    S->>S: 用 cache 的 tier + aggMap 的 memberCount/score + seasonScore 装饰 TeamAdminRow
    S-->>H: []TeamAdminRow, total
    H->>H: response.Success({total, teams})
    H-->>A: 200 JSON
```

### 4.3 `POST /teams/join`（C 端入队，Q1/Q6 一人一队）

```mermaid
sequenceDiagram
    autonumber
    participant U as 小程序
    participant H as TeamHandler
    participant S as TeamService
    participant R as TeamRepository
    participant DB as MySQL

    U->>H: POST /teams/join {invite_code}
    H->>H: requireUserID + bind JSON
    H->>S: JoinByInviteCode(userID, code)
    S->>R: FindByInviteCode(code)
    R->>DB: SELECT * FROM teams WHERE invite_code=?
    DB-->>R: team|nil
    R-->>S: team|ErrNotFound
    S->>R: FindMember(userID)  %% 一人一队校验
    R->>DB: SELECT * FROM team_members WHERE user_id=?
    alt 已在该队
        R-->>S: member
        S-->>H: ErrAlreadyInTeam (409)
        H-->>U: 400/409 已加入团队
    else 未在队
        S->>R: AddMember(team.ID, userID, "member")
        R->>DB: INSERT team_members(user_id唯一) VALUES(...)
        R-->>S: ok
        S->>C: 失效缓存 "all:*"/"week:*"/"month:*"/"season:*"（成员变化）
        S-->>H: team
        H->>H: response.Success({team, role:"member"})
        H-->>U: 200 JSON
    end
```

---

## 5. 任务列表（有序、含依赖、按实现顺序，标注 P0/P1/P2）

> 优先级映射：P0 = PRD P0-1…P0-7（本迭代核心，最小但完整可交付）；P1 = P1-1…P1-4；P2 = P2-1…P2-3（R11 仅预留扩展点，不实现）。

| 任务 | 名称 | 涉及文件（来自 §2） | 依赖 | 优先级 | 说明 |
|------|------|---------------------|------|--------|------|
| **T1** | 模型 + 迁移 | `model/team.go`（新）；`cmd/server/main.go`、`service/auth_service_test.go`、`contract/contract_test.go`（AutoMigrate 追加） | — | **P0** | 落库 `Team`/`TeamMember`；`team:season` 仅由 T3 读写。确保 `go build` 与单测 `AutoMigrate` 通过。 |
| **T2** | 仓库层 | `repository/team_repository.go`（新）；`repository/list_query.go`（加 `teamAllowedSort`） | T1 | **P0** | 实现 CRUD、`ListAdminFilter`（复用 `Apply`）、成员管理（AddMember/RemoveMember/FindMember/SetCaptain/CountMembers）、`TeamAggRows`/`AggregateForTeams` 聚合 SQL、`GetSeason`/`SetSeason`。 |
| **T3** | 服务层 + 聚合算法 + 缓存 | `service/team_service.go`（新） | T2 | **P0**（P1 接口留痕） | `TeamService` 接口与实现：窗口解析、Tier、DeltaVsPrev、进程内缓存（Q5）、`GetTeamLeaderboard`/`GetMyTeam`/`GetTeamMembers`/`JoinByInviteCode`/`CreateTeam`/`UpdateTeam`/`DeactivateTeam`/`ListAdminTeams`；P1 的 `SetCaptain`/`RemoveMember`/PK/进步徽章留接口或最小实现。 |
| **T4** | Handler + 路由 | `handler/team_handler.go`（新）；`app/app.go`（装配 + 路由） | T3 | **P0** | `TeamHandler` 全部端点；C 端 `leaderboard/team`、`teams/mine`、`teams/join`、`teams/:id/members`；后台 `admin/teams*`。复用 `response.Success/InternalError/BadRequest/Unauthorized` 与 `requireUserID`。 |
| **T5** | C 端团队榜 UI | `pages/Leaderboard.vue`（改）、`pages/TeamLeaderboard.vue`（新）、`pages/TeamDetail.vue`（新）、`api/team.js`（新/改） | T4 | **P0**（P0-6） | tab + scope 下拉；我的团队卡片；队内个人排名；P1-1 分享/PK 占位。 |
| **T6** | 后台团队管理 UI | `views/TeamManage.vue`（新）、`api/team.js`（新/改）、`router/index.js`（改） | T4 | **P0**（P0-7）+ P1-2 | 表格 + 新建/编辑 dialog + 成员 drawer（含队长指定/移除，P1-2）。 |
| **T7** | 测试 | `repository/team_repository_test.go`、`service/team_service_test.go`、`contract/contract_test.go`（新/改） | T2,T3,T4 | **P0**（P0 契约必测）+ P1/P2 预留 | sqlite 内存库验证聚合 SQL、一人一队、Tier/Delta、缓存失效；契约测试断言新端点信封与字段（驱动 `go test` / `pnpm test`）。 |

> 依赖图（Mermaid）：T1 → T2 → T3 → T4 → {T5, T6}；T7 依赖 T2/T3/T4。T5、T6 互不依赖，可并行。

```mermaid
graph TD
    T1[T1 模型+迁移-P0] --> T2[T2 仓库层-P0]
    T2 --> T3[T3 服务+聚合+缓存-P0]
    T3 --> T4[T4 Handler+路由-P0]
    T4 --> T5[T5 C端UI-P0-6]
    T4 --> T6[T6 后台UI-P0-7/P1-2]
    T2 --> T7[T7 测试-P0/P1/P2]
    T3 --> T7
    T4 --> T7
```

> R11 P0 最小可交付 = T1+T2+T3+T4+T5+T6 + T7 中 P0 部分（C 端团队榜、个人队内排名、后台管理、入队）；P1（PK/队长台/进步徽章/赛季归档）在 T3/T5/T6 预留扩展点，可顺延；P2（跨校联赛/奖励/大屏）仅留 `Team.Type=ORG` 与 SysConfig 扩展点，不在 R11 实现。

---

## 6. 依赖包列表

**无新增第三方依赖。** 全部使用既有栈：
- 后端：`gin-gonic/gin`、`gorm.io/gorm` + `gorm.io/driver/mysql`、`github.com/glebarez/sqlite`（测试）、`stretchr/testify`（测试）、`google/uuid`（若生成邀请码，已在仓内）。
- 缓存：标准库 `sync` + `time`（Q5 进程内 stale-cache，不引入 Redis）。
- 前端：既有 `vant`（C 端）、`element-plus`（后台），无新增 npm 包。

> 若 P2-2 发奖需分布式锁防并发，再评估引入（如 `go-redsync`），属后续迭代，不在 R11。

---

## 7. 共享知识（跨文件约定）

- **命名**：DB 列 `snake_case`；JSON 字段 `snake_case`（与 `models.go` 一致）；Go 导出字段 PascalCase + gorm/json tag。
- **响应信封**：统一 `response.Success(c, data)` / `response.InternalError(c, msg)` / `response.BadRequest(c, msg)` / `response.Unauthorized(c, msg...)` / `response.NotFound(c, msg)`（见 `pkg/response/response.go`）。业务错误优先用 `pkg/errcode`（如 `ErrNotFound`、`ErrAlreadyInTeam`）。
- **鉴权中间件**：C 端用 `middleware.AuthRequired()`（取 `c.userID` 经 `requireUserID`）；后台用 `middleware.AdminAuth()`。新端点严格挂在对应路由组（参考 `app.go` L121–162）。
- **分页约定**：`page`（1-based，默认 1）、`page_size`（默认 20，上限 100）、`keyword`、`status`、`order_by`、`order_dir`（白名单 + 默认 `, id ASC` tie-break，见 `dto.ParseListQuery` 与 `repository.Apply`）。团队列表排序白名单 `teamAllowedSort = {name, created_at, member_count, type, id}`（聚合 score 排序走 C 端榜，不走 Apply）。
- **Tier 枚举与阈值**（P0-5，全局唯一实现 `TeamService.TierOf`）：`S`=前 5%、`A`=5–20%、`B`=20–50%、`C`=50–80%、`D`=其余（按 `ceil(pct*total)` 边界，total=0 全 D）。
- **类型/状态枚举**：`Team.Type` ∈ {CLASS, DORM, FREE, ORG(预留)}；`Team.Status` ∈ {ACTIVE, INACTIVE}；`TeamMember.Role` ∈ {captain, member}。
- **聚合口径单一真源**：团队分数只由 `TeamRepository.TeamAggRows`/`AggregateForTeams` 计算（§3.2 SQL），Service/Handler 不得各自写聚合；确保碳=verified 订单、积分=EARN 交易的一致性。
- **缓存失效**：成员变动（入队/退队/转队长）、团队状态变更时，Service 须失效 `scope:metric` 全部相关缓存键（本迭代仅一个实例，直接清对应前缀）。
- **容错**：团队/成员缺失时回退（队名缺头像→空串由前端色块兜底；成员昵称缺失→`用户#id`），不让异常冒泡中断榜单（对齐 `LeaderboardEntry` 既有容错）。

---

## 8. 待明确事项（遗留 open question + 推荐默认值）

| # | 遗留点 | 推荐默认值 / 处理 |
|---|--------|-------------------|
| O1 | **赛季是否允许多个并存 / 归档** | R11 仅一个当前赛季（`SysConfig team:season`）。P1-4 赛季归档后续升 `seasons` 表；本迭代 `season` scope 直接读该配置，未配置则降级为 `all`。 |
| O2 | **入队是否需要队长审核（P1-2）** | R11 P0：邀请码**直接加入**（role=member）。P1-2 队长审核台作为扩展点，审核流程（PENDING/APPROVED）留 `TeamMember.Status` 字段扩展位（本迭代不入库该列，避免迁移；P1 阶段再加）。 |
| O3 | **团队人数上限** | 不强制上限（P0）；后台 drawer 仅展示「当前人数」（PRD §4.2）。如需上限，后续 `Team.MaxMembers` 列。 |
| O4 | **积分总量口径** | 采用 `SUM(users.points_balance)`（与 `User.PointsBalance` 一致，简单单 JOIN）；若发现与个人榜 `SUM(points_transactions.amount)` 偏差，改为 JOIN `points_transactions` 全量求和（语义等价）。本设计两条路径 SQL 均已给出，落地以 `points_balance` 为主。 |
| O5 | **跨校联赛（P2-1）** | R11 **不实现**；`Team.Type=ORG` 已预留枚举值，后续加 `Team.OrgID` 列即可升级为「组织下多队」联赛，无需重构归属模型。 |
| O6 | **奖励下发（P2-2）/ 实时大屏（P2-3）** | 均不在 R11；发奖复用 `PointsTransaction`/`ExchangeOrder` 通道，大屏复用 `dashboard` WebSocket 基线，作为后续迭代。 |
| O7 | **`force` 刷新参数名** | 沿用 `?force=1` 触发缓存失效（下拉刷新）；非 1/缺省不失效。 |
| O8 | **`team:season` 写入入口** | 由后台「团队管理」页扩展（或复用 `configs` 编辑）；R11 若时间紧，可由种子/手动写 `sys_configs` 行，运营后台编辑作为 P1 补强。 |

---

> 本文档为 R11 团队榜唯一架构真源，后续工程师实现须严格对照 §3 接口/SQL 与 §4 时序，并以 §5/T7 测试为验收门禁（`go build/vet/test` 全绿 + `pnpm test` 通过）。
