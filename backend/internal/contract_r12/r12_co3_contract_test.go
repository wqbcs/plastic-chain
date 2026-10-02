package contract_r12

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

// utc8 is the canonical server timezone used by the CO-3 contract tests so the
// locally recomputed payload hash matches the service's formatDateUTC8 output.
var utc8 = time.FixedZone("UTC+8", 8*3600)

// setupR12CO3 builds the engine against a fresh in-memory sqlite DB and seeds
// the minimal CO-3 fixtures: an admin (user 1) bound to a PROCESSING_SHOP org,
// the carbon-wellbeing API key (for the read-only /open endpoints), and returns
// the engine, admin token, C-end token, the certifiable org id and the DB
// handle (so the C-end trace chain can be seeded directly).
func setupR12CO3(t *testing.T) (*gin.Engine, string, string, uint64, *gorm.DB) {
	t.Helper()

	os.Setenv("JWT_SECRET", "test-secret")
	os.Setenv("DB_USER", "x")
	os.Setenv("DB_PASSWORD", "x")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	if err := db.AutoMigrate(
		&model.User{},
		&model.ExchangeItem{},
		&model.ExchangeOrder{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		&model.RecyclingOrder{},
		&model.PointsTransaction{},
		&model.Challenge{},
		&model.Team{},
		&model.TeamMember{},
		&model.CarbonAccount{},
		&model.Organization{},
		&model.ContestTemplate{},
		&model.ContestTemplateOrg{},
		&model.Product{},
		&model.Notification{},
		&model.ProductionBatch{},
		&model.CertRecord{},
		&model.SourceRecord{},
		&model.OrgCertAuditLog{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := []model.User{
		{OpenID: "co3_admin", InviteCode: "CO3ADM", Nickname: "Admin", Status: "ACTIVE"},
		{OpenID: "co3_user", InviteCode: "CO3USR", Nickname: "User", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user %d: %v", i, err)
		}
	}

	shop := &model.Organization{Name: "绿源加工坊", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	if err := db.Create(shop).Error; err != nil {
		t.Fatalf("seed org: %v", err)
	}
	// Bind admin (user 1) to this shop so the processing-shop flow writes batches into it.
	if err := db.Create(&model.SysConfig{
		ConfigKey:   fmt.Sprintf("shop.operator.%d", 1),
		ConfigValue: strconv.FormatUint(shop.ID, 10),
	}).Error; err != nil {
		t.Fatalf("seed shop binding: %v", err)
	}
	// API key for the read-only /open endpoints.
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
	userToken, err := jwt.GenerateAccessToken(2, "user")
	if err != nil {
		t.Fatalf("user token: %v", err)
	}

	return app.BuildApp(db), adminToken, userToken, shop.ID, db
}

// doPut sends a PUT request (the org update endpoint is registered as PUT).
func doPut(t *testing.T, r *gin.Engine, path, token string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatalf("encode body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPut, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// markOrgCert drives the admin PUT /organizations/:id endpoint to mark / revoke
// / update the producer certification of an org. It asserts a 200 response.
func markOrgCert(t *testing.T, r *gin.Engine, adminToken string, orgID uint64, body map[string]interface{}) {
	t.Helper()
	w := doPut(t, r, fmt.Sprintf("/api/v1/admin/organizations/%d", orgID), adminToken, body)
	if w.Code != http.StatusOK {
		t.Fatalf("mark org cert: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("mark org cert code: want 0, got %d", resp.Code)
	}
}

// seedTraceChain creates a finished-good Product bound to a ProductionBatch
// owned by the given (certified) org, returning the product's unique trace
// code consumed by the C-end GET /api/v1/source/:code endpoint. Seeding via DB
// is used because the processing-shop flow stores the trace code only on the
// batch, not as a Product.UniqueCode (the source endpoint looks up by
// UniqueCode). Each test gets a fresh :memory: DB so the fixed code is unique.
func seedTraceChain(t *testing.T, db *gorm.DB, orgID uint64) string {
	t.Helper()
	code := "TRACE-CO3"
	batch := &model.ProductionBatch{BatchNo: "PB-CO3", OrgID: orgID, MaterialType: "PET", Status: model.BatchDone}
	if err := db.Create(batch).Error; err != nil {
		t.Fatalf("seed batch: %v", err)
	}
	product := &model.Product{
		UniqueCode:        code,
		ProductionBatchID: batch.ID,
		MaterialType:      "PET",
		ProductName:       "再生颗粒",
		Status:            "AVAILABLE",
	}
	if err := db.Create(product).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	// A provenance node so the timeline is non-empty.
	if err := db.Create(&model.SourceRecord{
		ProductID: product.ID, Stage: "PRODUCED", Operator: "SYSTEM",
		StageData: `{"source_station":"上海仓","material_type":"PET","merchant_name":"绿源","batch_code":"PB-CO3","pickup_point":"浦东"}`,
	}).Error; err != nil {
		t.Fatalf("seed source record: %v", err)
	}
	return code
}

// getSource decodes the C-end trace payload.
func getSource(t *testing.T, r *gin.Engine, code string) map[string]interface{} {
	t.Helper()
	w := doGet(t, r, "/api/v1/source/"+code, "")
	if w.Code != http.StatusOK {
		t.Fatalf("source: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	mustDecode(t, w, &resp)
	if resp.Code != 0 {
		t.Fatalf("source code: want 0, got %d", resp.Code)
	}
	var data map[string]interface{}
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		t.Fatalf("decode source data: %v", err)
	}
	return data
}

// ===== CO-3 契约 / 对抗测试 =====

// TestOrgCertCO3MarkVisibleOnTrace verifies the PRD contract: once an admin
// marks the producer certified, the C-end trace page surfaces the producer
// certification (badge visible, cert_type + payload_hash present) via the real
// /source/:code endpoint.
func TestOrgCertCO3MarkVisibleOnTrace(t *testing.T) {
	r, adminToken, _, orgID, db := setupR12CO3(t)

	// Mark the org certified (dates RFC3339 UTC).
	issued := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	expires := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified":        true,
		"cert_type":        "RCS",
		"cert_no":          "RCS-CO3-1",
		"cert_issued_at":   issued.Format(time.RFC3339),
		"cert_expires_at":  expires.Format(time.RFC3339),
		"cert_logo_url":    "https://cdn.example.com/logo.png",
		"factory_tour_url": "https://cdn.example.com/tour.mp4",
	})

	// Build a real trace chain into this (now certified) org.
	code := seedTraceChain(t, db, orgID)

	data := getSource(t, r, code)
	producerRaw, ok := data["producer"].(map[string]interface{})
	if !ok {
		t.Fatalf("producer field missing / wrong type: %+v", data["producer"])
	}
	if producerRaw["certified"] != true {
		t.Errorf("producer should be certified (badge visible): %+v", producerRaw)
	}
	if producerRaw["cert_type"] != "RCS" {
		t.Errorf("producer cert_type: want RCS, got %v", producerRaw["cert_type"])
	}
	if len(producerRaw["payload_hash"].(string)) != 64 {
		t.Errorf("producer payload_hash: want 64-char sha256, got %v", producerRaw["payload_hash"])
	}
	if producerRaw["verify_url"] == nil || producerRaw["verify_url"].(string) == "" {
		t.Errorf("producer verify_url missing: %+v", producerRaw)
	}
}

// TestOrgCertCO3OpenNoLogin verifies the read-only /open/org-cert/:org_id
// endpoint is reachable WITHOUT a JWT login (no Authorization header) as long
// as the API key is presented, and is rejected (401 / 2008) when the key is
// absent. This is the "不登录可读" contract.
func TestOrgCertCO3OpenNoLogin(t *testing.T) {
	r, adminToken, _, orgID, _ := setupR12CO3(t)

	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified": true, "cert_type": "GRS", "cert_no": "GRS-CO3-OPEN",
	})

	path := fmt.Sprintf("/api/v1/open/org-cert/%d", orgID)

	// No API key, no JWT -> 401 / 2008 (APIKeyInvalid).
	wNoKey := doGet(t, r, path, "")
	if wNoKey.Code != http.StatusUnauthorized {
		t.Fatalf("no key: want 401, got %d (%s)", wNoKey.Code, wNoKey.Body.String())
	}
	var noKeyBody struct {
		Code int `json:"code"`
	}
	mustDecode(t, wNoKey, &noKeyBody)
	if noKeyBody.Code != errcode.APIKeyInvalid {
		t.Fatalf("no key code: want %d, got %d", errcode.APIKeyInvalid, noKeyBody.Code)
	}

	// Valid API key, NO JWT Authorization header -> 200 (no login required).
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("open with api key (no login): want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var open struct {
		Code int `json:"code"`
		Data struct {
			Certified   bool   `json:"certified"`
			CertType    string `json:"cert_type"`
			PayloadHash string `json:"payload_hash"`
		} `json:"data"`
	}
	mustDecode(t, w, &open)
	if open.Code != 0 {
		t.Fatalf("open code: want 0, got %d", open.Code)
	}
	if !open.Data.Certified {
		t.Errorf("open should report certified=true")
	}
	if open.Data.CertType != "GRS" {
		t.Errorf("open cert_type: want GRS, got %q", open.Data.CertType)
	}
	if len(open.Data.PayloadHash) != 64 {
		t.Errorf("open payload_hash: want 64 chars, got %q", open.Data.PayloadHash)
	}
}

// TestOrgCertCO3PayloadHashRecomputable is the **transparency** contract: the
// payload_hash returned by the OPEN verify endpoint must equal a hash a third
// party recomputes independently from the documented canonical shape (§7.2).
//
// ⚠️ 这里原本写的是 "anti-tamper contract"，那是一处措辞错误，S10 予以纠正。
// 无密钥 sha256 的"任何人可复现"与"防篡改"是**互斥**的两个性质：正因为任何人
// 都能算，改完数据的人也能算。这个测试守的是可复现性（公示口径可被独立验算），
// 不是防篡改。真正的防篡改依赖服务端密钥的 HMAC 印章——见 pkg/certseal 与
// CertRecord.integrity_seal。
//
// 断言本身一个字都不用改：它验的行为一直是对的，错的是贴在上面的标签。
// 组织认证（org-cert）目前只有可复现摘要、没有印章，已登记为 S11 后续项。
func TestOrgCertCO3PayloadHashRecomputable(t *testing.T) {
	r, adminToken, _, orgID, _ := setupR12CO3(t)

	issued := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	expires := time.Date(2031, 6, 1, 0, 0, 0, 0, time.UTC)
	certType, certNo := "RCS", "RCS-CO3-HASH"
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified":       true,
		"cert_type":       certType,
		"cert_no":         certNo,
		"cert_issued_at":  issued.Format(time.RFC3339),
		"cert_expires_at": expires.Format(time.RFC3339),
	})

	// Read the hash from the OPEN endpoint.
	path := fmt.Sprintf("/api/v1/open/org-cert/%d", orgID)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("open: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var open struct {
		Data struct {
			PayloadHash string `json:"payload_hash"`
		} `json:"data"`
	}
	mustDecode(t, w, &open)
	if len(open.Data.PayloadHash) != 64 {
		t.Fatalf("unexpected payload_hash: %q", open.Data.PayloadHash)
	}

	// Independent local recomputation using the documented canonical order.
	type localCanonical struct {
		SubjectType   string `json:"subject_type"`
		SubjectID     uint64 `json:"subject_id"`
		CertType      string `json:"cert_type"`
		CertNo        string `json:"cert_no"`
		Certified     bool   `json:"certified"`
		CertIssuedAt  string `json:"cert_issued_at"`
		CertExpiresAt string `json:"cert_expires_at"`
	}
	c := localCanonical{
		SubjectType:   model.CertSubjectProducer,
		SubjectID:     orgID,
		CertType:      certType,
		CertNo:        certNo,
		Certified:     true,
		CertIssuedAt:  issued.In(utc8).Format(time.RFC3339),
		CertExpiresAt: expires.In(utc8).Format(time.RFC3339),
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal canonical: %v", err)
	}
	sum := sha256.Sum256(b)
	expect := hex.EncodeToString(sum[:])

	if expect != open.Data.PayloadHash {
		t.Fatalf("payload_hash mismatch:\n  stored = %s\n  local  = %s\n  canonical = %s",
			open.Data.PayloadHash, expect, string(b))
	}
}

// TestOrgCertCO3RevokeHidesBadge verifies the PRD contract: after revocation the
// C-end trace page no longer shows the producer badge (certified=false), while
// the historical cert_type/cert_no are still returned for transparency, and the
// OPEN verify endpoint also reports certified=false.
func TestOrgCertCO3RevokeHidesBadge(t *testing.T) {
	r, adminToken, _, orgID, db := setupR12CO3(t)

	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{
		"certified": true, "cert_type": "ESG", "cert_no": "ESG-CO3-REV",
	})
	code := seedTraceChain(t, db, orgID)

	// While certified, the badge is visible.
	data := getSource(t, r, code)
	producerRaw := data["producer"].(map[string]interface{})
	if producerRaw["certified"] != true {
		t.Fatalf("expected certified=true before revoke: %+v", producerRaw)
	}

	// Revoke.
	markOrgCert(t, r, adminToken, orgID, map[string]interface{}{"certified": false})

	// Badge hidden now (certified=false), history preserved.
	data = getSource(t, r, code)
	producerRaw = data["producer"].(map[string]interface{})
	if producerRaw["certified"] != false {
		t.Errorf("expected certified=false after revoke: %+v", producerRaw)
	}
	if producerRaw["cert_type"] != "ESG" {
		t.Errorf("historical cert_type should be preserved: %+v", producerRaw)
	}
	if producerRaw["cert_no"] != "ESG-CO3-REV" {
		t.Errorf("historical cert_no should be preserved: %+v", producerRaw)
	}

	// OPEN verify also reports certified=false.
	path := fmt.Sprintf("/api/v1/open/org-cert/%d", orgID)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("open: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var open struct {
		Data struct {
			Certified bool   `json:"certified"`
			CertType  string `json:"cert_type"`
			CertNo    string `json:"cert_no"`
		} `json:"data"`
	}
	mustDecode(t, w, &open)
	if open.Data.Certified {
		t.Errorf("open should report certified=false after revoke")
	}
	if open.Data.CertType != "ESG" || open.Data.CertNo != "ESG-CO3-REV" {
		t.Errorf("open history should be preserved: %+v", open.Data)
	}
}
