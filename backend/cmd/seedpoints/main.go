// 示例点位播种命令（演示/答辩环境用）。
//
//	cd backend && go run ./cmd/seedpoints
//
// 行为：recovery_points 为空时写入 3 条兰州理工大学周边示例点位；非空时什么也不做。
// 刻意不挂在服务启动流程里——点位会影响碳账本、派单、覆盖率等一堆下游统计，
// 让「启动服务」顺手改数据是不可接受的副作用。需要时显式跑一次。
package main

import (
	"fmt"
	"log"

	"github.com/plastic-chain/backend/internal/config"
	"github.com/plastic-chain/backend/internal/repository"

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

	repo := repository.NewRecoveryPointRepository(db)
	if err := repo.SeedIfEmpty(); err != nil {
		log.Fatalf("Failed to seed recovery points: %v", err)
	}

	total, err := repo.CountAll()
	if err != nil {
		log.Fatalf("Failed to count recovery points: %v", err)
	}
	log.Printf("recovery_points 现有 %d 条（本命令幂等：非空时不写入）", total)
}
