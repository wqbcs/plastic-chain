# 碳分享落地页上线记录（2026-12-27）

对应 ADR-035。记录这一轮改动落在哪些文件、如何自检、以及已知边界。

## 改了什么

### 后端

| 文件 | 改动 |
| --- | --- |
| `internal/middleware/share_token_auth.go` | 令牌优先取 `c.Param("token")`，为空再回落 `Authorization: Bearer`；统一 401 体 |
| `internal/service/share_token_service.go` | 新增 `Lookup(token)`（含 `IsActive()` 校验），`Verify` 复用之 |
| `internal/handler/share_token_handler.go` | 新增 `MintSelf`、`clampShareTTL`、`mintPayload`；`Create` 改从 body 取 `user_id`；`UserCarbon` 返回 `carbon_kg/scope/expires_at/share_path` |
| `internal/app/app.go` | 挂 `POST /carbon-accounts/me/share-token`（5/min，按 user_id 计）；`share` 组加 30/min IP 限流 |

### 前端

| 文件 | 改动 |
| --- | --- |
| `src/api/index.ts` | `RequestOptions.anonymous`：不注入令牌、401 不刷新不跳登录 |
| `src/api/carbon.ts` | `mintShareLink` / `getSharedCarbon`；公开读走匿名通道 |
| `src/pages/SharedCarbon.vue` | 新页 `/share/carbon/:token`：数字 + 有效期 + 授权范围 + 失效态 |
| `src/pages/MyImpact.vue` | 分享区加「生成可验证链接 / 复制 / 打开看看」；H5 隐藏无法工作的导出按钮 |
| `src/components/SharePoster/SharePoster.vue` | H5 分支渲染同文案 HTML 海报（原先是一块空 canvas） |
| `src/router/index.js` | 注册 `shared-carbon`（免登录） |
| 四语 `locale/messages/*.js` | `sharedCarbon.*` 20 键 + `route.shared_carbon` |

### 测试

- `backend/internal/handler/share_token_mint_test.go`（新）：未登录 401、默认 TTL、夹紧（60→3600 / 0→604800 / 99999999→604800 / 7200→7200）、`UserCarbon` 四键披露、`Create` 缺 `user_id` → 400。
- `backend/internal/middleware/auth_test.go`：路径令牌 200、非法路径令牌 401。
- `frontend-mini-program/src/tests/SharedCarbon.test.js`（新，6 例）。
- `frontend-mini-program/src/tests/apiAnonymous.test.js`（新，3 例）。

## 自检记录

```
go test ./internal/handler -run ShareToken   → ok
go test ./internal/middleware -run ShareToken → ok
npx vitest run                               → 76 文件 / 851 例全过
npm run build                                → 通过
node scripts/check_*.mjs（18 条）            → 全 PASS
```

实测（headless Chrome + CDP，390×844，中文）：

| 场景 | 结果 |
| --- | --- |
| 无登录态打开真实令牌 | 显示 `6.4 kg CO₂e`，与后端 `carbon_kg` 一致；无昵称、无登录提示；`overflowX=0` |
| 失效令牌 | 「链接已失效」，页面无「重试」按钮 |
| 登录后在 `MyImpact` 签发 | 拿到 URL、复制成功（toast「链接已复制」）、`expires_at` 显示到分钟 |
| 打开刚生成的链接 | 正常渲染，`invalid=false` |

## 已知边界

1. 小程序 canvas 端暂不画二维码：`SharePoster` 的 canvas 分支仍只画文字，
   QR 只在 H5 的 HTML 海报里渲染。小程序要做需先下载图片再 `drawImage`（未实现）。
2. 分享页不返回昵称（有意为之，见 ADR-035 后果段）。
3. 演示账号（游客）碳数据为 0，实测海报与落地页都会显示 `0.0`；真实数据验证使用的是
   后台为真实用户代签的令牌。
4. 默认有效期 7 天是常量（`shareTTLDefaultSeconds`），若产品要「1 天」需改常量并同步文案。

## 海报二维码（同日追加）

| 文件 | 改动 |
| --- | --- |
| `internal/handler/qr_handler.go` | 新增 `GenerateLinkQR`：只编码 `/share/` 前缀的 http(s) 地址，512 字节上限，带 1 天缓存头 |
| `internal/app/app.go` | `dppPublic.GET("/qr/share-link", qrHandler.GenerateLinkQR)` |
| `internal/handler/qr_handler_link_test.go`（新） | 空/非绝对/javascript/超长 → 400；外部站点 → 403；分享链接 → 200 且 PNG magic |
| `src/api/base.ts`（新） | `API_BASE_URL` 单一真相源（`@/api` 在测试里被整体 mock，命名导出拿不到） |
| `src/api/carbon.ts` | `shareQrUrl(shareUrl)` 拼出二维码图片地址 |
| `src/components/SharePoster/SharePoster.vue` | 新增 `qr` prop，H5 分支渲染 `.pf-qr`；未传则不画 |
| `src/pages/MyImpact.vue` | `shareQr` computed，仅在拿到链接后传入 |

实测：`/open/qr/share-link` 对合法分享链接返回 `200 image/png`（446 B），
对 `https://evil.example/x` 返回 403；`MyImpact` 海报内 `.pf-qr` 的 `src` 指向该端点
且 `naturalWidth > 0`（真的加载出来了）。

## 分享流量的落点（同日追加）

看分享的人不是老用户，CTA 不该回首页让他再找一遍入口：

| 状态 | CTA | 去向 |
| --- | --- | --- |
| 链接有效 | 我也去回收塑料 | `/map-nearby`（免登录可看点位，投放时才要求登录） |
| 链接失效 | 去看我的碳数据 | `/my-impact`（`requiresAuth`，未登录由路由守卫接走） |

两条落点都有单测钉住（`SharedCarbon.test.js` 的「有效链接的 CTA 直达 /map-nearby」与
「失效页的 CTA 指向自己的碳账本 /my-impact」），避免以后改文案时把去向改掉。
