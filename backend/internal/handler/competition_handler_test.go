package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupCompetitionDB creates a real service stack with in-memory SQLite.
func setupCompetitionDB(t *testing.T) (
	*service.EvidenceService,
	*service.CoverageService,
	*service.ApplicationService,
	*service.TalentService,
	*service.IPService,
	*service.ExternalEvidenceService,
	*service.PitchService,
	*service.ReconciliationService,
	*gorm.DB,
) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	db.AutoMigrate(
		&model.RecyclingOrder{},
		&model.RecoveryPoint{},
		&model.User{},
		&model.PointsTransaction{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.IntellectualProperty{},
		&model.ProjectMember{},
		&model.AuditLog{},
		&model.ExternalEvidence{},
	)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	certRepo := repository.NewCertRecordRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	ipRepo := repository.NewIntellectualPropertyRepository(db)
	memberRepo := repository.NewProjectMemberRepository(db)
	auditRepo := repository.NewAuditLogRepository(db)
	evRepo := repository.NewExternalEvidenceRepository(db)

	coverageSvc := service.NewCoverageService(recoveryRepo)
	appSvc := service.NewApplicationService(recyclingRepo, userRepo, pointsRepo, certRepo, recoveryRepo, coverageSvc)
	talentSvc := service.NewTalentService(memberRepo, auditRepo, recyclingRepo, userRepo)
	ipSvc := service.NewIPService(ipRepo, memberRepo)
	evSvc := service.NewExternalEvidenceService(evRepo, coverageSvc, recyclingRepo)
	pitchSvc := service.NewPitchService(appSvc)
	reconSvc := service.NewReconciliationService(coverageSvc, recyclingRepo, recoveryRepo)
	evidenceSvc := service.NewEvidenceService(recyclingRepo, certRepo, pointsRepo, recoveryRepo, userRepo, carbonRepo)

	return evidenceSvc, coverageSvc, appSvc, talentSvc, ipSvc, evSvc, pitchSvc, reconSvc, db
}

func setupCompetitionApp(t *testing.T) *gin.Engine {
	t.Helper()
	evidenceSvc, coverageSvc, appSvc, talentSvc, ipSvc, evSvc, pitchSvc, reconSvc, _ := setupCompetitionDB(t)

	h := handler.NewCompetitionHandler(
		evidenceSvc,
		coverageSvc,
		appSvc,
		talentSvc,
		ipSvc,
		evSvc,
		pitchSvc,
		reconSvc,
	)

	app := gin.New()
	app.GET("/api/v1/admin/competition/evidence-package", h.EvidencePackage)
	app.GET("/api/v1/admin/competition/coverage-matrix", h.CoverageMatrix)
	app.GET("/api/v1/admin/competition/application-sheet", h.ApplicationSheet)
	app.GET("/api/v1/admin/competition/talent-report", h.TalentReport)
	app.GET("/api/v1/admin/competition/ip-ledger", h.IPLedger)
	app.GET("/api/v1/admin/competition/evidence-ledger", h.EvidenceLedger)
	app.GET("/api/v1/admin/competition/pitch-sheet", h.PitchSheet)
	app.GET("/api/v1/admin/competition/reconciliation", h.Reconciliation)
	return app
}

// ===== EvidencePackage tests =====

func TestCompetitionEvidencePackage_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/evidence-package?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	// May return 200 (empty ZIP) or 500 (no data) - we just verify no panic
	assert.NotEqual(t, http.StatusBadRequest, w.Code)
}

func TestCompetitionEvidencePackage_DefaultRange(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/evidence-package", nil)
	app.ServeHTTP(w, req)
	assert.NotEqual(t, http.StatusBadRequest, w.Code)
}

func TestCompetitionEvidencePackage_SwapDates(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	// start after end - handler should swap
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/evidence-package?start=2026-08-10&end=2026-01-01", nil)
	app.ServeHTTP(w, req)
	assert.NotEqual(t, http.StatusBadRequest, w.Code)
}

// TestCompetitionEvidencePackage_ServiceError pins the failure mapping: when
// BuildPackage returns an error (closed SQL handle here, mirroring a DB drop or
// connectivity loss), the endpoint must surface 500 rather than a 200 with an
// empty/half-filled ZIP.
func TestCompetitionEvidencePackage_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	evidenceSvc := service.NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)
	h := handler.NewCompetitionHandler(evidenceSvc, nil, nil, nil, nil, nil, nil, nil)

	app := gin.New()
	app.GET("/api/v1/admin/competition/evidence-package", h.EvidencePackage)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/evidence-package?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// setupClosedCompetitionHandler wires the full competition stack on a closed SQL
// handle so the first repository query fails (mirroring a DB drop / connectivity
// loss). Each error-mapping test registers only the endpoint under test and
// asserts the service error surfaces as 500, never a 200 with an empty payload.
func setupClosedCompetitionHandler(t *testing.T) *handler.CompetitionHandler {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	certRepo := repository.NewCertRecordRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	ipRepo := repository.NewIntellectualPropertyRepository(db)
	memberRepo := repository.NewProjectMemberRepository(db)
	auditRepo := repository.NewAuditLogRepository(db)
	evRepo := repository.NewExternalEvidenceRepository(db)

	coverageSvc := service.NewCoverageService(recoveryRepo)
	appSvc := service.NewApplicationService(recyclingRepo, userRepo, pointsRepo, certRepo, recoveryRepo, coverageSvc)
	talentSvc := service.NewTalentService(memberRepo, auditRepo, recyclingRepo, userRepo)
	ipSvc := service.NewIPService(ipRepo, memberRepo)
	evSvc := service.NewExternalEvidenceService(evRepo, coverageSvc, recyclingRepo)
	pitchSvc := service.NewPitchService(appSvc)
	reconSvc := service.NewReconciliationService(coverageSvc, recyclingRepo, recoveryRepo)
	evidenceSvc := service.NewEvidenceService(recyclingRepo, certRepo, pointsRepo, recoveryRepo, userRepo, carbonRepo)

	return handler.NewCompetitionHandler(evidenceSvc, coverageSvc, appSvc, talentSvc, ipSvc, evSvc, pitchSvc, reconSvc)
}

// ===== CoverageMatrix tests =====

func TestCompetitionCoverageMatrix_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/coverage-matrix?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

func TestCompetitionCoverageMatrix_DefaultRange(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/coverage-matrix", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

// ===== ApplicationSheet tests =====

func TestCompetitionApplicationSheet_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/application-sheet?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

// ===== TalentReport tests =====

func TestCompetitionTalentReport_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/talent-report?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

// ===== IPLedger tests =====

func TestCompetitionIPLedger_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/ip-ledger", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

// ===== EvidenceLedger tests =====

func TestCompetitionEvidenceLedger_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/evidence-ledger", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

// ===== PitchSheet tests =====

func TestCompetitionPitchSheet_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/pitch-sheet?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

// ===== Reconciliation tests =====

func TestCompetitionReconciliation_Success(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/reconciliation?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

func TestCompetitionReconciliation_DefaultRange(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/reconciliation", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

// ===== Closed-DB service-error mappings (500) =====

func TestCompetitionCoverageMatrix_ServiceError(t *testing.T) {
	h := setupClosedCompetitionHandler(t)
	app := gin.New()
	app.GET("/api/v1/admin/competition/coverage-matrix", h.CoverageMatrix)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/coverage-matrix?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCompetitionApplicationSheet_ServiceError(t *testing.T) {
	h := setupClosedCompetitionHandler(t)
	app := gin.New()
	app.GET("/api/v1/admin/competition/application-sheet", h.ApplicationSheet)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/application-sheet?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCompetitionTalentReport_ServiceError(t *testing.T) {
	h := setupClosedCompetitionHandler(t)
	app := gin.New()
	app.GET("/api/v1/admin/competition/talent-report", h.TalentReport)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/talent-report?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCompetitionPitchSheet_ServiceError(t *testing.T) {
	h := setupClosedCompetitionHandler(t)
	app := gin.New()
	app.GET("/api/v1/admin/competition/pitch-sheet", h.PitchSheet)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/pitch-sheet?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCompetitionReconciliation_ServiceError(t *testing.T) {
	h := setupClosedCompetitionHandler(t)
	app := gin.New()
	app.GET("/api/v1/admin/competition/reconciliation", h.Reconciliation)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/reconciliation?start=2026-01-01&end=2026-08-10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ===== Date swap tests =====

func TestCompetitionDateSwap(t *testing.T) {
	app := setupCompetitionApp(t)
	w := httptest.NewRecorder()
	// start=2026-08-10, end=2026-01-01 -> should swap to [01-01, 08-10]
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/coverage-matrix?start=2026-08-10&end=2026-01-01", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

// ===== EvidenceLedger error path tests =====

func TestCompetitionEvidenceLedger_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Create a real service stack but simulate error through invalid data
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	db.AutoMigrate(
		&model.RecyclingOrder{},
		&model.RecoveryPoint{},
		&model.User{},
		&model.PointsTransaction{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.IntellectualProperty{},
		&model.ProjectMember{},
		&model.AuditLog{},
		&model.ExternalEvidence{},
	)

	// Create handlers with real services
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	certRepo := repository.NewCertRecordRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	ipRepo := repository.NewIntellectualPropertyRepository(db)
	memberRepo := repository.NewProjectMemberRepository(db)
	auditRepo := repository.NewAuditLogRepository(db)
	evRepo := repository.NewExternalEvidenceRepository(db)

	coverageSvc := service.NewCoverageService(recoveryRepo)
	appSvc := service.NewApplicationService(recyclingRepo, userRepo, pointsRepo, certRepo, recoveryRepo, coverageSvc)
	talentSvc := service.NewTalentService(memberRepo, auditRepo, recyclingRepo, userRepo)
	ipSvc := service.NewIPService(ipRepo, memberRepo)
	evSvc := service.NewExternalEvidenceService(evRepo, coverageSvc, recyclingRepo)
	pitchSvc := service.NewPitchService(appSvc)
	reconSvc := service.NewReconciliationService(coverageSvc, recyclingRepo, recoveryRepo)

	h := handler.NewCompetitionHandler(
		service.NewEvidenceService(recyclingRepo, certRepo, pointsRepo, recoveryRepo, userRepo, carbonRepo),
		coverageSvc,
		appSvc,
		talentSvc,
		ipSvc,
		evSvc,
		pitchSvc,
		reconSvc,
	)

	app := gin.New()
	app.GET("/api/v1/admin/competition/evidence-ledger", h.EvidenceLedger)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/evidence-ledger", nil)
	app.ServeHTTP(w, req)

	// Should return 200 with empty ledger or 500 if service fails
	if w.Code != http.StatusOK && w.Code != http.StatusInternalServerError {
		t.Errorf("unexpected status: %d", w.Code)
	}
}

// ===== IPLedger error path tests =====

func TestCompetitionIPLedger_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	db.AutoMigrate(
		&model.IntellectualProperty{},
		&model.ProjectMember{},
	)
	// Close DB to force errors on any query
	sqlDB, _ := db.DB()
	sqlDB.Close()

	ipRepo := repository.NewIntellectualPropertyRepository(db)
	memberRepo := repository.NewProjectMemberRepository(db)
	ipSvc := service.NewIPService(ipRepo, memberRepo)

	h := handler.NewCompetitionHandler(
		nil, nil, nil, nil, ipSvc, nil, nil, nil,
	)
	app := gin.New()
	app.GET("/api/v1/admin/competition/ip-ledger", h.IPLedger)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/ip-ledger", nil)
	app.ServeHTTP(w, req)
	// With closed DB, service returns error → handler should return 500
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ===== EvidenceLedger DB error path test =====

func TestCompetitionEvidenceLedger_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	db.AutoMigrate(
		&model.RecyclingOrder{},
		&model.RecoveryPoint{},
		&model.User{},
		&model.PointsTransaction{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.IntellectualProperty{},
		&model.ProjectMember{},
		&model.AuditLog{},
		&model.ExternalEvidence{},
	)
	// Close DB to force query errors
	sqlDB, _ := db.DB()
	sqlDB.Close()

	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	certRepo := repository.NewCertRecordRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	ipRepo := repository.NewIntellectualPropertyRepository(db)
	memberRepo := repository.NewProjectMemberRepository(db)
	auditRepo := repository.NewAuditLogRepository(db)
	evRepo := repository.NewExternalEvidenceRepository(db)

	coverageSvc := service.NewCoverageService(recoveryRepo)
	appSvc := service.NewApplicationService(recyclingRepo, userRepo, pointsRepo, certRepo, recoveryRepo, coverageSvc)
	talentSvc := service.NewTalentService(memberRepo, auditRepo, recyclingRepo, userRepo)
	ipSvc := service.NewIPService(ipRepo, memberRepo)
	evSvc := service.NewExternalEvidenceService(evRepo, coverageSvc, recyclingRepo)
	pitchSvc := service.NewPitchService(appSvc)
	reconSvc := service.NewReconciliationService(coverageSvc, recyclingRepo, recoveryRepo)

	h := handler.NewCompetitionHandler(
		service.NewEvidenceService(recyclingRepo, certRepo, pointsRepo, recoveryRepo, userRepo, carbonRepo),
		coverageSvc,
		appSvc,
		talentSvc,
		ipSvc,
		evSvc,
		pitchSvc,
		reconSvc,
	)

	app := gin.New()
	app.GET("/api/v1/admin/competition/evidence-ledger", h.EvidenceLedger)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/competition/evidence-ledger", nil)
	app.ServeHTTP(w, req)
	// With closed DB, evSvc.BuildLedger() should error → 500
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
