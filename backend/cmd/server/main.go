package main

import (
	"fmt"
	"log"

	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/config"
	"github.com/plastic-chain/backend/internal/migrate"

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

	// 结构迁移不再区分环境（旧模式仅 development AutoMigrate，
	// production 会得到空库且无任何版本记录）。goose 版本表使每次迁移可追溯、
	// 已有库幂等跳过；失败即 fail-closed 拒绝启动（空库上线比不启动更糟）。
	if err := migrate.Run(db); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	r := app.BuildApp(db)

	// 超时未核销的订单需要一个「结局」：否则它们永远挂在 PENDING_VERIFY，
	// 让待核验数字虚高、把派单与碳核算压在错误基数上。
	stopSweep := app.StartOrderExpirySweep(db)
	defer stopSweep()

	addr := fmt.Sprintf(":%s", cfg.Server.Port)
	log.Printf("Server starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
