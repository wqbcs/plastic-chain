# ADR-030：附近回收点地图渲染选型——Leaflet + 高德 GCJ-02 瓦片，按需加载不进主包

- 状态：已采纳（2026-12-25）
- 关联：`docs/R12-second-wave-ARCHITECTURE.md` Q2（原裁定「零额外 SDK，自绘 marker」）、`docs/R14-improvement-roadmap.md` FE-9
- 影响范围：`frontend-mini-program/src/components/PointMap.vue`、`pages/MapNearby.vue`、`utils/{geo,coord,mapMarker}.js`、`api/map.ts`

## 1. 问题

R12 Q2 的原始裁定是「小程序原生 `wx.getLocation` + `wx.openLocation`，地图渲染用原生组件/自绘 marker，零额外 SDK」。落地结果是：**地图从来没有被真正渲染过**。`MapNearby.vue` 只有一张渐变卡 + 一个 `van-icon` 定位图标，没有底图、没有 marker、没有「我的位置」。

这不是「差一点」，而是模块的核心承诺没有兑现：用户到这一页想知道的唯一一件事是「我附近哪个点在哪儿、多远、走过去怎么走」，而页面只有一列文字。

同时暴露两个连带缺陷：

1. **定位缺失被伪装成「在几内亚湾」**：非微信环境 `wx.getLocation` 不存在，旧代码用 `(0,0)` 兜底请求后端，haversine 从 0°N/0°E 起算，兰州到那里的距离约 1.1 万公里，页面如实显示「11126.3 km」，排序全是噪声。
2. **库里没有点位**：`recovery_points` 建表但无种子数据，页面永远空态。

## 2. 可选方案

| 方案 | 代价 | 否决理由 |
| --- | --- | --- |
| A. 继续自绘 marker（无底图） | 0 依赖 | 「点位在城市的哪个方位」完全无法表达；等于没做地图 |
| B. 自研瓦片引擎（瓦片数学 + 拖拽缩放 + 投影） | 约 600–900 行自维护代码 | 重复造一个成熟了 15 年的轮子；且平移手感、惯性、缩放级别切换都会成为长期维护债 |
| C. 高德 JS API 2.0（官方） | 需申请 Key + 安全密钥 + 域名白名单 | 演示/答辩环境要额外跑一套账号与白名单流程，且把「能不能出图」绑在一个需要审批的外部凭据上 |
| **D. Leaflet + 高德 GCJ-02 栅格瓦片（采纳）** | 1 个 BSD-2 依赖，按需加载 | 无 Key 即可出图；Leaflet 是「瓦片 + marker + 视野自适应」这件事的公认最优解 |

## 3. 裁定

采用 **D**，并配套三条硬约束：

1. **坐标系统一为 GCJ-02**。微信 `getLocation({type:'gcj02'})` 与高德地理编码都返回 GCJ-02；浏览器 `navigator.geolocation` 返回 WGS-84，必须经 `utils/coord.js` 转换后再上地图。底图选高德瓦片而不是 OSM，正因为 OSM 是 WGS-84 —— 混用会整体偏 300–700 米，用户按点位走过去会找不到。
2. **不进主包**。`PointMap.vue` 用 `defineAsyncComponent` 懒加载，Leaflet 与瓦片 CSS 只在进入本页时下载，主包体积红线（≤2MB）不受影响。
3. **不因为引入地图就伪造数据**。没有定位时前端不传坐标，后端 `distance_m=null`，页面显示「—」并说明原因；点位集合由 `cmd/seedpoints` 幂等播种（仅表为空时），坐标取高德实测值。

## 4. 后果

- 正面：地图真正可用（底图 / marker / 我的位置 / 视野自适应 / 弱网降级提示），零 Key 依赖，主包零增长，依赖许可证宽松（BSD-2）。
- 负面：多一个需要随版本升级的第三方库；高德栅格瓦片属于业务方需自行确认授权的底图来源，**正式对外发布前应换成自购 Key 的高德 JS API 或已授权的瓦片服务**（本 ADR 只解决「现在能出图且坐标系正确」，不解决商用授权）。
- 已放弃：R12 Q2 中「零额外 SDK」的字面约束。原因是它导致的功能缺失（地图不存在）比一个 42KB 的宽松许可证依赖更严重；约束的目的是控制体积与合规风险，而这两点在按需加载 + BSD-2 下均已守住。

## 5. 落实与验证记录（2026-12-25）

第 2 条硬约束在第一次构建时**并未真正达成**，记录如下以免后续重犯：

- 现象：`vite build` 后 Leaflet 落在 `vendor-*.js`（1,328.40 kB，命中 `leaflet`），而该 chunk 由入口静态引入 —— 等于「懒加载了组件，却仍把地图库放进首屏」。
- 根因：`vite.config.js` 的 `manualChunks` 只有一个兜底分支（`node_modules` 非 vue/vant 一律归 `vendor`），没有为 Leaflet 单列规则；Rollup 按 chunk 归属而非引用关系决定是否随入口预加载。
- 修法：`manualChunks` 增加 `node_modules/leaflet` → `vendor-leaflet` 一条前置规则。
- 结果（同一台机器，重新构建后核对 `dist/index.html` 与入口 chunk）：`vendor-leaflet-*.js` 149.81 kB（gzip 43.45 kB）、`vendor-*.js` 由 1,328.40 kB 降到 1,176.43 kB；`index.html` 的 `modulepreload` 只列 `vendor-vue` / `vendor` / `vendor-vant` / `main`，入口 chunk 内检索 `leaflet` 为 False —— 地图库只随 `PointMap` 异步 chunk 下载。

真实渲染验证（不依赖 MySQL/后端进程）：用 `dist` 产物加一层临时静态服务器（`/api/v1/recovery-points/near` 返回本 ADR 记录的三条 GCJ-02 坐标，其余接口一律 200），在浏览器里直接打开 `/map-nearby`：

- 高德瓦片真实出图：8 张 `.leaflet-tile` 全部 `naturalWidth > 0`，样本 `https://webrd03.is.autonavi.com/...style=8&x=12913&y=6429&z=14`（兰州纬度、14 级）；
- 3 个 marker 落位，列表 3 条与地图一一对应；
- 无定位时页面文案为「未获取到定位，先展示全部点位（不显示距离）」，距离列与「最近」统计显示 `—` —— `distance_m=null` 的诚实降级在真实 DOM 里成立，没有再出现 `11126.3 km`。

浏览器定位（`navigator.geolocation`）在本机验证环境里停在权限询问、无法授予，因此「有定位 → 距离排序」这一段只有单测覆盖（`coord` / `mapMarker` / `MapNearby` / `geo` 共 56 例），未取得真机截图；这是本次验证的唯一缺口。

### 5.1 补记：定位被拒时按钮「像没反应」（2026-12-25 二次修）

真机体验第一轮反馈：「点了没反映」。实测复现：浏览器里 geolocation 被阻止后，`getCurrentPosition` 立即走 error 回调，`locate()` 秒回 null，页面重渲染成**完全一样**的提示条——用户看到的是一次零反馈的点击。

三处改法（都属于「不撒谎 + 可行动」，不是加装饰）：

1. `utils/geo.js` 新增 `locateWithReason()`，把失败归一成 `denied / unavailable / timeout / unsupported / invalid` 四类原因（W3C `code 1/2/3` 与微信 `errMsg` 各自映射），`locate()` 保留为薄封装。原因不同，用户能做的事完全不同：去权限里允许、开定位、还是只能手动选点。
2. `MapNearby.vue` 把「首屏定位」与「重试定位」拆开：重试只让按钮转圈，不再把整页替换成 loading（原实现会闪一下）；失败用 toast 直说原因，成功说「已定位」。
3. 新增**手动选点**兜底：定位被拒/不支持时，点「在地图上选点」把 `PointMap` 切到 pick 模式（十字光标 + 顶部提示），点一下地图即以该点为 origin 重算距离；手动点用琥珀色虚线圈，与 GPS 蓝点形状+颜色双重区分，提示条明写「这是你自己在地图上点的位置，不是系统定位」。这条不伪造定位，因为位置是用户自己指的。

验证：单测 `geo` 15 例（含「永不回调」用 fake timer 兜超时）+ `MapNearby` 17 例；真实浏览器里完整走通（选点模式 → 点地图 → 出现手动点 + 1.1/1.6/1.8 km 三档距离 + toast「已按你选的位置计算距离」）。

### 5.2 补记：`code=1` 其实是三件事（2026-12-26）

用户第二轮反馈：「没有申请权限呀」——而页面说「已阻止」。查 `navigator.permissions.query({name:'geolocation'})` 后确认：该源（`http://localhost:8099`）状态就是 `denied`，浏览器记住了此前的拒绝，此后**永不再弹框**，所以用户看不到任何询问。`code=1` 把三种情况压成同一个错误码，处置完全不同：

| 实际状态 | Permissions API | 用户该做什么 |
| --- | --- | --- |
| 站点被明确阻止 | `denied` | 地址栏权限图标 → 允许（或换一个源） |
| 根本没弹框（内嵌浏览器/无痕/策略） | `prompt` | 换普通浏览器，或用地图选点 |
| 浏览器允许但系统定位关闭 | `granted` | 去系统设置打开定位 |

因此新增 `permissionState()`，页面按 `failReason + permState` 组合出文案（三条独立键：`geo_denied` / `geo_denied_noprompt` / `geo_denied_os`）。工程上也顺带确认了一个反直觉事实：**同一个 `localhost` 与 `127.0.0.1` 是不同源**，改源即可重新获得一次授权弹窗——这条比让用户去翻三级设置更快。



## 6. 复核点

- 若后续接入高德 JS API（自购 Key），只需替换 `PointMap.vue` 的渲染层，`utils/{coord,geo,mapMarker}.js` 与后端契约不变 —— 这是把地图库隔离在一个组件里的原因。
