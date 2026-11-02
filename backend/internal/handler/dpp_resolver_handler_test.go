package handler

// DPPResolverHandler 解析端点测试。
// 由原 stub_handlers_test.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
)

// ---- DPPResolverHandler tests ----

// ADR-025 §4：原断言「无 URI 输入期望 200」为错误断言（缺参必须 400）。
// 调整为真实规格：紧凑段 + mock 服务 → 200；缺 URI → 400。
func TestDPPResolverHandler_Resolve(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "BATCH-001", ProductID: "1234567890123", Status: "DONE",
	}}
	h := NewDPPResolverHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/resolve/01/1234567890123/10/BATCH-001", nil)
	c.Params = []gin.Param{{Key: "uri", Value: "/01/1234567890123/10/BATCH-001"}}
	h.Resolve(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "BATCH-001")
}

func TestDPPResolverHandler_Resolve_MissingURI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewDPPResolverHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/resolve/", nil)
	c.Params = []gin.Param{{Key: "uri", Value: "/"}}
	h.Resolve(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
