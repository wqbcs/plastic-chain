package service

import (
	"sort"
	"time"

	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
)

// RecoveryPointStat is a compact view of a recovery point used by the ranking board.
type RecoveryPointStat struct {
	ID      uint64  `json:"id"`
	Name    string  `json:"name"`
	StockKg float64 `json:"stock_kg"`
}

// DashboardSnapshot is the stable JSON payload broadcast to connected dashboard clients.
// It carries a fixed `type` discriminator and a `ts` timestamp (milliseconds) so that
// the frontend can append it to a ring buffer without re-parsing the schema.
type DashboardSnapshot struct {
	Type             string  `json:"type"`
	Ts               int64   `json:"ts"`
	TotalRecycledKg  float64 `json:"total_recycled_kg"`
	TotalCarbonKg    float64 `json:"total_carbon_kg"`
	ActivePoints     int64   `json:"active_points"`
	TodayOrders      int64   `json:"today_orders"`
	TotalUsers       int64   `json:"total_users"`
	PointsCirculated int     `json:"points_circulated"`
	// MonthRecycledKg 是北极星（月度循环塑料总重量）的当前值，MonthLabel 是它所属的
	// 自然月（"2026-12"）。这两个字段和 TotalRecycledKg（历史累计）并存是刻意的：
	// 累计数只增不减，看着安心但说明不了「这个月做得怎么样」；评审问北极星时，
	// 要的是能按月对比的那个数。
	MonthRecycledKg float64 `json:"month_recycled_kg"`
	MonthLabel      string  `json:"month_label"`
	// MonthSeries 是最近 12 个自然月的北极星走势（升序，含当月）。
	// 只有当月一个点说明不了趋势；趋势是「这个月在变好还是变差」的唯一证据。
	MonthSeries []NorthStarMonthPoint `json:"month_series"`
	// SeriesStartedMonth 是「有记录以来的第一个已核验月份」（"2006-01"，无数据时为空串）。
	// 它的用处只有一个：把 MonthSeries 里「平台还没开始」的月份和「真的零回收」区分开。
	// 两者在图上都是 0，但含义完全不同 —— 前者不该被当成运营失误。
	SeriesStartedMonth string `json:"series_started_month"`
	// ExcludedDemoOrders / ExcludedDemoKg 是**没有**计入上面任何重量指标的
	// 已核验订单（演示/测试来源）。它们存在的唯一目的是让「北极星变小」有解释：
	// 没有这两个字段，屏幕上就是一个说不清为什么小了一半的数字。
	ExcludedDemoOrders int64               `json:"excluded_demo_orders"`
	ExcludedDemoKg     float64             `json:"excluded_demo_kg"`
	ExcludedDemoCarbon float64             `json:"excluded_demo_carbon_kg"`
	RecoveryPoints     []RecoveryPointStat `json:"recovery_points"`
}

// NorthStarMonthPoint 是月度序列上的一个点：某自然月 + 该月循环塑料重量（kg）。
//
// 空月必须留在序列里、值为 0，不能因为「那个月没数据」就跳过去 ——
// 跳过去的折线图会让人误以为一直有产出，而实际情况是中间断了两三个月。
type NorthStarMonthPoint struct {
	Month string  `json:"month"`
	Kg    float64 `json:"kg"`
}

// MonthSeriesMonths 是北极星序列的默认长度：一年，够看季节性与同比。
const MonthSeriesMonths = 12

// DashboardService aggregates platform-wide metrics for the realtime dashboard.
type DashboardService struct {
	orderRepo    *repository.RecyclingOrderRepository
	recoveryRepo *repository.RecoveryPointRepository
	userRepo     *repository.UserRepository
	pointsRepo   *repository.PointsTransactionRepository
}

// NewDashboardService wires the repositories needed to build dashboard snapshots.
func NewDashboardService(
	orderRepo *repository.RecyclingOrderRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	userRepo *repository.UserRepository,
	pointsRepo *repository.PointsTransactionRepository,
) *DashboardService {
	return &DashboardService{
		orderRepo:    orderRepo,
		recoveryRepo: recoveryRepo,
		userRepo:     userRepo,
		pointsRepo:   pointsRepo,
	}
}

// buildMonthSeries 把最近 N 个自然月的已核验重量按桶累加。
//
// 只做一次 SQL（拉窗口起点之后的原始点），因为按月聚合的 SQL 在 MySQL 与
// sqlite 上写法不同。窗口内订单量在校园场景是万级，一次扫描足够；等真的
// 到百万级再谈预聚合表，现在上预聚合属于「为不存在的规模做优化」。
func (s *DashboardService) buildMonthSeries(now time.Time) ([]NorthStarMonthPoint, error) {
	windows := period.TrailingMonths(now, MonthSeriesMonths)
	if len(windows) == 0 {
		return nil, nil
	}

	points, err := s.orderRepo.ListVerifiedWeightSince(windows[0].Start)
	if err != nil {
		return nil, err
	}

	kgByMonth := make(map[string]float64, len(windows))
	for _, p := range points {
		// 窗口右端点属于下个月，这里用「落在哪个窗口」而不是字符串比较，
		// 保证与 SumVerifiedInWindow 完全同一套边界。
		for _, w := range windows {
			if !p.CreatedAt.Before(w.Start) && p.CreatedAt.Before(w.End) {
				kgByMonth[w.Label] += p.WeightKg
				break
			}
		}
	}

	series := make([]NorthStarMonthPoint, 0, len(windows))
	for _, w := range windows {
		series = append(series, NorthStarMonthPoint{Month: w.Label, Kg: round2(kgByMonth[w.Label])})
	}
	return series, nil
}

// BuildSnapshot queries the repositories and assembles the current dashboard state.
// A failure in any single aggregation short-circuits and returns the error; the hub
// is responsible for skipping a failed tick rather than broadcasting a partial frame.
func (s *DashboardService) BuildSnapshot() (*DashboardSnapshot, error) {
	now := time.Now()

	weightKg, carbonKg, err := s.orderRepo.SumVerified()
	if err != nil {
		return nil, err
	}

	// 北极星按月单独取一次：与累计量走同一张表但不同窗口，不能用累计量近似。
	monthStart, monthEnd, monthLabel := period.Month(now)
	monthKg, err := s.orderRepo.SumVerifiedInWindow(monthStart, monthEnd)
	if err != nil {
		return nil, err
	}

	monthSeries, err := s.buildMonthSeries(now)
	if err != nil {
		return nil, err
	}

	// 被排除的演示数据：失败不拖垮整帧（它只是注解），取不到就当 0 并保持空说明。
	excludedOrders, excludedKg, excludedCarbon, exclErr := s.orderRepo.SumVerifiedExcluded()
	if exclErr != nil {
		// 注解取值失败就当没有，不拖垮整帧
		excludedOrders, excludedKg, excludedCarbon = 0, 0, 0
	}

	// 起点月份失败不该拖垮整帧：它只是给折线图加一句「此前是尚未开始」的注解。
	// 取不到就留空串，前端按「没有这条信息」处理，图上仍然是 12 个桶。
	startedMonth := ""
	if earliest, err := s.orderRepo.EarliestVerifiedAt(); err == nil && earliest != nil {
		_, _, label := period.Month(*earliest)
		startedMonth = label
	}

	activePoints, err := s.recoveryRepo.CountActive()
	if err != nil {
		return nil, err
	}

	todayOrders, err := s.orderRepo.CountToday()
	if err != nil {
		return nil, err
	}

	totalUsers, err := s.userRepo.CountAll()
	if err != nil {
		return nil, err
	}

	pointsCirculated, err := s.pointsRepo.SumAbsAmount()
	if err != nil {
		return nil, err
	}

	points, err := s.recoveryRepo.ListActive()
	if err != nil {
		return nil, err
	}
	ranked := make([]RecoveryPointStat, 0, len(points))
	for _, p := range points {
		ranked = append(ranked, RecoveryPointStat{ID: p.ID, Name: p.Name, StockKg: p.CurrentStockKg})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].StockKg == ranked[j].StockKg {
			return ranked[i].ID < ranked[j].ID
		}
		return ranked[i].StockKg > ranked[j].StockKg
	})

	return &DashboardSnapshot{
		Type:               "snapshot",
		Ts:                 time.Now().UnixMilli(),
		TotalRecycledKg:    weightKg,
		TotalCarbonKg:      carbonKg,
		ActivePoints:       activePoints,
		TodayOrders:        todayOrders,
		TotalUsers:         totalUsers,
		PointsCirculated:   pointsCirculated,
		MonthRecycledKg:    monthKg,
		MonthLabel:         monthLabel,
		MonthSeries:        monthSeries,
		SeriesStartedMonth: startedMonth,
		ExcludedDemoOrders: excludedOrders,
		ExcludedDemoKg:     excludedKg,
		ExcludedDemoCarbon: excludedCarbon,
		RecoveryPoints:     ranked,
	}, nil
}
