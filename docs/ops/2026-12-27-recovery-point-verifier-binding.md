# 回收点运营化：新建点位 + 配置核验员（2026-12-27）

## 起因：闭环断在「没有人能核销」

塑链的核心链路是 **投递 → 核验 → 积分**。前两段和后一段都有界面与数据：
C 端能拍照识别、能下单拿到核销码；积分能进账、能兑换；商城也能兑。
唯独中间的**核验员**——那个拿着手机扫核销码把「已投递」变成「积分」的人——
在产品里没有账号来源。

实测口径（本机 dev 库，改动前）：

```sql
SELECT id, contact_phone, manager_user_id FROM recovery_points;
-- 4 行，contact_phone 全为空，manager_user_id 全为 0
```

而 `AuthHandler.MLogin` 的查找键就是 `contact_phone`：

```go
point, err := h.recoveryRepo.FindByContactPhone(req.Phone)
if err != nil { response.Unauthorized(c, "invalid phone or password") }
```

**结论：M 端在真实数据下 100% 登不进。** `CreateRecoveryPoint` 虽然收
`manager_user_id` / `contact_phone`，但管理员手里拿不到可登录的口令——
`password_hash` 只能手工写库。核验员的账号，产品自己造不出来。

## 本轮改动

### 1. 后端：一条接口把「造账号 + 绑点位 + 交口令」做完

`POST /api/v1/admin/recovery-points/:id/verifier`
body `{phone, password?, reset_password?}`

行为约定：

| 场景 | 结果 |
| --- | --- |
| 手机号无账号 | 新建 `role=manager` 用户（`open_id = "mgr:"+phone`，与微信访客分域），返回 12 位初始口令 |
| 手机号已有 manager | 复用账号、**不动口令**，除非 `reset_password=true` 或显式给 `password` |
| 手机号是平台管理员 | 409，绝不把 admin 改造成核验员 |
| 手机号已绑另一个点位 | 409，并在报错里点名被占用的点位 |
| 手机号命中多个账号 | 409，要求先清重复 |
| 点位不存在 / 手机号非法 / 口令 <8 位 | 404 / 400 / 400 |

设计要点：

- **初始口令只出现一次**。库里只有 bcrypt，之后无法再取；界面必须当场显示。
- **一号只能挂一个点位**：M 端按手机号找点位，一号多点会让「登录到哪个点」
  变成取决于数据库顺序的运气。
- `UpdateFields` 用 map 更新，不用 `Save` 整行：`Save` 会把调用方手里过期的
  struct 全量写回，静默覆盖期间别人改过的库存。
- 自动口令剔除 `0/O/1/l/I`，因为它要在线下被念给门店负责人。

### 2. 后端：`FindByPhone` 不接受歧义

`phone` 列上没有唯一索引（C 端注册不强制手机号），所以不能用 `First`
（会随机挑一个）。只接受唯一命中，多个命中返回 `ErrInvalidParam`。

### 3. seeddemo：演示点位带上核验员

`--apply` 会建 `13900000001 / Verifier@2026`（`role=manager`）并绑到演示点位；
`--clean` 一并回收。这样本机才能真跑 M 端这一段。

### 4. 后台界面：回收点从「只读列表」变成可运营

`/recovery-points` 原先只有一个四列表格。现在：

- 顶部横幅直说缺口：`N 个点位还没有可登录的核验员账号`；
- 「核验员」列用标签区分 **已配置（显示手机号）/ 绑定不完整 / 未配置 / 点位停用**；
  「绑定不完整」（只有手机号或只有账号）比「未配置」更危险——看起来配过了；
- 「新建点位」抽屉接上一直存在但没人调用的 `POST /admin/recovery-points`；
- 「配置核验员」抽屉：手机号 + 可选初始口令 + 重置开关，成功后当场显示
  一次性口令块。

同时修掉一个类型谎言：`RecoveryPoint` 类型写的是 `latitude/longitude`，
后端 JSON tag 实际是 `lat/lng`，界面读 `row.lat` 才能拿到值。

## 验证

- 新增 11 例 handler 用例（建号 / 复用不换口令 / 显式重置 / 升级普通用户 /
  拒 admin / 拒一号多点 / 点位不存在 / 脏手机号 / 口令过短 / 歧义账号 /
  建号失败不绑点位）。
- 后台 vitest 8 文件 98 例（新增 `utils/verifier.js` 9 例 + 2 例 API）。
- 真进程 e2e（`scripts` 外的一次性探针）：
  游客登录 → 预估 → 下单拿到核销码 → 核验员手机号登录 → 扫码核销 →
  积分 `50 → 92` → 投递记录可查 → 重复核销 `409`。
- 后台 API 行为：同号重复绑定 `created=false` 且不返回口令；未知点位 404；
  一号多点 409；非法手机号 400；所有被拒请求均不改库（前后快照比对）。
- UI：`/recovery-points` 截图确认横幅、标签、列宽无重叠（之前坐标列被右侧
  固定操作列压住 36px，已把坐标列移出本页）；抽屉截图确认四个字段与提示文案。

## 仍然开放

- 没有「解除绑定」入口：点位换人时需要先把旧账号从 point 上摘下来（当前只能改绑到新手机号）。
- 核验员账号的密码重置目前只能由平台管理员在后台做，点位店主自己没有找回路径。
- 后台「回收点」页仍无停用/恢复点位的操作（后端 `status` 只在创建时可设）。
