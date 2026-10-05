package main

import (
	"fmt"
	"log"

	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/config"
	"github.com/plastic-chain/backend/internal/model"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.Database.User, cfg.Database.Password, cfg.Database.Host, cfg.Database.Port, cfg.Database.Name)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	if cfg.Server.Env == "development" {
		if err := db.AutoMigrate(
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
			&model.OrgCertAuditLog{},      // R12 CO-3 生产者认证审计表
			&model.SatisfactionSurvey{},   // R13 P1 UX-4 NPS·CSI 满意度调研
			&model.CarbonEquivalence{},    // CO-6 碳减排等价物换算
			&model.AuditLog{},             // OP-5 审计日志
			&model.IdempotencyRecord{},    // OP-6 幂等记录
			&model.VerifyEffect{},         // S12 P0-B 核销效果账本
			&model.ProjectMember{},        // S6 参赛核心团队花名册（≠ C 端游戏化 Team）
			&model.IntellectualProperty{}, // S3 知识产权佐证台账（形式审查体检）
			&model.IPInventor{},           // S3 署名顺序（第一作者须为学生）
			&model.ExternalEvidence{},     // S4 外部佐证核对（材料数字 vs 平台重算）
			&model.ShareToken{},           // S-04 消费者碳端点共享令牌
			&model.ProductBOM{},           // F6 履历页结构化 BOM（可验证材料真相）
			&model.TeamGoalRecord{},       // F4 团队集体目标（协作成就 / 里程碑解锁）
			&model.CredentialEvent{},      // F3 履历页 Proof-of-Action 凭证事件（信任底座）
			&model.Plan{},                 // B-01 SaaS 订阅计划
			&model.Subscription{},         // B-01 客户订阅
			&model.MeteringEvent{},        // B-01 计量事件
			&model.Partnership{},          // B-01 合作伙伴
			&model.Commission{},           // B-01 佣金
			&model.BillingSnapshot{},      // B-01 账单快照
		); err != nil {
			log.Fatalf("Failed to run migrations: %v", err)
		}
	}

	r := app.BuildApp(db)

	addr := fmt.Sprintf(":%s", cfg.Server.Port)
	log.Printf("Server starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
