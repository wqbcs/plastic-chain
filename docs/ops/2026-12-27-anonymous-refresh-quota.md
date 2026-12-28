# 匿名访客不该消耗刷新配额：一次真实的「被踢下线」链

日期：2026-12-27　范围：`backend/internal/app`（`/auth/refresh` 限流）

## 一、怎么发现的

用真实 Chrome（390×844、真实 dev server + 真实后端）逐页扫 C 端，抓 `Network.responseReceived`，
匿名访问 `/map-nearby`、`/leaderboard`、`/challenges`、`/ai` 时看到：

```
[http-401] /api/v1/auth/refresh
[http-429] /api/v1/auth/refresh   ← 第 3 次页面刷新之后
```

`429` 不是「未登录」，是限流。也就是说：**一个没登录的访客，只要刷新几次页面，就把
`/auth/refresh` 的 IP 配额打空了。**

## 二、根因有两层，叠在一起

### 1. 匿名访客每次刷新页面都会打一枪 /auth/refresh

P0-4 之后 access token 只在内存，刷新页面即丢失，前端只能尝试用 HttpOnly Cookie 静默换发。
没登录就没有 Cookie，这一枪注定 401 —— 但它照样计入限流。

### 2. 限流 key 只看请求体，而 P0-4 已经把 refresh token 搬进了 Cookie

`refreshRateKey` 的实现是「解析 body 里的 `refresh_token` 得到 uid，失败回落 IP」。
P0-4 之后 JS 读不到也发不出 refresh token，body 永远为空 → **所有真实换发都落到 `ip:` 这一档**。

于是 AUTHZ-6 当初写的「按用户计数，避免校园 NAT 下整栋楼互相挤占」被悄悄作废了：
一栋宿舍共用一个出口 IP、共用 3 个爆发额度；再叠加匿名访客的无效请求，
真实用户换发拿到 429 → 前端判刷新失败 → 清 token 跳登录。**表现就是随机掉线、要重新登录。**

## 三、改法（最小且不改语义）

1. **限流 key 先看 Cookie**（`pc_rt`），解析出的 uid 才是 key；Cookie 解析失败才回落 IP。
   请求体那条路保留给仍按旧协议传 `refresh_token` 的小程序端。
2. **在限流之前加一道闸门** `rejectAnonymousRefresh()`：既没有 Cookie 也没有 body token
   的请求直接 401（业务码 `40101`）。
   不构成绕过——没有令牌的请求本来就 100% 会失败，它只是不再替注定失败的请求记一笔配额。
   闸门读过 body 后会还原，下游 handler 的 `ShouldBindJSON` 不受影响。

## 四、验证

真实浏览器（真实 dev server + 真实后端）：

| 阶段 | 观察 |
| --- | --- |
| 匿名连刷 6 次 `/login` | `/auth/refresh` 全是 **401**（闸门），**没有 429**（改之前第 3 次就 429） |
| 点「微信一键登录」后进首页 | 正常登录，页面显示用户昵称 |
| 已登录再刷新整页 | `/auth/refresh` 返回 **200**，会话保活，业务请求不再 401 |

单测（`backend/internal/app/refresh_anonymous_guard_test.go`，4 例）：

- `TestRefreshRateKeyUsesCookieToken`：Cookie 换发的 key 必须是 `uid:424242`，不能是 `ip:`（守住 AUTHZ-6）；
- `TestRejectAnonymousRefreshAborts`：匿名请求 401 + 业务码 `40101`，且**没有到 handler**；
- `TestRejectAnonymousRefreshLetsTokenThrough`：Cookie 与旧协议 body 两条路径都放行；
- `TestRefreshGuardRestoresBodyForHandler`：闸门读完 body 必须还原，否则 handler 静默 401。

另：`refreshratekey_bodylimit_poc_test.go` 里那条「匿名 body 无上限读取」的 PoC 仍然 PASS
（上限 4KiB 未改动）。

## 五、留一条经验

限流 key 的「回落 IP」是个安全兜底，但它会把**功能语义**一起兜进去：当凭据载体从 body
换成 Cookie 时，key 函数不改就等于悄悄把「按用户」降级成「按 IP」。
凡是「解析失败就回落 IP」的兜底，都要配一条断言：真实链路（这里是 Cookie）必须命中
非兜底分支，否则兜底会变成常态。
