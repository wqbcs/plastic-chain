package migrate

// 00012：新增 challenge_claims（挑战奖励发放事实表）。
//
// 背景：challenges 表一直有 reward_points 字段、C 端也一直印「奖励 200 积分」，
// 但后端从来没有发奖路径 —— 挑战做完，积分不到账。补上闭环需要一张「发过没有」
// 的事实表，唯一的可靠仲裁者是数据库唯一索引，而不是应用层「先查后插」。
//
// 与 00004（task_claims）同构：只落「已发放」事实，不落进度（进度是派生视图，
// 冗余存一份必然漂移）。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00012, down00012)
}

func up00012(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00012 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.ChallengeClaim{})
}

func down00012(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00012 缺少 GORM 句柄（Run() 未注入）")
	}
	if !runDB.Migrator().HasTable(&model.ChallengeClaim{}) {
		log.Println("migrate: 00012 down 时 challenge_claims 已不存在，空操作")
		return nil
	}
	return runDB.Migrator().DropTable(&model.ChallengeClaim{})
}
