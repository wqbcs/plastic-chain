// Package contract_r12 holds httptest integration tests for the R12 第三波
// endpoints (FE-2 加工坊协作端, FE-5 链上存证/碳普惠, OP-2 不涉及). They drive the
// real gin engine built by app.BuildApp against an in-memory sqlite database —
// the same contract approach as the existing internal/contract package, kept in
// a separate package so the R12 fixtures do not perturb second-wave tests.
package contract_r12

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// setupR12 builds the engine against a fresh in-memory sqlite DB, seeds R12
// fixtures, and returns the engine plus admin (user 1) and C-end (user 2) tokens.
func setupR12(t *testing.T) (*gin.Engine, string, string) {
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

	// Migrate every table BuildApp (or the handlers under test) may touch.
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
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	seedR12(t, db)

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

	return app.BuildApp(db), adminToken, userToken
}

// seedR12 creates the minimal fixtures needed by the R12 contract tests:
//   - user 1 (admin, bound to a PROCESSING_SHOP org)
//   - user 2 (C-end captain, carbon account 30, captain of a team)
//   - user 3 (team member, carbon account 20)
//   - a PROCESSING_SHOP org bound to admin via shop.operator.1
//   - the carbon-wellbeing api key
//   - a team (user 2 captain, user 3 member) for TEAM cert aggregation (50kg)
func seedR12(t *testing.T, db *gorm.DB) {
	t.Helper()

	users := []model.User{
		{OpenID: "r12_admin", InviteCode: "R12ADM", Nickname: "Admin", Status: "ACTIVE"},
		{OpenID: "r12_user", InviteCode: "R12USR", Nickname: "User", Status: "ACTIVE"},
		{OpenID: "r12_mbr", InviteCode: "R12MBR", Nickname: "Member", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user %d: %v", i, err)
		}
	}
	// user 1 has no carbon account needed; user 2 = 30, user 3 = 20.
	require2(t, db.Create(&model.CarbonAccount{UserID: 2, TotalCarbonReductionKg: 30, BadgeLevel: "SILVER"}).Error)
	require2(t, db.Create(&model.CarbonAccount{UserID: 3, TotalCarbonReductionKg: 20}).Error)

	shop := &model.Organization{Name: "绿源加工坊", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	require2(t, db.Create(shop).Error)
	require2(t, db.Create(&model.SysConfig{
		ConfigKey:   fmt.Sprintf("shop.operator.%d", 1),
		ConfigValue: strconv.FormatUint(shop.ID, 10),
	}).Error)
	require2(t, db.Create(&model.SysConfig{
		ConfigKey:   "carbon.wellbeing.api_key",
		ConfigValue: "r12-secret-key",
	}).Error)

	team := &model.Team{Name: "R12Team", Type: "CLASS", Status: "ACTIVE", InviteCode: "R12TM", CaptainUserID: 2}
	require2(t, db.Create(team).Error)
	require2(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: 2, Role: "captain"}).Error)
	require2(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: 3, Role: "member"}).Error)
}

func require2(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
}

// ===== request helpers =====

func doGet(t *testing.T, r *gin.Engine, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doPost(t *testing.T, r *gin.Engine, path, token string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatalf("encode body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func mustDecode(t *testing.T, w *httptest.ResponseRecorder, v interface{}) {
	t.Helper()
	if err := json.NewDecoder(w.Body).Decode(v); err != nil {
		t.Fatalf("decode body: %v\nbody: %s", err, w.Body.String())
	}
}

// ===== FE-2 加工坊协作端 契约 =====

// TestProcessingShopFlow exercises the admin processing-shop lifecycle end to end:
// list shops -> create batch -> list -> advance -> record product -> detail.
func TestProcessingShopFlow(t *testing.T) {
	r, adminToken, _ := setupR12(t)

	// 1) List processing shops (dropdown).
	w := doGet(t, r, "/api/v1/admin/processing-shops", adminToken)
	if w.Code != http.StatusOK {
		t.Fatalf("list shops: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var shops struct {
		Code int `json:"code"`
		Data struct {
			Shops []struct {
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"shops"`
		} `json:"data"`
	}
	mustDecode(t, w, &shops)
	if shops.Code != 0 {
		t.Fatalf("list shops code: want 0, got %d", shops.Code)
	}
	found := false
	for _, s := range shops.Data.Shops {
		if s.Name == "绿源加工坊" && s.Type == model.OrgTypeProcessingShop {
			found = true
		}
	}
	if !found {
		t.Fatalf("processing-shop org not returned: %+v", shops.Data.Shops)
	}

	// 2) Create a batch.
	w = doPost(t, r, "/api/v1/admin/processing-batches", adminToken, map[string]interface{}{
		"material_type": "PET", "product_name": "再生颗粒", "remark": "测试",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create batch: want 201, got %d (%s)", w.Code, w.Body.String())
	}
	var created struct {
		Code int `json:"code"`
		Data struct {
			ID      float64 `json:"id"`
			BatchNo string  `json:"batch_no"`
			Status  string  `json:"status"`
		} `json:"data"`
	}
	mustDecode(t, w, &created)
	if created.Code != 0 {
		t.Fatalf("create batch code: want 0, got %d", created.Code)
	}
	if created.Data.BatchNo == "" || created.Data.Status != model.BatchPending {
		t.Fatalf("create batch shape: %+v", created.Data)
	}
	batchID := uint64(created.Data.ID)

	// 3) List batches (org-isolated) -> 1.
	w = doGet(t, r, "/api/v1/admin/processing-batches", adminToken)
	if w.Code != http.StatusOK {
		t.Fatalf("list batches: want 200, got %d (%s)", w.Code, w.Body.String())
	}

	// 4) Advance PENDING -> PRODUCING.
	w = doPost(t, r, fmt.Sprintf("/api/v1/admin/processing-batches/%d/advance", batchID), adminToken,
		map[string]string{"to_status": model.BatchProducing, "remark": "投产"})
	if w.Code != http.StatusOK {
		t.Fatalf("advance: want 200, got %d (%s)", w.Code, w.Body.String())
	}

	// 5) Record product -> DONE + trace code.
	w = doPost(t, r, fmt.Sprintf("/api/v1/admin/processing-batches/%d/product", batchID), adminToken,
		map[string]interface{}{"input_kg": 100, "output_kg": 80, "product_name": "环保颗粒"})
	if w.Code != http.StatusOK {
		t.Fatalf("record product: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var prod struct {
		Code int `json:"code"`
		Data struct {
			TraceCode string `json:"trace_code"`
			Status    string `json:"status"`
		} `json:"data"`
	}
	mustDecode(t, w, &prod)
	if prod.Code != 0 {
		t.Fatalf("record product code: want 0, got %d", prod.Code)
	}
	if prod.Data.TraceCode == "" || prod.Data.Status != model.BatchDone {
		t.Fatalf("record product shape: %+v", prod.Data)
	}

	// 6) Detail reflects DONE + dual metering.
	w = doGet(t, r, fmt.Sprintf("/api/v1/admin/processing-batches/%d", batchID), adminToken)
	if w.Code != http.StatusOK {
		t.Fatalf("detail: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var det struct {
		Code int `json:"code"`
		Data struct {
			Status    string  `json:"status"`
			TraceCode string  `json:"trace_code"`
			OutputKg  float64 `json:"output_kg"`
		} `json:"data"`
	}
	mustDecode(t, w, &det)
	if det.Code != 0 {
		t.Fatalf("detail code: want 0, got %d", det.Code)
	}
	if det.Data.Status != model.BatchDone {
		t.Errorf("detail status: want DONE, got %q", det.Data.Status)
	}
	if det.Data.OutputKg != 80 {
		t.Errorf("detail output_kg: want 80, got %v", det.Data.OutputKg)
	}
}

// TestProcessingShopUnboundAdmin verifies a non-bound admin gets 403/ShopNotBound.
func TestProcessingShopUnboundAdmin(t *testing.T) {
	r, _, _ := setupR12(t)

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	otherAdmin, err := jwt.GenerateAccessToken(99, "admin")
	if err != nil {
		t.Fatalf("other admin token: %v", err)
	}

	w := doPost(t, r, "/api/v1/admin/processing-batches", otherAdmin, map[string]interface{}{"material_type": "PET"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("unbound create: want 403, got %d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
	}
	mustDecode(t, w, &body)
	if body.Code != errcode.ShopNotBound {
		t.Fatalf("unbound code: want %d, got %d", errcode.ShopNotBound, body.Code)
	}
}

// ===== FE-5 链上存证 / 碳普惠 契约 =====

// TestCertIssueAndView verifies C-end issue + list + view-by-no with the
// tamper-evident payload hash.
func TestCertIssueAndView(t *testing.T) {
	r, _, userToken := setupR12(t)

	// Issue a USER certificate (user 2 has carbon account 30).
	w := doPost(t, r, "/api/v1/certificates/issue", userToken, map[string]string{"subject_type": model.CertSubjectUser})
	if w.Code != http.StatusCreated {
		t.Fatalf("issue: want 201, got %d (%s)", w.Code, w.Body.String())
	}
	var issue struct {
		Code int `json:"code"`
		Data struct {
			CertNo      string  `json:"cert_no"`
			CarbonKg    float64 `json:"carbon_kg"`
			SubjectType string  `json:"subject_type"`
		} `json:"data"`
	}
	mustDecode(t, w, &issue)
	if issue.Code != 0 {
		t.Fatalf("issue code: want 0, got %d", issue.Code)
	}
	if issue.Data.CertNo == "" || issue.Data.SubjectType != model.CertSubjectUser {
		t.Fatalf("issue shape: %+v", issue.Data)
	}
	if issue.Data.CarbonKg != 30 {
		t.Errorf("issue carbon_kg: want 30, got %v", issue.Data.CarbonKg)
	}
	certNo := issue.Data.CertNo

	// My certificates.
	w = doGet(t, r, "/api/v1/certificates/me", userToken)
	if w.Code != http.StatusOK {
		t.Fatalf("my certs: want 200, got %d (%s)", w.Code, w.Body.String())
	}

	// View by cert_no.
	w = doGet(t, r, "/api/v1/certificates/"+certNo, userToken)
	if w.Code != http.StatusOK {
		t.Fatalf("view: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var view struct {
		Code int `json:"code"`
		Data struct {
			CertNo      string `json:"cert_no"`
			PayloadHash string `json:"payload_hash"`
		} `json:"data"`
	}
	mustDecode(t, w, &view)
	if view.Code != 0 {
		t.Fatalf("view code: want 0, got %d", view.Code)
	}
	if view.Data.CertNo != certNo {
		t.Errorf("view cert_no mismatch: %q != %q", view.Data.CertNo, certNo)
	}
	if len(view.Data.PayloadHash) != 64 {
		t.Errorf("view payload_hash: want 64-char sha256, got %q", view.Data.PayloadHash)
	}
}

// TestCarbonPublicApiKey verifies the API-key protected read-only carbon endpoint.
func TestCarbonPublicApiKey(t *testing.T) {
	r, _, _ := setupR12(t)
	path := "/api/v1/carbon/public?user_id=2"

	// No key -> 401 / 2008.
	w := doGet(t, r, path, "")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("no key: want 401, got %d (%s)", w.Code, w.Body.String())
	}
	var codeBody struct {
		Code int `json:"code"`
	}
	mustDecode(t, w, &codeBody)
	if codeBody.Code != errcode.APIKeyInvalid {
		t.Fatalf("no key code: want %d, got %d", errcode.APIKeyInvalid, codeBody.Code)
	}

	// Wrong key -> 401 / 2008.
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Api-Key", "wrong")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req)
	if w2.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key: want 401, got %d", w2.Code)
	}

	// Correct key -> 200 with the user's carbon aggregate.
	req2 := httptest.NewRequest(http.MethodGet, path, nil)
	req2.Header.Set("X-Api-Key", "r12-secret-key")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req2)
	if w3.Code != http.StatusOK {
		t.Fatalf("valid key: want 200, got %d (%s)", w3.Code, w3.Body.String())
	}
	var pub struct {
		Code int `json:"code"`
		Data struct {
			TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
			Level                  string  `json:"level"`
		} `json:"data"`
	}
	mustDecode(t, w3, &pub)
	if pub.Code != 0 {
		t.Fatalf("public code: want 0, got %d", pub.Code)
	}
	if pub.Data.TotalCarbonReductionKg != 30 {
		t.Errorf("public total: want 30, got %v", pub.Data.TotalCarbonReductionKg)
	}
	if pub.Data.Level == "" {
		t.Errorf("public level: empty")
	}
}
