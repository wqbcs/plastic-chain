package service

import (
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/certseal"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// newCertDB migrates the tables the certificate service touches.
func newCertDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.Team{},
		&model.TeamMember{},
		&model.User{},
		&model.SysConfig{},
	))
	return db
}

// seedCertData creates a user carbon account and a team (user 2 captain, user 3 member)
// with carbon accounts so the TEAM aggregation sums to 50kg.
func seedCertData(t *testing.T, db *gorm.DB) (teamID uint64) {
	t.Helper()
	require.NoError(t, db.Create(&model.User{OpenID: "c1", InviteCode: "C1INV", Status: "ACTIVE", Nickname: "U1"}).Error)
	require.NoError(t, db.Create(&model.User{OpenID: "c2", InviteCode: "C2INV", Status: "ACTIVE", Nickname: "U2"}).Error)
	require.NoError(t, db.Create(&model.User{OpenID: "c3", InviteCode: "C3INV", Status: "ACTIVE", Nickname: "U3"}).Error)

	require.NoError(t, db.Create(&model.CarbonAccount{UserID: 1, TotalCarbonReductionKg: 12.5, BadgeLevel: "SILVER"}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: 2, TotalCarbonReductionKg: 30}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: 3, TotalCarbonReductionKg: 20}).Error)

	team := &model.Team{Name: "R12Team", Type: "CLASS", Status: "ACTIVE", InviteCode: "R12TM", CaptainUserID: 2}
	require.NoError(t, db.Create(team).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: 2, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: 3, Role: "member"}).Error)
	return team.ID
}

// testSealKey is the deterministic HMAC key used across cert tests (S10).
// 固定值让印章可复现；真实密钥来自 CERT_SEAL_KEY，绝不进代码库。
const testSealKey = "unit-test-cert-seal-key-32-chars!"

// newCertSvc builds a cert service WITH tamper-evidence enabled.
//
// 默认带密钥，是为了让既有的一整套证书测试自然覆盖 S10 的上链路径——
// 否则新链路会长期停在"写完了但没人测过"的状态：单测全绿，生产第一天裸奔。
func newCertSvc(db *gorm.DB) CertService {
	return newCertSvcWithKey(db, testSealKey)
}

// newCertSvcWithKey builds a cert service with an explicit seal key;
// pass "" to exercise the honest-degradation path (seal_algo=NONE).
func newCertSvcWithKey(db *gorm.DB, key string) CertService {
	return NewCertService(
		repository.NewCertRecordRepository(db),
		repository.NewCarbonRepository(db),
		repository.NewTeamRepository(db),
		repository.NewUserRepository(db),
		certseal.New(key),
	)
}

// TestIssueCertUser verifies a USER (self) certificate carries correct carbon + tamper hash.
func TestIssueCertUser(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(cert.CertNo, "CERT-"))
	require.Equal(t, model.CertSubjectUser, cert.SubjectType)
	require.Equal(t, uint64(1), cert.SubjectID)
	require.Equal(t, 12.5, cert.CarbonKg, "USER carbon = the user's carbon account total")
	require.True(t, strings.HasPrefix(cert.VerifyUrl, "/api/v1/certificates/"))
	require.Len(t, cert.PayloadHash, 64, "sha256 hex digest is 64 chars")

	// The stored payload hash must equal a fresh recomputation over the same payload.
	expect := computeCertPayloadHash(model.CertSubjectUser, 1, 12.5, cert.IssuedAt)
	require.Equal(t, expect, cert.PayloadHash, "payload_hash tamper-evidence must be reproducible")
}

// TestIssueCertTeamCaptain verifies a captain-issued TEAM cert reuses the team
// aggregation (30 + 20 = 50kg) and stores the team name.
func TestIssueCertTeamCaptain(t *testing.T) {
	db := newCertDB(t)
	teamID := seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(2, IssueCertReq{SubjectType: model.CertSubjectTeam, SubjectID: teamID})
	require.NoError(t, err)
	require.Equal(t, model.CertSubjectTeam, cert.SubjectType)
	require.Equal(t, teamID, cert.SubjectID)
	require.Equal(t, 50.0, cert.CarbonKg, "TEAM carbon reuses AggregateForTeams(carbon, all)")
	require.Equal(t, "R12Team", cert.SubjectName)
	require.Len(t, cert.PayloadHash, 64)
}

// TestIssueCertTeamNonCaptain verifies a non-captain is forbidden.
func TestIssueCertTeamNonCaptain(t *testing.T) {
	db := newCertDB(t)
	teamID := seedCertData(t, db)
	svc := newCertSvc(db)

	// User 3 is a member, not the captain (user 2) -> ErrForbiddenAccess (403).
	_, err := svc.IssueCert(3, IssueCertReq{SubjectType: model.CertSubjectTeam, SubjectID: teamID})
	require.ErrorIs(t, err, errcode.ErrForbiddenAccess)
}

// TestIssueCertInvalidParam covers bad subject type and missing TEAM subject id.
func TestIssueCertInvalidParam(t *testing.T) {
	db := newCertDB(t)
	teamID := seedCertData(t, db)
	svc := newCertSvc(db)

	_, err := svc.IssueCert(1, IssueCertReq{SubjectType: "BOGUS"})
	require.ErrorIs(t, err, errcode.ErrInvalidParam)

	_, err = svc.IssueCert(2, IssueCertReq{SubjectType: model.CertSubjectTeam}) // subject_id 0
	require.ErrorIs(t, err, errcode.ErrInvalidParam)

	_ = teamID
}

// TestGetPublicViewUser verifies the read-only user aggregate.
func TestGetPublicViewUser(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	view, err := svc.GetPublicView(1, 0)
	require.NoError(t, err)
	require.Equal(t, 12.5, view.TotalCarbonReductionKg)
	require.Equal(t, "SILVER", view.Level)
}

// TestGetPublicViewTeam verifies the read-only team aggregate.
func TestGetPublicViewTeam(t *testing.T) {
	db := newCertDB(t)
	teamID := seedCertData(t, db)
	svc := newCertSvc(db)

	view, err := svc.GetPublicView(0, teamID)
	require.NoError(t, err)
	require.Equal(t, 50.0, view.TotalCarbonReductionKg)
}

// TestCertGetByCertNoAndListMine verifies lookup-by-no and the user's cert list.
func TestCertGetByCertNoAndListMine(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)

	got, err := svc.GetByCertNo(cert.CertNo)
	require.NoError(t, err)
	require.Equal(t, cert.ID, got.ID)

	mine, err := svc.ListMine(1)
	require.NoError(t, err)
	require.NotEmpty(t, mine, "user 1 has at least one issued cert")
}

// TestVerifyCertUserTrue verifies a USER certificate verifies (verified=true)
// and that the open result redacts the subject name (no PII leak).
func TestVerifyCertUserTrue(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)

	res, err := svc.VerifyCert(cert.CertNo)
	require.NoError(t, err)
	require.Equal(t, model.CertSubjectUser, res.SubjectType)
	require.True(t, res.Verified, "stored hash must recompute to verified")
	require.Equal(t, cert.CarbonKg, res.CarbonKg)
	require.Equal(t, cert.PayloadHash, res.PayloadHash)
	require.Equal(t, "/api/v1/open/cert/verify/"+cert.CertNo, res.VerifyURL)
	require.Empty(t, res.SubjectName, "USER subject_name must be redacted in open API")
}

// TestVerifyCertTeamNameKept verifies a TEAM certificate verifies and keeps its
// (non-sensitive) team name.
func TestVerifyCertTeamNameKept(t *testing.T) {
	db := newCertDB(t)
	teamID := seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(2, IssueCertReq{SubjectType: model.CertSubjectTeam, SubjectID: teamID})
	require.NoError(t, err)

	res, err := svc.VerifyCert(cert.CertNo)
	require.NoError(t, err)
	require.True(t, res.Verified)
	require.Equal(t, "R12Team", res.SubjectName, "TEAM name is public, not redacted")
}

// TestVerifyCertTampered verifies a certificate whose payload_hash was altered
// reports verified=false (tamper-evidence detection).
func TestVerifyCertTampered(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)

	// Simulate tampering: overwrite the stored hash.
	require.NoError(t, db.Model(&model.CertRecord{}).
		Where("cert_no = ?", cert.CertNo).
		Update("payload_hash", "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef").Error)

	res, err := svc.VerifyCert(cert.CertNo)
	require.NoError(t, err)
	require.False(t, res.Verified, "altered hash must fail verification")
	require.Equal(t, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef", res.PayloadHash)
}

// TestVerifyCertNotFound verifies an unknown cert_no surfaces ErrCertNotFound.
func TestVerifyCertNotFound(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	_, err := svc.VerifyCert("CERT-20990101-000000")
	require.ErrorIs(t, err, errcode.ErrCertNotFound)
}
