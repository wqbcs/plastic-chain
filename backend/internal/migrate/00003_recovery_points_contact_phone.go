package migrate

// 00003：recovery_points 增加 contact_phone（修复 M 端管理员无法登录）。
//
// 为什么是 Go migration 而不是 ALTER TABLE：与 00002 同理，baseline 00001 是
// AutoMigrate，全新库建表时模型里已有 contact_phone；对旧库则需要补列。
// AutoMigrate(&model.RecoveryPoint{}) 本身幂等（无列则加、有列则跳过），
// 且同时适配 MySQL 生产与 sqlite 测试，不依赖 "ADD COLUMN IF NOT EXISTS"
// （该语法 MySQL 8 不支持）。
//
// 归因：AuthHandler.MLogin 按 recovery_points.contact_phone 找点位，再校验
// 关联管理员的 bcrypt 密码；此前模型与建表语句都漏了该列，查询必然报
// "Unknown column"，生产上点位管理员一律登录失败。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00003, down00003)
}

func up00003(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00003 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.RecoveryPoint{})
}

func down00003(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00003 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasColumn(&model.RecoveryPoint{}, "contact_phone") {
		log.Println("migrate: 00003 down 时 contact_phone 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropColumn(&model.RecoveryPoint{}, "contact_phone")
}
