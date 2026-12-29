package migrate

// 00015：recycling_orders 增加结构化驳回理由码列（FE-10）。
//
// 背景：此前 RejectOrder 只把驳回原因写进 notes 自由文本，C 端无法按本地语言
// 映射、后台也无法按码聚合。本迁移补 reject_reason_code 列，与申诉理由码同一份
// 四类枚举（MATERIAL_MISMATCH / WEIGHT_DIFF / NOT_OFFSITE / OTHER）。
//
// 与 00008 / 00013 同构：AutoMigrate 幂等补列，同时适配 MySQL 与 sqlite，不依赖
// "ADD COLUMN IF NOT EXISTS"。存量行理由码取空串，不做历史回填。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00015, down00015)
}

func up00015(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00015 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.RecyclingOrder{})
}

func down00015(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00015 缺少 GORM 句柄（Run() 未注入）")
	}
	col := "reject_reason_code"
	if !runDB.Migrator().HasColumn(&model.RecyclingOrder{}, col) {
		log.Println("migrate: 00015 down 时列 reject_reason_code 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropColumn(&model.RecyclingOrder{}, col)
}
