// Package migrate 负责数据库结构迁移（goose）。
//
// 为什么取代「仅 development 的 GORM AutoMigrate」：
// 旧模式 APP_ENV=production 时得到的是一张表都没有的空库（所有接口 500），
// 且 AutoMigrate 无版本记录——没人说得清一个库「迁移到了哪一步」。
// 现在：任何环境启动时都经 goose 执行迁移，版本落在 goose_db_version 表，
// 空库可建表、已有库幂等跳过、生产可启动。
//
// baseline 的实现选择：00001 用 Go migration 包裹既有 AutoMigrate 模型清单，
// 而不是手写 43 张表的 DDL —— 手写必然与 GORM 模型漂移，而 AutoMigrate 本身
// 幂等（已有库重复执行安全）。后续 schema 变更应新增 00002+ 的 SQL 迁移文件，
// 不再扩 baseline（baseline 是「此刻的地板」，不是「永远的全量」）。
package migrate

import (
	"embed"
	"fmt"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

//go:embed migrations
var migrationsFS embed.FS

// runDB 仅在 Run() 执行期间有效：给 baseline 的 Go migration 提供 GORM 句柄
// （goose 的迁移函数签名只给 *sql.DB，而 AutoMigrate 需要 *gorm.DB；
// 迁移发生在进程启动的单线程阶段，结束后即置空）。
var runDB *gorm.DB

// baselineModels 与历史 main.go 的 AutoMigrate 清单保持一致（搬迁，未增删）。
var baselineModels = []interface{}{
	&model.User{},
	&model.CarbonAccount{},
	&model.PointsTransaction{},
	&model.RecyclingOrder{},
	&model.CarbonCoefficient{},
	&model.RecoveryPoint{},
	&model.Product{},
	&model.ExchangeItem{},
	&model.ExchangeOrder{},
	&model.SourceRecord{},
	&model.SysConfig{},
	&model.RefreshToken{},
	&model.InviteRelation{},
	&model.Challenge{},
	&model.Team{},
	&model.TeamMember{},
	&model.Notification{},
	&model.Organization{},
	&model.ContestTemplate{},
	&model.ContestTemplateOrg{},
	&model.ProductionBatch{},
	&model.CertRecord{},
	&model.OrgCertAuditLog{},
	&model.SatisfactionSurvey{},
	&model.CarbonEquivalence{},
	&model.AuditLog{},
	&model.IdempotencyRecord{},
	&model.VerifyEffect{},
	&model.ProjectMember{},
	&model.IntellectualProperty{},
	&model.IPInventor{},
	&model.ExternalEvidence{},
	&model.ShareToken{},
	&model.ProductBOM{},
	&model.TeamGoalRecord{},
	&model.CredentialEvent{},
	&model.Plan{},
	&model.Subscription{},
	&model.MeteringEvent{},
	&model.Partnership{},
	&model.Commission{},
	&model.BillingSnapshot{},
}

// Run 对 db 执行全部待应用迁移。
// dialect 依 GORM 方言自适应：生产 MySQL 用 mysql，测试 sqlite 用 sqlite3 ——
// 这让迁移链路本身可被单测覆盖（空库建表 + 幂等重放），而不是只能靠部署验证。
func Run(db *gorm.DB) error {
	dialect := "mysql"
	if db.Dialector != nil && db.Dialector.Name() == "sqlite" {
		dialect = "sqlite3"
	}
	if err := goose.SetDialect(dialect); err != nil {
		return fmt.Errorf("goose 方言设置失败(%s): %w", dialect, err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("获取底层 *sql.DB 失败: %w", err)
	}
	goose.SetBaseFS(migrationsFS)
	runDB = db
	defer func() { runDB = nil }()
	if err := goose.Up(sqlDB, "migrations"); err != nil {
		return fmt.Errorf("goose 迁移执行失败: %w", err)
	}
	return nil
}
