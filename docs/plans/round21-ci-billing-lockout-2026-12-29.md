# CI 全红排查备忘：账号计费/额度锁定（2026-12-29）

## 1. 现象

- `master` 最近连续十余次 CI（`wqbcs/plastic-chain`，workflow `CI`）全部 `failure`，覆盖 `go-quality / frontend-quality(双端) / docker-build / contract-audit / demo-selftest / e2e / required` 全部 job。
- 每个 job 从 `created_at` 到 `completed_at` 仅约 9 秒；`runner_id=0`、`runner_name` 为空、`steps=[]`——**任务根本没有被派发 runner 执行**。

## 2. 证据链（GitHub API，非网页截图）

- 最近一次 run：`52477203320`（sha `2dd6888`），8 个 job 全部 `failure`。
- 各 check-run 的 annotation 原文一致：

  > The job was not started because recent account payments have failed or your spending limit needs to be increased. Please check the 'Billing & plans' section in your settings

- 仓库 Actions 权限读取结果：`enabled: true`、`allowed_actions: all`——**Actions 未被仓库级禁用**。
- 对比基线：`922bafe` 那次失败 run 的所有 job 同样是上述计费注解，无一条业务断言被执行；更早的依赖 bump 提交也全部落在同一计费锁定窗口内。

## 3. 根因判定

**这是账号侧计费/额度问题，不是代码、不是 workflow 语法、也不是测试红。**

- 公共仓库的 Actions 本应免费；出现「payments failed / spending limit」通常意味着：账户绑定的付费方式扣款失败，或 Actions 消费额度（spending limit）被设为 0 / 已耗尽，导致 runner 不接单。
- 因为 job 未启动，CI 里的任何业务门禁（build / test / 静态扫描 / e2e）都没有真正运行，所以网页上看到的一片红是「没跑起来」，不代表代码断了。

## 4. 本地可复现门禁复测结果（代码侧已全绿）

在工作区当前代码上逐条跑通与 CI 对应的本地门禁：

| CI job | 本地命令 | 结果 |
| --- | --- | --- |
| go-quality | `go build ./...` / `go vet ./...` / `go test ./...` | ✅ 全绿 |
| e2e | `go test -count=1 ./internal/e2e/...` | ✅ 绿 |
| C 端单测 | `pnpm exec vitest run`（frontend-mini-program） | ✅ 92 文件 / 1032 例 |
| 后台单测 | `pnpm test`（frontend-mini-component） | ✅ 12 文件 / 141 例 |
| 后台类型 | `vue-tsc --noEmit -p tsconfig.json` | ✅ exit 0 |
| 契约审计 | `python scripts/audit_contract.py --strict` | ✅ 无缺口 |
| 体验站自检 | `node tools/demo-server.mjs --selftest --dist=nonexistent` | ✅ 47 通过 / 5 跳过 |
| 离线验签 | `node tools/verify-offline.mjs --selftest` | ✅ 7/7 |
| 双实现交叉 | `node scripts/check_independent_verifier.mjs` | ✅ 一致 |
| Go/Node 签出一致 | `node scripts/check_go_verifier_parity.mjs` | ✅ 一致 |
| C 端静态门禁 | i18n keys/structure、vant tags/props、route、echarts、failure copy、sign core、claim honesty | ✅ 全绿 |
| 后台静态门禁 | element props/tags/icons、table empty-state | ✅ 全绿 |
| C 端构建+预算 | `pnpm build` + icon-font + first-screen budget | ✅ 542.2 / 195.5 KB，预算内 |
| 后台构建+预算 | `pnpm build` + first-screen + admin bundle | ✅ 935.3 / 272.3 KB，整包未回退 |

未在本机复现：`gosec` 安全扫描（本机未装 gosec）、`docker compose config --quiet`（本机无 Docker）；compose 已静态核对——YAML 合法、7 个服务、`.env.example` 覆盖全部 `${VAR:?}` 必填变量。

## 5. 代码侧顺手修复（随本次排查收口）

1. **engagement 时序脆弱测试**：`anti_cheat_test.go` / `streak_test.go` 原本用 `time.Now()` 相对小时构造「今日事件」，凌晨运行时 `-2~-3h` 跨本地午夜被判成前一天，导致 4 例红。改为固定当天中午 `noon()` 构造事件，避开午夜边界；实现按自然日截断的口径本身正确，未改动。
2. **Trace.vue 无效 Vant prop**：`van-button` 的 `full-round` 不是合法 prop（应为 `round`），`van-cell` 的 `icon-color` 不是合法 prop；前者改为 `round`，后者移除 prop、图标主色改由 CSS `.van-cell__icon` 承担。
3. **后台申诉菜单图标**：`AdminLayout.vue` 申诉工单菜单图标名 `Warning` 未在 `main.js` ICONS 注册（运行时空白），改为已注册的 `WarningFilled`。
4. **体验站 gzip 断言无 dist 时误红**：`tools/demo-server.mjs` 两条 gzip/Vary 断言在 `--dist=nonexistent`（CI 实际形态）下静态分支只能 404，断言必然失败；与其它页面类断言一致纳入 `existsSync(index.html)` 判断，无 dist 记 `skip`，有 dist 路径复测通过。

## 6. 待账号侧处理（代码无法替代）

需要仓库 owner 在 GitHub Web 完成：

1. 打开 `Settings → Billing & plans`：检查绑定的支付方式是否失效、是否有未付账单。
2. 核对 Actions 的 **spending limit**：免费额度是否耗尽、付费额度是否被设为 0；按需上调额度或更新支付方式。
3. 处理完成后，在 Actions 页对最新 run 点 `Re-run jobs`；job 能被 runner 接单（`runner_name` 非空、`steps` 有记录）即说明锁定解除。
4. 若账单处理后仍秒失败，再回看 check-run 注解是否变为其它错误码。

## 7. 备注

- C 端 `vue-tsc` 存在 `src/api/planet.ts` 既有类型告警（属性在 `{}` 上不存在）；CI 中该步为 `continue-on-error` 报告态，不阻断合并，留待后续补类型，不在本次 CI 红的成因内。
- 排查通过 GitHub REST API 完成（`github.com` 网页 443 在本机超时，`api.github.com` 可达）；未在任何提交/文档中写入凭据。
