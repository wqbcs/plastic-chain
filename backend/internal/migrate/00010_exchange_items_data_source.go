package migrate

// 00010：exchange_items 增加 data_source（真实 / 演示 / 测试）。
//
// 为什么商品也要分来源（实拍触发）：
// C 端 /mall 首屏 7 件商品全部叫「[演示] 再生塑料钥匙扣」「[演示] 桌面收纳盒」……
// 用户看到的是商品名，不是内部标记。两条路都不可接受：
//   - 就这么留着：商城在用户眼里就是假的，兑换闭环的可信度直接归零；
//   - 靠名字前缀来过滤：运营改一次名字，演示商品立刻变成"真实在售"。
// 所以来源必须落成列，名字回归纯文案；C 端用中性「示例」角标表达同一件事。
//
// 与 00008 / 00009 同构：AutoMigrate 幂等补列，适配 MySQL 与 sqlite；
// 不做数据回填（存量商品来源由 scripts/backfill_exchange_item_data_source.sql 执行）。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00010, down00010)
}

func up00010(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00010 缺少 GORM 句柄（Run() 未注入）")
	}
	if err := runDB.AutoMigrate(&model.ExchangeItem{}); err != nil {
		return err
	}
	// 存量商品由数据库默认值接管为 REAL：迁移前的商品都按真实在售处理，
	// 把未知当 REAL 是保守选择 —— 宁可多展示也不误藏真实商品。
	var unknown int64
	if err := runDB.Model(&model.ExchangeItem{}).
		Where("data_source IS NULL OR data_source = ''").
		Count(&unknown).Error; err != nil {
		return err
	}
	if unknown > 0 {
		log.Printf("migrate: 00010 有 %d 件商品 data_source 为空，按 REAL 处理（演示商品用 scripts/backfill_exchange_item_data_source.sql 标记）", unknown)
	}
	return nil
}

func down00010(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00010 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasColumn(&model.ExchangeItem{}, "data_source") {
		log.Println("migrate: 00010 down 时 data_source 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropColumn(&model.ExchangeItem{}, "data_source")
}
