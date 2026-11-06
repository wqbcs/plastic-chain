package migrate

// 00004：新增 task_claims（任务奖励领取事实表）。
//
// 为什么只建领取表、不建进度表：进度是对核销/邀请等权威事件的派生视图，
// 冗余存一份必然漂移；而「领取」是不可重放的资金副作用，必须落库并用唯一
// 索引 (user_id, task_id, period_key) 保证并发重复领取只成功一次。
//
// 与 00002/00003 同理使用 Go migration + AutoMigrate：全新库由 baseline 建成，
// 旧库在此补齐；AutoMigrate 幂等，同时适配 MySQL 生产与 sqlite 测试。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00004, down00004)
}

func up00004(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00004 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.TaskClaim{})
}

func down00004(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00004 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasTable(&model.TaskClaim{}) {
		log.Println("migrate: 00004 down 时 task_claims 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropTable(&model.TaskClaim{})
}
