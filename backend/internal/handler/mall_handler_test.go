package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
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
		&model.RecoveryPoint{},
		&model.RecyclingOrder{},
	))

	// 真实点位：1 号 ACTIVE（兑换必须挂在真实存在的点上）、2 号 INACTIVE（应被拒绝）。
	// 旧实现允许 pickup_point_id=1 而不校验，正是这里补上的原因。
	require.NoError(t, db.Create(&model.RecoveryPoint{
		ID: 1, Name: "测试回收点 A", Address: "上海市浦东新区测试路 1 号",
		Lat: 31.2304, Lng: 121.4737, Status: "ACTIVE", CapacityPerDayKg: 100,
	}).Error)
	require.NoError(t, db.Create(&model.RecoveryPoint{
		ID: 2, Name: "已停用回收点 B", Address: "上海市徐汇区停用路 2 号",
		Lat: 31.188, Lng: 121.436, Status: "INACTIVE", CapacityPerDayKg: 50,
	}).Error)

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
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	return handler.NewMallHandler(
		db,
		repository.NewExchangeItemRepository(db),
		repository.NewExchangeOrderRepository(db),
		repository.NewUserRepository(db),
		repository.NewPointsTransactionRepository(db),
		recoveryRepo,
		service.NewLocationService(recoveryRepo),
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

	// 3 单同一用户：page_size=2 时应返回 2 条 + has_more=true + total=3。
	for i := 0; i < 3; i++ {
		require.NoError(t, db.Create(&model.ExchangeOrder{
			OrderNo:        "ORD-LIST-" + strconv.Itoa(i),
			UserID:         1,
			ItemID:         1,
			Quantity:       1,
			TotalPoints:    500,
			PickupPointID:  1,
			Status:         "PENDING",
			SelfPickupCode: "LISTCODE" + strconv.Itoa(i),
		}).Error)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/exchange-orders?page=1&page_size=2", nil)
	c.Set("user_id", uint64(1))
	h.ListOrders(c)

	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data struct {
			Items []struct {
				ID              uint64 `json:"id"`
				OrderNo         string `json:"order_no"`
				ItemName        string `json:"item_name"`
				ItemImageURL    string `json:"item_image_url"`
				Quantity        int    `json:"quantity"`
				TotalPoints     int    `json:"total_points"`
				PickupPointName string `json:"pickup_point_name"`
				SupplyType      string `json:"supply_type"`
				Status          string `json:"status"`
			} `json:"items"`
			Pagination struct {
				Page     int   `json:"page"`
				PageSize int   `json:"page_size"`
				Total    int64 `json:"total"`
				HasMore  bool  `json:"has_more"`
			} `json:"pagination"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Len(t, body.Data.Items, 2)
	require.Equal(t, int64(3), body.Data.Pagination.Total)
	require.Equal(t, 2, body.Data.Pagination.PageSize)
	require.True(t, body.Data.Pagination.HasMore)

	first := body.Data.Items[0]
	require.Equal(t, "Recycled Water Bottle", first.ItemName)
	require.Equal(t, "测试回收点 A", first.PickupPointName)
	require.Equal(t, model.SupplyTypePartnerPickup, first.SupplyType)
	require.Equal(t, 500, first.TotalPoints)
	require.Equal(t, 1, first.Quantity)
	require.Equal(t, "PENDING", first.Status)
}

// page_size 超上限按 100 截断；最后一页 has_more=false。
func TestMallListOrders_PageSizeCapAndHasMore(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)
	require.NoError(t, db.Create(&model.ExchangeOrder{
		OrderNo: "ORD-ONE", UserID: 1, ItemID: 1, Quantity: 1, TotalPoints: 500,
		PickupPointID: 1, Status: "PENDING", SelfPickupCode: "ONLYCODE0001",
	}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/exchange-orders?page=1&page_size=500", nil)
	c.Set("user_id", uint64(1))
	h.ListOrders(c)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			Pagination struct {
				PageSize int  `json:"page_size"`
				HasMore  bool `json:"has_more"`
			} `json:"pagination"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, 100, body.Data.Pagination.PageSize)
	require.False(t, body.Data.Pagination.HasMore)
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

// 首页动态必须来自真实已核销数据，而不是固定 message。同时验证：
//   - 未核销（PENDING_VERIFY）的投递不计入"今日回收"；
//   - 已核销回收单与已完成兑换单都会进入 activities；
//   - 响应字段与 api_spec §11.2 对齐。
func TestMallGetRecentFeed(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	now := time.Now()
	verifiedAt := now
	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId: 1, RecoveryPointID: 1, MaterialType: "PET",
		WeightKg: 2.5, CarbonReductionKg: 1.2, Status: "VERIFIED",
		VerifyCode: "V1", VerifyCodeExpiresAt: now,
		VerifiedAt: &verifiedAt,
	}).Error)
	// 未核销订单：不得计入聚合与动态
	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId: 2, RecoveryPointID: 1, MaterialType: "PP",
		WeightKg: 9.0, CarbonReductionKg: 4.0, Status: "PENDING_VERIFY",
		VerifyCode: "V2", VerifyCodeExpiresAt: now,
	}).Error)
	completedAt := now
	require.NoError(t, db.Create(&model.ExchangeOrder{
		OrderNo: "FEED-1", UserID: 1, ItemID: 1, Quantity: 1, TotalPoints: 500,
		PickupPointID: 1, Status: "COMPLETED", SelfPickupCode: "SP1",
		CompletedAt: &completedAt,
	}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/feed", nil)
	h.GetRecentFeed(c)

	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data struct {
			TodayTotalRecycledKg      float64     `json:"today_total_recycled_kg"`
			ThisWeekCarbonReductionKg float64     `json:"this_week_carbon_reduction_kg"`
			TotalParticipants         int64       `json:"total_participants"`
			RecentActivities          []feedItem  `json:"recent_activities"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))

	require.Equal(t, 0, body.Code)
	require.InDelta(t, 2.5, body.Data.TodayTotalRecycledKg, 0.001, "只有 VERIFIED 才计入今日回收")
	require.InDelta(t, 1.2, body.Data.ThisWeekCarbonReductionKg, 0.001)
	require.EqualValues(t, 1, body.Data.TotalParticipants)
	require.Len(t, body.Data.RecentActivities, 2)

	var recycleMat, exchangeName string
	for _, a := range body.Data.RecentActivities {
		require.True(t, a.Anonymous)
		require.NotEmpty(t, a.ActedAt, "必须回 RFC3339 时间戳，相对时间由前端本地化组装")
		switch a.Kind {
		case "recycle":
			recycleMat = a.MaterialType
		case "exchange":
			exchangeName = a.ItemName
		default:
			t.Fatalf("未知活动类型: %q", a.Kind)
		}
	}
	require.Equal(t, "PET", recycleMat)
	require.Equal(t, "Recycled Water Bottle", exchangeName)
}

// 空库时必须是真实的 0 与空数组，而不是 null 或占位文案：
// 前端据此渲染"今天还没有回收动态"，如果后端给 null，前端就分不清"没数据"和"接口坏了"。
func TestMallGetRecentFeed_EmptyDB(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/feed", nil)
	h.GetRecentFeed(c)

	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int `json:"code"`
		Data struct {
			TodayTotalRecycledKg      float64     `json:"today_total_recycled_kg"`
			ThisWeekCarbonReductionKg float64     `json:"this_week_carbon_reduction_kg"`
			TotalParticipants         int64       `json:"total_participants"`
			RecentActivities          []feedItem  `json:"recent_activities"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Zero(t, body.Data.TodayTotalRecycledKg)
	require.Zero(t, body.Data.ThisWeekCarbonReductionKg)
	require.Zero(t, body.Data.TotalParticipants)
	require.NotNil(t, body.Data.RecentActivities, "空态必须是空数组，不能是 null")
	require.Empty(t, body.Data.RecentActivities)
}

// 跨日边界：昨天 23:59（东八区）核销的投递不能算进"今日回收"，但参与人数是
// 全时段口径，仍应计入。这条用例守的是「时区换算回服务器本地时区」那段逻辑——
// 直接拿 +08 字符串去比会因时区后缀不同而假空。
func TestMallGetRecentFeed_CrossDayBoundary(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	loc := time.FixedZone("CST", 8*3600)
	now := time.Now().In(loc)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	// 生产写入统一走 time.Now()，落库时区 = 服务器本地时区；这里按同一口径写入，
	// 否则会变成"用 +08 文本和服务器本地文本做字符串比较"，测的就不是业务语义了。
	justBeforeToday := dayStart.Add(-time.Minute).In(time.Now().Location())

	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId: 3, RecoveryPointID: 1, MaterialType: "HDPE",
		WeightKg: 5.0, CarbonReductionKg: 2.0, Status: "VERIFIED",
		VerifyCode: "V3", VerifyCodeExpiresAt: now,
		VerifiedAt: &justBeforeToday,
	}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/mall/feed", nil)
	h.GetRecentFeed(c)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			TodayTotalRecycledKg float64    `json:"today_total_recycled_kg"`
			TotalParticipants    int64      `json:"total_participants"`
			RecentActivities     []feedItem `json:"recent_activities"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))

	require.Zero(t, body.Data.TodayTotalRecycledKg, "昨天 23:59 的核销不得计入今日回收")
	require.EqualValues(t, 1, body.Data.TotalParticipants, "参与人数是全时段口径")
	require.Len(t, body.Data.RecentActivities, 1)
	require.Equal(t, "recycle", body.Data.RecentActivities[0].Kind)
	require.Equal(t, "HDPE", body.Data.RecentActivities[0].MaterialType)
	require.NotEmpty(t, body.Data.RecentActivities[0].ActedAt)
}

// feedItem 与 handler 内 feedActivity 的 JSON 形状一一对应，用于本文件的响应断言。
type feedItem struct {
	Kind         string `json:"kind"`
	MaterialType string `json:"material_type"`
	ItemName     string `json:"item_name"`
	Anonymous    bool   `json:"anonymous"`
	ActedAt      string `json:"acted_at"`
}

// 虚拟权益不需要自提点：不下传 pickup_point_id 也能真实下单。
// 这条用例是「虚拟权益不得靠伪造点位通过」的反向证明：没有点位、订单照样成立。
func TestMallCreateOrder_VirtualWithoutPickupPoint(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	code, body := sendCreateOrder(h, 1, `{"item_id":2,"quantity":1}`)
	require.Equal(t, http.StatusCreated, code)

	data := decodeBody(t, body)["data"].(map[string]interface{})
	require.NotEmpty(t, data["order_no"])
	require.Equal(t, float64(200), data["points_spent"])
	require.Equal(t, 4800, userBalance(t, db, 1), "虚拟权益照常扣积分")

	var order model.ExchangeOrder
	require.NoError(t, db.Where("order_no = ?", data["order_no"]).First(&order).Error)
	require.Equal(t, uint64(0), order.PickupPointID, "没有伪造点位，履约点保持为空")
}

// 合作点位/实物必须选自提点：缺 pickup_point_id 时返回 400，且错误信息要能指导用户。
func TestMallCreateOrder_PartnerPickupMissingPoint(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	code, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1}`)
	require.Equal(t, http.StatusBadRequest, code)
	msg, _ := decodeBody(t, body)["message"].(string)
	require.Contains(t, msg, "自提点")
	require.Contains(t, msg, "pickup_point_id")

	// 未扣分、未扣库存：校验发生在事务之前。
	require.Equal(t, 5000, userBalance(t, db, 1))
	require.Equal(t, 100, itemStock(t, db, 1))
	require.Equal(t, int64(0), spendCount(t, db, 1))
}

// 不存在的点位不能被当成有效履约点（旧前端 {id:1} 假点位就是在这一步漏掉的）。
func TestMallCreateOrder_UnknownPickupPoint(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	code, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":999}`)
	require.Equal(t, http.StatusBadRequest, code)
	require.Contains(t, decodeBody(t, body)["message"], "自提点不存在")
}

// 已停用的点位不可选。
func TestMallCreateOrder_InactivePickupPoint(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	code, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":2}`)
	require.Equal(t, http.StatusBadRequest, code)
	require.Contains(t, decodeBody(t, body)["message"], "已停用")
}

// /recovery-points 是真实分页查询：只出现 ACTIVE 点位，分页参数生效。
func TestMallGetRecoveryPoints_RealPagination(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)
	require.NoError(t, db.Create(&model.RecoveryPoint{
		ID: 3, Name: "测试回收点 C", Address: "上海市杨浦区测试路 3 号",
		Lat: 31.28, Lng: 121.51, Status: "ACTIVE", CapacityPerDayKg: 80,
	}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/recovery-points?page=1&page_size=1", nil)
	h.GetRecoveryPoints(c)
	require.Equal(t, http.StatusOK, w.Code)

	data := decodeBody(t, w.Body.Bytes())["data"].(map[string]interface{})
	items := data["items"].([]interface{})
	require.Len(t, items, 1)
	pagination := data["pagination"].(map[string]interface{})
	require.Equal(t, float64(2), pagination["total"]) // 1 号 + 3 号，2 号 INACTIVE 不计
	for _, it := range items {
		require.Equal(t, "ACTIVE", it.(map[string]interface{})["status"])
	}
}

// 就近查询复用 LocationService：超出 max_distance 的点位不返回。
func TestMallGetRecoveryPoints_NearbyFiltersByDistance(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet,
		"/api/v1/recovery-points?lat=31.2304&lng=121.4737&max_distance=1000", nil)
	h.GetRecoveryPoints(c)
	require.Equal(t, http.StatusOK, w.Code)

	data := decodeBody(t, w.Body.Bytes())["data"].(map[string]interface{})
	items := data["items"].([]interface{})
	require.Len(t, items, 1, "1 号点位在 1km 内，2 号已停用且约 6km 外")
	first := items[0].(map[string]interface{})
	require.Equal(t, float64(1), first["id"])
	require.Less(t, first["distance_m"].(float64), 1000.0)
}

// 空库就是空列表：不使用任何占位点位，前端据此显示「暂无点位」。
func TestMallGetRecoveryPoints_EmptyIsEmpty(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)
	require.NoError(t, db.Where("1 = 1").Delete(&model.RecoveryPoint{}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/recovery-points", nil)
	h.GetRecoveryPoints(c)
	require.Equal(t, http.StatusOK, w.Code)

	data := decodeBody(t, w.Body.Bytes())["data"].(map[string]interface{})
	require.Len(t, data["items"], 0)
	require.Equal(t, float64(0), data["pagination"].(map[string]interface{})["total"])
}

// ---------------------------------------------------------------------------
// 取消兑换（PENDING → CANCELLED，单事务回补积分 + 库存 + RETURN 流水）
// ---------------------------------------------------------------------------

// cancelOrder 直接调用 handler，返回状态码与响应体。
func cancelOrder(h *handler.MallHandler, userID, orderID uint64) (int, []byte) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/exchange-orders/x/cancel", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(orderID, 10)}}
	c.Set("user_id", userID)
	h.CancelOrder(c)
	return w.Code, w.Body.Bytes()
}

// ledgerCount 统计指定类型的流水条数（回补幂等性断言用）。
func ledgerCount(t *testing.T, db *gorm.DB, userID uint64, typ string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.Model(&model.PointsTransaction{}).
		Where("user_id = ? AND type = ?", userID, typ).Count(&n).Error)
	return n
}

// TestMallCancelOrder_Success 主链路：下单 → 取消，余额/库存/流水/终态四项同时回滚。
func TestMallCancelOrder_Success(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	code, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":1}`)
	require.Equal(t, http.StatusCreated, code)
	data := decodeBody(t, body)["data"].(map[string]interface{})
	orderID := uint64(data["order_id"].(float64))

	// 下单后：余额 4500、库存 99、1 条 SPEND。
	require.Equal(t, 4500, userBalance(t, db, 1))
	require.Equal(t, 99, itemStock(t, db, 1))
	require.Equal(t, int64(1), ledgerCount(t, db, 1, "SPEND"))

	code, body = cancelOrder(h, 1, orderID)
	require.Equal(t, http.StatusOK, code, "body=%s", body)

	cancelData := decodeBody(t, body)["data"].(map[string]interface{})
	require.Equal(t, "CANCELLED", cancelData["status"])
	require.Equal(t, float64(500), cancelData["points_refunded"])
	require.Equal(t, float64(5000), cancelData["balance_after"])

	// 四项不变量：终态、余额、库存、RETURN 流水（方向 + balance_after）。
	var order model.ExchangeOrder
	require.NoError(t, db.First(&order, orderID).Error)
	require.Equal(t, "CANCELLED", order.Status)
	require.Equal(t, 5000, userBalance(t, db, 1))
	require.Equal(t, 100, itemStock(t, db, 1))

	var ret model.PointsTransaction
	require.NoError(t, db.Where("user_id = ? AND type = ?", 1, "RETURN").First(&ret).Error)
	require.Equal(t, 500, ret.Amount)
	require.Equal(t, 5000, ret.BalanceAfter)
	require.Equal(t, "EXCHANGE", ret.SourceType)
	require.Equal(t, order.OrderNo, ret.SourceID)
	require.Equal(t, int64(1), ledgerCount(t, db, 1, "RETURN"))
}

// TestMallCancelOrder_RepeatConflict 重复取消必须 409，且不得第二次回补。
func TestMallCancelOrder_RepeatConflict(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	_, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":2,"pickup_point_id":1}`)
	orderID := uint64(decodeBody(t, body)["data"].(map[string]interface{})["order_id"].(float64))

	code, _ := cancelOrder(h, 1, orderID)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 5000, userBalance(t, db, 1))
	require.Equal(t, 100, itemStock(t, db, 1))
	require.Equal(t, int64(1), ledgerCount(t, db, 1, "RETURN"))

	code, body = cancelOrder(h, 1, orderID)
	require.Equal(t, http.StatusConflict, code, "body=%s", body)
	require.Contains(t, string(body), "order_not_pending")

	// 第二次取消不得改变任何状态。
	require.Equal(t, 5000, userBalance(t, db, 1))
	require.Equal(t, 100, itemStock(t, db, 1))
	require.Equal(t, int64(1), ledgerCount(t, db, 1, "RETURN"))
	var order model.ExchangeOrder
	require.NoError(t, db.First(&order, orderID).Error)
	require.Equal(t, "CANCELLED", order.Status)
}

// TestMallCancelOrder_CompletedConflict 已核销订单不可取消（防「提了货还退积分」）。
func TestMallCancelOrder_CompletedConflict(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	_, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":1}`)
	orderID := uint64(decodeBody(t, body)["data"].(map[string]interface{})["order_id"].(float64))
	require.Equal(t, http.StatusOK, confirmPickup(h, 1, orderID))

	code, body := cancelOrder(h, 1, orderID)
	require.Equal(t, http.StatusConflict, code, "body=%s", body)
	require.Equal(t, 4500, userBalance(t, db, 1))
	require.Equal(t, 99, itemStock(t, db, 1))
	require.Equal(t, int64(0), ledgerCount(t, db, 1, "RETURN"))
	var order model.ExchangeOrder
	require.NoError(t, db.First(&order, orderID).Error)
	require.Equal(t, "COMPLETED", order.Status)
}

// TestMallCancelOrder_CrossUserNotFound 他人订单一律 404，且不改动任何数据。
func TestMallCancelOrder_CrossUserNotFound(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	_, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":1}`)
	orderID := uint64(decodeBody(t, body)["data"].(map[string]interface{})["order_id"].(float64))

	code, _ := cancelOrder(h, 2, orderID)
	require.Equal(t, http.StatusNotFound, code)
	require.Equal(t, 4500, userBalance(t, db, 1))
	require.Equal(t, 99, itemStock(t, db, 1))
	require.Equal(t, int64(0), ledgerCount(t, db, 1, "RETURN"))
	var order model.ExchangeOrder
	require.NoError(t, db.First(&order, orderID).Error)
	require.Equal(t, "PENDING", order.Status)
}

func TestMallCancelOrder_NotFound(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)
	code, _ := cancelOrder(h, 1, 9999)
	require.Equal(t, http.StatusNotFound, code)
}

func TestMallCancelOrder_InvalidID(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/exchange-orders/abc/cancel", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	c.Set("user_id", uint64(1))
	h.CancelOrder(c)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMallCancelOrder_NoAuth(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/exchange-orders/1/cancel", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.CancelOrder(c)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// TestMallCancelOrder_ConcurrentWithPickup 同一单并发「取消 + 核销」：
// 两条路径都是 status=PENDING 的条件更新，数据库层面只可能命中一条，
// 因此必须恰好 1 成功 1 冲突；且回补只能发生一次（RETURN 条数跟着赢家走）。
func TestMallCancelOrder_ConcurrentWithPickup(t *testing.T) {
	_, db := setupMallApp(t)
	h := newMallHandler(db)

	_, body := sendCreateOrder(h, 1, `{"item_id":1,"quantity":1,"pickup_point_id":1}`)
	orderID := uint64(decodeBody(t, body)["data"].(map[string]interface{})["order_id"].(float64))

	var wg sync.WaitGroup
	var cancelCode, pickupCode int
	wg.Add(2)
	go func() {
		defer wg.Done()
		cancelCode, _ = cancelOrder(h, 1, orderID)
	}()
	go func() {
		defer wg.Done()
		pickupCode, _ = sendConfirmPickup(h, 1, orderID)
	}()
	wg.Wait()

	success := 0
	for _, code := range []int{cancelCode, pickupCode} {
		if code == http.StatusOK {
			success++
		}
	}
	require.Equal(t, 1, success, "cancel=%d pickup=%d，必须恰好 1 成功", cancelCode, pickupCode)

	var order model.ExchangeOrder
	require.NoError(t, db.First(&order, orderID).Error)
	switch order.Status {
	case "CANCELLED":
		// 取消赢：积分库存已回补，核销必须拿 409。
		require.Equal(t, http.StatusConflict, pickupCode)
		require.Equal(t, 5000, userBalance(t, db, 1))
		require.Equal(t, 100, itemStock(t, db, 1))
		require.Equal(t, int64(1), ledgerCount(t, db, 1, "RETURN"))
	case "COMPLETED":
		// 核销赢：不得有任何回补（否则等于「提了货还退积分」）。
		require.Equal(t, http.StatusConflict, cancelCode)
		require.Equal(t, 4500, userBalance(t, db, 1))
		require.Equal(t, 99, itemStock(t, db, 1))
		require.Equal(t, int64(0), ledgerCount(t, db, 1, "RETURN"))
	default:
		t.Fatalf("终态异常: %s (cancel=%d pickup=%d)", order.Status, cancelCode, pickupCode)
	}
}

// sendConfirmPickup 直接调用核销 handler（并发用例需要状态码而非断言）。
func sendConfirmPickup(h *handler.MallHandler, userID, orderID uint64) (int, []byte) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/exchange-orders/x/confirm-pickup", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(orderID, 10)}}
	c.Set("user_id", userID)
	h.ConfirmPickup(c)
	return w.Code, w.Body.Bytes()
}
