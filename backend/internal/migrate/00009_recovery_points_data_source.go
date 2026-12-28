package migrate

// 00009：recovery_points 增加 data_source（真实 / 演示 / 测试）。
//
// 为什么点位也要分来源（实拍触发，不是预防性设计）：
// C 端运营看板的回收点排行榜上直接出现了
// 「2  [演示] 校园东门回收点（demo-seed）  22.7 kg」
// —— 演示点位连同 22.7 kg 库存一起摆给普通用户看。这里之所以看起来"没事"，
// 仅仅因为造数时名字里写了 [演示]；运营改一次名字，这条就彻底变成假网点。
// 让口径依赖命名巧合是不可接受的，所以来源必须落成列。
//
// 与 00008 同构：AutoMigrate(&model.RecoveryPoint{}) 幂等补列，适配 MySQL 与 sqlite；
// 不做数据回填（存量点位来源需逐条判定，由 scripts/backfill_point_data_source.sql 执行）。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00009, down00009)
}

func up00009(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00009 缺少 GORM 句柄（Run() 未注入）")
	}
	if err := runDB.AutoMigrate(&model.RecoveryPoint{}); err != nil {
		return err
	}
	// 存量点位由数据库默认值接管为 REAL：迁移前的点位都是真实网点，
	// 把未知当 REAL 是保守选择 —— 宁可多展示也不误藏真实网点。
	var unknown int64
	if err := runDB.Model(&model.RecoveryPoint{}).
		Where("data_source IS NULL OR data_source = ''").
		Count(&unknown).Error; err != nil {
		return err
	}
	if unknown > 0 {
		log.Printf("migrate: 00009 有 %d 个点位 data_source 为空，按 REAL 处理（演示点位用 scripts/backfill_point_data_source.sql 标记）", unknown)
	}
	return nil
}

func down00009(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00009 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasColumn(&model.RecoveryPoint{}, "data_source") {
		log.Println("migrate: 00009 down 时 data_source 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropColumn(&model.RecoveryPoint{}, "data_source")
}
