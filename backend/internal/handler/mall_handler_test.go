package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMallApp(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.ExchangeItem{},
		&model.ExchangeOrder{},
	))

	db.Create(&model.ExchangeItem{
		SpuID:          1,
		SkuID:          1,
		Name:           "Recycled Water Bottle",
		Description:    "Made from 100% recycled plastic",
		Material:       "rPET",
		RequiredPoints: 500,
		StockQuantity:  100,
		IsActive:       true,
		Category:       "OFFICE",
		CategoryL2:     "BOTTLES",
	})
	db.Create(&model.ExchangeItem{
		SpuID:          2,
		SkuID:          2,
		Name:           "Eco Notebook",
		Description:    "Recycled paper notebook",
		Material:       "Recycled Paper",
		RequiredPoints: 200,
		StockQuantity:  50,
		IsActive:       true,
		Category:       "OFFICE",
		CategoryL2:     "NOTEBOOKS",
	})

	return gin.Default(), db
}

func TestMallListItems_Success(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items?page=1&page_size=10", nil)
	h.ListItems(c)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	require.NotNil(t, resp["data"])
}

func TestMallListItems_CategoryFilter(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items?category_l2=BOTTLES", nil)
	h.ListItems(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallGetItemDetail_Success(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items/1", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.GetItemDetail(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallGetItemDetail_NotFound(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items/999", nil)
	c.Params = []gin.Param{{Key: "id", Value: "999"}}
	h.GetItemDetail(c)

	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestMallGetItemDetail_InvalidID(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items/abc", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	h.GetItemDetail(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMallCreateOrder_Success(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders",
		bytes.NewReader([]byte(`{"item_id":1,"quantity":2,"pickup_point_id":1}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uint64(1))
	h.CreateOrder(c)

	require.Equal(t, http.StatusCreated, w.Code)
}

func TestMallCreateOrder_MissingFields(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders",
		bytes.NewReader([]byte(`{}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uint64(1))
	h.CreateOrder(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMallCreateOrder_NoAuth(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders",
		bytes.NewReader([]byte(`{"item_id":1,"quantity":2,"pickup_point_id":1}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	h.CreateOrder(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestMallListOrders_Success(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/orders?page=1&page_size=10", nil)
	c.Set("user_id", uint64(1))
	h.ListOrders(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallListOrders_NoAuth(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/orders", nil)
	h.ListOrders(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestMallConfirmPickup_Success(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	order := &model.ExchangeOrder{
		OrderNo:       "ORD-TEST-000001",
		UserID:        1,
		ItemID:        1,
		Quantity:      1,
		TotalPoints:   500,
		Status:        "PENDING",
		PickupPointID: 1,
	}
	require.NoError(t, orderRepo.Create(order))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders/1/confirm-pickup", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.ConfirmPickup(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallConfirmPickup_InvalidID(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders/abc/confirm-pickup", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	h.ConfirmPickup(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMallGetRecoveryPoints(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/recovery-points", nil)
	h.GetRecoveryPoints(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallGetRecentFeed(t *testing.T) {
	_, db := setupMallApp(t)
	itemRepo := repository.NewExchangeItemRepository(db)
	orderRepo := repository.NewExchangeOrderRepository(db)
	h := handler.NewMallHandler(itemRepo, orderRepo)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/feed", nil)
	h.GetRecentFeed(c)

	require.Equal(t, http.StatusOK, w.Code)
}
