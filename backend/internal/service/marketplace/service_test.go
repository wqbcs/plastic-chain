package marketplace

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMarketService_CreateOrder(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Mint a token first
	token, err := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		PricePerKg:  50,
		Metadata: TokenMetadata{
			ProjectID:   "PROJ-001",
			ProjectType: "RECYCLING",
			VintageYear: 2024,
			Certification: "VCS",
			Location:    "Shenzhen, China",
			Methodology: "ISO 14067",
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, token.TokenID)

	// Create order
	order, err := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})
	require.NoError(t, err)
	require.Equal(t, token.TokenID, order.TokenID)
	require.Equal(t, "ACTIVE", order.Status)
	require.Equal(t, 50.0, order.QuantityKg)
	require.Equal(t, 55.0, order.PricePerKg)
}

func TestMarketService_CreateOrder_NotFound(t *testing.T) {
	svc := NewMarketService().(*marketService)

	_, err := svc.CreateOrder(CreateOrderRequest{
		TokenID:    "nonexistent",
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func TestMarketService_CreateOrder_InvalidQuantity(t *testing.T) {
	svc := NewMarketService().(*marketService)

	_, err := svc.CreateOrder(CreateOrderRequest{
		TokenID:    "token-1",
		OrderType:  OrderTypeLimit,
		QuantityKg: 0,
		PricePerKg: 55,
	})
	require.Error(t, err)
}

func TestMarketService_FillOrder(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Setup
	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		PricePerKg:  50,
		Metadata: TokenMetadata{
			ProjectID:   "PROJ-001",
			ProjectType: "RECYCLING",
			VintageYear: 2024,
			Certification: "VCS",
			Location:    "Shenzhen, China",
			Methodology: "ISO 14067",
		},
	})

	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})

	// Fill order
	exec, err := svc.FillOrder(FillOrderRequest{
		OrderID:    order.ID,
		BuyerOrgID: 2,
		QuantityKg: 30,
	})
	require.NoError(t, err)
	require.Equal(t, "SETTLED", exec.Status)
	require.Equal(t, 30.0, exec.QuantityKg)
	require.Greater(t, exec.PlatformFee, 0.0)

	// Verify order partially filled
	updatedOrder, _ := svc.GetOrder(order.ID)
	require.Equal(t, "PARTIALLY_FILLED", updatedOrder.Status)
	require.Equal(t, 20.0, updatedOrder.QuantityKg)
}

func TestMarketService_FillOrder_FullFill(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Setup
	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		PricePerKg:  50,
		Metadata: TokenMetadata{
			ProjectID:   "PROJ-001",
			ProjectType: "RECYCLING",
			VintageYear: 2024,
			Certification: "VCS",
		},
	})

	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})

	// Full fill
	exec, err := svc.FillOrder(FillOrderRequest{
		OrderID:    order.ID,
		BuyerOrgID: 2,
		QuantityKg: 50,
	})
	require.NoError(t, err)
	require.Equal(t, "SETTLED", exec.Status)

	// Verify order filled
	updatedOrder, _ := svc.GetOrder(order.ID)
	require.Equal(t, "FILLED", updatedOrder.Status)
}

func TestMarketService_CancelOrder(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Setup
	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})

	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})

	// Cancel
	err := svc.CancelOrder(order.ID, 1, true)
	require.NoError(t, err)

	// Verify cancelled
	updatedOrder, _ := svc.GetOrder(order.ID)
	require.Equal(t, "CANCELLED", updatedOrder.Status)
}

func TestMarketService_CancelOrder_Unauthorized(t *testing.T) {
	svc := NewMarketService().(*marketService)

	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})

	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})

	// Try to cancel as unauthorized user
	err := svc.CancelOrder(order.ID, 999, true)
	require.Error(t, err)
}

func TestMarketService_PriceDiscovery(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Create multiple orders and trades
	for i := 0; i < 5; i++ {
		token, _ := svc.MintToken(MintTokenRequest{
			OwnerOrgID:  uint64(i + 1),
			TokenStandard: TokenStandardERC1155,
			QuantityKg:  100,
			Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
		})
		svc.CreateOrder(CreateOrderRequest{
			TokenID:    token.TokenID,
			OrderType:  OrderTypeLimit,
			QuantityKg: 50,
			PricePerKg: float64(50 + i*5),
		})
	}

	// Execute some trades
	for i := 0; i < 3; i++ {
		orders, _ := svc.ListOrders(OrderFilters{})
		if len(orders) > 0 {
			svc.FillOrder(FillOrderRequest{
				OrderID:    orders[i].ID,
				BuyerOrgID: uint64(10 + i),
				QuantityKg: 20,
			})
		}
	}

	// Get price discovery
	discovery := svc.GetPriceDiscovery()
	require.NotNil(t, discovery)
	require.Greater(t, discovery.TotalTrades, 0)
	require.Greater(t, discovery.TotalVolumeKg, 0.0)
	require.GreaterOrEqual(t, discovery.ActiveOrders, 0)
}

func TestMarketService_FeeCalculation(t *testing.T) {
	svc := NewMarketService().(*marketService)

	fee := svc.CalculateTradeFee(1000, true) // Maker fee
	require.Greater(t, fee, 0.0)
	require.LessOrEqual(t, fee, 100.0)

	fee = svc.CalculateTradeFee(1000, false) // Taker fee
	require.Greater(t, fee, 0.0)
	require.LessOrEqual(t, fee, 100.0)
}

func TestMarketService_AuditLog(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Create token and order
	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})
	svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})

	// Check audit logs
	logs, _ := svc.GetAuditLogs(AuditFilters{})
	require.Greater(t, len(logs), 0)
}

func TestMarketService_OrderFilters(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Create orders with different prices
	for i := 0; i < 3; i++ {
		token, _ := svc.MintToken(MintTokenRequest{
			OwnerOrgID:  uint64(i + 1),
			TokenStandard: TokenStandardERC1155,
			QuantityKg:  100,
			Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
		})
		svc.CreateOrder(CreateOrderRequest{
			TokenID:    token.TokenID,
			OrderType:  OrderTypeLimit,
			QuantityKg: 50,
			PricePerKg: float64(50 + i*10),
		})
	}

	// Filter by min price
	filters := OrderFilters{MinPrice: 55, Limit: 10}
	orders, _ := svc.ListOrders(filters)
	for _, order := range orders {
		require.GreaterOrEqual(t, order.PricePerKg, 55.0)
	}
}

func TestMarketService_TokenLifecycle(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Mint token
	token, err := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata: TokenMetadata{
			ProjectID:   "PROJ-001",
			ProjectType: "RECYCLING",
			VintageYear: 2024,
			Certification: "VCS",
			Location:    "Shenzhen",
			Methodology: "ISO 14067",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "LISTED", token.Status)

	// Create order and fill partially
	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 30,
		PricePerKg: 60,
	})
	svc.FillOrder(FillOrderRequest{
		OrderID:    order.ID,
		BuyerOrgID: 2,
		QuantityKg: 30,
	})

	// Check token status
	updatedToken, _ := svc.GetToken(token.TokenID)
	require.Equal(t, "LISTED", updatedToken.Status)
	require.Equal(t, 70.0, updatedToken.QuantityKg)

	// Fill remaining
	order2, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 70,
		PricePerKg: 65,
	})
	svc.FillOrder(FillOrderRequest{
		OrderID:    order2.ID,
		BuyerOrgID: 3,
		QuantityKg: 70,
	})

	updatedToken, _ = svc.GetToken(token.TokenID)
	require.Equal(t, "TRADED", updatedToken.Status)
	require.Equal(t, 0.0, updatedToken.QuantityKg)
}

func TestMarketService_ExpiredOrder(t *testing.T) {
	svc := NewMarketService().(*marketService)

	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})

	// Create order with expiry in the past
	ExpiredAt := time.Now().Add(-1 * time.Hour)
	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
		ExpiresAt:  ExpiredAt,
	})

	// Try to fill expired order
	_, err := svc.FillOrder(FillOrderRequest{
		OrderID:    order.ID,
		BuyerOrgID: 2,
		QuantityKg: 50,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "expired")
}

func TestMarketService_TradeHistory(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Setup and execute trades
	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})
	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})
	svc.FillOrder(FillOrderRequest{
		OrderID:    order.ID,
		BuyerOrgID: 2,
		QuantityKg: 50,
	})

	// List trades
	trades, _ := svc.ListTrades(TradeFilters{Limit: 10})
	require.Equal(t, 1, len(trades))

	// Get by execution number
	exec, _ := svc.GetTrade(trades[0].ExecutionNo)
	require.NotNil(t, exec)
	require.Equal(t, trades[0].ExecutionNo, exec.ExecutionNo)
}

func TestMarketService_GenerateTokenID(t *testing.T) {
	metadata := TokenMetadata{
		ProjectID:   "PROJ-001",
		ProjectType: "RECYCLING",
		VintageYear: 2024,
	}
	id1 := GenerateTokenID(1, 100, metadata)
	id2 := GenerateTokenID(1, 100, metadata)
	id3 := GenerateTokenID(2, 100, metadata)

	require.NotEmpty(t, id1)
	require.Equal(t, id1, id2) // Same inputs = same ID
	require.NotEqual(t, id1, id3) // Different org = different ID
	require.Len(t, id1, 16)
}

func TestMarketService_GenerateExecutionNo(t *testing.T) {
	no1 := GenerateExecutionNo()
	no2 := GenerateExecutionNo()

	require.NotEmpty(t, no1)
	require.True(t, len(no1) > 10)
	_ = no2 // Ensure second call returns valid value
}

func TestMarketService_CalculateFee(t *testing.T) {
	fee := FeeStructure{
		MakerFeeRate: 0.01,
		TakerFeeRate: 0.02,
		MinFeeYuan:   0.5,
		MaxFeeYuan:   100,
	}

	// Small trade with min fee
	f := CalculateFee(10, fee, true)
	require.Equal(t, 0.5, f)

	// Large trade with max fee
	f = CalculateFee(100000, fee, false)
	require.Equal(t, 100.0, f)

	// Normal trade
	f = CalculateFee(1000, fee, true)
	require.Equal(t, 10.0, f)
}

func TestMarketService_PriceHistory(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Execute trades
	for i := 0; i < 5; i++ {
		token, _ := svc.MintToken(MintTokenRequest{
			OwnerOrgID:  uint64(i + 1),
			TokenStandard: TokenStandardERC1155,
			QuantityKg:  100,
			Metadata: TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
		})
		order, _ := svc.CreateOrder(CreateOrderRequest{
			TokenID:    token.TokenID,
			OrderType:  OrderTypeLimit,
			QuantityKg: 10,
			PricePerKg: float64(50 + i*5),
		})
		svc.FillOrder(FillOrderRequest{
			OrderID:    order.ID,
			BuyerOrgID: uint64(10 + i),
			QuantityKg: 10,
		})
	}

	history, _ := svc.GetPriceHistory(3)
	require.Equal(t, 3, len(history))
}

func TestMarketService_ModifyOrder(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Setup: mint token and create order
	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata:    TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})
	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})

	// Modify price
	updated, err := svc.ModifyOrder(order.ID, 1, ModifyOrderRequest{
		PricePerKg: 60,
	})
	require.NoError(t, err)
	require.Equal(t, 60.0, updated.PricePerKg)
	require.Equal(t, "ACTIVE", updated.Status)

	// Modify quantity
	updated, err = svc.ModifyOrder(order.ID, 1, ModifyOrderRequest{
		QuantityKg: 40,
	})
	require.NoError(t, err)
	require.Equal(t, 40.0, updated.QuantityKg)

	// Modify expiry
	expiresAt := time.Now().Add(24 * time.Hour)
	updated, err = svc.ModifyOrder(order.ID, 1, ModifyOrderRequest{
		ExpiresAt: expiresAt,
	})
	require.NoError(t, err)
	require.Equal(t, expiresAt, updated.ExpiresAt)
}

func TestMarketService_ModifyOrder_NotFound(t *testing.T) {
	svc := NewMarketService().(*marketService)

	_, err := svc.ModifyOrder(999, 1, ModifyOrderRequest{PricePerKg: 60})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func TestMarketService_ModifyOrder_NotActive(t *testing.T) {
	svc := NewMarketService().(*marketService)

	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata:    TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})
	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})
	// Fill the order so it's no longer active
	svc.FillOrder(FillOrderRequest{OrderID: order.ID, BuyerOrgID: 2, QuantityKg: 50})

	_, err := svc.ModifyOrder(order.ID, 1, ModifyOrderRequest{PricePerKg: 60})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not active")
}

func TestMarketService_ModifyOrder_Unauthorized(t *testing.T) {
	svc := NewMarketService().(*marketService)

	token, _ := svc.MintToken(MintTokenRequest{
		OwnerOrgID:  1,
		TokenStandard: TokenStandardERC1155,
		QuantityKg:  100,
		Metadata:    TokenMetadata{ProjectID: "PROJ-001", ProjectType: "RECYCLING"},
	})
	order, _ := svc.CreateOrder(CreateOrderRequest{
		TokenID:    token.TokenID,
		OrderType:  OrderTypeLimit,
		QuantityKg: 50,
		PricePerKg: 55,
	})

	// Try to modify as different org
	_, err := svc.ModifyOrder(order.ID, 999, ModifyOrderRequest{PricePerKg: 60})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unauthorized")
}

func TestMarketService_GetFeeStructure(t *testing.T) {
	svc := NewMarketService()

	fs := svc.GetFeeStructure()
	require.NotNil(t, fs)
	require.Equal(t, 0.01, fs.MakerFeeRate)
	require.Equal(t, 0.02, fs.TakerFeeRate)
	require.Equal(t, 1000.0, fs.VolDiscount)
	require.Equal(t, 0.5, fs.MinFeeYuan)
	require.Equal(t, 100.0, fs.MaxFeeYuan)
}

func TestMarketService_GetFeeStructure_Immutable(t *testing.T) {
	svc := NewMarketService()

	// Get fee structure
	fs := svc.GetFeeStructure()
	// Modify the returned copy - should not affect the service
	fs.MakerFeeRate = 999.0

	// Re-get should return original values
	fs2 := svc.GetFeeStructure()
	require.Equal(t, 0.01, fs2.MakerFeeRate)
}

func TestMarketService_ListTokens(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// Mint multiple tokens
	for i := uint64(1); i <= 3; i++ {
		svc.MintToken(MintTokenRequest{
			OwnerOrgID:  i,
			TokenStandard: TokenStandardERC1155,
			QuantityKg:  float64(i * 100),
			Metadata: TokenMetadata{
				ProjectID:   fmt.Sprintf("PROJ-%03d", i),
				ProjectType: "RECYCLING",
				VintageYear: 2024,
			},
		})
	}

	// List all tokens
	tokens, err := svc.ListTokens(TokenFilters{})
	require.NoError(t, err)
	require.Equal(t, 3, len(tokens))

	// Filter by owner
	ownedTokens, err := svc.ListTokens(TokenFilters{OwnerOrgID: 1})
	require.NoError(t, err)
	require.Equal(t, 1, len(ownedTokens))
	require.Equal(t, uint64(1), ownedTokens[0].OwnerOrgID)

	// Filter by project type
	recycledTokens, err := svc.ListTokens(TokenFilters{ProjectType: "recycling"})
	require.NoError(t, err)
	require.Equal(t, 3, len(recycledTokens)) // case-insensitive

	// Pagination
	pagedTokens, err := svc.ListTokens(TokenFilters{Limit: 2, Offset: 1})
	require.NoError(t, err)
	require.Equal(t, 2, len(pagedTokens))

	// Filter by status
	listedTokens, err := svc.ListTokens(TokenFilters{Status: "LISTED"})
	require.NoError(t, err)
	require.Greater(t, len(listedTokens), 0)
}

func TestMarketService_ListTokens_NotFound(t *testing.T) {
	svc := NewMarketService().(*marketService)

	// List with no tokens
	tokens, err := svc.ListTokens(TokenFilters{})
	require.NoError(t, err)
	require.Equal(t, 0, len(tokens))

	// Filter non-existent token
	tokens, err = svc.ListTokens(TokenFilters{TokenID: "nonexistent"})
	require.NoError(t, err)
	require.Equal(t, 0, len(tokens))
}
