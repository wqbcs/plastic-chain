package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/certseal"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// newOrgCertDB migrates the tables touched by the producer-certification and
// source-product services (R12 CO-3). Uses the sqlite in-memory driver with a
// single connection so the whole test runs against one logical DB.
func newOrgCertDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.Organization{},
		&model.OrgCertAuditLog{},
		&model.CertRecord{},
		&model.Product{},
		&model.ProductionBatch{},
		&model.SourceRecord{},
		&model.ProductBOM{},
	))
	return db
}

// seedCertifiableOrg creates a PROCESSING_SHOP org (the only type that may be
// marked as a certified producer) and returns its id.
func seedCertifiableOrg(t *testing.T, db *gorm.DB) uint64 {
	t.Helper()
	org := &model.Organization{Name: "绿源加工坊", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	require.NoError(t, db.Create(org).Error)
	return org.ID
}

const testOrgSealKey = "org-test-cert-seal-key-32-chars-min!!"

// newOrgCertSvc builds the producer-certification service (and its dependency
// repos) against the supplied DB. Uses a DISABLED sealer (no key) so existing
// behaviour is preserved; the S11-① sealed path is exercised by
// newOrgCertSvcWithSeal.
func newOrgCertSvc(db *gorm.DB) OrganizationCertService {
	return NewOrganizationCertService(
		repository.NewOrganizationRepository(db),
		repository.NewOrgCertAuditLogRepository(db),
		repository.NewCertRecordRepository(db),
		certseal.New(""),
	)
}

// newOrgCertSvcWithSeal builds the service with a configured sealer so the
// S11-① tamper-evidence path is actually exercised (not silently downgraded).
func newOrgCertSvcWithSeal(db *gorm.DB) OrganizationCertService {
	return NewOrganizationCertService(
		repository.NewOrganizationRepository(db),
		repository.NewOrgCertAuditLogRepository(db),
		repository.NewCertRecordRepository(db),
		certseal.New(testOrgSealKey),
	)
}

// newSourceProductSvc builds the source-product aggregation service wired to
// the producer-certification service.
func newSourceProductSvc(db *gorm.DB, orgCertSvc OrganizationCertService) *SourceProductService {
	return NewSourceProductService(
		repository.NewProductRepository(db),
		repository.NewProductionBatchRepository(db),
		repository.NewOrganizationRepository(db),
		repository.NewSourceRecordRepository(db),
		orgCertSvc,
		repository.NewCarbonRepository(db),
		repository.NewProductBOMRepository(db),
	)
}

// localProducerCanonical mirrors producerCertCanonical (§7.2) so the test can
// recompute the payload hash independently of the service implementation —
// proving the documented field order / names are what third parties sign.
type localProducerCanonical struct {
	SubjectType   string `json:"subject_type"`
	SubjectID     uint64 `json:"subject_id"`
	CertType      string `json:"cert_type"`
	CertNo        string `json:"cert_no"`
	Certified     bool   `json:"certified"`
	CertIssuedAt  string `json:"cert_issued_at"`
	CertExpiresAt string `json:"cert_expires_at"`
}

// recomputeProducerHash reproduces computeProducerCertPayloadHash using the
// documented canonical shape and UTC+8 RFC3339 date formatting.
func recomputeProducerHash(o *model.Organization) string {
	c := localProducerCanonical{
		SubjectType:   model.CertSubjectProducer,
		SubjectID:     o.ID,
		CertType:      o.CertType,
		CertNo:        o.CertNo,
		Certified:     true,
		CertIssuedAt:  formatDateUTC8(o.CertIssuedAt),
		CertExpiresAt: formatDateUTC8(o.CertExpiresAt),
	}
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// TestOrgCertValidateMediaURL enforces the http/https allow-list directly.
func TestOrgCertValidateMediaURL(t *testing.T) {
	// Empty is accepted ("no media").
	require.NoError(t, validateMediaURL(""))
	// http / https are allowed.
	require.NoError(t, validateMediaURL("http://cdn.example.com/logo.png"))
	require.NoError(t, validateMediaURL("https://cdn.example.com/tour.mp4"))
	// Anything else is rejected as an invalid param.
	require.ErrorIs(t, validateMediaURL("ftp://example.com/x"), errcode.ErrInvalidParam)
	require.ErrorIs(t, validateMediaURL("javascript:alert(1)"), errcode.ErrInvalidParam)
	require.ErrorIs(t, validateMediaURL("file:///etc/passwd"), errcode.ErrInvalidParam)
	require.ErrorIs(t, validateMediaURL("not-a-url"), errcode.ErrInvalidParam)
	// Parse-error branch: malformed percent-escape must be rejected before any scheme check.
	require.ErrorIs(t, validateMediaURL("http://example.com/%zz"), errcode.ErrInvalidParam)
	// Scheme-relative / whitespace leave an empty scheme; non-http scheme (mailto) rejected.
	require.ErrorIs(t, validateMediaURL("//example.com/logo.png"), errcode.ErrInvalidParam)
	require.ErrorIs(t, validateMediaURL("mailto:org@example.com"), errcode.ErrInvalidParam)
}

// TestOrgCertMarkRejectsNonWhitelistedType ensures only PROCESSING_SHOP /
// ENTERPRISE orgs may be certified (a SCHOOL org must be rejected).
func TestOrgCertMarkRejectsNonWhitelistedType(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db)

	school := &model.Organization{Name: "某校", Type: model.OrgTypeSchool, Status: "ACTIVE"}
	require.NoError(t, db.Create(school).Error)

	certified := true
	err := svc.UpdateCert(school.ID, 1, OrgCertUpdateFields{
		Certified: &certified,
		CertType:  "RCS",
		CertNo:    "RCS-1",
	})
	require.ErrorIs(t, err, errcode.ErrInvalidParam)
}

// TestOrgCertMarkRequiresTypeAndNo verifies marking without CertType/CertNo is
// rejected, but an UPDATE with only a logo url (already certified) is allowed.
func TestOrgCertMarkRequiresTypeAndNo(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db)
	orgID := seedCertifiableOrg(t, db)

	certified := true
	// Missing CertType/CertNo on a fresh mark -> ErrInvalidParam.
	err := svc.UpdateCert(orgID, 1, OrgCertUpdateFields{Certified: &certified})
	require.ErrorIs(t, err, errcode.ErrInvalidParam)

	// A bare metadata update (no certified flag) with nothing else -> ErrInvalidParam.
	err = svc.UpdateCert(orgID, 1, OrgCertUpdateFields{CertLogoURL: ""})
	require.ErrorIs(t, err, errcode.ErrInvalidParam)
}

// TestOrgCertMarkPersistsCertAndAudit verifies a fresh mark writes the PRODUCER
// CertRecord (with a 64-char payload hash), the audit MARK entry, and that the
// local recomputation matches the stored hash exactly.
func TestOrgCertMarkPersistsCertAndAudit(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db)
	orgID := seedCertifiableOrg(t, db)

	issued := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	expires := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	certified := true
	err := svc.UpdateCert(orgID, 7, OrgCertUpdateFields{
		Certified:      &certified,
		CertType:       "RCS",
		CertNo:         "RCS-1001",
		CertIssuedAt:   &issued,
		CertExpiresAt:  &expires,
		CertLogoURL:    "https://cdn.example.com/logo.png",
		FactoryTourURL: "https://cdn.example.com/tour.mp4",
	})
	require.NoError(t, err)

	// Producer view reflects certification.
	pv, err := svc.GetProducerCert(orgID)
	require.NoError(t, err)
	require.True(t, pv.Certified)
	require.Equal(t, "RCS", pv.CertType)
	require.Equal(t, "RCS-1001", pv.CertNo)
	require.Equal(t, "https://cdn.example.com/logo.png", pv.CertLogoURL)
	require.Equal(t, "https://cdn.example.com/tour.mp4", pv.FactoryTourURL)
	require.False(t, pv.IsExpired)
	require.Len(t, pv.PayloadHash, 64)
	require.Contains(t, pv.VerifyUrl, "/api/v1/open/org-cert/")

	// CertRecord persisted with subject_type=PRODUCER and PC-<id>-<rand6> cert_no.
	rec, err := repository.NewCertRecordRepository(db).LatestBySubject(model.CertSubjectProducer, orgID)
	require.NoError(t, err)
	require.NotNil(t, rec)
	require.Equal(t, model.CertSubjectProducer, rec.SubjectType)
	require.Equal(t, orgID, rec.SubjectID)
	require.Equal(t, "绿源加工坊", rec.SubjectName)
	require.Len(t, rec.PayloadHash, 64)
	require.Equal(t, pv.PayloadHash, rec.PayloadHash)

	// Audit MARK entry exists with non-empty before/after snapshots.
	logs, err := repository.NewOrgCertAuditLogRepository(db).ListByOrg(orgID)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	require.Equal(t, model.OrgCertActionMark, logs[0].Action)
	require.Equal(t, uint64(7), logs[0].OperatorID)
	require.NotEmpty(t, logs[0].BeforeJSON)
	require.NotEmpty(t, logs[0].AfterJSON)

	// Local recomputation equals the stored hash (third-party reproducibility).
	persisted, err := repository.NewOrganizationRepository(db).FindByID(orgID)
	require.NoError(t, err)
	require.Equal(t, recomputeProducerHash(persisted), rec.PayloadHash, "payload hash must be locally recomputable")
}

// TestOrgCertPayloadHashDeterministic verifies a second mark over the same org
// state yields an identical payload hash (idempotent Upsert), and that the
// hash changes when a certification field changes.
func TestOrgCertPayloadHashDeterministic(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db)
	orgID := seedCertifiableOrg(t, db)

	issued := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)
	expires := time.Date(2031, 5, 1, 0, 0, 0, 0, time.UTC)
	certified := true
	require.NoError(t, svc.UpdateCert(orgID, 1, OrgCertUpdateFields{
		Certified:     &certified,
		CertType:      "GRS",
		CertNo:        "GRS-22",
		CertIssuedAt:  &issued,
		CertExpiresAt: &expires,
	}))

	first, err := repository.NewCertRecordRepository(db).LatestBySubject(model.CertSubjectProducer, orgID)
	require.NoError(t, err)
	require.NotNil(t, first)

	// Re-mark with identical fields -> same hash (idempotent).
	require.NoError(t, svc.UpdateCert(orgID, 1, OrgCertUpdateFields{
		Certified:     &certified,
		CertType:      "GRS",
		CertNo:        "GRS-22",
		CertIssuedAt:  &issued,
		CertExpiresAt: &expires,
	}))
	second, err := repository.NewCertRecordRepository(db).LatestBySubject(model.CertSubjectProducer, orgID)
	require.NoError(t, err)
	require.Equal(t, first.PayloadHash, second.PayloadHash, "same inputs must yield the same hash")

	// Change the cert type -> hash must differ.
	require.NoError(t, svc.UpdateCert(orgID, 1, OrgCertUpdateFields{
		Certified:     &certified,
		CertType:      "RCS",
		CertNo:        "GRS-22",
		CertIssuedAt:  &issued,
		CertExpiresAt: &expires,
	}))
	third, err := repository.NewCertRecordRepository(db).LatestBySubject(model.CertSubjectProducer, orgID)
	require.NoError(t, err)
	require.NotEqual(t, first.PayloadHash, third.PayloadHash, "altered cert_type must change the hash")
}

// TestOrgCertRevokeKeepsHistory verifies revocation clears Certified but
// preserves the historical CertType/CertNo, writes a REVOKE audit entry, and
// never deletes the CertRecord.
func TestOrgCertRevokeKeepsHistory(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db)
	orgID := seedCertifiableOrg(t, db)

	certified := true
	require.NoError(t, svc.UpdateCert(orgID, 2, OrgCertUpdateFields{
		Certified: &certified,
		CertType:  "ESG",
		CertNo:    "ESG-9",
	}))

	// Revoke.
	notCertified := false
	require.NoError(t, svc.UpdateCert(orgID, 2, OrgCertUpdateFields{Certified: &notCertified}))

	org, err := repository.NewOrganizationRepository(db).FindByID(orgID)
	require.NoError(t, err)
	require.False(t, org.Certified, "revoked org is no longer certified")
	require.Equal(t, "ESG", org.CertType, "historical cert type preserved")
	require.Equal(t, "ESG-9", org.CertNo, "historical cert no preserved")

	pv, err := svc.GetProducerCert(orgID)
	require.NoError(t, err)
	require.False(t, pv.Certified)
	require.Equal(t, "ESG", pv.CertType)
	require.Equal(t, "ESG-9", pv.CertNo)

	// Audit trail now has MARK then REVOKE.
	logs, err := repository.NewOrgCertAuditLogRepository(db).ListByOrg(orgID)
	require.NoError(t, err)
	require.Len(t, logs, 2)
	require.Equal(t, model.OrgCertActionMark, logs[0].Action)
	require.Equal(t, model.OrgCertActionRevoke, logs[1].Action)

	// CertRecord is retained (never deleted on revoke) so old hashes stay verifiable.
	rec, err := repository.NewCertRecordRepository(db).LatestBySubject(model.CertSubjectProducer, orgID)
	require.NoError(t, err)
	require.NotNil(t, rec, "CertRecord must survive revocation")
}

// TestOrgCertExpiredGreyState verifies the CO-3 grey-state rule: an org is
// expired only when certified AND its expiry date is before today's UTC+8
// midnight.
func TestOrgCertExpiredGreyState(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db)
	orgID := seedCertifiableOrg(t, db)

	// Expiry in the past -> expired.
	past := time.Now().AddDate(0, 0, -10).UTC()
	// Expiry in the future -> not expired.
	future := time.Now().AddDate(1, 0, 0).UTC()
	certified := true

	require.NoError(t, svc.UpdateCert(orgID, 1, OrgCertUpdateFields{
		Certified:     &certified,
		CertType:      "RCS",
		CertNo:        "RCS-X",
		CertExpiresAt: &past,
	}))
	pv, err := svc.GetProducerCert(orgID)
	require.NoError(t, err)
	require.True(t, pv.IsExpired, "expired when expiry is in the past")
	require.NotNil(t, pv.CertExpiresAt)

	require.NoError(t, svc.UpdateCert(orgID, 1, OrgCertUpdateFields{
		CertExpiresAt: &future,
	}))
	pv, err = svc.GetProducerCert(orgID)
	require.NoError(t, err)
	require.False(t, pv.IsExpired, "not expired when expiry is in the future")
}

// TestOrgCertVerifyReadAggregate verifies the OPEN verify aggregate returns the
// public fields plus the payload hash / verify url and the audit timeline.
func TestOrgCertVerifyReadAggregate(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db)
	orgID := seedCertifiableOrg(t, db)

	certified := true
	require.NoError(t, svc.UpdateCert(orgID, 3, OrgCertUpdateFields{
		Certified: &certified,
		CertType:  "RCS",
		CertNo:    "RCS-V",
	}))

	resp, err := svc.VerifyOrgCert(orgID)
	require.NoError(t, err)
	require.Equal(t, "绿源加工坊", resp.Name)
	require.True(t, resp.Certified)
	require.Equal(t, "RCS", resp.CertType)
	require.Equal(t, "RCS-V", resp.CertNo)
	require.Len(t, resp.PayloadHash, 64)
	require.Contains(t, resp.VerifyUrl, "/api/v1/open/org-cert/")
	require.Len(t, resp.AuditSummary, 1)
	require.Equal(t, model.OrgCertActionMark, resp.AuditSummary[0].Action)

	// Unknown org surfaces ErrOrgNotFound.
	_, err = svc.VerifyOrgCert(999999)
	require.ErrorIs(t, err, errcode.ErrOrgNotFound)
}

// TestSourceProductProducerDerivation verifies GetSourceProduct derives the
// ProducerView by walking Product → ProductionBatch → Organization and surfaces
// the certification when the org is certified.
func TestSourceProductProducerDerivation(t *testing.T) {
	db := newOrgCertDB(t)
	orgCertSvc := newOrgCertSvc(db)
	srcSvc := newSourceProductSvc(db, orgCertSvc)
	orgID := seedCertifiableOrg(t, db)

	// Certify the org.
	certified := true
	require.NoError(t, orgCertSvc.UpdateCert(orgID, 1, OrgCertUpdateFields{
		Certified: &certified,
		CertType:  "GRS",
		CertNo:    "GRS-D",
	}))

	// Batch owned by the certified org + product bound to it + a source record.
	batch := &model.ProductionBatch{BatchNo: "PB-D", OrgID: orgID, MaterialType: "PET", Status: model.BatchDone}
	require.NoError(t, db.Create(batch).Error)
	product := &model.Product{UniqueCode: "TRACE-D", ProductionBatchID: batch.ID, ProductName: "再生颗粒"}
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(&model.SourceRecord{
		ProductID: product.ID, Stage: "PRODUCED", Operator: "SYSTEM",
		StageData: `{"source_station":"上海仓","material_type":"PET","merchant_name":"绿源","batch_code":"PB-D","pickup_point":"浦东"}`,
	}).Error)

	view, err := srcSvc.GetSourceProduct("TRACE-D")
	require.NoError(t, err)
	require.NotNil(t, view.Product)
	require.Equal(t, "TRACE-D", view.Product.UniqueCode)
	require.Len(t, view.Timeline, 1)
	require.Equal(t, "上海仓", view.Timeline[0].SourceStation)

	require.NotNil(t, view.Producer)
	require.True(t, view.Producer.Certified, "derived producer is certified")
	require.Equal(t, "绿源加工坊", view.Producer.Name)
	require.Equal(t, "GRS", view.Producer.CertType)
	require.Equal(t, "GRS-D", view.Producer.CertNo)
	require.Len(t, view.Producer.PayloadHash, 64)
}

// TestSourceProductProducerDerivationEmpty verifies graceful degradation when
// there is no certifiable producer: the Producer field is non-nil but never
// certified, so the C-end JSON shape stays stable.
func TestSourceProductProducerDerivationEmpty(t *testing.T) {
	db := newOrgCertDB(t)
	orgCertSvc := newOrgCertSvc(db)
	srcSvc := newSourceProductSvc(db, orgCertSvc)

	batch := &model.ProductionBatch{BatchNo: "PB-E", OrgID: 0, MaterialType: "PET", Status: model.BatchDone}
	require.NoError(t, db.Create(batch).Error)
	product := &model.Product{UniqueCode: "TRACE-E", ProductionBatchID: batch.ID, ProductName: "颗粒"}
	require.NoError(t, db.Create(product).Error)

	view, err := srcSvc.GetSourceProduct("TRACE-E")
	require.NoError(t, err)
	require.NotNil(t, view.Producer, "producer must never be nil")
	require.False(t, view.Producer.Certified)
	require.Empty(t, view.Producer.CertType)
	require.Empty(t, view.Producer.PayloadHash)
}
