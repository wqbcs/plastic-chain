package service

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// SubscriptionService manages customer subscriptions.
type SubscriptionService interface {
	Subscribe(customerID uint64, planCode string) (*model.Subscription, error)
	GetSubscription(customerID uint64) (*model.Subscription, error)
	CancelSubscription(customerID uint64) error
	Upgrade(customerID uint64, newPlanCode string) (*model.Subscription, error)
	MeterPassport(customerID uint64, idempotencyKey string) error
	MeterAPICall(customerID uint64, idempotencyKey string) error
	CheckQuota(customerID uint64, metric model.MeteringMetric) (bool, error)
}

// subscriptionServiceImpl implements SubscriptionService.
type subscriptionServiceImpl struct {
	db *gorm.DB
}

// NewSubscriptionService creates a new SubscriptionService.
func NewSubscriptionService(db *gorm.DB) SubscriptionService {
	return &subscriptionServiceImpl{db: db}
}

// Subscribe creates a new subscription for a customer.
func (s *subscriptionServiceImpl) Subscribe(customerID uint64, planCode string) (*model.Subscription, error) {
	// Get plan by code
	var plan model.Plan
	if err := s.db.Where("code = ?", planCode).First(&plan).Error; err != nil {
		return nil, errors.New("plan not found")
	}
	if plan.Status != model.PlanStatusActive {
		return nil, errors.New("plan is not active")
	}

	// Check for existing active subscription
	var existing model.Subscription
	if err := s.db.Where("customer_id = ? AND status = ?", customerID, model.SubStatusActive).First(&existing).Error; err == nil {
		return nil, errors.New("customer already has active subscription")
	}

	now := time.Now()
	sub := &model.Subscription{
		CustomerID:           customerID,
		PlanID:               plan.ID,
		Status:               model.SubStatusActive,
		BillingPeriodStart:   now,
		BillingPeriodEnd:     now.AddDate(0, 1, 0), // 1 month
		CurrentPassportCount: 0,
		CurrentAPICallCount:  0,
	}

	if err := s.db.Create(sub).Error; err != nil {
		return nil, err
	}

	return sub, nil
}

// GetSubscription returns the current subscription for a customer.
func (s *subscriptionServiceImpl) GetSubscription(customerID uint64) (*model.Subscription, error) {
	var sub model.Subscription
	if err := s.db.Where("customer_id = ?", customerID).Order("created_at desc").First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("subscription not found")
		}
		return nil, err
	}
	return &sub, nil
}

// CancelSubscription cancels the current subscription.
func (s *subscriptionServiceImpl) CancelSubscription(customerID uint64) error {
	return s.db.Model(&model.Subscription{}).
		Where("customer_id = ? AND status = ?", customerID, model.SubStatusActive).
		Update("status", model.SubStatusCancelled).Error
}

// Upgrade upgrades to a new plan.
func (s *subscriptionServiceImpl) Upgrade(customerID uint64, newPlanCode string) (*model.Subscription, error) {
	// Get new plan
	var newPlan model.Plan
	if err := s.db.Where("code = ?", newPlanCode).First(&newPlan).Error; err != nil {
		return nil, errors.New("new plan not found")
	}
	if newPlan.Status != model.PlanStatusActive {
		return nil, errors.New("new plan is not active")
	}

	// Get current subscription
	var sub model.Subscription
	if err := s.db.Where("customer_id = ?", customerID).First(&sub).Error; err != nil {
		return nil, errors.New("subscription not found")
	}

	// Update subscription
	sub.PlanID = newPlan.ID
	sub.BillingPeriodStart = time.Now()
	sub.BillingPeriodEnd = sub.BillingPeriodStart.AddDate(0, 1, 0)
	sub.CurrentPassportCount = 0
	sub.CurrentAPICallCount = 0

	if err := s.db.Save(&sub).Error; err != nil {
		return nil, err
	}

	return &sub, nil
}

// MeterPassport records a passport creation event.
func (s *subscriptionServiceImpl) MeterPassport(customerID uint64, idempotencyKey string) error {
	return s.recordUsage(customerID, model.MetricPassport, 1, idempotencyKey)
}

// MeterAPICall records an API call event.
func (s *subscriptionServiceImpl) MeterAPICall(customerID uint64, idempotencyKey string) error {
	return s.recordUsage(customerID, model.MetricAPICall, 1, idempotencyKey)
}

// recordUsage records usage with idempotency check.
func (s *subscriptionServiceImpl) recordUsage(customerID uint64, metric model.MeteringMetric, quantity float64, idempotencyKey string) error {
	// Check idempotency
	var existing model.MeteringEvent
	if err := s.db.Where("customer_id = ? AND idempotency_key = ?", customerID, idempotencyKey).First(&existing).Error; err == nil {
		return nil // Already recorded
	}

	event := &model.MeteringEvent{
		CustomerID:     customerID,
		Metric:         metric,
		Quantity:       quantity,
		IDempotencyKey: idempotencyKey,
		Source:         metric.Code(),
		RecordedAt:     time.Now(),
	}

	if err := s.db.Create(event).Error; err != nil {
		return err
	}

	// Update subscription counters
	switch metric {
	case model.MetricAPICall:
		return s.db.Model(&model.Subscription{}).
			Where("customer_id = ?", customerID).
			Update("current_api_call_count", gorm.Expr("current_api_call_count + ?", int(quantity))).Error
	case model.MetricPassport:
		return s.db.Model(&model.Subscription{}).
			Where("customer_id = ?", customerID).
			Update("current_passport_count", gorm.Expr("current_passport_count + ?", int(quantity))).Error
	default:
		return nil
	}
}

// CheckQuota checks if a customer has remaining quota.
func (s *subscriptionServiceImpl) CheckQuota(customerID uint64, metric model.MeteringMetric) (bool, error) {
	var sub model.Subscription
	if err := s.db.Where("customer_id = ? AND status = ?", customerID, model.SubStatusActive).First(&sub).Error; err != nil {
		return false, err
	}

	// Get plan details
	var plan model.Plan
	if err := s.db.First(&plan, sub.PlanID).Error; err != nil {
		return false, err
	}

	switch metric {
	case model.MetricAPICall:
		return sub.CurrentAPICallCount < plan.IncludedAPICalls, nil
	case model.MetricPassport:
		return sub.CurrentPassportCount < plan.IncludedPassports, nil
	default:
		return true, nil
	}
}
