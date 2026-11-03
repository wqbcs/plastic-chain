// L3 端到端：兑换 → 自提核销，断言余额/库存/流水/订单的真实副作用。
//
// 与 L2 的关系：复用同一套 setupE2E / doJSON / stepLog / readMe / readLedger；
// 余额通过真实投递链路（预览 → 提交 → /m/login 真实登录 → 核销）补足，
// 不使用直接改库或假数据，避免"余额 500 但没有任何流水"的脏起点。
//
// 与需求描述的一处偏差（按真实设计执行，不硬造 M 端路由）：
// 兑换单的核销在代码里是 C 端归属者确认 POST /api/v1/exchange-orders/:id/confirm-pickup
// （条件更新 id + user_id + status=PENDING），不存在 M 端兑换核销路由。
// manager token 仍通过真实 /m/login 获取，用于投递核销补足余额，
// 兑换核销则验证归属者成功、他人（user2）404、重复核销 409。
package e2e

import (
	"math"
	"net/http"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// TestE2EL3 跑通兑换主链路与四类反证。
func TestE2EL3(t *testing.T) {
	engine, db := setupE2E(t)
	migrateL2Tables(t, db)
	lg := newStepLogNamed(t, "e2e_l3.log")

	const (
		user1Code = "e2e-l3-user-001"
		user2Code = "e2e-l3-user-002"
		material  = "PET"
		weightKg  = 2.0
	)

	// ===== Step 0 / 种子商品 =====
	// 商品表没有 C 端建品入口（生产走 admin），这里直接写 in-memory 库。
	// 四件商品分别覆盖：可兑换实物、余额不足、售罄、虚拟权益（不需要自提点）。
	itemMain := seedExchangeItem(t, db, "L3 可兑换实物", 50, 3, model.SupplyTypePartnerPickup)
	itemPricey := seedExchangeItem(t, db, "L3 高价实物", 100, 3, model.SupplyTypePartnerPickup)
	itemSoldOut := seedExchangeItem(t, db, "L3 售罄实物", 10, 0, model.SupplyTypePartnerPickup)
	itemVirtual := seedExchangeItem(t, db, "L3 虚拟权益", 30, 10, model.SupplyTypeVirtual)
	lg.step("step0 种子商品  main=%d(50分/库存3) pricey=%d(100分/库存3) soldout=%d(10分/库存0) virtual=%d(30分/库存10)",
		itemMain.ID, itemPricey.ID, itemSoldOut.ID, itemVirtual.ID)

	// ===== Step 1 / 用户1 登录 =====
	w1 := doJSON(t, engine, http.MethodPost, "/api/v1/auth/wechat-login", "", gin.H{"code": user1Code})
	b1 := mustStatus(t, w1, http.StatusOK, "step1 login user1")
	e1 := decodeEnvelope(t, b1, "step1 login user1")
	mustCodeZero(t, e1, "step1 login user1")
	var login1 loginData
	mustData(t, e1, &login1, "step1 login user1")
	if login1.UserID == 0 || len(login1.AccessToken) < 64 {
		t.Fatalf("step1: 登录异常 user_id=%d token_len=%d", login1.UserID, len(login1.AccessToken))
	}
	me1 := readMe(t, engine, login1.AccessToken)
	if me1.User.PointsBalance != 50 {
		t.Fatalf("step1: 起始余额=%d，期望 50", me1.User.PointsBalance)
	}
	lg.step("step1 登录 user1  status=%d user_id=%d points_balance=%d", w1.Code, login1.UserID, me1.User.PointsBalance)

	// ===== Step 2 / 投递补足余额（真实链路，不直接改库）=====
	w2 := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/preview", login1.AccessToken,
		gin.H{"input_kg": weightKg, "material_type": material})
	b2 := mustStatus(t, w2, http.StatusOK, "step2 preview")
	e2 := decodeEnvelope(t, b2, "step2 preview")
	mustCodeZero(t, e2, "step2 preview")
	var preview previewData
	mustData(t, e2, &preview, "step2 preview")
	expectedConfirmPoints := int(math.Round(preview.EstimatedPoints))

	w2b := doJSON(t, engine, http.MethodPost, "/api/v1/recycling-orders/submit", login1.AccessToken,
		gin.H{"material_type": material, "est_weight_kg": weightKg})
	b2b := mustStatus(t, w2b, http.StatusCreated, "step2 submit")
	e2b := decodeEnvelope(t, b2b, "step2 submit")
	mustCodeZero(t, e2b, "step2 submit")
	var deposit submitData
	mustData(t, e2b, &deposit, "step2 submit")

	manager, point := seedManagerAndPoint(t, db, "e2e-l3")
	w2c := doJSON(t, engine, http.MethodPost, "/api/v1/m/login", "",
		gin.H{"phone": e2eManagerPhone, "password": e2eManagerPassword})
	b2c := mustStatus(t, w2c, http.StatusOK, "step2 m-login")
	e2c := decodeEnvelope(t, b2c, "step2 m-login")
	mustCodeZero(t, e2c, "step2 m-login")
	var mLogin mLoginData
	mustData(t, e2c, &mLogin, "step2 m-login")
	if mLogin.MAdminID != manager.ID || mLogin.Role != "manager" || len(mLogin.Token) < 64 {
		t.Fatalf("step2: M 端登录异常 m_admin_id=%d(期望 %d) role=%q", mLogin.MAdminID, manager.ID, mLogin.Role)
	}

	w2d := doJSON(t, engine, http.MethodPost, "/api/v1/m/verify-delivery", mLogin.Token,
		gin.H{"verification_code": deposit.VerificationCode})
	b2d := mustStatus(t, w2d, http.StatusOK, "step2 verify")
	e2d := decodeEnvelope(t, b2d, "step2 verify")
	mustCodeZero(t, e2d, "step2 verify")
	var verified verifyData
	mustData(t, e2d, &verified, "step2 verify")
	me2 := readMe(t, engine, login1.AccessToken)
	// 首投加倍：基础分 + 等额加成（默认倍率 2）。
	wantFunded := 50 + 2*expectedConfirmPoints
	if verified.Points != expectedConfirmPoints || me2.User.PointsBalance != wantFunded {
		t.Fatalf("step2: 补足余额异常 points=%d(期望 %d) balance=%d(期望 %d)",
			verified.Points, expectedConfirmPoints, me2.User.PointsBalance, wantFunded)
	}
	lg.step("step2 投递补足  preview=%.4f→基础分 %d | submit order_id=%d | m-login status=%d m_admin_id=%d | verify=%d | balance=%d",
		preview.EstimatedPoints, expectedConfirmPoints, deposit.OrderID, w2c.Code, mLogin.MAdminID, verified.Points, me2.User.PointsBalance)

	// ===== Step 3 / 商城列表 =====
	w3 := doJSON(t, engine, http.MethodGet, "/api/v1/exchange-items?page=1&page_size=20", login1.AccessToken, nil)
	b3 := mustStatus(t, w3, http.StatusOK, "step3 list items")
	e3 := decodeEnvelope(t, b3, "step3 list items")
	mustCodeZero(t, e3, "step3 list items")
	var list itemListData
	mustData(t, e3, &list, "step3 list items")
	// 售罄商品不进 C 端列表（ListActive: stock_quantity > 0），所以 total=3。
	if list.Pagination.Total != 3 {
		t.Fatalf("step3: 列表 total=%d，期望 3（售罄商品不应出现）", list.Pagination.Total)
	}
	var listedMain *itemData
	for i := range list.Items {
		if list.Items[i].ID == itemMain.ID {
			listedMain = &list.Items[i]
		}
		if list.Items[i].ID == itemSoldOut.ID {
			t.Fatalf("step3: 售罄商品 %d 出现在可兑换列表", itemSoldOut.ID)
		}
	}
	if listedMain == nil {
		t.Fatalf("step3: 可兑换商品 %d 不在列表中；items=%+v", itemMain.ID, list.Items)
	}
	if listedMain.RequiredPoints != 50 || listedMain.StockQuantity != 3 ||
		listedMain.SupplyType != model.SupplyTypePartnerPickup ||
		listedMain.StockStatus != model.StockStatusLow {
		t.Fatalf("step3: 列表字段异常 %+v", *listedMain)
	}
	lg.step("step3 商城列表  status=%d total=%d main{required_points=%d stock=%d supply_type=%s stock_status=%s}",
		w3.Code, list.Pagination.Total, listedMain.RequiredPoints, listedMain.StockQuantity,
		listedMain.SupplyType, listedMain.StockStatus)

	// ===== Step 4 / 商品详情 =====
	w4 := doJSON(t, engine, http.MethodGet, "/api/v1/exchange-items/"+u64s(itemMain.ID), login1.AccessToken, nil)
	b4 := mustStatus(t, w4, http.StatusOK, "step4 item detail")
	e4 := decodeEnvelope(t, b4, "step4 item detail")
	mustCodeZero(t, e4, "step4 item detail")
	var detail itemDetailData
	mustData(t, e4, &detail, "step4 item detail")
	if detail.Item.ID != itemMain.ID || detail.Item.RequiredPoints != 50 || detail.Item.StockQuantity != 3 {
		t.Fatalf("step4: 详情字段异常 %+v", detail.Item)
	}
	lg.step("step4 商品详情  status=%d item{id=%d name=%q required_points=%d stock=%d supply_type=%s}",
		w4.Code, detail.Item.ID, detail.Item.Name, detail.Item.RequiredPoints,
		detail.Item.StockQuantity, detail.Item.SupplyType)

	// ===== Step 5 / 兑换下单（PARTNER_PICKUP + 真实点位）=====
	w5 := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/create", login1.AccessToken,
		gin.H{"item_id": itemMain.ID, "quantity": 1, "pickup_point_id": point.ID})
	b5 := mustStatus(t, w5, http.StatusCreated, "step5 create order")
	e5 := decodeEnvelope(t, b5, "step5 create order")
	mustCodeZero(t, e5, "step5 create order")
	var order1 orderData
	mustData(t, e5, &order1, "step5 create order")
	if order1.OrderID == 0 || order1.Status != "PENDING" || order1.PointsSpent != 50 {
		t.Fatalf("step5: 订单响应异常 %+v；body=%s", order1, b5)
	}
	if len(order1.SelfPickupCode) != 12 {
		t.Fatalf("step5: 自提码长度=%d(%q)，期望 12 位", len(order1.SelfPickupCode), order1.SelfPickupCode)
	}

	// 库内核对：自提码一致、点位写入、金额=单价×数量、库存减 1。
	var dbOrder model.ExchangeOrder
	if err := db.First(&dbOrder, order1.OrderID).Error; err != nil {
		t.Fatalf("step5: 读订单失败: %v", err)
	}
	if dbOrder.SelfPickupCode != order1.SelfPickupCode {
		t.Fatalf("step5: 库内自提码 %q 与响应 %q 不一致", dbOrder.SelfPickupCode, order1.SelfPickupCode)
	}
	if dbOrder.PickupPointID != point.ID || dbOrder.TotalPoints != 50 || dbOrder.Quantity != 1 {
		t.Fatalf("step5: 订单落库异常 point=%d total=%d qty=%d", dbOrder.PickupPointID, dbOrder.TotalPoints, dbOrder.Quantity)
	}
	me5 := readMe(t, engine, login1.AccessToken)
	if me5.User.PointsBalance != wantFunded-50 {
		t.Fatalf("step5: 余额=%d，期望 %d（%d-50）", me5.User.PointsBalance, wantFunded-50, wantFunded)
	}
	var itemAfter model.ExchangeItem
	if err := db.First(&itemAfter, itemMain.ID).Error; err != nil {
		t.Fatalf("step5: 读商品失败: %v", err)
	}
	if itemAfter.StockQuantity != 2 {
		t.Fatalf("step5: 商品库存=%d，期望 2", itemAfter.StockQuantity)
	}
	// SPEND 流水：金额为负、balance_after 与真实余额一致、source 指向订单号。
	ledger5 := readLedger(t, engine, login1.AccessToken)
	var spend *ledgerItem
	for i := range ledger5.Items {
		if ledger5.Items[i].SourceType == "EXCHANGE" {
			spend = &ledger5.Items[i]
		}
	}
	if spend == nil {
		t.Fatalf("step5: 缺 EXCHANGE 流水；items=%+v", ledger5.Items)
	}
	if spend.Type != "SPEND" || spend.Amount != -50 || spend.SourceID != order1.OrderNo || spend.Status != "SETTLED" {
		t.Fatalf("step5: SPEND 流水异常 %+v", *spend)
	}
	if spend.BalanceAfter != me5.User.PointsBalance {
		t.Fatalf("step5: 流水 balance_after=%d 与余额 %d 不一致", spend.BalanceAfter, me5.User.PointsBalance)
	}
	lg.step("step5 兑换下单  status=%d order_id=%d order_no=%s pickup_code=%s points_spent=%d | balance=%d stock=%d | SPEND amount=%d balance_after=%d source_id=%s",
		w5.Code, order1.OrderID, order1.OrderNo, order1.SelfPickupCode, order1.PointsSpent,
		me5.User.PointsBalance, itemAfter.StockQuantity, spend.Amount, spend.BalanceAfter, spend.SourceID)

	// ===== Step 6 / 归属者核销 + 重复核销 =====
	w6 := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/"+u64s(order1.OrderID)+"/confirm-pickup",
		login1.AccessToken, nil)
	b6 := mustStatus(t, w6, http.StatusOK, "step6 confirm pickup")
	e6 := decodeEnvelope(t, b6, "step6 confirm pickup")
	mustCodeZero(t, e6, "step6 confirm pickup")
	var confirmed confirmData
	mustData(t, e6, &confirmed, "step6 confirm pickup")
	if confirmed.OrderID != order1.OrderID || confirmed.Status != "COMPLETED" {
		t.Fatalf("step6: 核销响应异常 %+v", confirmed)
	}
	db.First(&dbOrder, order1.OrderID)
	if dbOrder.Status != "COMPLETED" || dbOrder.CompletedAt == nil {
		t.Fatalf("step6: 库内订单未完成 status=%q completed_at=%v", dbOrder.Status, dbOrder.CompletedAt)
	}

	w6b := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/"+u64s(order1.OrderID)+"/confirm-pickup",
		login1.AccessToken, nil)
	b6b := mustStatus(t, w6b, http.StatusConflict, "step6b confirm pickup again")
	e6b := decodeEnvelope(t, b6b, "step6b confirm pickup again")
	if e6b.Message != "order_not_pending" {
		t.Fatalf("step6b: 重复核销 message=%q，期望 order_not_pending", e6b.Message)
	}
	lg.step("step6 核销  first=%d status=%s | repeat=%d message=%s",
		w6.Code, confirmed.Status, w6b.Code, e6b.Message)

	// ===== Step 7 / 反证：余额不足（四者不变）=====
	beforeBalance := readMe(t, engine, login1.AccessToken).User.PointsBalance
	beforeOrders := countExchangeOrders(t, db)
	beforeLedger := len(readLedger(t, engine, login1.AccessToken).Items)
	var itemPriceyBefore model.ExchangeItem
	db.First(&itemPriceyBefore, itemPricey.ID)

	w7 := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/create", login1.AccessToken,
		gin.H{"item_id": itemPricey.ID, "quantity": 1, "pickup_point_id": point.ID})
	b7 := mustStatus(t, w7, http.StatusConflict, "step7 insufficient points")
	e7 := decodeEnvelope(t, b7, "step7 insufficient points")
	if e7.Message != "insufficient_points" {
		t.Fatalf("step7: message=%q，期望 insufficient_points", e7.Message)
	}
	afterPrices := readMe(t, engine, login1.AccessToken).User.PointsBalance
	var itemPriceyAfter model.ExchangeItem
	db.First(&itemPriceyAfter, itemPricey.ID)
	afterOrders := countExchangeOrders(t, db)
	afterLedger := len(readLedger(t, engine, login1.AccessToken).Items)
	if afterPrices != beforeBalance || itemPriceyAfter.StockQuantity != itemPriceyBefore.StockQuantity ||
		afterOrders != beforeOrders || afterLedger != beforeLedger {
		t.Fatalf("step7: 409 后状态被改动 balance %d→%d stock %d→%d orders %d→%d ledger %d→%d",
			beforeBalance, afterPrices, itemPriceyBefore.StockQuantity, itemPriceyAfter.StockQuantity,
			beforeOrders, afterOrders, beforeLedger, afterLedger)
	}
	lg.step("step7 反证(余额不足)  status=%d msg=%s | balance=%d stock=%d orders=%d ledger=%d（全部不变）",
		w7.Code, e7.Message, afterPrices, itemPriceyAfter.StockQuantity, afterOrders, afterLedger)

	// ===== Step 8 / 反证：库存不足（售罄）=====
	beforeOrders = countExchangeOrders(t, db)
	beforeLedger = len(readLedger(t, engine, login1.AccessToken).Items)
	beforeBalance = readMe(t, engine, login1.AccessToken).User.PointsBalance

	w8 := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/create", login1.AccessToken,
		gin.H{"item_id": itemSoldOut.ID, "quantity": 1, "pickup_point_id": point.ID})
	b8 := mustStatus(t, w8, http.StatusConflict, "step8 insufficient stock")
	e8 := decodeEnvelope(t, b8, "step8 insufficient stock")
	if e8.Message != "insufficient_stock" {
		t.Fatalf("step8: message=%q，期望 insufficient_stock", e8.Message)
	}
	var ordersForSoldOut int64
	if err := db.Model(&model.ExchangeOrder{}).Where("item_id = ?", itemSoldOut.ID).Count(&ordersForSoldOut).Error; err != nil {
		t.Fatalf("step8: 统计订单失败: %v", err)
	}
	if ordersForSoldOut != 0 {
		t.Fatalf("step8: 售罄商品产生了 %d 条订单", ordersForSoldOut)
	}
	afterBalance := readMe(t, engine, login1.AccessToken).User.PointsBalance
	afterOrders = countExchangeOrders(t, db)
	afterLedger = len(readLedger(t, engine, login1.AccessToken).Items)
	if afterBalance != beforeBalance || afterOrders != beforeOrders || afterLedger != beforeLedger {
		t.Fatalf("step8: 库存 409 后状态被改动 balance %d→%d orders %d→%d ledger %d→%d",
			beforeBalance, afterBalance, beforeOrders, afterOrders, beforeLedger, afterLedger)
	}
	var soldOutNow model.ExchangeItem
	db.First(&soldOutNow, itemSoldOut.ID)
	lg.step("step8 反证(库存不足)  status=%d msg=%s | stock=%d orders_for_item=%d balance=%d orders=%d ledger=%d（全部不变）",
		w8.Code, e8.Message, soldOutNow.StockQuantity, ordersForSoldOut, afterBalance, afterOrders, afterLedger)

	// ===== Step 9 / VIRTUAL 不带自提点可兑换，且跨账号核销 404 =====
	w9 := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/create", login1.AccessToken,
		gin.H{"item_id": itemVirtual.ID, "quantity": 1})
	b9 := mustStatus(t, w9, http.StatusCreated, "step9 create virtual order")
	e9 := decodeEnvelope(t, b9, "step9 create virtual order")
	mustCodeZero(t, e9, "step9 create virtual order")
	var orderVirtual orderData
	mustData(t, e9, &orderVirtual, "step9 create virtual order")
	if orderVirtual.OrderID == 0 || orderVirtual.PointsSpent != 30 || len(orderVirtual.SelfPickupCode) != 12 {
		t.Fatalf("step9: 虚拟订单响应异常 %+v", orderVirtual)
	}
	var dbVirtual model.ExchangeOrder
	if err := db.First(&dbVirtual, orderVirtual.OrderID).Error; err != nil {
		t.Fatalf("step9: 读虚拟订单失败: %v", err)
	}
	if dbVirtual.PickupPointID != 0 || dbVirtual.Status != "PENDING" {
		t.Fatalf("step9: 虚拟订单落库异常 point_id=%d status=%q", dbVirtual.PickupPointID, dbVirtual.Status)
	}
	me9 := readMe(t, engine, login1.AccessToken)
	if me9.User.PointsBalance != wantFunded-50-30 {
		t.Fatalf("step9: 余额=%d，期望 %d", me9.User.PointsBalance, wantFunded-50-30)
	}
	lg.step("step9 虚拟权益下单  status=%d order_id=%d pickup_point_id=%d pickup_code=%s balance=%d",
		w9.Code, orderVirtual.OrderID, dbVirtual.PickupPointID, orderVirtual.SelfPickupCode, me9.User.PointsBalance)

	// 第二个真实 C 端账号（wechat-login 共 2 次，恰好用满 burst=2 的突发额度）。
	w9b := doJSON(t, engine, http.MethodPost, "/api/v1/auth/wechat-login", "", gin.H{"code": user2Code})
	b9b := mustStatus(t, w9b, http.StatusOK, "step9b login user2")
	e9b := decodeEnvelope(t, b9b, "step9b login user2")
	mustCodeZero(t, e9b, "step9b login user2")
	var login2 loginData
	mustData(t, e9b, &login2, "step9b login user2")
	if login2.UserID == 0 || login2.UserID == login1.UserID {
		t.Fatalf("step9b: 第二账号异常 user_id=%d", login2.UserID)
	}

	w9c := doJSON(t, engine, http.MethodPost, "/api/v1/exchange-orders/"+u64s(orderVirtual.OrderID)+"/confirm-pickup",
		login2.AccessToken, nil)
	b9c := mustStatus(t, w9c, http.StatusNotFound, "step9c cross-account confirm")
	e9c := decodeEnvelope(t, b9c, "step9c cross-account confirm")
	if e9c.Message != "order not found" {
		t.Fatalf("step9c: message=%q，期望 order not found（不泄露订单存在性）", e9c.Message)
	}
	db.First(&dbVirtual, orderVirtual.OrderID)
	if dbVirtual.Status != "PENDING" {
		t.Fatalf("step9c: 跨账号核销后订单状态=%q，期望仍为 PENDING", dbVirtual.Status)
	}
	lg.step("step9b/9c 反证(跨账号)  user2_id=%d confirm_status=%d msg=%s | 订单仍=%s",
		login2.UserID, w9c.Code, e9c.Message, dbVirtual.Status)
}

// ===== 种子与响应结构 =====

func seedExchangeItem(t *testing.T, db *gorm.DB, name string, points, stock int, supplyType string) *model.ExchangeItem {
	t.Helper()
	item := &model.ExchangeItem{
		SpuID:          uint(1000 + stock),
		SkuID:          uint(2000 + points),
		Name:           name,
		Description:    name + "（E2E 种子）",
		RequiredPoints: points,
		StockQuantity:  stock,
		SupplyType:     supplyType,
		IsActive:       true,
		Category:       "OFFICE",
	}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("seed exchange item %q: %v", name, err)
	}
	return item
}

func countExchangeOrders(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	if err := db.Model(&model.ExchangeOrder{}).Count(&n).Error; err != nil {
		t.Fatalf("count exchange orders: %v", err)
	}
	return n
}

type itemData struct {
	ID             uint64 `json:"id"`
	Name           string `json:"name"`
	RequiredPoints int    `json:"required_points"`
	StockQuantity  int    `json:"stock_quantity"`
	SupplyType     string `json:"supply_type"`
	StockStatus    string `json:"stock_status"`
	IsActive       bool   `json:"is_active"`
}

type itemListData struct {
	Items      []itemData `json:"items"`
	Pagination struct {
		Page     int   `json:"page"`
		PageSize int   `json:"page_size"`
		Total    int64 `json:"total"`
	} `json:"pagination"`
}

type itemDetailData struct {
	Item itemData `json:"item"`
}

type orderData struct {
	OrderID        uint64 `json:"order_id"`
	OrderNo        string `json:"order_no"`
	Status         string `json:"status"`
	SelfPickupCode string `json:"self_pickup_code"`
	PointsSpent    int    `json:"points_spent"`
}

type confirmData struct {
	OrderID uint64 `json:"order_id"`
	Status  string `json:"status"`
}

func u64s(v uint64) string { return strconv.FormatUint(v, 10) }
