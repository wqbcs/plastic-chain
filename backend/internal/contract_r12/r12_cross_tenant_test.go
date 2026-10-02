package contract_r12

import (
	"net/http"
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

// setupR12CrossTenant builds the engine against a fresh in-memory sqlite DB seeded
// with TWO processing-shop orgs, each bound to a DIFFERENT admin. This lets us
// drive the critical cross-tenant (越权) scenario at the HTTP boundary: admin 1
// (shop A) must never be able to read or mutate admin 2's (shop B) batches.
func setupR12CrossTenant(t *testing.T) (*gin.Engine, string, string) {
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
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	shopA := &model.Organization{Name: "绿源加工坊A", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	shopB := &model.Organization{Name: "绿源加工坊B", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	if err := db.Create(shopA).Error; err != nil {
		t.Fatalf("create shopA: %v", err)
	}
	if err := db.Create(shopB).Error; err != nil {
		t.Fatalf("create shopB: %v", err)
	}
	if err := db.Create(&model.SysConfig{ConfigKey: "shop.operator.1", ConfigValue: strconv.FormatUint(shopA.ID, 10)}).Error; err != nil {
		t.Fatalf("bind admin1: %v", err)
	}
	if err := db.Create(&model.SysConfig{ConfigKey: "shop.operator.2", ConfigValue: strconv.FormatUint(shopB.ID, 10)}).Error; err != nil {
		t.Fatalf("bind admin2: %v", err)
	}
	if err := db.Create(&model.SysConfig{ConfigKey: "carbon.wellbeing.api_key", ConfigValue: "r12-secret-key"}).Error; err != nil {
		t.Fatalf("api key: %v", err)
	}

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	admin1, err := jwt.GenerateAccessToken(1, "admin")
	if err != nil {
		t.Fatalf("admin1 token: %v", err)
	}
	admin2, err := jwt.GenerateAccessToken(2, "admin")
	if err != nil {
		t.Fatalf("admin2 token: %v", err)
	}
	return app.BuildApp(db), admin1, admin2
}

// TestCrossTenantBatchAccessDenied is the adversarial core: a bound admin of shop A
// must be denied ALL access to shop B's batches (detail / advance / product / list),
// while the legitimate owner (admin 2) can still read its own batch.
func TestCrossTenantBatchAccessDenied(t *testing.T) {
	r, admin1, admin2 := setupR12CrossTenant(t)

	// admin 2 (shop B) creates a batch.
	w := doPost(t, r, "/api/v1/admin/processing-batches", admin2, map[string]interface{}{
		"material_type": "PET", "product_name": "B批次",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("admin2 create: want 201, got %d (%s)", w.Code, w.Body.String())
	}
	var created struct {
		Data struct {
			ID uint64 `json:"id"`
		} `json:"data"`
	}
	mustDecode(t, w, &created)
	batchB := created.Data.ID
	if batchB == 0 {
		t.Fatalf("admin2 batch id zero")
	}
	idPath := strconv.FormatUint(batchB, 10)

	// 1) Detail of the other shop's batch -> 404 / 4009 (BatchNotFound).
	w = doGet(t, r, "/api/v1/admin/processing-batches/"+idPath, admin1)
	if w.Code != http.StatusNotFound {
		t.Fatalf("admin1 detail other-shop batch: want 404, got %d (%s)", w.Code, w.Body.String())
	}
	var detailBody struct {
		Code int `json:"code"`
	}
	mustDecode(t, w, &detailBody)
	if detailBody.Code != errcode.BatchNotFound {
		t.Errorf("admin1 detail code: want %d, got %d", errcode.BatchNotFound, detailBody.Code)
	}

	// 2) Advance the other shop's batch -> 404 (org isolation beats state machine).
	w = doPost(t, r, "/api/v1/admin/processing-batches/"+idPath+"/advance", admin1,
		map[string]string{"to_status": model.BatchProducing})
	if w.Code != http.StatusNotFound {
		t.Fatalf("admin1 advance other-shop batch: want 404, got %d (%s)", w.Code, w.Body.String())
	}

	// 3) Record product on the other shop's batch -> 404.
	w = doPost(t, r, "/api/v1/admin/processing-batches/"+idPath+"/product", admin1,
		map[string]interface{}{"input_kg": 10, "output_kg": 8})
	if w.Code != http.StatusNotFound {
		t.Fatalf("admin1 product other-shop batch: want 404, got %d (%s)", w.Code, w.Body.String())
	}

	// 4) List for admin 1 must NOT leak shop B's batch (total 0, no id match).
	w = doGet(t, r, "/api/v1/admin/processing-batches", admin1)
	if w.Code != http.StatusOK {
		t.Fatalf("admin1 list: want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var list struct {
		Code int `json:"code"`
		Data struct {
			Items []struct {
				ID uint64 `json:"id"`
			} `json:"items"`
			Pagination struct {
				Total int64 `json:"total"`
			} `json:"pagination"`
		} `json:"data"`
	}
	mustDecode(t, w, &list)
	if list.Code != 0 {
		t.Fatalf("admin1 list code: want 0, got %d", list.Code)
	}
	if list.Data.Pagination.Total != 0 {
		t.Errorf("admin1 list must not leak other-shop batch: total=%d", list.Data.Pagination.Total)
	}
	for _, it := range list.Data.Items {
		if it.ID == batchB {
			t.Errorf("admin1 list leaked other-shop batch id %d", batchB)
		}
	}

	// 5) Sanity: the legitimate owner (admin 2) CAN read its own batch.
	w = doGet(t, r, "/api/v1/admin/processing-batches/"+idPath, admin2)
	if w.Code != http.StatusOK {
		t.Fatalf("admin2 detail own batch: want 200, got %d (%s)", w.Code, w.Body.String())
	}
}

// TestCertViewNotFoundReturns404 verifies a non-existent cert_no returns 404
// (code 4011) rather than a 500 — the FE-5 "verify" endpoint must fail soft.
func TestCertViewNotFoundReturns404(t *testing.T) {
	r, _, userToken := setupR12(t)

	w := doGet(t, r, "/api/v1/certificates/NONEXISTENT-CERT", userToken)
	if w.Code != http.StatusNotFound {
		t.Fatalf("view nonexistent cert: want 404, got %d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
	}
	mustDecode(t, w, &body)
	if body.Code != errcode.CertNotFound {
		t.Errorf("view cert code: want %d, got %d", errcode.CertNotFound, body.Code)
	}
}
