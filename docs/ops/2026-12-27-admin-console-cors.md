# 管理后台跨域白名单：从写死到可配置

> 2026-12-27。`internal/middleware/auth.go` 的 CORS 白名单改为「默认列表 ∪ `CORS_ALLOWED_ORIGINS`」。

## 病症

把管理后台的 vite dev server 换到 8113（默认 5173 被占）之后：

- 浏览器里每个接口都失败，页面只剩一句「出错了，请点击重试」；
- 浏览器网络面板里只有一条 `net-failed`，`blockedReason` 为空、`errorText` 也为空；
- 后端没有任何请求进来，日志一片安静。

原因：CORS 白名单是代码里写死的五个 origin（`admin.plastic-chain.local` + 5173/5174/5175/3000）。
不在名单里的 origin，后端**连 `Access-Control-Allow-Origin` 都不返回**（这是对的，回 * 等于放开），
于是浏览器把真实原因整段藏起来。前端能看到的只有「网络错误」，看不到「跨域被拒」。

这类故障最难受的地方是：**代码没错、配置没错、服务没错，就是端口不对**。

## 改法

```go
var defaultCORSOrigins = []string{ /* 原来的五个 */ }

func corsAllowedOrigins() []string { /* 默认 ∪ CORS_ALLOWED_ORIGINS（逗号分隔，去空去重）*/ }
```

三条判断：

1. **不删默认值。** 那份列表是现存 dev 环境能跑起来的隐式契约，删掉会让所有本地前端突然全挂。
   环境变量是**叠加**，不是取代。
2. **只在 development 打一行拒绝日志**（`cors_rejected_origin <origin> path <path>`）。
   浏览器端看不到被拒的 origin，后端不打这行就只能靠猜；prod 不打，免得被扫描器刷屏。
3. **加 `Vary: Origin`。** 响应随 `Origin` 变化，缺这个头会让中间缓存把 A 站的响应喂给 B 站。

启动示例：

```powershell
$env:CORS_ALLOWED_ORIGINS='http://localhost:8113'
go run ./cmd/server
```

## 验证

| 项 | 结果 |
| --- | --- |
| `TestCORSHonorsEnvOrigins` | 环境变量里的 `http://localhost:8113` 与默认的 `admin.plastic-chain.local` 都能过；`evil.example.com` 仍被拒 |
| `TestCORSAllowedOriginsSkipsBlank` | `" , ,  "` 里的空值被忽略，清洗后无空串、无首尾空白 |
| 真实服务 OPTIONS 预检 | `Origin: http://localhost:8113` → `204`，`Access-Control-Allow-Origin: http://localhost:8113`，`Vary: Origin` |
| 真实服务 GET（401 无 token） | 同样回 `Allow-Origin`，说明拦截发生在 CORS 之后，401 的响应浏览器也能读到 |

## 用真实 token 打真实库：后台看板这一屏是真的

顺带把「界面有没有说真话」这件事补完 —— 此前 `month_*` 只有单元测试覆盖，
从没在浏览器里用真实 token、真实库数据渲染过。

做法：headless Chrome + CDP，先把 access_token 写进 `localStorage['admin_console_auth']`，
再打开 `/dashboard`，**等 meta 里出现 `YYYY-MM` 月份标签**（说明接口数据已落到页面）才读 DOM。

结果（库内 18 笔 `VERIFIED`、24.30 kg，见 `2026-12-27-demo-seed.md`）：

- 大卡：`5.25 kg`，月份 `2026-12`，历史累计 `24.30 kg`；
- 折线卡：canvas `1131x220` 已渲染，12 个点，7–12 月与库内逐月相符；
- 无「出错了」告警条。

## 留下的一个真问题（未改）

折线图前 6 个月贴地，是因为**那几个月没有已核验订单**，不是「回收了 0 kg」。
现在两种含义画成同一条线，运营读者很容易读成「上半年没干活」。要区分，需要：
把「全为 0 且早于首条数据的月份」画成空心点/虚线，或在副标题标注「数据始于 YYYY-MM」。
这属于「口径可视化」的改动，牵涉后端是否给出「首条已核验订单时间」，先记账。
