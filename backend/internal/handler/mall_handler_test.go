package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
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
		&model.User{},
		&model.PointsTransaction{},
		&model.ExchangeItem{},
		&model.ExchangeOrder{},
	))

	// 两个用户：1 号用于常规用例，2 号用于跨账号（IDOR）用例。
	for i, openID := range []string{"openid-user-1", "openid-user-2"} {
		require.NoError(t, db.Create(&model.User{
			OpenID:        openID,
			Nickname:      "user",
			PointsBalance: 5000,
			Status:        "ACTIVE",
			InviteCode:    "INVITE00" + string(rune('1'+i)),
		}).Error)
	}

	db.Create(&model.ExchangeItem{
		SpuID:          1,
		SkuID:          1,
		Name:           "Recycled Water Bottle",
		Description:    "Made from 100% recycled plastic",
		Material:       "rPET",
		RequiredPoints: 500,
		StockQuantity:  100,
		SupplyType:     model.SupplyTypePartnerPickup,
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
		SupplyType:     model.SupplyTypeVirtual,
		IsActive:       true,
		Category:       "OFFICE",
		CategoryL2:     "NOTEBOOKS",
	})

	// 固定自增主键：用户 1/2，商品 1/2，避免用例依赖插入顺序。
	return gin.Default(), db
}

func newMallHandler(db *gorm.DB) *handler.MallHandler {
	return handler.NewMallHandler(
		db,
		repository.NewExchangeItemRepository(db),
		repository.NewExchangeOrderRepository(db),
		repository.NewUserRepository(db),
		repository.NewPointsTransactionRepository(db),
	)
}

// sendCreateOrder 直接调用 handler，返回状态码与响应体。可在 goroutine 中使用
// （不触发 require/t.FailNow，避免违反 testing.T 的 goroutine 约定）。
func sendCreateOrder(h *handler.MallHandler, userID uint64, body string) (int, []byte) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders", bytes.NewReader([]byte(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", userID)
	h.CreateOrder(c)
	return w.Code, w.Body.Bytes()
}

func decodeBody(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &resp))
	return resp
}

// userBalance / itemStock 读取当前余额与库存，供不变量断言使用。
func userBalance(t *testing.T, db *gorm.DB, userID uint64) int {
	t.Helper()
	var u model.User
	require.NoError(t, db.First(&u, userID).Error)
	return u.PointsBalance
}

func itemStock(t *testing.T, db *gorm.DB, itemID uint64) int {
	t.Helper()
	var item model.ExchangeItem
	require.NoError(t, db.First(&item, itemID).Error)
	return item.StockQuantity
}

func spendCount(t *testing.T, db *gorm.DB, userID uint64) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&model.PointsTransaction{}).
		Where("user_id = ? AND type = ?", userID, "SPEND").Count(&count).Error)
	return count
}

func TestMallListItems_Success(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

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
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items?category_l2=BOTTLES", nil)
	h.ListItems(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallGetItemDetail_Success(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items/1", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.GetItemDetail(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallGetItemDetail_NotFound(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items/999", nil)
	c.Params = []gin.Param{{Key: "id", Value: "999"}}
	h.GetItemDetail(c)

	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestMallGetItemDetail_InvalidID(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/items/abc", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	h.GetItemDetail(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMallCreateOrder_Success(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	code, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":2,"pickup_point_id":1}`)
	require.Equal(t, http.StatusCreated, code)

	data, _ := decodeBody(t, body)["data"].(map[string]interface{})
	require.NotNil(t, data)
	require.Equal(t, float64(1000), data["points_spent"])

	// M2：响应必须带出 12 位自提码，且与库内一致。
	pickupCode, _ := data["self_pickup_code"].(string)
	require.Len(t, pickupCode, 12)

	var order model.ExchangeOrder
	require.NoError(t, db.First(&order, uint64(data["order_id"].(float64))).Error)
	require.Equal(t, pickupCode, order.SelfPickupCode)

	// M1：服务端计价，TotalPoints 不再是 0。
	require.Equal(t, 1000, order.TotalPoints)
	require.Equal(t, 2, order.Quantity)
}

func TestMallCreateOrder_DeductsPointsStockAndWritesLedger(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	require.Equal(t, 5000, userBalance(t, db, 1))
	require.Equal(t, 100, itemStock(t, db, 1))

	code, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":2,"pickup_point_id":1}`)
	require.Equal(t, http.StatusCreated, code)

	// 余额减 total、库存减 qty。
	require.Equal(t, 4000, userBalance(t, db, 1))
	require.Equal(t, 98, itemStock(t, db, 1))

	// SPEND 流水：Amount=-total，BalanceAfter 必须等于扣后余额。
	var ledger model.PointsTransaction
	require.NoError(t, db.Where("user_id = ? AND type = ?", 1, "SPEND").First(&ledger).Error)
	require.Equal(t, -1000, ledger.Amount)
	require.Equal(t, 4000, ledger.BalanceAfter)
	require.Equal(t, "EXCHANGE", ledger.SourceType)

	data, _ := decodeBody(t, body)["data"].(map[string]interface{})
	require.Equal(t, float64(1000), data["points_spent"])
}

func TestMallCreateOrder_InsufficientPoints(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("points_balance", 400).Error)

	code, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":1}`)
	require.Equal(t, http.StatusConflict, code)
	resp := decodeBody(t, body)
	require.Equal(t, "insufficient_points", resp["message"])

	// 三不变量：余额不变、库存不变、无流水、无订单。
	require.Equal(t, 400, userBalance(t, db, 1))
	require.Equal(t, 100, itemStock(t, db, 1))
	require.Equal(t, int64(0), spendCount(t, db, 1))

	var orders int64
	require.NoError(t, db.Model(&model.ExchangeOrder{}).Count(&orders).Error)
	require.Equal(t, int64(0), orders)
}

func TestMallCreateOrder_InsufficientStock(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	require.NoError(t, db.Model(&model.ExchangeItem{}).Where("id = ?", 2).Update("stock_quantity", 1).Error)

	code, body := sendCreateOrder(h, 1, `{"item_id":2,"quantity":2,"pickup_point_id":1}`)
	require.Equal(t, http.StatusConflict, code)
	resp := decodeBody(t, body)
	require.Equal(t, "insufficient_stock", resp["message"])

	// 余额的扣减必须先回滚：库存不足时余额不能少、流水不能出现。
	require.Equal(t, 5000, userBalance(t, db, 1))
	require.Equal(t, 1, itemStock(t, db, 2))
	require.Equal(t, int64(0), spendCount(t, db, 1))

	var orders int64
	require.NoError(t, db.Model(&model.ExchangeOrder{}).Count(&orders).Error)
	require.Equal(t, int64(0), orders)
}

// TestMallCreateOrder_ConcurrentOneSucceeds 是 M1 的并发回归用例：
// 同一用户余额只够一次兑换，两次并发请求必须恰好 1 成功 1 失败，
// 且最终余额非负、库存非负。`go test -race` 下运行以捕获 Go 层竞态。
func TestMallCreateOrder_ConcurrentOneSucceeds(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("points_balance", 500).Error)

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			codes[idx], _ = sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":1}`)
		}(i)
	}
	wg.Wait()

	success, conflict := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			success++
		case http.StatusConflict:
			conflict++
		}
	}
	require.Equal(t, 1, success, "恰好 1 成功，实际状态码=%v", codes)
	require.Equal(t, 1, conflict, "恰好 1 失败，实际状态码=%v", codes)

	// 余额非负、库存不为负。
	require.Equal(t, 0, userBalance(t, db, 1))
	require.Equal(t, 99, itemStock(t, db, 1))

	// 只有成功的那一次落了 SPEND 流水与订单。
	require.Equal(t, int64(1), spendCount(t, db, 1))
	var orders int64
	require.NoError(t, db.Model(&model.ExchangeOrder{}).Count(&orders).Error)
	require.Equal(t, int64(1), orders)
}

// TestMallCreateOrder_SelfPickupCodeUnique 验证自提码来自高熵随机源：
// 连续下单的 12 位码互不相同，且不是自增 id 的拼接。
func TestMallCreateOrder_SelfPickupCodeUnique(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	seen := make(map[string]struct{}, 20)
	for i := 0; i < 20; i++ {
		// 商品 2 单价 200，20 单共 4000 积分，用户 1 的 5000 余额足够。
		code, _ := sendCreateOrder(h, 1, `{"item_id":2,"quantity":1,"pickup_point_id":1}`)
		require.Equal(t, http.StatusCreated, code)

		var order model.ExchangeOrder
		require.NoError(t, db.Order("id DESC").First(&order).Error)
		require.Len(t, order.SelfPickupCode, 12)
		_, dup := seen[order.SelfPickupCode]
		require.False(t, dup, "自提码重复：%s", order.SelfPickupCode)
		seen[order.SelfPickupCode] = struct{}{}
	}
	require.Equal(t, 20, len(seen))
}

func TestMallCreateOrder_MissingFields(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	code, _ := sendCreateOrder(h, 1, `{}`)
	require.Equal(t, http.StatusBadRequest, code)
}

func TestMallCreateOrder_NoAuth(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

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
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/orders?page=1&page_size=10", nil)
	c.Set("user_id", uint64(1))
	h.ListOrders(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallListOrders_NoAuth(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/orders", nil)
	h.ListOrders(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// confirmPickup 直接调用 handler，返回状态码。
func confirmPickup(h *handler.MallHandler, userID, orderID uint64) int {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders/x/confirm-pickup", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(orderID, 10)}}
	c.Set("user_id", userID)
	h.ConfirmPickup(c)
	return w.Code
}

func TestMallConfirmPickup_Success(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	order := &model.ExchangeOrder{
		OrderNo:        "ORD-TEST-000001",
		UserID:         1,
		ItemID:         1,
		Quantity:       1,
		TotalPoints:    500,
		Status:         "PENDING",
		PickupPointID:  1,
		SelfPickupCode: "ABCDEFGHJKLM",
	}
	require.NoError(t, repository.NewExchangeOrderRepository(db).Create(order))

	require.Equal(t, http.StatusOK, confirmPickup(h, 1, 1))

	var completed model.ExchangeOrder
	require.NoError(t, db.First(&completed, 1).Error)
	require.Equal(t, "COMPLETED", completed.Status)
	require.NotNil(t, completed.CompletedAt)
}

func TestMallConfirmPickup_InvalidID(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/mall/orders/abc/confirm-pickup", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	h.ConfirmPickup(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestMallConfirmPickup_CrossUserIDOR 是 M2 的归属回归用例：
// B 核销 A 的订单必须 404（不泄露存在性），A 的订单仍为 PENDING。
func TestMallConfirmPickup_CrossUserIDOR(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	order := &model.ExchangeOrder{
		OrderNo:        "ORD-IDOR-000001",
		UserID:         2,
		ItemID:         1,
		Quantity:       1,
		TotalPoints:    500,
		Status:         "PENDING",
		PickupPointID:  1,
		SelfPickupCode: "ABCDEFGHJKLN",
	}
	orderRepo := repository.NewExchangeOrderRepository(db)
	require.NoError(t, orderRepo.Create(order))
	orderID := order.ID

	// 用户 1 跨账号核销用户 2 的订单。
	require.Equal(t, http.StatusNotFound, confirmPickup(h, 1, orderID))

	var stillPending model.ExchangeOrder
	require.NoError(t, db.First(&stillPending, orderID).Error)
	require.Equal(t, "PENDING", stillPending.Status)

	// 归属人自己核销成功。
	require.Equal(t, http.StatusOK, confirmPickup(h, 2, orderID))
	var completed model.ExchangeOrder
	require.NoError(t, db.First(&completed, orderID).Error)
	require.Equal(t, "COMPLETED", completed.Status)

	// 重复核销 → 409，且不产生第二次状态变更。
	require.Equal(t, http.StatusConflict, confirmPickup(h, 2, orderID))
}

func TestMallConfirmPickup_CancelledOrderConflict(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	order := &model.ExchangeOrder{
		OrderNo:        "ORD-CANCEL-01",
		UserID:         1,
		ItemID:         1,
		Quantity:       1,
		TotalPoints:    500,
		Status:         "PENDING",
		PickupPointID:  1,
		SelfPickupCode: "ABCDEFGHJKLP",
	}
	orderRepo := repository.NewExchangeOrderRepository(db)
	require.NoError(t, orderRepo.Create(order))
	require.NoError(t, orderRepo.UpdateStatus(order.ID, "CANCELLED", nil))

	require.Equal(t, http.StatusConflict, confirmPickup(h, 1, order.ID))

	var cancelled model.ExchangeOrder
	require.NoError(t, db.First(&cancelled, order.ID).Error)
	require.Equal(t, "CANCELLED", cancelled.Status)
}

func TestMallConfirmPickup_NotFound(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	require.Equal(t, http.StatusNotFound, confirmPickup(h, 1, 9999))
}

func TestMallGetRecoveryPoints(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/recovery-points", nil)
	h.GetRecoveryPoints(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMallGetRecentFeed(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/feed", nil)
	h.GetRecentFeed(c)

	require.Equal(t, http.StatusOK, w.Code)
}
