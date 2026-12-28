package migrate

// 00011：users 增加 data_source（真实 / 演示 / 测试）。
//
// 为什么用户也要分来源（实拍触发）：
// C 端 /leaderboard 首屏是「塑链用户-001 92 分」「塑链用户-001 92 分」「塑链用户-001 92 分」……
// 59 个账号全部来自历次巡检与自动化测试的 demo: 前缀登录（demo:verifyerr-ui-*、
// demo:e2e-*、demo:fmt-probe-* 等）。它们不是"演示数据"，是测试残留，
// 却和 seeddemo 造的演示用户混在一起霸榜 —— 榜单是 C 端激励的核心页，
// 整屏机器人名字会直接摧毁"我在和同学比"的感知。
//
// 与 00008~10 同构：AutoMigrate 幂等补列，适配 MySQL 与 sqlite；
// 存量判定由 scripts/backfill_user_data_source.sql 执行（规则可辩护，不猜）。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00011, down00011)
}

func up00011(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00011 缺少 GORM 句柄（Run() 未注入）")
	}
	// 这里**不能**用 AutoMigrate(&model.User{})：
	// users.open_id 的 tag 是无名 uniqueIndex，GORM 据此算出索引名 uni_users_open_id，
	// 而历史建表用的是 idx_users_open_id —— AutoMigrate 会先 DROP uni_users_open_id
	// 再重建，直接 Error 1091 把整条迁移链拦死（实测踩到，后端启动即退出）。
	// 只补这一列与它的索引，不碰既有索引。
	if !runDB.Migrator().HasColumn(&model.User{}, "DataSource") {
		if err := runDB.Migrator().AddColumn(&model.User{}, "DataSource"); err != nil {
			return err
		}
	}
	if !runDB.Migrator().HasIndex(&model.User{}, "idx_users_data_source") {
		if err := runDB.Migrator().CreateIndex(&model.User{}, "idx_users_data_source"); err != nil {
			return err
		}
	}
	// 存量用户由默认值接管为 REAL：迁移前的注册用户都是真实账号，
	// 把未知当 REAL 是保守选择 —— 宁可多展示也不误藏真实用户。
	var unknown int64
	if err := runDB.Model(&model.User{}).
		Where("data_source IS NULL OR data_source = ''").
		Count(&unknown).Error; err != nil {
		return err
	}
	if unknown > 0 {
		log.Printf("migrate: 00011 有 %d 个用户 data_source 为空，按 REAL 处理（测试残留用 scripts/backfill_user_data_source.sql 标记）", unknown)
	}
	return nil
}

func down00011(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00011 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasColumn(&model.User{}, "data_source") {
		log.Println("migrate: 00011 down 时 data_source 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropColumn(&model.User{}, "data_source")
}
