package migrate

// 00008：recycling_orders 增加 data_source（真实 / 演示 / 测试）。
//
// 为什么需要这一列（有实测证据，不是预防性设计）：
// 2026-12-27 的库里 18 单 EXPIRED 全部落在 18:04–19:02 这一小时，16 单 recovery_point_id=0，
// 它们的 notes 被超时任务统一改写成「超时未核销，系统自动关闭」，原本的 demo-seed 标记
// 被冲得一个不剩。于是「后台看板 61.8% 的核验漏斗、32.7% 的超时率」到底反映真实业务
// 还是反映了造数脚本，在数据库里已经无法查证 —— 只能靠翻代码与时间戳猜。
//
// 归因写在 notes 里就等于没写：任何业务写入都能覆盖它。所以来源必须是独立列。
//
// 与 00003 同构：AutoMigrate(&model.RecyclingOrder{}) 幂等补列，同时适配 MySQL 与 sqlite，
// 不依赖 "ADD COLUMN IF NOT EXISTS"。
//
// 本迁移**不做数据回填**。存量行的来源需要逐条判定依据（notes 是否 demo-seed、
// 核销码过期时间是否早于创建时间这类结构性矛盾），属于数据治理动作而非结构变更，
// 由 scripts/backfill_order_data_source.sql 单独执行、可回滚、可复核。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00008, down00008)
}

func up00008(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00008 缺少 GORM 句柄（Run() 未注入）")
	}
	if err := runDB.AutoMigrate(&model.RecyclingOrder{}); err != nil {
		return err
	}
	// 存量行由数据库默认值接管为 REAL（迁移前写入的行确实都是"来源未知"，
	// 但把未知一律当 REAL 是保守选择：宁可漏标演示数据，不可把真实订单标成演示后
	// 被人"合理地"从口径里剔掉）。
	var unknown int64
	if err := runDB.Model(&model.RecyclingOrder{}).
		Where("data_source IS NULL OR data_source = ''").
		Count(&unknown).Error; err != nil {
		return err
	}
	if unknown > 0 {
		log.Printf("migrate: 00008 有 %d 行 data_source 为空，按 REAL 处理（如需标记演示数据，跑 scripts/backfill_order_data_source.sql）", unknown)
	}
	return nil
}

func down00008(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00008 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasColumn(&model.RecyclingOrder{}, "data_source") {
		log.Println("migrate: 00008 down 时 data_source 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropColumn(&model.RecyclingOrder{}, "data_source")
}
