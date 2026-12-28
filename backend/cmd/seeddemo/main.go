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
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/config"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/crypto"
)

const (
	demoSeedMark  = "demo-seed"
	demoOpenID    = "demo_seed_user"
	demoPointName = "[演示] 校园东门回收点（demo-seed）"
	demoPointAddr = "甘肃省兰州市七里河区兰工坪路 287 号东门（示范点位）"
	// 演示点位贴在兰工坪校区东门东侧约 230 米：早期种子把它放在 4 公里外的城关，
	// C 端地图 fitBounds 会被这一个点拉到全城，三个真实点位挤成一小团点不中。
	demoPointLat     = 36.0551
	demoPointLng     = 103.78
	demoMaterial     = "PET"
	demoCarbonFactor = 1.72 // kgCO2e / kg PET，与碳因子表同量级（演示用）
	// legacyDemoItemPrefix 是 00010 之前的临时做法：商品表没有来源列，
	// 只能把「[演示] 」塞进名字当标记。问题是名字就是用户看到的商品名，
	// 商城首屏 7 件全叫「[演示] xxx」，商城在用户眼里就是假的。
	// 现在来源落在 exchange_items.data_source，名字回归纯文案；
	// 这个常量只留给 --clean 兼容存量带前缀的行，新数据不再写前缀。
	legacyDemoItemPrefix = "[演示] "
	// 演示核验员账号：闭环里唯一把「已投递」变成「积分」的角色。
	// 没有它，本机永远测不到 M 端（/m/login → 扫码核销 → 积分落账）这一段，
	// 而这一段正是整条链路唯一还没被演示数据覆盖的地方。
	demoVerifierPhone    = "13900000001"
	demoVerifierPassword = "Verifier@2026"
	demoVerifierOpenID   = "demo_seed_verifier"
	// demoPeerOpenIDPrefix 演示同学的 open_id 前缀。
	// 刻意不用 "demo:" 前缀：那是巡检/单测的演示登录前缀，回填脚本会把它们标成
	// TEST 并从榜单排除 —— 演示同学必须是 DEMO，才能留在榜上撑住「有人在比」。
	demoPeerOpenIDPrefix = "demo_seed_peer_"
	// demoTeamInvitePrefix 演示团队的邀请码前缀。团队表没有来源列（聚合指标本来
	// 就不落库），认队与回收都靠这个稳定前缀，和商品那条 legacyDemoItemPrefix 同理。
	demoTeamInvitePrefix = "DEMO-TEAM-"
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
		fmt.Printf("已删除演示数据：订单 %d 笔、用户 %d 个、回收点 %d 个、商品 %d 件、团队 %d 支\n",
			c.orders, c.users, c.points, c.items, c.teams)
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

	fmt.Printf("\n商城商品（%d 件，已存在的会跳过）：\n", len(demoItems()))
	fmt.Printf("%-22s %-8s %-6s %-6s %s\n", "名称", "分类", "积分", "库存", "供应方式")
	for _, it := range demoItems() {
		fmt.Printf("%-22s %-8s %-6d %-6d %s\n", it.name, it.category, it.points, it.stock, it.supply)
	}
	last := len(windows) - 1
	fmt.Printf("\n合计 %.2f kg；当月（%s）应为 %.2f kg，近 %d 个月合计 %.2f kg\n",
		total, windows[last].Label, perWindow[last], len(windows), total)

	if !*apply {
		fmt.Println("\n[dry-run] 没有写库。确认无误后加 --apply 执行；清理用 --clean。")
		return
	}

	point, err := ensureDemoPoint(db, repository.NewRecoveryPointRepository(db))
	if err != nil {
		log.Fatalf("建演示回收点失败：%v", err)
	}
	user, err := ensureDemoUser(repository.NewUserRepository(db))
	if err != nil {
		log.Fatalf("建演示用户失败：%v", err)
	}
	// 演示点位必须挂上核验员，否则 /m/login 按 contact_phone 查不到点位，
	// M 端在这套演示数据上依然登不进（这就是本轮修的那个断裂）。
	if err := ensureDemoVerifier(db, repository.NewUserRepository(db), repository.NewRecoveryPointRepository(db), point); err != nil {
		log.Fatalf("建演示核验员失败：%v", err)
	}

	orderRepo := repository.NewRecyclingOrderRepository(db)
	// 幂等键：演示订单的 verify_code 是确定性编号（DEMO0101…），同一编号
	// 只会描述「同一个月同一笔」。没有这一步，重复跑 --apply 就会再插一遍，
	// 而月度循环重量正是这个产品的北极星指标 —— 多跑两次就把指标翻倍，
	// 且看不出任何异常（页面数字只是变大，图也照样好看）。
	var seededCodes []string
	if err := db.Model(&model.RecyclingOrder{}).Where("notes = ?", demoSeedMark).Pluck("verify_code", &seededCodes).Error; err != nil {
		log.Fatalf("读已有演示订单失败：%v", err)
	}
	seeded := make(map[string]bool, len(seededCodes))
	for _, c := range seededCodes {
		seeded[c] = true
	}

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
			code := fmt.Sprintf("DEMO%02d%02d", i+1, j+1)
			if seeded[code] {
				continue
			}

			order := model.RecyclingOrder{
				UserId:              user.ID,
				RecoveryPointID:     point.ID,
				MaterialType:        demoMaterial,
				WeightKg:            weight,
				CarbonReductionKg:   round2(weight * demoCarbonFactor),
				InfluencePoints:     round2(weight * 10),
				VerifyCode:          code,
				VerifyCodeExpiresAt: createdAt.Add(10 * time.Minute),
				Notes:               demoSeedMark,
				// 来源必须落库，不能只写在 notes：超时任务会把 notes 改写成
				// 「超时未核销，系统自动关闭」，实测已经发生过一次（18 单演示数据
				// 的 demo 标记被全部冲掉，导致看板口径无法解释）。见 00008 迁移。
				DataSource: model.DataSourceDemo,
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

	items, err := ensureDemoItems(db)
	if err != nil {
		log.Fatalf("写演示商品失败：%v", err)
	}
	fmt.Printf("商城演示商品：新增/补图 %d 件（其余已存在且已配图，幂等跳过），现在共有 %d 件可用。\n",
		items, len(demoItems()))

	peers, err := ensureDemoPeers(db)
	if err != nil {
		log.Fatalf("写演示同学失败：%v", err)
	}
	fmt.Printf("演示同学：新增/补齐积分与碳数据 %d 位（共 %d 位，来源 DEMO）。\n", peers, len(demoPeers()))

	teams, err := ensureDemoTeams(db)
	if err != nil {
		log.Fatalf("写演示团队失败：%v", err)
	}
	fmt.Printf("演示团队：新建/补成员 %d 处（共 %d 支，成员为上述演示同学）。\n", teams, len(demoTeams()))
	fmt.Println("刷新后台看板：本月循环重量应等于上表最后一行。")
	fmt.Println("刷新 C 端 /mall：应能看到带「示例」角标的商品并走通兑换；清理用 --clean。")
}

// demoItemImage 把商品的二级分类 slug 映射成演示主图路径。
//
// 为什么按 slug 推导而不是在表里再写一列：图与商品的关系在这里是 1:1 且
// 命名稳定（KEYCHAIN → keychain.webp），多写一列只会多一处能和文件名走散。
// 图片资源随 C 端发在 public/images/items 下，走站内绝对路径；真实运营
// 上传的图仍是 CDN 绝对地址，两种写法前端都直接可用。
func demoItemImage(slug string) string {
	if slug == "" {
		return ""
	}
	return "/images/items/" + strings.ToLower(slug) + ".webp"
}

// demoItem 是演示商品的种子定义：写成确定性表格而不是随机生成，
// 每次跑出来的价格、库存、分类都可复核。
//
// 为什么需要它：商城页面在空库上只会显示「暂无商品」，而「回收 → 积分 →
// 兑换」是这个产品的核心闭环 —— 空商城等于闭环断在最后一环，看图看不出
// 任何东西（既看不出卡片的排版对不对，也看不出积分门槛是否合理）。
type demoItem struct {
	name       string
	desc       string
	material   string
	points     int
	stock      int
	supply     string
	sort       int
	category   string
	categoryL2 string
}

// demoItems 覆盖四个一级分类，且刻意包含：
//   - 一个 50 分的低价款：访客只看几次回收就能兑换，闭环才验证得动；
//   - 一个库存 3 的紧张款：看得见「仅剩」状态；
//   - 一个 VIRTUAL 虚拟款：不要求自提点，验证「虚拟商品免选点」分支。
//
// demoPeer 一位「演示同学」：榜单要在排除巡检/测试残留之后仍然有人可比。
//
// 为什么必须造这一组人：
// 00011 把 59 个 demo: 前缀账号标成 TEST 并从榜单排除后，dev 库的积分榜**直接空掉**
// （真实用户只有 admin 与 seeddemo 的演示用户，后者 0 分）。空榜比假榜更伤：
// 用户点进排行榜看到"暂无数据"，等于告诉他这件产品没人用。
// 所以演示数据要覆盖"有人在比"这件事，且昵称必须像同学，不能叫「塑链用户-001」。
type demoPeer struct {
	openID   string
	nickname string
	points   int
	carbonKg float64
}

func demoPeers() []demoPeer {
	// 分数有梯度、昵称带校园气，避免"一眼机器人"：一串同分 + 编号名字是最伤的形态。
	return []demoPeer{
		{demoPeerOpenIDPrefix + "01", "小林爱回收", 480, 24.60},
		{demoPeerOpenIDPrefix + "02", "环工2301·阿哲", 420, 21.35},
		{demoPeerOpenIDPrefix + "03", "塑料瓶猎人", 365, 18.40},
		{demoPeerOpenIDPrefix + "04", "今天攒够了吗", 310, 15.80},
		{demoPeerOpenIDPrefix + "05", "张校草在回收", 265, 12.45},
		{demoPeerOpenIDPrefix + "06", "奶茶杯终结者", 220, 10.10},
		{demoPeerOpenIDPrefix + "07", "宿舍楼长小陈", 175, 7.60},
		{demoPeerOpenIDPrefix + "08", "刚开始的阿May", 120, 5.20},
	}
}

// ensureDemoPeers 幂等铺演示同学：按 open_id 复用账号，
// 积分按 (user_id, source_type='demo_seed_peer') 是否已有流水判断是否需要补，
// 碳账户按 total_carbon_reduction_kg 是否已等于目标值判断。
// 全部打 DEMO，--clean 能整组回收。
func ensureDemoPeers(db *gorm.DB) (int, error) {
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	touched := 0

	for i, p := range demoPeers() {
		u, err := userRepo.FindByOpenID(p.openID)
		if err != nil || u == nil {
			// invite_code 有唯一索引：演示账号同样要给稳定且不冲突的值。
			u = &model.User{
				OpenID:     p.openID,
				Nickname:   p.nickname,
				Status:     "ACTIVE",
				InviteCode: fmt.Sprintf("DEMO%02d", i+1),
				DataSource: model.DataSourceDemo,
			}
			if err := userRepo.Create(u); err != nil {
				return touched, err
			}
		}

		// 积分流水：幂等键就是 source_type，重复跑不会把分数翻倍。
		var existing int64
		if err := db.Model(&model.PointsTransaction{}).
			Where("user_id = ? AND source_type = ?", u.ID, "demo_seed_peer").
			Count(&existing).Error; err != nil {
			return touched, err
		}
		if existing == 0 {
			if err := pointsRepo.AddEarn(u.ID, p.points, "demo_seed_peer", p.openID, "演示同学积分（demo-seed）"); err != nil {
				return touched, err
			}
			touched++
		}

		// 碳账户：榜单按 carbon_accounts 汇总，必须与积分榜的"人"对齐。
		var acct model.CarbonAccount
		err = db.Where("user_id = ?", u.ID).First(&acct).Error
		if err == gorm.ErrRecordNotFound {
			acct = model.CarbonAccount{UserID: u.ID, BadgeLevel: "BRONZE"}
			if err := db.Create(&acct).Error; err != nil {
				return touched, err
			}
			err = nil
		}
		if err != nil {
			return touched, err
		}
		if round2(acct.TotalCarbonReductionKg) != round2(p.carbonKg) {
			if err := db.Model(&model.CarbonAccount{}).Where("user_id = ?", u.ID).
				Updates(map[string]interface{}{
					"total_carbon_reduction_kg": p.carbonKg,
					"total_recycled_kg":         round2(p.carbonKg / demoCarbonFactor),
					"cycles_completed":          int(p.carbonKg / 2),
				}).Error; err != nil {
				return touched, err
			}
			touched++
		}
	}
	return touched, nil
}

// demoTeam 是一个演示团队的静态定义：名称、类型、邀请码、以及由哪几位演示同学组成。
// 成员刻意复用 ensureDemoPeers 造的 8 位 —— 同一个"人"在个人榜和团队榜里必须是同一个账号，
// 否则两个榜互相矛盾（榜上第 1 名小林爱回收不属于任何队，团队榜却冒出另一个小林）。
type demoTeam struct {
	name       string
	kind       string // CLASS/DORM/FREE
	inviteCode string
	members    []string // 演示同学 open_id；第一个自动当队长
}

func demoTeams() []demoTeam {
	return []demoTeam{
		{"环工2301班", "CLASS", "DEMO-TEAM-01", []string{demoPeerOpenIDPrefix + "01", demoPeerOpenIDPrefix + "02", demoPeerOpenIDPrefix + "03"}},
		{"6号楼 402 宿舍", "DORM", "DEMO-TEAM-02", []string{demoPeerOpenIDPrefix + "04", demoPeerOpenIDPrefix + "05"}},
		{"绿源回收社", "FREE", "DEMO-TEAM-03", []string{demoPeerOpenIDPrefix + "06", demoPeerOpenIDPrefix + "07", demoPeerOpenIDPrefix + "08"}},
	}
}

// ensureDemoTeams 幂等铺演示团队：按邀请码认队，缺的队建、缺的成员补。
// 已存在的队不覆盖名字/队长——管理员在后台改过的运营动作不该被种子反压。
func ensureDemoTeams(db *gorm.DB) (int, error) {
	touched := 0
	for _, def := range demoTeams() {
		var team model.Team
		if err := db.Where("invite_code = ?", def.inviteCode).Find(&team).Error; err != nil {
			return touched, err
		}
		if team.ID == 0 {
			team = model.Team{
				Name:       def.name,
				Type:       def.kind,
				Status:     "ACTIVE",
				InviteCode: def.inviteCode,
			}
			if err := db.Create(&team).Error; err != nil {
				return touched, err
			}
			touched++
		}

		for i, openID := range def.members {
			var u model.User
			if err := db.Where("open_id = ?", openID).Find(&u).Error; err != nil {
				return touched, err
			}
			if u.ID == 0 {
				return touched, fmt.Errorf("演示团队 %s 的成员 %s 不存在（先跑一次 --apply 铺演示同学）", def.name, openID)
			}
			var existing model.TeamMember
			if err := db.Where("user_id = ?", u.ID).Find(&existing).Error; err != nil {
				return touched, err
			}
			if existing.ID == 0 {
				role := "member"
				if i == 0 {
					role = "captain"
					// CaptainUserID 是 O(1) 直查列，建队时还没成员，只能这时补上。
					if err := db.Model(&model.Team{}).Where("id = ? AND captain_user_id = 0", team.ID).
						Update("captain_user_id", u.ID).Error; err != nil {
						return touched, err
					}
				}
				if err := db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: role}).Error; err != nil {
					return touched, err
				}
				touched++
			}
			// 已有 membership 行就什么都不做：user_id 上有唯一索引（一人一队），
			// 且这个账号可能已被真实团队收走 —— 演示种子不该把真人从队里踢出去。
		}
	}
	return touched, nil
}

func demoItems() []demoItem {
	return []demoItem{
		{"再生塑料钥匙扣", "回收 PET 压片+激光刻字，校园限定款", "100%再生PET", 50, 120, model.SupplyTypePartnerPickup, 10, "ART", "KEYCHAIN"},
		{"桌面收纳盒", "三格分区，rPET 一体注塑，边角做了圆润处理", "95%再生PET+5%PP", 260, 40, model.SupplyTypePartnerPickup, 20, "OFFICE", "DESK"},
		{"折叠菜篮", "可压扁收纳，承重 8kg，用于替代一次性塑料袋", "80%再生PP", 300, 25, model.SupplyTypePartnerPickup, 30, "HOME", "KITCHEN"},
		{"磨砂水杯", "双层隔热，杯壁含回收 PET 碎料可见纹理", "90%再生PET", 500, 12, model.SupplyTypePartnerPickup, 40, "OFFICE", "DRINKWARE"},
		{"再生陶塑花盆", "注塑盖体+回收陶粒，套装含接水盘", "70%再生PP+陶粒", 600, 8, model.SupplyTypePartnerPickup, 50, "HOME", "GARDEN"},
		{"电子环保护照皮肤", "兑换即时生效，无需自提，可在护照页切换", "虚拟权益（无物料）", 80, 999, model.SupplyTypeVirtual, 5, "ART", "DIGITAL"},
		{"联名限定环保托特包", "合作方联名，限量编号，售完不补", "100%再生帆布+RPET", 1200, 3, model.SupplyTypePartnerPickup, 60, "LIMITED", "BAG"},
	}
}

// ensureDemoItems 幂等铺演示商品：按完整名字查重，已存在的跳过，
// 不覆盖管理员在后台改过的库存/上下架状态（演示数据不该反压真实运营操作）。
func ensureDemoItems(db *gorm.DB) (int, error) {
	seeds := demoItems()
	names := make([]string, 0, len(seeds))
	for _, s := range seeds {
		names = append(names, s.name)
	}

	var existing []string
	if err := db.Model(&model.ExchangeItem{}).Where("name IN ?", names).Pluck("name", &existing).Error; err != nil {
		return 0, err
	}
	have := make(map[string]bool, len(existing))
	for _, n := range existing {
		have[n] = true
	}

	created := 0
	updated := 0
	for i, s := range seeds {
		full := s.name
		if have[full] {
			// 幂等补图：只补 image_url 还是空的行。运营自己填过的图一律不动 ——
			// 演示种子不该反压真实运营操作（与库存/上下架同一条纪律）。
			res := db.Model(&model.ExchangeItem{}).
				Where("name = ? AND (image_url IS NULL OR image_url = '')", full).
				Update("image_url", demoItemImage(s.categoryL2))
			if res.Error != nil {
				return created + updated, res.Error
			}
			updated += int(res.RowsAffected)
			continue
		}
		item := model.ExchangeItem{
			// spu_id/swu_id 在这张表里只是「同一商品的主子关系」占位，没有外键，
			// 也不参与任何联表查询；给每件演示商品一个稳定的不重复值即可。
			SpuID:          uint(90000 + i),
			SkuID:          uint(90000 + i),
			Name:           full,
			Description:    s.desc,
			Material:       s.material,
			RequiredPoints: s.points,
			StockQuantity:  s.stock,
			SupplyType:     s.supply,
			IsActive:       true,
			SortOrder:      s.sort,
			Category:       s.category,
			CategoryL2:     s.categoryL2,
			ImageURL:       demoItemImage(s.categoryL2),
			// 演示商品必须打标：名字不再承担来源语义（见 legacyDemoItemPrefix 注释）。
			DataSource: model.DataSourceDemo,
		}
		if err := db.Create(&item).Error; err != nil {
			return created + updated, err
		}
		created++
	}
	return created + updated, nil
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

// ensureDemoPoint 建（或复用）演示点位，并把同名重复的点收敛成一条。
//
// 查找必须走**不筛数据源**的查询。早先这里调 repo.ListActive()，而 ListActive
// 内部带 realSourceCond（只返回 REAL 数据源的点位，见 recovery_point_repository.go），
// 于是每次 seed 都「找不到」演示点位、再建一条新的 —— 凌晨连跑三次 seeddemo，
// 库里就多出三条同名同址、同样绑在演示核验员名下的演示点位。
//
// 那不只是脏数据。一个核验员名下挂多个点位后，核销时的归属裁决
// (recycling_service.resolveAttribution) 会因「管多个点就不许猜」退回订单原有归属；
// 未归属单（recovery_point_id = 0）核销完仍是 0，AdjustStockKg 被整段跳过 ——
// 真实收到的料在系统里不存在，而派单容量过滤器读的正是这个库存，点位越显空
// 就越继续被派单。订单 129/130 的 verify_effects 里只有 POINTS / CARBON、
// 没有 STOCK 行，就是这条链留下来的痕迹。
//
// 所以收敛不是打扫卫生：它让「一码归一点」这个前提重新成立。保留 id 最小的一条，
// 其余同名演示点位只在没有任何订单/派单引用时删除；有引用的留着并打日志，
// 因为删掉被引用的点位会把那些订单变成新的 0 归属，比脏数据更难查。
func ensureDemoPoint(db *gorm.DB, repo *repository.RecoveryPointRepository) (*model.RecoveryPoint, error) {
	var sameName []model.RecoveryPoint
	if err := db.Where("name = ?", demoPointName).Order("id ASC").Find(&sameName).Error; err != nil {
		return nil, err
	}

	var keep *model.RecoveryPoint
	for i := range sameName {
		p := &sameName[i]
		if keep == nil {
			keep = p
			continue
		}
		var orderRefs, dispatchRefs int64
		if err := db.Model(&model.RecyclingOrder{}).Where("recovery_point_id = ?", p.ID).Count(&orderRefs).Error; err != nil {
			return nil, err
		}
		if err := db.Model(&model.DispatchTask{}).Where("assigned_point_id = ?", p.ID).Count(&dispatchRefs).Error; err != nil {
			return nil, err
		}
		if orderRefs > 0 || dispatchRefs > 0 {
			log.Printf("[seeddemo] duplicate demo point kept (still referenced) id=%d orders=%d dispatch=%d", p.ID, orderRefs, dispatchRefs)
			continue
		}
		if err := db.Delete(&model.RecoveryPoint{}, p.ID).Error; err != nil {
			return nil, err
		}
		log.Printf("[seeddemo] duplicate demo point removed id=%d", p.ID)
	}

	if keep != nil {
		// 早期种子坐标在 4 公里外的城关区、地址写着「仅本地开发库可见」，
		// 而 C 端卡片与地图都直接展示这两项。漂移就订正回校园东门，
		// 让「附近回收点」的视野集中在真实点位周围，也避免把内部说明
		// 当成地址发给用户看。
		if keep.Lat != demoPointLat || keep.Lng != demoPointLng || keep.Address != demoPointAddr {
			if err := repo.UpdateFields(keep.ID, map[string]interface{}{
				"lat":     demoPointLat,
				"lng":     demoPointLng,
				"address": demoPointAddr,
			}); err != nil {
				return nil, err
			}
			keep.Lat = demoPointLat
			keep.Lng = demoPointLng
			keep.Address = demoPointAddr
		}
		return keep, nil
	}

	p := model.RecoveryPoint{
		Name:             demoPointName,
		Address:          demoPointAddr,
		Lat:              demoPointLat,
		Lng:              demoPointLng,
		Status:           "ACTIVE",
		CapacityPerDayKg: 200,
		// 演示点位必须打标：它此前靠名字里的 [演示] 才"看起来"是演示，
		// 而名字随时会被运营改掉。实拍里它带着 22.7 kg 库存排在
		// C 端排行榜真实点位之间。见 00009 迁移。
		DataSource: model.DataSourceDemo,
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
		// 演示账号必须打标：排行榜只排除 TEST 残留、保留 DEMO，
		// 所以这个标记决定「演示库的榜单是有人还是空的」。
		DataSource: model.DataSourceDemo,
	}
	if err := repo.Create(&u); err != nil {
		return nil, err
	}
	return &u, nil
}

// ensureDemoVerifier 建（或复用）演示核验员账号并把它绑到演示点位上。
//
// 幂等口径：
//   - 账号按 open_id 复用，已存在时只在口令为空/与期望不一致时才重写 hash，
//     避免每次 seed 都让正在用的口令失效；
//   - 点位的 contact_phone / manager_user_id 每次都校正（这是 M 端登录的索引，
//     被手工改歪了也要能靠 seed 拉回来）。
func ensureDemoVerifier(db *gorm.DB, users *repository.UserRepository, points *repository.RecoveryPointRepository, point *model.RecoveryPoint) error {
	hash, err := crypto.BcryptHash(demoVerifierPassword, 10)
	if err != nil {
		return err
	}

	var verifier *model.User
	if existing, ferr := users.FindByOpenID(demoVerifierOpenID); ferr == nil && existing != nil {
		verifier = existing
		// 只在 hash 缺失或已对不上演示口令时重写：这样反复 --apply 不会
		// 把手工改过的口令改回去，但空口令（历史行）一定能被修好。
		if verifier.PasswordHash == "" || !crypto.ComparePasswordHash(demoVerifierPassword, verifier.PasswordHash) {
			if uerr := users.Update(verifier.ID, map[string]interface{}{"password_hash": hash}); uerr != nil {
				return uerr
			}
			verifier.PasswordHash = hash
		}
		if verifier.Role != "manager" {
			if uerr := users.Update(verifier.ID, map[string]interface{}{"role": "manager"}); uerr != nil {
				return uerr
			}
			verifier.Role = "manager"
		}
	} else {
		verifier = &model.User{
			OpenID:       demoVerifierOpenID,
			Nickname:     "演示核验员（demo-seed）",
			Phone:        demoVerifierPhone,
			Role:         "manager",
			PasswordHash: hash,
			Status:       "ACTIVE",
		}
		if cerr := users.Create(verifier); cerr != nil {
			return cerr
		}
	}

	if point.ContactPhone != demoVerifierPhone || point.ManagerUserID != verifier.ID {
		if uerr := points.UpdateFields(point.ID, map[string]interface{}{
			"contact_phone":   demoVerifierPhone,
			"manager_user_id": verifier.ID,
		}); uerr != nil {
			return uerr
		}
		point.ContactPhone = demoVerifierPhone
		point.ManagerUserID = verifier.ID
	}
	return nil
}

type cleanCounts struct {
	orders, users, points, items, teams int64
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

	res = db.Where("open_id = ?", demoVerifierOpenID).Delete(&model.User{})
	if res.Error != nil {
		return c, res.Error
	}
	c.users += res.RowsAffected

	// 演示同学整组回收：账号、积分流水、碳账户三处都要清，
	// 只删账号会留下"孤儿流水"，重新 seed 时又被算进榜单。
	var peerIDs []uint64
	if err := db.Model(&model.User{}).Where("open_id LIKE ?", demoPeerOpenIDPrefix+"%").
		Pluck("id", &peerIDs).Error; err != nil {
		return c, err
	}
	if len(peerIDs) > 0 {
		if err := db.Where("user_id IN ?", peerIDs).Delete(&model.PointsTransaction{}).Error; err != nil {
			return c, err
		}
		if err := db.Where("user_id IN ?", peerIDs).Delete(&model.CarbonAccount{}).Error; err != nil {
			return c, err
		}
		res = db.Where("id IN ?", peerIDs).Delete(&model.User{})
		if res.Error != nil {
			return c, res.Error
		}
		c.users += res.RowsAffected
	}

	res = db.Where("name = ?", demoPointName).Delete(&model.RecoveryPoint{})
	if res.Error != nil {
		return c, res.Error
	}
	c.points = res.RowsAffected

	// 演示商品按名字前缀回收：前缀里带方括号，MySQL LIKE 对普通字符按字面匹配，
	// 不会把真实商品名字里偶然出现的「演示」二字一起删掉。
	// 双条件：新数据靠 data_source，存量带「[演示] 」前缀的老行也能清掉。
	res = db.Where("data_source = ? OR name LIKE ?", model.DataSourceDemo, legacyDemoItemPrefix+"%").
		Delete(&model.ExchangeItem{})
	if res.Error != nil {
		return c, res.Error
	}
	c.items = res.RowsAffected

	// 演示团队按邀请码前缀回收：先删成员再删队 —— 反过来会留下指向不存在团队的
	// team_members 行，而那行占着 user_id 唯一索引，重跑 seed 时人被"粘"在幽灵队里。
	var teamIDs []uint64
	if err := db.Model(&model.Team{}).Where("invite_code LIKE ?", demoTeamInvitePrefix+"%").
		Pluck("id", &teamIDs).Error; err != nil {
		return c, err
	}
	if len(teamIDs) > 0 {
		if err := db.Where("team_id IN ?", teamIDs).Delete(&model.TeamMember{}).Error; err != nil {
			return c, err
		}
		res = db.Where("id IN ?", teamIDs).Delete(&model.Team{})
		if res.Error != nil {
			return c, res.Error
		}
		c.teams = res.RowsAffected
	}
	return c, nil
}
