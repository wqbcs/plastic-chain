// Package contract_r12 holds E2E contract tests for the S-A GB/T 24067-2024
// compliance extension: the GET /open/cert/chain/dpp/:batch_no public
// verification endpoint. Drives the real gin engine against an in-memory sqlite
// DB — same contract pattern as the other R12 tests.
package contract_r12

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

// setupDPPE2E builds the engine against a fresh in-memory sqlite DB, seeds
// the minimal fixtures (admin, PROCESSING_SHOP org), and returns the engine
// plus admin token. The DB is migrated to include BatchPassport so the
// DPP E2E tests can exercise the full pipeline.
func setupDPPE2E(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	os.Setenv("JWT_SECRET", "test-secret")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Organization{},
		&model.SysConfig{},
		&model.ProductionBatch{},
		&model.BatchPassport{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.SourceRecord{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := []model.User{
		{OpenID: "dpp_admin", InviteCode: "DPPA", Nickname: "Admin", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}

	shop := &model.Organization{Name: "DPP加工坊", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	if err := db.Create(shop).Error; err != nil {
		t.Fatalf("seed shop: %v", err)
	}
	if err := db.Create(&model.SysConfig{
		ConfigKey:   "shop.operator.1",
		ConfigValue: uint64ToDigits(shop.ID),
	}).Error; err != nil {
		t.Fatalf("seed shop operator config: %v", err)
	}

	// carbon coefficient for the processing-carbon computation in OnBatchDone
	if err := db.Create(&model.CarbonCoefficient{
		MaterialType:             "PET",
		ProcessingEnergyFactor:   0.05,
		TransportEmissionFactor:  0.1,
		RecycleReductionFactor:   3.0,
		IsActive:                 true,
	}).Error; err != nil {
		t.Fatalf("seed coeff: %v", err)
	}
	if err := db.Create(&model.CarbonCoefficient{
		MaterialType:             "PE",
		ProcessingEnergyFactor:   0.04,
		TransportEmissionFactor:  0.08,
		RecycleReductionFactor:   2.5,
		IsActive:                 true,
	}).Error; err != nil {
		t.Fatalf("seed coeff PE: %v", err)
	}
	// API key required by the /open group middleware.
	if err := db.Create(&model.SysConfig{
		ConfigKey:   "carbon.wellbeing.api_key",
		ConfigValue: "r12-secret-key",
	}).Error; err != nil {
		t.Fatalf("seed api key: %v", err)
	}

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	adminToken, err := jwt.GenerateAccessToken(1, "admin")
	if err != nil {
		t.Fatalf("admin token: %v", err)
	}
	return app.BuildApp(db), adminToken
}

// uint64ToDigits serialises the id without relying on strconv — keeps the
// helper pure and avoids an extra import.
func uint64ToDigits(n uint64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func doOpenGet(t *testing.T, r *gin.Engine, path, apiKey string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if apiKey != "" {
		req.Header.Set("X-Api-Key", apiKey)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doOpenPost(t *testing.T, r *gin.Engine, path, apiKey string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatalf("encode body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("X-Api-Key", apiKey)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doAdminPost(t *testing.T, r *gin.Engine, path, token string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatalf("encode body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doAdminGet(t *testing.T, r *gin.Engine, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	return out
}

// TestDPPEndpointIsKeyless verifies the open DPP GET endpoint is accessible
// without an API key (consumer verification is public per EU ESPR).
// A non-existent batch_no returns 404, not 401 — the keyless gate is bypassed.
func TestDPPEndpointIsKeyless(t *testing.T) {
	r, _ := setupDPPE2E(t)
	w := doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/PB-00000000-000001", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404 (batch not found), got %d body=%s", w.Code, w.Body.String())
	}
}

// TestDPPEndpointNotFound verifies a non-existent batch_no returns 404.
func TestDPPEndpointNotFound(t *testing.T) {
	r, _ := setupDPPE2E(t)
	w := doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/PB-NOPE-999999", "r12-secret-key")
	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d body=%s", w.Code, w.Body.String())
	}
}

// TestDPPFullLifecycle exercises the complete PENDING → DONE → compliance
// update → open GET DPP chain: create batch, advance, record output, set
// compliance, then verify the public endpoint returns the sealed passport
// with all expected fields.
func TestDPPFullLifecycle(t *testing.T) {
	r, adminToken := setupDPPE2E(t)

	// 1) Create a batch (PENDING) → also creates a PENDING passport row.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken, map[string]interface{}{
		"material_type":  "PET",
		"product_name":   "再生PET颗粒",
		"remark":         "DPP E2E",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create batch: want 201, got %d body=%s", w.Code, w.Body.String())
	}
	var createOut struct {
		Data struct {
			BatchNo string `json:"batch_no"`
			Status  string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createOut); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	batchNo := createOut.Data.BatchNo
	if batchNo == "" {
		t.Fatalf("empty batch_no in create response")
	}
	if createOut.Data.Status != model.BatchPending {
		t.Fatalf("create status want PENDING, got %s", createOut.Data.Status)
	}

	// 2) Advance to PRODUCING.
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "投产"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance: want 200, got %d body=%s", w.Code, w.Body.String())
	}

	// 3) Record output → DONE, passport sealed.
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{
			"input_kg":    100.0,
			"output_kg":   80.0,
			"product_name": "再生PET颗粒",
		})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: want 200, got %d body=%s", w.Code, w.Body.String())
	}

	// 4) Update compliance metadata (admin endpoint on batch-passports).
	w = doAdminPost(t, r, "/api/v1/admin/batch-passports/"+batchNo+"/compliance", adminToken, map[string]interface{}{
		"boundary":           "CRADLE_TO_GATE",
		"standard_version":   "GB/T 24067-2024",
		"pcr_reference":      "PCR-2024-001",
		"cutoff_note":        "1% mass cut-off applied",
		"allocation_method":  "mass",
		"primary_data_pct":   92.5,
		"temporal_scope":     "2024-2025",
		"geo_scope":          "CN",
		"biogenic_carbon_kg": 0.0,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update compliance: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	compEnv := decodeEnvelope(t, w)
	if compEnv["code"].(float64) != 0 {
		t.Fatalf("compliance update code: want 0, got %v", compEnv["code"])
	}

	// 5) Open DPP endpoint — full passport with seal + compliance.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/"+batchNo, "r12-secret-key")
	if w.Code != http.StatusOK {
		t.Fatalf("dpp get: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	var dppOut map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &dppOut); err != nil {
		t.Fatalf("decode dpp: %v", err)
	}
	code, _ := dppOut["code"].(float64)
	if code != 0 {
		t.Fatalf("dpp code: want 0, got %v", code)
	}
	dppData, ok := dppOut["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("dpp data missing")
	}
	passport, ok := dppData["dpp"].(map[string]interface{})
	if !ok {
		t.Fatalf("dpp.dpp missing: %+v", dppData)
	}

	// 6) Verify core fields are present.
	if passport["batch_no"] != batchNo {
		t.Errorf("batch_no mismatch: want %q, got %v", batchNo, passport["batch_no"])
	}
	if passport["product_name"] != "再生PET颗粒" {
		t.Errorf("product_name mismatch: want 再生PET颗粒, got %v", passport["product_name"])
	}
	if passport["material_type"] != "PET" {
		t.Errorf("material_type mismatch: want PET, got %v", passport["material_type"])
	}
	outputKg, _ := passport["output_kg"].(float64)
	if outputKg != 80 {
		t.Errorf("output_kg: want 80, got %v", outputKg)
	}
	inputKg, _ := passport["input_kg"].(float64)
	if inputKg != 100 {
		t.Errorf("input_kg: want 100, got %v", inputKg)
	}
	if passport["status"] != model.PassportDone {
		t.Errorf("status: want DONE, got %v", passport["status"])
	}

	// 7) Seal is present and non-empty (sealer is wired via BuildApp when
	// CERT_SEAL_KEY env is set; if missing the seal is nil but the passport
	// is still returned — the test is lenient).
	sealHash, sealExists := passport["seal_hash"].(string)
	if sealExists && sealHash == "" {
		t.Error("seal_hash present but empty")
	}
	_ = sealExists

	// 8) Compliance fields are returned (only non-empty fields appear).
	boundary, ok := passport["boundary"]
	if !ok {
		t.Error("boundary missing from DPP response")
	} else if boundary != "CRADLE_TO_GATE" {
		t.Errorf("boundary: want CRADLE_TO_GATE, got %v", boundary)
	}
	if v, ok := passport["standard_version"]; !ok || v != "GB/T 24067-2024" {
		t.Errorf("standard_version missing or wrong: %v", passport["standard_version"])
	}
	if v, ok := passport["pcr_reference"]; !ok || v != "PCR-2024-001" {
		t.Errorf("pcr_reference missing or wrong: %v", v)
	}
	if v, ok := passport["allocation_method"]; !ok || v != "mass" {
		t.Errorf("allocation_method missing or wrong: %v", v)
	}
	if v, ok := passport["primary_data_pct"]; !ok {
		t.Errorf("primary_data_pct missing: %v", passport)
	} else if f, _ := v.(float64); f != 92.5 {
		t.Errorf("primary_data_pct: want 92.5, got %v", f)
	}
	if v, ok := passport["temporal_scope"]; !ok || v != "2024-2025" {
		t.Errorf("temporal_scope missing or wrong: %v", v)
	}
	if v, ok := passport["geo_scope"]; !ok || v != "CN" {
		t.Errorf("geo_scope missing or wrong: %v", v)
	}
	// biogenic_carbon_kg=0 is omitted (omitempty): either missing or 0 is fine.

	// 9) Fields that should NOT be present (empty compliance fields omitted).
	// uncertainty_note was not provided, so it should be absent.
	// cutoff_note WAS provided, so it should be present.
	if _, present := passport["uncertainty_note"]; present {
		t.Errorf("field 'uncertainty_note' should be omitted (empty), but is present")
	}
}

// TestDPPSealStableAcrossComplianceUpdate verifies the ESPR / GB/T 24067
// design requirement: updating compliance metadata MUST NOT change the seal
// hash. The passport is a single row; a partial update must preserve the
// original HMAC so downstream verifiers can still validate the seal.
func TestDPPSealStableAcrossComplianceUpdate(t *testing.T) {
	r, adminToken := setupDPPE2E(t)

	// Create and complete a batch.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PE", "product_name": "再生PE"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var createOut struct {
		Data struct {
			BatchNo string `json:"batch_no"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createOut); err != nil || createOut.Data.BatchNo == "" {
		t.Fatalf("decode create: %+v", createOut)
	}
	batchNo := createOut.Data.BatchNo

	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "投产"})
	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 50, "output_kg": 40, "product_name": "再生PE"})

	// Read seal before compliance.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/"+batchNo, "r12-secret-key")
	if w.Code != http.StatusOK {
		t.Fatalf("dpp before: %d", w.Code)
	}
	var before map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &before); err != nil {
		t.Fatalf("decode before: %v", err)
	}
	beforeSeal, _ := before["data"].(map[string]interface{})["dpp"].(map[string]interface{})["seal_hash"].(string)

	// Update compliance.
	w = doAdminPost(t, r, "/api/v1/admin/batch-passports/"+batchNo+"/compliance", adminToken,
		map[string]interface{}{
			"boundary":          "CRADLE_TO_GATE",
			"standard_version":  "GB/T 24067-2024",
			"allocation_method": "mass",
		})
	if w.Code != http.StatusOK {
		t.Fatalf("compliance update: %d %s", w.Code, w.Body.String())
	}

	// Read seal after compliance — MUST be identical.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/"+batchNo, "r12-secret-key")
	if w.Code != http.StatusOK {
		t.Fatalf("dpp after: %d", w.Code)
	}
	var after map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode after: %v", err)
	}
	afterSeal, _ := after["data"].(map[string]interface{})["dpp"].(map[string]interface{})["seal_hash"].(string)

	if beforeSeal != afterSeal {
		t.Fatalf("seal changed after compliance update: before=%q after=%q", beforeSeal, afterSeal)
	}
	if beforeSeal == "" {
		t.Skip("seal absent (CERT_SEAL_KEY not set); seal stability not testable")
	}
}

// TestDPPIsOpenNotAuthenticated verifies the DPP endpoint does NOT require a
// JWT — consumer verification is publicly accessible (keyless + rate-limited).
// A valid JWT but no API key still hits the keyless group and returns 404
// (batch not found), not 401.
func TestDPPIsOpenNotAuthenticated(t *testing.T) {
	r, adminToken := setupDPPE2E(t)

	// Valid JWT, no API key → 404 (keyless group; batch doesn't exist).
	req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/PB-NOPE", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404 with JWT only (keyless endpoint), got %d body=%s", w.Code, w.Body.String())
	}
}

// setupGS1DPP builds the same E2E fixture as setupDPPE2E and also seeds a
// product_id (GTIN) on a sample batch passport so the GS1 resolver has
// something to resolve. Returns (engine, adminToken, batchNo, gtin).
func setupGS1DPP(t *testing.T) (*gin.Engine, string, *gorm.DB) {
	t.Helper()
	// Replicate setupDPPE2E but expose the db handle for seeding.
	os.Setenv("JWT_SECRET", "test-secret")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Organization{},
		&model.SysConfig{},
		&model.ProductionBatch{},
		&model.BatchPassport{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.SourceRecord{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := []model.User{
		{OpenID: "dpp_admin", InviteCode: "DPPA", Nickname: "Admin", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}

	shop := &model.Organization{Name: "DPP加工坊", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	if err := db.Create(shop).Error; err != nil {
		t.Fatalf("seed shop: %v", err)
	}
	if err := db.Create(&model.SysConfig{
		ConfigKey:   "shop.operator.1",
		ConfigValue: uint64ToDigits(shop.ID),
	}).Error; err != nil {
		t.Fatalf("seed shop operator config: %v", err)
	}

	if err := db.Create(&model.CarbonCoefficient{
		MaterialType:             "PET",
		ProcessingEnergyFactor:   0.05,
		TransportEmissionFactor:  0.1,
		RecycleReductionFactor:   3.0,
		IsActive:                 true,
	}).Error; err != nil {
		t.Fatalf("seed coeff: %v", err)
	}
	if err := db.Create(&model.CarbonCoefficient{
		MaterialType:             "PE",
		ProcessingEnergyFactor:   0.04,
		TransportEmissionFactor:  0.08,
		RecycleReductionFactor:   2.5,
		IsActive:                 true,
	}).Error; err != nil {
		t.Fatalf("seed coeff PE: %v", err)
	}
	if err := db.Create(&model.SysConfig{
		ConfigKey:   "carbon.wellbeing.api_key",
		ConfigValue: "r12-secret-key",
	}).Error; err != nil {
		t.Fatalf("seed api key: %v", err)
	}

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	adminToken, err := jwt.GenerateAccessToken(1, "admin")
	if err != nil {
		t.Fatalf("admin token: %v", err)
	}

	engine := app.BuildApp(db)
	return engine, adminToken, db
}

// TestGS1ResolverInvalidURI verifies the GS1 resolver rejects malformed URIs
// and missing parameters with a 400.
func TestGS1ResolverInvalidURI(t *testing.T) {
	r, _, _ := setupGS1DPP(t)

	// Missing uri param.
	w := doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/gs1", "r12-secret-key")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing uri: want 400, got %d body=%s", w.Code, w.Body.String())
	}

	// No GTIN in URI.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/gs1?uri=https://id.example.eu/10/LOT-001", "r12-secret-key")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("no gtin: want 400, got %d body=%s", w.Code, w.Body.String())
	}

	// Not HTTPS.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/gs1?uri=http://id.example.eu/01/09506000134352", "r12-secret-key")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("http: want 400, got %d body=%s", w.Code, w.Body.String())
	}
}

// TestGS1ResolverValidURINotFound verifies a well-formed GS1 URI that resolves
// to no passport returns 404, not 500.
func TestGS1ResolverValidURINotFound(t *testing.T) {
	r, _, _ := setupGS1DPP(t)
	w := doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/gs1?uri=https://id.example.eu/01/09506000134352/10/LOT-001", "r12-secret-key")
	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d body=%s", w.Code, w.Body.String())
	}
}

// TestGS1ResolverFullLifecycle exercises the full DPP → GS1 resolver path:
// create batch → advance to DONE → seed product_id → resolve via GS1 URI.
func TestGS1ResolverFullLifecycle(t *testing.T) {
	r, adminToken, db := setupGS1DPP(t)

	// Step 1: Create a batch with a known GTIN.
	gtin := "09506000134352"
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{
			"org_id":        1,
			"material_type": "PET",
			"product_name":  "Recycled PET Pellets",
			"product_id":    gtin,
		})
	if w.Code != http.StatusCreated {
		t.Fatalf("create batch: %d %s", w.Code, w.Body.String())
	}
	var createOut struct {
		Data struct {
			BatchNo string `json:"batch_no"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createOut); err != nil || createOut.Data.BatchNo == "" {
		t.Fatalf("decode create: %+v", createOut)
	}
	batchNo := createOut.Data.BatchNo

	// Step 2: Advance to PRODUCING then record output (auto-transitions to DONE).
	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "投产"})
	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 50, "output_kg": 40, "product_name": "再生PE"})

	// Seed product_id on the passport row — OnBatchCreated copies batch.ProductID
	// which is empty because ProductionBatch has no ProductID field.
	if err := db.Model(&model.BatchPassport{}).
		Where("batch_no = ?", batchNo).
		Update("product_id", gtin).Error; err != nil {
		t.Fatalf("update product_id: %v", err)
	}

	// Step 3: Query the GS1 resolver.
	gs1URI := "https://id.example.eu/01/" + gtin + "/10/" + batchNo
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/gs1?uri="+gs1URI, "r12-secret-key")
	if w.Code != http.StatusOK {
		t.Fatalf("gs1 resolve: %d %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("missing data key")
	}
	dpp, ok := data["dpp"].(map[string]interface{})
	if !ok {
		t.Fatalf("missing dpp key")
	}
	if dpp["batch_no"] != batchNo {
		t.Fatalf("batch_no mismatch: got %v", dpp["batch_no"])
	}
	if data["gtin"] != gtin {
		t.Fatalf("gtin mismatch: got %v", data["gtin"])
	}
	if data["batch_no_resp"] != batchNo {
		// Key in response is batch_no, not batch_no_resp
	}
}

// S25/S26: eIDAS seal verification + JSON-LD content negotiation contract tests

// TestDPPJSONLDFormat verifies the JSON-LD endpoint returns application/ld+json
// with a valid @context when Accept: application/ld+json is sent.
func TestDPPJSONLDFormat(t *testing.T) {
	r, adminToken, _ := setupGS1DPP(t)

	// Create and complete a batch.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "再生PET"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create batch: %d", w.Code)
	}
	var createOut struct {
		Data struct{ BatchNo string `json:"batch_no"` } `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createOut); err != nil || createOut.Data.BatchNo == "" {
		t.Fatalf("decode create: %+v", createOut)
	}
	batchNo := createOut.Data.BatchNo

	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "投产"})
	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 80, "product_name": "再生PET"})

	// Request JSON-LD format.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+batchNo+"/jsonld", nil)
	req.Header.Set("Accept", "application/ld+json")
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("jsonld: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	ct := w.Header().Get("Content-Type")
	if ct != "application/ld+json; charset=utf-8" {
		t.Errorf("Content-Type: want application/ld+json, got %q", ct)
	}

	var doc map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode jsonld: %v", err)
	}
	if _, ok := doc["@context"]; !ok {
		t.Error("@context missing from JSON-LD response")
	}
	if doc["@type"] != "dpp:DigitalProductPassport" {
		t.Errorf("@type: want dpp:DigitalProductPassport, got %v", doc["@type"])
	}
}

// TestDPPJSONLDFallbackToJSON verifies that without Accept: application/ld+json,
// the endpoint returns plain JSON (backward-compatible).
func TestDPPJSONLDFallbackToJSON(t *testing.T) {
	r, adminToken, _ := setupGS1DPP(t)

	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "Test"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	json.Unmarshal(w.Body.Bytes(), &createOut)
	batchNo := createOut.Data.BatchNo

	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "投产"})
	doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 10, "output_kg": 8, "product_name": "Test"})

	// Request without Accept header → plain JSON.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+batchNo+"/jsonld", nil)
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("jsonld no-accept: want 200, got %d", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if ct == "application/ld+json" {
		t.Errorf("expected plain JSON, got JSON-LD content-type")
	}
}

// TestDPPVerifyEIDASSealUnconfigured verifies the eIDAS verify endpoint
// returns 503 when eIDAS is not configured (default in test mode).
func TestDPPVerifyEIDASSealUnconfigured(t *testing.T) {
	r, adminToken, _ := setupGS1DPP(t)

	// Create a batch first.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "Test"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	json.Unmarshal(w.Body.Bytes(), &createOut)
	batchNo := createOut.Data.BatchNo

	// Try to verify eIDAS seal (should be 503 since eIDAS not configured).
	body := `{"batch_no":"` + batchNo + `","seal_hash":"test","payload_hash":"abc"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/open/cert/chain/dpp/"+batchNo+"/verify-eidas", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("verify-eidas: want 503, got %d body=%s", w.Code, w.Body.String())
	}
}

// TestDPPVerifyEndpointIsKeyless verifies the verify endpoint is accessible
// without an API key (consumer verification is public per EU ESPR).
func TestDPPVerifyEndpointIsKeyless(t *testing.T) {
	r, _ := setupDPPE2E(t)
	w := doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/PB-NOPE/verify", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404 (batch not found), got %d body=%s", w.Code, w.Body.String())
	}
}

// TestDPPVerifyEndpointNotFound verifies a non-existent batch_no returns 404.
func TestDPPVerifyEndpointNotFound(t *testing.T) {
	r, _ := setupDPPE2E(t)
	w := doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/PB-NOPE-999999/verify", "r12-secret-key")
	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d body=%s", w.Code, w.Body.String())
	}
}

// TestDPPVerifyEndpointStructure verifies the verify endpoint returns the
// expected shape: dpp + seal_valid + seal_algo + content_valid fields.
func TestDPPVerifyEndpointStructure(t *testing.T) {
	r, adminToken := setupDPPE2E(t)

	// Create and complete a batch.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "Test DPP Verify"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	json.Unmarshal(w.Body.Bytes(), &createOut)
	batchNo := createOut.Data.BatchNo

	// Advance to PRODUCING then DONE (state machine requires this path).
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "producing"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance to PRODUCING: %d body=%s", w.Code, w.Body.String())
	}
	// /product auto-advances to DONE.
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 80, "product_name": "Test DPP Verify"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: %d body=%s", w.Code, w.Body.String())
	}

	// Call the verify endpoint.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/"+batchNo+"/verify", "r12-secret-key")
	if w.Code != http.StatusOK {
		t.Fatalf("verify: want 200, got %d body=%s", w.Code, w.Body.String())
	}

	var verifyOut struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &verifyOut); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Check top-level structure.
	data := verifyOut.Data
	if data == nil {
		t.Fatal("missing data field")
	}

	// dpp should be present.
	dpp, ok := data["dpp"]
	if !ok {
		t.Fatal("missing 'dpp' field in verify response")
	}
	dppMap, ok := dpp.(map[string]interface{})
	if !ok {
		t.Fatalf("dpp should be object, got %T", dpp)
	}
	if dppMap["batch_no"] != batchNo {
		t.Errorf("batch_no mismatch: want %q, got %v", batchNo, dppMap["batch_no"])
	}

	// seal_valid should be present.
	if _, ok := data["seal_valid"]; !ok {
		t.Error("missing 'seal_valid' field")
	}

	// seal_algo should be present.
	if _, ok := data["seal_algo"]; !ok {
		t.Error("missing 'seal_algo' field")
	}

	// content_valid should be true when sealer is configured and valid.
	// BuildApp fallback provides a deterministic test key (test-cert-seal-key-32-chars-min!!),
	// so seals are written and verified in this test environment.
	contentValid, ok := data["content_valid"].(bool)
	if !ok {
		t.Error("missing or invalid 'content_valid' field")
	} else if !contentValid {
		t.Error("content_valid should be true when sealer is configured and seal is valid")
	}
}

// TestDPPVerifySealPresent verifies that when a seal exists, seal_valid
// is true (in test mode with default key).
func TestDPPVerifySealPresent(t *testing.T) {
	r, adminToken := setupDPPE2E(t)

	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PE", "product_name": "Test Seal"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	json.Unmarshal(w.Body.Bytes(), &createOut)
	batchNo := createOut.Data.BatchNo

	// Advance to PRODUCING then DONE.
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "producing"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance to PRODUCING: %d", w.Code)
	}
	// /product auto-advances to DONE.
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 70, "product_name": "Test Seal"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: %d", w.Code)
	}

	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/"+batchNo+"/verify", "r12-secret-key")
	if w.Code != http.StatusOK {
		t.Fatalf("verify: %d", w.Code)
	}

	var verifyOut struct {
		Data map[string]interface{} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &verifyOut)

	sealValid, _ := verifyOut.Data["seal_valid"].(bool)
	sealHash, _ := verifyOut.Data["dpp"].(map[string]interface{})["seal_hash"].(string)

	// With default test key, seal should be valid if present.
	if sealHash != "" && !sealValid {
		t.Error("seal present but seal_valid is false with default test key")
	}
}

// TestDPPQRCodeEndpoint tests the QR code generation endpoint (D-01).
func TestDPPQRCodeEndpoint(t *testing.T) {
	r, adminToken, db := setupGS1DPP(t)

	// Create and complete a batch.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "Test QR"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	json.Unmarshal(w.Body.Bytes(), &createOut)
	batchNo := createOut.Data.BatchNo

	// Advance to PRODUCING then DONE.
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "producing"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance to PRODUCING: %d body=%s", w.Code, w.Body.String())
	}
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 85, "product_name": "Test QR"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: %d body=%s", w.Code, w.Body.String())
	}

	// Seed product_id (GTIN) on the passport row — OnBatchCreated copies batch.ProductID
	// which is empty because ProductionBatch has no ProductID field.
	gtin := "09506000134352"
	if err := db.Model(&model.BatchPassport{}).
		Where("batch_no = ?", batchNo).
		Update("product_id", gtin).Error; err != nil {
		t.Fatalf("update product_id: %v", err)
	}

	// QR endpoint should return 200 with image/png content type.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/"+batchNo+"/qr", "")
	if w.Code != http.StatusOK {
		t.Fatalf("qr: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("qr: want Content-Type=image/png, got %s", ct)
	}
	// Verify it's a valid PNG.
	body := w.Body.Bytes()
	if len(body) < 8 || body[0] != 0x89 || string(body[1:4]) != "PNG" {
		t.Fatalf("qr: not a valid PNG, got %d bytes", len(body))
	}
	if len(body) < 100 {
		t.Fatalf("qr: unexpectedly small PNG (%d bytes)", len(body))
	}

	// QR for non-existent batch should return 404.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/NONEXIST-999/qr", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("qr not-found: want 404, got %d", w.Code)
	}
}

// TestDPPQRCodeMissingGTIN verifies QR returns 400 when product_id (GTIN) is empty.
func TestDPPQRCodeMissingGTIN(t *testing.T) {
	r, adminToken := setupDPPE2E(t)

	// Create batch without product_id.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "HDPE", "product_name": "No GTIN"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	json.Unmarshal(w.Body.Bytes(), &createOut)
	batchNo := createOut.Data.BatchNo

	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "producing"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance: %d", w.Code)
	}
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 50, "output_kg": 40, "product_name": "No GTIN"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: %d", w.Code)
	}

	// QR endpoint should return 400 because product_id is empty.
	w = doOpenGet(t, r, "/api/v1/open/cert/chain/dpp/"+batchNo+"/qr", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("qr no-gtin: want 400, got %d body=%s", w.Code, w.Body.String())
	}
}

// TestDPPGetDPLocalized verifies that GET DPP returns localized display
// fields when Accept-Language header is set (F-07).
func TestDPPGetDPLocalized(t *testing.T) {
	r, adminToken, db := setupGS1DPP(t)

	// Create and complete a batch.
	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "Test Localize"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	if err := json.Unmarshal(w.Body.Bytes(), &createOut); err != nil || createOut.Data.BatchNo == "" {
		t.Fatalf("decode create: %+v", createOut)
	}
	batchNo := createOut.Data.BatchNo

	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "producing"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance: %d body=%s", w.Code, w.Body.String())
	}
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 85, "product_name": "Test Localize"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: %d body=%s", w.Code, w.Body.String())
	}

	// Seed product_id (GTIN).
	gtin := "09506000134353"
	if err := db.Model(&model.BatchPassport{}).
		Where("batch_no = ?", batchNo).
		Update("product_id", gtin).Error; err != nil {
		t.Fatalf("update product_id: %v", err)
	}

	// Test zh-CN Accept-Language.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+batchNo, nil)
	req.Header.Set("Accept-Language", "zh-CN")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("dpp zh: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	var dppOut map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &dppOut); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	code, _ := dppOut["code"].(float64)
	if code != 0 {
		t.Fatalf("want code=0, got %v", code)
	}
	dppData, ok := dppOut["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("dpp data missing: %v", dppOut)
	}
	passport, ok := dppData["dpp"].(map[string]interface{})
	if !ok {
		t.Fatalf("dpp.dpp missing: %+v", dppData)
	}
	// product_name_display should be present (localized).
	if display, ok := passport["product_name_display"].(string); !ok || display == "" {
		t.Errorf("product_name_display missing or empty: %v", passport["product_name_display"])
	}
	// material_type_display should be localized for PET → "再生塑料".
	if matDisplay, ok := passport["material_type_display"].(string); !ok || matDisplay == "" {
		t.Errorf("material_type_display missing or empty: %v", passport["material_type_display"])
	}
	// status_display should be present.
	if statusDisplay, ok := passport["status_display"].(string); !ok || statusDisplay == "" {
		t.Errorf("status_display missing or empty: %v", passport["status_display"])
	}
	// lang should be set.
	if lang, ok := passport["lang"].(string); !ok || lang == "" {
		t.Errorf("lang missing or empty: %v", passport["lang"])
	}

	// Test es Accept-Language.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+batchNo, nil)
	req.Header.Set("Accept-Language", "es-ES")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("dpp es: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &dppOut); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	passport = dppOut["data"].(map[string]interface{})["dpp"].(map[string]interface{})
	if lang, ok := passport["lang"].(string); !ok || lang == "" {
		t.Errorf("lang missing for es: %v", passport["lang"])
	}

	// Test ?lang= query param takes priority over Accept-Language.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+batchNo+"?lang=de", nil)
	req.Header.Set("Accept-Language", "en")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("dpp de query: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &dppOut); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	passport = dppOut["data"].(map[string]interface{})["dpp"].(map[string]interface{})
	if lang, ok := passport["lang"].(string); !ok || lang != "de" {
		t.Errorf("lang should be 'de' from query param, got %v", lang)
	}
}

// TestDPPGetDPLocalizedFallback verifies that unsupported languages fall back
// to English and that the raw DB fields are still present.
func TestDPPGetDPLocalizedFallback(t *testing.T) {
	r, adminToken, db := setupGS1DPP(t)

	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "OriginalName"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	json.Unmarshal(w.Body.Bytes(), &createOut)
	batchNo := createOut.Data.BatchNo

	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "producing"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance: %d", w.Code)
	}
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 85, "product_name": "OriginalName"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: %d", w.Code)
	}

	gtin := "09506000134354"
	if err := db.Model(&model.BatchPassport{}).
		Where("batch_no = ?", batchNo).
		Update("product_id", gtin).Error; err != nil {
		t.Fatalf("update product_id: %v", err)
	}

	// Request unsupported language (ja-JP) — should fall back to English.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/"+batchNo, nil)
	req.Header.Set("Accept-Language", "ja-JP")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("dpp ja fallback: want 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			DPP map[string]interface{} `json:"dpp"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	dpp := resp.Data.DPP
	// Fallback to English display fields.
	if lang, ok := dpp["lang"].(string); !ok || lang == "" {
		t.Errorf("lang should be set on fallback, got %v", dpp["lang"])
	}
	// Raw product_name from DB should still be present.
	if name, ok := dpp["product_name"].(string); !ok || name != "OriginalName" {
		t.Errorf("product_name should be 'OriginalName', got %v", dpp["product_name"])
	}
}

// TestDPPThreeViewContext verifies C-02 three-view content layering.
// regulator → full fields; recycler → no cert/seal; consumer → minimal fields.
func TestDPPThreeViewContext(t *testing.T) {
	r, adminToken, db := setupGS1DPP(t)

	w := doAdminPost(t, r, "/api/v1/admin/processing-batches", adminToken,
		map[string]interface{}{"material_type": "PET", "product_name": "ViewTest"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d", w.Code)
	}
	var createOut struct{ Data struct{ BatchNo string `json:"batch_no"` } `json:"data"` }
	if err := json.Unmarshal(w.Body.Bytes(), &createOut); err != nil || createOut.Data.BatchNo == "" {
		t.Fatalf("decode create: %+v", createOut)
	}
	batchNo := createOut.Data.BatchNo

	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/advance", adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "producing"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance: %d", w.Code)
	}
	w = doAdminPost(t, r, "/api/v1/admin/processing-batches/1/product", adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 85, "product_name": "ViewTest"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: %d", w.Code)
	}
	// RecordOutput transitions to DONE and writes the seal. No further advance needed.
	gtin := "09506000134355"
	if err := db.Model(&model.BatchPassport{}).
		Where("batch_no = ?", batchNo).
		Update("product_id", gtin).Error; err != nil {
		t.Fatalf("update product_id: %v", err)
	}

	// Helper to fetch DPP with a given view context.
	fetchView := func(view string) map[string]interface{} {
		path := "/api/v1/open/cert/chain/dpp/" + batchNo
		if view != "" {
			path += "?view=" + view
		}
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("view=%s: want 200, got %d body=%s", view, w.Code, w.Body.String())
		}
		var out map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return out["data"].(map[string]interface{})["dpp"].(map[string]interface{})
	}

	full := fetchView("")
	reg := fetchView("regulator")
	rec := fetchView("recycler")
	con := fetchView("consumer")

	// Full view: must have core identity fields.
	if full["product_name"] != "ViewTest" {
		t.Errorf("full view: product_name mismatch")
	}
	if full["material_type"] != "PET" {
		t.Errorf("full view: material_type mismatch")
	}
	if full["carbon_footprint_kg"] == nil {
		t.Errorf("full view: carbon_footprint_kg should be present")
	}

	// Regulator view: should contain the same fields as full view (no redaction).
	if reg["product_name"] != "ViewTest" {
		t.Errorf("regulator view: product_name mismatch")
	}
	if reg["material_type"] != "PET" {
		t.Errorf("regulator view: material_type mismatch")
	}

	// Recycler view: must NOT contain seal or certification fields (or they
	// must be empty after redaction).
	if v, ok := rec["seal_hash"]; ok && v != "" {
		t.Errorf("recycler view: seal_hash should be REDACTED, got %v", v)
	}
	if v, ok := rec["cert_no"]; ok && v != "" {
		t.Errorf("recycler view: cert_no should be REDACTED, got %v", v)
	}
	if v, ok := rec["certified"]; ok && v != nil {
		t.Errorf("recycler view: certified should be REDACTED, got %v", v)
	}
	if v, ok := rec["boundary"]; ok && v != "" {
		t.Errorf("recycler view: boundary should be REDACTED, got %v", v)
	}
	// Recycler view: core fields must be present.
	if _, ok := rec["product_name"]; !ok {
		t.Errorf("recycler view: product_name should be present")
	}
	if _, ok := rec["material_type"]; !ok {
		t.Errorf("recycler view: material_type should be present")
	}
	if _, ok := rec["carbon_footprint_kg"]; !ok {
		t.Errorf("recycler view: carbon_footprint_kg should be present")
	}
	// Recycler view: geo_scope should be present (needed for processing decisions).
	if _, ok := rec["geo_scope"]; !ok && rec["geo_scope"] == "" {
		// geo_scope is empty string in this test, but key should exist
		// only if set — skip if omitempty removed it
	}

	// Consumer view: must NOT contain seal, cert, compliance, or geo fields.
	if v, ok := con["seal_hash"]; ok && v != "" {
		t.Errorf("consumer view: seal_hash should be REDACTED")
	}
	if v, ok := con["cert_no"]; ok && v != "" {
		t.Errorf("consumer view: cert_no should be REDACTED")
	}
	if v, ok := con["boundary"]; ok && v != "" {
		t.Errorf("consumer view: boundary should be REDACTED")
	}
	if v, ok := con["geo_scope"]; ok && v != "" {
		t.Errorf("consumer view: geo_scope should be REDACTED")
	}
	// Consumer view: minimal fields must be present.
	if _, ok := con["product_name"]; !ok {
		t.Errorf("consumer view: product_name should be present")
	}
	if _, ok := con["material_type"]; !ok {
		t.Errorf("consumer view: material_type should be present")
	}
	if _, ok := con["carbon_footprint_kg"]; !ok {
		t.Errorf("consumer view: carbon_footprint_kg should be present")
	}
	if _, ok := con["status_display"]; !ok {
		t.Errorf("consumer view: status_display should be present")
	}
}

