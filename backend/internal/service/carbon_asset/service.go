package carbon_asset

import (
	"fmt"
	"time"
)

// Account represents an enterprise carbon asset account.
type Account struct {
	OrgID            uint64    `json:"org_id"`
	TotalQuotaKg     float64   `json:"total_quota_kg"`
	UsedQuotaKg      float64   `json:"used_quota_kg"`
	RemainingQuotaKg float64   `json:"remaining_quota_kg"`
	CreditBalanceKg  float64   `json:"credit_balance_kg"`
	TotalReductionKg float64   `json:"total_reduction_kg"`
	QuotaPeriodStart string    `json:"quota_period_start"`
	QuotaPeriodEnd   string    `json:"quota_period_end"`
	Status           string    `json:"status"`
}

// QuotaTransaction records a quota operation.
type QuotaTransaction struct {
	ID             uint64  `json:"id"`
	OrgID          uint64  `json:"org_id"`
	Type           string  `json:"type"` // ALLOCATION/USAGE/TRADE_IN/TRADE_OUT
	QuantityKg     float64 `json:"quantity_kg"`
	BalanceBefore  float64 `json:"balance_before"`
	BalanceAfter   float64 `json:"balance_after"`
	Description    string  `json:"description"`
	CreatedAt      string  `json:"created_at"`
}

// Credit represents a carbon credit for trading.
type Credit struct {
	ID           uint64  `json:"id"`
	SellerOrgID  uint64  `json:"seller_org_id"`
	BuyerOrgID   uint64  `json:"buyer_org_id"`
	QuantityKg   float64 `json:"quantity_kg"`
	PricePerKg   float64 `json:"price_per_kg"`
	TotalPrice   float64 `json:"total_price"`
	Currency     string  `json:"currency"`
	Status       string  `json:"status"` // LISTED/TRADED/CANCELLED
	CreatedAt    string  `json:"created_at"`
}

// Trade represents a completed carbon credit transaction.
type Trade struct {
	ID           uint64  `json:"id"`
	TradeNumber  string  `json:"trade_number"`
	SellerOrgID  uint64  `json:"seller_org_id"`
	BuyerOrgID   uint64  `json:"buyer_org_id"`
	CreditID     uint64  `json:"credit_id"`
	QuantityKg   float64 `json:"quantity_kg"`
	PricePerKg   float64 `json:"price_per_kg"`
	TotalAmount  float64 `json:"total_amount"`
	Currency     string  `json:"currency"`
	Status       string  `json:"status"`
	SettledAt    string  `json:"settled_at"`
}

// FootprintReport is an auto-generated carbon footprint report.
type FootprintReport struct {
	ID               uint64  `json:"id"`
	OrgID            uint64  `json:"org_id"`
	ReportPeriod     string  `json:"report_period"`
	TotalEmissionKg  float64 `json:"total_emission_kg"`
	TotalReductionKg float64 `json:"total_reduction_kg"`
	NetEmissionKg    float64 `json:"net_emission_kg"`
	Boundary         string  `json:"boundary"`
	StandardVersion  string  `json:"standard_version"`
	DataQuality      string  `json:"data_quality"`
	Status           string  `json:"status"`
	CreatedAt        string  `json:"created_at"`
}

// Stats holds aggregated enterprise carbon statistics.
type Stats struct {
	OrgID              uint64  `json:"org_id"`
	TotalQuotaKg       float64 `json:"total_quota_kg"`
	UsedQuotaKg        float64 `json:"used_quota_kg"`
	RemainingQuotaKg   float64 `json:"remaining_quota_kg"`
	CreditBalanceKg    float64 `json:"credit_balance_kg"`
	TotalReductionKg   float64 `json:"total_reduction_kg"`
	QuotaUtilizationRate float64 `json:"quota_utilization_rate"`
	QuotaStatus        string  `json:"quota_status"`
	LastReportPeriod   string  `json:"last_report_period"`
	TotalTrades        int     `json:"total_trades"`
	TotalTradeVolumeKg float64 `json:"total_trade_volume_kg"`
	TotalTradeAmount   float64 `json:"total_trade_amount"`
}

// CarbonAssetService manages enterprise carbon accounts, quotas, credits, and reports.
type CarbonAssetService interface {
	// GetOrCreateAccount returns or creates an enterprise carbon account.
	GetOrCreateAccount(orgID uint64) (*Account, error)
	// AllocateQuota allocates carbon quota to an enterprise.
	AllocateQuota(orgID uint64, quantityKg float64, periodStart, periodEnd time.Time, description string) error
	// UseQuota deducts quota usage from an enterprise account.
	UseQuota(orgID uint64, quantityKg float64, referenceID string) error
	// ListTransactions returns quota transactions for an enterprise.
	ListTransactions(orgID uint64, limit int) ([]QuotaTransaction, error)
	// ListCredits returns available carbon credits for trading.
	ListCredits(status string, limit int) ([]Credit, error)
	// CreateCredit lists a new carbon credit for sale.
	CreateCredit(sellerOrgID uint64, quantityKg, pricePerKg float64) (*Credit, error)
	// PurchaseCredit buys a carbon credit from another enterprise.
	PurchaseCredit(buyerOrgID, creditID uint64) (*Trade, error)
	// GenerateReport auto-generates a carbon footprint report for an enterprise.
	GenerateReport(orgID uint64, period string) (*FootprintReport, error)
	// ListReports returns footprint reports for an enterprise.
	ListReports(orgID uint64, limit int) ([]FootprintReport, error)
	// GetStats returns aggregated carbon stats for an enterprise.
	GetStats(orgID uint64) (*Stats, error)
}

type carbonAssetService struct {
	accounts      map[uint64]*Account
	transactions  map[uint64][]QuotaTransaction
	credits       map[uint64]*Credit
	trades        map[uint64]*Trade
	reports       map[uint64][]*FootprintReport
	nextTransactionID uint64
	nextCreditID     uint64
	nextTradeID      uint64
	nextReportID     uint64
}

// NewCarbonAssetService creates a new carbon asset service.
func NewCarbonAssetService() CarbonAssetService {
	return &carbonAssetService{
		accounts:   make(map[uint64]*Account),
		transactions: make(map[uint64][]QuotaTransaction),
		credits:    make(map[uint64]*Credit),
		trades:     make(map[uint64]*Trade),
		reports:    make(map[uint64][]*FootprintReport),
	}
}

func (s *carbonAssetService) GetOrCreateAccount(orgID uint64) (*Account, error) {
	if acc, ok := s.accounts[orgID]; ok {
		return acc, nil
	}

	acc := &Account{
		OrgID:            orgID,
		TotalQuotaKg:     0,
		UsedQuotaKg:      0,
		RemainingQuotaKg: 0,
		CreditBalanceKg:  0,
		TotalReductionKg: 0,
		QuotaPeriodStart: time.Now().Format("2006-01-02"),
		QuotaPeriodEnd:   time.Now().AddDate(1, 0, 0).Format("2006-01-02"),
		Status:           "ACTIVE",
	}
	s.accounts[orgID] = acc
	return acc, nil
}

func (s *carbonAssetService) AllocateQuota(orgID uint64, quantityKg float64, periodStart, periodEnd time.Time, description string) error {
	acc, err := s.GetOrCreateAccount(orgID)
	if err != nil {
		return err
	}

	acc.TotalQuotaKg += quantityKg
	acc.RemainingQuotaKg += quantityKg
	acc.QuotaPeriodStart = periodStart.Format("2006-01-02")
	acc.QuotaPeriodEnd = periodEnd.Format("2006-01-02")

	s.nextTransactionID++
	s.transactions[orgID] = append(s.transactions[orgID], QuotaTransaction{
		ID:            s.nextTransactionID,
		OrgID:         orgID,
		Type:          "ALLOCATION",
		QuantityKg:    quantityKg,
		BalanceBefore: acc.RemainingQuotaKg - quantityKg,
		BalanceAfter:  acc.RemainingQuotaKg,
		Description:   description,
		CreatedAt:     time.Now().Format(time.RFC3339),
	})

	return nil
}

func (s *carbonAssetService) UseQuota(orgID uint64, quantityKg float64, referenceID string) error {
	acc, err := s.GetOrCreateAccount(orgID)
	if err != nil {
		return err
	}

	if acc.RemainingQuotaKg < quantityKg {
		return fmt.Errorf("carbon_asset: insufficient quota, need %.2f, have %.2f", quantityKg, acc.RemainingQuotaKg)
	}

	balanceBefore := acc.RemainingQuotaKg
	acc.UsedQuotaKg += quantityKg
	acc.RemainingQuotaKg -= quantityKg

	s.nextTransactionID++
	s.transactions[orgID] = append(s.transactions[orgID], QuotaTransaction{
		ID:            s.nextTransactionID,
		OrgID:         orgID,
		Type:          "USAGE",
		QuantityKg:    quantityKg,
		BalanceBefore: balanceBefore,
		BalanceAfter:  acc.RemainingQuotaKg,
		Description:   referenceID,
		CreatedAt:     time.Now().Format(time.RFC3339),
	})

	return nil
}

func (s *carbonAssetService) ListTransactions(orgID uint64, limit int) ([]QuotaTransaction, error) {
	if limit <= 0 {
		limit = 50
	}
	txs := s.transactions[orgID]
	if len(txs) == 0 {
		return []QuotaTransaction{}, nil
	}
	if len(txs) > limit {
		txs = txs[len(txs)-limit:]
	}
	return txs, nil
}

func (s *carbonAssetService) ListCredits(status string, limit int) ([]Credit, error) {
	if limit <= 0 {
		limit = 20
	}
	result := make([]Credit, 0)
	for _, credit := range s.credits {
		if status != "" && credit.Status != status {
			continue
		}
		result = append(result, *credit)
		if len(result) >= limit {
			break
		}
	}
	return result, nil
}

func (s *carbonAssetService) CreateCredit(sellerOrgID uint64, quantityKg, pricePerKg float64) (*Credit, error) {
	s.nextCreditID++
	credit := &Credit{
		ID:          s.nextCreditID,
		SellerOrgID: sellerOrgID,
		QuantityKg:  quantityKg,
		PricePerKg:  pricePerKg,
		TotalPrice:  quantityKg * pricePerKg,
		Currency:    "CNY",
		Status:      "LISTED",
		CreatedAt:   time.Now().Format(time.RFC3339),
	}
	s.credits[credit.ID] = credit
	return credit, nil
}

func (s *carbonAssetService) PurchaseCredit(buyerOrgID, creditID uint64) (*Trade, error) {
	credit, ok := s.credits[creditID]
	if !ok {
		return nil, fmt.Errorf("carbon_asset: credit %d not found", creditID)
	}
	if credit.Status != "LISTED" {
		return nil, fmt.Errorf("carbon_asset: credit %d is not available", creditID)
	}

	// Get buyer account (for future balance tracking)
	_, buyerErr := s.GetOrCreateAccount(buyerOrgID)
	if buyerErr != nil {
		return nil, buyerErr
	}

	// Update credit status
	credit.Status = "TRADED"
	credit.BuyerOrgID = buyerOrgID

	// Add to seller's credit balance
	sellerAcc, err := s.GetOrCreateAccount(credit.SellerOrgID)
	if err != nil {
		return nil, err
	}
	sellerAcc.CreditBalanceKg += credit.QuantityKg

	// Record trade
	s.nextTradeID++
	trade := &Trade{
		ID:          s.nextTradeID,
		TradeNumber: fmt.Sprintf("TRD-%06d", s.nextTradeID),
		SellerOrgID: credit.SellerOrgID,
		BuyerOrgID:  buyerOrgID,
		CreditID:    creditID,
		QuantityKg:  credit.QuantityKg,
		PricePerKg:  credit.PricePerKg,
		TotalAmount: credit.TotalPrice,
		Currency:    "CNY",
		Status:      "COMPLETED",
		SettledAt:   time.Now().Format(time.RFC3339),
	}
	s.trades[trade.ID] = trade

	return trade, nil
}

func (s *carbonAssetService) GenerateReport(orgID uint64, period string) (*FootprintReport, error) {
	s.nextReportID++
	report := &FootprintReport{
		ID:             s.nextReportID,
		OrgID:          orgID,
		ReportPeriod:   period,
		TotalEmissionKg: 0,
		TotalReductionKg: 0,
		NetEmissionKg:  0,
		Boundary:       "CRADLE_TO_GATE",
		StandardVersion: "ISO 14067:2018",
		DataQuality:    "GOOD",
		Status:         "DRAFT",
		CreatedAt:      time.Now().Format(time.RFC3339),
	}

	if acc, ok := s.accounts[orgID]; ok {
		report.TotalReductionKg = acc.TotalReductionKg
		report.NetEmissionKg = report.TotalEmissionKg - report.TotalReductionKg
	}

	s.reports[orgID] = append(s.reports[orgID], report)
	return report, nil
}

func (s *carbonAssetService) ListReports(orgID uint64, limit int) ([]FootprintReport, error) {
	if limit <= 0 {
		limit = 10
	}
	reports := s.reports[orgID]
	if len(reports) == 0 {
		return []FootprintReport{}, nil
	}
	if len(reports) > limit {
		reports = reports[len(reports)-limit:]
	}
	result := make([]FootprintReport, len(reports))
	for i, r := range reports {
		result[i] = *r
	}
	return result, nil
}

func (s *carbonAssetService) GetStats(orgID uint64) (*Stats, error) {
	acc, err := s.GetOrCreateAccount(orgID)
	if err != nil {
		return nil, err
	}

	stats := &Stats{
		OrgID:              orgID,
		TotalQuotaKg:       acc.TotalQuotaKg,
		UsedQuotaKg:        acc.UsedQuotaKg,
		RemainingQuotaKg:   acc.RemainingQuotaKg,
		CreditBalanceKg:    acc.CreditBalanceKg,
		TotalReductionKg:   acc.TotalReductionKg,
		QuotaUtilizationRate: 0,
		QuotaStatus:        "NORMAL",
		TotalTrades:        0,
		TotalTradeVolumeKg: 0,
		TotalTradeAmount:   0,
	}

	if acc.TotalQuotaKg > 0 {
		stats.QuotaUtilizationRate = (acc.UsedQuotaKg / acc.TotalQuotaKg) * 100
	}

	if stats.QuotaUtilizationRate >= 90 {
		stats.QuotaStatus = "WARNING"
	}
	if stats.QuotaUtilizationRate >= 100 {
		stats.QuotaStatus = "EXCEEDED"
	}

	// Count trades
	tradeCount := 0
	for _, trade := range s.trades {
		if trade.SellerOrgID == orgID || trade.BuyerOrgID == orgID {
			tradeCount++
			stats.TotalTradeVolumeKg += trade.QuantityKg
			stats.TotalTradeAmount += trade.TotalAmount
		}
	}
	stats.TotalTrades = tradeCount

	// Get last report period
	if len(s.reports[orgID]) > 0 {
		stats.LastReportPeriod = s.reports[orgID][len(s.reports[orgID])-1].ReportPeriod
	}

	return stats, nil
}
