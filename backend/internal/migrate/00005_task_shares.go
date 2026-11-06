package migrate

// 00005：新增 task_shares（分享行为事实表）。
//
// 分享任务此前没有权威数据源，只能对外标注「暂未开放」。客户端可以上报
// 「我刚分享了一次」，但服务端必须按自然日去重——否则同一动作可无限上报，
// 任务奖励就变成刷分入口。唯一索引 (user_id, period_key) 承担这个裁决。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00005, down00005)
}

func up00005(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00005 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.TaskShare{})
}

func down00005(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00005 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasTable(&model.TaskShare{}) {
		log.Println("migrate: 00005 down 时 task_shares 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropTable(&model.TaskShare{})
}
