// Package repository provides data access layer for the PlastiChain backend.
package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CarbonRepository handles carbon account and coefficient data access
type CarbonRepository struct {
	*BaseRepository
}

func NewCarbonRepository(db *gorm.DB) *CarbonRepository {
	return &CarbonRepository{NewBaseRepository(db)}
}

// GetOrCreateOrCreate creates a new carbon account with defaults
func (r *CarbonRepository) GetOrCreate(userID uint64) (*model.CarbonAccount, error) {
	var account model.CarbonAccount
	err := r.db.Where("user_id = ?", userID).First(&account).Error
	if err == gorm.ErrRecordNotFound {
		account = model.CarbonAccount{
			UserID:     userID,
			BadgeLevel: "BRONZE",
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		}
		return &account, r.Create(&account)
	}
	return &account, err
}

// UpdateProgress updates carbon level progress
func (r *CarbonRepository) UpdateProgress(userID uint64, totalKg float64, cycles int) error {
	level := "BRONZE"
	if totalKg >= 100 {
		level = "DIAMOND"
	} else if totalKg >= 50 {
		level = "GOLD"
	} else if totalKg >= 20 {
		level = "SILVER"
	}
	return r.db.Model(&model.CarbonAccount{}).Where("user_id = ?", userID).Updates(map[string]interface{}{
		"total_recycled_kg": totalKg,
		"cycles_completed":  cycles,
		"badge_level":       level,
		"level_progress":    cycles,
		"last_activity_at":  time.Now(),
		"updated_at":        time.Now(),
	}).Error
}

// GetCoefficientByMaterial finds carbon reduction factor by material type
func (r *CarbonRepository) GetCoefficientByMaterial(materialType string) (*model.CarbonCoefficient, error) {
	var coeff model.CarbonCoefficient
	err := r.db.Where("material_type = ? AND is_active = ?", materialType, true).First(&coeff).Error
	if err != nil {
		return nil, err
	}
	return &coeff, nil
}

// ListCoefficients retrieves all active coefficients
func (r *CarbonRepository) ListCoefficients() ([]model.CarbonCoefficient, error) {
	var coeffs []model.CarbonCoefficient
	err := r.db.Where("is_active = ?", true).Order("material_type ASC").Find(&coeffs).Error
	return coeffs, err
}

// ensureAccount makes sure a carbon account row exists for the user, tolerating
// a concurrent creator. user_id carries a uniqueIndex (models.go:58), so two
// simultaneous first-time credits would otherwise have one of them fail on the
// duplicate key. DO NOTHING turns that collision into a no-op: whoever lost the
// race still finds a usable row waiting.
func (r *CarbonRepository) ensureAccount(userID uint64) error {
	acct := model.CarbonAccount{
		UserID:     userID,
		BadgeLevel: "BRONZE",
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoNothing: true,
	}).Create(&acct).Error
}

// CreditReduction adds kg to a user's cumulative carbon reduction (the "all"
// scope carbon team leaderboard reads carbon_accounts.total_carbon_reduction_kg).
// The account row is created on first use so a fresh user can always be credited.
//
// # S9 为什么必须让数据库做这个加法
//
// 此前的写法是：读出账户 → 在 Go 内存里 acct.Total + kg → 写回**绝对值**。
// 两个核销并发落在同一用户上时：
//
//	A 读到 100，B 也读到 100；A 写 100+5=105，B 写 100+3=103。
//	最终 103，A 的 5kg 凭空消失。
//
// 丢失更新（lost update）不会报错、不会进日志、不会触发任何告警——它只是让
// 总量悄悄变小。而 total_carbon_reduction_kg 正是答辩台上那个头号数字，
// 也是碳排行榜的真源。一个"算得出来但对不上"的碳减排量，比没有这个数字更糟。
//
// 改成 gorm.Expr 之后，加法在数据库里作为单条 UPDATE 语句执行，天然原子：
// 无论并发多少路，每一笔都落在当时的真实值上。
func (r *CarbonRepository) CreditReduction(userID uint64, kg float64) error {
	if err := r.ensureAccount(userID); err != nil {
		return err
	}
	return r.db.Model(&model.CarbonAccount{}).Where("user_id = ?", userID).Updates(map[string]interface{}{
		"total_carbon_reduction_kg": gorm.Expr("total_carbon_reduction_kg + ?", kg),
		"updated_at":                time.Now(),
	}).Error
}

// ListWithSource retrieves every coefficient (active or not) so the admin can
// see and edit provenance (source / standard_version / source_url) for CO-4.
func (r *CarbonRepository) ListWithSource() ([]model.CarbonCoefficient, error) {
	var coeffs []model.CarbonCoefficient
	err := r.db.Order("material_type ASC").Find(&coeffs).Error
	return coeffs, err
}

// ListMethodology retrieves active coefficients with full CO-5 disclosure fields,
// sorted by material_type. Used by the public methodology endpoint.
func (r *CarbonRepository) ListMethodology() ([]model.CarbonCoefficient, error) {
	var coeffs []model.CarbonCoefficient
	err := r.db.Where("is_active = ?", true).Order("material_type ASC").Find(&coeffs).Error
	return coeffs, err
}

// ListEquivalences returns all configured carbon equivalences.
func (r *CarbonRepository) ListEquivalences() ([]model.CarbonEquivalence, error) {
	var eqs []model.CarbonEquivalence
	if err := r.db.Find(&eqs).Error; err != nil {
		return nil, err
	}
	return eqs, nil
}

// UpsertCoefficient inserts a row or updates the existing row for the same
// material_type (CO-4 import / admin edit). All factor and provenance columns
// participate in the on-conflict update.
func (r *CarbonRepository) UpsertCoefficient(coeff *model.CarbonCoefficient) error {
	if coeff.CreatedAt.IsZero() {
		coeff.CreatedAt = time.Now()
	}
	coeff.UpdatedAt = time.Now()
	// Explicitly select every business field (by struct field name) so GORM does
	// not silently drop zero-value fields that carry a `default` tag (e.g.
	// is_active=false on a deactivated coefficient). Without this, ListMethodology
	// could never exclude a row the caller meant to deactivate — a silent
	// data-integrity bug. GORM's Select needs field names, not column names.
	upsertFields := []string{
		"MaterialType",
		"RecycleReductionFactor",
		"TransportEmissionFactor",
		"ProcessingEnergyFactor",
		"GridElectricityEmission",
		"FactorUnit",
		"IsActive",
		"EffectiveFrom",
		"EffectiveTo",
		"Source",
		"SourceName",
		"StandardVersion",
		"SourceURL",
		"Boundary",
		"UncertaintyNote",
		"CreatedAt",
		"UpdatedAt",
	}
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "material_type"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"recycle_reduction_factor",
			"transport_emission_factor",
			"processing_energy_factor",
			"grid_electricity_emission",
			"factor_unit",
			"is_active",
			"effective_from",
			"effective_to",
			"source",
			"source_name",
			"standard_version",
			"source_url",
			"boundary",
			"uncertainty_note",
			"updated_at",
		}),
	}).Select(upsertFields).Create(coeff).Error
}

// ImportCoefficients upserts every row in order and returns the count applied.
func (r *CarbonRepository) ImportCoefficients(rows []model.CarbonCoefficient) (int, error) {
	count := 0
	for i := range rows {
		if err := r.UpsertCoefficient(&rows[i]); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// TopUsersByCarbon returns up to limit users ranked by their cumulative carbon
// reduction (descending). Each user has a single carbon account row, so the
// grouped sum simply yields that user's total.
// TopUsersByCarbon 与 TopUsersByPoints 同一套筛选口径：排除 TEST 账号。
// 碳榜如果漏掉这层过滤，会出现"积分榜看不到的测试账号在碳榜上霸榜"。
func (r *CarbonRepository) TopUsersByCarbon(limit int) ([]UserAgg, error) {
	var rows []UserAgg
	err := r.db.Table("carbon_accounts AS ca").
		Joins("JOIN users AS u ON u.id = ca.user_id").
		Where("COALESCE(u.data_source, 'REAL') <> ?", model.DataSourceTest).
		Select("ca.user_id AS user_id, COALESCE(SUM(ca.total_carbon_reduction_kg), 0) AS score").
		Group("ca.user_id").
		Order("score DESC").
		Limit(limit).
		Scan(&rows).Error
	return rows, err
}

// CarbonForUser returns a single user's cumulative carbon reduction.
func (r *CarbonRepository) CarbonForUser(userID uint64) (float64, error) {
	var score float64
	err := r.db.Model(&model.CarbonAccount{}).
		Where("user_id = ?", userID).
		Select("COALESCE(SUM(total_carbon_reduction_kg), 0)").
		Scan(&score).Error
	return score, err
}

// CountUsersWithCarbonAbove returns how many users have a cumulative carbon
// reduction strictly greater than the threshold (used to compute rank).
func (r *CarbonRepository) CountUsersWithCarbonAbove(threshold float64) (int64, error) {
	var count int64
	err := r.db.Table("carbon_accounts AS ca").
		Joins("JOIN users AS u ON u.id = ca.user_id").
		Where("COALESCE(u.data_source, 'REAL') <> ?", model.DataSourceTest).
		Select("ca.user_id AS user_id, COALESCE(SUM(ca.total_carbon_reduction_kg), 0) AS score").
		Group("ca.user_id").
		Having("COALESCE(SUM(ca.total_carbon_reduction_kg), 0) > ?", threshold).
		Count(&count).Error
	return count, err
}
