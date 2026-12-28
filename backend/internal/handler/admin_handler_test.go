package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminApp(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	os.Setenv("CERT_SEAL_KEY", "test-cert-seal-key-32-chars-min!!")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	// In-memory SQLite requires single-connection mode so all repos share
	// the same database file; otherwise each repo gets its own ephemeral DB
	// and tables created during AutoMigrate are invisible to later queries.
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.SysConfig{},
		&model.RecoveryPoint{},
		&model.ExchangeItem{},
		&model.ExchangeOrder{},
		&model.RecyclingOrder{},
		&model.Product{},
		&model.AuditLog{},
		&model.Challenge{},
		&model.PointsTransaction{},
		&model.BatchPassport{},
	))

	// Seed data
	db.Create(&model.User{OpenID: "o1", Nickname: "Admin", PointsBalance: 1000})
	db.Create(&model.SysConfig{ConfigKey: "carbon.wellbeing.api_key", ConfigValue: "open-secret-key"})
	db.Create(&model.RecoveryPoint{Name: "RP-1"})
	db.Create(&model.ExchangeItem{Name: "Item1", RequiredPoints: 100, StockQuantity: 50, SupplyType: model.SupplyTypePartnerPickup, IsActive: true})

	r := app.BuildApp(db)
	adminToken, err := jwt.GenerateAccessToken(1, "admin")
	require.NoError(t, err)
	return r, adminToken
}

func TestAdminGetDashboard(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	// Dashboard should return key fields
	require.Contains(t, body, "data")
	data := body["data"].(map[string]any)
	require.Contains(t, data, "total_users")
	require.Contains(t, data, "total_recycled_kg")
	// 核验漏斗：字段必须在，否则前端只能退回那张没有信息量的「运营概览」柱图。
	// 这里允许 null（取数失败）与 map（取数成功）两种形态，前端据此区分「没取到」与「全为 0」。
	require.Contains(t, data, "order_status_counts")
}

func TestAdminListRecoveryPoints(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recovery-points", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	points, ok := data["recovery_points"].([]any)
	require.True(t, ok)
	require.GreaterOrEqual(t, len(points), 1)
}

func TestAdminListConfigs(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/configs", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	configs, ok := data["configs"].([]any)
	require.True(t, ok)
	require.GreaterOrEqual(t, len(configs), 1)
}

func TestAdminUpdateConfig(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	body := `{"value": "new-api-key"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/configs/carbon.wellbeing.api_key", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "new-api-key", data["value"])
}

func TestAdminCreateItem(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	body := `{"name":"NewItem","required_points":500,"stock_quantity":20,"supply_type":"PARTNER_PICKUP","category":"test"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	item := resp["data"].(map[string]any)["item"].(map[string]any)
	require.Equal(t, "NewItem", item["name"])
	require.Equal(t, "PARTNER_PICKUP", item["supply_type"])
	require.Equal(t, "sufficient", item["stock_status"], "库存 20 应按阈值派生为 sufficient")
}

func TestAdminCreateItemKeepsCategoryL2AndMaterial(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	body := `{"name":"文创杯垫","required_points":300,"stock_quantity":8,"supply_type":"PARTNER_PICKUP","category":"ART","category_l2":"COASTER","material":"100%再生PET"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	item := resp["data"].(map[string]any)["item"].(map[string]any)
	// 二级类目参与 C 端 CO-2 筛选，物料决定无图占位文案：丢字段 = 后台建的商品永远缺这两样。
	require.Equal(t, "COASTER", item["category_l2"])
	require.Equal(t, "100%再生PET", item["material"])
}

func TestAdminCreateItemWithoutMaterialKeepsDBDefault(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	body := `{"name":"无物料商品","required_points":120,"stock_quantity":5,"supply_type":"VIRTUAL"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	item := resp["data"].(map[string]any)["item"].(map[string]any)
	// 空串不能覆盖库里的默认值：占位标签会因此白掉一块。
	require.NotEmpty(t, item["material"], "未填物料时应保留默认值，而不是写空串")
}

func TestAdminCreateItemRequiresSupplyType(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	body := `{"name":"NoSupplyType","required_points":500,"stock_quantity":20}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code, "缺失 supply_type 必须拒绝，不能落默认值")
}

func TestAdminCreateItemRejectsSelfOp(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	body := `{"name":"SelfOp","required_points":500,"stock_quantity":20,"supply_type":"SELF_OP"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code, "SELF_OP 在采购/成本台账落地前禁止创建")
}

func TestAdminCreateItemMissingName(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	body := `{"required_points":500,"stock_quantity":20}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAdminListItems(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/exchange-items", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestAdminUpdateItem(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	// First create an item
	createBody := `{"name":"UpdateTest","required_points":100,"stock_quantity":10,"supply_type":"VIRTUAL"}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Authorization", "Bearer "+adminToken)
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	// Get the item ID from response
	var createResp map[string]any
	json.Unmarshal(createW.Body.Bytes(), &createResp)
	item := createResp["data"].(map[string]any)["item"].(map[string]any)
	itemID := int(item["id"].(float64))

	// Update it
	updateBody := `{"name":"UpdatedItem","required_points":200}`
	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/exchange-items/"+string(rune('0'+itemID)), bytes.NewBufferString(updateBody))
	updateReq.Header.Set("Content-Type", "application/json")
	updateReq.Header.Set("Authorization", "Bearer "+adminToken)
	updateW := httptest.NewRecorder()
	r.ServeHTTP(updateW, updateReq)

	require.Equal(t, http.StatusOK, updateW.Code)
}

func TestAdminUpdateItemRejectsSelfOpBypass(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	createBody := `{"name":"BypassTest","required_points":100,"stock_quantity":10,"supply_type":"VIRTUAL"}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Authorization", "Bearer "+adminToken)
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	var createResp map[string]any
	require.NoError(t, json.Unmarshal(createW.Body.Bytes(), &createResp))
	itemID := int(createResp["data"].(map[string]any)["item"].(map[string]any)["id"].(float64))

	updateBody := `{"supply_type":"SELF_OP"}`
	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/exchange-items/"+strconv.Itoa(itemID), bytes.NewBufferString(updateBody))
	updateReq.Header.Set("Content-Type", "application/json")
	updateReq.Header.Set("Authorization", "Bearer "+adminToken)
	updateW := httptest.NewRecorder()
	r.ServeHTTP(updateW, updateReq)

	require.Equal(t, http.StatusBadRequest, updateW.Code, "更新接口不能绕过 SELF_OP 禁令")
}

func TestAdminDeleteItem(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	// Create an item first
	createBody := `{"name":"DeleteTest","required_points":50,"stock_quantity":5,"supply_type":"PARTNER_PICKUP"}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/exchange-items", bytes.NewBufferString(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Authorization", "Bearer "+adminToken)
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	// Get the item ID from response
	var createResp map[string]any
	json.Unmarshal(createW.Body.Bytes(), &createResp)
	item := createResp["data"].(map[string]any)["item"].(map[string]any)
	itemID := int(item["id"].(float64))

	// Delete it
	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/exchange-items/"+string(rune('0'+itemID)), nil)
	deleteReq.Header.Set("Authorization", "Bearer "+adminToken)
	deleteW := httptest.NewRecorder()
	r.ServeHTTP(deleteW, deleteReq)

	require.Equal(t, http.StatusOK, deleteW.Code)
}

func TestAdminListOrders(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestAdminListRecyclingOrders(t *testing.T) {
	r, adminToken := setupAdminApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recycling-orders", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestAdminMissingAuth(t *testing.T) {
	r, _ := setupAdminApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}
