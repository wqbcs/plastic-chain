package service

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// CreatePlanReq represents the input for creating a plan.
type CreatePlanReq struct {
	Name                    string  `json:"name" binding:"required"`
	Code                    string  `json:"code" binding:"required"`
	Description             string  `json:"description"`
	BasePrice               float64 `json:"base_price"`
	Currency                string  `json:"currency"`
	BillingCycle            int     `json:"billing_cycle"`
	IncludedPassports       int     `json:"included_passports"`
	IncludedAPICalls        int     `json:"included_api_calls"`
	OveragePricePerPassport float64           `json:"overage_price_per_passport"`
	OveragePricePerAPICall  float64           `json:"overage_price_per_api_call"`
	Status                  model.PlanStatus  `json:"status"`
}

// UpdatePlanReq represents the input for updating a plan.
type UpdatePlanReq struct {
	Name                    *string  `json:"name"`
	BasePrice               *float64 `json:"base_price"`
	IncludedPassports       *int     `json:"included_passports"`
	IncludedAPICalls        *int     `json:"included_api_calls"`
	OveragePricePerPassport *float64 `json:"overage_price_per_passport"`
	OveragePricePerAPICall  *float64 `json:"overage_price_per_api_call"`
}

// CreatePartnershipReq represents the input for creating a partnership.
type CreatePartnershipReq struct {
	Name         string `json:"name" binding:"required"`
	OrgID        uint64 `json:"org_id"`
	Tier         int    `json:"tier"`
	ContactName  string `json:"contact_name"`
	ContactEmail string `json:"contact_email"`
}

// UpdatePartnershipReq represents the input for updating a partnership.
type UpdatePartnershipReq struct {
	Name         *string `json:"name"`
	Tier         *int    `json:"tier"`
	ContactName  *string `json:"contact_name"`
	ContactEmail *string `json:"contact_email"`
}

// PlanService manages subscription plans.
type PlanService interface {
	ListPlans() ([]model.Plan, error)
	GetPlan(id uint64) (*model.Plan, error)
	GetPlanByCode(code string) (*model.Plan, error)
	CreatePlan(req CreatePlanReq) (*model.Plan, error)
	UpdatePlan(id uint64, req UpdatePlanReq) (*model.Plan, error)
	ArchivePlan(id uint64) error
}

// planServiceImpl implements PlanService.
type planServiceImpl struct {
	db *gorm.DB
}

// NewPlanService creates a new PlanService.
func NewPlanService(db *gorm.DB) PlanService {
	return &planServiceImpl{db: db}
}

// ListPlans returns all active plans.
func (s *planServiceImpl) ListPlans() ([]model.Plan, error) {
	var plans []model.Plan
	if err := s.db.Where("status = ?", model.PlanStatusActive).Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}

// GetPlan returns a plan by ID.
func (s *planServiceImpl) GetPlan(planID uint64) (*model.Plan, error) {
	var plan model.Plan
	if err := s.db.First(&plan, planID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("plan not found")
		}
		return nil, err
	}
	return &plan, nil
}

// GetPlanByCode returns a plan by code.
func (s *planServiceImpl) GetPlanByCode(code string) (*model.Plan, error) {
	var plan model.Plan
	if err := s.db.Where("code = ?", code).First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("plan not found")
		}
		return nil, err
	}
	return &plan, nil
}

// CreatePlan creates a new subscription plan.
func (s *planServiceImpl) CreatePlan(req CreatePlanReq) (*model.Plan, error) {
	if req.Name == "" || req.Code == "" {
		return nil, errors.New("name and code are required")
	}

	plan := &model.Plan{
		Name:                    req.Name,
		Code:                    req.Code,
		Description:             req.Description,
		Status:                  req.Status,
		BasePrice:               req.BasePrice,
		Currency:                req.Currency,
		BillingCycle:            model.BillingCycle(req.BillingCycle),
		IncludedPassports:       req.IncludedPassports,
		IncludedAPICalls:        req.IncludedAPICalls,
		OveragePricePerPassport: req.OveragePricePerPassport,
		OveragePricePerAPICall:  req.OveragePricePerAPICall,
	}

	if err := s.db.Create(plan).Error; err != nil {
		return nil, err
	}

	return plan, nil
}

// UpdatePlan updates an existing plan.
func (s *planServiceImpl) UpdatePlan(id uint64, req UpdatePlanReq) (*model.Plan, error) {
	var plan model.Plan
	if err := s.db.First(&plan, id).Error; err != nil {
		return nil, errors.New("plan not found")
	}

	if req.Name != nil {
		plan.Name = *req.Name
	}
	if req.BasePrice != nil {
		plan.BasePrice = *req.BasePrice
	}
	if req.IncludedPassports != nil {
		plan.IncludedPassports = *req.IncludedPassports
	}
	if req.IncludedAPICalls != nil {
		plan.IncludedAPICalls = *req.IncludedAPICalls
	}
	if req.OveragePricePerPassport != nil {
		plan.OveragePricePerPassport = *req.OveragePricePerPassport
	}
	if req.OveragePricePerAPICall != nil {
		plan.OveragePricePerAPICall = *req.OveragePricePerAPICall
	}

	if err := s.db.Save(&plan).Error; err != nil {
		return nil, err
	}

	return &plan, nil
}

// ArchivePlan archives a plan (sets status to archived).
func (s *planServiceImpl) ArchivePlan(id uint64) error {
	var plan model.Plan
	if err := s.db.First(&plan, id).Error; err != nil {
		return errors.New("plan not found")
	}
	return s.db.Model(&plan).Update("status", model.PlanStatusArchived).Error
}

// CalculateOverage calculates overage charges for a billing period.
func CalculateOverage(plan *model.Plan, passports, apiCalls int) (overagePassports, overageAPICalls int, overageCharge float64) {
	if passports > plan.IncludedPassports {
		overagePassports = passports - plan.IncludedPassports
	}
	if apiCalls > plan.IncludedAPICalls {
		overageAPICalls = apiCalls - plan.IncludedAPICalls
	}

	overageCharge = float64(overagePassports)*plan.OveragePricePerPassport + float64(overageAPICalls)*plan.OveragePricePerAPICall
	return
}

// GenerateInvoiceID generates a unique invoice ID.
func GenerateInvoiceID() string {
	return "INV-" + time.Now().Format("20060102") + "-" + time.Now().Format("150405")
}
