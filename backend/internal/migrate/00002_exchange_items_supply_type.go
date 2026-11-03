package migrate

// 00002：exchange_items 增加 supply_type（M3 供给显式化）。
//
// 用 Go migration 而不是 ALTER TABLE SQL 的原因：baseline 00001 是 AutoMigrate，
// 在全新库上建表时已经带上当前 model 的 supply_type 列；若这里再执行
// ADD COLUMN 会因列已存在而失败（SQLite/MySQL 都不支持 ADD COLUMN IF NOT
// EXISTS）。AutoMigrate 对 exchange_items 单独再跑一次是幂等的：新库无操作，
// 旧库补列，两种环境都能安全前进。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00002, down00002)
}

func up00002(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00002 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.ExchangeItem{})
}

func down00002(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00002 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasColumn(&model.ExchangeItem{}, "supply_type") {
		log.Println("migrate: 00002 down 时 supply_type 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropColumn(&model.ExchangeItem{}, "supply_type")
}
