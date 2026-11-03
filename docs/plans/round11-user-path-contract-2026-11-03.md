# Round 11 收尾：真实用户路径对齐后端契约

> 日期：2026-11-03　基线：`a451013`　范围：`frontend-mini-program`（未改后端契约）

## 0. 当前基线状态

- 上一轮因上游调用超时（1200s）中断，代码改动已落盘但未跑门禁、未提交。
  本轮先对账（`git status` + `git diff`），确认改动连贯、无写坏文件，随后按段提交，
  不做整体回退。
- 工作区：除未跟踪的 `tmp/`（门禁日志与提交信息草稿）外，已全部提交。
- 本轮**未修改任何后端文件**；发现的契约缺陷单列在第 4 节，不以前端迁就。

## 1. 门禁实测（全部在本机跑完）

| # | 门禁 | 命令 | 结果 |
|---|------|------|------|
| 1 | Go 构建 | `go build ./...` | ✅ exit 0 |
| 2 | Go 静态检查 | `go vet ./...` | ✅ exit 0 |
| 3 | Go 单测（竞态+覆盖率） | `go test -count=1 -race -coverprofile=coverage.out -covermode=atomic ./...` | ✅ exit 0（全部包 ok） |
| 4 | C 端 H5 单测+覆盖率 | `pnpm exec vitest run --coverage` | ✅ 468 passed（Statements 90.2% / Branches 79.36% / Functions 79.82% / Lines 90.2%，阈值 70/55/65） |
| 5 | 后台控制台单测 | `pnpm test`（`frontend-mini-component`） | ✅ 53 passed |
| 6 | 双前端构建 | `pnpm build`（program + component） | ✅ 均 built |
| 附 | i18n 缺键门禁 | `node scripts/check_i18n_keys.mjs` | ✅ 缺键 0，基线存量 0 |
| 附 | 契约扫描 | `python scripts/audit_contract.py --strict` | ✅ 契约缺口 0，AUTHZ 违规 0（孤儿路由 93 条仅告警） |

说明：首次执行 `go test` 时 PowerShell 把 `-coverprofile=coverage.out` 拆成了两个参数，
报 `no required module provides package .out`；加引号重跑即通过，属命令写法问题，非代码问题。

## 2. 分段提交与验证证据

### 段一 · `01d072a` fix(startup): Pinia 先于任何 Store 消费者安装，补启动冒烟测试

改动：
- [main.js](file:///d:/xinjian/project/塑链/frontend-mini-program/src/main.js)：`createPinia()` 紧跟 `createApp(App)` 安装，
  删除末尾的 `app.use(createPinia())`。
- 新增 [startup.smoke.test.js](file:///d:/xinjian/project/塑链/frontend-mini-program/src/tests/startup.smoke.test.js)：
  jsdom 重建 `#app` → `vi.resetModules()` → 动态 `import('@/main.js')`，等价真实启动装配。
- [tests/setup.js](file:///d:/xinjian/project/塑链/frontend-mini-program/tests/setup.js)：vant mock 工厂被 hoist 后不能再引用外层 `vi`，
  改用 noop；`_createRouter`/`createMemoryHistory` 相关导出保持不变。

为什么 460 例没抓到：存量用例全部是纯函数/接口层断言，**没有任何一条执行 `main.js`
的插件安装顺序**。白屏发生在 `installI18n` 安装期调用 `useI18nStore()` 时，
此时 Pinia 尚未 install，抛出 `getActivePinia() was called but there was no active Pinia`；
单函数用例不会碰这条装配链，所以 460 例全绿也照样白屏。

验证：`vitest run src/tests/startup.smoke.test.js` → 1 passed（385ms）。

**白屏前后对比（真实浏览器）**

| | 白屏前（Round 10 实测） | 本轮修复后 |
|---|---|---|
| 控制台 | `getActivePinia() was called but there was no active Pinia` | 无 getActivePinia 报错 |
| `#app` | 无子节点 | `childElementCount = 4`，innerHTML 长度 8225 |
| 页面文案 | 空白 | 「AI 拍照识别」「我的积分」「积分商城」等可见 |
| 受保护路由 | — | `/mall` 被守卫重定向到 `/login?redirect=/mall`，登录页正常渲染（childElementCount=4） |

（本地后端 `:8080` 未启动，接口 `ECONNREFUSED` 属预期；另有 `Failed to resolve component: van-icon` 既有警告。）

### 段二 · `1e97cd7` fix(ai): 识别与投递对齐后端真实契约，不再用假数据兜底

改动：
- [api/index.ts](file:///d:/xinjian/project/塑链/frontend-mini-program/src/api/index.ts)：`recognizeImage` 只发 `{ image_base64 }`；
  `submitRecyclingOrder` 只收 `material_type + est_weight_kg`（+ 可选 origin）。
- [AICapture.vue](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/AICapture.vue)：
  - 上传前白名单（JPG/PNG/WebP）与 5MB 上限校验，拒绝非图片；
  - 剥离 `;base64,` 前缀，只发裸 base64；
  - `recognizing` 显式声明并渲染遮罩/加载态；
  - 结果只取后端 `material_type` / `confidence`，重量改由用户填写（后端不返回估算重量）；
  - 错误按 status/code 映射为可读文案（网络失败 / 登录过期 / 400 / 5xx / 4013 无可用回收点），统一渲染在 `.error-area`；
  - 删除 `getRecoveryPoints` 与假点位 `{id:1}`；未派单如实显示「待分配」+ 核验码提示。

验证：`src/tests/AICapture.contract.test.js` → 5 passed。断言含
`recognizeImage('{image_base64:"AAAA"}')`、`html` 含 `PET`/`92%`、503 显示「AI 识别服务暂不可用」、
投递 payload 严格匹配且不含 `recovery_point_id`/`session_id`/`manual_material_type`、
缺重量不发请求、txt 白名单拒绝。

### 段三 · `c11ed3c` fix(balance): 积分余额统一从 `/users/me` 的 user 层读取真实字段

改动：[Home.vue](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/Home.vue)、
[Login.vue](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/Login.vue)、
[PointsLedger.vue](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/PointsLedger.vue)、
[UserProfile.vue](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/UserProfile/UserProfile.vue)。

- 全部改读 `me.user`；碳账户改读 `carbon.account`。
- UserProfile 的减碳量/证书数在 `/users/me` 上不存在，改为取
  `GET /carbon-accounts/me`（`account.total_carbon_reduction_kg`）与
  `GET /certificates/me`（列表长度），不再用 `undefined → 0` 的假数字。

验证：`vitest run Home/Mall/AICapture` → 13 passed；全量 468 passed。

### 段四 · `a451013` fix(mall): 兑换详情按真实字段渲染，空自提点如实提示，VIRTUAL 不强制选自提点

改动：[Mall.vue](file:///d:/xinjian/project/塑链/frontend-mini-program/src/pages/Mall.vue)

- 余额 `userPointsBalance` 读 `userInfo.user.points_balance`；列表/详情图片统一 `image_url`；
  空值过滤，无图显示「暂无商品图片」；品类用 `category_l2 || category`（`material` 不存在）。
- 自提点接口是桩时：抽屉显示「自提点暂未开放」，确认兑换前明确拦截，不再静默 `return`。
- `VIRTUAL`（`supply_type`）不强制自提点；但不伪造点位，如实提示后端仍要求自提点。
- 新增 [Mall.balance.test.js](file:///d:/xinjian/project/塑链/frontend-mini-program/src/tests/Mall.balance.test.js)：
  余额 0 与 500 两态分别挂载真实页面，断言 `.balance-amount` 渲染值。

验证：`vitest run src/tests/Mall.balance.test.js` → 2 passed（0 与 500 均正确渲染）。

## 3. 被超时影响 / 未完成项

| 项 | 状态 | 原因 |
|---|---|---|
| 门禁、分段提交、报告 | ✅ 本轮补齐 | 上一轮在提交前被超时中断 |
| 真实接口联调（识别/投递/兑换） | ⚠️ 未做 | 本机无 `.env`/DB 凭据，`go run` 连库即退出，`:8080` 拒绝连接；只拿到「页面可启动」级证据 |
| UserProfile 徽章语义 | ⚠️ 保留 | `recycle_10/100` 仍用 `total_recycled_kg` 判「回收次数」，语义错位；需后端给次数字段或改判据 |
| `/recovery-points` 桩 | ⚠️ 保留 | 后端返回空，Mall 只能显示「暂未开放」，兑换在真实环境会被阻断 |
| `van-icon` 等组件未注册警告 | ⚠️ 保留 | H5 下按自定义元素渲染，仅警告，不影响本轮判据 |
| `TaskCenter` 类型错误 | ⚠️ 保留 | 既有问题（TS8006/TS1005），`vue-tsc` 在 CI 为报告态，本轮未触碰该文件 |

## 4. 后端契约缺陷（未改后端，单列说明）

**`CreateExchangeOrder` 强制要求 `pickup_point_id`**

- 证据：[mall_handler.go](file:///d:/xinjian/project/塑链/backend/internal/handler/mall_handler.go#L111-L118)
  请求体字段 `pickup_point_id` 标注 `binding:"required"`，且落库 `PickupPointID: req.PickupPointID`（同文件 L161）。
- 影响：`supply_type=VIRTUAL` 的权益按业务语义无需自提点，但当前**任何**兑换都必须带点位；
  而 `/recovery-points` 仍是桩，真实环境等于无法兑换。
- 前端处置：不伪造点位，VIRTUAL 场景明确提示「虚拟权益暂不支持免自提点兑换：服务端仍要求自提点」。
- 建议（下一轮后端提案）：`pickup_point_id` 改为 `VIRTUAL` 时可选，或在 handler 内按
  `supply_type` 分支校验；同时补齐 `/recovery-points` 的真实数据源。

## 5. 下一轮起手项

1. **4 类 MVP 试标**（ADR-029 既定路径）：PET / HDPE / PP / PS，先做 200 实例试标与标注协议验收，
   不直接上 8 类；验收通过再评估扩类。
2. 后端：`/recovery-points` 接真实点位数 + `CreateExchangeOrder` 对 `VIRTUAL` 放开自提点
   （改完后前端删掉 Mall.vue 中的「服务端仍要求自提点」分支）。
3. 具备 DB 凭据后补一次真实接口联调（识别 → 预估 → 投递 → 兑换全链路），产出联调日志作为证据。
