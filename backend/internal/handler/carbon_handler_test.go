package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/domain/carbon"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newCarbonHandler builds a CarbonHandler wired to a real in-memory SQLite
// database and the real CarbonService/CarbonRepository. We deliberately avoid
// mocks here: the handler is thin, and exercising it against the real data
// layer is what caught the is_active coercion bug (a mock would have hidden it).
func newCarbonHandler(t *testing.T) (*gorm.DB, *CarbonHandler) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	// Pin to a single connection so the in-memory DB is shared across calls.
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	require.NoError(t, db.AutoMigrate(&model.CarbonCoefficient{}, &model.CarbonEquivalence{}))

	repo := repository.NewCarbonRepository(db)
	svc := service.NewCarbonService(repo)
	return db, NewCarbonHandler(svc, repo)
}

// runHandler executes a handler method against a synthetic gin context carrying
// the given method, URL, and (optional) JSON body, returning the recorder.
func runHandler(h *CarbonHandler, method, url string, body interface{}, fn func(*gin.Context)) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	var req *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		req = httptest.NewRequest(method, url, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, url, nil)
	}
	c.Request = req
	fn(c)
	return w
}

func decodeData(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp), "body should be JSON: %s", w.Body.String())
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok, "response must carry a data object: %s", w.Body.String())
	return data
}

// TestCarbonHandler_List returns every coefficient (active or not) with provenance.
//
// 期望值从 2 变成 7 是有意的行为变更：运营配了 PET / PVC 两行，其余 5 种材质此刻
// 正按 domain/carbon 的内置表在算（getCarbonFactor 的回退路径），所以列表必须把它们
// 也摆出来，否则页面写「暂无配置」，而系统实际在用内置因子记账。
func TestCarbonHandler_List(t *testing.T) {
	_, h := newCarbonHandler(t)

	seed := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 2.35, FactorUnit: "kgCO₂e/kg", IsActive: true, Source: "IPCC"},
		{MaterialType: "PVC", RecycleReductionFactor: 1.10, FactorUnit: "kgCO₂e/kg", IsActive: false, Source: "CUSTOM"},
	}
	for i := range seed {
		require.NoError(t, h.carbonRepo.UpsertCoefficient(&seed[i]))
	}

	w := runHandler(h, http.MethodGet, "/api/v1/admin/carbon-coefficients", nil, h.List)
	require.Equal(t, http.StatusOK, w.Code)
	data := decodeData(t, w)

	coeffs, ok := data["coefficients"].([]interface{})
	require.True(t, ok)
	require.Len(t, coeffs, len(carbon.BuiltinDisclosures()),
		"运营配置行 + 内置回退行：两种都得在，前者可编辑，后者是此刻真正生效的口径")

	materials := map[string]bool{}
	builtinPending := map[string]float64{}
	for _, c := range coeffs {
		m := c.(map[string]interface{})
		mat := m["material_type"].(string)
		materials[mat] = true
		// 内置回退行没有主键：前端据此标注「未落库」，运营保存一次才转成可审计配置。
		if m["id"] == nil || m["id"] == float64(0) {
			builtinPending[mat] = m["recycle_reduction_factor"].(float64)
		}
	}
	assert.True(t, materials["PET"], "PET should be listed")
	assert.True(t, materials["PVC"], "inactive PVC should still be listed by admin List")
	assert.Equal(t, float64(0), builtinPending["PET"], "PET 已由运营配置，不应再补一条内置行")
	assert.Equal(t, float64(0), builtinPending["PVC"], "PVC 已有运营行（虽停用），不应重复")
	assert.Equal(t, carbon.BuiltinReductionFactor("HDPE"), builtinPending["HDPE"],
		"未配置的材质必须带出内置因子值，且与计算口径同一个数")
}

// TestCarbonHandler_Upsert persists a new coefficient and echoes it back.
func TestCarbonHandler_Upsert(t *testing.T) {
	_, h := newCarbonHandler(t)

	body := model.CarbonCoefficient{
		MaterialType:           "HDPE",
		RecycleReductionFactor: 1.92,
		FactorUnit:             "kgCO₂e/kg",
		IsActive:               true,
		SourceName:             "IPCC 2021",
		StandardVersion:        "v2.4.1",
	}
	w := runHandler(h, http.MethodPost, "/api/v1/admin/carbon-coefficients", body, h.Upsert)
	require.Equal(t, http.StatusOK, w.Code)

	data := decodeData(t, w)
	coeff, ok := data["coefficient"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "HDPE", coeff["material_type"])

	// Persistence check: the row must really be in the DB, not just echoed.
	got, err := h.carbonRepo.GetCoefficientByMaterial("HDPE")
	require.NoError(t, err)
	assert.Equal(t, 1.92, got.RecycleReductionFactor)
	assert.Equal(t, "IPCC 2021", got.SourceName)
}

// TestCarbonHandler_Upsert_MissingMaterial rejects a body with no material_type.
func TestCarbonHandler_Upsert_MissingMaterial(t *testing.T) {
	_, h := newCarbonHandler(t)

	body := map[string]interface{}{"recycle_reduction_factor": 1.0}
	w := runHandler(h, http.MethodPost, "/api/v1/admin/carbon-coefficients", body, h.Upsert)
	require.Equal(t, http.StatusBadRequest, w.Code, "missing material_type must be 400")
}

// TestCarbonHandler_Upsert_FromParam takes material_type from the :material path
// param when the body omits it (PUT form). This path reads a route param, so it
// is exercised through a real gin router (registered :material) rather than a
// bare context.
func TestCarbonHandler_Upsert_FromParam(t *testing.T) {
	_, h := newCarbonHandler(t)

	app := gin.New()
	app.PUT("/api/v1/admin/carbon-coefficients/:material", h.Upsert)

	body, _ := json.Marshal(model.CarbonCoefficient{RecycleReductionFactor: 0.8, IsActive: true})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/carbon-coefficients/PP", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	got, err := h.carbonRepo.GetCoefficientByMaterial("PP")
	require.NoError(t, err)
	assert.Equal(t, "PP", got.MaterialType)
}

// TestCarbonHandler_Import upserts a batch and reports the applied count.
func TestCarbonHandler_Import(t *testing.T) {
	_, h := newCarbonHandler(t)

	rows := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 2.35, IsActive: true, Source: "IPCC"},
		{MaterialType: "PS", RecycleReductionFactor: 1.40, IsActive: true, Source: "IPCC"},
	}
	w := runHandler(h, http.MethodPost, "/api/v1/admin/carbon-coefficients/import", rows, h.Import)
	require.Equal(t, http.StatusOK, w.Code)

	data := decodeData(t, w)
	imported, ok := data["imported"].(float64)
	require.True(t, ok)
	assert.Equal(t, float64(2), imported, "both rows should be imported")

	all, err := h.carbonRepo.ListWithSource()
	require.NoError(t, err)
	assert.Len(t, all, 2)
}

// TestCarbonHandler_Export returns the coefficient set with the admin envelope.
func TestCarbonHandler_Export(t *testing.T) {
	_, h := newCarbonHandler(t)

	require.NoError(t, h.carbonRepo.UpsertCoefficient(&model.CarbonCoefficient{
		MaterialType: "PET", RecycleReductionFactor: 2.35, IsActive: true, Source: "IPCC",
	}))

	w := runHandler(h, http.MethodGet, "/api/v1/admin/carbon-coefficients/export", nil, h.Export)
	require.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(0), resp["code"], "export uses its own {code:0} envelope")
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok)
	coeffs, ok := data["coefficients"].([]interface{})
	require.True(t, ok)
	assert.Len(t, coeffs, 1)
}

// TestCarbonHandler_Methodology exposes ONLY active coefficients. This is the
// regression test for the is_active coercion bug: a coefficient upserted with
// IsActive=false must be excluded from the public methodology disclosure.
func TestCarbonHandler_Methodology(t *testing.T) {
	_, h := newCarbonHandler(t)

	require.NoError(t, h.carbonRepo.UpsertCoefficient(&model.CarbonCoefficient{
		MaterialType:           "PET",
		RecycleReductionFactor: 2.35,
		FactorUnit:             "kgCO₂e/kg",
		IsActive:               true,
		SourceName:             "IPCC 2021",
		StandardVersion:        "v2.4.1",
		Boundary:               "仅计入材料替代减排",
		UncertaintyNote:        "±15%",
	}))
	require.NoError(t, h.carbonRepo.UpsertCoefficient(&model.CarbonCoefficient{
		MaterialType:           "PVC",
		RecycleReductionFactor: 1.10,
		FactorUnit:             "kgCO₂e/kg",
		IsActive:               false, // explicitly deactivated
		SourceName:             "CUSTOM",
	}))

	w := runHandler(h, http.MethodGet, "/api/v1/carbon/methodology", nil, h.Methodology)
	require.Equal(t, http.StatusOK, w.Code)

	data := decodeData(t, w)
	assert.Equal(t, "简化排放因子法", data["methodology"])
	require.Contains(t, data["disclaimer"], "LCA")

	coeffs, ok := data["coefficients"].([]interface{})
	require.True(t, ok)
	// ADR-034：未配置的材质由 BUILTIN 补齐，所以条数是「1 条运营 PET + 6 条内置」。
	// 原断言意图（inactive PVC 不得进披露）改为直接查 leakage：CUSTOM 那条 1.10 不得出现。
	require.Len(t, coeffs, 7, "1 active operator row + 6 BUILTIN fallbacks")

	var petRow, pvcRow map[string]interface{}
	for _, c := range coeffs {
		row := c.(map[string]interface{})
		require.NotEqual(t, "CUSTOM", row["source_name"], "inactive PVC must not leak into disclosure")
		require.NotEqual(t, 1.10, row["recycle_reduction_factor"], "inactive factor value must not leak")
		switch row["material_type"] {
		case "PET":
			petRow = row
		case "PVC":
			pvcRow = row
		}
	}
	require.NotNil(t, petRow)
	require.Equal(t, 2.35, petRow["recycle_reduction_factor"], "active operator value wins")
	require.Equal(t, "仅计入材料替代减排", petRow["boundary"])
	// PVC 位置改由内置表补齐（不是被停用的 CUSTOM 行）
	require.NotNil(t, pvcRow)
	assert.Equal(t, "BUILTIN", pvcRow["source"])
}

// TestCarbonHandler_Equivalents computes real equivalences for a given kgCO2e.
func TestCarbonHandler_Equivalents(t *testing.T) {
	db, h := newCarbonHandler(t)
	require.NoError(t, db.Create(&model.CarbonEquivalence{
		Name: "等效种树", Unit: "棵", Factor: 2.0, SourceName: "某机构", SourceURL: "https://example.com", Version: "1.0",
	}).Error)

	w := runHandler(h, http.MethodGet, "/api/v1/carbon/equivalents?carbon_kg=3.2", nil, h.Equivalents)
	require.Equal(t, http.StatusOK, w.Code)

	data := decodeData(t, w)
	eqs, ok := data["equivalents"].([]interface{})
	require.True(t, ok)
	require.Len(t, eqs, 1)
	first := eqs[0].(map[string]interface{})
	assert.Equal(t, "等效种树", first["name"])
	// 3.2 kgCO2e / 2.0 = 1.6
	assert.InDelta(t, 1.6, first["value"].(float64), 1e-9)
}

// TestCarbonHandler_Equivalents_MissingParam rejects a request without carbon_kg.
func TestCarbonHandler_Equivalents_MissingParam(t *testing.T) {
	_, h := newCarbonHandler(t)
	w := runHandler(h, http.MethodGet, "/api/v1/carbon/equivalents", nil, h.Equivalents)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestCarbonHandler_Equivalents_Negative rejects a negative carbon_kg.
func TestCarbonHandler_Equivalents_Negative(t *testing.T) {
	_, h := newCarbonHandler(t)
	w := runHandler(h, http.MethodGet, "/api/v1/carbon/equivalents?carbon_kg=-1", nil, h.Equivalents)
	require.Equal(t, http.StatusBadRequest, w.Code)
}
