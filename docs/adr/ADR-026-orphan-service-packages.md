# ADR-026：四个无引用 service 包的最终处置

- 状态：已裁定（2026-11-03）
- 上游：`docs/adr/ADR-025-stub-501-disposition.md` §7 遗留事项 1

## 1. 背景

ADR-025 C 通道删除了 scenario / carbon_asset / marketplace / treeproject 四域的
路由 + handler + 桩测试，但按「最小动作」保留了四个 service 包待裁定。
本 ADR 给出最终处置。

## 2. 判据与证据

| 包 | 代码量 | 未来路线依赖？ | 维护成本 | 结论 |
|---|---|---|---|---|
| `service/scenario` | 486 行（含测试） | 无。方案文档 P1/P2 无任何条目依赖「场景化」；v3 §1.4 已砍 | 死代码 + 单测持续消耗 CI 时间，且给读者「有此能力」的错觉 | **删除** |
| `service/carbon_asset` | 671 行 | 无。企业碳资产交易是 v3 §1.4 明确砍掉项；注意与用户碳账户 `carbon_service`（在用）无关 | 同上 | **删除** |
| `service/marketplace` | 1373 行 | 无。碳交易/跨链是 v3 砍掉项；方案文档商业化路径（§2.6）走赛事举证/品牌合作，不经碳交易 | 最大的孤儿包，误导读者的成本最高 | **删除** |
| `service/treeproject` | 236 行 | 无。植树项目对接（S52）是扩展面，v3 已砍；方案 P2 无对应条目 | 同上 | **删除** |

**不选「保留待用」的理由**：保留=让 2766 行无人调用的代码继续通过编译与测试，
制造「项目有这些能力」的虚假信号（正是本项目反复清算的「表面面积」）；
若未来真需要，git 历史完整可查，`git revert` 一个删除提交的成本远低于
长期维护死面的成本。**不选「合并进其他包」**：四包间无共享抽象，合并只会
把死代码换个地方放。

## 3. 删前核查（三证，与 C 通道同标准）

1. **跨包引用**：`Select-String` 全 backend 扫 `service/<pkg>`，四包均仅剩包内自引用
   （app.go / stub_handlers.go 的引用已随 C 通道移除）。
2. **前端引用**：P1-02 C 通道已核（双前端零命中），本轮复跑契约审计确认孤儿路由
   数不再含四域（93 条中已无 scenario/carbon-assets/marketplace/trees 前缀）。
3. **外部脚本/文档引用**：`scripts/` 无 import；契约审计扫描器按路由事实工作，
   不依赖包名。

## 4. 处置与验收

- 删除 `backend/internal/service/{scenario,carbon_asset,marketplace,treeproject}` 四个目录
  （含包内单测——它们是死代码的测试，随死代码同命运）。
- 验收：`go build ./...` / `go vet ./...` exit 0；全量 `go test -race ./...` EXIT=0 不破坏；
  `git grep` 四包名零命中（除 ADR 与历史文档）。

## 5. 后果

- backend Go 包数 -4，源码 -2766 行；CI 时间略降。
- 若未来商业化验证（§2.6）翻盘任一域，恢复路径 = `git revert` + 重新走「先契约后实现」，
  而不是把死代码当「半成品」供着。
