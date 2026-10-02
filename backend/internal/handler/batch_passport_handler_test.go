package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/assert"
)

// ---- mock BatchPassportService ----

type mockBatchPassportService struct {
	getResult     *service.BatchPassportView
	getErr        error
	complianceErr error
	productID     *service.BatchPassportView
	productIDErr  error
	verifyResult  *service.DPPVerifyResult
	verifyErr     error
}

func (m *mockBatchPassportService) OnBatchCreated(_ *model.ProductionBatch) error { return nil }
func (m *mockBatchPassportService) OnBatchDone(_ *model.ProductionBatch, _, _ float64, _ string) error { return nil }
func (m *mockBatchPassportService) OnBatchShipped(_ string) error                { return nil }
func (m *mockBatchPassportService) UpdateCompliance(_ string, _ map[string]interface{}) error {
	return m.complianceErr
}
func (m *mockBatchPassportService) Get(_ string) (*service.BatchPassportView, error) {
	return m.getResult, m.getErr
}
func (m *mockBatchPassportService) ListByOrg(_ uint64) ([]service.BatchPassportView, error) {
	return nil, nil
}
func (m *mockBatchPassportService) ReadDPPByProductID(_ string) (*service.BatchPassportView, error) {
	return m.productID, m.productIDErr
}
func (m *mockBatchPassportService) SearchDPPs(_, _ uint64, _ int) ([]service.BatchPassportView, uint64, int64, error) {
	return nil, 0, 0, nil
}
func (m *mockBatchPassportService) RegisterDPP(_ string) (string, error) { return "test-reg-id", nil }
func (m *mockBatchPassportService) VerifyDPP(_ string) (*service.DPPVerifyResult, error) {
	if m.verifyErr != nil {
		return nil, m.verifyErr
	}
	if m.verifyResult != nil {
		return m.verifyResult, nil
	}
	return &service.DPPVerifyResult{DPP: m.getResult, SealValid: true, ContentValid: true}, nil
}

func newBatchPassportHandlerWithService(svc service.BatchPassportService) *BatchPassportHandler {
	return &BatchPassportHandler{svc: svc, eidasMgr: nil}
}

// ---- tests for generateQR ----

func TestBatchPassportHandler_GenerateQR_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo:   "BATCH-001",
			ProductID: "1234567890123",
			Status:    "DONE",
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/batch-001/qr", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-001/qr"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "image/png")
}

func TestBatchPassportHandler_GenerateQR_MissingProductID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo: "BATCH-002",
			// ProductID is empty
			Status: "DONE",
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/batch-002/qr", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-002/qr"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBatchPassportHandler_GenerateQR_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getErr: errcode.ErrNotFound,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/missing/qr", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "missing/qr"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestBatchPassportHandler_GenerateQR_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getErr: assert.AnError,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/err/qr", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "err/qr"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ---- tests for redactView (via GetDPP with view param) ----

func TestBatchPassportHandler_GetDPP_RecyclerView(t *testing.T) {
	gin.SetMode(gin.TestMode)
	certified := true
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo:            "BATCH-001",
			ProductName:        "Recycled Pellets",
			ProductID:          "1234567890123",
			Certified:          &certified,
			CertNo:             "CERT-001",
			SealHash:           "abc123",
			EidasSealHash:      "eidas-hash",
			Boundary:           "cradle-to-gate",
			Status:             "DONE",
			GeoScope:           "global",
			BiogenicCarbonKg:   0.5,
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/batch-001/dpp?view=recycler", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-001"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	dpp := data["dpp"].(map[string]interface{})

	// Recycler view: seal_hash/cert_no have no omitempty, serialize as ""
	// boundary, eidas_seal_hash have omitempty, omitted when empty
	assert.Equal(t, "", dpp["seal_hash"])
	assert.Equal(t, "", dpp["cert_no"])
	assert.Nil(t, dpp["certified"])
	assert.Nil(t, dpp["boundary"])
	assert.Nil(t, dpp["eidas_seal_hash"])
}

func TestBatchPassportHandler_GetDPP_ConsumerView(t *testing.T) {
	gin.SetMode(gin.TestMode)
	certified := true
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo:            "BATCH-001",
			ProductName:        "Recycled Pellets",
			ProductID:          "1234567890123",
			Certified:          &certified,
			CertNo:             "CERT-001",
			SealHash:           "abc123",
			EidasSealHash:      "eidas-hash",
			Boundary:           "cradle-to-gate",
			GeoScope:           "global",
			Algo:               "HMAC-SHA256",
			StandardVersion:    "1.0",
			PcrReference:       "PCR-001",
			UncertaintyNote:    "±5%",
			CutoffNote:         "95%",
			AllocationMethod:   "mass balance",
			PrimaryDataPct:     85.0,
			TemporalScope:      "2024",
			BiogenicCarbonKg:   0.5,
			Status:             "DONE",
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/batch-001/dpp?view=consumer", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-001"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	dpp := data["dpp"].(map[string]interface{})

	// Consumer view: seal_hash/cert_no/algo have no omitempty, serialize as ""
	// certified/boundary/geo_scope/standard_version/primary_data_pct/biogenic_carbon_kg have omitempty, omitted when zero
	assert.Equal(t, "", dpp["seal_hash"])
	assert.Equal(t, "", dpp["cert_no"])
	assert.Nil(t, dpp["certified"])
	assert.Nil(t, dpp["geo_scope"])
	assert.Equal(t, "", dpp["algo"])
	assert.Nil(t, dpp["standard_version"])
	assert.Nil(t, dpp["primary_data_pct"])
	assert.Nil(t, dpp["biogenic_carbon_kg"])
}

func TestBatchPassportHandler_GetDPP_RegulatorView(t *testing.T) {
	gin.SetMode(gin.TestMode)
	certified := true
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo:          "BATCH-001",
			ProductName:      "Recycled Pellets",
			Certified:        &certified,
			CertNo:           "CERT-001",
			SealHash:         "abc123",
			Status:           "DONE",
			GeoScope:         "global",
			BiogenicCarbonKg: 0.5,
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/batch-001/dpp?view=regulator", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-001"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	dpp := data["dpp"].(map[string]interface{})

	// Regulator view should keep all fields
	assert.Equal(t, "abc123", dpp["seal_hash"])
	assert.Equal(t, "CERT-001", dpp["cert_no"])
	assert.NotNil(t, dpp["certified"])
	assert.Equal(t, "global", dpp["geo_scope"])
}

func TestBatchPassportHandler_GetDPP_Localized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo:       "BATCH-001",
			ProductName:   "Recycled Pellets",
			MaterialType:  "PET",
			Status:        "DONE",
			ProductID:     "1234567890123",
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/batch-001/dpp?lang=zh-CN", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-001"}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- tests for UpdateCompliance ----

func TestBatchPassportHandler_UpdateCompliance_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/batch-passports/BATCH-001/compliance",
		bytes.NewReader([]byte(`{"boundary":"cradle-to-gate","standard_version":"1.0"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.UpdateCompliance(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBatchPassportHandler_UpdateCompliance_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/batch-passports/BATCH-001/compliance",
		bytes.NewReader([]byte(`{invalid`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.UpdateCompliance(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBatchPassportHandler_UpdateCompliance_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		complianceErr: errcode.ErrNotFound,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/batch-passports/missing/compliance",
		bytes.NewReader([]byte(`{"boundary":"test"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "batch_no", Value: "missing"}}
	h.UpdateCompliance(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestBatchPassportHandler_UpdateCompliance_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		complianceErr: assert.AnError,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/batch-passports/BATCH-001/compliance",
		bytes.NewReader([]byte(`{"boundary":"test"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.UpdateCompliance(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ---- tests for ResolveGS1DPP ----

func TestBatchPassportHandler_ResolveGS1DPP_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		productID: &service.BatchPassportView{
			BatchNo:   "BATCH-001",
			ProductID: "1234567890123",
			Status:    "DONE",
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/resolve?uri=https://id.example.eu/01/1234567890123/254/BATCH-001", nil)
	h.ResolveGS1DPP(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "BATCH-001", data["batch_no"])
	assert.Equal(t, "1234567890123", data["gtin"])
}

func TestBatchPassportHandler_ResolveGS1DPP_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		productIDErr: errcode.ErrNotFound,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/resolve?uri=https://id.example.eu/01/1234567890123/254/BATCH-999", nil)
	h.ResolveGS1DPP(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestBatchPassportHandler_ResolveGS1DPP_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		productIDErr: assert.AnError,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/resolve?uri=https://id.example.eu/01/1234567890123/254/BATCH-999", nil)
	h.ResolveGS1DPP(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ---- tests for VerifyEIDASSeal (eidasMgr is nil -> 503) ----

func TestBatchPassportHandler_VerifyEIDASSeal_NoEIDAS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/batch-passports/verify-eidas",
		bytes.NewReader([]byte(`{"batch_no":"B1","seal_hash":"h1","payload_hash":"p1"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	h.VerifyEIDASSeal(c)
	// eidasMgr is nil -> 503
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

// ---- tests for VerifyDPP ----

func TestBatchPassportHandler_VerifyDPP_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo:   "BATCH-001",
			ProductID: "1234567890123",
			Status:    "DONE",
			SealHash:  "abc123",
		},
		// 绿路径：服务层明确给出全部为真的判定，handler 只是如实透传。
		verifyResult: &service.DPPVerifyResult{
			DPP:               &service.BatchPassportView{BatchNo: "BATCH-001"},
			SealValid:         true,
			SealAlgo:          "HMAC-SHA256-CHAIN-V1/k1",
			EIDASValid:        true,
			EIDASStatus:       service.EIDASStatusOK,
			ContentValid:      true,
			ConformanceStatus: "pass",
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/BATCH-001/verify", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.VerifyDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, true, data["seal_valid"])
	assert.Equal(t, true, data["content_valid"])
	assert.Equal(t, true, data["valid"])
	assert.Equal(t, "pass", data["conformance_status"])
	assert.Equal(t, service.EIDASStatusOK, data["eidas_status"])
}

// TestBatchPassportHandler_VerifyDPP_DoesNotHardcodeGreen 是对抗性回归用例：
// 服务层判定为"封印失效/内容不一致"时，handler 必须如实返回非绿。
// 缺陷史：本 handler 曾对任意存在的批次返回写死的
// seal_valid=true / content_valid=true / conformance_status="pass"，
// 使消费者扫码页完全失去意义。此用例即该缺陷的永久把守者。
func TestBatchPassportHandler_VerifyDPP_DoesNotHardcodeGreen(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{BatchNo: "BATCH-TAMPERED", Status: "DONE"},
		verifyResult: &service.DPPVerifyResult{
			DPP:               &service.BatchPassportView{BatchNo: "BATCH-TAMPERED"},
			SealValid:         false,
			ContentValid:      false,
			ConformanceStatus: "fail",
			EIDASStatus:       service.EIDASStatusFail,
		},
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/BATCH-TAMPERED/verify", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-TAMPERED"}}
	h.VerifyDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, false, data["seal_valid"], "被篡改的批次不得返回 seal_valid=true")
	assert.Equal(t, false, data["content_valid"], "被篡改的批次不得返回 content_valid=true")
	assert.Equal(t, false, data["valid"], "被篡改的批次不得返回 valid=true")
	assert.Equal(t, "fail", data["conformance_status"], "一致性判定不得写死为 pass")
}

func TestBatchPassportHandler_VerifyDPP_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getErr:    errcode.ErrNotFound,
		verifyErr: errcode.ErrNotFound,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/MISSING/verify", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "MISSING"}}
	h.VerifyDPP(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestBatchPassportHandler_VerifyDPP_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getErr:    assert.AnError,
		verifyErr: assert.AnError,
	}
	h := newBatchPassportHandlerWithService(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/ERR/verify", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "ERR"}}
	h.VerifyDPP(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ---- tests for GenerateBatchQR ----

func TestQRHandler_GenerateBatchQR_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo:   "BATCH-001",
			ProductID: "1234567890123",
			Status:    "DONE",
		},
	}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/qr/batch/BATCH-001/generate", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.GenerateBatchQR(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "image/png")
}

func TestQRHandler_GenerateBatchQR_MissingProductID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getResult: &service.BatchPassportView{
			BatchNo: "BATCH-002",
			// ProductID is empty
			Status: "DONE",
		},
	}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/qr/batch/BATCH-002/generate", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-002"}}
	h.GenerateBatchQR(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestQRHandler_GenerateBatchQR_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getErr: errcode.ErrNotFound,
	}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/qr/batch/MISSING/generate", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "MISSING"}}
	h.GenerateBatchQR(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestQRHandler_GenerateBatchQR_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{
		getErr: assert.AnError,
	}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/qr/batch/ERR/generate", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "ERR"}}
	h.GenerateBatchQR(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ---- end of tests ----
