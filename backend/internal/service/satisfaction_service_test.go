package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
)

// TestSatisfactionAggregate_RepoErrorPropagates pins the aggregate failure contract:
// with a closed SQL handle the repo list query fails and Aggregate must return
// the error with a zero-value aggregate, not a zeroed-but-successful board.
func TestSatisfactionAggregate_RepoErrorPropagates(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SatisfactionSurvey{}))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	repo := repository.NewSatisfactionRepository(db)
	svc := NewSatisfactionService(repo)

	agg, err := svc.Aggregate("global")
	require.Error(t, err, "expected repo list error to propagate")
	require.Zero(t, agg.Count, "expected zero aggregate on failure")
}

func ptrInt(v int) *int { return &v }

// TestSatisfactionNPSMath verifies the standard NPS formula on a known dataset:
// 10 responses = 4 promoters(9-10) + 4 detractors(0-6) + 2 passives(7-8)
// => NPS = (4-4)/10*100 = 0.
func TestSatisfactionNPSMath(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SatisfactionSurvey{}))
	repo := repository.NewSatisfactionRepository(db)
	svc := NewSatisfactionService(repo)

	scores := []int{10, 9, 10, 9, 0, 1, 2, 3, 7, 8}
	for _, s := range scores {
		v := s
		require.NoError(t, repo.Create(&model.SatisfactionSurvey{Scope: "global", NpsScore: &v}))
	}

	agg, err := svc.Aggregate("global")
	require.NoError(t, err)
	require.Equal(t, 10, agg.Count)
	require.Equal(t, 4, agg.Promoters)
	require.Equal(t, 4, agg.Detractors)
	require.Equal(t, 2, agg.Passives)
	require.Equal(t, 0, agg.NPS, "NPS must equal (promoters-detractors)/total*100")
}

// TestSatisfactionNPSPositive checks a promoter-heavy dataset => positive NPS.
// 10 promoters => NPS = (10-0)/10*100 = 100.
func TestSatisfactionNPSPositive(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SatisfactionSurvey{}))
	repo := repository.NewSatisfactionRepository(db)
	svc := NewSatisfactionService(repo)

	for i := 0; i < 10; i++ {
		v := 10
		require.NoError(t, repo.Create(&model.SatisfactionSurvey{Scope: "recycle", NpsScore: &v}))
	}
	agg, err := svc.Aggregate("recycle")
	require.NoError(t, err)
	require.Equal(t, 100, agg.NPS)
	require.Equal(t, 10, agg.Promoters)
	require.Equal(t, 0, agg.Detractors)
}

// TestSatisfactionCSATAndCSI checks CSAT avg (1-5) and CSI index (0-100).
// 5,4,3,2,1 => avg 3.0 => CSI 60.0. No NPS rows => NPS 0.
func TestSatisfactionCSATAndCSI(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SatisfactionSurvey{}))
	repo := repository.NewSatisfactionRepository(db)
	svc := NewSatisfactionService(repo)

	for _, s := range []int{5, 4, 3, 2, 1} {
		v := s
		require.NoError(t, repo.Create(&model.SatisfactionSurvey{Scope: "global", CsatScore: &v}))
	}
	agg, err := svc.Aggregate("global")
	require.NoError(t, err)
	require.InDelta(t, 3.0, agg.CSAT, 0.001)
	require.InDelta(t, 60.0, agg.CSI, 0.001)
	require.Equal(t, 0, agg.NPS)
}

// TestSatisfactionThrottle verifies the 30-day per-user throttle.
func TestSatisfactionThrottle(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SatisfactionSurvey{}))
	repo := repository.NewSatisfactionRepository(db)
	svc := NewSatisfactionService(repo)

	can, err := svc.CanSubmit(1)
	require.NoError(t, err)
	require.True(t, can, "first submit should be allowed")

	_, err = svc.Submit(1, SatisfactionSubmitRequest{Scope: "recycle", NpsScore: ptrInt(9)})
	require.NoError(t, err)

	can, err = svc.CanSubmit(1)
	require.NoError(t, err)
	require.False(t, can, "second submit within 30d must be throttled")

	_, err = svc.Submit(1, SatisfactionSubmitRequest{Scope: "recycle", NpsScore: ptrInt(10)})
	require.ErrorIs(t, err, ErrSatisfactionThrottled)
}

// TestSatisfactionValidation checks score-range validation.
func TestSatisfactionValidation(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SatisfactionSurvey{}))
	repo := repository.NewSatisfactionRepository(db)
	svc := NewSatisfactionService(repo)

	// NPS out of range
	bad := 11
	_, err := svc.Submit(2, SatisfactionSubmitRequest{Scope: "global", NpsScore: &bad})
	require.ErrorIs(t, err, ErrSatisfactionInvalid)

	// neither score set
	_, err = svc.Submit(2, SatisfactionSubmitRequest{Scope: "global"})
	require.ErrorIs(t, err, ErrSatisfactionInvalid)

	// valid CSAT-only
	ok := 4
	row, err := svc.Submit(2, SatisfactionSubmitRequest{Scope: "global", CsatScore: &ok})
	require.NoError(t, err)
	require.NotNil(t, row.CsatScore)
	require.Equal(t, 4, *row.CsatScore)
}
