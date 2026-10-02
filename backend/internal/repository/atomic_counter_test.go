package repository

import (
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// atomicTestDB builds an in-memory sqlite DB holding just the two tables whose
// counters S9 made atomic.
//
// SetMaxOpenConns(1) is mandatory, not a tuning choice: with ":memory:" every
// new connection would otherwise open its *own* empty database. Pinning the
// pool to one connection is also why this harness can still expose a lost
// update — the pool serialises individual statements, but a read-modify-write
// spans two of them, and another goroutine is free to slip into the gap. That
// gap is exactly the bug under test.
func atomicTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.CarbonAccount{}, &model.RecoveryPoint{}))
	return db
}

// runConcurrently fires `workers` goroutines that each call fn `perWorker`
// times, released together from a single starting gate so they genuinely
// contend instead of trickling through one at a time.
func runConcurrently(t *testing.T, workers, perWorker int, fn func() error) {
	t.Helper()
	var wg sync.WaitGroup
	gate := make(chan struct{})
	errs := make(chan error, workers*perWorker)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			for j := 0; j < perWorker; j++ {
				if err := fn(); err != nil {
					errs <- err
				}
			}
		}()
	}
	close(gate)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
}

// ---------------------------------------------------------------------------
// S9-1 碳账户
// ---------------------------------------------------------------------------

// TestCreditReductionSurvivesConcurrentCredits is the headline S9 test.
//
// 300 credits of 1kg must produce exactly 300kg. Not "about 300" — exactly.
// Under the old read-modify-write this lands somewhere below 300 and nothing
// anywhere reports a problem; the carbon total simply shrinks. Since that total
// is the number the project puts on stage, an approximate assertion here would
// defeat the whole point of the test.
func TestCreditReductionSurvivesConcurrentCredits(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewCarbonRepository(db)
	const userID = 7

	require.NoError(t, repo.ensureAccount(userID))

	runConcurrently(t, 30, 10, func() error {
		return repo.CreditReduction(userID, 1.0)
	})

	acct, err := repo.GetOrCreate(userID)
	require.NoError(t, err)
	require.Equal(t, 300.0, acct.TotalCarbonReductionKg,
		"lost update: 300 次 1kg 入账后总量应恰好为 300，实际 %v —— 说明加法仍在应用层完成",
		acct.TotalCarbonReductionKg)
}

// TestCreditReductionCreatesAccountOnFirstUse keeps the original contract: a
// brand-new user can be credited without anyone pre-creating their account.
func TestCreditReductionCreatesAccountOnFirstUse(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewCarbonRepository(db)

	require.NoError(t, repo.CreditReduction(42, 2.5))

	acct, err := repo.GetOrCreate(42)
	require.NoError(t, err)
	require.Equal(t, 2.5, acct.TotalCarbonReductionKg)
	require.Equal(t, "BRONZE", acct.BadgeLevel, "首次入账应保留默认徽章等级")
}

// TestCreditReductionConcurrentFirstUseKeepsOneAccount covers the narrow window
// S9 opened by splitting "ensure the row exists" from "add to it": two first-time
// credits racing on the same user. user_id is uniquely indexed, so without the
// DO NOTHING clause one of them would fail on a duplicate key and that user's
// very first recycling credit would vanish.
func TestCreditReductionConcurrentFirstUseKeepsOneAccount(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewCarbonRepository(db)
	const userID = 99

	runConcurrently(t, 20, 5, func() error {
		return repo.CreditReduction(userID, 1.0)
	})

	var count int64
	require.NoError(t, db.Model(&model.CarbonAccount{}).Where("user_id = ?", userID).Count(&count).Error)
	require.EqualValues(t, 1, count, "并发首次入账不应产生多个账户行")

	acct, err := repo.GetOrCreate(userID)
	require.NoError(t, err)
	require.Equal(t, 100.0, acct.TotalCarbonReductionKg)
}

// ---------------------------------------------------------------------------
// S9-2 点位库存
// ---------------------------------------------------------------------------

func seedPoint(t *testing.T, db *gorm.DB, stock float64) uint64 {
	t.Helper()
	p := model.RecoveryPoint{Name: "测试点位", Status: "ACTIVE", CurrentStockKg: stock}
	require.NoError(t, db.Create(&p).Error)
	return p.ID
}

// TestAdjustStockKgSurvivesConcurrentAdjustments guards the dispatch path.
// Undercounted stock makes a point read as emptier than it is, so the dispatcher
// keeps routing there. This assertion is what stands between a Go race and a
// recovery point physically overflowing.
func TestAdjustStockKgSurvivesConcurrentAdjustments(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewRecoveryPointRepository(db)
	id := seedPoint(t, db, 0)

	runConcurrently(t, 30, 10, func() error {
		return repo.AdjustStockKg(id, 1.0)
	})

	rp, err := repo.FindByID(id)
	require.NoError(t, err)
	require.Equal(t, 300.0, rp.CurrentStockKg,
		"lost update: 300 次 +1kg 后库存应恰好为 300，实际 %v", rp.CurrentStockKg)
}

// TestAdjustStockKgMixedDeltasNetOut checks that concurrent pickups (negative)
// and drop-offs (positive) net out correctly rather than merely "not crashing".
func TestAdjustStockKgMixedDeltasNetOut(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewRecoveryPointRepository(db)
	id := seedPoint(t, db, 500)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		runConcurrently(t, 10, 10, func() error { return repo.AdjustStockKg(id, 3.0) })
	}()
	go func() {
		defer wg.Done()
		runConcurrently(t, 10, 10, func() error { return repo.AdjustStockKg(id, -1.0) })
	}()
	wg.Wait()

	rp, err := repo.FindByID(id)
	require.NoError(t, err)
	// 500 + (100 * 3) - (100 * 1) = 700
	require.Equal(t, 700.0, rp.CurrentStockKg)
}

// TestAdjustStockKgClampsAtZero preserves the original guarantee that stock
// never goes negative. Moving the arithmetic into SQL is only safe if the clamp
// moved with it — an atomic counter that can go negative just trades one wrong
// number for another.
func TestAdjustStockKgClampsAtZero(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewRecoveryPointRepository(db)
	id := seedPoint(t, db, 5)

	require.NoError(t, repo.AdjustStockKg(id, -100))

	rp, err := repo.FindByID(id)
	require.NoError(t, err)
	require.Equal(t, 0.0, rp.CurrentStockKg, "库存不得为负")
}

// TestAdjustStockKgClampIsNotAFloor verifies the clamp only engages when the
// result would actually go below zero. A CASE WHEN written with the comparison
// inverted would silently zero out every decrement, and the previous test alone
// would still pass.
func TestAdjustStockKgClampIsNotAFloor(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewRecoveryPointRepository(db)
	id := seedPoint(t, db, 50)

	require.NoError(t, repo.AdjustStockKg(id, -20))

	rp, err := repo.FindByID(id)
	require.NoError(t, err)
	require.Equal(t, 30.0, rp.CurrentStockKg, "正常减库存不应被钳制为 0")
}

// TestAdjustStockKgRejectsMissingPoint pins the contract that the pre-S9
// implementation got for free from FindByID. A bare UPDATE against a deleted
// point affects zero rows and reports success, which would let stock for a
// non-existent point disappear silently.
func TestAdjustStockKgRejectsMissingPoint(t *testing.T) {
	db := atomicTestDB(t)
	repo := NewRecoveryPointRepository(db)

	err := repo.AdjustStockKg(4242, 10)
	require.ErrorIs(t, err, errcode.ErrNotFound,
		"对不存在的点位调库存必须报 ErrNotFound，而不是静默成功")
}
