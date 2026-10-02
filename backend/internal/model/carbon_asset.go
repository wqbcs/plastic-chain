package model

import "time"

// EnterpriseCarbonAccount represents an enterprise's carbon asset account.
type EnterpriseCarbonAccount struct {
	ID                uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	OrgID             uint64    `gorm:"column:org_id;type:bigint unsigned;not null;uniqueIndex:uk_org_carbon_account" json:"org_id"`
	TotalQuotaKg      float64   `gorm:"column:total_quota_kg;type:decimal(12,2);not null;default:0" json:"total_quota_kg"`
	UsedQuotaKg       float64   `gorm:"column:used_quota_kg;type:decimal(12,2);not null;default:0" json:"used_quota_kg"`
	RemainingQuotaKg  float64   `gorm:"column:remaining_quota_kg;type:decimal(12,2);not null;default:0" json:"remaining_quota_kg"`
	CreditBalanceKg   float64   `gorm:"column:credit_balance_kg;type:decimal(12,2);not null;default:0" json:"credit_balance_kg"`
	TotalReductionKg  float64   `gorm:"column:total_reduction_kg;type:decimal(12,2);not null;default:0" json:"total_reduction_kg"`
	QuotaPeriodStart  time.Time `gorm:"column:quota_period_start;not null" json:"quota_period_start"`
	QuotaPeriodEnd    time.Time `gorm:"column:quota_period_end;not null" json:"quota_period_end"`
	Status            string    `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"` // ACTIVE/EXPIRED/CLOSED
	CreatedAt         time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (EnterpriseCarbonAccount) TableName() string { return "enterprise_carbon_accounts" }

// CarbonQuotaTransaction records quota allocation and usage for an enterprise.
type CarbonQuotaTransaction struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	OrgID        uint64    `gorm:"column:org_id;type:bigint unsigned;not null;index" json:"org_id"`
	Type         string    `gorm:"column:type;type:varchar(16);not null" json:"type"` // ALLOCATION/USAGE/TRADE_IN/TRADE_OUT
	QuantityKg   float64   `gorm:"column:quantity_kg;type:decimal(12,2);not null" json:"quantity_kg"`
	BalanceBefore float64  `gorm:"column:balance_before;type:decimal(12,2);not null" json:"balance_before"`
	BalanceAfter float64   `gorm:"column:balance_after;type:decimal(12,2);not null" json:"balance_after"`
	ReferenceID  string    `gorm:"column:reference_id;type:varchar(64);default:''" json:"reference_id"`
	Description  string    `gorm:"column:description;type:varchar(255);default:''" json:"description"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName pins the physical table name.
func (CarbonQuotaTransaction) TableName() string { return "carbon_quota_transactions" }

// CarbonCredit represents a carbon credit that can be traded.
type CarbonCredit struct {
	ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	SellerOrgID   uint64    `gorm:"column:seller_org_id;type:bigint unsigned;not null;index" json:"seller_org_id"`
	BuyerOrgID    uint64    `gorm:"column:buyer_org_id;type:bigint unsigned;index" json:"buyer_org_id"`
	QuantityKg    float64   `gorm:"column:quantity_kg;type:decimal(12,2);not null" json:"quantity_kg"`
	PricePerKg    float64   `gorm:"column:price_per_kg;type:decimal(10,4);not null;default:0" json:"price_per_kg"`
	TotalPrice    float64   `gorm:"column:total_price;type:decimal(10,2);not null;default:0" json:"total_price"`
	Currency      string    `gorm:"column:currency;type:varchar(3);default:'CNY'" json:"currency"`
	Status        string    `gorm:"column:status;type:varchar(16);not null;default:'LISTED'" json:"status"` // LISTED/TRADED/CANCELLED
	TransactionID string    `gorm:"column:transaction_id;type:varchar(64);default:''" json:"transaction_id"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (CarbonCredit) TableName() string { return "carbon_credits" }

// CarbonTrade represents a completed carbon credit transaction.
type CarbonTrade struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TradeNumber    string    `gorm:"column:trade_number;type:varchar(32);not null;uniqueIndex" json:"trade_number"`
	SellerOrgID    uint64    `gorm:"column:seller_org_id;type:bigint unsigned;not null;index" json:"seller_org_id"`
	BuyerOrgID     uint64    `gorm:"column:buyer_org_id;type:bigint unsigned;not null;index" json:"buyer_org_id"`
	CreditID       uint64    `gorm:"column:credit_id;type:bigint unsigned;not null" json:"credit_id"`
	QuantityKg     float64   `gorm:"column:quantity_kg;type:decimal(12,2);not null" json:"quantity_kg"`
	PricePerKg     float64   `gorm:"column:price_per_kg;type:decimal(10,4);not null" json:"price_per_kg"`
	TotalAmount    float64   `gorm:"column:total_amount;type:decimal(10,2);not null" json:"total_amount"`
	Currency       string    `gorm:"column:currency;type:varchar(3);default:'CNY'" json:"currency"`
	Status         string    `gorm:"column:status;type:varchar(16);not null;default:'COMPLETED'" json:"status"`
	SettledAt      time.Time `gorm:"column:settled_at;not null" json:"settled_at"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName pins the physical table name.
func (CarbonTrade) TableName() string { return "carbon_trades" }

// CarbonFootprintReport is an auto-generated carbon footprint report for an enterprise.
type CarbonFootprintReport struct {
	ID              uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	OrgID           uint64    `gorm:"column:org_id;type:bigint unsigned;not null;index" json:"org_id"`
	ReportPeriod    string    `gorm:"column:report_period;type:varchar(7);not null" json:"report_period"` // YYYY-MM
	TotalEmissionKg float64   `gorm:"column:total_emission_kg;type:decimal(12,2);not null;default:0" json:"total_emission_kg"`
	TotalReductionKg float64  `gorm:"column:total_reduction_kg;type:decimal(12,2);not null;default:0" json:"total_reduction_kg"`
	NetEmissionKg   float64   `gorm:"column:net_emission_kg;type:decimal(12,2);not null;default:0" json:"net_emission_kg"`
	Boundary        string    `gorm:"column:boundary;type:varchar(32);default:''" json:"boundary"`
	StandardVersion string    `gorm:"column:standard_version;type:varchar(32);default:''" json:"standard_version"`
	DataQuality     string    `gorm:"column:data_quality;type:varchar(16);default:''" json:"data_quality"`
	UncertaintyNote string    `gorm:"column:uncertainty_note;type:text" json:"uncertainty_note"`
	Status          string    `gorm:"column:status;type:varchar(16);not null;default:'DRAFT'" json:"status"` // DRAFT/VERIFIED/PUBLISHED
	FileURL         string    `gorm:"column:file_url;type:varchar(255);default:''" json:"file_url"`
	CreatedAt       time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (CarbonFootprintReport) TableName() string { return "carbon_footprint_reports" }

// EnterpriseCarbonStats holds aggregated carbon statistics for an enterprise.
type EnterpriseCarbonStats struct {
	OrgID                  uint64    `json:"org_id"`
	TotalQuotaKg           float64   `json:"total_quota_kg"`
	UsedQuotaKg            float64   `json:"used_quota_kg"`
	RemainingQuotaKg       float64   `json:"remaining_quota_kg"`
	CreditBalanceKg        float64   `json:"credit_balance_kg"`
	TotalReductionKg       float64   `json:"total_reduction_kg"`
	QuotaUtilizationRate   float64   `json:"quota_utilization_rate"` // percentage
	QuotaStatus            string    `json:"quota_status"`           // NORMAL/WARNING/EXCEEDED
	LastReportPeriod       string    `json:"last_report_period"`
	TotalTrades            int       `json:"total_trades"`
	TotalTradeVolumeKg     float64   `json:"total_trade_volume_kg"`
	TotalTradeAmount       float64   `json:"total_trade_amount"`
}
