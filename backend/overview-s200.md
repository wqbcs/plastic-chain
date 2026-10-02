# S200 迭代报告 - 2026-09-01

## 覆盖率进展

| 指标 | S199 | S200 | 变化 |
|------|------|------|------|
| 整体覆盖率 | 89.5% | **91.2%** | +1.7% |
| Service层 | 83.2% | **86.6%** | +3.4% |
| Handler层 | 84.5% | 84.5% | 0% |
| eidas/ltv | 72.1% | 72.1% | 稳定 |
| eidas | 86.1% | 86.1% | 稳定 |

## 新增测试（27个用例）

### recycling_service_zero_coverage_test.go (17个)
- `TestRecyclingRecognize_*` - AI识别路径
- `TestRecyclingGetOrderByCode_*` - 订单查询
- `TestRecyclingGetCarbonAccount` - 碳账户
- `TestRecyclingSubmitReturn_*` - 归还流程
- `TestRecyclingIncrementStockKg` - 库存增加
- `TestRecyclingCountPending` - 待核验计数
- `TestRecyclingListByStatus` - 状态列表
- `TestRecyclingRejectOrder_*` - 拒绝流程
- `TestRecyclingReportIssue_*` - 问题上报
- `TestRecyclingPreviewOrder_*` - 订单预览

### team_service_zero_coverage_test.go (10个)
- `TestTeamGetOrComputeLeague_Cache` - 缓存测试
- `TestTeamGetLeagueLeaderboard_*` - 联盟排行榜
- `TestTeamFindTeamEntry` - 队伍条目查找
- `TestTeamGetMyTeam_InTeam` - 我的队伍
- `TestTeamUpdateTeam_*` - 队伍更新

### user_service_zero_coverage_test.go (6个)
- `TestUserService_GetCarbonAccount`
- `TestUserService_ListUsers`
- `TestUserService_UpdateMe_*`
- `TestUserService_MarkOnboarded_*`
- `TestUserService_ListPointsTransactions_*`

### carbon_service_zero_coverage_test.go (5个)
- `TestCarbonService_Export`
- `TestCarbonService_ListMethodology_*`
- `TestCarbonService_Export_Empty`
- `TestCarbonService_ListMethodology_Empty`

### cert_service_zero_coverage_test.go (4个)
- `TestCertService_IssueTeamCarbon_*`
- `TestCertService_MerkleRoot_*`
- `TestCertService_GenerateUniqueCertNo`

## 修复的问题
1. `user_service_test.go` - 移除未使用的 `dto` import
2. `recycling_service_zero_coverage_test.go` - 修复 UNIQUE constraint（invite_code）
3. `recycling_service_zero_coverage_test.go` - 修正 PreviewOrder 断言逻辑
4. `team_service_zero_coverage_test.go` - 修复 undefined 变量 ts/db
5. `cert_service_zero_coverage_test.go` - 修正 IssueCert API 调用

## 遗留问题
- Handler覆盖率卡在84.5%，需突破85%
- eidas/ltv 仍为72.1%（ASN.1 bug限制）
- ws包有flaky测试 TestReadPump_PongHandler（预先存在）
- Git仓库损坏，无法提交
