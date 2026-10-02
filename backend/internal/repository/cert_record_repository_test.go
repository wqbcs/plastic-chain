package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// certTestDB builds an in-memory sqlite DB with the CertRecord table only.
func certTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.CertRecord{}))
	return db
}

// TestCertRecordCreateAndGet verifies persistence + not-found sentinel.
func TestCertRecordCreateAndGet(t *testing.T) {
	db := certTestDB(t)
	repo := NewCertRecordRepository(db)

	cert := &model.CertRecord{
		CertNo:      "CERT-20240101-000001",
		SubjectType: model.CertSubjectUser,
		SubjectID:   1,
		CarbonKg:    12.5,
		PayloadHash: "a1b2c3d4e5f6",
		VerifyUrl:   "/api/v1/certificates/CERT-20240101-000001",
		IssuedAt:    time.Now(),
	}
	require.NoError(t, repo.Create(cert))
	require.NotZero(t, cert.ID)

	got, err := repo.GetByCertNo("CERT-20240101-000001")
	require.NoError(t, err)
	require.Equal(t, 12.5, got.CarbonKg)
	require.Equal(t, model.CertSubjectUser, got.SubjectType)

	_, err = repo.GetByCertNo("NOPE")
	require.ErrorIs(t, err, errcode.ErrCertNotFound)
}

// TestCertRecordListAndLatest verifies subject listing + newest-first ordering
// and the nil-on-empty behaviour of LatestBySubject.
func TestCertRecordListAndLatest(t *testing.T) {
	db := certTestDB(t)
	repo := NewCertRecordRepository(db)

	base := time.Now()
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "CERT-U1-A", SubjectType: model.CertSubjectUser, SubjectID: 1,
		CarbonKg: 10, PayloadHash: "h1", VerifyUrl: "/x", IssuedAt: base,
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "CERT-U1-B", SubjectType: model.CertSubjectUser, SubjectID: 1,
		CarbonKg: 20, PayloadHash: "h2", VerifyUrl: "/x", IssuedAt: base.Add(time.Hour),
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "CERT-T5", SubjectType: model.CertSubjectTeam, SubjectID: 5,
		CarbonKg: 99, PayloadHash: "h3", VerifyUrl: "/x", IssuedAt: base,
	}).Error)

	// Two USER certs for subject 1.
	certs, err := repo.ListBySubject(model.CertSubjectUser, 1)
	require.NoError(t, err)
	require.Len(t, certs, 2)

	// Latest is the one with the later IssuedAt.
	latest, err := repo.LatestBySubject(model.CertSubjectUser, 1)
	require.NoError(t, err)
	require.NotNil(t, latest)
	require.Equal(t, "CERT-U1-B", latest.CertNo)

	// Subject with no certs -> nil, no error.
	none, err := repo.LatestBySubject(model.CertSubjectUser, 999)
	require.NoError(t, err)
	require.Nil(t, none)
}

func TestCertRecord_ChainMethods(t *testing.T) {
	db := certTestDB(t)
	repo := NewCertRecordRepository(db)

	// Empty chain returns nil.
	tip, err := repo.ChainTip()
	require.NoError(t, err)
	require.Nil(t, tip)

	seals, nos, err := repo.ChainSealsAndNos()
	require.NoError(t, err)
	require.Empty(t, seals)
	require.Empty(t, nos)

	countSealed, err := repo.CountSealed()
	require.NoError(t, err)
	require.Equal(t, int64(0), countSealed)

	countUnsealed, err := repo.CountUnsealed()
	require.NoError(t, err)
	require.Equal(t, int64(0), countUnsealed)

	// Insert a sealed cert.
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "C1", ChainSeq: uint64Ptr(1),
		IntegritySeal: "hash1", PayloadHash: "ph1",
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "C2", ChainSeq: uint64Ptr(2),
		IntegritySeal: "hash2", PayloadHash: "ph2",
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "C3", ChainSeq: nil,
		PayloadHash: "ph3",
	}).Error)

	tip, _ = repo.ChainTip()
	require.NotNil(t, tip)
	require.Equal(t, uint64(2), *tip.ChainSeq)

	list, err := repo.ListChain()
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, "C1", list[0].CertNo)
	require.Equal(t, "C2", list[1].CertNo)

	seals, nos, err = repo.ChainSealsAndNos()
	require.NoError(t, err)
	require.Equal(t, []string{"hash1", "hash2"}, seals)
	require.Equal(t, []string{"C1", "C2"}, nos)

	countSealed, _ = repo.CountSealed()
	countUnsealed, _ = repo.CountUnsealed()
	require.Equal(t, int64(2), countSealed)
	require.Equal(t, int64(1), countUnsealed)
}

func TestCertRecord_ProducerChainMethods(t *testing.T) {
	db := certTestDB(t)
	repo := NewCertRecordRepository(db)

	tip, err := repo.ProducerChainTip()
	require.NoError(t, err)
	require.Nil(t, tip)

	countSealed, _ := repo.ProducerCountSealed()
	require.Equal(t, int64(0), countSealed)
	countUnsealed, _ := repo.ProducerCountUnsealed()
	require.Equal(t, int64(0), countUnsealed)

	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "P1", SubjectType: model.CertSubjectProducer,
		ProducerChainSeq: uint64Ptr(1),
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "P2", SubjectType: model.CertSubjectProducer,
		ProducerChainSeq: uint64Ptr(2),
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "U1", SubjectType: model.CertSubjectUser,
		ProducerChainSeq: nil,
	}).Error)

	tip, _ = repo.ProducerChainTip()
	require.NotNil(t, tip)
	require.Equal(t, uint64(2), *tip.ProducerChainSeq)

	list, err := repo.ProducerListChain()
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, "P1", list[0].CertNo)

	countSealed, _ = repo.ProducerCountSealed()
	countUnsealed, _ = repo.ProducerCountUnsealed()
	require.Equal(t, int64(2), countSealed)
	require.Equal(t, int64(0), countUnsealed)
}

func TestCertRecord_CountByDateRange(t *testing.T) {
	db := certTestDB(t)
	repo := NewCertRecordRepository(db)

	base := time.Now()
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "C1", SubjectType: model.CertSubjectUser, IssuedAt: base.Add(-2 * time.Hour),
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "C2", SubjectType: model.CertSubjectUser, IssuedAt: base.Add(-1 * time.Hour),
	}).Error)
	require.NoError(t, db.Create(&model.CertRecord{
		CertNo: "C3", SubjectType: model.CertSubjectUser, IssuedAt: base.Add(1 * time.Hour),
	}).Error)

	count, err := repo.CountByDateRange(base.Add(-24*time.Hour), base.Add(30*time.Minute))
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestCertRecord_ListByDateRange(t *testing.T) {
	db := certTestDB(t)
	repo := NewCertRecordRepository(db)

	base := time.Now()
	for i := 0; i < 5; i++ {
		require.NoError(t, db.Create(&model.CertRecord{
			CertNo: string(rune('A' + i)), SubjectType: model.CertSubjectUser,
			IssuedAt: base.Add(time.Duration(i) * time.Hour),
		}).Error)
	}

	rows, total, err := repo.ListByDateRange(base.Add(-24*time.Hour), base.Add(24*time.Hour), 1, 3)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, rows, 3)
}

func uint64Ptr(v uint64) *uint64 { return &v }

func TestIsDuplicateChainSeq(t *testing.T) {
	require.False(t, IsDuplicateChainSeq(nil))
	require.False(t, IsDuplicateChainSeq(errcode.ErrCertNotFound))

	// Simulate SQLite unique constraint error.
	sqliteErr := errors.New("UNIQUE constraint failed: cert_records.chain_seq")
	require.True(t, IsDuplicateChainSeq(sqliteErr))

	// Simulate MySQL duplicate entry error.
	mysqlErr := errors.New("Duplicate entry '1' for key 'uk_cert_chain_seq'")
	require.True(t, IsDuplicateChainSeq(mysqlErr))

	// Unrelated errors.
	require.False(t, IsDuplicateChainSeq(errors.New("some other error")))
}
