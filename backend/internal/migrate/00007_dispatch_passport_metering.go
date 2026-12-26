package migrate

// 00007：补齐 R12 智能派单、DPP 批次护照两张事实表。
//
// 这两个模型在仓储/服务层被生产代码落库，但既不在 00001 baseline 清单，也没有
// 00002–00006 迁移；旧库（早已把 00001 标记为已应用）不会重跑 baseline，于是
// 线上/便携库上这两张表缺失，对应接口在 SELECT/写入时直接 500：
//   - dispatch_tasks   ：R12 派单决策记录（后台碳减排汇总 SumSavedCarbon）。
//   - batch_passports  ：DPP 生产批次护照（加工坊生命周期 + eIDAS 印章）。
//
// metering_events 属于 baseline 地板（baselineModels 已登记），不在本迁移重复 AutoMigrate：
// 对既有表再跑 AutoMigrate 会触发 GORM 在 MySQL 上删/改唯一索引的脆弱同步（Error 1091）。
//
// 其余 ADR-025 已砍扩展面（scenario / carbon_asset / marketplace / treeproject）
// 与纯内存目录（Planet/UserPlanet/Task/UserTaskProgress）没有生产落库方，不纳入本迁移。

import (
	"database/sql"
	"errors"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00007, down00007)
}

func up00007(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00007 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(
		&model.DispatchTask{},
		&model.BatchPassport{},
	)
}

// down00007：回滚本迁移新建的两张 R12/DPP 表。
func down00007(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00007 缺少 GORM 句柄（Run() 未注入）")
	}
	if runDB.Migrator().HasTable(&model.DispatchTask{}) {
		if err := runDB.Migrator().DropTable(&model.DispatchTask{}); err != nil {
			return err
		}
	}
	if runDB.Migrator().HasTable(&model.BatchPassport{}) {
		if err := runDB.Migrator().DropTable(&model.BatchPassport{}); err != nil {
			return err
		}
	}
	return nil
}
