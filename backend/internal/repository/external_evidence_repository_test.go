package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
)

func externalEvidenceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.ExternalEvidence{}))
	return db
}

func ptrDate(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &t
}

// A ledger whose row order shuffles between builds cannot be reviewed across
// submission rounds — the reviewer ends up diffing noise. Insertion order is
// deliberately scrambled here so a missing ORDER BY would be caught.
func TestExternalEvidenceListAllIsDeterministicallyOrdered(t *testing.T) {
	repo := NewExternalEvidenceRepository(externalEvidenceTestDB(t))

	seed := []model.ExternalEvidence{
		{Title: "C", IssuedAt: ptrDate(2026, 3, 1)},
		{Title: "A", IssuedAt: ptrDate(2026, 1, 1)},
		{Title: "B1", IssuedAt: ptrDate(2026, 2, 1)},
		{Title: "B2", IssuedAt: ptrDate(2026, 2, 1)}, // same date → id breaks the tie
	}
	for i := range seed {
		require.NoError(t, repo.Create(&seed[i]))
	}

	got, err := repo.ListAll()
	require.NoError(t, err)
	require.Len(t, got, 4)

	want := []string{"A", "B1", "B2", "C"}
	for i, w := range want {
		require.Equalf(t, w, got[i].Title, "position %d", i)
	}
}

// Undated material must still surface. Dropping it would hide precisely the
// records most likely to be challenged (an undated certificate is a defect
// the ledger is supposed to report, not conceal).
func TestExternalEvidenceListAllKeepsUndatedRecords(t *testing.T) {
	repo := NewExternalEvidenceRepository(externalEvidenceTestDB(t))

	require.NoError(t, repo.Create(&model.ExternalEvidence{Title: "有日期", IssuedAt: ptrDate(2026, 5, 1)}))
	require.NoError(t, repo.Create(&model.ExternalEvidence{Title: "无日期"}))

	got, err := repo.ListAll()
	require.NoError(t, err)
	require.Len(t, got, 2)

	titles := map[string]bool{}
	for _, r := range got {
		titles[r.Title] = true
	}
	require.True(t, titles["无日期"], "undated record was dropped from the ledger")
}

func TestExternalEvidenceCrud(t *testing.T) {
	repo := NewExternalEvidenceRepository(externalEvidenceTestDB(t))

	rec := &model.ExternalEvidence{
		Kind:        model.EvidenceKindOrgCertificate,
		Title:       "合作单位证明",
		Issuer:      "某单位",
		IssuedAt:    ptrDate(2026, 4, 1),
		ClaimMetric: model.EvidenceMetricWeightKg,
		ClaimValue:  1200,
		ClaimUnit:   "kg",
	}
	require.NoError(t, repo.Create(rec))
	require.NotZero(t, rec.ID)

	found, err := repo.FindByID(rec.ID)
	require.NoError(t, err)
	require.Equal(t, 1200.0, found.ClaimValue)
	require.False(t, found.Confidential)

	found.Confidential = true
	found.ClaimValue = 1000
	require.NoError(t, repo.Update(found))

	reread, err := repo.FindByID(rec.ID)
	require.NoError(t, err)
	require.True(t, reread.Confidential)
	require.Equal(t, 1000.0, reread.ClaimValue)

	require.NoError(t, repo.Delete(rec.ID))
	_, err = repo.FindByID(rec.ID)
	require.Error(t, err, "deleted record must not be readable")

	remaining, err := repo.ListAll()
	require.NoError(t, err)
	require.Empty(t, remaining)
}

func TestExternalEvidence_FindByID_NotFound(t *testing.T) {
	repo := NewExternalEvidenceRepository(externalEvidenceTestDB(t))
	_, err := repo.FindByID(99999)
	require.Error(t, err)
}

func TestExternalEvidence_UpdateAndVerify(t *testing.T) {
	repo := NewExternalEvidenceRepository(externalEvidenceTestDB(t))
	rec := &model.ExternalEvidence{
		Kind:        model.EvidenceKindOrgCertificate,
		Title:       "Original",
		IssuedAt:    ptrDate(2026, 1, 1),
		ClaimMetric: model.EvidenceMetricWeightKg,
		ClaimValue:  100,
	}
	require.NoError(t, repo.Create(rec))

	found, _ := repo.FindByID(rec.ID)
	found.Title = "Modified"
	found.ClaimValue = 200
	require.NoError(t, repo.Update(found))

	reread, _ := repo.FindByID(rec.ID)
	require.Equal(t, "Modified", reread.Title)
	require.Equal(t, 200.0, reread.ClaimValue)
}

func TestExternalEvidence_ListAll_Empty(t *testing.T) {
	repo := NewExternalEvidenceRepository(externalEvidenceTestDB(t))
	all, err := repo.ListAll()
	require.NoError(t, err)
	require.Empty(t, all)
}

func TestExternalEvidence_VariousKinds(t *testing.T) {
	repo := NewExternalEvidenceRepository(externalEvidenceTestDB(t))

	kinds := []string{
		model.EvidenceKindPilotReport,
		model.EvidenceKindOrgCertificate,
		model.EvidenceKindMediaReport,
		model.EvidenceKindUserTestimony,
		model.EvidenceKindPartnerAgreement,
		model.EvidenceKindAward,
		model.EvidenceKindOther,
	}
	for _, kind := range kinds {
		rec := &model.ExternalEvidence{
			Kind:   kind,
			Title:  "Test " + kind,
			IssuedAt: ptrDate(2026, 1, 1),
		}
		require.NoError(t, repo.Create(rec))
		found, err := repo.FindByID(rec.ID)
		require.NoError(t, err)
		require.Equal(t, kind, found.Kind)
	}
}
