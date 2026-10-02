package marketplace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// TokenStandard represents the NFT standard for carbon credit serialization.
// Follows ERC-1155 semi-fungible token model for batch trading.
type TokenStandard string

const (
	TokenStandardERC1155 TokenStandard = "ERC1155"
	TokenStandardGS1     TokenStandard = "GS1"
)

// CreditToken represents a carbon credit token with NFT metadata.
type CreditToken struct {
	TokenID     string         `json:"token_id"`
	TokenStd    TokenStandard  `json:"token_standard"`
	OwnerOrgID  uint64         `json:"owner_org_id"`
	QuantityKg  float64        `json:"quantity_kg"`
	PricePerKg  float64        `json:"price_per_kg"`
	Currency    string         `json:"currency"`
	Metadata    TokenMetadata  `json:"metadata"`
	Status      string         `json:"status"` // LISTED/TRADED/CANCELLED/EXPIRED
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// TokenMetadata contains the provenance and certification details.
type TokenMetadata struct {
	ProjectID     string    `json:"project_id"`
	ProjectType   string    `json:"project_type"` // FORESTRY/WIND/SOLAR/RECYCLING
	VintageYear   int       `json:"vintage_year"`
	Certification string    `json:"certification"` // VCS/GS/Verra
	Location      string    `json:"location"`
	Methodology   string    `json:"methodology"`
	VerificationURL string  `json:"verification_url"`
}

// OrderType represents the type of trading order.
type OrderType string

const (
	OrderTypeLimit OrderType = "LIMIT"
	OrderTypeMarket OrderType = "MARKET"
	OrderTypeAuction OrderType = "AUCTION"
)

// TradeOrder represents an active order in the marketplace.
type TradeOrder struct {
	ID           uint64      `json:"id"`
	TokenID      string      `json:"token_id"`
	SellerOrgID  uint64      `json:"seller_org_id"`
	OrderType    OrderType   `json:"order_type"`
	QuantityKg   float64     `json:"quantity_kg"`
	PricePerKg   float64     `json:"price_per_kg"`
	MinQuantityKg float64    `json:"min_quantity_kg"` // For partial fills
	Currency     string      `json:"currency"`
	Status       string      `json:"status"` // ACTIVE/FILLED/PARTIALLY_FILLED/CANCELLED
	ExpiresAt    time.Time   `json:"expires_at"`
	CreatedAt    time.Time   `json:"created_at"`
}

// TradeExecution records a completed trade.
type TradeExecution struct {
	ID            uint64      `json:"id"`
	ExecutionNo   string      `json:"execution_no"`
	OrderId       uint64      `json:"order_id"`
	TokenID       string      `json:"token_id"`
	SellerOrgID   uint64      `json:"seller_org_id"`
	BuyerOrgID    uint64      `json:"buyer_org_id"`
	QuantityKg    float64     `json:"quantity_kg"`
	PricePerKg    float64     `json:"price_per_kg"`
	PlatformFee   float64     `json:"platform_fee"`
	NetAmount     float64     `json:"net_amount"`
	Currency      string      `json:"currency"`
	Status        string      `json:"status"` // PENDING/SETTLED/FAILED
	SettledAt     time.Time   `json:"settled_at"`
	CreatedAt     time.Time   `json:"created_at"`
}

// AuditLog records compliance audit entries.
type AuditLog struct {
	ID          uint64    `json:"id"`
	Timestamp   time.Time `json:"timestamp"`
	Action      string    `json:"action"` // CREATE_ORDER/FILL_ORDER/CANCEL_ORDER/TRANSFER
	ActorOrgID  uint64    `json:"actor_org_id"`
	ActorType   string    `json:"actor_type"` // BUYER/SELLER/PLATFORM
	TargetID    uint64    `json:"target_id"`
	TargetType  string    `json:"target_type"` // ORDER/TOKEN/TRADE
	Details     string    `json:"details"`
	IPAddress   string    `json:"ip_address,omitempty"`
	UserAgent   string    `json:"user_agent,omitempty"`
}

// FeeStructure defines the platform fee configuration.
type FeeStructure struct {
	MakerFeeRate  float64 `json:"maker_fee_rate"`  // Percentage (e.g., 0.02 for 2%)
	TakerFeeRate  float64 `json:"taker_fee_rate"`  // Percentage
	VolDiscount   float64 `json:"vol_discount"`    // Volume-based discount threshold
	MinFeeYuan    float64 `json:"min_fee_yuan"`    // Minimum fee per trade
	MaxFeeYuan    float64 `json:"max_fee_yuan"`    // Maximum fee per trade
}

// PriceDiscovery provides market price analysis.
type PriceDiscovery struct {
	LastTradePrice float64   `json:"last_trade_price"`
	AveragePrice   float64   `json:"average_price"`
	HighPrice      float64   `json:"high_price"`
	LowPrice       float64   `json:"low_price"`
	TotalVolumeKg  float64   `json:"total_volume_kg"`
	TotalTrades    int       `json:"total_trades"`
	ActiveOrders   int       `json:"active_orders"`
	PriceChange24h float64   `json:"price_change_24h"` // Percentage
	Volatility     float64   `json:"volatility"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// GenerateTokenID creates a unique token ID using hash of metadata.
func GenerateTokenID(ownerOrgID, quantityKg uint64, metadata TokenMetadata) string {
	hash := sha256.New()
	hash.Write([]byte(fmt.Sprintf("%d-%d-%s-%s-%d", ownerOrgID, quantityKg, metadata.ProjectID, metadata.ProjectType, metadata.VintageYear)))
	return hex.EncodeToString(hash.Sum(nil))[:16]
}

// GenerateExecutionNo creates a unique execution number.
func GenerateExecutionNo() string {
	return fmt.Sprintf("EXC-%s-%d", time.Now().Format("20060102"), time.Now().UnixNano())
}

// CalculateFee computes the platform fee for a trade.
func CalculateFee(amount float64, fee FeeStructure, isMaker bool) float64 {
	rate := fee.TakerFeeRate
	if isMaker {
		rate = fee.MakerFeeRate
	}
	feeAmount := amount * rate
	if feeAmount < fee.MinFeeYuan {
		feeAmount = fee.MinFeeYuan
	}
	if feeAmount > fee.MaxFeeYuan {
		feeAmount = fee.MaxFeeYuan
	}
	return feeAmount
}

// IsOrderExpired checks if an order has expired.
func IsOrderExpired(order TradeOrder) bool {
	return !order.ExpiresAt.IsZero() && time.Now().After(order.ExpiresAt)
}

// TokenMetadataHash returns a hash of the token metadata for integrity verification.
func TokenMetadataHash(m TokenMetadata) string {
	data := fmt.Sprintf("%s-%s-%d-%s-%s-%s",
		m.ProjectID, m.ProjectType, m.VintageYear, m.Certification, m.Location, m.Methodology)
	hash := sha256.New()
	hash.Write([]byte(data))
	return hex.EncodeToString(hash.Sum(nil))
}
