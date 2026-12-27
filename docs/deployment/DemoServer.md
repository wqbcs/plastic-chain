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
| `--selftest` | — | — | 起临时端口自检 12 项（含篡改转红、GS1 解析、QR 必须 404）后退 0/1，可当门禁用 |
| `--latency=` | `SL_LATENCY` | 0 | 每个响应注入固定延迟（毫秒），模拟弱网 RTT |
| `--bandwidth=` | `SL_BANDWIDTH` | 0 | 响应体按 KB/s 慢速分块下发，模拟弱网带宽 |
| `--tamper=` | `SL_TAMPER` | 空 | 指定批次号，启动时把该批次碳足迹 ×3 且**不重算印章**，用于演示「内容被改 → 验证转红」 |

## 数字产品护照链路（`/dpp-scan`）

体验站里地图和投放早已可点，但护照/证书这条**项目宣称的核心价值**一直是死的：`/api/*`
一律回空信封，扫码页只能看到「无护照数据」。2026-12-27 起补齐三段，且**判定全部现算**。

| 接口 | 行为 |
| --- | --- |
| `GET /api/v1/open/cert/chain/dpp/:batch_no` | 返回护照视图（字段与后端 `BatchPassportView` 同名同义） |
| `GET /api/v1/open/cert/chain/dpp/:batch_no/verify` | 用**当前**记录重算信封哈希 + HMAC 印章，与签发值比对，输出 `seal_valid / content_valid / eidas_status / valid` |
| `GET /api/v1/open/cert/chain/dpp/resolve/*uri` | 从 GS1 Digital Link 里捞出批号（支持 `/01/gtin/10/batch`、后端实际用的 `/01/gtin/254/batch`） |
| `GET …/:batch_no/qr` | **显式 404**：真后端用 `skip2/go-qrcode` 出 PNG，体验站没有编码器。回 404 让页面显示「二维码由签发端生成」，而不是落到 `/api/` 兜底回 200 JSON 被 `<img>` 当图片（那是静默坏图） |

**为什么印章要在 Node 侧真算**：后端 `VerifyDPP` 的注释已经写明「早前一版对每条批次都返回写死
`true`，让面向消费者的扫码页变得毫无意义，永不复现字面量 true」。所以体验站不许写死
`seal_valid: true`：`tools/dpp-seal.mjs` 与 Go 侧 `certseal` 字节级对齐——
`payload_hash = sha256(canonical envelope)`，`seal = HMAC-SHA256(key, frame(algo, seq=0, prev="", cert="", payload_hash))`，
每个字段前置 8 字节大端长度防字段边界碰撞。

**回归锚点（改任一侧都必须保持）**：

| 批次 | PAYLOAD_HASH | SEAL |
| --- | --- | --- |
| `SL2026PET001` | `0b22aa8228d02cda730ddc02b171d0dcbad609d9e805b380243346bc8e2ad9fe` | `64692b948006deab48f8991d7c514f7598812f3ffc80a48ff6fb404c8b5bdee9` |

核对方法：Go 侧临时建 `backend/internal/service` 测试打印 `buildEnvelope` + `certseal.New(key).Seal(...)`，
与 `node -e "import('./tools/dpp-seal.mjs')…"` 的输出逐字比对，完事后删掉临时测试。

**两种演示态**（同一个构建产物，只差一个参数）：

```powershell
node tools/demo-server.mjs --dist=frontend-mini-program/dist --port=8112
node tools/demo-server.mjs --dist=frontend-mini-program/dist --port=8113 --tamper=SL2026PET001
```

8113 上同一批次会显示：碳足迹 577.20（被改过）、HMAC 摘要仍是原值、印章与内容完整性双双「无效」——
这就是「护照上的数字不能被人改一行还不被发现」。

`eidas_status` 在体验站恒为 `absent`（eIDAS 需真实 RSA 证书与私钥，不做）。页面因此把这一层
显示成**「未应用」**，而不是旧文案的「未配置/无效」：未应用 ≠ 印章错，混在一起会让看护照的人误判。


## 它实现什么

| 接口 | 行为 |
| --- | --- |
| `GET /api/v1/recovery-points/near` | 读 `tools/demo-fixtures/recovery-points.json`，按传入 `lat/lng` 算直线距离并升序（`--unauth` 时 401） |
| `POST /api/v1/auth/refresh` | 发一个假 token，让未登录也能进受保护页面 |
| `POST /api/v1/recycling-orders/submit` | 与 `backend/internal/service/dispatch_service.go` 的 `recommendAll` 同口径派单（ACTIVE → 剩余容量 → 接受该材质 → 距离升序） |
| `GET /api/v1/open/cert/chain/dpp/*` | 护照内容 / 联合验证 / GS1 解析，见下节「数字产品护照链路」 |
| 其它 `/api/*` | 一律返回空信封 `{code:0,data:{}}` |
| 其它路径 | 托管 dist；找不到文件回落到 `index.html`，支持 `createWebHistory` 的前端路由刷新 |

## 弱网首屏基线（`--latency` / `--bandwidth`）

**为什么要在服务端做节流**：浏览器侧真正的网络节流要走 CDP `Network.emulateNetworkConditions`，本机的浏览器通道不支持（`UNSUPPORTED_CAPABILITY`）。服务端注入对任何浏览器都生效、数字可复现，是当前环境下唯一能拿到「弱网下多久能看见点位」的可靠做法。它模拟的是「首屏资源 + 接口都慢」的合成场景，**不等同于真实 4G 波形**，用来做同机同版本的回归对比。

**量什么**：`/map-nearby` 在 `load()` 完成时打 `performance.mark('sl:map-points-ready')`（一次导航只记第一条）。这个点比 FCP/LCP 更接近用户感受——用户看到骨架屏不算「能用」，点位出来才算。取数：

```js
performance.getEntriesByName('sl:map-points-ready')[0].startTime   // 相对 navigationStart 的毫秒
```

**基线（2026-12-27，本机同一次构建，三次取中位）**：

| 场景 | TTFB | DOMContentLoaded | load | 点位就绪 |
| --- | --- | --- | --- | --- |
| 本地直连（8099） | 356 ms | 706 ms | 747 ms | **1555 ms** |
| `--latency=300 --bandwidth=200`（8110） | 328 ms | 1862 ms | 2255 ms | **2917 ms** |

读法：弱网额外代价约 **+1.36 s**，其中约 0.3 s 是固定 RTT、其余是 vendor 分包与接口排队。要压这段，方向是接口并行与分包预取，不是继续抠图标。

**它为什么不做成 CI 硬门禁**：同一份代码在不同机器上点位就绪能差出 2–3 倍（CPU、磁盘、浏览器版本），硬门禁会变成随机红。CI 守的是**字节口径**（`check_first_screen_budget.mjs`），时间口径留在这里做人工回归：改完首屏相关代码，跑上面两组数字，和这张表比。

## 边界（务必看清）
- 这是**开发/演示**用的假后端，不校验 token、不落库、不做幂等与限流。
- 关掉 `--unauth` 时它**不代表真实鉴权口径**：真实后端的 `/recovery-points/near` 在鉴权组里，
  匿名必然 401。想看真实口径就加 `--unauth`，或者去跑真后端。
- 想要真数据、真登录、真派单，用 [`LocalDevDatabase.md`](./LocalDevDatabase.md) 那条路
  （`scripts/db/bootstrap_local.sql` → `go run ./cmd/seedpoints` → `go run ./cmd/server`）。
- 示例点位来自高德千舆实测的 3 条 GCJ-02 坐标，与 `backend/cmd/seedpoints` 一致；
  改 fixture 时请同步播种逻辑，否则体验站与真实库会对不上。
