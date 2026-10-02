package marketplace

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// MarketService manages the carbon credit trading marketplace.
type MarketService interface {
	// Order management
	CreateOrder(req CreateOrderRequest) (*TradeOrder, error)
	ListOrders(filters OrderFilters) ([]TradeOrder, error)
	GetOrder(orderID uint64) (*TradeOrder, error)
	CancelOrder(orderID, actorOrgID uint64, isMaker bool) error
	ModifyOrder(orderID, actorOrgID uint64, req ModifyOrderRequest) (*TradeOrder, error)

	// Trade execution
	FillOrder(req FillOrderRequest) (*TradeExecution, error)
	GetTrade(executionNo string) (*TradeExecution, error)
	ListTrades(filters TradeFilters) ([]TradeExecution, error)

	// Price discovery
	GetPriceDiscovery() *PriceDiscovery
	GetPriceHistory(limit int) ([]PricePoint, error)

	// Fee management
	GetFeeStructure() *FeeStructure
	CalculateTradeFee(amount float64, isMaker bool) float64

	// Token management
	MintToken(req MintTokenRequest) (*CreditToken, error)
	GetToken(tokenID string) (*CreditToken, error)
	ListTokens(filters TokenFilters) ([]CreditToken, error)

	// Audit
	GetAuditLogs(filters AuditFilters) ([]AuditLog, error)
}

// CreateOrderRequest represents the input for creating an order.
type CreateOrderRequest struct {
	TokenID       string      `json:"token_id"`
	OrderType     OrderType   `json:"order_type"`
	QuantityKg    float64     `json:"quantity_kg"`
	PricePerKg    float64     `json:"price_per_kg"`
	MinQuantityKg float64     `json:"min_quantity_kg,omitempty"`
	ExpiresAt     time.Time   `json:"expires_at,omitempty"`
}

// ModifyOrderRequest represents the input for modifying an order.
type ModifyOrderRequest struct {
	PricePerKg float64 `json:"price_per_kg,omitempty"`
	QuantityKg float64 `json:"quantity_kg,omitempty"`
	ExpiresAt  time.Time `json:"expires_at,omitempty"`
}

// FillOrderRequest represents the input for filling an order.
type FillOrderRequest struct {
	OrderID    uint64  `json:"order_id"`
	BuyerOrgID uint64  `json:"buyer_org_id"`
	QuantityKg float64 `json:"quantity_kg"`
}

// OrderFilters represents query parameters for listing orders.
type OrderFilters struct {
	TokenID     string `json:"token_id"`
	SellerOrgID uint64 `json:"seller_org_id"`
	OrderType   string `json:"order_type"`
	Status      string `json:"status"`
	MinPrice    float64 `json:"min_price"`
	MaxPrice    float64 `json:"max_price"`
	Limit       int    `json:"limit"`
	Offset      int    `json:"offset"`
}

// TradeFilters represents query parameters for listing trades.
type TradeFilters struct {
	TokenID     string `json:"token_id"`
	SellerOrgID uint64 `json:"seller_org_id"`
	BuyerOrgID  uint64 `json:"buyer_org_id"`
	Status      string `json:"status"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
	Limit       int       `json:"limit"`
	Offset      int       `json:"offset"`
}

// TokenFilters represents query parameters for listing tokens.
type TokenFilters struct {
	TokenID    string `json:"token_id"`
	OwnerOrgID uint64 `json:"owner_org_id"`
	Status     string `json:"status"`
	ProjectType string `json:"project_type"`
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
}

// AuditFilters represents query parameters for listing audit logs.
type AuditFilters struct {
	ActorOrgID uint64 `json:"actor_org_id"`
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	StartDate  time.Time `json:"start_date"`
	EndDate    time.Time `json:"end_date"`
	Limit      int       `json:"limit"`
	Offset     int       `json:"offset"`
}

// PricePoint represents a historical price data point.
type PricePoint struct {
	Timestamp time.Time `json:"timestamp"`
	Price     float64   `json:"price"`
	Volume    float64   `json:"volume"`
}

// MarketService implementation.
type marketService struct {
	mu           sync.RWMutex
	orders       map[uint64]*TradeOrder
	tokens       map[string]*CreditToken
	executions   map[uint64]*TradeExecution
	auditLogs    []AuditLog
	feeStructure FeeStructure
	nextOrderID  uint64
	nextExecID   uint64
	priceHistory []PricePoint
}

// NewMarketService creates a new market service.
func NewMarketService() MarketService {
	return &marketService{
		orders: make(map[uint64]*TradeOrder),
		tokens: make(map[string]*CreditToken),
		executions: make(map[uint64]*TradeExecution),
		feeStructure: FeeStructure{
			MakerFeeRate:  0.01, // 1%
			TakerFeeRate:  0.02, // 2%
			VolDiscount:   1000, // 1000kg discount threshold
			MinFeeYuan:    0.5,
			MaxFeeYuan:    100,
		},
	}
}

// CreateOrder creates a new trade order.
func (s *marketService) CreateOrder(req CreateOrderRequest) (*TradeOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.TokenID == "" {
		return nil, fmt.Errorf("marketplace: token_id is required")
	}
	if req.QuantityKg <= 0 {
		return nil, fmt.Errorf("marketplace: quantity must be positive")
	}
	if req.PricePerKg <= 0 {
		return nil, fmt.Errorf("marketplace: price must be positive")
	}

	token, ok := s.tokens[req.TokenID]
	if !ok {
		return nil, fmt.Errorf("marketplace: token %s not found", req.TokenID)
	}
	if token.Status != "LISTED" {
		return nil, fmt.Errorf("marketplace: token %s is not available", req.TokenID)
	}
	if token.QuantityKg < req.QuantityKg {
		return nil, fmt.Errorf("marketplace: insufficient token quantity")
	}

	s.nextOrderID++
	order := &TradeOrder{
		ID:           s.nextOrderID,
		TokenID:      req.TokenID,
		SellerOrgID:  token.OwnerOrgID,
		OrderType:    req.OrderType,
		QuantityKg:   req.QuantityKg,
		PricePerKg:   req.PricePerKg,
		MinQuantityKg: req.MinQuantityKg,
		Currency:     token.Currency,
		Status:       "ACTIVE",
		ExpiresAt:    req.ExpiresAt,
		CreatedAt:    time.Now(),
	}
	s.orders[order.ID] = order

	s.auditLog(order.SellerOrgID, "CREATE_ORDER", order.ID, "ORDER",
		fmt.Sprintf("Created %s order for %.2f kg at %.4f CNY/kg", req.OrderType, req.QuantityKg, req.PricePerKg))

	return order, nil
}

// ListOrders returns orders matching filters.
func (s *marketService) ListOrders(filters OrderFilters) ([]TradeOrder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]TradeOrder, 0)
	for _, order := range s.orders {
		if filters.TokenID != "" && order.TokenID != filters.TokenID {
			continue
		}
		if filters.SellerOrgID != 0 && order.SellerOrgID != filters.SellerOrgID {
			continue
		}
		if filters.OrderType != "" && string(order.OrderType) != filters.OrderType {
			continue
		}
		if filters.Status != "" && order.Status != filters.Status {
			continue
		}
		if filters.MinPrice > 0 && order.PricePerKg < filters.MinPrice {
			continue
		}
		if filters.MaxPrice > 0 && order.PricePerKg > filters.MaxPrice {
			continue
		}
		result = append(result, *order)
	}

	// Sort by price ascending
	sort.Slice(result, func(i, j int) bool {
		return result[i].PricePerKg < result[j].PricePerKg
	})

	// Apply pagination
	if filters.Limit > 0 {
		start := filters.Offset
		if start > len(result) {
			start = len(result)
		}
		end := start + filters.Limit
		if end > len(result) {
			end = len(result)
		}
		result = result[start:end]
	}

	return result, nil
}

// GetOrder returns a single order.
func (s *marketService) GetOrder(orderID uint64) (*TradeOrder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	order, ok := s.orders[orderID]
	if !ok {
		return nil, fmt.Errorf("marketplace: order %d not found", orderID)
	}
	return order, nil
}

// CancelOrder cancels an active order.
func (s *marketService) CancelOrder(orderID, actorOrgID uint64, isMaker bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	order, ok := s.orders[orderID]
	if !ok {
		return fmt.Errorf("marketplace: order %d not found", orderID)
	}
	if order.Status != "ACTIVE" {
		return fmt.Errorf("marketplace: order %d is not active", orderID)
	}
	if order.SellerOrgID != actorOrgID {
		return fmt.Errorf("marketplace: unauthorized to cancel order %d", orderID)
	}

	order.Status = "CANCELLED"
	s.auditLog(actorOrgID, "CANCEL_ORDER", orderID, "ORDER", "Order cancelled by seller")
	return nil
}

// ModifyOrder modifies an active order.
func (s *marketService) ModifyOrder(orderID, actorOrgID uint64, req ModifyOrderRequest) (*TradeOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	order, ok := s.orders[orderID]
	if !ok {
		return nil, fmt.Errorf("marketplace: order %d not found", orderID)
	}
	if order.Status != "ACTIVE" {
		return nil, fmt.Errorf("marketplace: order %d is not active", orderID)
	}
	if order.SellerOrgID != actorOrgID {
		return nil, fmt.Errorf("marketplace: unauthorized to modify order %d", orderID)
	}

	if req.PricePerKg > 0 {
		order.PricePerKg = req.PricePerKg
	}
	if req.QuantityKg > 0 {
		order.QuantityKg = req.QuantityKg
	}
	if !req.ExpiresAt.IsZero() {
		order.ExpiresAt = req.ExpiresAt
	}

	s.auditLog(actorOrgID, "MODIFY_ORDER", orderID, "ORDER", "Order modified")
	return order, nil
}

// FillOrder executes a trade by filling an order.
func (s *marketService) FillOrder(req FillOrderRequest) (*TradeExecution, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	order, ok := s.orders[req.OrderID]
	if !ok {
		return nil, fmt.Errorf("marketplace: order %d not found", req.OrderID)
	}
	if order.Status != "ACTIVE" {
		return nil, fmt.Errorf("marketplace: order %d is not active", req.OrderID)
	}
	if IsOrderExpired(*order) {
		order.Status = "EXPIRED"
		return nil, fmt.Errorf("marketplace: order %d has expired", req.OrderID)
	}

	// Validate quantity
	fillQty := req.QuantityKg
	if fillQty > order.QuantityKg {
		fillQty = order.QuantityKg
	}
	if fillQty <= 0 {
		return nil, fmt.Errorf("marketplace: invalid fill quantity")
	}

	// Calculate fees
	totalAmount := fillQty * order.PricePerKg
	platformFee := CalculateFee(totalAmount, s.feeStructure, false)
	netAmount := totalAmount - platformFee

	// Create execution
	s.nextExecID++
	execution := &TradeExecution{
		ID:          s.nextExecID,
		ExecutionNo: GenerateExecutionNo(),
		OrderId:     req.OrderID,
		TokenID:     order.TokenID,
		SellerOrgID: order.SellerOrgID,
		BuyerOrgID:  req.BuyerOrgID,
		QuantityKg:  fillQty,
		PricePerKg:  order.PricePerKg,
		PlatformFee: platformFee,
		NetAmount:   netAmount,
		Currency:    order.Currency,
		Status:      "SETTLED",
		SettledAt:   time.Now(),
		CreatedAt:   time.Now(),
	}

	// Update order status
	if fillQty >= order.QuantityKg {
		order.Status = "FILLED"
	} else {
		order.Status = "PARTIALLY_FILLED"
		order.QuantityKg -= fillQty
	}

	// Update token
	token, ok := s.tokens[order.TokenID]
	if ok {
		token.QuantityKg -= fillQty
		if token.QuantityKg <= 0 {
			token.Status = "TRADED"
		}
		token.UpdatedAt = time.Now()
	}

	// Record execution
	s.executions[execution.ID] = execution

	// Update price history
	s.priceHistory = append(s.priceHistory, PricePoint{
		Timestamp: time.Now(),
		Price:     order.PricePerKg,
		Volume:    fillQty,
	})

	// Keep only last 10000 price points
	if len(s.priceHistory) > 10000 {
		s.priceHistory = s.priceHistory[len(s.priceHistory)-10000:]
	}

	s.auditLog(req.BuyerOrgID, "FILL_ORDER", req.OrderID, "ORDER",
		fmt.Sprintf("Filled %.2f kg at %.4f CNY/kg", fillQty, order.PricePerKg))

	return execution, nil
}

// GetTrade returns a trade execution by execution number.
func (s *marketService) GetTrade(executionNo string) (*TradeExecution, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, exec := range s.executions {
		if exec.ExecutionNo == executionNo {
			return exec, nil
		}
	}
	return nil, fmt.Errorf("marketplace: trade %s not found", executionNo)
}

// ListTrades returns trades matching filters.
func (s *marketService) ListTrades(filters TradeFilters) ([]TradeExecution, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]TradeExecution, 0)
	for _, exec := range s.executions {
		if filters.TokenID != "" && exec.TokenID != filters.TokenID {
			continue
		}
		if filters.SellerOrgID != 0 && exec.SellerOrgID != filters.SellerOrgID {
			continue
		}
		if filters.BuyerOrgID != 0 && exec.BuyerOrgID != filters.BuyerOrgID {
			continue
		}
		if filters.Status != "" && exec.Status != filters.Status {
			continue
		}
		if !filters.StartDate.IsZero() && exec.CreatedAt.Before(filters.StartDate) {
			continue
		}
		if !filters.EndDate.IsZero() && exec.CreatedAt.After(filters.EndDate) {
			continue
		}
		result = append(result, *exec)
	}

	// Sort by creation time descending
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	// Apply pagination
	if filters.Limit > 0 {
		start := filters.Offset
		if start > len(result) {
			start = len(result)
		}
		end := start + filters.Limit
		if end > len(result) {
			end = len(result)
		}
		result = result[start:end]
	}

	return result, nil
}

// GetPriceDiscovery returns current market price statistics.
func (s *marketService) GetPriceDiscovery() *PriceDiscovery {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Calculate statistics from recent trades
	lastPrice := 0.0
	totalPrice := 0.0
	highPrice := 0.0
	lowPrice := 1e18
	totalVolume := 0.0
	totalTrades := 0
	activeOrders := 0

	for _, exec := range s.executions {
		if exec.Status == "SETTLED" {
			totalPrice += exec.PricePerKg
			totalVolume += exec.QuantityKg
			totalTrades++
			if exec.PricePerKg > highPrice {
				highPrice = exec.PricePerKg
			}
			if exec.PricePerKg < lowPrice {
				lowPrice = exec.PricePerKg
			}
			lastPrice = exec.PricePerKg
		}
	}
	for _, order := range s.orders {
		if order.Status == "ACTIVE" {
			activeOrders++
		}
	}

	// Calculate 24h price change
	priceChange24h := 0.0
	if totalTrades > 0 {
		oneDayAgo := time.Now().Add(-24 * time.Hour)
		var recentTotal, recentCount float64
		for _, exec := range s.executions {
			if exec.Status == "SETTLED" && exec.CreatedAt.After(oneDayAgo) {
				recentTotal += exec.PricePerKg
				recentCount++
			}
		}
		if recentCount > 0 {
			recentAvg := recentTotal / recentCount
			if lastPrice > 0 {
				priceChange24h = ((recentAvg - lastPrice) / lastPrice) * 100
			}
		}
	}

	// Calculate volatility (standard deviation)
	volatility := 0.0
	if totalTrades > 1 {
		mean := totalPrice / float64(totalTrades)
		var sumSqDiff float64
		for _, exec := range s.executions {
			if exec.Status == "SETTLED" {
				diff := exec.PricePerKg - mean
				sumSqDiff += diff * diff
			}
		}
		volatility = (sumSqDiff / float64(totalTrades)) * 0.5
	}

	return &PriceDiscovery{
		LastTradePrice: lastPrice,
		AveragePrice:   totalPrice / float64(totalTrades),
		HighPrice:      highPrice,
		LowPrice:       lowPrice,
		TotalVolumeKg:  totalVolume,
		TotalTrades:    totalTrades,
		ActiveOrders:   activeOrders,
		PriceChange24h: priceChange24h,
		Volatility:     volatility,
		UpdatedAt:      time.Now(),
	}
}

// GetPriceHistory returns historical price data.
func (s *marketService) GetPriceHistory(limit int) ([]PricePoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 {
		limit = 100
	}
	if limit > len(s.priceHistory) {
		limit = len(s.priceHistory)
	}

	result := make([]PricePoint, limit)
	copy(result, s.priceHistory[len(s.priceHistory)-limit:])
	return result, nil
}

// GetFeeStructure returns the current fee structure.
func (s *marketService) GetFeeStructure() *FeeStructure {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// Return a copy to prevent external modification
	fs := s.feeStructure
	return &fs
}

// CalculateTradeFee computes the platform fee.
func (s *marketService) CalculateTradeFee(amount float64, isMaker bool) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return CalculateFee(amount, s.feeStructure, isMaker)
}

// MintToken creates a new carbon credit token.
func (s *marketService) MintToken(req MintTokenRequest) (*CreditToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.OwnerOrgID == 0 {
		return nil, fmt.Errorf("marketplace: owner_org_id is required")
	}
	if req.QuantityKg <= 0 {
		return nil, fmt.Errorf("marketplace: quantity must be positive")
	}

	tokenID := GenerateTokenID(req.OwnerOrgID, uint64(req.QuantityKg), req.Metadata)

	// Check for duplicate
	if _, exists := s.tokens[tokenID]; exists {
		return nil, fmt.Errorf("marketplace: token already exists")
	}

	token := &CreditToken{
		TokenID:    tokenID,
		TokenStd:   req.TokenStandard,
		OwnerOrgID: req.OwnerOrgID,
		QuantityKg: req.QuantityKg,
		PricePerKg: 0,
		Currency:   "CNY",
		Metadata:   req.Metadata,
		Status:     "LISTED",
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	s.tokens[tokenID] = token

	s.auditLog(req.OwnerOrgID, "MINT_TOKEN", 0, "TOKEN",
		fmt.Sprintf("Minted token %s for %.2f kg", tokenID, req.QuantityKg))

	return token, nil
}

// GetToken returns a token by ID.
func (s *marketService) GetToken(tokenID string) (*CreditToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	token, ok := s.tokens[tokenID]
	if !ok {
		return nil, fmt.Errorf("marketplace: token %s not found", tokenID)
	}
	return token, nil
}

// ListTokens returns tokens matching filters.
func (s *marketService) ListTokens(filters TokenFilters) ([]CreditToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]CreditToken, 0)
	for _, token := range s.tokens {
		if filters.TokenID != "" && token.TokenID != filters.TokenID {
			continue
		}
		if filters.OwnerOrgID != 0 && token.OwnerOrgID != filters.OwnerOrgID {
			continue
		}
		if filters.Status != "" && token.Status != filters.Status {
			continue
		}
		if filters.ProjectType != "" && !strings.EqualFold(token.Metadata.ProjectType, filters.ProjectType) {
			continue
		}
		result = append(result, *token)
	}

	if filters.Limit > 0 {
		start := filters.Offset
		if start > len(result) {
			start = len(result)
		}
		end := start + filters.Limit
		if end > len(result) {
			end = len(result)
		}
		result = result[start:end]
	}

	return result, nil
}

// GetAuditLogs returns audit logs matching filters.
func (s *marketService) GetAuditLogs(filters AuditFilters) ([]AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]AuditLog, 0)
	for _, log := range s.auditLogs {
		if filters.ActorOrgID != 0 && log.ActorOrgID != filters.ActorOrgID {
			continue
		}
		if filters.Action != "" && log.Action != filters.Action {
			continue
		}
		if filters.TargetType != "" && log.TargetType != filters.TargetType {
			continue
		}
		if !filters.StartDate.IsZero() && log.Timestamp.Before(filters.StartDate) {
			continue
		}
		if !filters.EndDate.IsZero() && log.Timestamp.After(filters.EndDate) {
			continue
		}
		result = append(result, log)
	}

	// Sort by timestamp descending
	sort.Slice(result, func(i, j int) bool {
		return result[i].Timestamp.After(result[j].Timestamp)
	})

	// Apply pagination
	if filters.Limit > 0 {
		start := filters.Offset
		if start > len(result) {
			start = len(result)
		}
		end := start + filters.Limit
		if end > len(result) {
			end = len(result)
		}
		result = result[start:end]
	}

	return result, nil
}

// auditLog adds an audit entry.
func (s *marketService) auditLog(actorOrgID uint64, action string, targetID uint64, targetType string, details string) {
	s.auditLogs = append(s.auditLogs, AuditLog{
		ID:         uint64(len(s.auditLogs)) + 1,
		Timestamp:  time.Now(),
		Action:     action,
		ActorOrgID: actorOrgID,
		ActorType:  determineActorType(action),
		TargetID:   targetID,
		TargetType: targetType,
		Details:    details,
	})
}

// determineActorType infers actor type from action.
func determineActorType(action string) string {
	switch action {
	case "CREATE_ORDER", "MODIFY_ORDER", "CANCEL_ORDER":
		return "SELLER"
	case "FILL_ORDER":
		return "BUYER"
	case "MINT_TOKEN":
		return "SELLER"
	default:
		return "PLATFORM"
	}
}

// MintTokenRequest represents the input for minting a token.
type MintTokenRequest struct {
	OwnerOrgID  uint64         `json:"owner_org_id"`
	TokenStandard TokenStandard `json:"token_standard"`
	QuantityKg  float64        `json:"quantity_kg"`
	PricePerKg  float64        `json:"price_per_kg"`
	Metadata    TokenMetadata  `json:"metadata"`
}
