package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/require"
)

// ---------- mock types ----------

type mockRecyclingOrderRepo struct {
	orders           []model.RecyclingOrder
	pendingCount     int64
	listByStatusErr  error
	countPendingErr  error
	countByStatusErr error
	listRecentErr    error
}

func (m *mockRecyclingOrderRepo) ListByStatus(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	if m.listByStatusErr != nil {
		return nil, 0, m.listByStatusErr
	}
	var result []model.RecyclingOrder
	for _, o := range m.orders {
		if status == "" || o.Status == status {
			result = append(result, o)
		}
	}
	total := int64(len(result))
	start := (page - 1) * pageSize
	if start > len(result) {
		start = len(result)
	}
	end := start + pageSize
	if end > len(result) {
		end = len(result)
	}
	return result[start:end], total, nil
}

func (m *mockRecyclingOrderRepo) CountPending() (int64, error) {
	return m.pendingCount, m.countPendingErr
}

// CountByStatus 由 orders 里实际存在的状态算出来，而不是单独塞一份 map：
// 这样「漏斗各段之和不等于总单数」这种不一致在测试里自己就会暴露。
func (m *mockRecyclingOrderRepo) CountByStatus() (map[string]int64, error) {
	if m.countByStatusErr != nil {
		return nil, m.countByStatusErr
	}
	out := make(map[string]int64)
	for _, o := range m.orders {
		out[o.Status]++
	}
	return out, nil
}

// CountByDataSource 与真实仓储同样把空值折算成 REAL：测试里塞一个没设
// DataSource 的订单（等于真实建单路径），它必须出现在 REAL 这一桶里，
// 而不是跑到一个叫 "" 的第三桶去 —— 后者会让口径说明少算一单而不报警。
func (m *mockRecyclingOrderRepo) CountByDataSource() (map[string]int64, error) {
	out := make(map[string]int64)
	for _, o := range m.orders {
		ds := o.DataSource
		if ds == "" {
			ds = model.DataSourceReal
		}
		out[ds]++
	}
	return out, nil
}

// CountByStatusForSource 与 CountByDataSource 用同一套空值折算，保证
// 「按来源分桶的总和」与「按来源过滤后分状态的总和」永远对得上。
func (m *mockRecyclingOrderRepo) CountByStatusForSource(source string) (map[string]int64, error) {
	out := make(map[string]int64)
	for _, o := range m.orders {
		ds := o.DataSource
		if ds == "" {
			ds = model.DataSourceReal
		}
		if ds == source {
			out[o.Status]++
		}
	}
	return out, nil
}

// ListRecent 按「后加入的在前」返回：mock 里 orders 的顺序就是创建顺序，
// 真实仓储按 created_at DESC，这里用倒序模拟同一个语义。
func (m *mockRecyclingOrderRepo) ListRecent(limit int) ([]model.RecyclingOrder, error) {
	if m.listRecentErr != nil {
		return nil, m.listRecentErr
	}
	if limit <= 0 {
		limit = 5
	}
	out := make([]model.RecyclingOrder, 0, limit)
	for i := len(m.orders) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, m.orders[i])
	}
	return out, nil
}

// ListRiskOrders 与真实仓储同语义：level 为空只返回非 OK，否则按等级过滤。
func (m *mockRecyclingOrderRepo) ListRiskOrders(level string, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	var result []model.RecyclingOrder
	for _, o := range m.orders {
		if level == "" {
			if o.RiskLevel != "OK" {
				result = append(result, o)
			}
		} else if o.RiskLevel == level {
			result = append(result, o)
		}
	}
	total := int64(len(result))
	start := (page - 1) * pageSize
	if start > len(result) {
		start = len(result)
	}
	end := start + pageSize
	if end > len(result) {
		end = len(result)
	}
	return result[start:end], total, nil
}

// CountRiskByLevel 按 RiskLevel 分组计数，与 CountByStatus 同样由 orders 实算。
func (m *mockRecyclingOrderRepo) CountRiskByLevel() (map[string]int64, error) {
	out := make(map[string]int64)
	for _, o := range m.orders {
		lv := o.RiskLevel
		if lv == "" {
			lv = "OK"
		}
		out[lv]++
	}
	return out, nil
}

type mockExchangeItemRepo struct {
	items     map[uint64]*model.ExchangeItem
	nextID    uint64
	filterErr error
	createErr error
	updateErr error
	deleteErr error
}

func newMockExchangeItemRepo() *mockExchangeItemRepo {
	return &mockExchangeItemRepo{items: make(map[uint64]*model.ExchangeItem)}
}

func (m *mockExchangeItemRepo) ListAdminFilter(q dto.ListQuery) ([]model.ExchangeItem, int64, error) {
	if m.filterErr != nil {
		return nil, 0, m.filterErr
	}
	var items []model.ExchangeItem
	for _, it := range m.items {
		items = append(items, *it)
	}
	total := int64(len(items))
	return items, total, nil
}

func (m *mockExchangeItemRepo) Create(item *model.ExchangeItem) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.nextID++
	item.ID = m.nextID
	m.items[m.nextID] = item
	return nil
}

func (m *mockExchangeItemRepo) Update(id uint64, changes map[string]interface{}) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	it, ok := m.items[id]
	if !ok {
		return nil // no-op for non-existent
	}
	if v, ok := changes["name"]; ok {
		it.Name = v.(string)
	}
	if v, ok := changes["required_points"]; ok {
		switch val := v.(type) {
		case int:
			it.RequiredPoints = val
		case float64:
			it.RequiredPoints = int(val)
		}
	}
	if v, ok := changes["stock_quantity"]; ok {
		switch val := v.(type) {
		case int:
			it.StockQuantity = val
		case float64:
			it.StockQuantity = int(val)
		}
	}
	if v, ok := changes["category"]; ok {
		it.Category = v.(string)
	}
	if v, ok := changes["description"]; ok {
		it.Description = v.(string)
	}
	if v, ok := changes["image_url"]; ok {
		it.ImageURL = v.(string)
	}
	if v, ok := changes["sort_order"]; ok {
		switch val := v.(type) {
		case int:
			it.SortOrder = val
		case float64:
			it.SortOrder = int(val)
		}
	}
	return nil
}

func (m *mockExchangeItemRepo) Delete(id uint64) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	delete(m.items, id)
	return nil
}

func (m *mockExchangeItemRepo) FindByID(id uint64) (*model.ExchangeItem, error) {
	it, ok := m.items[id]
	if !ok {
		return nil, errcode.ErrNotFound
	}
	return it, nil
}

func (m *mockExchangeItemRepo) CountAll() (int64, error) {
	return int64(len(m.items)), nil
}

type mockExchangeOrderRepo struct {
	orders  []model.ExchangeOrder
	listErr error
	// labels 让测试控制「补昵称/商品名」这一步的返回值；labelErr 演练降级路径。
	labels   map[uint64]dto.ExchangeOrderLabel
	labelErr error
}

func (m *mockExchangeOrderRepo) ListAllFilter(q dto.ListQuery) ([]model.ExchangeOrder, int64, error) {
	if m.listErr != nil {
		return nil, 0, m.listErr
	}
	return m.orders, int64(len(m.orders)), nil
}

func (m *mockExchangeOrderRepo) LabelsByOrderIDs(ids []uint64) (map[uint64]dto.ExchangeOrderLabel, error) {
	if m.labelErr != nil {
		return nil, m.labelErr
	}
	if m.labels != nil {
		return m.labels, nil
	}
	return map[uint64]dto.ExchangeOrderLabel{}, nil
}

func (m *mockExchangeOrderRepo) CountAll() (int64, error) {
	return int64(len(m.orders)), nil
}

type mockRecoveryPointRepo struct {
	points    []model.RecoveryPoint
	listErr   error
	createErr error
}

func (m *mockRecoveryPointRepo) ListActive() ([]model.RecoveryPoint, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.points, nil
}

// AdminList 后台必须能列到停用的点位（否则停用即不可逆，没有恢复入口）。
func (m *mockRecoveryPointRepo) AdminList(page, pageSize int) ([]model.RecoveryPoint, int64, error) {
	if m.listErr != nil {
		return nil, 0, m.listErr
	}
	return m.points, int64(len(m.points)), nil
}

func (m *mockRecoveryPointRepo) FindByID(id uint64) (*model.RecoveryPoint, error) {
	for i := range m.points {
		if m.points[i].ID == id {
			return &m.points[i], nil
		}
	}
	return nil, errcode.ErrNotFound
}

func (m *mockRecoveryPointRepo) UpdateFields(id uint64, changes map[string]interface{}) error {
	for i := range m.points {
		if m.points[i].ID != id {
			continue
		}
		if s, ok := changes["status"].(string); ok {
			m.points[i].Status = s
		}
		return nil
	}
	return errcode.ErrNotFound
}

func (m *mockRecoveryPointRepo) CreatePoint(point *model.RecoveryPoint) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.points = append(m.points, *point)
	return nil
}

type mockSysConfigRepo struct {
	configs   []model.SysConfig
	listErr   error
	updateErr error
}

func (m *mockSysConfigRepo) ListAll() ([]model.SysConfig, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.configs, nil
}

func (m *mockSysConfigRepo) UpdateByKey(key, value string) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	for i, c := range m.configs {
		if c.ConfigKey == key {
			m.configs[i].ConfigValue = value
			return nil
		}
	}
	// Insert new config
	m.configs = append(m.configs, model.SysConfig{ConfigKey: key, ConfigValue: value})
	return nil
}

type mockDashboardSvc struct {
	snapshot *service.DashboardSnapshot
	buildErr error
}

func (m *mockDashboardSvc) BuildSnapshot() (*service.DashboardSnapshot, error) {
	if m.buildErr != nil {
		return nil, m.buildErr
	}
	return m.snapshot, nil
}

// ---------- router setup ----------

func newTestRouter(t *testing.T, h *handler.AdminHandler) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	v1.GET("/admin/dashboard", h.GetDashboard)
	v1.GET("/admin/recovery-points", h.ListRecoveryPoints)
	v1.GET("/admin/configs", h.ListConfigs)
	v1.PUT("/admin/configs/:key", h.UpdateConfig)
	v1.GET("/admin/exchange-items", h.ListAdminItems)
	v1.POST("/admin/exchange-items", h.CreateItem)
	v1.PUT("/admin/exchange-items/:id", h.UpdateItem)
	v1.DELETE("/admin/exchange-items/:id", h.DeleteItem)
	v1.GET("/admin/orders", h.ListOrders)
	v1.GET("/admin/recycling-orders", h.ListRecyclingOrders)
	v1.GET("/admin/recycling-orders/risk", h.ListRiskOrders)
	v1.GET("/admin/recycling-orders/risk/overview", h.RiskOverview)
	return r
}

func adminTokenOrFatal(t *testing.T) string {
	t.Helper()
	tok, err := jwt.GenerateAccessToken(1, "admin")
	require.NoError(t, err)
	return tok
}

func withAuth(t *testing.T) string {
	return adminTokenOrFatal(t)
}

// ---------- Test cases ----------

func TestAdminUpdateItem_MissingID(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/exchange-items/0",
		bytes.NewBufferString(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAdminUpdateItem_InvalidJSON(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/exchange-items/1",
		bytes.NewBufferString(`not-json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAdminUpdateItem_Success(t *testing.T) {
	itemRepo := newMockExchangeItemRepo()
	itemRepo.Create(&model.ExchangeItem{Name: "TestItem", RequiredPoints: 100, StockQuantity: 50})

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		itemRepo,
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	body := `{"name":"UpdatedItem","required_points":200}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/exchange-items/1",
		bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	item := data["item"].(map[string]any)
	require.Equal(t, "UpdatedItem", item["name"])
	require.Equal(t, float64(200), item["required_points"])
}

func TestAdminUpdateItem_ReposError(t *testing.T) {
	itemRepo := newMockExchangeItemRepo()
	itemRepo.updateErr = http.ErrAbortHandler // sentinel for DB error

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		itemRepo,
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	body := `{"name":"X"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/exchange-items/1",
		bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminDeleteItem_MissingID(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/exchange-items/0", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAdminDeleteItem_Success(t *testing.T) {
	itemRepo := newMockExchangeItemRepo()
	itemRepo.Create(&model.ExchangeItem{Name: "DeleteMe", RequiredPoints: 50, StockQuantity: 5})

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		itemRepo,
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/exchange-items/1", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, float64(1), data["item_id"])
	require.Equal(t, "item deleted", data["message"])
	// Verify item was actually deleted
	_, err := itemRepo.FindByID(1)
	require.Error(t, err)
}

func TestAdminDeleteItem_ReposError(t *testing.T) {
	itemRepo := newMockExchangeItemRepo()
	itemRepo.deleteErr = http.ErrAbortHandler
	itemRepo.Delete(1)

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		itemRepo,
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/exchange-items/1", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminListRecoveryPoints_Success(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{points: []model.RecoveryPoint{{Name: "RP-1"}, {Name: "RP-2"}}},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recovery-points", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	points := data["recovery_points"].([]any)
	require.Equal(t, 2, len(points))
	require.Equal(t, float64(2), data["total"])
}

func TestAdminListRecoveryPoints_ReposError(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{listErr: http.ErrAbortHandler},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recovery-points", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminListConfigs_Success(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{configs: []model.SysConfig{
			{ConfigKey: "key1", ConfigValue: "val1"},
			{ConfigKey: "key2", ConfigValue: "val2"},
		}},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/configs", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	configs := data["configs"].([]any)
	require.Equal(t, 2, len(configs))
}

func TestAdminListConfigs_ReposError(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{listErr: http.ErrAbortHandler},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/configs", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminUpdateConfig_MissingValue(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/configs/some.key",
		bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAdminUpdateConfig_EmptyBody(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/configs/some.key", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAdminUpdateConfig_Success(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{configs: []model.SysConfig{
			{ConfigKey: "test.key", ConfigValue: "old"},
		}},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	body := `{"value":"new-value"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/configs/test.key",
		bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "test.key", data["key"])
	require.Equal(t, "new-value", data["value"])
}

func TestAdminUpdateConfig_ReposError(t *testing.T) {
	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{updateErr: http.ErrAbortHandler},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	body := `{"value":"new"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/configs/test.key",
		bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminListAdminItems_Success(t *testing.T) {
	itemRepo := newMockExchangeItemRepo()
	itemRepo.Create(&model.ExchangeItem{Name: "ItemA", RequiredPoints: 100, StockQuantity: 10})
	itemRepo.Create(&model.ExchangeItem{Name: "ItemB", RequiredPoints: 200, StockQuantity: 20})

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		itemRepo,
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/exchange-items", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	items := data["items"].([]any)
	require.Equal(t, 2, len(items))
	pagination := data["pagination"].(map[string]any)
	require.Equal(t, float64(2), pagination["total"])
}

func TestAdminListAdminItems_ReposError(t *testing.T) {
	itemRepo := newMockExchangeItemRepo()
	itemRepo.filterErr = http.ErrAbortHandler

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		itemRepo,
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/exchange-items", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminListOrders_Success(t *testing.T) {
	orderRepo := &mockExchangeOrderRepo{orders: []model.ExchangeOrder{
		{OrderNo: "ORD-001", Status: "PENDING"},
		{OrderNo: "ORD-002", Status: "CONFIRMED"},
	}}

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		orderRepo,
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	items := data["items"].([]any)
	require.Equal(t, 2, len(items))
	pagination := data["pagination"].(map[string]any)
	require.Equal(t, float64(2), pagination["total"])
}

func TestAdminListOrders_ReposError(t *testing.T) {
	orderRepo := &mockExchangeOrderRepo{listErr: http.ErrAbortHandler}

	r := newTestRouter(t, handler.NewAdminHandler(
		&mockRecyclingOrderRepo{},
		newMockExchangeItemRepo(),
		orderRepo,
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminListRecyclingOrders_Success(t *testing.T) {
	orderRepo := &mockRecyclingOrderRepo{
		orders: []model.RecyclingOrder{
			{Status: "PENDING_VERIFY"},
			{Status: "PENDING_VERIFY"},
			{Status: "VERIFIED"},
		},
	}

	r := newTestRouter(t, handler.NewAdminHandler(
		orderRepo,
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recycling-orders?status=PENDING_VERIFY", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	items := data["items"].([]any)
	require.Equal(t, 2, len(items))
}

func TestAdminListRecyclingOrders_FilterAll(t *testing.T) {
	orderRepo := &mockRecyclingOrderRepo{
		orders: []model.RecyclingOrder{
			{Status: "PENDING_VERIFY"},
			{Status: "VERIFIED"},
		},
	}

	r := newTestRouter(t, handler.NewAdminHandler(
		orderRepo,
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recycling-orders", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	items := data["items"].([]any)
	require.Equal(t, 2, len(items))
}

func TestAdminListRecyclingOrders_ReposError(t *testing.T) {
	orderRepo := &mockRecyclingOrderRepo{listByStatusErr: http.ErrAbortHandler}

	r := newTestRouter(t, handler.NewAdminHandler(
		orderRepo,
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recycling-orders", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ===== SP-8 反作弊风险单 =====

func TestAdminListRiskOrders(t *testing.T) {
	orderRepo := &mockRecyclingOrderRepo{
		orders: []model.RecyclingOrder{
			{Status: "PENDING_VERIFY", RiskLevel: "RISK", RiskScore: 60},
			{Status: "PENDING_VERIFY", RiskLevel: "WATCH", RiskScore: 20},
			{Status: "VERIFIED", RiskLevel: "OK", RiskScore: 0},
		},
	}

	r := newTestRouter(t, handler.NewAdminHandler(
		orderRepo,
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	// 空 level：只返回非 OK，共 2 条。
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recycling-orders/risk", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	items := resp["data"].(map[string]any)["items"].([]any)
	require.Equal(t, 2, len(items))

	// level=RISK：只返回 RISK 一条。
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recycling-orders/risk?level=RISK", nil)
	req2.Header.Set("Authorization", "Bearer "+tok)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusOK, w2.Code)
	var resp2 map[string]any
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &resp2))
	items2 := resp2["data"].(map[string]any)["items"].([]any)
	require.Equal(t, 1, len(items2))
}

func TestAdminRiskOverview(t *testing.T) {
	orderRepo := &mockRecyclingOrderRepo{
		orders: []model.RecyclingOrder{
			{RiskLevel: "RISK"},
			{RiskLevel: "WATCH"},
			{RiskLevel: "WATCH"},
			{RiskLevel: "OK"},
			{RiskLevel: "OK"},
		},
	}

	r := newTestRouter(t, handler.NewAdminHandler(
		orderRepo,
		newMockExchangeItemRepo(),
		&mockExchangeOrderRepo{},
		&mockRecoveryPointRepo{},
		&mockSysConfigRepo{},
		&mockDashboardSvc{},
	))
	tok := withAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/recycling-orders/risk/overview", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	byLevel := resp["data"].(map[string]any)["by_level"].(map[string]any)
	require.Equal(t, 1, int(byLevel["RISK"].(float64)))
	require.Equal(t, 2, int(byLevel["WATCH"].(float64)))
	require.Equal(t, 2, int(byLevel["OK"].(float64)))
}

// ===== PUT /admin/recovery-points/:id/status =====

func TestAdminHandler_UpdateRecoveryPointStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &mockRecoveryPointRepo{points: []model.RecoveryPoint{{ID: 3, Name: "西站", Status: "ACTIVE"}}}
	h := handler.NewAdminHandler(nil, nil, nil, repo, nil, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/recovery-points/3/status", bytes.NewBufferString(`{"status":"inactive"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "3"}}

	h.UpdateRecoveryPointStatus(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "INACTIVE", repo.points[0].Status, "小写也要归一成大写枚举")
	require.Contains(t, w.Body.String(), `"status":"INACTIVE"`)
}

func TestAdminHandler_UpdateRecoveryPointStatus_RejectsUnknownEnum(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &mockRecoveryPointRepo{points: []model.RecoveryPoint{{ID: 3, Status: "ACTIVE"}}}
	h := handler.NewAdminHandler(nil, nil, nil, repo, nil, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/recovery-points/3/status", bytes.NewBufferString(`{"status":"DELETED"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "3"}}

	h.UpdateRecoveryPointStatus(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Equal(t, "ACTIVE", repo.points[0].Status, "不认识的枚举一个字节都不该写进库")
}

func TestAdminHandler_UpdateRecoveryPointStatus_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &mockRecoveryPointRepo{points: []model.RecoveryPoint{{ID: 3, Status: "ACTIVE"}}}
	h := handler.NewAdminHandler(nil, nil, nil, repo, nil, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/recovery-points/99/status", bytes.NewBufferString(`{"status":"ACTIVE"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "99"}}

	h.UpdateRecoveryPointStatus(c)

	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestAdminHandler_ListRecoveryPoints_IncludesInactive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &mockRecoveryPointRepo{points: []model.RecoveryPoint{
		{ID: 1, Name: "启用中", Status: "ACTIVE"},
		{ID: 2, Name: "已停用", Status: "INACTIVE"},
	}}
	h := handler.NewAdminHandler(nil, nil, nil, repo, nil, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/recovery-points", nil)

	h.ListRecoveryPoints(c)

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	require.Contains(t, body, "已停用", "停用点位必须仍在后台列表里，否则无法恢复")
	require.Contains(t, body, `"total":2`)
}
