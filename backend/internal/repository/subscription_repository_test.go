package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSubscriptionDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.Plan{}, &model.Subscription{}, &model.MeteringEvent{}, &model.Partnership{}, &model.Commission{}, &model.BillingSnapshot{}))
	return db
}

func TestSubscription_CreatePlan(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	plan := &model.Plan{Code: "BASIC", Name: "Basic Plan", BasePrice: 99, Status: model.PlanStatusActive}
	err := repo.CreatePlan(plan)
	require.NoError(t, err)
	require.Greater(t, plan.ID, uint64(0))
}

func TestSubscription_FindPlanByID(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Plan{Code: "BASIC", Name: "Basic", BasePrice: 99})
	got, err := repo.FindPlanByID(1)
	require.NoError(t, err)
	require.Equal(t, "Basic", got.Name)
}

func TestSubscription_FindPlanByCode(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Plan{Code: "PRO", Name: "Pro", BasePrice: 199})
	got, err := repo.FindPlanByCode("PRO")
	require.NoError(t, err)
	require.Equal(t, "Pro", got.Name)
}

func TestSubscription_ListPlans(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Plan{Code: "A", Name: "Plan A", BasePrice: 99, Status: model.PlanStatusActive})
	db.Create(&model.Plan{Code: "B", Name: "Plan B", BasePrice: 199, Status: model.PlanStatusActive})
	db.Create(&model.Plan{Code: "C", Name: "Plan C", BasePrice: 299, Status: model.PlanStatusArchived})

	plans, err := repo.ListPlans()
	require.NoError(t, err)
	require.Len(t, plans, 2)
	require.Equal(t, "Plan A", plans[0].Name)
	require.Equal(t, "Plan B", plans[1].Name)
}

func TestSubscription_UpdatePlan(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Plan{Code: "A", Name: "Original", BasePrice: 99})
	plan, _ := repo.FindPlanByID(1)
	plan.BasePrice = 149
	err := repo.UpdatePlan(plan)
	require.NoError(t, err)

	got, _ := repo.FindPlanByID(1)
	require.Equal(t, float64(149), got.BasePrice)
}

func TestSubscription_CreateSubscription(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	sub := &model.Subscription{CustomerID: 1, PlanID: 1, Status: model.SubStatusActive}
	err := repo.CreateSubscription(sub)
	require.NoError(t, err)
	require.Greater(t, sub.ID, uint64(0))
}

func TestSubscription_FindSubscriptionByID(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Subscription{CustomerID: 1, PlanID: 1, Status: model.SubStatusActive})
	got, err := repo.FindSubscriptionByID(1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.CustomerID)
}

func TestSubscription_FindSubscriptionByCustomer(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Subscription{CustomerID: 1, PlanID: 1, Status: model.SubStatusActive})
	db.Create(&model.Subscription{CustomerID: 1, PlanID: 1, Status: model.SubStatusCancelled})

	got, err := repo.FindSubscriptionByCustomer(1)
	require.NoError(t, err)
	require.Equal(t, model.SubStatusActive, got.Status)
}

func TestSubscription_UpdateSubscription(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Subscription{CustomerID: 1, PlanID: 1, Status: model.SubStatusActive})
	sub, _ := repo.FindSubscriptionByID(1)
	sub.Status = model.SubStatusCancelled
	err := repo.UpdateSubscription(sub)
	require.NoError(t, err)

	got, _ := repo.FindSubscriptionByID(1)
	require.Equal(t, model.SubStatusCancelled, got.Status)
}

func TestSubscription_CreateEvent(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	e := &model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 10, RecordedAt: time.Now()}
	err := repo.CreateEvent(e)
	require.NoError(t, err)
	require.Greater(t, e.ID, uint64(0))
}

func TestSubscription_FindEventByIDempotencyKey(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	key := "key_" + string(rune('A'))
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, IDempotencyKey: key, RecordedAt: time.Now()})
	got, err := repo.FindEventByIDempotencyKey(key)
	require.NoError(t, err)
	require.Equal(t, key, got.IDempotencyKey)
}

func TestSubscription_CountEventsInPeriod(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	now := time.Now()
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 5, IDempotencyKey: "key1", RecordedAt: now.Add(-1 * time.Hour)})
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 3, IDempotencyKey: "key2", RecordedAt: now.Add(-30 * time.Minute)})
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 10, IDempotencyKey: "key3", RecordedAt: now.Add(1 * time.Hour)})

	count, err := repo.CountEventsInPeriod(1, model.MetricPassport, now.Add(-2*time.Hour), now.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, int64(3), count) // All 3 events are within [-2h, +2h]
}

func TestSubscription_SumEventsInPeriod(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	now := time.Now()
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 5, IDempotencyKey: "key_sum1", RecordedAt: now.Add(-1 * time.Hour)})
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 3, IDempotencyKey: "key_sum2", RecordedAt: now.Add(-30 * time.Minute)})

	sum, err := repo.SumEventsInPeriod(1, model.MetricPassport, now.Add(-2*time.Hour), now.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, 8.0, sum)
}

func TestSubscription_DeleteOldEvents(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	now := time.Now()
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 1, IDempotencyKey: "key_old1", RecordedAt: now.Add(-2 * 24 * time.Hour)})
	db.Create(&model.MeteringEvent{CustomerID: 1, Metric: model.MetricPassport, Quantity: 1, IDempotencyKey: "key_old2", RecordedAt: now.Add(-1 * time.Hour)})

	err := repo.DeleteOldEvents(now.Add(-24 * time.Hour))
	require.NoError(t, err)

	count, _ := repo.CountEventsInPeriod(1, model.MetricPassport, now.Add(-100*time.Hour), now.Add(100*time.Hour))
	require.Equal(t, int64(1), count)
}

func TestSubscription_CreatePartnership(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	p := &model.Partnership{OrgID: 1, Tier: 1, Status: "active"}
	err := repo.CreatePartnership(p)
	require.NoError(t, err)
	require.Greater(t, p.ID, uint64(0))
}

func TestSubscription_FindPartnershipByID(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Partnership{OrgID: 1, Tier: 1, Status: "active"})
	got, err := repo.FindPartnershipByID(1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.OrgID)
}

func TestSubscription_FindPartnershipByOrg(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Partnership{OrgID: 1, Tier: 1, Status: "active"})
	got, err := repo.FindPartnershipByOrg(1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.OrgID)
}

func TestSubscription_ListPartnerships(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Partnership{OrgID: 1, Tier: 1, Status: "active"})
	db.Create(&model.Partnership{OrgID: 2, Tier: 2, Status: "active"})
	db.Create(&model.Partnership{OrgID: 3, Tier: 1, Status: "inactive"})

	ps, err := repo.ListPartnerships()
	require.NoError(t, err)
	require.Len(t, ps, 2)
}

func TestSubscription_UpdatePartnership(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Partnership{OrgID: 1, Tier: 1, Status: "active"})
	p, _ := repo.FindPartnershipByID(1)
	p.Tier = 2
	err := repo.UpdatePartnership(p)
	require.NoError(t, err)

	got, _ := repo.FindPartnershipByID(1)
	require.Equal(t, model.PartnerTier(2), got.Tier)
}

func TestSubscription_CreateCommission(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	c := &model.Commission{PartnershipID: 1, Amount: 100, Status: "pending"}
	err := repo.CreateCommission(c)
	require.NoError(t, err)
	require.Greater(t, c.ID, uint64(0))
}

func TestSubscription_ListCommissionsByPartnership(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Commission{PartnershipID: 1, Amount: 100})
	db.Create(&model.Commission{PartnershipID: 1, Amount: 200})
	db.Create(&model.Commission{PartnershipID: 2, Amount: 50})

	cs, err := repo.ListCommissionsByPartnership(1)
	require.NoError(t, err)
	require.Len(t, cs, 2)
}

func TestSubscription_UpdateCommission(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.Commission{PartnershipID: 1, Amount: 100})
	c, _ := repo.ListCommissionsByPartnership(1)
	c[0].Amount = 150
	err := repo.UpdateCommission(&c[0])
	require.NoError(t, err)
}

func TestSubscription_CreateSnapshot(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	s := &model.BillingSnapshot{CustomerID: 1, SubscriptionID: 1, PeriodStart: time.Now(), PeriodEnd: time.Now().Add(30 * 24 * time.Hour)}
	err := repo.CreateSnapshot(s)
	require.NoError(t, err)
	require.Greater(t, s.ID, uint64(0))
}

func TestSubscription_FindSnapshotByPeriod(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	start := time.Now().Add(-30 * 24 * time.Hour)
	end := time.Now()
	db.Create(&model.BillingSnapshot{CustomerID: 1, SubscriptionID: 1, PeriodStart: start, PeriodEnd: end})

	got, err := repo.FindSnapshotByPeriod(1, start, end)
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.CustomerID)
}

func TestSubscription_FindSnapshotBySubscription(t *testing.T) {
	db := setupSubscriptionDB(t)
	repo := NewSubscriptionRepository(db)

	db.Create(&model.BillingSnapshot{CustomerID: 1, SubscriptionID: 1, PeriodStart: time.Now(), PeriodEnd: time.Now().Add(30 * 24 * time.Hour)})
	db.Create(&model.BillingSnapshot{CustomerID: 1, SubscriptionID: 1, PeriodStart: time.Now().Add(-30 * 24 * time.Hour), PeriodEnd: time.Now()})

	ss, err := repo.FindSnapshotBySubscription(1)
	require.NoError(t, err)
	require.Len(t, ss, 2)
}
