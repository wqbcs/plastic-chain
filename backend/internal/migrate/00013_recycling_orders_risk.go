package migrate

// 00013：recycling_orders 增加反作弊扫描结论列（SP-8）。
//
// 背景：规则内核 ScanOrderFraud 先以纯函数落地（internal/service/fraud_scanner.go），
// 但结论需要落库才能在后台复核、进举证包统计「风险单占比」。本迁移只补结构列：
//   - risk_score     0–100，越高越可疑；
//   - risk_level     OK / WATCH / RISK；
//   - risk_flags     命中规则码的 JSON 数组文本（如 ["WEIGHT_OUTLIER"]）；
//   - risk_scanned_at 最近一次扫描时间。
//
// 与 00008 同构：AutoMigrate 幂等补列，同时适配 MySQL 与 sqlite，不依赖
// "ADD COLUMN IF NOT EXISTS"。存量行风险分取默认 0、等级 OK，不做历史回填——
// 历史单的可信度判定需要回跑扫描器，属于数据治理动作而非结构变更。

import (
	"database/sql"
	"errors"
	"log"

	"github.com/pressly/goose/v3"

	"github.com/plastic-chain/backend/internal/model"
)

func init() {
	goose.AddMigrationNoTx(up00013, down00013)
}

func up00013(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00013 缺少 GORM 句柄（Run() 未注入）")
	}
	return runDB.AutoMigrate(&model.RecyclingOrder{})
}

func down00013(_ *sql.DB) error {
	if runDB == nil {
		return errors.New("migrate: 00013 缺少 GORM 句柄（Run() 未注入）")
	}
	columns := []string{"risk_scanned_at", "risk_flags", "risk_level", "risk_score"}
	for _, col := range columns {
		if !runDB.Migrator().HasColumn(&model.RecyclingOrder{}, col) {
			log.Printf("migrate: 00013 down 时列 %s 已不存在，跳过", col)
			continue
		}
		if err := runDB.Migrator().DropColumn(&model.RecyclingOrder{}, col); err != nil {
			return err
		}
	}
	return nil
}
