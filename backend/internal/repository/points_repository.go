package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// UserAgg is a single aggregated (user_id, score) row returned by leaderboard
// and ranking queries. It is shared by the points and carbon repositories.
type UserAgg struct {
	UserID uint64  `json:"user_id"`
	Score  float64 `json:"score"`
}

// PointsTransactionRepository manages the points_transactions ledger.
type PointsTransactionRepository struct {
	*BaseRepository
}

func NewPointsTransactionRepository(db *gorm.DB) *PointsTransactionRepository {
	return &PointsTransactionRepository{NewBaseRepository(db)}
}

// Create persists a points transaction. BalanceAfter must already be computed
// by the caller (the service layer owns balance semantics).
func (r *PointsTransactionRepository) Create(tx *model.PointsTransaction) error {
	return r.CreateTx(r.db, tx)
}

// CreateTx persists a points transaction using the caller-supplied transaction,
// so the ledger row is written in the same commit as the balance deduction.
func (r *PointsTransactionRepository) CreateTx(db *gorm.DB, tx *model.PointsTransaction) error {
	if tx.CreatedAt.IsZero() {
		tx.CreatedAt = time.Now()
	}
	return db.Create(tx).Error
}

// SumForUserInWindow sums the signed amount of a user's transactions whose
// created_at falls within [start, end]. Used to measure progress inside a
// challenge window.
func (r *PointsTransactionRepository) SumForUserInWindow(userID uint64, start, end time.Time) (int, error) {
	return r.SumForUserInWindowExcluding(userID, start, end, nil)
}

// SumForUserInWindowExcluding 是同一口径的「跳过指定来源」版本。
//
// 存在的理由只有一个但很硬：挑战奖励本身也是一条 EARN 流水，如果它被算进
// 同一个挑战的进度，奖励就会自己抬高自己（实测：5 分奖励把「累计 1 分」
// 的进度从 90 顶到 95）。对「累计 500 分」这类挑战，发一奖就等于白送进度，
// 用户最终的分数和排名与页面说法对不上，属于自我反馈出来的假数据。
func (r *PointsTransactionRepository) SumForUserInWindowExcluding(userID uint64, start, end time.Time, excludedSources []string) (int, error) {
	q := r.db.Model(&model.PointsTransaction{}).
		Where("user_id = ? AND created_at >= ? AND created_at <= ?", userID, start, end)
	if len(excludedSources) > 0 {
		q = q.Where("source_type NOT IN ?", excludedSources)
	}
	var sum int
	err := q.Select("COALESCE(SUM(amount), 0)").Scan(&sum).Error
	if err != nil {
		return 0, err
	}
	return sum, nil
}

// TopUsersByPoints returns up to limit users ranked by their cumulative (signed)
// point total, descending.
//
// 榜上只留真人（含演示数据），排除 TEST：dev 库曾整屏是「塑链用户-001」同分并列，
// 全部来自巡检与单测的 demo: 前缀登录。它们不是"演示数据"，是测试残留，
// 混进激励榜会直接摧毁「我在和同学比」的感知。
func (r *PointsTransactionRepository) TopUsersByPoints(limit int) ([]UserAgg, error) {
	var rows []UserAgg
	err := r.db.Table("points_transactions AS pt").
		Joins("JOIN users AS u ON u.id = pt.user_id").
		Where("COALESCE(u.data_source, 'REAL') <> ?", model.DataSourceTest).
		Select("pt.user_id AS user_id, COALESCE(SUM(pt.amount), 0) AS score").
		Group("pt.user_id").
		Order("score DESC").
		Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// UserPoints returns the user's cumulative (signed) point balance.
func (r *PointsTransactionRepository) UserPoints(userID uint64) (int, error) {
	var total int
	err := r.db.Model(&model.PointsTransaction{}).
		Where("user_id = ?", userID).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	return total, nil
}

// CountUsersWithPointsAbove returns how many users have a cumulative point
// total strictly greater than the threshold (used to compute rank).
//
// 必须与 TopUsersByPoints 用同一套筛选（排除 TEST）：否则用户看到自己排第 12，
// 榜单上却站在第 5 —— 排名与榜单不一致比没有排名更糟。
func (r *PointsTransactionRepository) CountUsersWithPointsAbove(threshold int64) (int64, error) {
	var count int64
	err := r.db.Table("points_transactions AS pt").
		Joins("JOIN users AS u ON u.id = pt.user_id").
		Where("COALESCE(u.data_source, 'REAL') <> ?", model.DataSourceTest).
		Select("pt.user_id AS user_id, COALESCE(SUM(pt.amount), 0) AS score").
		Group("pt.user_id").
		Having("COALESCE(SUM(pt.amount), 0) > ?", threshold).
		Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// AddEarn credits `amount` points to a user, writing a PointsTransaction and
// updating the user's running balance atomically. sourceType identifies the
// business event (e.g. RECYCLE_VERIFY); sourceID references the originating
// entity (e.g. the recycling order id) as a string for the varchar column.
//
// B3 fix: balance is computed inside the transaction to avoid lost updates
// from concurrent AddEarn calls. We read the current balance, compute the
// new balance, and write it all within a single transaction.
func (r *PointsTransactionRepository) AddEarn(userID uint64, amount int, sourceType, sourceID string, desc string) error {
	_, err := r.AddEarnTx(r.db, userID, amount, sourceType, sourceID, desc)
	return err
}

// AddEarnTx 在调用方给定的连接/事务内完成「读余额 → 写流水 → 更新余额」，
// 并返回更新后的余额。
//
// 抽出 Tx 版本的原因：任务奖励领取必须先插入 task_claims 唯一行、再记积分
// 流水，两者必须在同一个事务里提交。否则并发重复领取时可能出现「领取记录
// 已写入但流水没写」或反过来的半截状态。AddEarn 保持原有行为，仅委托给它。
func (r *PointsTransactionRepository) AddEarnTx(
	txdb *gorm.DB, userID uint64, amount int, sourceType, sourceID, desc string,
) (int, error) {
	// Read current balance inside the transaction to avoid race condition.
	var user model.User
	if err := txdb.Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, errcode.ErrNotFound
		}
		return 0, err
	}
	balanceAfter := user.PointsBalance + amount
	entry := &model.PointsTransaction{
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: balanceAfter,
		Type:         "EARN",
		SourceType:   sourceType,
		SourceID:     sourceID,
		Description:  desc,
		Status:       "AWAITING",
	}
	if err := txdb.Create(entry).Error; err != nil {
		return 0, err
	}
	if err := txdb.Model(&model.User{}).Where("id = ?", userID).Update("points_balance", balanceAfter).Error; err != nil {
		return 0, err
	}
	return balanceAfter, nil
}

// SumAbsAmount returns the sum of absolute point amounts moved across all
// users — a useful proxy for "points circulated" on the dashboard.
func (r *PointsTransactionRepository) SumAbsAmount() (int, error) {
	var total int
	err := r.db.Model(&model.PointsTransaction{}).
		Select("COALESCE(SUM(ABS(amount)), 0)").
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	return total, nil
}

// SumEarnByDateRange sums the non-negative point earnings (type = 'EARN')
// created within [start, end]. Used by the competition evidence-package export
// (SP-6) to quantify user incentives issued during a contest window.
func (r *PointsTransactionRepository) SumEarnByDateRange(start, end time.Time) (int64, error) {
	var total int64
	err := r.db.Model(&model.PointsTransaction{}).
		Where("type = ? AND created_at >= ? AND created_at <= ?", "EARN", start, end).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	return total, nil
}

// ListByUser returns a user's points transactions with pagination, ordered by
// created_at descending. page/pageSize are 1-based and clamped to sane defaults.
// sourceType may be empty (all types) or a single type filter (e.g. "RECYCLE").
func (r *PointsTransactionRepository) ListByUser(userID uint64, page, pageSize int, sourceType string) ([]model.PointsTransaction, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	query := r.db.Model(&model.PointsTransaction{}).Where("user_id = ?", userID)
	if sourceType != "" {
		query = query.Where("source_type = ?", sourceType)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []model.PointsTransaction
	if err := query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
