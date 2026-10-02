package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPlanDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.Plan{}))
	return db
}

func TestNewPlanService(t *testing.T) {
	db := setupPlanDB(t)
	svc := NewPlanService(db)
	require.NotNil(t, svc)
}

func TestPlanService_ListPlans(t *testing.T) {
	db := setupPlanDB(t)
	svc := NewPlanService(db)

	t.Run("empty list", func(t *testing.T) {
		plans, err := svc.ListPlans()
		require.NoError(t, err)
		assert.Empty(t, plans)
	})

	t.Run("list with plans", func(t *testing.T) {
		_, _ = svc.CreatePlan(CreatePlanReq{Name: "Starter", Code: "starter", Status: model.PlanStatusActive})
		_, _ = svc.CreatePlan(CreatePlanReq{Name: "Growth", Code: "growth", Status: model.PlanStatusActive})
		plans, err := svc.ListPlans()
		require.NoError(t, err)
		assert.Len(t, plans, 2)
	})
}

func TestPlanService_GetPlan(t *testing.T) {
	db := setupPlanDB(t)
	svc := NewPlanService(db)

	plan, err := svc.CreatePlan(CreatePlanReq{Name: "Starter", Code: "starter", Status: model.PlanStatusActive})
	require.NoError(t, err)

	t.Run("get existing plan", func(t *testing.T) {
		got, err := svc.GetPlan(plan.ID)
		require.NoError(t, err)
		assert.Equal(t, plan.ID, got.ID)
		assert.Equal(t, "Starter", got.Name)
	})

	t.Run("get non-existent plan", func(t *testing.T) {
		_, err := svc.GetPlan(999)
		assert.Error(t, err)
	})
}

func TestPlanService_GetPlanByCode(t *testing.T) {
	db := setupPlanDB(t)
	svc := NewPlanService(db)

	_, err := svc.CreatePlan(CreatePlanReq{Name: "Starter", Code: "starter", Status: model.PlanStatusActive})
	require.NoError(t, err)

	t.Run("get by code", func(t *testing.T) {
		plan, err := svc.GetPlanByCode("starter")
		require.NoError(t, err)
		assert.Equal(t, "Starter", plan.Name)
	})

	t.Run("get by non-existent code", func(t *testing.T) {
		_, err := svc.GetPlanByCode("nonexistent")
		assert.Error(t, err)
	})
}

func TestPlanService_CreatePlan(t *testing.T) {
	db := setupPlanDB(t)
	svc := NewPlanService(db)

	t.Run("create valid plan", func(t *testing.T) {
		plan, err := svc.CreatePlan(CreatePlanReq{
			Name: "Starter", Code: "starter", Status: model.PlanStatusActive,
			BasePrice: 99.0, IncludedPassports: 10, IncludedAPICalls: 100,
		})
		require.NoError(t, err)
		require.NotNil(t, plan)
		assert.Equal(t, "Starter", plan.Name)
		assert.Equal(t, "starter", plan.Code)
	})

	t.Run("create plan with empty name", func(t *testing.T) {
		_, err := svc.CreatePlan(CreatePlanReq{Name: "", Code: "x", Status: model.PlanStatusActive})
		assert.Error(t, err)
	})

	t.Run("create plan with empty code", func(t *testing.T) {
		_, err := svc.CreatePlan(CreatePlanReq{Name: "X", Code: "", Status: model.PlanStatusActive})
		assert.Error(t, err)
	})
}

func TestPlanService_UpdatePlan(t *testing.T) {
	db := setupPlanDB(t)
	svc := NewPlanService(db)

	plan, err := svc.CreatePlan(CreatePlanReq{Name: "Starter", Code: "starter", Status: model.PlanStatusActive, BasePrice: 99.0})
	require.NoError(t, err)

	t.Run("update existing plan", func(t *testing.T) {
		name := "Premium"
		price := 199.0
		req := UpdatePlanReq{Name: &name, BasePrice: &price}
		got, err := svc.UpdatePlan(plan.ID, req)
		require.NoError(t, err)
		assert.Equal(t, "Premium", got.Name)
		assert.Equal(t, 199.0, got.BasePrice)
	})

	t.Run("update non-existent plan", func(t *testing.T) {
		name := "X"
		_, err := svc.UpdatePlan(999, UpdatePlanReq{Name: &name})
		assert.Error(t, err)
	})
}

func TestPlanService_ArchivePlan(t *testing.T) {
	db := setupPlanDB(t)
	svc := NewPlanService(db)

	plan, err := svc.CreatePlan(CreatePlanReq{Name: "Starter", Code: "starter", Status: model.PlanStatusActive})
	require.NoError(t, err)

	t.Run("archive existing plan", func(t *testing.T) {
		err := svc.ArchivePlan(plan.ID)
		require.NoError(t, err)
		got, err := svc.GetPlan(plan.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PlanStatusArchived, got.Status)
	})

	t.Run("archive non-existent plan", func(t *testing.T) {
		err := svc.ArchivePlan(999)
		assert.Error(t, err)
	})
}

func TestCalculateOverage(t *testing.T) {
	plan := &model.Plan{
		IncludedPassports:       10,
		IncludedAPICalls:        100,
		OveragePricePerPassport: 5.0,
		OveragePricePerAPICall:  0.1,
	}

	t.Run("no overage", func(t *testing.T) {
		p, a, c := CalculateOverage(plan, 5, 50)
		assert.Equal(t, 0, p)
		assert.Equal(t, 0, a)
		assert.Equal(t, 0.0, c)
	})

	t.Run("passport overage only", func(t *testing.T) {
		p, a, c := CalculateOverage(plan, 15, 50)
		assert.Equal(t, 5, p)
		assert.Equal(t, 0, a)
		assert.Equal(t, 25.0, c)
	})

	t.Run("api call overage only", func(t *testing.T) {
		p, a, c := CalculateOverage(plan, 5, 150)
		assert.Equal(t, 0, p)
		assert.Equal(t, 50, a)
		assert.Equal(t, 5.0, c)
	})

	t.Run("both overages", func(t *testing.T) {
		p, a, c := CalculateOverage(plan, 20, 200)
		assert.Equal(t, 10, p)
		assert.Equal(t, 100, a)
		assert.Equal(t, 60.0, c)
	})
}

func TestGenerateInvoiceID(t *testing.T) {
	id := GenerateInvoiceID()
	assert.Contains(t, id, "INV-")
}
