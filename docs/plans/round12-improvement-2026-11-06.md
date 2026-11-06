# Round 12 改进清单（2026-11-06）

> 对象：`d:\xinjian\project\塑链`（Go 后端 / Vue3+TS C 端 H5 / Vue3 后台 / Python 视觉服务）
> 方法：先读代码与门禁实测，再列清单；每条先过第一性原理与奥卡姆剃刀，最后做一轮对抗性审查。
> 本轮只处理「有真实用户影响且能在当前环境闭环」的事项；需要外部凭证/真实标注/真机的项进 backlog，不停机等待。

---

## 0. 现状证据（实测，不是印象）

| 维度 | 实测结果 | 证据 |
| --- | --- | --- |
| 工作区 | 干净，HEAD=`1e20b6c` | `git status --short` 空 |
| 契约闸门 | **0 契约缺口**，AUTHZ 违规 0，孤儿路由 93（仅告警） | `python scripts/audit_contract.py --strict`，日志 `tmp/round12_contract.log` |
| i18n 闸门 | 4 语言（zh/en/ja/ko）并集 511 键，代码引用 223，缺键 0 | `node scripts/check_i18n_keys.mjs`，日志 `tmp/round12_i18n.log` |
| 后端构建 | `go build ./...` / `go vet ./...` 通过（Go 1.26.4） | 本机命令 |
| 后端测试 | `go test -race ./...` 在本机 10 分钟窗口内未跑完（冷缓存 + race），需改为分批/后台落盘复测 | 本轮限制，非失败结论；分批结果见收尾报告 |
| 前端测试 | 基线 460+ 用例（历史记录），本轮改动的页面将补组件测试 | `pnpm exec vitest run` |
| 最近交付 | 兑换取消退款、订单列表分页、E2E 三条旅程、数据集工具链已落地 | `git log --oneline -15` |

**结论**：核心闭环（识别→投递→积分→兑换→自提/取消退款）已经不是"没做"，而是"接通了"；本轮主要矛盾转为 **少数仍然存在的伪造数据/演示态** 与 **部署期安全默认值**。

---

## 1. 改进清单（P0 / P1 / P2）

### P0-1 任务中心展示随机进度，且领取奖励是"假成功"

- **现状证据**
  - `frontend-mini-program/src/pages/TaskCenter/TaskCenter.vue:171-186`：`Math.random() * 100` 生成进度，`setTimeout(..., 500)` 定时"模拟"。
  - `frontend-mini-program/src/api/task.ts:50-76`：`getTaskProgress` 解包 `res.data.progress`，但后端 `response.Success(c, progress)` 的内层 data 就是 progress 本身；`claimTaskReward` 期望 `{success, points}`，后端返回 `{claimed: true}`。
  - `backend/internal/service/gamification/task_service.go:91-136`：`GetProgress` 固定返回 `Current: 0`，`UpdateProgress` 不落库，`ClaimReward` 空实现。
  - `backend/internal/handler/planet_task_handler.go:228-246`：领取接口无条件 200 `{claimed:true}`，余额不动。
- **问题本质**：把"演示占位"包装成"真实进度/真实奖励"，违反项目硬约束「禁止用兜底假数据掩盖错误」。用户会看到随机完成度，点击领取会被告知成功但积分没到账——这是信任级缺陷。
- **第一性原理**：任务中心的价值是"规则透明 + 进度可信 + 奖励可兑现"。三者缺一，整个模块就是负债；当前三者全缺。
- **建议做法（最小改动，不扩建游戏化）**
  1. 前端删除 `simulateProgress`，不再渲染伪造百分比；改为"任务规则"列表 + 显式提示「进度统计暂未开放」。
  2. 修正 `task.ts` 的契约（`res.data` 解包 / `claimed` 字段）；未消费的函数直接删除，避免下一个人再踩。
  3. 后端 `GET /tasks/:id/progress`、`POST /tasks/:id/progress`、`POST /tasks/:id/claim` 改为 `501` + 机器可读错误码，明确"未落库不提供"，同步修正 handler 测试断言（不是放宽，是把断言从"假成功"改为"诚实不可用"）。
  4. `TaskService` 占位注释写明边界：要做真实进度必须先有 `user_task_progress` 表与事件接入，属独立立项。
- **成本量级**：0.5 人日（前端 0.2 + 后端 0.2 + 测试 0.1）。
- **验收标准**
  - 页面不再出现随机百分比；没有进度数据时不显示进度条。
  - `POST /tasks/1/claim` 返回 501，且任何路径都不再返回 `{claimed:true}`。
  - 前端 `task.ts` 类型与后端 JSON 逐字段一致；组件测试断言"无进度时展示规则/提示，不展示百分比"。

### P0-2 H5 登录每次生成随机 code，重复登录会不断新建账号

- **现状证据**
  - `frontend-mini-program/src/pages/Login.vue:43-46`：`mock_wechat_code_ + Date.now()`，每次点击都不同。
  - `backend/internal/service/auth_service.go:82-85`：`openid = "wechat_open_" + code`，注释「In production: exchange code for openid via WeChat API. For now: derive...」。
  - 后果：同一台设备每次登录生成新 openid → 新用户 → 重新发放 50 登录积分，历史订单/积分全部"丢失"。
- **问题本质**：身份不收敛。演示态把"微信 code"当成"用户 ID"用，但 code 是一次性临时凭证。
- **第一性原理**：账号是数据归属的根；根不稳定，积分、订单、碳资产全部没有意义。
- **建议做法**
  1. 前端：小程序容器内用 `wx.login()` 取真实 code；H5 演示态使用 `localStorage` 持久化的 `guest_<uuid>`，同一设备同一身份，并在界面明确标注"演示登录"。
  2. 后端：落地微信官方 `jscode2session` 换取 openid（`WECHAT_APPID`/`WECHAT_SECRET` 配置；生产缺失则启动失败，fail-closed）；非生产且未配置时保留 demo 通道，openid 前缀 `demo:`。
  3. 不再把原始 code 直接当 openid。
- **成本量级**：1 人日（客户端 0.3 + 服务端客户端/配置 0.5 + 测试 0.2）。
- **验收标准**
  - 同一 code 连续登录两次得到同一 `user_id`；不同 code 得到不同用户。
  - 生产环境缺少微信凭证时启动失败并给出可执行提示。
  - H5 登录页明确显示"演示/访客登录"，不冒充微信授权。
- **依赖**：真实微信 AppID/Secret（生产联调）。代码与单测可在无凭证下完成，真机联调进 backlog。

### P0-3 AI 共享引擎在 `DEVICE=auto` 下每个请求都重建模型

- **现状证据**
  - `ai-inference/app/engine.py:319`：`self.device, device_err = _resolve_device(device)`，`auto` 被解析成 `cpu`/`cuda`。
  - `ai-inference/app/engine.py:716-721`：单例复用条件比较 `_shared_engine.device == device`，而调用方传的是配置值 `auto`（`config.yaml:18`）。
  - 结果：`auto` 永远不等于已解析的 `cpu`，每次请求都重新 `PlasticRecognitionEngine(...)`，权重秒级加载把延迟打穿——正是该单例注释声称要解决的问题。
- **问题本质**：单例键用了"解析后的值"去比对"请求时的值"，键不稳定。
- **第一性原理**：缓存命中条件必须与入参一一对应；派生值不能参与"是否需要重建"的判定。
- **建议做法**：引擎保存构造时入参 `requested_device`，单例比较用它；解析后的 `device` 只用于执行。补 `get_shared_engine(device="auto")` 两次返回同一对象的回归测试。
- **成本量级**：0.2 人日。
- **验收标准**
  - 连续两次 `get_shared_engine(..., device="auto")` 返回同一实例（对象 id 相同）。
  - 修改任一构造参数会重建，且测试覆盖。

### P1-4 生产环境 JWT 密钥只校验"存在"，不校验强度

- **现状证据**：`backend/internal/config/config.go:115-119` 仅判断 `JWT_SECRET` 非空；`CERT_SEAL_KEY` 已有 32 字符下限的先例（`config.go:139-141`）。
- **问题本质**：HS256 的密钥强度直接等于签名不可伪造性；短密钥可离线爆破，等同无鉴权。
- **外部依据**：OWASP JWT Cheat Sheet 要求 HMAC 密钥至少与哈希输出等长（HS256 ≥ 256 bit）。
- **建议做法**：生产环境（`APP_ENV=production`）要求 `len(JWT_SECRET) >= 32`；非生产保留现状并在启动日志告警。补测试。
- **成本量级**：0.2 人日。
- **验收标准**：生产 + 31 字符密钥启动失败并提示；32 字符通过；开发环境行为不变。

### P1-5 `/feed/recent` 是文档承诺但实现为假响应，且全仓无消费方

- **现状证据**
  - `backend/internal/handler/mall_handler.go:519-522` 返回 `{"message":"recent feed endpoint"}`。
  - `docs/api_spec.md:1226-1247` 承诺 `today_total_recycled_kg` / `recent_activities` 等真实字段。
  - 前端仅 `api/index.ts:628` 有函数定义，零调用点。
- **问题本质**：文档契约、后端实现、前端消费三方全不对齐；留着只会制造"首页有动态"的错觉。
- **第一性原理**：没有消费方的接口不是能力，是攻击面与维护成本。
- **建议做法**：删除后端路由 + handler + 测试 + 前端死函数，并从 `api_spec.md` 移除该节；在文档注明"如需首页动态，按真实聚合数据单独立项"。
- **成本量级**：0.2 人日。
- **验收标准**：契约闸门仍 0 缺口；全仓 grep `feed/recent` 只剩历史审计文档；`go build` 通过。

### P2-6 任务/兑换文案与空态仍偏"工程语言"

- **现状证据**：`TaskCenter.vue` 全量硬编码中文，无 i18n；空态/错误态仅 `console.error`（`TaskCenter.vue:163-165`）。
- **问题本质**：错误对用户不可见，等于静默失败。
- **建议做法**：本轮只补"加载失败"可读提示（沿用现有 i18n 键或新增并补齐 4 语言）；全量 i18n 化留到内容专项。
- **成本量级**：0.2 人日。
- **验收标准**：请求失败时页面出现可读提示与重试入口，不依赖控制台。

### P2-7 登录成功后的昵称仍是 `WeChat User`

- **现状证据**：`auth_service.go:95-96` 新用户昵称固定 `WeChat User`；`Login.vue` 成功后 toast 直接用该昵称。
- **问题本质**：演示态账号信息不真实也不友好，但改造需要微信用户信息授权（`getUserProfile` 已受限）。
- **建议做法**：本轮改为"塑链用户 + 用户 ID 后四位"的可读默认昵称；真实头像昵称走微信授权，进 backlog。
- **成本量级**：0.2 人日。
- **验收标准**：新用户昵称不再是英文占位；老用户不受影响。

---

## 2. 对抗性审查（站在挑刺 PM / 安全审查者角度）

| 被审条目 | 反驳 | 裁定 |
| --- | --- | --- |
| "把任务中心做成真实进度系统" | 硬约束明确禁止用游戏化掩盖核心闭环缺失；建表+埋点+发奖事务是独立立项，成本 ≫ 收益 | **否决扩建**，降级为"去伪造 + 诚实空态" |
| "首页动态 feed 用真实数据做社交证明" | 当前零消费方，做了也没人看；首页已有积分/碳双卡，信息密度足够 | **否决实现**，直接删除死接口 |
| "登录直接接入微信 OAuth" | 需要 AppID/Secret 与真机，当前环境不可验证；但不做又留着账号分裂 | **折中**：代码与 fail-closed 先落地，真机联调进 backlog；H5 明确标注演示态 |
| "JWT 密钥强制 32 位会破坏本地开发" | 会，但只限生产；开发保留短密钥并告警 | **采纳生产限定** |
| "修 TaskCenter 契约顺手把任务做成可领取" | 后端发奖是空实现，前端一接就是"假成功 2.0" | **否决**，领取接口改 501 |
| "把 93 条孤儿路由都清掉" | 大量是开放平台/WebSocket/管理端，属合理白名单；无证据表明有害 | **不做**，仅保持告警 |
| "给 AI 服务加 Redis/模型池" | 单进程单模型，4 线程已达标；引入外部依赖违背奥卡姆 | **否决**，只修单例键 |

---

## 3. 开源与外部调研（候选资源逐条记录）

| 资源 | 链接 | 许可证 | 维护活跃度 | 与当前栈匹配 | 结论 |
| --- | --- | --- | --- | --- | --- |
| Vant 4 | https://vant-ui.github.io/vant/ | MIT | 高（官方持续发版，npm 4.10.x） | 已用于 C 端 H5 | **继续复用**，不引入新组件库 |
| 微信官方 `code2session` | https://developers.weixin.qq.com/miniprogram/dev/framework/open-ability/login.html | 官方文档 | 官方维护 | 后端 Go 直接 HTTP 调用即可 | **按官方协议自实现轻客户端**，不引入第三方 SDK（避免供应链与许可证风险） |
| NanoDet-Plus | https://github.com/RangiLyu/nanodet | Apache-2.0 | 活跃 | 当前视觉服务已用 | 继续使用；不新增推理框架 |
| Ecoleta（MIT，Node/React） | https://philipeperete.github.io/NextLevelWeek/ | MIT | 社区项目 | 栈不同（Node） | **仅参考业务流程**，不移植代码 |
| Intelligent Waste Sorting System（MIT，FastAPI） | https://gitee.com/jhcoco/intelligent_waste_sorting_system | MIT | 一般 | Python/FastAPI 相近 | **仅参考部署形态**；本项目已有更完整链路，不替换 |
| 北京智能回收机实测（提现门槛/24h 审核） | https://news.bjd.com.cn/2026/03/30/11659578.shtml | 媒体内容 | — | 行业证据 | 印证"审核规则与到账时点必须前置透明"；本项目预览卡片已有 `review_rule`，保持 |
| 深圳回收箱提现争议（事后拒付） | https://finance.sina.com.cn/jjxw/2026-05-22/doc-inhytyyr7742227.shtml | 媒体内容 | — | 行业证据 | 强化"拒绝原因必须在投递前可见"；不新增功能 |
| 重庆碳惠通 AI 拍照 5 秒核验 | http://cq.people.com.cn/n2/2026/0819/c367668-41671367.html | 媒体内容 | — | 行业证据 | 识别→积分闭环的体验基线；本项目延迟已有 ADR-027 数据 |
| OWASP JWT Cheat Sheet | https://cheatsheetseries.owasp.org/cheatsheets/JSON_Web_Token_Cheat_Sheet | 文档 | 官方 | 直接适用 | 支撑 P1-4 的 256-bit 下限 |
| FastAPI 共享模型单例模式 | https://theneuralbase.com/fastapi-for-ml/learn/intermediate/shared-model-pool-pattern/ | 教学内容 | — | 直接适用 | 支撑 P0-3；不新增依赖 |

**结论**：本轮全部为"修复既有能力"，**零新增第三方依赖**；能复用 Vant / 官方协议 / 现有 NanoDet 的部分一律不重造。

---

## 4. 本轮不做什么（明确边界）

- 不新建游戏化表、不做任务埋点与发奖事务（独立立项，且与核心闭环硬约束冲突）。
- 不做 8 类塑料全量标注/训练（公开数据缺口已在 ADR-029 量化，需人工标注资源）。
- 不做真实微信真机联调（需 AppID/Secret 与小程序后台配置）。
- 不改模型评估口径、阈值、图集；不动 4 线程部署约束。
- 不清理 93 条孤儿路由（其中开放平台/WS/管理端为合理面）。

---

## 5. Backlog（阻塞项，不等待）

1. 真实微信小程序 AppID/Secret + 真机联调（P0-2 的最后一公里）。
2. 4 类塑料（PET/HDPE/PP/PS）人工标注与训练数据补齐（ADR-029）。
3. Linux/容器 4 核独占下 AI p95 复测（ADR-027 待办）。
4. 真实数据库环境下的兑换/库存并发压测（当前为 SQLite 单测 + -race）。
5. 任务中心真实进度：`user_task_progress` 表 + 回收事件接入 + 发奖事务（独立立项）。

---

## 6. 落地顺序与提交计划

| 批次 | 内容 | 提交粒度 |
| --- | --- | --- |
| A | P0-3 AI 单例修复 + 回归测试 | 1 commit |
| B | P0-1 任务中心去伪造 + 契约修正 + 后端 501 + 测试 | 1-2 commits |
| C | P0-2 登录身份稳定 + 微信 code2session + fail-closed + 测试 | 1-2 commits |
| D | P1-4 JWT 强度、P1-5 feed 删除、P2-6/7 文案 | 各 1 commit |
| E | 门禁复测 + 收尾报告（docs/plans/round12-report-2026-11-06.md） | 1 commit |

每批提交前跑：`go build ./...`、`go vet ./...`、受影响包 `go test -race`、`pnpm exec vitest run`（前端改动）、`audit_contract.py --strict`、`check_i18n_keys.mjs`；提交用精确 pathspec，中文说明原因，禁止 `--no-verify`。

---

## 7. 落地结果（2026-11-06 收尾）

| 条目 | 状态 | 提交 |
| --- | --- | --- |
| P0-1 任务中心去伪造 + 后端 501 | 已完成 | `a2e65cb` |
| P0-2 登录身份稳定 + 微信 code2session + fail-closed | 已完成（真机联调进 backlog） | `09fadbe` |
| P0-3 AI 单例复用 | 已完成 | `dd26818` |
| P1-4 生产 JWT ≥32 | 已完成 | `09fadbe` |
| P1-5 `/feed/recent` | **处置反转：改为真实实现**（见收尾报告偏差 1） | `5159af4` |
| P2-6 TaskCenter 错误态 | 已完成（全量 i18n 化不做） | `a2e65cb` |
| P2-7 新用户昵称 | 已完成 | `5159af4` |

门禁实测与遗留项见 [round12-report-2026-11-06.md](./round12-report-2026-11-06.md)。
