package migrate

// 00014：新增 appeals（申诉工单，FE-10）。
//
// 背景：用户回收单被驳回后，此前产品内没有任何申诉通道，只能离开产品去外部投诉。
// appeals 记录用户对「被驳回 / 积分未到账」的异议、证据与后台裁决，形成内部闭环。
//
// 与 00012（challenge_claims）同构：Go migration 包裹 AutoMigrate，幂等建表，
// 同时适配 MySQL 与 sqlite。状态机合法性在 service 层用 AppealCanTransition 裁决，
// 迁移只负责建结构。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00014, down00014)
}

func up00014(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00014 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.Appeal{})
}

func down00014(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00014 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasTable(&model.Appeal{}) {
		log.Println("migrate: 00014 down 时 appeals 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropTable(&model.Appeal{})
}
