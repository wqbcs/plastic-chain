package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// SubscriptionRepository handles persistence for subscription-related models.
type SubscriptionRepository struct {
	db *gorm.DB
}

func NewSubscriptionRepository(db *gorm.DB) *SubscriptionRepository {
	return &SubscriptionRepository{db: db}
}

// --- Plan ---

func (r *SubscriptionRepository) CreatePlan(p *model.Plan) error {
	return r.db.Create(p).Error
}

func (r *SubscriptionRepository) FindPlanByID(id uint64) (*model.Plan, error) {
	var p model.Plan
	err := r.db.First(&p, id).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *SubscriptionRepository) FindPlanByCode(code string) (*model.Plan, error) {
	var p model.Plan
	err := r.db.Where("code = ?", code).First(&p).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *SubscriptionRepository) ListPlans() ([]model.Plan, error) {
	var plans []model.Plan
	err := r.db.Where("status = ?", model.PlanStatusActive).Order("base_price ASC").Find(&plans).Error
	return plans, err
}

func (r *SubscriptionRepository) UpdatePlan(p *model.Plan) error {
	return r.db.Save(p).Error
}

// --- Subscription ---

func (r *SubscriptionRepository) CreateSubscription(s *model.Subscription) error {
	return r.db.Create(s).Error
}

func (r *SubscriptionRepository) FindSubscriptionByID(id uint64) (*model.Subscription, error) {
	var s model.Subscription
	err := r.db.First(&s, id).Error
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SubscriptionRepository) FindSubscriptionByCustomer(customerID uint64) (*model.Subscription, error) {
	var s model.Subscription
	err := r.db.Where("customer_id = ? AND status NOT IN (?, ?)",
		customerID, model.SubStatusCancelled, model.SubStatusExpired).
		Order("id DESC").First(&s).Error
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SubscriptionRepository) UpdateSubscription(s *model.Subscription) error {
	return r.db.Save(s).Error
}

// --- MeteringEvent ---

func (r *SubscriptionRepository) CreateEvent(e *model.MeteringEvent) error {
	return r.db.Create(e).Error
}

// FindEventByIDempotencyKey checks if an event with the same idempotency key exists.
func (r *SubscriptionRepository) FindEventByIDempotencyKey(key string) (*model.MeteringEvent, error) {
	var e model.MeteringEvent
	err := r.db.Where("idempotency_key = ?", key).First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// CountEventsInPeriod counts events for a customer in a billing period.
func (r *SubscriptionRepository) CountEventsInPeriod(customerID uint64, metric model.MeteringMetric,
	start, end time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.MeteringEvent{}).
		Where("customer_id = ? AND metric = ? AND recorded_at BETWEEN ? AND ?",
			customerID, metric, start, end).
		Count(&count).Error
	return count, err
}

// SumEventsInPeriod sums the quantity of events for a customer in a billing period.
func (r *SubscriptionRepository) SumEventsInPeriod(customerID uint64, metric model.MeteringMetric,
	start, end time.Time) (float64, error) {
	var sum float64
	err := r.db.Model(&model.MeteringEvent{}).
		Where("customer_id = ? AND metric = ? AND recorded_at BETWEEN ? AND ?",
			customerID, metric, start, end).
		Select("COALESCE(SUM(quantity), 0)").
		Scan(&sum).Error
	return sum, err
}

func (r *SubscriptionRepository) DeleteOldEvents(olderThan time.Time) error {
	return r.db.Where("recorded_at < ?", olderThan).Delete(&model.MeteringEvent{}).Error
}

// --- Partnership ---

func (r *SubscriptionRepository) CreatePartnership(p *model.Partnership) error {
	return r.db.Create(p).Error
}

func (r *SubscriptionRepository) FindPartnershipByID(id uint64) (*model.Partnership, error) {
	var p model.Partnership
	err := r.db.First(&p, id).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *SubscriptionRepository) FindPartnershipByOrg(orgID uint64) (*model.Partnership, error) {
	var p model.Partnership
	err := r.db.Where("org_id = ? AND status = ?", orgID, "active").First(&p).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *SubscriptionRepository) ListPartnerships() ([]model.Partnership, error) {
	var ps []model.Partnership
	err := r.db.Where("status = ?", "active").Order("tier ASC").Find(&ps).Error
	return ps, err
}

func (r *SubscriptionRepository) UpdatePartnership(p *model.Partnership) error {
	return r.db.Save(p).Error
}

// --- Commission ---

func (r *SubscriptionRepository) CreateCommission(c *model.Commission) error {
	return r.db.Create(c).Error
}

func (r *SubscriptionRepository) ListCommissionsByPartnership(partnershipID uint64) ([]model.Commission, error) {
	var cs []model.Commission
	err := r.db.Where("partnership_id = ?", partnershipID).
		Order("created_at DESC").Find(&cs).Error
	return cs, err
}

func (r *SubscriptionRepository) UpdateCommission(c *model.Commission) error {
	return r.db.Save(c).Error
}

// --- BillingSnapshot ---

func (r *SubscriptionRepository) CreateSnapshot(s *model.BillingSnapshot) error {
	return r.db.Create(s).Error
}

func (r *SubscriptionRepository) FindSnapshotByPeriod(customerID uint64, periodStart, periodEnd time.Time) (*model.BillingSnapshot, error) {
	var s model.BillingSnapshot
	err := r.db.Where("customer_id = ? AND period_start = ? AND period_end = ?",
		customerID, periodStart, periodEnd).First(&s).Error
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SubscriptionRepository) FindSnapshotBySubscription(subscriptionID uint64) ([]model.BillingSnapshot, error) {
	var ss []model.BillingSnapshot
	err := r.db.Where("subscription_id = ?", subscriptionID).
		Order("period_start DESC").Find(&ss).Error
	return ss, err
}
