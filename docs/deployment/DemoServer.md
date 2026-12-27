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


## 三条线怎么走（演示剧本）

项目卖的是「可信溯源」，所以体验站必须能让别人**当场证伪**，而不是看几张漂亮页面。
现在护照（DPP）、证书、溯源源三条线互相可跳，且每条都带深链——看的人自己点，不用讲者代劳。

| 打开 | 看到 | 下一步 |
| --- | --- | --- |
| `/trace?code=SL-LZ-2026-001` | 再生 PET 切片 / GOLD / 3 轮 / 960kg / 减排 192.4kg，三段流转时间线，认证卡下方一条绿字「该批次护照：印章有效，内容未被改动」 | 点时间线「再生生产」上的「打开数字护照」，或点状态条 |
| `/trace?code=SL-LZ-2026-002` | 换一条料：再生 HDPE 颗粒 / SILVER / 800kg / 118.9kg，批次 `SL2026HDPE002` | 同上，跳到另一张护照 |
| `/dpp-scan?batch=SL2026PET001` | 印章有效 / eIDAS 未应用 / 内容完整性有效；产品信息与 GB/T 24067-2024 元数据齐全 | 点「认证 GB/T 24067-2024 CERT-CN-2026-0007」那一行进证书 |
| `/certificate/CERT-CN-2026-0007` | canvas 画出的碳减排证书（192.40kg），可「保存图片」 | 回 `/certificates` 看列表，列表里再点「验证来源批次」回护照 |
| `/dpp-scan?batch=SL2026HDPE002` | 第二张护照（HDPE 批次） | 闭环 |

### 另外三条能自己走的线（不必有账号）

| 打开 | 看到 | 为什么值得放进来 |
| --- | --- | --- |
| `/verifier` | 登录卡下方多一块「任何人都能核验一批料」：输批次号 `SL2026PET001` 或瓶身上的溯源码 `SL-LZ-2026-001` → 「印章与内容都有效」并列出算法名（用溯源码时会先写明「由溯源码 … 定位到批次 …」）；在 8113（篡改态）输同一码 → 「内容完整性无效」；输 `not-a-batch` → 「拿不到证据，不做判定」 | 验证不该要账号。要账号才能问真伪，等于平台自己当唯一裁判。两种码都收，是因为用户手里的往往是溯源码，而核验接口认的是批次号 —— 让人自己换算，等于把门槛从「账号」换成了「懂编码体系」 |
| `/mall` | 三件可兑商品（收纳盒 1200 分·充足 / 笔筒 600 分·紧张 / 文创摆件 1500 分·充足），分类 tab 与后端枚举一致（办公·家居·文创·限量），无商品图时显示主成分占位 | 商城此前是空信封，「暂无商品」看着像没做；库存状态由 `DeriveStockStatus` 同一口径派生，售罄那件故意查不到 |
| `/planets` | 六个星球，地球与新芽已点亮，进度 6.4 / 20 kg 且进度条 32%，下一档写着「解锁 森林 可得 150 积分」 | 这个页面曾经整页白屏（store 缺 action + 页面拿 undefined 求值）。解锁状态现在按碳量现算，不写死 |

**篡改态怎么演**：8112 与 8113 跑同一份构建产物，只差 `--tamper=SL2026PET001`。
在 8113 上打开 `/trace?code=SL-LZ-2026-001`，那条状态条会**直接变红**：
「内容完整性无效（该批次被改动过）」——不用点进护照页才知道。原因写在代码里：
溯源记录里的 `payload_hash` 是签发时的不可变值，所以「内容被动过」只能靠现算印章发现；
溯源页因此主动问一次 `verify`，把结论摆在同屏。再点进护照页，能看到碳足迹已被改成 577.20
而 HMAC 摘要仍是原值——篡改留下的痕迹。

**两条溯源码的哈希都不是写死的**：`trace.json` 只写 `batch_no`，服务端按该批号从启动时
现算的信封哈希里取 `payload_hash`。哈希只有一个来源，篡改开关一动，两条线同时变，
不会出现「一边绿一边红」的自欺欺人。

### 几个为此专门修掉的「静默坏」

| 症状 | 根因 | 现在 |
| --- | --- | --- |
| 溯源页一有真数据就白屏报错 | `api.getSourceProduct` 已 `return res.data`，页面又取一层 `.data`；空信封时代 `{}` 不报错，所以白活一个版本 | 只解一次包，并把「payload 缺 product」当错误抛出 |
| 所有 `van-icon` 空白，连方块都没有 | Vant 的 `@font-face` 第二个 src 指向 `at.alicdn.com`，CSP `font-src 'self' data:` 把它拦掉 | 字体落到 `src/assets/fonts/vant-icon.woff2` 并由 `check_icon_font.mjs` 门禁锁住 |
| 证书页只剩一个「保存图片」按钮，canvas 全空 | 只等 `requestAnimationFrame`，0 尺寸视口/部分 WebView 里它永远不来 | `paintOnce` + 300ms 兜底，谁先到谁画 |
| 商城永远「暂无商品」、自提点抽屉永远空 | `/exchange-items` 与 `/recovery-points` 都落到 `/api/` 兜底回 `data:{}`，前端 `r.items \|\| []` 拿到空数组，控制台一句报错都没有 | 两个端点补 fixture；selftest 断言商城必须 3 件、售罄必须查不到 |
| 「限量限定」这一栏永远是空的抽屉 | 前端自造了一个后端不存在的分类 `ECO`，真正有货的 `ART`/`LIMITED` 反而没有 tab | tab 与 `model.ExchangeItem.Category` 枚举对齐，空态文案明说「已兑完的不会出现在列表里」 |
| 未登录点「立即兑换」提示「积分不足」 | 先比积分再看登录；未登录时缓存没有 user，余额算出来是 0 | 先过登录闸（`redeemGate`），未登录直接带去 `/login?redirect=/mall` |
| `/planets` 整页白屏，只剩「页面出现错误」 | store 缺 `setPlanetState`（TypeError 被 catch 吞掉）＋ 页面把 `state.planets`（undefined）塞进 ref，渲染期 `.find` 抛错 | store 补 action 并归一化输入；`getNextPlanet` 对非数组返回 null；页面失败时给出可见错误态 |
| 直接访问 `/planets` 得到一段 JSON | 新加的端点用 `endsWith('/planets')` 匹配，把前台路由 `GET /planets` 也吃掉了 | 精确匹配 `/api/v1/planets`；selftest 断言该页必须返回带 `<div id="app">` 的 HTML |


| 接口 | 行为 |
| --- | --- |
| `GET /api/v1/recovery-points/near` | 读 `tools/demo-fixtures/recovery-points.json`，按传入 `lat/lng` 算直线距离并升序（`--unauth` 时 401） |
| `GET /api/v1/recovery-points` | 同一份 fixture 的列表态（商城选自提点、投放点下拉都靠它；此前落到兜底回空信封） |
| `GET /api/v1/exchange-items` | 读 `tools/demo-fixtures/exchange-items.json`，按 `ListActive` 口径过滤售罄、按 `DeriveStockStatus` 派生库存状态 |
| `GET /api/v1/planets` | 读 `tools/demo-fixtures/planets.json`，解锁状态按 `current_carbon_kg` 现算（不写死 `is_unlocked`），一并返回该碳量供进度条使用 |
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

## `/map-nearby` 的三层信息（别只看地图）

这一页回答的是三个不同的问题，混在一起看容易误判「做没做全」：

| 层 | 回答什么 | 依赖 |
| --- | --- | --- |
| 地图 + 药丸 | 附近有哪些点、最近的是哪个、几处开放中 | 坐标（未授权定位时徽标显示「—」，不假装 0 m） |
| 材质筛选条 | 「我手上这袋 ABS 该去哪」——选项从当前列表现收集，材料数据里没有的料不出现 | 点位 `accepted_materials`；筛选后地图 marker、列表、计数、开放数**同源**，不允许各说各话 |
| 运营视角（默认收起） | 覆盖到哪、哪里是盲区 | 千舆等时圈与覆盖洞察，属选址/答辩口径；不参与「现在去哪投」的决策 |

三个坑，改这一页时值得先看一眼：

1. **别硬编码材质全集**。`PET/PP/HDPE/ABS` 只是当前 fixture 里出现的料；写死一份全集，用户点到没人收的料只会看到空列表，还以为这片区域没覆盖。
2. **别让筛选只作用于列表**。地图上留着被筛掉的 marker，用户会顺着地图走过去，发现那个点不收。
3. **数据刷新后不要偷偷清掉筛选**。用户会以为筛选按钮失灵；宁可空态明说「附近暂无回收 XX 的点位」。
