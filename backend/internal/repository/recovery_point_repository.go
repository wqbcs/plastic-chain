package repository

import (
	"errors"
	"math"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// RecoveryPointRepository handles recovery point data access
type RecoveryPointRepository struct {
	*BaseRepository
	// clock 允许测试钉住「现在」，否则「距上次清运几天」这类派生字段
	// 会在跨零点时随机翻转，测试变成偶尔红。
	clock func() time.Time
}

func NewRecoveryPointRepository(db *gorm.DB) *RecoveryPointRepository {
	return &RecoveryPointRepository{BaseRepository: NewBaseRepository(db), clock: time.Now}
}

func (r *RecoveryPointRepository) now() time.Time {
	if r.clock != nil {
		return r.clock()
	}
	return time.Now()
}

// SeedIfEmpty 在 recovery_points 为空时插入一组示例点位，幂等，可每次启动调用。
//
// # 为什么需要它
//
// 表建了、接口通了、页面画了，但库里一个点位都没有——前端永远「附近暂无回收点」，
// 地图模块在最关键的一步是空的。这与 challenges 的 SeedIfEmpty 是同一处理方式。
//
// # 坐标从哪来
//
// 三条坐标是高德千舆「地址→坐标（GCJ-02）」真实返回的城市地标，不是随手编的
// 数字（编出来的坐标会让后续所有距离、等时圈、覆盖分析一起失真）：
//
//	兰工坪校区东门  36.054778, 103.777496
//	彭家坪校区东门  36.056462, 103.742257
//	兰州西站        36.068819, 103.752106
//
// 点位本身是**示例点位**：这些地点真实存在，但『塑链回收点』尚未实际落地于此，
// 演示/答辩环境用它把链路点亮，真实运营点位由管理端补录后即可覆盖。
func (r *RecoveryPointRepository) SeedIfEmpty() error {
	var count int64
	if err := r.db.Model(&model.RecoveryPoint{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	points := []model.RecoveryPoint{
		{
			Name:              "兰工坪校区东门回收点",
			Address:           "甘肃省兰州市七里河区兰州理工大学兰工坪校区东门",
			Lat:               36.054778,
			Lng:               103.777496,
			OpeningHours:      "07:30-21:30",
			Status:            "ACTIVE",
			CurrentStockKg:    12,
			CapacityPerDayKg:  120,
			ProvinceCode:      "620000",
			Province:          "甘肃省",
			City:              "兰州市",
			SceneType:         "校园",
			UrbanRural:        "城区",
			ServiceRadiusM:    isoAreaRadius(1.14),
			AcceptedMaterials: "PET,HDPE,PP",
			LastClearedAt:     hoursAgo(20),
		},
		{
			Name:              "彭家坪校区东门回收点",
			Address:           "甘肃省兰州市七里河区彭家坪路36号兰州理工大学彭家坪校区东门",
			Lat:               36.056462,
			Lng:               103.742257,
			OpeningHours:      "08:00-20:00",
			Status:            "ACTIVE",
			CurrentStockKg:    0,
			CapacityPerDayKg:  100,
			ProvinceCode:      "620000",
			Province:          "甘肃省",
			City:              "兰州市",
			SceneType:         "校园",
			UrbanRural:        "城区",
			ServiceRadiusM:    isoAreaRadius(1.83),
			AcceptedMaterials: "PET,PP",
			LastClearedAt:     hoursAgo(2),
		},
		{
			Name:              "兰州西站回收点",
			Address:           "甘肃省兰州市七里河区兰州西站",
			Lat:               36.068819,
			Lng:               103.752106,
			OpeningHours:      "06:30-22:30",
			Status:            "ACTIVE",
			CurrentStockKg:    64,
			CapacityPerDayKg:  80,
			ProvinceCode:      "620000",
			Province:          "甘肃省",
			City:              "兰州市",
			SceneType:         "其他",
			UrbanRural:        "城区",
			ServiceRadiusM:    isoAreaRadius(0.91),
			AcceptedMaterials: "PET,HDPE,PP,ABS",
			// 6 天没清运：示例数据里刻意留一个「该清运了」的点位，
			// 否则新鲜度这条 UI 在演示环境永远只有正常态，等于没验证过。
			LastClearedAt: hoursAgo(6 * 24),
		},
	}
	return r.db.Create(&points).Error
}

// hoursAgo 返回相对播种时刻的过去时间点（种子数据用，避免写死日期）。
func hoursAgo(h int) *time.Time {
	t := time.Now().Add(-time.Duration(h) * time.Hour)
	return &t
}

// isoAreaRadius 把千舆实测的「15 分钟步行等时圈覆盖面积（km²）」换算成等面积圆
// 半径（米）：r = √(A/π)。等时圈真实边界顶点是付费字段，落库面积、显示等面积圆，
// 是「有真实数据支撑的近似」，比随手写一个 500 米更诚实，也比买边界便宜。
func isoAreaRadius(areaKm2 float64) *int {
	m := int(math.Round(math.Sqrt(areaKm2/math.Pi) * 1000))
	return &m
}

// ListActive retrieves all active recovery points
func (r *RecoveryPointRepository) ListActive() ([]model.RecoveryPoint, error) {
	var points []model.RecoveryPoint
	// 只给真实点位：C 端排行榜与派单候选都不该出现演示网点。
	// realSourceCond 与订单共用同一条口径（见 recycling_repository.go）。
	err := r.db.Where("status = ? AND "+realSourceCond, "ACTIVE", model.DataSourceReal).
		Order("name ASC").Find(&points).Error
	if err != nil {
		return points, err
	}
	// 新鲜度（距上次清运几天）在这里一次性算好：它依赖 now，
	// 不该放进 SQL，也不该让每个 handler 各写一遍。
	model.ApplyFreshnessAll(points, r.now())
	return points, nil
}

// ListActivePaged 按页返回状态为 ACTIVE 的点位，供 C 端「就近自提点」列表使用。
//
// 为什么不分页复用 ListActive：该方法的调用方（就近排序、派单）需要全量集合，
// 在这里加 limit 会让它们静默丢掉点位。分页是另一个消费场景，单独一条查询更安全。
// total 只统计 ACTIVE，与 items 的口径一致，避免前端拿到「共 N 条」却只翻到更少的页。
func (r *RecoveryPointRepository) ListActivePaged(page, pageSize int) ([]model.RecoveryPoint, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	var (
		points []model.RecoveryPoint
		total  int64
	)
	// 与 ListActive 同口径：分页列表也要挡掉演示点位，否则「共 N 条」
	// 与排行榜的座数对不上，前端会以为少了一个点位。
	q := r.db.Model(&model.RecoveryPoint{}).
		Where("status = ? AND "+realSourceCond, "ACTIVE", model.DataSourceReal)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("name ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&points).Error
	if err != nil {
		return points, total, err
	}
	model.ApplyFreshnessAll(points, r.now())
	return points, total, nil
}

// CreatePoint 新增一个点位（管理端补录真实点位）。
//
// 显式方法而不是直接复用嵌入的 BaseRepository.Create(interface{})：
// AdminHandler 通过接口声明依赖，interface{} 形参无法表达「必须是点位」，
// 调用方传错结构体编译期不会报错。
func (r *RecoveryPointRepository) CreatePoint(point *model.RecoveryPoint) error {
	return r.db.Create(point).Error
}

// FindByID finds a recovery point by ID
func (r *RecoveryPointRepository) FindByID(id uint64) (*model.RecoveryPoint, error) {
	var point model.RecoveryPoint
	err := r.db.First(&point, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &point, nil
}

// ExistsByID reports whether a recovery point row with this ID exists.
//
// Exists as its own method rather than "call FindByID and ignore the row"
// because the caller (S8 submit-time validation) runs on every order creation
// and only needs a yes/no — hydrating the full row, including the five S2
// region columns, to throw it away is wasted work on the hottest write path.
//
// Returns (false, nil) for a missing row: absence is an answer, not an error.
// Only a genuine database failure comes back as err, so a caller that treats
// err as "does not exist" would be wrong — and would reject valid orders
// during a DB blip. The two cases are kept apart on purpose.
func (r *RecoveryPointRepository) ExistsByID(id uint64) (bool, error) {
	if id == 0 {
		return false, nil
	}
	var n int64
	if err := r.db.Model(&model.RecoveryPoint{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListByManagerUserID returns **every** recovery point operated by a manager.
//
// # Why this exists alongside FindByManagerUserID
//
// manager_user_id carries no unique index, so one user can legitimately manage
// several points. FindByManagerUserID resolves that with .First() — which
// silently returns the lowest ID. For the M-end dashboard that is merely
// arbitrary; for S8 attribution it would be **fabrication**: an order would be
// credited to whichever point happened to be created first, and the coverage
// matrix would carry a location the platform never actually observed.
//
// So attribution asks for the whole set and refuses to guess when len != 1.
// Ambiguity is a fact about the data; resolving it by sort order is a lie with
// a tidy shape.
func (r *RecoveryPointRepository) ListByManagerUserID(managerUserID uint64) ([]model.RecoveryPoint, error) {
	if managerUserID == 0 {
		return nil, nil
	}
	var points []model.RecoveryPoint
	err := r.db.Where("manager_user_id = ?", managerUserID).
		Order("id ASC").Find(&points).Error
	if err != nil {
		return nil, err
	}
	return points, nil
}

// FindByContactPhone finds a recovery point by its contact phone (M-end manager login)
func (r *RecoveryPointRepository) FindByContactPhone(phone string) (*model.RecoveryPoint, error) {
	var point model.RecoveryPoint
	err := r.db.Where("contact_phone = ?", phone).First(&point).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &point, nil
}

// UpdateFields 按需更新点位的非库存字段（当前唯一调用方是「绑定核验员」）。
//
// 走 map 而不是 Save(整行)：Save 会把调用方手里那份可能过期的 struct 全量写回，
// 期间别人改过的库存/坐标会被静默覆盖。map 只写点名要改的列。
func (r *RecoveryPointRepository) UpdateFields(id uint64, changes map[string]interface{}) error {
	if len(changes) == 0 {
		return nil
	}
	res := r.db.Model(&model.RecoveryPoint{}).Where("id = ?", id).Updates(changes)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errcode.ErrNotFound
	}
	return nil
}

// UpdateStockKg updates the current stock kg
func (r *RecoveryPointRepository) UpdateStockKg(id uint64, kg float64) error {
	return r.db.Model(&model.RecoveryPoint{}).Where("id = ?", id).UpdateColumn("current_stock_kg", kg).Error
}

// AdjustStockKg increases (delta>0) or decreases (delta<0) the collected stock,
// never letting it drop below zero (FE-1 verify marks +/- weightKg).
//
// # S9 为什么改成库内计算
//
// 原实现先 FindByID 读出 CurrentStockKg，在 Go 里加 delta，再写回绝对值。
// 这在并发下会丢失更新：一个点位在高峰期被连续核销，两笔同时进来，
// 各自读到同一个旧值，后写的那笔把先写的覆盖掉。
//
// 库存少记的后果不是报表难看。派单用 CurrentStockKg + weight > CapacityPerDayKg
// 判容量（dispatch_service.go），少记会让点位**看起来更空**，于是系统继续往
// 这里派单，直到现场真的堆不下——一个纯软件的竞态，最后砸在物理世界里。
//
// 原注释担心 GREATEST 不跨库，这个顾虑是对的，但结论下错了：CASE WHEN 是
// 标准 SQL，MySQL 与纯 Go SQLite 驱动都支持，钳制完全可以留在库内完成，
// 不必为此把整个读-改-写搬回应用层。
//
// 契约保持：原实现经由 FindByID 在点位不存在时返回 ErrNotFound。单条 UPDATE
// 没有这个副作用，必须靠 RowsAffected == 0 复现——否则删掉一个点位后所有
// 入库都会"成功"，而这正是本项目 MEMORY.md 记过的 GORM 静默失败陷阱。
func (r *RecoveryPointRepository) AdjustStockKg(id uint64, delta float64) error {
	res := r.db.Model(&model.RecoveryPoint{}).Where("id = ?", id).
		UpdateColumn("current_stock_kg", gorm.Expr(
			"CASE WHEN current_stock_kg + ? < 0 THEN 0 ELSE current_stock_kg + ? END",
			delta, delta))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errcode.ErrNotFound
	}
	return nil
}

// FindByManagerUserID returns the recovery point operated by a manager user.
// Used by the C-end verifier home (FE-1) to scope the dashboard to one point.
func (r *RecoveryPointRepository) FindByManagerUserID(managerUserID uint64) (*model.RecoveryPoint, error) {
	var point model.RecoveryPoint
	err := r.db.Where("manager_user_id = ?", managerUserID).First(&point).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &point, nil
}

// AdminList retrieves all recovery points for admin management
func (r *RecoveryPointRepository) AdminList(page, pageSize int) ([]model.RecoveryPoint, int64, error) {
	var points []model.RecoveryPoint
	var total int64

	r.db.Model(&model.RecoveryPoint{}).Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&points).Error
	if err != nil {
		return points, total, err
	}
	// 管理端也要看「几天没清运」：这是决定要不要派人过去的第一信号。
	model.ApplyFreshnessAll(points, r.now())
	return points, total, nil
}

// CountActive returns the number of currently active recovery points.
func (r *RecoveryPointRepository) CountActive() (int64, error) {
	var count int64
	// 「活跃回收点」是对外披露的服务能力指标，演示点位不计入。
	err := r.db.Model(&model.RecoveryPoint{}).
		Where("status = ? AND "+realSourceCond, "ACTIVE", model.DataSourceReal).
		Count(&count).Error
	return count, err
}

// CountAll returns the total number of recovery points (any status). Used by
// the competition evidence-package export (SP-6) to show service coverage.
func (r *RecoveryPointRepository) CountAll() (int64, error) {
	var count int64
	err := r.db.Model(&model.RecoveryPoint{}).Count(&count).Error
	return count, err
}

// PointCoverageStat is one recovery point plus its activity inside the
// reporting window. It is the raw row the coverage matrix (S2) aggregates.
type PointCoverageStat struct {
	PointID      uint64  `gorm:"column:point_id"`
	Name         string  `gorm:"column:name"`
	Address      string  `gorm:"column:address"`
	Province     string  `gorm:"column:province"`
	ProvinceCode string  `gorm:"column:province_code"`
	City         string  `gorm:"column:city"`
	SceneType    string  `gorm:"column:scene_type"`
	UrbanRural   string  `gorm:"column:urban_rural"`
	Status       string  `gorm:"column:status"`
	Orders       int64   `gorm:"column:orders"`
	Verified     int64   `gorm:"column:verified"`
	WeightKg     float64 `gorm:"column:weight_kg"`
	CarbonKg     float64 `gorm:"column:carbon_kg"`
	Contributors int64   `gorm:"column:contributors"`
}

// CoverageStats returns one row per recovery point with its VERIFIED activity
// inside [start, end].
//
// Two deliberate choices:
//
//  1. **LEFT JOIN, not INNER** — a station with zero orders in the window is
//     still coverage. Dropping it would understate 下沉广度 and, worse, make the
//     station count in this sheet disagree with the "累计回收点数量" on sheet 1.
//     Inconsistent numbers across pages is exactly what 评委 flag as data fraud.
//  2. Weight/carbon/contributors are computed over **VERIFIED orders only**,
//     matching every other figure in the evidence pack, so the coverage sheet
//     can be cross-footed against sheets 1 and 3.
func (r *RecoveryPointRepository) CoverageStats(start, end time.Time) ([]PointCoverageStat, error) {
	var rows []PointCoverageStat
	err := r.db.Model(&model.RecoveryPoint{}).
		Select(`recovery_points.id AS point_id,
			recovery_points.name AS name,
			recovery_points.address AS address,
			recovery_points.province AS province,
			recovery_points.province_code AS province_code,
			recovery_points.city AS city,
			recovery_points.scene_type AS scene_type,
			recovery_points.urban_rural AS urban_rural,
			recovery_points.status AS status,
			COUNT(o.id) AS orders,
			COALESCE(SUM(CASE WHEN o.status = 'VERIFIED' THEN 1 ELSE 0 END), 0) AS verified,
			COALESCE(SUM(CASE WHEN o.status = 'VERIFIED' THEN o.weight_kg ELSE 0 END), 0) AS weight_kg,
			COALESCE(SUM(CASE WHEN o.status = 'VERIFIED' THEN o.carbon_reduction_kg ELSE 0 END), 0) AS carbon_kg,
			COUNT(DISTINCT CASE WHEN o.status = 'VERIFIED' THEN o.user_id END) AS contributors`).
		Joins(`LEFT JOIN recycling_orders o
			ON o.recovery_point_id = recovery_points.id
			AND o.created_at >= ? AND o.created_at <= ?`, start, end).
		Group("recovery_points.id").
		Order("recovery_points.id ASC").
		Scan(&rows).Error
	return rows, err
}
