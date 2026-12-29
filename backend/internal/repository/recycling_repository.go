package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// RecyclingOrderRepository handles recycling order data access
type RecyclingOrderRepository struct {
	*BaseRepository
}

func NewRecyclingOrderRepository(db *gorm.DB) *RecyclingOrderRepository {
	return &RecyclingOrderRepository{NewBaseRepository(db)}
}

// Create creates a new recycling order
func (r *RecyclingOrderRepository) Create(order *model.RecyclingOrder) error {
	order.CreatedAt = time.Now()
	order.UpdatedAt = time.Now()
	order.Status = "PENDING_VERIFY"
	return r.db.Create(order).Error
}

// FindByID retrieves a recycling order by its primary key
func (r *RecyclingOrderRepository) FindByID(id uint64) (*model.RecyclingOrder, error) {
	var order model.RecyclingOrder
	err := r.db.First(&order, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &order, nil
}

// FindByUserID retrieves orders by user with pagination
func (r *RecyclingOrderRepository) FindByUserID(userID uint64, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	var orders []model.RecyclingOrder
	var total int64

	r.db.Model(&model.RecyclingOrder{}).Where("user_id = ?", userID).Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&orders).Error
	return orders, total, err
}

// FindByVerifyCode finds an order by its verification code
func (r *RecyclingOrderRepository) FindByVerifyCode(code string) (*model.RecyclingOrder, error) {
	var order model.RecyclingOrder
	err := r.db.Where("verify_code = ?", code).First(&order).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &order, nil
}

// UpdateStatus updates order status
func (r *RecyclingOrderRepository) UpdateStatus(id uint64, status string, extra map[string]interface{}) error {
	changes := map[string]interface{}{"status": status, "updated_at": time.Now()}
	for k, v := range extra {
		changes[k] = v
	}
	return r.db.Model(&model.RecyclingOrder{}).Where("id = ?", id).Updates(changes).Error
}

// CountPending returns count of pending verification orders
func (r *RecyclingOrderRepository) CountPending() (int64, error) {
	var count int64
	return count, r.db.Model(&model.RecyclingOrder{}).Where("status = ?", "PENDING_VERIFY").Count(&count).Error
}

// CountByStatus 按状态分组统计订单数，给看板的「核验漏斗」用。
//
// 为什么要单独一个方法：看板原来那排「运营概览」把用户数(61)、商品数(9)、
// 订单数(1) 画在同一条 y 轴上，除第一根柱子外全贴着零线，图本身没有信息量。
// 而真正决定这个平台产出的是「提交上来的塑料有多少最终进了碳账本」——
// 这个数只能按订单状态分布算出来。
//
// 只返回库里出现过的状态；调用方需要把缺的状态补 0（前端按已知枚举补齐），
// 这样「一条都没驳回」和「没查到这个状态」不会被混成同一件事。
func (r *RecyclingOrderRepository) CountByStatus() (map[string]int64, error) {
	type row struct {
		Status string
		Cnt    int64
	}
	var rows []row
	err := r.db.Model(&model.RecyclingOrder{}).
		Select("status, COUNT(*) AS cnt").
		Group("status").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, x := range rows {
		out[x.Status] = x.Cnt
	}
	return out, nil
}

// CountByDataSource 统计订单的数据来源构成（REAL / DEMO / TEST）。
//
// 存在的理由：核验漏斗与超时率只有在「真实订单」上才有运营含义。演示库里
// 造出来的 18 单超时，如果和真实超时混在一个分母里，会让 61.8% 的通过率
// 看起来像是业务失败，而实际上那只是没有人去扫演示码（见 2026-12-28 归因文档）。
//
// 空值按 REAL 计（迁移前写入的行确实来源未知，但把未知当 REAL 是保守选择：
// 宁可漏标演示数据，也不把真实订单从口径里剔掉）。
func (r *RecyclingOrderRepository) CountByDataSource() (map[string]int64, error) {
	type row struct {
		DataSource string
		Cnt        int64
	}
	var rows []row
	err := r.db.Model(&model.RecyclingOrder{}).
		Select("CASE WHEN data_source IS NULL OR data_source = '' THEN ? ELSE data_source END AS data_source, COUNT(*) AS cnt", model.DataSourceReal).
		Group("data_source").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, x := range rows {
		out[x.DataSource] = x.Cnt
	}
	return out, nil
}

// SumVerifiedExcluded 统计被挡在业务口径之外的已核验订单：单数、重量、碳。
//
// 存在的理由不是「统计癖」：北极星改真实口径后会明显变小，如果屏幕上只有
// 一个变小了的数字，评审第一反应是「数据丢了 / 是不是出 bug」。把被排除的
// 部分摆出来，等于同时回答「真实成绩多少」和「差的那块是什么」。
//
// 判定用「非空且不等于 REAL」而不是 IN ('DEMO','TEST')：将来再加来源类型
// （比如 BENCH）也会自动落进被排除一侧，不需要回来改这条 SQL。
func (r *RecyclingOrderRepository) SumVerifiedExcluded() (orders int64, weightKg, carbonKg float64, err error) {
	row := r.db.Model(&model.RecyclingOrder{}).
		Where("status = ? AND data_source IS NOT NULL AND data_source <> '' AND data_source <> ?", "VERIFIED", model.DataSourceReal).
		Select("COUNT(*), COALESCE(SUM(weight_kg), 0), COALESCE(SUM(carbon_reduction_kg), 0)").
		Row()
	if err := row.Scan(&orders, &weightKg, &carbonKg); err != nil {
		return 0, 0, 0, err
	}
	return orders, weightKg, carbonKg, nil
}

// CountByStatusForSource 按数据来源过滤后再做状态分组。
//
// 为什么要这个而不是「前端拿总数减掉 demo」：状态与来源是两个维度，
// 减法算不出「真实订单里超时了几单」，而恰恰是这个数字决定要不要改核销流程。
// 看板的漏斗必须建立在真实订单上，否则 61.8% 的通过率里混着没人去扫的演示码。
func (r *RecyclingOrderRepository) CountByStatusForSource(source string) (map[string]int64, error) {
	type row struct {
		Status string
		Cnt    int64
	}
	q := r.db.Model(&model.RecyclingOrder{}).
		Select("status, COUNT(*) AS cnt").
		Group("status")
	if source == model.DataSourceReal {
		// 空值等价的 REAL：迁移前写入的行 data_source 为空，它们确实是真实订单。
		// 这里与重量聚合共用 realSourceCond，避免两处口径各写一遍、某天只改一处。
		q = q.Where(realSourceCond, source)
	} else {
		q = q.Where("data_source = ?", source)
	}
	var rows []row
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, x := range rows {
		out[x.Status] = x.Cnt
	}
	return out, nil
}

// RejectOrder flips an order to REJECTED and records the operator reason in
// notes (FE-1 reject path). rejectReasonCode is the structured FE-10 reason
// code; an empty value is kept as-is for legacy callers. Returns ErrNotFound
// when the code is unknown.
func (r *RecyclingOrderRepository) RejectOrder(code, reason, rejectReasonCode string) error {
	updates := map[string]interface{}{
		"status":    "REJECTED",
		"notes":     reason,
		"updated_at": time.Now(),
	}
	if rejectReasonCode != "" {
		updates["reject_reason_code"] = rejectReasonCode
	}
	res := r.db.Model(&model.RecyclingOrder{}).
		Where("verify_code = ?", code).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errcode.ErrNotFound
	}
	return nil
}

// ListPendingByPoint returns PENDING_VERIFY orders for a recovery point, oldest
// first (FIFO for the verifier queue), paginated.
// ListPendingByPoint 严格口径：只数「归属就是这个点位」的待核验单。
//
// 给看板/负载统计用。它和下面的 ListPendingReachableByPoint 刻意分开：
// 看板要回答「这个点位自己的压力有多大」，一张未归属的单同时计入四个点位，
// 会让每个点位的压力都虚高，运营照着它加人就成了照着错的数字加人。
func (r *RecyclingOrderRepository) ListPendingByPoint(pointID uint64, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	var orders []model.RecyclingOrder
	var total int64
	cond := "recovery_point_id = ? AND status = ?"
	r.db.Model(&model.RecyclingOrder{}).Where(cond, pointID, "PENDING_VERIFY").Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where(cond, pointID, "PENDING_VERIFY").
		Order("created_at ASC").Offset(offset).Limit(pageSize).Find(&orders).Error
	return orders, total, err
}

// ListPendingReachableByPoint 返回「这个点位能当场结清」的待核验订单：
// 本点位的单，加上 recovery_point_id = 0 的未归属单。
//
// 为什么要把未归属单也放进来：C 端提交只传材质/重量/定位，点位由派单决定；
// 没定位（或本地点位都派不上）时订单就带着 recovery_point_id = 0 落库 ——
// 料是真的被人拎过来了，只是系统当时不知道它属于谁。
// 而任何点位管理员按 point_id 过滤都看不到它 —— 于是料被人收走了、单却谁也核不动，
// 只能等宽限期过后被系统自动关闭：用户积分归零、平台丢了一条真实回收记录。
// 线上真实数据的形态很直白：一度 12 条 EXPIRED 全是 point_id = 0。
//
// 为什么不怕「四个人都能看到同一张单」：核销走状态机，第一个人核掉之后
// 后到的人拿到 4007 OrderAlreadyVerified，不会重复发积分。而归属由
// resolveAttribution 保证 —— 核销人绑单点位时以签收为准，把 0 订正成他的点位，
// 也就是说「谁真的收到这袋料，这条记录就归谁」，这正是数据血缘要的事实。
func (r *RecyclingOrderRepository) ListPendingReachableByPoint(pointID uint64, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	var orders []model.RecyclingOrder
	var total int64
	cond := "((recovery_point_id = ? OR recovery_point_id = 0) AND status = ?)"
	r.db.Model(&model.RecyclingOrder{}).Where(cond, pointID, "PENDING_VERIFY").Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where(cond, pointID, "PENDING_VERIFY").
		Order("created_at ASC").Offset(offset).Limit(pageSize).Find(&orders).Error
	return orders, total, err
}

// ExpirePendingOlderThan closes PENDING_VERIFY orders whose verification code
// expired before cutoff, and returns exactly the rows it actually closed.
//
// 为什么必须逐条带状态守卫地更新：一条订单可能在「查出它已过期」和「把它置为
// 过期」之间被回收员扫码核销成功。批量 UPDATE ... WHERE id IN (...) 会把这种
// 已核验的订单也一起改写，等于把用户的积分吞掉。逐条 `AND status = PENDING_VERIFY`
// 更新、只把 RowsAffected=1 的行算作「已关闭」，才能保证这件事不可能发生。
func (r *RecyclingOrderRepository) ExpirePendingOlderThan(cutoff time.Time) ([]model.RecyclingOrder, error) {
	var candidates []model.RecyclingOrder
	if err := r.db.
		Where("status = ? AND verify_code_expires_at < ?", "PENDING_VERIFY", cutoff).
		Find(&candidates).Error; err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	closed := make([]model.RecyclingOrder, 0, len(candidates))
	for i := range candidates {
		o := &candidates[i]
		res := r.db.Model(&model.RecyclingOrder{}).
			Where("id = ? AND status = ?", o.ID, "PENDING_VERIFY").
			Updates(map[string]interface{}{
				"status": "EXPIRED",
				"notes":  "超时未核销，系统自动关闭",
			})
		if res.Error != nil {
			return closed, res.Error
		}
		if res.RowsAffected == 1 {
			closed = append(closed, *o)
		}
	}
	return closed, nil
}

// ListByStatus retrieves orders filtered by status
func (r *RecyclingOrderRepository) ListByStatus(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	var orders []model.RecyclingOrder
	var total int64

	r.db.Model(&model.RecyclingOrder{}).Where("status = ?", status).Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where("status = ?", status).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&orders).Error
	return orders, total, err
}

// ListRecent 返回最近 N 单（**不分状态**），按创建时间倒序。
//
// 为什么需要它：后台看板原来用 ListByStatus("VERIFIED", 1, 5) 填「近期订单」表，
// 于是那张表只显示已通过的单，而同一屏的核验漏斗写着「21 单未入账」——
// 运营看不到任何一条未入账的单，两个信息互相矛盾。标题叫「近期订单」，
// 内容却是「最近 5 笔已通过的订单」。
func (r *RecyclingOrderRepository) ListRecent(limit int) ([]model.RecyclingOrder, error) {
	if limit <= 0 {
		limit = 5
	}
	var orders []model.RecyclingOrder
	err := r.db.Order("created_at DESC").Order("id DESC").Limit(limit).Find(&orders).Error
	return orders, err
}

// UpdateRecoveryPointID syncs only the recovery_point_id column of an order.
// Used by the dispatch reassign path (iron rule #4: one column, no status /
// stock / carbon / points side effects).
func (r *RecyclingOrderRepository) UpdateRecoveryPointID(id, pointID uint64) error {
	return r.db.Model(&model.RecyclingOrder{}).Where("id = ?", id).
		Updates(map[string]interface{}{"recovery_point_id": pointID, "updated_at": time.Now()}).Error
}

// S9 移除：此处原有一个 IncrementStockKg，用 gorm.Expr 做原子自增——写法本身
// 是对的，但它有两个问题：(1) 零调用者，真正接线的是 RecoveryPointRepository
// 那个有竞态的 AdjustStockKg；(2) 订单仓储直接写点位表属越层。
//
// 同一件事留两份实现，最坏的情况不是重复，而是**修了没接线的那份**。
// 现在点位库存的唯一真源是 RecoveryPointRepository.AdjustStockKg（已原子化）。

// SumVerified returns the total recycled weight (kg) and total carbon reduction
// (kg) summed over orders that have been verified. Both values use COALESCE so
// an empty table yields zero instead of NULL. The carbon figure sums
// carbon_reduction_kg (the real reduction), NOT carbon_score — the two columns
// are distinct and must not be conflated.
// realSourceCond 是「能计入对外业务口径的真实订单」的 SQL 条件片段。
//
// 空值等价于 REAL：迁移 00008 之前的行没有 data_source，它们确实来自真实业务，
// 把「未知」当 REAL 是保守选择 —— 宁可少剔，也不要误剔真实订单。
//
// 为什么集中成一个常量：重量、碳、状态分布三类聚合共用同一条口径。分开写的话，
// 迟早出现「漏斗已按真实订单算、上面的总重量还含演示单」——同一块屏两个数字
// 互相打脸，而这正是本轮问题的起点（43.20 kg 里有 24.30 kg 是造数）。
const realSourceCond = "(data_source = ? OR data_source IS NULL OR data_source = '')"

// SumVerified 返回全平台累计已核验的回收重量与碳减排量。
//
// **只统计真实订单**：演示数据（seeddemo / 造数 SQL）不进这个数。
// 实测依据：dev 库 43.20 kg 里 24.30 kg 来自 DEMO 单，如果把两者相加当作
// 平台成果对外展示，就是拿演示数据当业务数据。生产库没有 DEMO 单，
// 因此这条过滤对生产行为无影响，只是把 demo 库的假数字挡在口径之外。
func (r *RecyclingOrderRepository) SumVerified() (float64, float64, error) {
	var weightKg float64
	var carbonKg float64
	row := r.db.Model(&model.RecyclingOrder{}).
		Where("status = ? AND "+realSourceCond, "VERIFIED", model.DataSourceReal).
		Select("COALESCE(SUM(weight_kg), 0), COALESCE(SUM(carbon_reduction_kg), 0)").
		Row()
	if err := row.Scan(&weightKg, &carbonKg); err != nil {
		return 0, 0, err
	}
	return weightKg, carbonKg, nil
}

// SumVerifiedInWindow returns the recycled weight (kg) of VERIFIED orders
// created within [start, end). It backs the product north-star metric —
// 月度循环塑料总重量 — which the PRD measures per calendar month, unlike
// SumVerified() which is the all-time cumulative figure.
//
// 口径说明（写下来是因为这类数字最容易被误读）：
//
//	· 用 created_at（投递时间）而不是 verified_at，与 VerifiedOrderStatsForUser
//	  同一口径 —— 一批订单不会因为核销时间跨月而被拆到两个月里，
//	  「本月投了多少」和「本月循环了多少」因此可以互相解释；
//	· 只算 VERIFIED：PENDING_VERIFY（未核验）与 REJECTED（被拒）不进分子，
//	  否则北极星会随着「有人乱投」而虚高；
//	· 窗口由调用方给（半开区间），repository 不替业务决定「一个月从哪天开始」
//	  —— 时区、财月、自然月这些规则属于服务层。
func (r *RecyclingOrderRepository) SumVerifiedInWindow(start, end time.Time) (float64, error) {
	var weightKg float64
	row := r.db.Model(&model.RecyclingOrder{}).
		Where("status = ? AND created_at >= ? AND created_at < ? AND "+realSourceCond,
			"VERIFIED", start, end, model.DataSourceReal).
		Select("COALESCE(SUM(weight_kg), 0)").
		Row()
	if err := row.Scan(&weightKg); err != nil {
		return 0, err
	}
	return weightKg, nil
}

// VerifiedWeightPoint 是一条已核验订单的时间与重量，专供按月分桶使用。
//
// 为什么只返回原始点、不在 SQL 里按月聚合：DATE_FORMAT（MySQL）与 strftime
// （sqlite 测试）写法不同，而项目里两个库都要跑。这与
// DistinctVerifiedDaysForUser 的处理方式一致 —— 分桶留在 Go，仓库只出事实。
type VerifiedWeightPoint struct {
	CreatedAt time.Time `gorm:"column:created_at"`
	WeightKg  float64   `gorm:"column:weight_kg"`
}

// ListVerifiedWeightSince returns (created_at, weight_kg) for every VERIFIED
// order created at or after since. The caller buckets the points into months.
func (r *RecyclingOrderRepository) ListVerifiedWeightSince(since time.Time) ([]VerifiedWeightPoint, error) {
	var points []VerifiedWeightPoint
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("status = ? AND created_at >= ? AND "+realSourceCond,
			"VERIFIED", since, model.DataSourceReal).
		Order("created_at ASC").
		Find(&points).Error
	return points, err
}

// EarliestVerifiedAt 返回全表最早一条已核验订单的投递时间；没有任何已核验订单时返回 nil。
//
// 为什么需要它：月度序列是固定的 12 个桶，平台还没跑起来的那几个月也是 0。
// 折线图上「0」和「还没有业务」长得一模一样，运营会把「未开始」读成「零产出」，
// 进而误判成「这几个月断了」。有了这条时间，前端才能把起点之前的月份标清楚。
//
// 为什么不是 SELECT MIN(created_at)：sqlite（测试库）会把 MIN 的结果当字符串回，
// 扫进 time.Time 直接报 unsupported Scan。取「最早那一行」在两种库上写法一致，
// 走的是索引上的 created_at，代价可以忽略。
func (r *RecyclingOrderRepository) EarliestVerifiedAt() (*time.Time, error) {
	var row struct {
		CreatedAt time.Time `gorm:"column:created_at"`
	}
	tx := r.db.Model(&model.RecyclingOrder{}).
		Where("status = ?", "VERIFIED").
		Select("created_at").
		Order("created_at ASC").
		Limit(1).
		Scan(&row)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 || row.CreatedAt.IsZero() {
		return nil, nil
	}
	at := row.CreatedAt
	return &at, nil
}

// CountToday returns the number of recycling orders created since local midnight.
func (r *RecyclingOrderRepository) CountToday() (int64, error) {
	var count int64
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	err := r.db.Model(&model.RecyclingOrder{}).
		// 与重量聚合同一口径：今日「有没有人真的来投」不能被演示单回答。
		Where("created_at >= ? AND "+realSourceCond, start, model.DataSourceReal).
		Count(&count).Error
	return count, err
}

// CountByUser returns the number of recycling orders submitted by a user. Used
// for badge eligibility (e.g. "首次回收").
func (r *RecyclingOrderRepository) CountByUser(userID uint64) (int64, error) {
	var count int64
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("user_id = ?", userID).
		Count(&count).Error
	return count, err
}

// CountByUserAndStatus returns the number of a user's orders with the given
// status. Used for badge eligibility (e.g. "首次回收" needs a VERIFIED order).
func (r *RecyclingOrderRepository) CountByUserAndStatus(userID uint64, status string) (int64, error) {
	var count int64
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("user_id = ? AND status = ?", userID, status).
		Count(&count).Error
	return count, err
}

// CountRecentByUser 统计该用户自 since 起已提交的订单数（SP-8 短时多单信号）。
// 调用时点在当前单 Create 之前，计数不含当前单，语义即"短窗口内已提交 N 单"。
func (r *RecyclingOrderRepository) CountRecentByUser(userID uint64, since time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("user_id = ? AND created_at >= ?", userID, since).
		Count(&count).Error
	return count, err
}

// VerifiedWeightKgForUser returns the summed weight (kg) of the user's VERIFIED
// orders created within [start, end].
//
// 为什么另起一个方法而不是给 VerifiedOrderStatsForUser 加返回值：碳减排 kg 和
// 回收重量 kg 是两个不同的量，任务文案说「回收 5kg 塑料」就必须拿重量来比，
// 拿减碳量去比会把 2kg 塑料当成 5kg 完成（PET 因子 3.06，2kg 就够 6.12kg 减碳）。
func (r *RecyclingOrderRepository) VerifiedWeightKgForUser(userID uint64, start, end time.Time) (float64, error) {
	var weightKg float64
	row := r.db.Model(&model.RecyclingOrder{}).
		Where("user_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", userID, "VERIFIED", start, end).
		Select("COALESCE(SUM(weight_kg), 0)").
		Row()
	if err := row.Scan(&weightKg); err != nil {
		return 0, err
	}
	return weightKg, nil
}

// VerifiedOrderStatsForUser returns the count of the user's VERIFIED orders
// created within [start, end] and the carbon reduction those orders represent.
// Coalesce keeps an empty window at (0, 0) rather than (0, NULL).
//
// 窗口口径与证据包一致：按 created_at（投递时间）而非 verified_at。否则同一
// 批订单会因为核销时间不同而落在不同任务周期，用户看到的进度就和"本周期
// 投了多少"对不上。
func (r *RecyclingOrderRepository) VerifiedOrderStatsForUser(userID uint64, start, end time.Time) (int64, float64, error) {
	var orders int64
	var carbonKg float64
	row := r.db.Model(&model.RecyclingOrder{}).
		Where("user_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", userID, "VERIFIED", start, end).
		Select("COUNT(*), COALESCE(SUM(carbon_reduction_kg), 0)").
		Row()
	if err := row.Scan(&orders, &carbonKg); err != nil {
		return 0, 0, err
	}
	return orders, carbonKg, nil
}

// verifiedDayRow is the raw scan target for DistinctVerifiedDaysForUser.
// Day-bucketing stays in Go because DATE()/strftime()/DATE_FORMAT() disagree
// between sqlite (tests) and MySQL (production).
type verifiedDayRow struct {
	CreatedAt time.Time `gorm:"column:created_at"`
}

// DistinctVerifiedDaysForUser returns the timestamps of the user's VERIFIED
// orders created within [start, end]. The caller buckets them into local days
// (and deduplicates) — the repository deliberately returns facts, not streak
// semantics.
func (r *RecyclingOrderRepository) DistinctVerifiedDaysForUser(userID uint64, start, end time.Time) ([]time.Time, error) {
	var rows []verifiedDayRow
	err := r.db.Model(&model.RecyclingOrder{}).
		Select("created_at").
		Where("user_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", userID, "VERIFIED", start, end).
		Order("created_at ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.CreatedAt)
	}
	return out, nil
}

// CountByDateRange returns the number of recycling orders created within
// [start, end]. Used by the competition evidence-package export (SP-6).
func (r *RecyclingOrderRepository) CountByDateRange(start, end time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("created_at >= ? AND created_at <= ?", start, end).
		Count(&count).Error
	return count, err
}

// VerifiedCountByDateRange counts orders that are VERIFIED and created within
// [start, end]. It complements CountByDateRange so the evidence package can
// show the full funnel (submitted → verified) rather than a single ambiguous
// number.
func (r *RecyclingOrderRepository) VerifiedCountByDateRange(start, end time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("status = ? AND created_at >= ? AND created_at <= ?", "VERIFIED", start, end).
		Count(&count).Error
	return count, err
}

// VerifiedWeightCarbonByDateRange sums the recycled weight (kg) and carbon
// reduction (kg) over orders that are VERIFIED and created within [start, end].
// Both values use COALESCE so an empty window yields zero instead of NULL.
func (r *RecyclingOrderRepository) VerifiedWeightCarbonByDateRange(start, end time.Time) (float64, float64, error) {
	var weightKg, carbonKg float64
	row := r.db.Model(&model.RecyclingOrder{}).
		Where("status = ? AND created_at >= ? AND created_at <= ?", "VERIFIED", start, end).
		Select("COALESCE(SUM(weight_kg), 0), COALESCE(SUM(carbon_reduction_kg), 0)").
		Row()
	if err := row.Scan(&weightKg, &carbonKg); err != nil {
		return 0, 0, err
	}
	return weightKg, carbonKg, nil
}

// UnattributedBucket is one **named reconciling item** between the
// point-grouped coverage matrix (证据包第六页) and the platform-wide totals
// (证据包第一页).
//
// Why this has to exist at all:
//
// RecoveryPointRepository.CoverageStats aggregates FROM recovery_points via a
// LEFT JOIN, so an order whose recovery_point_id resolves to no station is
// invisible on the coverage sheet — yet it still counts toward every
// platform-wide figure. The gap is not hypothetical and not an edge case:
// RecyclingOrderCreateRequest.RecoveryPointID carries no `binding:"required"`,
// and the submit path leaves it at 0 whenever the client sends neither an
// origin nor a station. Location-less submissions are a first-class product
// path, so this residual is structural.
//
// Accounting calls an unexplained difference a "plug", and a plug is a fraud
// signal, not a rounding detail. So the difference is enumerated here **by
// cause** rather than absorbed silently — the two causes need different fixes:
//
//   - UnattributedUnset   — a product gap (no station was ever chosen).
//   - UnattributedDangling — a referential-integrity incident (the order names
//     a station that is not in the registry; nobody can answer "which station
//     did order #123 come from?", which is precisely the follow-up a judge asks).
type UnattributedBucket struct {
	Reason   string  `json:"reason"`
	Orders   int64   `json:"orders"`
	Verified int64   `json:"verified"`
	WeightKg float64 `json:"weight_kg"`
	CarbonKg float64 `json:"carbon_kg"`
}

// Reason labels for UnattributedBucket. Kept out of the SQL so the query stays
// ASCII and the wording can change without touching the predicate.
const (
	UnattributedUnset    = "未指定回收点"
	UnattributedDangling = "回收点不存在"
)

// unattributedRow is the raw scan target. Grouping happens on a boolean flag
// rather than on a localized CASE expression: the predicate stays portable
// across SQLite/MySQL and the labels stay in Go.
type unattributedRow struct {
	Unset    bool    `gorm:"column:unset"`
	Orders   int64   `gorm:"column:orders"`
	Verified int64   `gorm:"column:verified"`
	WeightKg float64 `gorm:"column:weight_kg"`
	CarbonKg float64 `gorm:"column:carbon_kg"`
}

// UnattributedByDateRange returns the orders inside [start, end] that no
// recovery point can claim, split by cause. Buckets with zero orders are not
// emitted — an empty result means the coverage matrix ties out exactly.
//
// A single NOT EXISTS predicate covers both causes uniformly (id = 0 matches
// no row either), so there is no special-casing of the zero value that could
// drift apart from the dangling case.
func (r *RecyclingOrderRepository) UnattributedByDateRange(start, end time.Time) ([]UnattributedBucket, error) {
	var rows []unattributedRow
	err := r.db.Model(&model.RecyclingOrder{}).
		Select(`(recycling_orders.recovery_point_id = 0) AS unset,
			COUNT(recycling_orders.id) AS orders,
			COALESCE(SUM(CASE WHEN recycling_orders.status = 'VERIFIED' THEN 1 ELSE 0 END), 0) AS verified,
			COALESCE(SUM(CASE WHEN recycling_orders.status = 'VERIFIED' THEN recycling_orders.weight_kg ELSE 0 END), 0) AS weight_kg,
			COALESCE(SUM(CASE WHEN recycling_orders.status = 'VERIFIED' THEN recycling_orders.carbon_reduction_kg ELSE 0 END), 0) AS carbon_kg`).
		Where("recycling_orders.created_at >= ? AND recycling_orders.created_at <= ?", start, end).
		Where(`NOT EXISTS (SELECT 1 FROM recovery_points p WHERE p.id = recycling_orders.recovery_point_id)`).
		Group("unset").
		Order("unset ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]UnattributedBucket, 0, len(rows))
	for _, row := range rows {
		if row.Orders == 0 {
			continue
		}
		reason := UnattributedDangling
		if row.Unset {
			reason = UnattributedUnset
		}
		out = append(out, UnattributedBucket{
			Reason: reason, Orders: row.Orders, Verified: row.Verified,
			WeightKg: row.WeightKg, CarbonKg: row.CarbonKg,
		})
	}
	return out, nil
}

// UnattributedOrderIDs returns up to limit order IDs behind the buckets above,
// oldest first.
//
// A total without a repair list is not actionable: "40kg is missing" only
// becomes fixable once someone can open the specific orders. The list is
// capped because the caller renders it on a review page, and the cap being hit
// is itself reported by the caller rather than hidden by a silent truncation.
func (r *RecyclingOrderRepository) UnattributedOrderIDs(start, end time.Time, limit int) ([]uint64, error) {
	if limit <= 0 {
		return nil, nil
	}
	var ids []uint64
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("recycling_orders.created_at >= ? AND recycling_orders.created_at <= ?", start, end).
		Where(`NOT EXISTS (SELECT 1 FROM recovery_points p WHERE p.id = recycling_orders.recovery_point_id)`).
		Order("recycling_orders.id ASC").
		Limit(limit).
		Pluck("recycling_orders.id", &ids).Error
	return ids, err
}

// DistinctContributorsByDateRange counts unique users who submitted at least
// one recycling order within [start, end].
func (r *RecyclingOrderRepository) DistinctContributorsByDateRange(start, end time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.RecyclingOrder{}).
		Where("created_at >= ? AND created_at <= ?", start, end).
		Select("COUNT(DISTINCT user_id)").
		Scan(&count).Error
	return count, err
}

// ListByDateRange returns recycling orders created within [start, end],
// paginated and ordered newest-first. Used for the order-detail sheet of the
// competition evidence package.
func (r *RecyclingOrderRepository) ListByDateRange(start, end time.Time, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	var orders []model.RecyclingOrder
	var total int64
	r.db.Model(&model.RecyclingOrder{}).
		Where("created_at >= ? AND created_at <= ?", start, end).
		Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where("created_at >= ? AND created_at <= ?", start, end).
		Order("created_at DESC").
		Offset(offset).Limit(pageSize).
		Find(&orders).Error
	return orders, total, err
}

// UserRecyclingActivity is one C-end participation footprint: who recycled,
// when, and whether it was verified.
//
// Only three scalar columns are selected. A RecyclingOrder carries the full
// order payload (照片 URL、地址、备注、AI 识别结果); pulling all of it just to
// count rows per member would waste memory and pull personal data into an
// export path that has no business seeing it.
type UserRecyclingActivity struct {
	UserID    uint64    `gorm:"column:user_id"`
	Status    string    `gorm:"column:status"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// ActivityByUsers returns the recycling footprint of the given users inside
// [start, end].
//
// An empty userIDs slice returns an empty result rather than every order in
// the window — the caller always works from a known roster, and a silent
// fan-out would be both slow and a privacy leak.
//
// Day-bucketing is deliberately left to Go: DATE()/strftime()/DATE_FORMAT()
// disagree between SQLite (tests) and MySQL (production).
func (r *RecyclingOrderRepository) ActivityByUsers(userIDs []uint64, start, end time.Time) ([]UserRecyclingActivity, error) {
	if len(userIDs) == 0 {
		return []UserRecyclingActivity{}, nil
	}
	var rows []UserRecyclingActivity
	err := r.db.Model(&model.RecyclingOrder{}).
		Select("user_id", "status", "created_at").
		Where("user_id IN ?", userIDs).
		Where("created_at >= ? AND created_at <= ?", start, end).
		Order("created_at ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateFraudResult 落单条回收单的反作弊扫描结论（SP-8）。
// 只写风险四列，不动状态 / 积分 / 碳账本，遵守单列更新纪律。
func (r *RecyclingOrderRepository) UpdateFraudResult(id uint64, riskScore int, level, flags string) error {
	changes := map[string]interface{}{
		"risk_score":       riskScore,
		"risk_level":      level,
		"risk_flags":      flags,
		"risk_scanned_at": time.Now(),
	}
	return r.db.Model(&model.RecyclingOrder{}).Where("id = ?", id).Updates(changes).Error
}

// ListRiskOrders 后台复核用：列出风险单。level 为空返回所有非 OK；非空按指定等级过滤。
// 按风险分倒序、创建时间倒序分页。
func (r *RecyclingOrderRepository) ListRiskOrders(level string, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	q := r.db.Model(&model.RecyclingOrder{})
	if level == "" {
		q = q.Where("risk_level <> ?", "OK")
	} else {
		q = q.Where("risk_level = ?", level)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	offset := (page - 1) * pageSize
	var orders []model.RecyclingOrder
	err := q.Order("risk_score DESC").Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&orders).Error
	return orders, total, err
}

// CountRiskByLevel 按风险等级分组计数，供 SP-6 举证包统计风险单占比。
func (r *RecyclingOrderRepository) CountRiskByLevel() (map[string]int64, error) {
	type row struct {
		RiskLevel string
		Cnt       int64
	}
	var rows []row
	err := r.db.Model(&model.RecyclingOrder{}).
		Select("risk_level, COUNT(*) AS cnt").
		Group("risk_level").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, x := range rows {
		out[x.RiskLevel] = x.Cnt
	}
	return out, nil
}
