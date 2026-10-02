package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupBillingDB(t *testing.T) *gorm.DB {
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
		&model.BillingSnapshot{},
		&model.Partnership{},
	))
	return db
}

func TestNewBillingService(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewBillingService(db)
	require.NotNil(t, svc)
}

func TestBillingService_GenerateSnapshot(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewBillingService(db)

	require.NoError(t, db.Create(&model.Plan{
		Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
		BasePrice: 99.0, IncludedPassports: 10, IncludedAPICalls: 100,
		OveragePricePerPassport: 5.0, OveragePricePerAPICall: 0.1,
	}).Error)

	sub := &model.Subscription{
		CustomerID:           1,
		PlanID:               1,
		Status:               model.SubStatusActive,
		CurrentPassportCount: 15,
		CurrentAPICallCount:  120,
	}
	require.NoError(t, db.Create(sub).Error)

	snap, err := svc.GenerateSnapshot(1)
	require.NoError(t, err)
	require.NotNil(t, snap)
	assert.Equal(t, uint64(1), snap.CustomerID)
	assert.Equal(t, 15, snap.TotalPassports)
	assert.Equal(t, 120, snap.TotalAPICalls)
	assert.Equal(t, 5, snap.OveragePassports)
	assert.Equal(t, 20, snap.OverageAPICalls)
	assert.Equal(t, 99.0, snap.BaseCharge)
	assert.Equal(t, 27.0, snap.OverageCharge)
	assert.Equal(t, 126.0, snap.TotalCharge)
	assert.NotEmpty(t, snap.InvoiceID)
}

func TestBillingService_GetSnapshots(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewBillingService(db)

	require.NoError(t, db.Create(&model.BillingSnapshot{CustomerID: 1, InvoiceID: "INV-001"}).Error)
	require.NoError(t, db.Create(&model.BillingSnapshot{CustomerID: 1, InvoiceID: "INV-002"}).Error)
	require.NoError(t, db.Create(&model.BillingSnapshot{CustomerID: 2, InvoiceID: "INV-003"}).Error)

	t.Run("get snapshots by customer", func(t *testing.T) {
		snapshots, err := svc.GetSnapshots(1)
		require.NoError(t, err)
		assert.Len(t, snapshots, 2)
	})

	t.Run("get empty snapshots", func(t *testing.T) {
		snapshots, err := svc.GetSnapshots(999)
		require.NoError(t, err)
		assert.Empty(t, snapshots)
	})
}

func TestNewPartnershipService(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewPartnershipService(db)
	require.NotNil(t, svc)
}

func TestPartnershipService_ListPartnerships(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewPartnershipService(db)

	t.Run("empty list", func(t *testing.T) {
		ps, err := svc.ListPartnerships()
		require.NoError(t, err)
		assert.Empty(t, ps)
	})

	t.Run("list active partnerships", func(t *testing.T) {
		require.NoError(t, db.Create(&model.Partnership{Name: "Partner A", Status: "active"}).Error)
		require.NoError(t, db.Create(&model.Partnership{Name: "Partner B", Status: "inactive"}).Error)
		ps, err := svc.ListPartnerships()
		require.NoError(t, err)
		assert.Len(t, ps, 1)
		assert.Equal(t, "Partner A", ps[0].Name)
	})
}

func TestPartnershipService_CreatePartnership(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewPartnershipService(db)

	t.Run("create with default tier", func(t *testing.T) {
		p, err := svc.CreatePartnership(CreatePartnershipReq{
			Name: "Partner A", OrgID: 1, ContactName: "John",
		})
		require.NoError(t, err)
		require.NotNil(t, p)
		assert.Equal(t, "Partner A", p.Name)
		assert.Equal(t, model.PartnerTierReferral, p.Tier)
		assert.Equal(t, "active", p.Status)
	})

	t.Run("create with custom tier", func(t *testing.T) {
		p, err := svc.CreatePartnership(CreatePartnershipReq{
			Name: "Partner B", Tier: int(model.PartnerTierSolution),
		})
		require.NoError(t, err)
		assert.Equal(t, model.PartnerTierSolution, p.Tier)
	})

	t.Run("create with empty name", func(t *testing.T) {
		_, err := svc.CreatePartnership(CreatePartnershipReq{Name: ""})
		assert.Error(t, err)
	})
}

func TestPartnershipService_GetPartnership(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewPartnershipService(db)

	p, _ := svc.CreatePartnership(CreatePartnershipReq{Name: "Partner A"})

	t.Run("get existing partnership", func(t *testing.T) {
		got, err := svc.GetPartnership(p.ID)
		require.NoError(t, err)
		assert.Equal(t, p.ID, got.ID)
		assert.Equal(t, "Partner A", got.Name)
	})

	t.Run("get non-existent partnership", func(t *testing.T) {
		_, err := svc.GetPartnership(999)
		assert.Error(t, err)
	})
}

func TestPartnershipService_UpdatePartnership(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewPartnershipService(db)

	p, _ := svc.CreatePartnership(CreatePartnershipReq{Name: "Partner A"})

	name := "Partner Updated"
	tier := int(model.PartnerTierStrategic)
	email := "new@email.com"
	req := UpdatePartnershipReq{Name: &name, Tier: &tier, ContactEmail: &email}

	t.Run("update existing partnership", func(t *testing.T) {
		got, err := svc.UpdatePartnership(p.ID, req)
		require.NoError(t, err)
		assert.Equal(t, "Partner Updated", got.Name)
		assert.Equal(t, model.PartnerTierStrategic, got.Tier)
		assert.Equal(t, "new@email.com", got.ContactEmail)
	})

	t.Run("update non-existent partnership", func(t *testing.T) {
		_, err := svc.UpdatePartnership(999, UpdatePartnershipReq{Name: &name})
		assert.Error(t, err)
	})
}

func TestPartnershipService_RecordReferral(t *testing.T) {
	db := setupBillingDB(t)
	svc := NewPartnershipService(db)

	p, _ := svc.CreatePartnership(CreatePartnershipReq{Name: "Partner A"})

	t.Run("record referral", func(t *testing.T) {
		err := svc.RecordReferral(p.ID, 1)
		require.NoError(t, err)
		got, _ := svc.GetPartnership(p.ID)
		assert.Equal(t, 1, got.TotalReferrals)
	})

	t.Run("record referral increments", func(t *testing.T) {
		err := svc.RecordReferral(p.ID, 2)
		require.NoError(t, err)
		got, _ := svc.GetPartnership(p.ID)
		assert.Equal(t, 2, got.TotalReferrals)
	})

	t.Run("record referral for non-existent", func(t *testing.T) {
		err := svc.RecordReferral(999, 1)
		assert.Error(t, err)
	})
}
