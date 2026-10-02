package handler_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ===== Mock ProcessingShopService =====

type mockProcessingShopService struct {
	shops       []model.Organization
	batches     []model.ProductionBatch
	total       int64
	batch       *model.ProductionBatch
	allocateErr error
	listErr     error
	getErr      error
	advanceErr  error
	recordErr   error
}

func (m *mockProcessingShopService) ListShops(adminID uint64) ([]model.Organization, error) {
	return m.shops, nil
}

func (m *mockProcessingShopService) AllocateBatch(adminID uint64, req service.AllocateBatchReq) (*model.ProductionBatch, error) {
	if m.allocateErr != nil {
		return nil, m.allocateErr
	}
	return &model.ProductionBatch{BatchNo: "BATCH-001", Status: "PENDING"}, nil
}

func (m *mockProcessingShopService) ListBatches(adminID uint64, q dto.ListQuery) ([]model.ProductionBatch, int64, error) {
	return m.batches, m.total, m.listErr
}

func (m *mockProcessingShopService) GetBatch(adminID, id uint64) (*model.ProductionBatch, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	return m.batch, nil
}

func (m *mockProcessingShopService) AdvanceStatus(adminID, id uint64, to, remark string) error {
	return m.advanceErr
}

func (m *mockProcessingShopService) RecordOutput(adminID, id uint64, req service.RecordOutputReq) (string, error) {
	if m.recordErr != nil {
		return "", m.recordErr
	}
	return "TRACE-001", nil
}

// ===== Test Setup =====

func setupProcessingShopApp(t *testing.T) (*gin.Engine, *mockProcessingShopService) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mock := &mockProcessingShopService{
		shops: []model.Organization{
			{ID: 1, Name: "Shop A", Type: "PROCESSING_SHOP", Status: "ACTIVE"},
			{ID: 2, Name: "Shop B", Type: "PROCESSING_SHOP", Status: "ACTIVE"},
		},
		batches: []model.ProductionBatch{
			{ID: 1, BatchNo: "BATCH-001", Status: "PENDING"},
		},
		total: 1,
		batch: &model.ProductionBatch{ID: 1, BatchNo: "BATCH-001", Status: "PENDING"},
	}
	h := handler.NewProcessingShopHandler(mock)
	app := gin.New()
	app.GET("/api/v1/admin/processing-shops", h.ListShops)
	app.POST("/api/v1/admin/processing-shops/batches", h.CreateBatch)
	app.GET("/api/v1/admin/processing-shops/batches", h.ListBatches)
	app.GET("/api/v1/admin/processing-shops/batches/:id", h.BatchDetail)
	app.POST("/api/v1/admin/processing-shops/batches/:id/advance", h.Advance)
	app.POST("/api/v1/admin/processing-shops/batches/:id/record", h.RecordProduct)
	return app, mock
}

// ===== Tests =====

func TestPSListShops_Success(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/processing-shops", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	data := resp["data"].(map[string]interface{})
	shops := data["shops"].([]interface{})
	assert.Len(t, shops, 2)
}

func TestPSListShops_Empty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockProcessingShopService{shops: []model.Organization{}}
	h := handler.NewProcessingShopHandler(mock)
	app := gin.New()
	app.GET("/api/v1/admin/processing-shops", h.ListShops)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/processing-shops", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestPSCreateBatch_Success(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	body := `{"recycling_order_id":1,"source_record_id":1,"material_type":"PET","product_name":"Bottle"}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestPSCreateBatch_InvalidJSON(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches", bytes.NewBufferString(`{invalid`))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPSListBatches_Success(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/processing-shops/batches?page=1&page_size=10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestPSBatchDetail_Success(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/processing-shops/batches/1", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestPSBatchDetail_InvalidID(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/processing-shops/batches/invalid", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPSAdvance_Success(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	body := `{"to_status":"PRODUCING","remark":"started"}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches/1/advance", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestPSAdvance_InvalidID(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	body := `{"to_status":"DONE"}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches/invalid/advance", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPSAdvance_EmptyStatus(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	body := `{"remark":"no status"}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches/1/advance", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPSRecordProduct_Success(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	body := `{"input_kg":10.5,"output_kg":8.2,"product_name":"Pellets","material_type":"PET"}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches/1/record", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "TRACE-001", data["trace_code"])
}

func TestPSRecordProduct_InvalidID(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	body := `{"input_kg":10.5,"output_kg":8.2}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches/invalid/record", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPSRecordProduct_NegativeWeights(t *testing.T) {
	app, _ := setupProcessingShopApp(t)
	w := httptest.NewRecorder()
	body := `{"input_kg":-1,"output_kg":8.2}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches/1/record", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPSListBatches_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockProcessingShopService{listErr: fmt.Errorf("db error")}
	h := handler.NewProcessingShopHandler(mock)
	app := gin.New()
	app.GET("/api/v1/admin/processing-shops/batches", h.ListBatches)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/processing-shops/batches", nil)
	app.ServeHTTP(w, req)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestPSAdvance_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockProcessingShopService{advanceErr: fmt.Errorf("forbidden")}
	h := handler.NewProcessingShopHandler(mock)
	app := gin.New()
	app.POST("/api/v1/admin/processing-shops/batches/1/advance", h.Advance)
	w := httptest.NewRecorder()
	body := `{"to_status":"DONE","remark":"test"}`
	req := httptest.NewRequest("POST", "/api/v1/admin/processing-shops/batches/1/advance", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	// Error mapping returns 400 for unknown service errors (not 500)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
