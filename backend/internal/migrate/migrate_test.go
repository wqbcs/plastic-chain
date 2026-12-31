package migrate

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestRun_BaselineCreatesCoreTablesOnEmptyDB 验收「空库能靠 goose 迁移建起核心表」。
func TestRun_BaselineCreatesCoreTablesOnEmptyDB(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, Run(db), "空库首次迁移必须成功")

	// 抽查核心表与 goose 版本表
	for _, table := range []string{"users", "teams", "recycling_orders", "carbon_accounts", "goose_db_version"} {
		var name string
		err := db.Raw("SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name).Error
		require.NoError(t, err)
		require.Equal(t, table, name, "核心表 %s 必须由 baseline 创建", table)
	}

	// 版本记录必须落在 goose_db_version
	var applied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=1 AND is_applied=1").Scan(&applied).Error)
	require.Equal(t, int64(1), applied, "baseline(version 1) 必须被记录为已应用")
}

// TestRun_IdempotentOnExistingDB 验收「已有库能幂等升级」：二次执行不报错、不重复建表。
func TestRun_IdempotentOnExistingDB(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, Run(db))
	require.NoError(t, Run(db), "同一库上重复迁移必须幂等通过")

	// goose 版本表语义：version_id=0 是初始化行、version_id=1 是 baseline。
	// 幂等判据是 baseline 只应用一次，而非「总行数为 1」。
	var baselineApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=1 AND is_applied=1").Scan(&baselineApplied).Error)
	require.Equal(t, int64(1), baselineApplied, "幂等重放后 baseline 仍应只应用 1 次")

	var total int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version").Scan(&total).Error)
	require.Equal(t, int64(16), total, "重放不应产生新的版本记录（0 初始化行 + 1 baseline + 2 supply_type + 3 contact_phone + 4 task_claims + 5 task_shares + 6 notification_preferences + 7 dispatch/passport/metering + 8 orders.data_source + 9 points.data_source + 10 items.data_source + 11 users.data_source + 12 challenge_claims + 13 orders.risk + 14 appeals + 15 orders.reject_reason_code）")

	var v8Applied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=8 AND is_applied=1").Scan(&v8Applied).Error)
	require.Equal(t, int64(1), v8Applied, "00008（orders.data_source）必须被记录为已应用")
	// 这一列决定「看板上的数字能不能上答辩台」：没有它，演示造数与真实业务
	// 在库里长得一模一样（实测 18 单演示超时单的 notes 标记被超时任务冲掉）。
	require.True(t, db.Migrator().HasColumn("recycling_orders", "data_source"),
		"00008 之后 recycling_orders 必须有 data_source 列")

	var v9Applied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=9 AND is_applied=1").Scan(&v9Applied).Error)
	require.Equal(t, int64(1), v9Applied, "00009（points.data_source）必须被记录为已应用")
	// 这一列决定「C 端排行榜会不会把演示点位当网点展示」（实测出现过
	// 「[演示] 校园东门回收点 22.7 kg」摆在真实点位之间）。
	require.True(t, db.Migrator().HasColumn("recovery_points", "data_source"),
		"00009 之后 recovery_points 必须有 data_source 列")

	var v11Applied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=11 AND is_applied=1").Scan(&v11Applied).Error)
	require.Equal(t, int64(1), v11Applied, "00011（users.data_source）必须被记录为已应用")
	// 这一列决定「排行榜上的『塑链用户-001』是同学还是测试残留」：
	// 没有它，59 个巡检账号与真实用户并排霸榜，且无从区分。
	require.True(t, db.Migrator().HasColumn("users", "data_source"),
		"00011 之后 users 必须有 data_source 列")

	var v10Applied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=10 AND is_applied=1").Scan(&v10Applied).Error)
	require.Equal(t, int64(1), v10Applied, "00010（items.data_source）必须被记录为已应用")
	// 这一列决定「商城首屏会不会把『[演示] 再生塑料钥匙扣』当真实商品陈列」：
	// 名字是运营文案，来源必须是列，否则改个名就把造数洗成真货。
	require.True(t, db.Migrator().HasColumn("exchange_items", "data_source"),
		"00010 之后 exchange_items 必须有 data_source 列")

	var v7Applied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=7 AND is_applied=1").Scan(&v7Applied).Error)
	require.Equal(t, int64(1), v7Applied, "00007（dispatch/passport/metering）必须被记录为已应用")
	require.True(t, db.Migrator().HasTable("dispatch_tasks"), "00007 之后必须有 dispatch_tasks 表（否则后台碳减排汇总 500）")
	require.True(t, db.Migrator().HasTable("batch_passports"), "00007 之后必须有 batch_passports 表（否则 DPP 护照查询 500）")
	require.True(t, db.Migrator().HasTable("metering_events"), "00007 之后必须有 metering_events 表（否则订阅计量审计落库 500）")

	var supplyTypeApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=2 AND is_applied=1").Scan(&supplyTypeApplied).Error)
	require.Equal(t, int64(1), supplyTypeApplied, "00002（supply_type）必须被记录为已应用")

	var contactPhoneApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=3 AND is_applied=1").Scan(&contactPhoneApplied).Error)
	require.Equal(t, int64(1), contactPhoneApplied, "00003（recovery_points.contact_phone）必须被记录为已应用")
	require.True(t, db.Migrator().HasColumn("recovery_points", "contact_phone"),
		"00003 之后 recovery_points 必须有 contact_phone 列（否则 /m/login 仍会失败）")

	var taskClaimsApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=4 AND is_applied=1").Scan(&taskClaimsApplied).Error)
	require.Equal(t, int64(1), taskClaimsApplied, "00004（task_claims）必须被记录为已应用")
	require.True(t, db.Migrator().HasTable("task_claims"),
		"00004 之后必须有 task_claims 表（否则任务奖励无法防重复领取）")

	var taskSharesApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=5 AND is_applied=1").Scan(&taskSharesApplied).Error)
	require.Equal(t, int64(1), taskSharesApplied, "00005（task_shares）必须被记录为已应用")
	require.True(t, db.Migrator().HasTable("task_shares"),
		"00005 之后必须有 task_shares 表（否则分享任务没有去重的事实来源）")

	var challengeClaimsApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=12 AND is_applied=1").Scan(&challengeClaimsApplied).Error)
	require.Equal(t, int64(1), challengeClaimsApplied, "00012（challenge_claims）必须被记录为已应用")
	require.True(t, db.Migrator().HasTable("challenge_claims"),
		"00012 之后必须有 challenge_claims 表（否则挑战奖励会重复发放或根本发不出）")

	var riskApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=13 AND is_applied=1").Scan(&riskApplied).Error)
	require.Equal(t, int64(1), riskApplied, "00013（orders.risk）必须被记录为已应用")
	require.True(t, db.Migrator().HasColumn("recycling_orders", "risk_score"),
		"00013 之后 recycling_orders 必须有 risk_score 列（否则反作弊结论无处落库）")
	require.True(t, db.Migrator().HasColumn("recycling_orders", "risk_level"),
		"00013 之后 recycling_orders 必须有 risk_level 列")

	var appealApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=14 AND is_applied=1").Scan(&appealApplied).Error)
	require.Equal(t, int64(1), appealApplied, "00014（appeals）必须被记录为已应用")
	require.True(t, db.Migrator().HasTable("appeals"),
		"00014 之后必须有 appeals 表（否则用户申诉无处落库）")

	var rejectReasonApplied int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM goose_db_version WHERE version_id=15 AND is_applied=1").Scan(&rejectReasonApplied).Error)
	require.Equal(t, int64(1), rejectReasonApplied, "00015（orders.reject_reason_code）必须被记录为已应用")
	require.True(t, db.Migrator().HasColumn("recycling_orders", "reject_reason_code"),
		"00015 之后 recycling_orders 必须有 reject_reason_code 列（否则驳回理由无法结构化下发）")
}
