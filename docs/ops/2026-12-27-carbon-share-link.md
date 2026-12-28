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

1. 分享卡 QR 尚未画进去：`SharePoster` 是纯 canvas，后端有 `skip2/go-qrcode`，但还没有
   「把分享链接转成 QR 贴进海报」的端点或绘制步骤。当前分享靠复制链接传播。
2. 分享页不返回昵称（有意为之，见 ADR-035 后果段）。
3. 演示账号（游客）碳数据为 0，实测海报与落地页都会显示 `0.0`；真实数据验证使用的是
   后台为真实用户代签的令牌。
4. 默认有效期 7 天是常量（`shareTTLDefaultSeconds`），若产品要「1 天」需改常量并同步文案。
