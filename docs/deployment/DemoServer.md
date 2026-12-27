# 本地体验站（`tools/demo-server.mjs`）

想给人看 C 端（尤其是 `/map-nearby`）时，不必先折腾 MySQL 与登录态：仓库里带了一个
零依赖的假后端 + 静态托管，一条命令就能复现同一份可点的站点。

```powershell
# 1) 构建 C 端（产物落在 frontend-mini-program/dist）
cd frontend-mini-program
$env:VITE_API_BASE_URL = "/api/v1"
npx vite build

# 2) 起体验站
cd ..
node tools/demo-server.mjs --dist=frontend-mini-program/dist --port=8099
# → http://localhost:8099/map-nearby
```

参数与环境变量：

| 参数 | 环境变量 | 默认 | 说明 |
| --- | --- | --- | --- |
| `--dist=` | `SL_DIST` | `frontend-mini-program/dist` | 静态产物目录 |
| `--port=` | `SL_PORT` | `8099` | 监听端口 |
| `--unauth` | `SL_UNAUTH=1` | 关 | 让 `/recovery-points/near` 返回 401，用于验收「需要登录」这一态 |
| `--selftest` | — | — | 起临时端口自检三条接口后退 0/1，可当门禁用 |

## 它实现什么

| 接口 | 行为 |
| --- | --- |
| `GET /api/v1/recovery-points/near` | 读 `tools/demo-fixtures/recovery-points.json`，按传入 `lat/lng` 算直线距离并升序（`--unauth` 时 401） |
| `POST /api/v1/auth/refresh` | 发一个假 token，让未登录也能进受保护页面 |
| `POST /api/v1/recycling-orders/submit` | 与 `backend/internal/service/dispatch_service.go` 的 `recommendAll` 同口径派单（ACTIVE → 剩余容量 → 接受该材质 → 距离升序） |
| 其它 `/api/*` | 一律返回空信封 `{code:0,data:{}}` |
| 其它路径 | 托管 dist；找不到文件回落到 `index.html`，支持 `createWebHistory` 的前端路由刷新 |

## 边界（务必看清）

- 这是**开发/演示**用的假后端，不校验 token、不落库、不做幂等与限流。
- 关掉 `--unauth` 时它**不代表真实鉴权口径**：真实后端的 `/recovery-points/near` 在鉴权组里，
  匿名必然 401。想看真实口径就加 `--unauth`，或者去跑真后端。
- 想要真数据、真登录、真派单，用 [`LocalDevDatabase.md`](./LocalDevDatabase.md) 那条路
  （`scripts/db/bootstrap_local.sql` → `go run ./cmd/seedpoints` → `go run ./cmd/server`）。
- 示例点位来自高德千舆实测的 3 条 GCJ-02 坐标，与 `backend/cmd/seedpoints` 一致；
  改 fixture 时请同步播种逻辑，否则体验站与真实库会对不上。
