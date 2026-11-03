# Round 10 收尾：admin supply_type、8 类数据策略 ADR、核心链路 UX 走查

- 日期：2026-11-03
- 提交：`78111d1`（A）、`bcc7172`（B）
- 约束执行：未使用 `--no-verify`、未删测、pathspec 精确提交、中文提交信息写原因、六道门禁全绿、未引入 AGPL/来源不明数据

## 1. 门禁实测（全绿）

| 门禁 | 结果 |
|---|---|
| `go build ./...`（backend） | 通过，无输出 |
| `go vet ./...`（backend） | 通过，无输出 |
| `go test -count=1 -race ./...` | **46 个包 ok，0 FAIL** |
| `pnpm exec vitest run --coverage`（frontend-mini-component） | **4 文件 / 53 用例全过**（新增 2 条），覆盖率阈值通过 |
| `pnpm build`（frontend-mini-component） | 通过 |
| `pnpm test`（frontend-mini-program） | **45 文件 / 460 用例全过** |
| `pnpm build`（frontend-mini-program） | 通过 |
| `node scripts/check_i18n_keys.mjs` | 489 键并集，缺键 **0**，基线存量 0 |
| `python scripts/audit_contract.py --strict` | AUTHZ 违规 **0**，无契约缺口；孤儿路由 93 条（仅告警） |
| `PYTHONPATH=ai-inference python -m pytest ai-inference/tests -q` | **16 passed, 1 warning** |

## 2. A：admin 端 supply_type 闭环（小）

### 2.1 改动

| 文件 | 改动 |
|---|---|
| `frontend-mini-component/src/views/ExchangeItemView.vue` | 新增必填「供给类型」下拉（仅 `PARTNER_PICKUP` / `VIRTUAL`）；提交前空值拦截；列表新增供给类型列；编辑回填显式值 |
| `frontend-mini-component/src/api/admin.ts` | 新增 `SupplyType` 联合类型；`ExchangeItem` / `ExchangeItemPayload` 显式携带 `supply_type`，并修正此前已漂移的 `required_points/stock_quantity` 字段名 |
| `frontend-mini-component/src/__tests__/adminEnvelopeContract.test.js` | 新增 2 条组件用例：未选 supply_type 不发起 POST 且提示必填；已选 VIRTUAL 时 payload 显式携带 |
| `backend/internal/contract/contract_test.go` | 4 条示例商品显式写 `SupplyTypePartnerPickup` |
| `backend/internal/handler/admin_handler_test.go` | 种子商品显式写 `SupplyTypePartnerPickup` |
| `backend/internal/handler/mall_handler_test.go` | 两条种子商品分别显式写 `PARTNER_PICKUP` / `VIRTUAL` |

### 2.2 语义对齐

- 后端 `parseSupplyType` 对缺失/未知/`SELF_OP` 返回 400；前端只提供两个已落地枚举，缺失即 `ElMessage.warning` 并 return，不发请求。
- `SELF_OP` 不进入下拉，表单下方文案说明“采购与成本台账未落地，暂不开放”，避免运营提交后才看到 400。
- 示例数据不再依赖 `default:'PARTNER_PICKUP'`，`VIRTUAL` 也有显式样本。

### 2.3 验证

- 新增用例名：`未选 supply_type：不发起 POST，直接提示必填`、`已选 VIRTUAL：payload 显式携带 supply_type，不靠后端默认值`。
- 组件门禁 51 → 53 全过；backend 46 包 race 全过。

## 3. B：8 类塑料数据策略 ADR

详见 [ADR-029](../adr/ADR-029-plastic-dataset-strategy.md)。核心结论：

### 3.1 数据集对比（许可证与可用性）

| 数据集 | 标注形态 | 与 8 类映射 | 许可证/获取 | 结论 |
|---|---|---|---|---|
| TACO | 1,500 图 / 4,784 标注 / 60 物体类，实例分割 | 物体级塑料，无树脂子类 | 标注 CC BY 4.0；图片逐张记录、缺省 CC BY 4.0；GitHub 匿名 | 可用（仅辅助） |
| WaDaBa | 4,000 图，单物体分类；PET≈2,000–2,200、PE-HD≈600、PP≈640、PS≈520、OTHER≈40；PVC/PE-LD 为 0 | 最接近树脂级，但无检测框 | **无开放许可证**，需签同意书+机构盖章+密码 | **不可用** |
| TrashNet | 2,527 图，6 类单物体分类 | plastic 仅 1 类 | 仓库 MIT；匿名 | 可用（仅辅助） |
| ZeroWaste | 4,503 图实例分割，材质大类 | 无树脂子类 | 项目页 **CC BY-NC 4.0** 与 Zenodo CC BY 4.0 冲突，按最严 NC | **不可商用** |
| MJU-Waste | 2,475 组 RGB-D，1 类 waste | 仅“垃圾” | 仓库 MIT；匿名 | 可用（仅辅助） |
| PlastOPol | 2,418 图 / 5,300 框，1 类 litter | 仅“垃圾” | Zenodo CC BY 4.0；匿名 | 可用（仅辅助） |
| Open Images V7 | 600 可框类，含 Bottle / Plastic bag / Cup | 物体级，无树脂 | 标注 CC BY 4.0；图片 CC BY 2.0 需逐图核验 | 可用（仅辅助） |
| COCO | 80 类，含 bottle/cup | 物体级，无树脂 | 标注 CC BY 4.0；图片版权归 Flickr 原作者 | 可用（仅辅助） |
| Kaggle Drinking Waste / 韩国 AI-Hub | 含 PET/HDPE 或 4 类树脂图像 | 接近 2–4 类 | **需登录/审批** | **不可用** |

> WaDaBa 类别数在不同论文口径不一（5 类 vs 8 类）；本 ADR 按“已释放 5 类、PVC/PE-LD 为 0”的保守口径。

### 3.2 缺口量化（每类 1,000 检测实例口径）

| 类别 | 直接可用检测标注 | 缺口 | 判定 |
|---|---|---|---|
| PET | 0 | 1,000 | 需补标 |
| HDPE | 0 | 1,000 | 需补标 |
| PP | 0 | 1,000 | 需补标 |
| PS | 0 | 1,000 | 需补标 |
| PVC | 0 | 1,000 | **无源**（须自采） |
| LDPE | 0 | 1,000 | **无源**（须自采） |
| OTHER | 0 | 1,000 | 需补标（可由公开目标转标） |
| MIXED | 0 | 1,000 | **无源**（须自采） |

**“够训练”0 类；“需补标”5 类；“无源”3 类。** 公开数据集没有树脂级检测标签，这是硬事实，不是样本量问题。

### 3.3 路径裁定

| 路径 | 标注/成本（估算） | 算力 | 周期 | 裁定 |
|---|---|---|---|---|
| 纯公开微调 | 0 标注 | T4 1–2h | 1 周 | **不可行**：只能做物体级，8 类验收必不达标 |
| 公开+8 类全补 | 8,000 实例；90–130 人时；¥4.4k–17.6k（¥40–80/人时，含 30% 质检） | T4 4–6h | 6–8 周 | 可行但慢，PVC/LDPE 仍需自采 |
| **4 类 MVP（推荐）** | 4,000 实例（PET/HDPE/PP/PS）；45–65 人时；¥2.2k–8.8k | T4 2–3h | 3–4 周 | **先证伪再扩类** |

验收写死：每类 `mAP@0.5 ≥ 0.70`、`Recall@IoU0.5 ≥ 0.80`、宏平均 ≥ 0.75；PET↔HDPE 互错 ≤ 15%；416 输入固定 4 线程 p95 **≤ 250 ms**（Round 9 基线 124–224 ms）；按采集场次切分防泄漏；不达标不发布权重。

合规红线：只登记匿名可下载来源；不登录/不绕付费墙/不抓取受限数据；许可证不确定即不可用；TACO/Open Images/COCO 逐图过滤 NC/ND；数据入库记录来源、许可证快照、下载日期、SHA256、逐类实例数。

## 4. C：核心链路 UX 走查（诊断，不改代码）

### 4.1 运行限制与已取得的实测证据

- **前端**：`pnpm dev` 在 `localhost:3000` 启动成功（Vite 5.4.21）。浏览器实测首页**白屏**，控制台唯一报错：
  `Error: [🍍]: "getActivePinia()" was called but there was no active Pinia...`
  调用链：`useStore (pinia.js) ← installI18n (i18n.js:2656) ← main.js:31`；`#app` 无可见子节点；直接访问 `/ai` 未被路由守卫重定向到登录页。
- **后端**：本机 MySQL 8.4 服务在运行，但仓库无 `.env`/数据库凭据；用探测凭据 `go run ./cmd/server` 在数据库连接阶段退出，**无法完成 API 级联调**。
- 因此 C 采用“启动实测（前端白屏/后端阻断）+ 静态契约走查”，下面结论均给出代码位置；未改任何代码。

### 4.2 五步逐段摩擦点

| 步骤 | 点击路径 | 卡点 | 失败反馈 | 空态/异常态 |
|---|---|---|---|---|
| 1 扫码/拍照 | 首页→AI 回收（1）→快门（1），共 2 次 | `handleCapture` 是模拟：写死 1×1 PNG，不调相机（`AICapture.vue:199-217`） | 任何异常都由外层 catch 报“无法调用相机权限”，包括识别失败/代码异常 | 无相机权限、离线、超大图、格式不支持均无专门状态 |
| 2 估价 | 拍照后自动识别（0 次） | `recognizing` 未声明即使用（`:240`）→ ReferenceError；`response.data` 取值错误（`:266`）→ 再抛 TypeError；后端 `Recognize` 只返回 `material_type/confidence/message`，前端却渲染重量、污染度、碳减排、待发积分、人工复核标记（`:39-47`） | 统一“识别失败，请重试”，不区分 400/网络/代码异常 | 预估卡片失败仅 `console.error`（`:295-299`），用户看不到任何提示；低置信度提示依赖不存在的字段 |
| 3 投递 | 确认投递（1 次） | 前端发 `session_id/recovery_point_id/manual_material_type`，后端要求 `material_type + est_weight_kg`（`recycling_handler.go:67-75`）→ **必然 400**；`GET /recovery-points` 是桩，只返回 message（`mall_handler.go:295-298`），前端回退到假点 `{id:1}`（`AICapture.vue:370`） | 统一“提交失败，请重试”，不显示业务码/原因 | 无回收点、无重量、待核验状态均无提示；“提交成功”后没有“核验后才到账”的说明 |
| 4 积分 | 首页/我的→积分明细（约 2 次） | `GET /users/me` 返回 `{user: {...}}`，但页面读 `data.points`（`PointsLedger.vue:121-123`）、商城读 `userInfo.points_balance`（`Mall.vue:148`）→ 余额恒为 0 | 加载失败只 `console.error`，页面显示 0 或空列表 | 错误态与“暂无流水”混在一起，用户会误以为没积分 |
| 5 兑换 | 商城→商品（1）→立即兑换（1）→选自提点（1）→确认（1），约 5 次 | 余额 0 先在入口被拦；详情 `...detailProduct.other_images` 对 `undefined` 展开会抛错（`Mall.vue:53`），且后端字段是 `image_url` 不是 `main_image_url`；自提点列表为空桩；无自提点时 `confirmExchange` **静默 return**（`:171`）；`VIRTUAL` 商品也被强制选自提点 | 无点时不报错、按钮像坏了；积分不足只 Toast，无“去赚积分”入口 | 自提点空列表无空态；虚拟权益无专用履约态；售罄被后端过滤（列表看不到，但无“已售罄”解释） |

### 4.3 Top 5 摩擦点（按用户损失排序）

#### P0-1 H5 全站白屏：Pinia 在 i18n 之前未安装

- 用户损失：100% 用户进不来，五步链路全部为 0。
- 证据：`main.js:31` 先 `app.use(installI18n)`，`installI18n` 内 `useI18nStore()`（`i18n.js:2656`）要求 active Pinia；`main.js:84` 才 `app.use(createPinia())`。浏览器实测 `#app` 为空。
- 最小修复：`const pinia = createPinia(); app.use(pinia)` 提前到 `installI18n` 之前（第 16 行后），删除第 84 行重复安装。
- 验收：H5 首页/登录页正常渲染；控制台无 `getActivePinia()` 报错；未登录访问 `/ai` 跳登录。

#### P0-2 拍照→估价：识别调用链三处必崩

- 用户损失：所有用户无法得到识别结果/估价，链路第一步后即断。
- 证据：`recognizing` 未声明（`AICapture.vue:240`）；前端发 `FormData(image)`，后端只接 JSON `image_base64`（`recycling_handler.go:31-36`）；`result.value = response.data` 取错层（`:266`）；随后访问 `response.data.needs_manual_review` 再抛 TypeError；前端渲染的 6 个估价字段后端都不返回。
- 最小修复：声明 `const recognizing = ref(false)`；把图片转 dataURL 后以 `{image_base64}` JSON 提交；`result.value = response`（api 层已解包）；结果卡只渲染后端实有字段，重量/积分走 `/recycling-orders/preview`；置信度 `<0.6` 用 `confidence` 判断，不依赖不存在的 `needs_manual_review`。
- 验收：上传一张有效图返回 200；结果卡显示材质+置信度且无 `NaN`；低置信度出现人工复核提示；400/网络失败文案可区分。

#### P0-3 投递：请求体与后端契约不符，且用假回收点兜底

- 用户损失：识别成功后仍 100% 投递失败，已拍的照片与估价全部作废。
- 证据：后端 `SubmitOrder` 必填 `material_type/est_weight_kg`（`recycling_handler.go:67-75`）；前端发 `session_id/recovery_point_id/manual_material_type`（`AICapture.vue:372-377`）；`getRecoveryPoints` 是桩（`mall_handler.go:295-298`），无点时静默用 `{id:1}`（`:370`）。
- 最小修复：payload 改为 `{material_type, est_weight_kg, origin_lat?, origin_lng?}`；删除假点兜底；无可用点时展示后端 4013“附近暂无可接收点”并允许重试；成功页明确“待核验，核验后积分到账”。
- 验收：有效订单返回 200 且展示订单号/状态；无点场景出现明确业务文案而非“提交失败”；不再出现 `recovery_point_id` 字段。

#### P0-4 积分余额取错层级，导致所有人“积分不足”

- 用户损失：即使有积分也无法兑换；积分页显示 0，直接摧毁兑换闭环。
- 证据：后端 `GET /users/me` 返回 `{user}`（`user_handler.go:32`），模型字段是 `points_balance`（`models.go:26`）；商城读 `userInfo.points_balance`（`Mall.vue:148`），积分页读 `data.points`（`PointsLedger.vue:122`）。
- 最小修复：统一取 `(await api.getUserMe()).user`，余额读 `user.points_balance`；商城缓存结构同步；加载失败展示“重试”，不要落成 0/空列表。
- 验收：500 积分用户在两处都显示 500；真实 0 才显示 0；接口失败显示错误态而非“暂无”。

#### P1-5 商品详情与自提/虚拟权益

- 用户损失：进入兑换详情即崩或按钮无响应，兑换最后一步不可完成。
- 证据：`detailProduct.other_images` 未定义却被展开（`Mall.vue:53`）；后端字段为 `image_url` 且无 `other_images`（`models.go:260`）；自提点列表来自桩接口；无自提点时 `confirmExchange` 静默 return（`Mall.vue:171`）；`VIRTUAL` 也强制自提点。
- 最小修复：图片用 `image_url` 单图渲染；自提点接真实列表或 `/recovery-points/near`；无点时给明确提示；`supply_type === 'VIRTUAL'` 时隐藏自提点并要求后端同步放开 `pickup_point_id` 必填。
- 验收：打开任意商品详情不报错、图片可见；`PARTNER_PICKUP` 无点时有提示；`VIRTUAL` 不选自提点也能兑换成功；`PARTNER_PICKUP` 缺自提点返回明确 400。

### 4.4 走查结论

- 当前“扫码→估价→投递→积分→兑换”**没有任何一段可以在真实环境闭环**：第 0 步白屏即阻断；即便修复白屏，识别、投递、余额、兑换各自还有独立的 P0 契约错误。
- 这些问题不是样式/文案问题，而是**前后端契约漂移 + 运行期未声明变量 + 桩接口被当作真实数据**；现有 460 条 C 端用例没有覆盖真实 API 形状与页面主路径，因此门禁全绿仍无法阻止白屏。

## 5. 下一轮起手项（建议顺序）

1. **P0 白屏**：调整 Pinia 安装顺序；补一条 H5 启动冒烟（浏览器打开首页 + `/ai` 守卫），把“能渲染”纳入门禁。
2. **P0 识别契约**：JSON `image_base64`、结果解包、字段白名单、`recognizing` 声明、低置信度判定；AI 侧补一条“识别成功响应形状”契约测试。
3. **P0 投递契约**：`material_type + est_weight_kg`、删除假点、4013 文案、待核验说明；补无点/成功两条用例。
4. **P0 积分层级**：统一 `{user}.points_balance`，修复商城/积分页与缓存；补 500 分用户可兑换的组件用例。
5. **P1 兑换详情**：`image_url` 单图、真实自提点、VIRTUAL 条件必填；补虚拟权益与无点空态用例。
6. 以上闭环后，再按 ADR-029 启动 **4 类 MVP**：先做 200 实例试标与协议验收，不直接训练 8 类。
