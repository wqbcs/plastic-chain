package handler

// BOMHandler 端点测试（真实内存 BOM 服务）。
// 由原 stub_handlers_test.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service/bom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---- BOMHandler tests ----

// ADR-025 批次三：BOM 域改为真实规格——真实内存 BOM 服务（bom.NewService()）。
const bomSampleCSV = "item_id,material,quantity,unit\nPET-01,PET,10,kg\nPP-02,PP,5,kg\n"

// saveSampleBOM 保存一份样例 BOM 并返回文档 ID（供 Get/Delete/Compose 用例复用）。
func saveSampleBOM(t *testing.T, svc bom.Service) uint64 {
	t.Helper()
	result, err := svc.ParseCSV([]byte(bomSampleCSV), 1, "循环单元板", "SKU-001")
	require.NoError(t, err)
	require.True(t, result.Success, "样例 CSV 必须可解析: %v", result.Errors)
	doc, err := svc.ValidateAndSave(result, 1, "循环单元板", "SKU-001", "sample.csv", "csv")
	require.NoError(t, err)
	return doc.ID
}

func TestBOMHandler_ParseCSV(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/parse/csv?product_name=循环单元板",
		strings.NewReader(bomSampleCSV))
	h.ParseCSV(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "PET")
}

func TestBOMHandler_ParseJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	// 服务端契约：JSON 为 {"items":[...]} 包装形态（见 bom/service.go ParseJSON）
	body := `{"items":[{"item_id":"PET-01","material":"PET","quantity":10,"unit":"kg"}]}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/parse/json?product_name=循环单元板",
		strings.NewReader(body))
	h.ParseJSON(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "PET")
}

func TestBOMHandler_ValidateAndSaveBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	result, err := svc.ParseCSV([]byte(bomSampleCSV), 1, "循环单元板", "SKU-001")
	require.NoError(t, err)
	payload, err := json.Marshal(map[string]interface{}{
		"result": result, "product_name": "循环单元板", "sku": "SKU-001",
		"source_file": "sample.csv", "source_format": "csv",
	})
	require.NoError(t, err)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/save", strings.NewReader(string(payload)))
	c.Request.Header.Set("Content-Type", "application/json")
	h.ValidateAndSaveBOM(c)
	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Contains(t, w.Body.String(), "循环单元板")
}

func TestBOMHandler_ValidateBOMItems(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `[{"item_id":"PET-01","material":"PET","quantity":10,"unit":"kg"}]`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/validate-items", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	h.ValidateBOMItems(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "errors")
}

func TestBOMHandler_ListBOMs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms?tenant_id=1", nil)
	h.ListBOMs(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "循环单元板")
}

func TestBOMHandler_GetBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	id := saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms/1", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.GetBOM(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "循环单元板")
}

func TestBOMHandler_DeleteBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	id := saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/boms/1", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.DeleteBOM(c)
	assert.Equal(t, http.StatusOK, w.Code)
	// 删除后再取必须 404（负空间断言）
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms/1", nil)
	c2.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.GetBOM(c2)
	assert.Equal(t, http.StatusNotFound, w2.Code)
}

func TestBOMHandler_ComputeComposition(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	id := saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/boms/1/compose", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.ComputeComposition(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "material_pcts")
}

func TestBOMHandler_ListCompositions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/compositions?tenant_id=1", nil)
	h.ListCompositions(c)
	assert.Equal(t, http.StatusOK, w.Code)
}
