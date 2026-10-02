package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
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
	require.NoError(t, db.AutoMigrate(
		&model.Plan{},
		&model.Subscription{},
		&model.MeteringEvent{},
	))
	return db
}

func TestNewSubscriptionService(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)
	require.NotNil(t, svc)
}

func TestSubscriptionService_Subscribe(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
		BasePrice: 99.0, IncludedPassports: 10, IncludedAPICalls: 100,
	}).Error)

	t.Run("subscribe successfully", func(t *testing.T) {
		sub, err := svc.Subscribe(1, "starter")
		require.NoError(t, err)
		require.NotNil(t, sub)
		assert.Equal(t, uint64(1), sub.CustomerID)
		assert.Equal(t, model.SubStatusActive, sub.Status)
	})

	t.Run("subscribe with non-existent plan", func(t *testing.T) {
		_, err := svc.Subscribe(1, "nonexistent")
		assert.Error(t, err)
	})

	t.Run("subscribe with inactive plan", func(t *testing.T) {
		require.NoError(t, db.Create(&model.Plan{
			Name: "Archived", Code: "archived", Status: model.PlanStatusArchived,
		}).Error)
		_, err := svc.Subscribe(2, "archived")
		assert.Error(t, err)
	})
}

func TestSubscriptionService_GetSubscription(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
	}).Error)

	sub, _ := svc.Subscribe(1, "starter")
	require.NotNil(t, sub)

	t.Run("get existing subscription", func(t *testing.T) {
		got, err := svc.GetSubscription(1)
		require.NoError(t, err)
		assert.Equal(t, sub.ID, got.ID)
		assert.Equal(t, uint64(1), got.CustomerID)
	})

	t.Run("get non-existent subscription", func(t *testing.T) {
		_, err := svc.GetSubscription(999)
		assert.Error(t, err)
	})
}

func TestSubscriptionService_CancelSubscription(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
	}).Error)
	sub, _ := svc.Subscribe(1, "starter")
	require.NotNil(t, sub)

	t.Run("cancel active subscription", func(t *testing.T) {
		err := svc.CancelSubscription(1)
		require.NoError(t, err)
		got, _ := svc.GetSubscription(1)
		assert.Equal(t, model.SubStatusCancelled, got.Status)
	})

	t.Run("cancel already cancelled subscription", func(t *testing.T) {
		err := svc.CancelSubscription(1)
		require.NoError(t, err)
	})
}

func TestSubscriptionService_Upgrade(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
	}).Error)
	require.NoError(t, db.Create(&model.Plan{
		Name: "Growth", Code: "growth", Status: model.PlanStatusActive,
	}).Error)

	sub, _ := svc.Subscribe(1, "starter")
	require.NotNil(t, sub)

	t.Run("upgrade successfully", func(t *testing.T) {
		got, err := svc.Upgrade(1, "growth")
		require.NoError(t, err)
		assert.NotEqual(t, sub.ID, 0)
		assert.Equal(t, model.SubStatusActive, got.Status)
	})

	t.Run("upgrade with non-existent plan", func(t *testing.T) {
		_, err := svc.Upgrade(1, "nonexistent")
		assert.Error(t, err)
	})
}

func TestSubscriptionService_MeterPassport(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
		IncludedPassports: 10,
	}).Error)
	_, _ = svc.Subscribe(1, "starter")

	t.Run("meter passport", func(t *testing.T) {
		err := svc.MeterPassport(1, "key-1")
		require.NoError(t, err)
		got, _ := svc.GetSubscription(1)
		assert.Equal(t, 1, got.CurrentPassportCount)
	})

	t.Run("idempotent meter", func(t *testing.T) {
		err := svc.MeterPassport(1, "key-1")
		require.NoError(t, err)
		got, _ := svc.GetSubscription(1)
		assert.Equal(t, 1, got.CurrentPassportCount)
	})
}

func TestSubscriptionService_MeterAPICall(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
		IncludedAPICalls: 100,
	}).Error)
	_, _ = svc.Subscribe(1, "starter")

	t.Run("meter api call", func(t *testing.T) {
		err := svc.MeterAPICall(1, "key-1")
		require.NoError(t, err)
		got, _ := svc.GetSubscription(1)
		assert.Equal(t, 1, got.CurrentAPICallCount)
	})
}

func TestSubscriptionService_CheckQuota(t *testing.T) {
	db := setupSubscriptionDB(t)
	svc := NewSubscriptionService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
		IncludedPassports: 10,
		IncludedAPICalls: 100,
	}).Error)
	_, _ = svc.Subscribe(1, "starter")

	t.Run("quota available for passport", func(t *testing.T) {
		ok, err := svc.CheckQuota(1, model.MetricPassport)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("quota available for api call", func(t *testing.T) {
		ok, err := svc.CheckQuota(1, model.MetricAPICall)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("quota check for non-existent subscription", func(t *testing.T) {
		_, err := svc.CheckQuota(999, model.MetricPassport)
		assert.Error(t, err)
	})
}
