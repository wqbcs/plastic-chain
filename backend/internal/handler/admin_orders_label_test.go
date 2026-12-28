package handler_test

// 后台兑换订单列表的「人读字段」护栏。
//
// 原先前端直接渲染 user_id / item_id，运营看到的是「用户 68 / 商品 1」。
// 这里锁定三件事：有标签时按 id 对上、缺标签时不伪造、联表失败时整页不塌。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
)

func newAdminOrdersRouter(t *testing.T, repo *mockExchangeOrderRepo) http.Handler {
	t.Helper()
	return newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		repo,
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
}

func fetchAdminOrders(t *testing.T, r http.Handler) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders", nil)
	req.Header.Set("Authorization", "Bearer "+withAuth(t))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp["data"].(map[string]any)
}

// TestAdminListOrders_EnrichesUserAndItemNames 锁住主路径：
// 订单 1 ↔ 昵称/商品名按 id 正确对上，且 ID 仍保留供追溯。
func TestAdminListOrders_EnrichesUserAndItemNames(t *testing.T) {
	repo := &mockExchangeOrderRepo{
		orders: []model.ExchangeOrder{
			{ID: 11, OrderNo: "ORD-011", UserID: 68, ItemID: 1, Quantity: 1, TotalPoints: 50, Status: "CANCELLED"},
			{ID: 12, OrderNo: "ORD-012", UserID: 7, ItemID: 2, Quantity: 1, TotalPoints: 260, Status: "PENDING"},
		},
		labels: map[uint64]dto.ExchangeOrderLabel{
			11: {UserNickname: "塑料瓶猎人", ItemName: "再生塑料钥匙扣"},
			12: {UserNickname: "小林爱回收", ItemName: "桌面收纳盒"},
		},
	}

	data := fetchAdminOrders(t, newAdminOrdersRouter(t, repo))
	items := data["items"].([]any)
	require.Len(t, items, 2)

	first := items[0].(map[string]any)
	require.Equal(t, "塑料瓶猎人", first["user_nickname"])
	require.Equal(t, "再生塑料钥匙扣", first["item_name"])
	require.Equal(t, float64(68), first["user_id"], "ID 必须保留：昵称会改名，ID 才是追溯凭据")
	require.Equal(t, float64(1), first["item_id"])
	require.Equal(t, "ORD-011", first["order_no"])
	require.Equal(t, float64(50), first["total_points"])

	second := items[1].(map[string]any)
	require.Equal(t, "桌面收纳盒", second["item_name"])
}

// TestAdminListOrders_NoLabelFallsBackToEmpty 锁住「不伪造」：
// 标签缺失（用户或商品已删）时字段为空串，前端据此回落成「用户 #12」，
// 绝不能凭空拼一个看起来像真实昵称的东西。
func TestAdminListOrders_NoLabelFallsBackToEmpty(t *testing.T) {
	repo := &mockExchangeOrderRepo{
		orders: []model.ExchangeOrder{{ID: 21, OrderNo: "ORD-021", UserID: 999, ItemID: 888, Status: "PENDING"}},
	}

	data := fetchAdminOrders(t, newAdminOrdersRouter(t, repo))
	first := data["items"].([]any)[0].(map[string]any)
	require.Equal(t, "", first["user_nickname"])
	require.Equal(t, "", first["item_name"])
	require.Equal(t, float64(999), first["user_id"])
}

// TestAdminListOrders_LabelFailureDegrades 锁住降级：
// 昵称联表失败不能把整页打成 500——订单的 id/状态/积分本来就在手，
// 辅助列缺了要照常出单。
func TestAdminListOrders_LabelFailureDegrades(t *testing.T) {
	repo := &mockExchangeOrderRepo{
		orders:   []model.ExchangeOrder{{ID: 31, OrderNo: "ORD-031", UserID: 68, ItemID: 1, Status: "PENDING"}},
		labelErr: http.ErrAbortHandler,
	}

	data := fetchAdminOrders(t, newAdminOrdersRouter(t, repo))
	items := data["items"].([]any)
	require.Len(t, items, 1)
	first := items[0].(map[string]any)
	require.Equal(t, "ORD-031", first["order_no"])
	require.Equal(t, "", first["user_nickname"])
}
