# Round 12 收尾报告（2026-11-06）

> 对应清单：[round12-improvement-2026-11-06.md](./round12-improvement-2026-11-06.md)
> 结论：本批 6 个提交全部落地，六道门禁实测通过；本轮**未新增任何第三方依赖**。

---

## 1. 提交台账（可回溯）

| 提交 | 类型 | 内容 | 验收证据 |
| --- | --- | --- | --- |
| `dd26818` | fix(ai) | 共享引擎按**请求设备**复用单例，修复 `device=auto` 下每请求重载模型 | `ai-inference/tests/test_engine_singleton.py` 2 用例；两次 `auto` 返回同一实例 |
| `e404054` | docs | Round 12 改进清单（含对抗性审查与开源调研表） | 本文档的上游 |
| `a2e65cb` | fix(task) | 任务中心删除随机进度与模拟领取；后端进度/领取改 501 | `planet_task_handler_test.go` 断言 501；`TaskCenter.test.js` 断言无 `%` |
| `09fadbe` | fix(auth) | 登录身份稳定化 + 微信 `code2session` + 生产缺凭证 fail-closed + JWT ≥32 | `wechat` 包 5 用例、`auth_service_test` 5 新用例、`config_test` 4 新用例 |
| `5159af4` | feat(feed) | `/mall/feed` 从假响应改为真实已核销聚合；新用户昵称去英文占位 | `mall_handler_test.go` 断言今日回收 2.5kg / 本周减碳 1.2kg / 参与者 1 / 动态 2 条 |
| `3b3b628` | test(login,e2e) | 补 H5 演示登录组件测试；E2E 对齐 `demo:` openid 前缀 | `Login.test.js` 2 用例；`e2e_l1_test.go` |

---

## 2. 门禁实测（本机，日志落盘）

| 门禁 | 命令 | 结果 | 日志 |
| --- | --- | --- | --- |
| 后端构建/静态检查 | `go build ./...` / `go vet ./...` | 通过 | — |
| 后端全量测试 | `go test -count=1 -race ./...` | **EXIT=0，全部包 ok**（handler 41.8s / service 95.5s / repository 37.1s） | `tmp/round12_go_race_final.log` |
| 前端单测 | `pnpm exec vitest run` | **53 文件 / 484 用例全通过** | `tmp/round12_frontend_final.log` |
| 契约审计 | `python scripts/audit_contract.py --strict` | 契约缺口 **0**、AUTHZ 违规 **0**、孤儿路由 95（仅告警） | 终端输出 |
| i18n 缺键 | `node scripts/check_i18n_keys.mjs` | 4 语言并集 **512** 键、代码引用 224、缺键 **0** | 终端输出 |
| E2E | `go test -count=1 -race ./internal/e2e` | 通过（含 L1 注册→登录→/users/me） | 同上全量日志 |

> 说明：孤儿路由从 93 增至 95，是本轮把任务进度/领取两个接口从"前端假消费"改为"后端 501 + 前端不提供入口"的直接结果——这是**如实暴露未开放能力**，不是新增债务。

---

## 3. 与清单的偏差（诚实记录）

1. **P1-5 处置反转**：清单原判"删除 `/feed/recent` 死接口"，落地时改为"实现真实聚合 + 保留接口"。
   - 反转理由：原方案的前提是"没有消费方，做了也没人看，是纯攻击面"。实际复核发现 `docs/api_spec.md §11.2` 已对外承诺字段，且聚合只需两条 SQL（回收单 + 兑换单），成本低于删除后的文档回滚；伪造 `{"message":...}` 才是真正的负债。
   - 代价：接口当前仍无页面消费（`api/index.ts` 有函数、无调用点）。已列入下一轮首项，不留在"已实现但没人用"状态。
2. **P2-6 只做了一半**：TaskCenter 补了错误态与重试，但全量 i18n 化未做（硬编码中文仍存在）。按奥卡姆剃刀保持现状：页面本身是中文运营内容，翻译收益低于把交互做对。
3. **`/tasks/:id/progress` 同时保留 GET/POST 501**：前端已删对应函数，路由仍在是"后端明确未开放"的诚实表达；契约脚本将其计入孤儿属预期。

---

## 4. 遗留与风险

| 项 | 状态 | 影响 |
| --- | --- | --- |
| 微信真机联调 | 阻塞（无 AppID/Secret） | `code2session` 仅经 httptest 验证；生产首次联调需补真机回归 |
| `feed` 无前端消费 | 待办 | 下一轮接入首页，否则等于"实现但没接通" |
| 任务进度真实化 | backlog | 需 `user_task_progress` 表 + 回收事件接入 + 发奖事务 |
| 孤儿路由 95 条 | 观察 | 开放平台/WS/管理端为主，无证据有害；保持告警 |
| Linux 4 核 p95 | backlog | 本机数据不能替代 ADR-027 的容器口径 |

---

## 5. 下一轮起手项（已进入诊断）

1. **P0：首页接入真实 `/feed/recent`**（今日回收、本周减碳、参与人数、匿名动态），全部取真实聚合，无数据时显示"暂无动态"，不做占位假数据；新增文案补 4 语言。
2. **P1：`feed` 接口做空库与跨时区边界测试**（当前只测了同日数据；跨日/跨周边界是字符串比较的高危点）。
3. **P1：安全复核**——对本轮登录/密钥/微信凭证改动跑一次 `TRAE-security-review`，重点看 fail-closed 是否可绕过、日志是否泄漏 secret。
4. **P2：`vue-tsc` 报告态清零**——CI 中长期 `continue-on-error` 的类型检查应逐步收口。
