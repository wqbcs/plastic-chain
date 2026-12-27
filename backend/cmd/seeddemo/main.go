// Command seeddemo 给本地开发库铺一批「看起来像真的」演示数据。
//
// 为什么需要它：北极星（月度循环塑料总重量）与后台看板的月度序列在空库上
// 全是 0 —— 0 是对的，但没法用来判断「图是不是画歪了」「徽标逻辑对不对」。
// 演示/答辩前也要有东西可看，总不能当场投塑料。
//
// 默认 **dry-run**：只打印将要写入什么、会得到怎样的月度口径，不改库。
// 真的写库要显式加 --apply。所有写入的行都带 demo 标记（订单 notes、
// 用户 open_id、回收点 name 前缀），可用 --clean 一次性删干净 ——
// 演示数据混进真实数据里，是这个项目最不能接受的一类污染。
package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/config"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
)

const (
	demoSeedMark     = "demo-seed"
	demoOpenID       = "demo_seed_user"
	demoPointName    = "[演示] 校园东门回收点（demo-seed）"
	demoPointAddr    = "演示用地址：仅本地开发库可见"
	demoMaterial     = "PET"
	demoCarbonFactor = 1.72 // kgCO2e / kg PET，与碳因子表同量级（演示用）
)

func main() {
	apply := flag.Bool("apply", false, "真的写库（默认只打印计划）")
	clean := flag.Bool("clean", false, "删除所有 demo-seed 标记的行后退出")
	months := flag.Int("months", 6, "覆盖最近几个月（含当月）")
	perMonth := flag.Int("per-month", 3, "每月几笔已核验订单")
	flag.Parse()

	if *months < 1 || *months > 24 {
		log.Fatalf("--months 必须在 1..24 之间，收到 %d", *months)
	}
	if *perMonth < 1 || *perMonth > 50 {
		log.Fatalf("--per-month 必须在 1..50 之间，收到 %d", *perMonth)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败：%v", err)
	}
	// 只在本地库上允许写入：演示数据绝不能落到远端库上。
	if cfg.Database.Host != "127.0.0.1" && cfg.Database.Host != "localhost" {
		log.Fatalf("拒绝执行：DB_HOST=%s 不是本机，演示数据只允许写本地库", cfg.Database.Host)
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.Database.User, cfg.Database.Password, cfg.Database.Host, cfg.Database.Port, cfg.Database.Name)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("连接数据库失败：%v", err)
	}

	if *clean {
		c, err := cleanDemo(db)
		if err != nil {
			log.Fatalf("清理失败：%v", err)
		}
		fmt.Printf("已删除演示数据：订单 %d 笔、用户 %d 个、回收点 %d 个\n", c.orders, c.users, c.points)
		return
	}

	windows := period.TrailingMonths(time.Now(), *months)

	fmt.Printf("库：%s@%s:%d/%s\n", cfg.Database.User, cfg.Database.Host, cfg.Database.Port, cfg.Database.Name)
	fmt.Printf("计划：%d 个自然月 × 每月 %d 笔已核验订单\n\n", len(windows), *perMonth)
	fmt.Println("月份      笔数   合计kg（写入后应显示的月度值）")
	total := 0.0
	perWindow := make([]float64, len(windows))
	for i, w := range windows {
		kg := 0.0
		for j := 0; j < *perMonth; j++ {
			kg += demoWeight(i, j)
		}
		kg = round2(kg)
		perWindow[i] = kg
		total = round2(total + kg)
		fmt.Printf("%-8s  %-5d  %.2f\n", w.Label, *perMonth, kg)
	}
	last := len(windows) - 1
	fmt.Printf("\n合计 %.2f kg；当月（%s）应为 %.2f kg，近 %d 个月合计 %.2f kg\n",
		total, windows[last].Label, perWindow[last], len(windows), total)

	if !*apply {
		fmt.Println("\n[dry-run] 没有写库。确认无误后加 --apply 执行；清理用 --clean。")
		return
	}

	point, err := ensureDemoPoint(repository.NewRecoveryPointRepository(db))
	if err != nil {
		log.Fatalf("建演示回收点失败：%v", err)
	}
	user, err := ensureDemoUser(repository.NewUserRepository(db))
	if err != nil {
		log.Fatalf("建演示用户失败：%v", err)
	}

	orderRepo := repository.NewRecyclingOrderRepository(db)
	written := 0
	for i, w := range windows {
		for j := 0; j < *perMonth; j++ {
			// 每月内错开日期，避免同一天堆成一列（看日粒度时更像真数据）
			day := 3 + j*6
			if day > 27 {
				day = 27
			}
			createdAt := time.Date(w.Start.Year(), w.Start.Month(), day, 10+j, 15, 0, 0, w.Start.Location())
			weight := demoWeight(i, j)

			order := model.RecyclingOrder{
				UserId:              user.ID,
				RecoveryPointID:     point.ID,
				MaterialType:        demoMaterial,
				WeightKg:            weight,
				CarbonReductionKg:   round2(weight * demoCarbonFactor),
				InfluencePoints:     round2(weight * 10),
				VerifyCode:          fmt.Sprintf("DEMO%02d%02d", i+1, j+1),
				VerifyCodeExpiresAt: createdAt.Add(10 * time.Minute),
				Notes:               demoSeedMark,
			}
			if err := orderRepo.Create(&order); err != nil {
				log.Fatalf("写订单失败：%v", err)
			}
			// Create 会强制 PENDING_VERIFY + 当前时间；这里再改回目标日期并核验。
			// 分两步是为了走真实建单路径，而不是手搓一行状态自相矛盾的记录。
			if err := db.Model(&model.RecyclingOrder{}).Where("id = ?", order.ID).
				Updates(map[string]interface{}{"created_at": createdAt}).Error; err != nil {
				log.Fatalf("改创建时间失败：%v", err)
			}
			if err := orderRepo.UpdateStatus(order.ID, "VERIFIED", map[string]interface{}{
				"verified_at": createdAt.Add(2 * time.Hour),
			}); err != nil {
				log.Fatalf("核验订单失败：%v", err)
			}
			written++
		}
	}

	fmt.Printf("\n已写入 %d 笔演示订单（回收点 #%d、用户 #%d）。\n", written, point.ID, user.ID)
	fmt.Println("刷新后台看板：本月循环重量应等于上表最后一行；清理用 --clean。")
}

// demoWeight 给出确定性重量（不随机）：演示数据每次跑都要一致，
// 否则「上次 4.2，这次 5.7」会让人怀疑指标在跳。
func demoWeight(monthIdx, orderIdx int) float64 {
	base := 0.6 + float64(monthIdx%3)*0.4
	return round2(base + float64(orderIdx)*0.35)
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func ensureDemoPoint(repo *repository.RecoveryPointRepository) (*model.RecoveryPoint, error) {
	// 幂等：先按名字在既有点位里找，找到就复用，不重复造「演示回收点 2 号」。
	points, err := repo.ListActive()
	if err == nil {
		for i := range points {
			if points[i].Name == demoPointName {
				return &points[i], nil
			}
		}
	}
	p := model.RecoveryPoint{
		Name:             demoPointName,
		Address:          demoPointAddr,
		Lat:              36.0611,
		Lng:              103.8343,
		Status:           "ACTIVE",
		CapacityPerDayKg: 200,
	}
	if err := repo.CreatePoint(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

func ensureDemoUser(repo *repository.UserRepository) (*model.User, error) {
	if existing, err := repo.FindByOpenID(demoOpenID); err == nil && existing != nil {
		return existing, nil
	}
	u := model.User{
		OpenID:   demoOpenID,
		Nickname: "演示用户（demo-seed）",
		Status:   "ACTIVE",
	}
	if err := repo.Create(&u); err != nil {
		return nil, err
	}
	return &u, nil
}

type cleanCounts struct {
	orders, users, points int64
}

func cleanDemo(db *gorm.DB) (cleanCounts, error) {
	var c cleanCounts
	res := db.Where("notes = ?", demoSeedMark).Delete(&model.RecyclingOrder{})
	if res.Error != nil {
		return c, res.Error
	}
	c.orders = res.RowsAffected

	res = db.Where("open_id = ?", demoOpenID).Delete(&model.User{})
	if res.Error != nil {
		return c, res.Error
	}
	c.users = res.RowsAffected

	res = db.Where("name = ?", demoPointName).Delete(&model.RecoveryPoint{})
	if res.Error != nil {
		return c, res.Error
	}
	c.points = res.RowsAffected
	return c, nil
}
