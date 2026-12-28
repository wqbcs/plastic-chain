# ADR-035 匿名公开读通道与可验证碳分享链接

- 状态：接受
- 日期：2026-12-27
- 相关：ADR-034（碳核算口径披露）、`docs/audit/2026-12-27-orphan-route-triage.md`

## 背景

S-04 碳分享链路存在两个「从来不可能成功」的死点，且都不是配置问题：

1. **分享读接口只认 header**。`middleware.ShareTokenAuth` 从 `Authorization: Bearer` 取令牌，
   而 `GET /api/v1/share/carbon/:token` 是印在分享卡上给人扫的链接 —— 浏览器地址栏导航
   不会带任何 header，所以扫码必然 401。也就是说「分享出去让对方看我的碳账本」
   从未跑通过一次。
2. **签发口要求了不存在的身份**。`POST /api/v1/admin/share-tokens` 挂在 `AdminAuth` 组下，
   中间件只写 `admin_id`，而 handler 的 `Create` 调 `mustUserID(c)` 读 `user_id` ——
   该路由 100% 401，没有任何人能拿到 token。

此外前端还有一个隐藏陷阱：C 端请求通道在 401 时会 `refresh → clearTokens → redirectToLogin`。
分享页的访客本来就不是本平台用户，一旦链接失效，他会被「莫名踢到登录页」，
而正确语义是「这条链接失效了」。

## 决策

### 1. 分享令牌支持路径参数（兼容 header）

`ShareTokenAuth` 先读 `c.Param("token")`，为空再回落 `Authorization: Bearer`。
两条路都走同一个 `ShareTokenService.Lookup`（校验 `IsActive()`），失败统一回
`errcode.ShareTokenInvalid`。`Verify` 复用 `Lookup`，避免双份判定漂移。

### 2. 用户自助签发，后台为管理口

新增 `POST /api/v1/carbon-accounts/me/share-token`（C 端登录态 + 5/min 用户级限流）：
TTL 夹在 `[1h, 7d]`，默认 7 天，返回 `token / scope / ttl_seconds / expires_at / share_path`。
后台 `POST /admin/share-tokens` 改为从 body 取 `user_id`（缺则 400），
语义变成「管理员代签」，不再是「管理员本人当用户」。

### 3. 请求层新增 `anonymous` 通道

`RequestOptions.anonymous = true` 时：不注入 C 端令牌；401 不触发刷新、不跳登录，
原样抛给调用方判语义。分享落地页与 `/open/carbon/methodology` 都走这条通道。
这是**通道级**决策而不是页面级兜底：哪个页面再去 catch 401 都无法阻止 `redirectToLogin`
已经发生的副作用。

### 4. 前端落地页与入口

- `/share/carbon/:token` 免登录只读页：碳数字、失效时间、授权范围说明（能读什么 /
  不含什么）、失效态文案（不提供「重试」，因为重试不会改变结论）。
- `MyImpact` 分享区加「生成可验证链接 → 复制 / 打开看看」，与既有分享卡并存：
  卡是给人看的图，链接是给人核对的数据。
- H5 端 `SharePoster` 补 HTML 版海报预览（同文案），并隐藏只有小程序才能生效的
  「生成分享卡」导出按钮 —— 之前 H5 里是一块 375×667 的空 canvas。

## 为什么值得做

- 「分享」在塑链里是增长闭环的一环，但只有**可被第三方核对**的数字才有传播价值；
  一张无法验证的图等于自说自话，也容易被质疑漂绿。
- 修的是两处**结构上不可能成功**的代码，不是概率性缺陷；不修的代价是这条链路永久闲置。
- 匿名通道同样保护公开护照这类端点，属于基础设施级修正。

## 后果

- 链接默认 7 天、上限 7 天（`clampShareTTL`），过期即失效；撤销走 `DELETE /admin/share-tokens/:token`。
- 分享页不展示昵称/手机号（后端也不返回），只写「分享者主动公开了累计减碳量」。
  若产品后续要「朋友圈看到是谁」，需后端补脱敏昵称字段，前端不自行拼装。
- 分享页出现 404/401 一律解释为「链接失效」，只有网络/5xx 才走错误态与重试。

## 补记：海报二维码（同日）

分享卡上若无码，海报与链接仍是两张皮 —— 图被转发出去，看的人还得手动抄地址。
因此新增 `GET /api/v1/open/qr/share-link?content=`（`dppPublic` 组，沿用 20/min IP 限流）：

- 只接受**绝对 http(s) 且路径以 `/share/` 开头**的内容，其余 403。这个端点是公开的，
  若放开任意 content 就等于对外提供一个开放二维码生成器，会被拿去印别站的码。
- 不复用 `GenerateBatchQR`（后者的内容是写死的 GS1 Digital Link），避免 DPP 契约含糊。
- H5 的 HTML 海报渲染该图；小程序 canvas 端**暂不画**二维码（需先下载图片再 `drawImage`），
  宁可没有，也不留一个扫不出来的空方框。

## 验证

- 后端：`go test ./internal/handler -run ShareToken`、`go test ./internal/middleware -run ShareToken`
  覆盖路径令牌、无 header 读取、TTL 夹紧、未登录 401、管理代签缺 `user_id` → 400。
- 前端：`src/tests/SharedCarbon.test.js`（6 例）、`src/tests/apiAnonymous.test.js`（3 例）。
- 实测：后台为真实用户（6.40 kg）签发 → 无登录态打开落地页，屏幕数字与
  `GET /share/carbon/<token>` 返回值一致，无昵称、无登录提示、无横向溢出；
  失效令牌落入「链接已失效」且页面无「重试」；登录后在 `MyImpact` 签发并复制成功（toast「链接已复制」）。
