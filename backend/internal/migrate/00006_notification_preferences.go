package migrate

// 00006：新增 notification_preferences（通知订阅偏好事实表）。
//
// 此前订阅开关只写客户端缓存，服务端 Notify 完全不读偏好：用户关掉「星球解锁」
// 依旧会收到推送，页面上的开关是装饰品。本表用 (user_id, event_type) 唯一键
// 记录「显式选择」，没有记录的组合默认开启，因此新增事件类型无需补数据。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00006, down00006)
}

func up00006(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00006 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.NotificationPreference{})
}

func down00006(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00006 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasTable(&model.NotificationPreference{}) {
		log.Println("migrate: 00006 down 时 notification_preferences 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropTable(&model.NotificationPreference{})
}
