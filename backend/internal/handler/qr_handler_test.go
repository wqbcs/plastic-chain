package handler

// QRHandler 二维码端点测试。
// 由原 stub_handlers_test.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
)

// ---- QRHandler tests ----

func TestQRHandler_GenerateBatchQR_BatchNoRequired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewQRHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/qr/batch//generate", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: ""}}
	h.GenerateBatchQR(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ADR-025 §4：原断言「nil 依赖 + 无 batch_no/serial 期望 200」为错误断言。
// 调整为真实规格（镜像 GenerateBatchQR 的测试集）：成功 200 png / 缺 serial 400。
func TestQRHandler_GenerateItemQR(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "BATCH-001", ProductID: "1234567890123", Status: "DONE",
	}}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/open/cert/chain/dpp/BATCH-001/qr/item?serial=SN-0001", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.GenerateItemQR(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "image/png")
}

func TestQRHandler_GenerateItemQR_MissingSerial(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "BATCH-001", ProductID: "1234567890123", Status: "DONE",
	}}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/open/cert/chain/dpp/BATCH-001/qr/item", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.GenerateItemQR(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
