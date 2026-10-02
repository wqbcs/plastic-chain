package service

import (
	"errors"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// BillingService manages billing snapshots.
type BillingService interface {
	GenerateSnapshot(customerID uint64) (*model.BillingSnapshot, error)
	GetSnapshots(customerID uint64) ([]model.BillingSnapshot, error)
}

// billingServiceImpl implements BillingService.
type billingServiceImpl struct {
	db *gorm.DB
}

// NewBillingService creates a new BillingService.
func NewBillingService(db *gorm.DB) BillingService {
	return &billingServiceImpl{db: db}
}

// GenerateSnapshot creates a billing snapshot for a customer at the end of a billing period.
func (s *billingServiceImpl) GenerateSnapshot(customerID uint64) (*model.BillingSnapshot, error) {
	// Get the customer's subscription
	var sub model.Subscription
	if err := s.db.Where("customer_id = ?", customerID).Order("created_at desc").First(&sub).Error; err != nil {
		return nil, err
	}

	// Get the plan details
	var plan model.Plan
	if err := s.db.First(&plan, sub.PlanID).Error; err != nil {
		return nil, err
	}

	// Calculate overage
	passportOverage, apiOverage, overageCharge := CalculateOverage(&plan, sub.CurrentPassportCount, sub.CurrentAPICallCount)

	snapshot := &model.BillingSnapshot{
		CustomerID:       customerID,
		SubscriptionID:   sub.ID,
		PeriodStart:      sub.BillingPeriodStart,
		PeriodEnd:        sub.BillingPeriodEnd,
		TotalPassports:   sub.CurrentPassportCount,
		TotalAPICalls:    sub.CurrentAPICallCount,
		OveragePassports: passportOverage,
		OverageAPICalls:  apiOverage,
		BaseCharge:       plan.BasePrice,
		OverageCharge:    overageCharge,
		TotalCharge:      plan.BasePrice + overageCharge,
		InvoiceID:        GenerateInvoiceID(),
	}

	if err := s.db.Create(snapshot).Error; err != nil {
		return nil, err
	}

	return snapshot, nil
}

// GetSnapshots returns billing snapshots for a customer.
func (s *billingServiceImpl) GetSnapshots(customerID uint64) ([]model.BillingSnapshot, error) {
	var snapshots []model.BillingSnapshot
	if err := s.db.Where("customer_id = ?", customerID).Order("created_at desc").Find(&snapshots).Error; err != nil {
		return nil, err
	}
	return snapshots, nil
}

// PartnershipService manages partnerships.
type PartnershipService interface {
	ListPartnerships() ([]model.Partnership, error)
	CreatePartnership(req CreatePartnershipReq) (*model.Partnership, error)
	GetPartnership(id uint64) (*model.Partnership, error)
	UpdatePartnership(id uint64, req UpdatePartnershipReq) (*model.Partnership, error)
	RecordReferral(partnershipID, customerID uint64) error
}

// partnershipServiceImpl implements PartnershipService.
type partnershipServiceImpl struct {
	db *gorm.DB
}

// NewPartnershipService creates a new PartnershipService.
func NewPartnershipService(db *gorm.DB) PartnershipService {
	return &partnershipServiceImpl{db: db}
}

// ListPartnerships returns all active partnerships.
func (s *partnershipServiceImpl) ListPartnerships() ([]model.Partnership, error) {
	var partnerships []model.Partnership
	if err := s.db.Where("status = ?", "active").Find(&partnerships).Error; err != nil {
		return nil, err
	}
	return partnerships, nil
}

// CreatePartnership creates a new partnership.
func (s *partnershipServiceImpl) CreatePartnership(req CreatePartnershipReq) (*model.Partnership, error) {
	if req.Name == "" {
		return nil, errors.New("name is required")
	}

	tier := model.PartnerTierReferral
	if req.Tier > 0 {
		tier = model.PartnerTier(req.Tier)
	}

	p := &model.Partnership{
		Name:         req.Name,
		OrgID:        req.OrgID,
		Tier:         tier,
		Status:       "active",
		ContactName:  req.ContactName,
		ContactEmail: req.ContactEmail,
	}

	if err := s.db.Create(p).Error; err != nil {
		return nil, err
	}

	return p, nil
}

// GetPartnership returns a partnership by ID.
func (s *partnershipServiceImpl) GetPartnership(id uint64) (*model.Partnership, error) {
	var p model.Partnership
	if err := s.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("partnership not found")
		}
		return nil, err
	}
	return &p, nil
}

// UpdatePartnership updates a partnership.
func (s *partnershipServiceImpl) UpdatePartnership(id uint64, req UpdatePartnershipReq) (*model.Partnership, error) {
	var p model.Partnership
	if err := s.db.First(&p, id).Error; err != nil {
		return nil, errors.New("partnership not found")
	}

	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.Tier != nil {
		p.Tier = model.PartnerTier(*req.Tier)
	}
	if req.ContactName != nil {
		p.ContactName = *req.ContactName
	}
	if req.ContactEmail != nil {
		p.ContactEmail = *req.ContactEmail
	}

	if err := s.db.Save(&p).Error; err != nil {
		return nil, err
	}

	return &p, nil
}

// RecordReferral records a referral from a partnership.
func (s *partnershipServiceImpl) RecordReferral(partnershipID, customerID uint64) error {
	var p model.Partnership
	if err := s.db.First(&p, partnershipID).Error; err != nil {
		return errors.New("partnership not found")
	}

	p.TotalReferrals++
	return s.db.Save(&p).Error
}
