package migrate

// 00001 baseline：以 GORM AutoMigrate 建立全部核心表。
// goose 约定：Go 迁移必须注册在 NNNNN_name.go 文件中（版本号从文件名解析），
// 因此本迁移的注册函数独立放在本文件，而不是 migrate.go。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddMigrationNoTx(up00001, down00001)
}

// baselineModels 与历史 main.go 的 AutoMigrate 清单保持一致（搬迁，未增删）。

// up00001：以 GORM AutoMigrate 建立全部核心表（AutoMigrate 本身幂等，
// 已有库上 goose 虽会执行一次本迁移，但不会产生破坏性变更）。
func up00001(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: baseline 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(baselineModels...)
}

// down00001：基线回滚不做删表——baseline 之下没有「更早的结构」可退，
// 删表等于销毁数据。显式空操作并在日志中说明，比假装能回滚诚实。
func down00001(_ *sql.DB) error {
	log.Println("migrate: baseline down 为空操作（不回滚建基线，防数据销毁）")
	return nil
}
